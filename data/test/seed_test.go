package data_test

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type part struct {
	key string
	err error
}

func (p part) Key() string { return p.key }

func (p part) Apply(_ context.Context, _ *data.SeedTx, rows json.RawMessage) (int, error) {
	decoded, err := data.SeedRows[json.RawMessage](rows)
	if err != nil {
		return 0, err
	}
	return len(decoded), p.err
}

func seeder(t *testing.T, seeds ...data.Seed) (*data.Seeder, *sqltest.Recorder) {
	t.Helper()
	pool, rec := sqltest.Open(t)
	db := data.New(sqlate.Wrap(pool, sqltest.Dialect{}), query.MustCatalog(query.Patterns()))
	return data.NewSeeder(db, access.New(db.Dialect(), access.Recursive), seeds...), rec
}

func TestSeed_RefusesAStateItCannotReadBeforeAnyIO(t *testing.T) {
	s, rec := seeder(t, part{key: "units"})
	if got := s.States(); !slices.Equal(got, []string{"demo"}) {
		t.Errorf("States = %v, want demo alone", got)
	}
	if _, err := s.Seed(t.Context(), "nope"); !errors.Is(err, admin.ErrUnknownState) || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("an unknown state = %v, want ErrUnknownState naming it", err)
	}
	if _, err := s.Seed(t.Context(), "demo"); err == nil || !strings.Contains(err.Error(), `nothing reads "documents"`) {
		t.Errorf("a state with an unread key = %v, want the key named", err)
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Errorf("calls = %+v, want none", calls)
	}
}

const (
	demoPeople         = 11
	demoGroups         = 4
	demoMemberships    = 7
	demoLabelSets      = 2
	demoLabels         = 4
	demoSubjectLabels  = 8
	demoResourceLabels = 4
	demoGrants         = 13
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
	if !grants {
		return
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
	for range demoResourceLabels {
		rec.Queue(absent, checked("included", "resource_known", "label_known"), wrote)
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
	s, rec := seeder(t, part{key: "units"}, part{key: "documents", err: boom})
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
	s, rec := seeder(t, part{key: "units"}, part{key: "documents"})
	scriptDemo(rec, true)

	seeded, err := s.Seed(t.Context(), "demo")
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	want := admin.Seeded{
		"subjects": demoPeople + demoGroups, "memberships": demoMemberships, "units": 5, "documents": 6,
		"label_sets": demoLabelSets, "labels": demoLabels, "subject_labels": demoSubjectLabels, "resource_labels": demoResourceLabels,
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
		runbook  = "5eed0003-0000-4000-8000-000000000003"
		payroll  = "5eed0003-0000-4000-8000-000000000006"
	)
	s, rec := seeder(t, part{key: "units"}, part{key: "documents"})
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
		"INSERT INTO access_resource_label": {{payroll, "hr"}, {payroll, "finance"}, {runbook, "emea"}, {runbook, "amer"}},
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
