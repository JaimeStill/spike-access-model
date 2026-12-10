//go:build integration

package integration_test

import (
	"cmp"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	alice    = "5eed0001-0000-4000-8000-000000000001"
	bob      = "5eed0001-0000-4000-8000-000000000002"
	carol    = "5eed0001-0000-4000-8000-000000000003"
	dave     = "5eed0001-0000-4000-8000-000000000004"
	erin     = "5eed0001-0000-4000-8000-000000000005"
	reporter = "5eed0001-0000-4000-8000-000000000006"

	staff            = "5eed0001-0000-4000-8000-000000000007"
	engineeringStaff = "5eed0001-0000-4000-8000-000000000008"
	financeStaff     = "5eed0001-0000-4000-8000-000000000009"
	onCall           = "5eed0001-0000-4000-8000-000000000010"
	frank            = "5eed0001-0000-4000-8000-000000000011"
	grace            = "5eed0001-0000-4000-8000-000000000012"
	backupAgent      = "5eed0001-0000-4000-8000-000000000013"
	hana             = "5eed0001-0000-4000-8000-000000000014"

	northwind   = "5eed0002-0000-4000-8000-000000000001"
	engineering = "5eed0002-0000-4000-8000-000000000002"
	platform    = "5eed0002-0000-4000-8000-000000000003"
	storage     = "5eed0002-0000-4000-8000-000000000004"
	finance     = "5eed0002-0000-4000-8000-000000000005"

	handbook   = "5eed0003-0000-4000-8000-000000000001"
	roadmap    = "5eed0003-0000-4000-8000-000000000002"
	runbook    = "5eed0003-0000-4000-8000-000000000003"
	backupPlan = "5eed0003-0000-4000-8000-000000000004"
	budget     = "5eed0003-0000-4000-8000-000000000005"
	payroll    = "5eed0003-0000-4000-8000-000000000006"

	unitUnknown     = "warden unit get: 404 Not Found"
	documentUnknown = "warden document get: 404 Not Found"
	renameUnknown   = "warden document rename: 404 Not Found"
	renameStale     = "warden document rename: 412 Precondition Failed: the If-Match version is not the current version"
	noSuchUnit      = "warden document create: 409 Conflict: the unit does not exist"
	noSuchParent    = "warden unit create: 409 Conflict: the parent unit does not exist"
	nameTaken       = "warden unit create: 409 Conflict: a unit with that name already exists under the same parent"
	rootRefused     = "warden unit create: 403 Forbidden: the caller may not create a root unit"
)

var (
	demoUnits = []unit{
		{ID: northwind, Name: "Northwind", Version: 1},
		{ID: engineering, ParentID: new(northwind), Name: "Engineering", Version: 1},
		{ID: platform, ParentID: new(engineering), Name: "Platform", Version: 1},
		{ID: storage, ParentID: new(platform), Name: "Storage", Version: 1},
		{ID: finance, ParentID: new(northwind), Name: "Finance", Version: 1},
	}
	demoDocuments = []titled{
		{ID: handbook, UnitID: northwind, Title: "Handbook", Version: 1},
		{ID: roadmap, UnitID: engineering, Title: "Roadmap", Version: 1},
		{ID: runbook, UnitID: platform, Title: "Runbook", Version: 1},
		{ID: backupPlan, UnitID: storage, Title: "Backup plan", Version: 1},
		{ID: budget, UnitID: finance, Title: "Budget", Version: 1},
		{ID: payroll, UnitID: finance, Title: "Payroll", Version: 1},
	}
)

func openDemo(t *testing.T) *terminal {
	t.Helper()
	return openDemoUnder(t, access.Recursive)
}

func openDemoUnder(t *testing.T, form access.Form) *terminal {
	t.Helper()
	db := integration.Database(t)
	return &terminal{db: db, service: integration.Start(t, local(db, under(form)...))}
}

func (w *terminal) as(caller string) *terminal {
	w.caller = func(*testing.T) string { return caller }
	return w
}

func only[T any](rows []T, keep func(T) bool) []T {
	var kept []T
	for _, row := range rows {
		if keep(row) {
			kept = append(kept, row)
		}
	}
	return kept
}

