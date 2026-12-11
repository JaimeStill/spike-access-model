package data_test

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

type part struct {
	key     string
	err     error
	present bool
}

func (p part) Key() string { return p.key }

func (p part) Apply(_ context.Context, tx *data.SeedTx, rows json.RawMessage) (int, error) {
	decoded, err := data.SeedRows[json.RawMessage](rows)
	if err != nil || p.present {
		return 0, err
	}
	kind := event.Define[json.RawMessage]("spike.part." + p.key)
	for _, row := range decoded {
		kind.Raise(tx.Events, p.key, row, event.RaiseOptions{})
	}
	return len(decoded), p.err
}

func domainParts(present bool) []data.Seed {
	return []data.Seed{part{key: "units", present: present}, part{key: "documents", present: present}, part{key: "document_labels", present: present}}
}

type fixture struct {
	seeder *data.Seeder
	rec    *sqltest.Recorder
	db     sqlate.Beginner
	events *data.Recorder
	out    *sink
}

func seeding(t *testing.T, seeds ...data.Seed) fixture {
	t.Helper()
	pool, rec := sqltest.Open(t)
	db := data.New(sqlate.Wrap(pool, sqltest.Dialect{}), query.MustCatalog(query.Patterns()))
	out := &sink{}
	events := event.NewRecorder[*sqlate.Tx](out, "spike", event.Options{})
	s := data.NewSeeder(db, access.New(db.Dialect(), access.Recursive), events, accessweb.DefineKinds("spike.access"), seeds...)
	return fixture{seeder: s, rec: rec, db: db, events: events, out: out}
}

func seeder(t *testing.T, seeds ...data.Seed) (*data.Seeder, *sqltest.Recorder) {
	t.Helper()
	f := seeding(t, seeds...)
	return f.seeder, f.rec
}

func TestSeed_RefusesAStateItCannotReadBeforeAnyIO(t *testing.T) {
	s, rec := seeder(t, part{key: "units"})
	if got := s.States(); !slices.Equal(got, []string{"demo"}) {
		t.Errorf("States = %v, want demo alone", got)
	}
	if _, err := s.Seed(t.Context(), "nope"); !errors.Is(err, admin.ErrUnknownState) || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("an unknown state = %v, want ErrUnknownState naming it", err)
	}
	if _, err := s.Seed(t.Context(), "demo"); err == nil || !strings.Contains(err.Error(), `nothing reads "document_labels"`) {
		t.Errorf("a state with an unread key = %v, want the key named", err)
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Errorf("calls = %+v, want none", calls)
	}
}

const (
	demoPeople        = 11
	demoGroups        = 4
	demoMemberships   = 7
	demoLabelSets     = 2
	demoLabels        = 4
	demoSubjectLabels = 8
	demoGrants        = 13
)

func scalar(v driver.Value) sqltest.Response {
	return sqltest.Response{Columns: []string{"v"}, Rows: [][]driver.Value{{v}}}
}

func scriptDemo(rec *sqltest.Recorder, grants bool) {
	absent, wrote := scalar(int64(0)), sqltest.Response{Affected: 1}
	rec.Queue(sqltest.Response{})
	for _, group := range []bool{false, false, false, false, false, false, true, true, true, true, false, false, false, false, false} {
		rec.Queue(absent, wrote)
		if group {
			rec.Queue(wrote)
		}
	}
	for _, nesting := range []bool{true, true, true, true, false, false, false} {
		if nesting {
			rec.Queue(absent, wrote, checked("joined", "group_known", "member_known"), scalar(false), wrote, wrote)
			continue
		}
		rec.Queue(absent, sqltest.Response{}, checked("joined", "group_known", "member_known"), scalar(false), wrote)
	}
	for range demoLabelSets {
		rec.Queue(absent, scalar(false), wrote)
	}
	for range demoLabels {
		rec.Queue(absent, checked("taken", "set_known"), wrote)
	}
	for range demoSubjectLabels {
		rec.Queue(absent, checked("held", "subject_known", "label_known"), wrote)
	}
	if !grants {
		return
	}
	for range demoGrants {
		rec.Queue(absent, checked("granted", "subject_known", "role_known", "resource_known"), wrote)
	}
}

