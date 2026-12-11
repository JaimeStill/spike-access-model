//go:build standing

package integration_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	walkedPageSize  = 10_000
	sampledPageSize = 100
)

var (
	standingUnitOrders     = []order{{"id", true}, {"name", true}}
	standingDocumentOrders = []order{{"id", true}, {"-title", true}}

	readersOfNoFixedReach = []string{
		dataset.LargestOrganization,
		dataset.ServiceReader,
		dataset.ServiceOperator,
		dataset.ServiceAdministrator,
	}
)

type standingSize struct {
	name string
	size dataset.Size
}

func (s standingSize) database() string { return "dataset_" + s.name }

func optional(id *uuid.UUID) string {
	if id == nil {
		return "none"
	}
	return id.String()
}

func rowsOf[T any](rows []T, text func(T) string) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = text(row)
	}
	return out
}

type storedTable struct {
	name    string
	columns string
	want    []string
}

func storedTables(d *dataset.Dataset) []storedTable {
	const versionAndTimes = "version, (extract(epoch FROM created_at) * 1000000)::bigint, (extract(epoch FROM updated_at) * 1000000)::bigint"
	dated := func(created, updated time.Time) string {
		return fmt.Sprintf("1 %d %d", created.UnixMicro(), updated.UnixMicro())
	}
	const serviceResource = "00000000-0000-4000-8000-000000000001 none false"
	resources := slices.Concat(
		[]string{serviceResource},
		rowsOf(d.Units, func(u dataset.Unit) string { return fmt.Sprintf("%s %s true", u.ID, optional(u.ParentID)) }),
		rowsOf(d.Documents, func(doc dataset.Document) string { return fmt.Sprintf("%s %s false", doc.ID, doc.UnitID) }),
	)
	return []storedTable{
		{"unit", "id, coalesce(parent_id::text, 'none'), name, " + versionAndTimes, rowsOf(d.Units, func(u dataset.Unit) string {
			return fmt.Sprintf("%s %s %s %s", u.ID, optional(u.ParentID), u.Name, dated(u.CreatedAt, u.UpdatedAt))
		})},
		{"document", "id, unit_id, title, " + versionAndTimes, rowsOf(d.Documents, func(doc dataset.Document) string {
			return fmt.Sprintf("%s %s %s %s", doc.ID, doc.UnitID, doc.Title, dated(doc.CreatedAt, doc.UpdatedAt))
		})},
		{"access_resource", "id, coalesce(parent_id::text, 'none'), container::text", resources},
		{"access_subject", "id, kind", rowsOf(d.Subjects, func(s dataset.Subject) string { return fmt.Sprintf("%s %s", s.ID, s.Kind) })},
		{"access_membership", "group_id, member_id", rowsOf(d.Memberships, func(m dataset.Membership) string {
			return fmt.Sprintf("%s %s", m.GroupID, m.MemberID)
		})},
		{"access_grant", "subject_id, role, coalesce(resource_id::text, 'none')", rowsOf(d.Grants, func(g dataset.Grant) string {
			return fmt.Sprintf("%s %s %s", g.SubjectID, g.Role, optional(g.ResourceID))
		})},
		{"access_label_set", "name, mode", rowsOf(d.LabelSets, func(s dataset.LabelSet) string { return fmt.Sprintf("%s %s", s.Name, s.Mode) })},
		{"access_label", "name, set_name", rowsOf(d.Labels, func(l dataset.Label) string { return l.Name + " " + l.Set })},
		{"access_subject_label", "subject_id, label", rowsOf(d.SubjectLabels, func(l dataset.SubjectLabel) string {
			return fmt.Sprintf("%s %s", l.SubjectID, l.Label)
		})},
		{"access_resource_label", "resource_id, label", rowsOf(d.ResourceLabels, func(l dataset.ResourceLabel) string {
			return fmt.Sprintf("%s %s", l.ResourceID, l.Label)
		})},
	}
}