func (w *terminal) assertReads(t *testing.T, units, documents []string) {
	t.Helper()
	readable := only(demoDocuments, func(d titled) bool { return slices.Contains(documents, d.ID) })
	assertPages(t, w, only(demoUnits, func(u unit) bool { return slices.Contains(units, u.ID) }), "unit", "list", "--sort", "id")
	assertPages(t, w, readable, "document", "list", "--sort", "id")
	assertPages(t, w, only(readable, func(d titled) bool { return d.UnitID == finance }), "document", "list", "--sort", "id", "--unit", finance)

	w.refused(t, unitUnknown, "unit", "get", unknownID)
	for _, u := range demoUnits {
		if !slices.Contains(units, u.ID) {
			w.refused(t, unitUnknown, "unit", "get", u.ID)
			continue
		}
		if got := printed[unit](t, w.succeed(t, "unit", "get", u.ID)); !reflect.DeepEqual(got, u) {
			t.Errorf("unit = %+v, want %+v", got, u)
		}
	}
	w.refused(t, documentUnknown, "document", "get", unknownID)
	for _, d := range demoDocuments {
		if !slices.Contains(documents, d.ID) {
			w.refused(t, documentUnknown, "document", "get", d.ID)
			continue
		}
		if got := printed[titled](t, w.succeed(t, "document", "get", d.ID)); got != d {
			t.Errorf("document = %+v, want %+v", got, d)
		}
	}
}