func checked(existing string, references ...string) sqltest.Response {
	var row []driver.Value
	for range references {
		row = append(row, true)
	}
	columns := append(slices.Clone(references), existing)
	return sqltest.Response{Columns: columns, Rows: [][]driver.Value{append(row, false)}}
}

func TestSeed_AFailedPartRollsTheStateBack(t *testing.T) {
	boom := errors.New("boom")
	s, rec := seeder(t, part{key: "units"}, part{key: "documents", err: boom}, part{key: "document_labels"})
	scriptDemo(rec, false)

	if _, err := s.Seed(t.Context(), "demo"); !errors.Is(err, boom) || !strings.Contains(err.Error(), "demo documents: ") {
		t.Errorf("error = %v, want the documents' failure, named", err)
	}
	if n := rec.Pending(); n != 0 {
		t.Errorf("%d responses left, want every subject and membership added first", n)
	}
	ops := rec.Ops()
	if ops[0] != sqltest.OpBegin || ops[len(ops)-1] != sqltest.OpRollback || slices.Contains(ops, sqltest.OpCommit) {
		t.Errorf("calls = %v, want one transaction, rolled back", ops)
	}
}

func TestSeedRows_RefusesAnUnknownField(t *testing.T) {
	type row struct {
		Name string `json:"name"`
	}
	rows, err := data.SeedRows[row](json.RawMessage(`[{"name":"Acme"}]`))
	if err != nil || !slices.Equal(rows, []row{{"Acme"}}) {
		t.Errorf("rows = %v, %v", rows, err)
	}
	if _, err := data.SeedRows[row](json.RawMessage(`[{"name":"Acme","code":"a"}]`)); err == nil || !strings.Contains(err.Error(), "code") {
		t.Errorf("error = %v, want the unknown field named", err)
	}
}

func written(rec *sqltest.Recorder, into string) [][]any {
	var out [][]any
	for _, call := range rec.Calls() {
		if call.Op == sqltest.OpExec && strings.HasPrefix(strings.Join(strings.Fields(call.SQL), " "), into) {
			out = append(out, call.Args)
		}
	}
	return out
}

func TestSeed_TheDemoStateNestsGroupsThroughTheStore(t *testing.T) {
	const (
		staff       = "5eed0001-0000-4000-8000-000000000007"
		engineering = "5eed0001-0000-4000-8000-000000000008"
		finance     = "5eed0001-0000-4000-8000-000000000009"
		onCall      = "5eed0001-0000-4000-8000-000000000010"
		frank       = "5eed0001-0000-4000-8000-000000000011"
		grace       = "5eed0001-0000-4000-8000-000000000012"
		backupAgent = "5eed0001-0000-4000-8000-000000000013"
	)
	s, rec := seeder(t, domainParts(false)...)
	scriptDemo(rec, true)

	seeded, err := s.Seed(t.Context(), "demo")
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	want := admin.Seeded{
		"subjects": demoPeople + demoGroups, "memberships": demoMemberships, "units": 5, "documents": 6,
		"label_sets": demoLabelSets, "labels": demoLabels, "subject_labels": demoSubjectLabels, "document_labels": 4,
		"grants": demoGrants,
	}
	if !maps.Equal(seeded, want) {
		t.Errorf("seeded = %v, want %v", seeded, want)
	}
	if n := rec.Pending(); n != 0 {
		t.Errorf("%d responses left, want each row added through the store", n)
	}

	var groups []any
	for _, args := range written(rec, "INSERT INTO access_subject") {
		if args[1] == string(access.Group) {
			groups = append(groups, args[0])
		}
	}
	if want := []any{staff, engineering, finance, onCall}; !slices.Equal(groups, want) {
		t.Errorf("groups = %v, want %v", groups, want)
	}
	if got := written(rec, "INSERT INTO access_group_closure (ancestor_id, descendant_id) VALUES"); !slices.EqualFunc(got, [][]any{{staff}, {engineering}, {finance}, {onCall}}, slices.Equal) {
		t.Errorf("closure self pairs = %v, want one for each group", got)
	}
	members := written(rec, "INSERT INTO access_membership")
	if want := [][]any{
		{staff, engineering}, {staff, finance}, {engineering, onCall}, {finance, onCall},
		{onCall, frank}, {finance, grace}, {engineering, backupAgent},
	}; !slices.EqualFunc(members, want, slices.Equal) {
		t.Errorf("memberships = %v, want %v", members, want)
	}
}