func wantAsLoaded(t *testing.T, s standingSize, db *pgtest.Database, d *dataset.Dataset) {
	t.Helper()
	defer func() {
		if t.Failed() {
			t.Logf("%s must hold what the generator makes now, migrated and analyzed. Start PostgreSQL with `mise run db:up`, then load it with `mise run db:load %s`", s.database(), s.name)
		}
	}()
	if err := db.Pool.Ping(); err != nil {
		t.Fatalf("reach %s: %v", s.database(), err)
	}
	wantEveryMigration(t, db)
	wantAnalyzed(t, db)
	for _, table := range storedTables(d) {
		got := texts(t, db, "SELECT concat_ws(' ', "+table.columns+") FROM "+table.name)
		slices.Sort(got)
		slices.Sort(table.want)
		if !slices.Equal(got, table.want) {
			missing, extra := without(table.want, got), without(got, table.want)
			t.Errorf("%s holds %d rows, want the generator's %d: %d missing, from %q; %d not the generator's, from %q",
				table.name, len(got), len(table.want), len(missing), missing[:min(3, len(missing))], len(extra), extra[:min(3, len(extra))])
		}
	}
}

type pageTime struct {
	elapsed time.Duration
	reader  string
	path    string
}

type timed struct {
	server *integration.Server
	reader string
	pages  *[]pageTime
}

func (c timed) Get(t testing.TB, path string, headers ...webtest.Header) *webtest.Response {
	t.Helper()
	start := time.Now()
	r := c.server.Get(t, path, headers...)
	elapsed := time.Since(start).Round(time.Millisecond)
	if list, _, byCursor := strings.Cut(path, "&cursor="); byCursor {
		path = list + " by cursor"
	}
	*c.pages = append(*c.pages, pageTime{elapsed, c.reader, path})
	t.Logf("%s %s", elapsed, path)
	return r
}

func (l listing[Got, Want]) sample(t *testing.T, c getter, caller webtest.Header) {
	t.Helper()
	l.page(t, c, caller, byNumber(1, sampledPageSize))
	last := l.pages(sampledPageSize)
	for _, number := range slices.Compact([]int{(last + 1) / 2, last}) {
		if number == 1 {
			continue
		}
		previous := l.page(t, c, caller, byNumber(number-1, sampledPageSize))
		l.page(t, c, caller, byNumber(number, sampledPageSize))
		l.page(t, c, caller, byCursor(previous.Next, number, sampledPageSize))
	}
}

type rowsByPath map[string][]string

func prove[Got, Want any](t *testing.T, c getter, caller webtest.Header, lists []listing[Got, Want]) rowsByPath {
	t.Helper()
	returned := rowsByPath{}
	for _, l := range lists {
		returned[l.path] = rowsOf(l.walk(t, c, caller, walkedPageSize), func(row Got) string {
			text, err := json.Marshal(row)
			if err != nil {
				t.Fatalf("encode %+v: %v", row, err)
			}
			return string(text)
		})
		l.sample(t, c, caller)
	}
	return returned
}

func unitsPath(o order) string     { return "/api/units" + listQuery(o, nil) }
func documentsPath(o order) string { return "/api/documents" + listQuery(o, nil) }

func proveReader(t *testing.T, c getter, e *evaluator.Evaluator, subject uuid.UUID) rowsByPath {
	t.Helper()
	var units []listing[datedUnit, dataset.Unit]
	for _, o := range standingUnitOrders {
		want, err := e.Units(subject, evaluator.UnitOptions{Sort: o.sorts()})
		if err != nil {
			t.Fatalf("evaluate the units by %s: %v", o.sort, err)
		}
		units = append(units, listing[datedUnit, dataset.Unit]{unitsPath(o), o.continues, want, sameUnit})
	}
	var documents []listing[document, dataset.Document]
	for _, o := range standingDocumentOrders {
		want, err := e.Documents(subject, evaluator.DocumentOptions{Sort: o.sorts()})
		if err != nil {
			t.Fatalf("evaluate the documents by %s: %v", o.sort, err)
		}
		documents = append(documents, listing[document, dataset.Document]{documentsPath(o), o.continues, want, sameDocument})
	}
	caller := as(subject.String())
	returned := prove(t, c, caller, units)
	maps.Copy(returned, prove(t, c, caller, documents))
	return returned
}