func (w *terminal) runCommands(t *testing.T, allowed reach) ([]unit, []titled) {
	t.Helper()
	units, documents := slices.Clone(demoUnits), slices.Clone(demoDocuments)

	w.refused(t, renameUnknown, "document", "rename", unknownID, "--version", "1", "--title", "Renamed")
	for i, d := range demoDocuments {
		rename := []string{"document", "rename", d.ID, "--version", "1", "--title", "Renamed"}
		if !slices.Contains(allowed.renames, d.ID) {
			w.refused(t, renameUnknown, rename...)
			continue
		}
		if got, want := w.succeed(t, rename...), "renamed document "+d.ID+", now at version 2\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		w.refused(t, renameStale, rename...)
		documents[i].Title, documents[i].Version = "Renamed", 2
	}

	for _, id := range []string{unknownID, budget} {
		w.refused(t, noSuchUnit, "document", "create", "--unit", id, "--title", "New")
		w.refused(t, noSuchParent, "unit", "create", "--parent", id, "--name", "New")
	}
	for _, u := range demoUnits {
		if slices.Contains(allowed.documentsIn, u.ID) {
			id := w.create(t, "document", "--unit", u.ID, "--title", "New")
			documents = append(documents, titled{ID: id, UnitID: u.ID, Title: "New", Version: 1})
		} else {
			w.refused(t, noSuchUnit, "document", "create", "--unit", u.ID, "--title", "New")
		}
		if slices.Contains(allowed.unitsUnder, u.ID) {
			id := w.create(t, "unit", "--parent", u.ID, "--name", "New")
			units = append(units, unit{ID: id, ParentID: new(u.ID), Name: "New", Version: 1})
		} else {
			w.refused(t, noSuchParent, "unit", "create", "--parent", u.ID, "--name", "New")
		}
	}
	if allowed.roots {
		units = append(units, unit{ID: w.create(t, "unit", "--name", "New"), Name: "New", Version: 1})
	} else {
		w.refused(t, rootRefused, "unit", "create", "--name", "New")
	}

	slices.SortFunc(units, func(a, b unit) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(documents, func(a, b titled) int { return cmp.Compare(a.ID, b.ID) })
	return units, documents
}

func TestDemo_EachCallerDoesWhatItsGrantsAllow(t *testing.T) {
	allUnits := []string{northwind, engineering, platform, storage, finance}
	allDocuments := []string{handbook, roadmap, runbook, backupPlan, budget, payroll}
	underEngineering := []string{engineering, platform, storage}
	inEngineering := []string{roadmap, runbook, backupPlan}
	unlabeled := []string{handbook, roadmap, backupPlan, budget}
	notPayroll := []string{handbook, roadmap, runbook, backupPlan, budget}
	onCallReach := reach{renames: []string{backupPlan}, documentsIn: []string{storage}}

	callers := map[string]struct {
		id               string
		kind             []string
		units, documents []string
		commands         reach
	}{
		"Alice, editor of a unit": {
			alice, []string{"human"}, underEngineering, inEngineering,
			reach{renames: inEngineering, documentsIn: underEngineering},
		},
		"Bob, reader of a document": {bob, []string{"human"}, nil, []string{budget}, reach{}},
		"Carol, operator of the whole service, short of hr": {
			carol, []string{"human"}, allUnits, notPayroll,
			reach{notPayroll, allUnits, allUnits, true},
		},
		"Dave, whose grants overlap, holding no label": {
			dave, []string{"human"}, allUnits, unlabeled,
			reach{renames: []string{backupPlan}, documentsIn: []string{platform, storage}},
		},
		"Erin, who holds no grant": {erin, []string{"human"}, nil, nil, reach{}},
		"the Finance reporter, a machine and reader holding finance alone": {
			reporter, []string{"machine"}, []string{finance}, []string{budget}, reach{},
		},
		"Frank, on call, two deep under a diamond": {
			frank, []string{"human"}, []string{engineering, platform, storage, finance}, allDocuments, onCallReach,
		},
		"Grace, in Finance staff": {grace, []string{"human"}, []string{finance}, []string{handbook, budget, payroll}, reach{}},
		"the Backup agent, a machine in Engineering staff": {
			backupAgent, []string{"machine"}, underEngineering, append([]string{handbook}, inEngineering...), reach{},
		},
		"the On call group itself": {
			onCall, []string{"group"}, []string{engineering, platform, storage, finance}, allDocuments, onCallReach,
		},
		"the Staff group itself":                                      {staff, []string{"group"}, nil, []string{handbook}, reach{}},
		"Hana, labeler of a unit":                                     {hana, []string{"human"}, []string{finance}, []string{budget, payroll}, reach{}},
		"Ivan, administrator of the whole service, who reads nothing": {ivan, []string{"human"}, nil, nil, reach{}},
		"an ID with no subject":                                       {uuid.New().String(), nil, nil, nil, reach{}},
	}
	eachForm(t, func(t *testing.T, form access.Form) {
		for name, tc := range callers {
			t.Run(name, func(t *testing.T) {
				w := openDemoUnder(t, form).as(tc.id)
				if got := texts(t, w.db, "SELECT kind FROM access_subject WHERE id = '"+tc.id+"'"); !slices.Equal(got, tc.kind) {
					t.Errorf("kind = %v, want %v", got, tc.kind)
				}
				grants := stored(t, w.db, everyColumn)["access_grant"]
				w.assertReads(t, tc.units, tc.documents)
				units, documents := w.runCommands(t, tc.commands)

				w.as(carol)
				assertPages(t, w, units, "unit", "list", "--sort", "id")
				assertPages(t, w, only(documents, func(d titled) bool { return d.ID != payroll }), "document", "list", "--sort", "id")
				if got := stored(t, w.db, everyColumn)["access_grant"]; !slices.Equal(got, grants) {
					t.Errorf("grants = %v, want them unchanged from %v", got, grants)
				}
				w.assertServiceSawOnlyItsCallers(t)
			})
		}
	})
}

func TestDemo_AReaderCannotTellAStaleRenameFromACurrentOne(t *testing.T) {
	w := openDemo(t)
	w.as(alice).succeed(t, "document", "rename", roadmap, "--version", "1", "--title", "Next year")
	want := titled{ID: roadmap, UnitID: engineering, Title: "Next year", Version: 2}
	w.as(dave)
	for _, version := range []string{"1", "2"} {
		w.refused(t, renameUnknown, "document", "rename", roadmap, "--version", version, "--title", "Refused")
	}
	if got := printed[titled](t, w.succeed(t, "document", "get", roadmap)); got != want {
		t.Errorf("document = %+v, want %+v", got, want)
	}
}

func TestDemo_ARefusedCallerNeverLearnsANameIsTaken(t *testing.T) {
	w := openDemo(t)
	root := []string{"unit", "create", "--name", "Northwind"}
	child := []string{"unit", "create", "--parent", northwind, "--name", "Finance"}
	w.as(carol).refused(t, nameTaken, root...)
	w.refused(t, nameTaken, child...)
	w.as(dave).refused(t, rootRefused, root...)
	w.refused(t, noSuchParent, child...)
}

func TestDemo_ACursorContinuesUnderItsSendersScope(t *testing.T) {
	w := openDemo(t)
	list := []string{"document", "list", "--sort", "id"}
	first := printed[web.Page[titled]](t, w.as(carol).succeed(t, append(slices.Clone(list), "--size", "1")...))
	if len(first.Items) != 1 || first.Items[0].ID != handbook || first.Next == "" {
		t.Fatalf("first page = %+v, want the Handbook and a cursor", first)
	}
	for name, tc := range map[string]struct {
		caller string
		want   []titled
		total  *int
	}{
		"Carol, who it was issued to": {carol, demoDocuments[1:5], new(5)},
		"Alice":                       {alice, demoDocuments[1:4], new(3)},
		"the Finance reporter":        {reporter, demoDocuments[4:5], new(1)},
		"Erin":                        {erin, []titled{}, new(0)},
	} {
		t.Run(name, func(t *testing.T) {
			got := printed[web.Page[titled]](t, w.as(tc.caller).succeed(t, append(slices.Clone(list), "--cursor", first.Next)...))
			if !slices.Equal(got.Items, tc.want) || !reflect.DeepEqual(got.Total, tc.total) || got.More {
				t.Errorf("continued page = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDemo_LabelsDecideWhoReadsPayrollAndTheRunbook(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		c := openDemoUnder(t, form).service.Client()
		for document, readers := range map[string]map[string]bool{
			payroll: {carol: false, dave: false, reporter: false, grace: true, frank: true, hana: true},
			runbook: {dave: false, alice: true, carol: true, frank: true, backupAgent: true},
		} {
			for caller, reads := range readers {
				r := c.Get(t, "/api/documents/"+document, as(caller))
				if reads {
					r.Expect(t, http.StatusOK)
				} else {
					_ = r.Problem(t, http.StatusNotFound)
				}
			}
		}

		for caller, tc := range map[string]struct {
			document string
			want     []label
		}{
			hana:  {payroll, []label{{"finance", "compartment", "all"}, {"hr", "compartment", "all"}}},
			alice: {runbook, []label{{"amer", "region", "any"}, {"emea", "region", "any"}}},
		} {
			if got := webtest.Decode[[]label](t, c.Get(t, "/api/documents/"+tc.document+"/labels", as(caller)), http.StatusOK); !slices.Equal(got, tc.want) {
				t.Errorf("labels of %s as %s = %+v, want %+v", tc.document, caller, got, tc.want)
			}
		}
	})
}

func TestDemo_HanaLabelsOnlyWhatHerGrantAndLabelsReach(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		c := openDemoUnder(t, form).service.Client()
		c.Put(t, labelPath(budget, "hr"), nil, as(hana)).Expect(t, http.StatusNoContent)
		c.Put(t, labelPath(budget, "finance"), nil, as(hana)).Expect(t, http.StatusNoContent)
		c.Get(t, "/api/documents/"+budget, as(hana)).Expect(t, http.StatusOK)
		_ = c.Get(t, "/api/documents/"+budget, as(reporter)).Problem(t, http.StatusNotFound)
		if p := c.Put(t, labelPath(budget, "hr"), nil, as(hana)).Problem(t, http.StatusConflict); p.Detail != "the document already includes the label" {
			t.Errorf("a second add: detail = %q, want the label included", p.Detail)
		}
		c.Delete(t, labelPath(payroll, "hr"), as(hana)).Expect(t, http.StatusNoContent)
		if p := c.Delete(t, labelPath(payroll, "hr"), as(hana)).Problem(t, http.StatusConflict); p.Detail != "the document does not include the label" {
			t.Errorf("a second removal: detail = %q, want the label not included", p.Detail)
		}
		c.Get(t, "/api/documents/"+payroll, as(reporter)).Expect(t, http.StatusOK)
		_ = c.Put(t, labelPath(payroll, "finance"), nil, as(alice)).Problem(t, http.StatusNotFound)
		_ = c.Delete(t, labelPath(payroll, "hr"), as(alice)).Problem(t, http.StatusNotFound)

		for _, document := range []string{runbook, handbook} {
			_ = c.Put(t, labelPath(document, "hr"), nil, as(hana)).Problem(t, http.StatusNotFound)
		}
		_ = c.Put(t, "/api/documents/"+payroll, map[string]any{"title": "Refused"}, as(hana), webtest.IfMatch(1)).Problem(t, http.StatusNotFound)
	})
}