func TestSeed_TheDemoStateLabelsThroughTheStore(t *testing.T) {
	const (
		alice    = "5eed0001-0000-4000-8000-000000000001"
		carol    = "5eed0001-0000-4000-8000-000000000003"
		reporter = "5eed0001-0000-4000-8000-000000000006"
		engStaff = "5eed0001-0000-4000-8000-000000000008"
		finStaff = "5eed0001-0000-4000-8000-000000000009"
		hana     = "5eed0001-0000-4000-8000-000000000014"
		ivan     = "5eed0001-0000-4000-8000-000000000015"
	)
	s, rec := seeder(t, domainParts(false)...)
	scriptDemo(rec, true)
	if _, err := s.Seed(t.Context(), "demo"); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	for into, want := range map[string][][]any{
		"INSERT INTO access_label_set": {{"compartment", "all"}, {"region", "any"}},
		"INSERT INTO access_label":     {{"hr", "compartment"}, {"finance", "compartment"}, {"emea", "region"}, {"amer", "region"}},
		"INSERT INTO access_subject_label": {
			{finStaff, "hr"}, {finStaff, "finance"}, {engStaff, "emea"}, {alice, "amer"},
			{carol, "amer"}, {reporter, "finance"}, {hana, "hr"}, {hana, "finance"},
		},
	} {
		if got := written(rec, into+" "); !slices.EqualFunc(got, want, slices.Equal) {
			t.Errorf("%s = %v, want %v", into, got, want)
		}
	}

	grants := written(rec, "INSERT INTO access_grant")
	labeler := []any{hana, "labeler", "5eed0002-0000-4000-8000-000000000005"}
	administrator := []any{ivan, "administrator", nil}
	if len(grants) != demoGrants || !slices.Equal(grants[len(grants)-2], labeler) || !slices.Equal(grants[len(grants)-1], administrator) {
		t.Errorf("grants = %v, want %d ending with %v and %v", grants, demoGrants, labeler, administrator)
	}
}

type raised struct{ typ, subject, data string }

func demoEvents(t *testing.T) []raised {
	t.Helper()
	file, err := os.ReadFile("../seeds/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Subjects []struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		} `json:"subjects"`
		Memberships []struct {
			GroupID  string `json:"group_id"`
			MemberID string `json:"member_id"`
		} `json:"memberships"`
		LabelSets []struct {
			Name string `json:"name"`
			Mode string `json:"mode"`
		} `json:"label_sets"`
		Labels []struct {
			Name string `json:"name"`
			Set  string `json:"set"`
		} `json:"labels"`
		SubjectLabels []struct {
			SubjectID string `json:"subject_id"`
			Label     string `json:"label"`
		} `json:"subject_labels"`
		Units          []json.RawMessage `json:"units"`
		Documents      []json.RawMessage `json:"documents"`
		DocumentLabels []json.RawMessage `json:"document_labels"`
		Grants         []struct {
			SubjectID  string  `json:"subject_id"`
			Role       string  `json:"role"`
			ResourceID *string `json:"resource_id"`
		} `json:"grants"`
	}
	if err := json.Unmarshal(file, &state); err != nil {
		t.Fatal(err)
	}
	var want []raised
	for _, r := range state.Subjects {
		want = append(want, raised{"spike.access.subject.created", r.ID, `{"id":"` + r.ID + `","kind":"` + r.Kind + `"}`})
	}
	for _, r := range state.Memberships {
		want = append(want, raised{"spike.access.membership.added", r.GroupID, `{"group_id":"` + r.GroupID + `","member_id":"` + r.MemberID + `"}`})
	}
	for _, r := range state.LabelSets {
		want = append(want, raised{"spike.access.label_set.created", r.Name, `{"name":"` + r.Name + `","mode":"` + r.Mode + `"}`})
	}
	for _, r := range state.Labels {
		want = append(want, raised{"spike.access.label.created", r.Name, `{"name":"` + r.Name + `","set":"` + r.Set + `"}`})
	}
	for _, r := range state.SubjectLabels {
		want = append(want, raised{"spike.access.held_label.given", r.SubjectID, `{"subject_id":"` + r.SubjectID + `","label":"` + r.Label + `"}`})
	}
	for _, p := range []struct {
		key  string
		rows []json.RawMessage
	}{{"units", state.Units}, {"documents", state.Documents}, {"document_labels", state.DocumentLabels}} {
		for _, row := range p.rows {
			compact, err := json.Marshal(row)
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, raised{"spike.part." + p.key, p.key, string(compact)})
		}
	}
	for _, r := range state.Grants {
		resource := "null"
		if r.ResourceID != nil {
			resource = `"` + *r.ResourceID + `"`
		}
		want = append(want, raised{"spike.access.grant.added", r.SubjectID, `{"subject_id":"` + r.SubjectID + `","role":"` + r.Role + `","resource_id":` + resource + `}`})
	}
	return want
}