type readAs struct {
	form   access.Form
	reader string
}

func proveSize(t *testing.T, s standingSize) map[readAs]rowsByPath {
	t.Helper()
	d := dataset.Generate(dataset.Seed, s.size)
	e, err := evaluator.New(d)
	if err != nil {
		t.Fatalf("the evaluator: %v", err)
	}
	db := integration.Loaded(t, s.database())
	if !t.Run("before", func(t *testing.T) { wantAsLoaded(t, s, db, d) }) {
		t.FailNow()
	}
	fixed := map[readAs]rowsByPath{}
	eachForm(t, func(t *testing.T, form access.Form) {
		server := integration.Serve(t, integration.Options{
			Database: db,
			Env:      append(under(form), fmt.Sprintf("APP_READS_MAX_SIZE=%d", walkedPageSize)),
		})
		var pages []pageTime
		for _, reader := range d.Readers {
			t.Run(reader.Name, func(t *testing.T) {
				returned := proveReader(t, timed{server, reader.Name, &pages}, e, reader.SubjectID)
				if !slices.Contains(readersOfNoFixedReach, reader.Name) {
					fixed[readAs{form, reader.Name}] = returned
				}
			})
		}
		if len(pages) > 0 {
			slowest := slices.MaxFunc(pages, func(a, b pageTime) int { return cmp.Compare(a.elapsed, b.elapsed) })
			t.Logf("%d pages; the slowest took %s, for %s: %s", len(pages), slowest.elapsed, slowest.reader, slowest.path)
		}
	})
	t.Run("after", func(t *testing.T) { wantAsLoaded(t, s, db, d) })
	return fixed
}

func wantTheSameLists(t *testing.T, smaller, larger rowsByPath) {
	t.Helper()
	var paths []string
	for _, o := range standingUnitOrders {
		paths = append(paths, unitsPath(o))
	}
	for _, o := range standingDocumentOrders {
		paths = append(paths, documentsPath(o))
	}
	for _, path := range paths {
		small, inSmaller := smaller[path]
		large, inLarger := larger[path]
		if !inSmaller || !inLarger {
			t.Errorf("%s: returned whole at the smaller size: %t, at the larger: %t; want both", path, inSmaller, inLarger)
			continue
		}
		if len(small) != len(large) {
			t.Errorf("%s: %d rows at the smaller size and %d at the larger, want the same list", path, len(small), len(large))
		}
		for i := range min(len(small), len(large)) {
			if small[i] != large[i] {
				t.Errorf("%s: row %d = %s at the smaller size and %s at the larger, want the same list", path, i+1, small[i], large[i])
				break
			}
		}
	}
}

func TestStanding_EveryReadersListsMatchTheEvaluatorAtBothSizes(t *testing.T) {
	smaller, larger := standingSize{"100k", dataset.Docs100K}, standingSize{"1m", dataset.Docs1M}
	fixed := map[standingSize]map[readAs]rowsByPath{}
	for _, s := range []standingSize{smaller, larger} {
		t.Run(s.name, func(t *testing.T) { fixed[s] = proveSize(t, s) })
	}
	t.Run("fixed reach", func(t *testing.T) {
		eachForm(t, func(t *testing.T, form access.Form) {
			for _, reader := range dataset.Generate(dataset.Seed, dataset.Docs2K).Readers {
				if slices.Contains(readersOfNoFixedReach, reader.Name) {
					continue
				}
				t.Run(reader.Name, func(t *testing.T) {
					key := readAs{form, reader.Name}
					wantTheSameLists(t, fixed[smaller][key], fixed[larger][key])
				})
			}
		})
	})
}