func TestSeed_EachRowItAddsCommitsItsCommandsEventInTheSeedsTransaction(t *testing.T) {
	f := seeding(t, domainParts(false)...)
	scriptDemo(f.rec, true)
	if _, err := f.seeder.Seed(t.Context(), "demo"); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	want := demoEvents(t)
	if n := demoPeople + demoGroups + demoMemberships + demoLabelSets + demoLabels + demoSubjectLabels + 5 + 6 + 4 + demoGrants; len(want) != n {
		t.Fatalf("the demo state holds %d rows, want %d", len(want), n)
	}
	got := f.out.events
	if len(got) != len(want) || !f.out.inTx {
		t.Fatalf("events = %d, in a transaction %t, want %d in the seed's", len(got), f.out.inTx, len(want))
	}
	for i, e := range got {
		w := want[i]
		if e.Type != w.typ || e.Subject != w.subject || string(e.Data) != w.data || e.Source != "spike" || e.DataContentType != "application/json" {
			t.Errorf("event %d = %s about %s with %s, want %s about %s with %s", i, e.Type, e.Subject, e.Data, w.typ, w.subject, w.data)
		}
		if len(e.Extensions) != 0 {
			t.Errorf("event %d extensions = %v, want no caller", i, e.Extensions)
		}
	}
	ops := f.rec.Ops()
	begun := len(slices.DeleteFunc(slices.Clone(ops), func(op sqltest.Op) bool { return op != sqltest.OpBegin }))
	if ops[0] != sqltest.OpBegin || ops[len(ops)-1] != sqltest.OpCommit || begun != 1 {
		t.Errorf("ops = %v, want one transaction, committed", ops)
	}
}

func TestSeed_ARowAlreadyThereCommitsNoEvent(t *testing.T) {
	f := seeding(t, domainParts(true)...)
	f.rec.Queue(sqltest.Response{})
	for range demoPeople + demoGroups + demoMemberships + demoLabelSets + demoLabels + demoSubjectLabels + demoGrants {
		f.rec.Queue(scalar(int64(1)))
	}

	seeded, err := f.seeder.Seed(t.Context(), "demo")
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	for key, n := range seeded {
		if n != 0 {
			t.Errorf("seeded[%s] = %d, want none", key, n)
		}
	}
	if n := f.rec.Pending(); n != 0 {
		t.Errorf("%d responses left, want every row looked up", n)
	}
	if len(f.out.events) != 0 {
		t.Errorf("events = %+v, want none", f.out.events)
	}
}

func TestSeed_TheResetEventPrecedesTheSeedsEvents(t *testing.T) {
	f := seeding(t, domainParts(false)...)
	scriptDemo(f.rec, true)
	if err := data.OnReset(f.db, f.events)(t.Context(), "demo"); err != nil {
		t.Fatalf("OnReset: %v", err)
	}
	if _, err := f.seeder.Seed(t.Context(), "demo"); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	got := f.out.events
	if len(got) != 1+len(demoEvents(t)) || got[0].Type != data.StateReset.Type() || got[1].Type != "spike.access.subject.created" {
		t.Fatalf("events = %d starting %+v, want the reset and then the seed's", len(got), got[:min(2, len(got))])
	}
}
