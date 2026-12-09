//go:build integration

package integration_test

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/middleware"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type answer struct {
	header  http.Header
	problem web.Problem
}

func refused(t *testing.T, r *webtest.Response, status int) answer {
	t.Helper()
	a := answer{header: r.Header.Clone(), problem: r.Problem(t, status)}
	a.header.Del("Date")
	a.header.Del(middleware.RequestIDHeader)
	delete(a.problem.Extras, "request_id")
	return a
}

func assertSameAnswer(t *testing.T, got, want answer) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("answer = %+v, want %+v", got, want)
	}
}

func (o *organization) rename(t *testing.T, caller webtest.Header, id, title string, version int64) *webtest.Response {
	t.Helper()
	return o.client.Put(t, "/api/documents/"+id, map[string]any{"title": title}, caller, webtest.IfMatch(version))
}

func (o *organization) createDocument(t *testing.T, caller webtest.Header, unitID, title string) *webtest.Response {
	t.Helper()
	return o.client.Post(t, "/api/documents", map[string]any{"unit_id": unitID, "title": title}, caller)
}

func (o *organization) createUnit(t *testing.T, caller webtest.Header, parentID any, name string) *webtest.Response {
	t.Helper()
	return o.client.Post(t, "/api/units", map[string]any{"parent_id": parentID, "name": name}, caller)
}

func (o *organization) assertNothingAdded(t *testing.T, command func()) {
	t.Helper()
	stored, registered := unitsAndDocuments(t, o.db), resources(t, o.db)
	command()
	if got := unitsAndDocuments(t, o.db); !maps.Equal(got, stored) {
		t.Errorf("units and documents = %v, want them unchanged from %v", got, stored)
	}
	if got := resources(t, o.db); !maps.Equal(got, registered) {
		t.Errorf("resources = %v, want them unchanged from %v", got, registered)
	}
}

func (o *organization) assertRenames(t *testing.T, caller webtest.Header, allowed []string) {
	t.Helper()
	for _, d := range documentsByTitle {
		id := o.id(t, d.title)
		before := findDocument(t, o.client, id)
		current, stale := before.Version, before.Version-1
		if slices.Contains(allowed, d.title) {
			_ = o.rename(t, caller, id, "stale", stale).Problem(t, http.StatusPreconditionFailed)
			title := fmt.Sprintf("%s %d", d.title, current+1)
			got := webtest.Decode[document](t, o.rename(t, caller, id, title, current), http.StatusOK)
			if after := findDocument(t, o.client, id); got.Version != current+1 || after.Version != current+1 || after.Title != title {
				t.Errorf("%s: renamed = %+v, document = %+v, want %q at version %d", d.title, got, after, title, current+1)
			}
			continue
		}
		unknown := refused(t, o.rename(t, caller, unknownID, "refused", current), http.StatusNotFound)
		unknown.problem.Instance = "/api/documents/" + id
		for _, version := range []int64{current, stale} {
			assertSameAnswer(t, refused(t, o.rename(t, caller, id, "refused", version), http.StatusNotFound), unknown)
		}
		if after := findDocument(t, o.client, id); after != before {
			t.Errorf("%s: document = %+v, want it unchanged from %+v", d.title, after, before)
		}
	}
}

func (o *organization) assertCreates(t *testing.T, create func(parentID string) *webtest.Response, allowed []string) {
	t.Helper()
	var missing answer
	o.assertNothingAdded(t, func() {
		missing = refused(t, create(unknownID), http.StatusConflict)
		for _, d := range documentsByTitle {
			assertSameAnswer(t, refused(t, create(o.id(t, d.title)), http.StatusConflict), missing)
		}
	})
	for _, u := range unitsByName {
		if !slices.Contains(allowed, u.name) {
			o.assertNothingAdded(t, func() {
				assertSameAnswer(t, refused(t, create(o.id(t, u.name)), http.StatusConflict), missing)
			})
			continue
		}
		created := webtest.Decode[document](t, create(o.id(t, u.name)), http.StatusCreated)
		stored, registered := unitsAndDocuments(t, o.db)[created.ID], resources(t, o.db)[created.ID]
		if stored.parent != o.id(t, u.name) || registered != stored {
			t.Errorf("created %+v with the resource %+v, want both in %s", stored, registered, u.name)
		}
	}
}

func (o *organization) assertCommands(t *testing.T, caller webtest.Header, want reach) {
	t.Helper()
	o.assertRenames(t, caller, want.renames)
	o.assertCreates(t, func(unitID string) *webtest.Response {
		return o.createDocument(t, caller, unitID, "new")
	}, want.documentsIn)
	o.assertCreates(t, func(parentID string) *webtest.Response {
		return o.createUnit(t, caller, parentID, uuid.New().String())
	}, want.unitsUnder)

	root := uuid.New().String()
	if want.roots {
		webtest.Decode[unit](t, o.createUnit(t, caller, nil, root), http.StatusCreated)
		return
	}
	o.assertNothingAdded(t, func() {
		p := o.createUnit(t, caller, nil, root).Problem(t, http.StatusForbidden)
		if p.Detail != "the caller may not create a root unit" {
			t.Errorf("detail = %q, want the refused root", p.Detail)
		}
	})
}

type reach struct {
	renames, documentsIn, unitsUnder []string
	roots                            bool
}

func TestCommands_RunWhereTheGrantsReach(t *testing.T) {
	o := organize(t)
	allUnits := []string{"acme", "globex", "ops", "sales", "west"}
	allDocuments := []string{"charter", "forecast", "handbook", "leads", "pipeline", "runbook"}
	inAcme := []string{"forecast", "handbook", "leads", "pipeline", "runbook"}
	underAcme := []string{"acme", "ops", "sales", "west"}
	inSales := []string{"forecast", "leads", "pipeline"}
	underSales := []string{"sales", "west"}

	for name, tc := range map[string]struct {
		grants []held
		want   reach
	}{
		"an operator of the whole service": {[]held{{"operator", everywhere}}, reach{allDocuments, allUnits, allUnits, true}},
		"an editor of the whole service":   {[]held{{"editor", everywhere}}, reach{allDocuments, allUnits, nil, false}},
		"a reader of the whole service":    {[]held{{"reader", everywhere}}, reach{}},
		"an operator of every root":        {[]held{{"operator", "acme"}, {"operator", "globex"}}, reach{allDocuments, allUnits, allUnits, false}},
		"an operator of a unit":            {[]held{{"operator", "sales"}}, reach{inSales, underSales, underSales, false}},
		"an editor of a unit":              {[]held{{"editor", "sales"}}, reach{inSales, underSales, nil, false}},
		"a reader of a unit":               {[]held{{"reader", "sales"}}, reach{}},
		"an operator of a document":        {[]held{{"operator", "forecast"}}, reach{renames: []string{"forecast"}}},
		"an editor of a document":          {[]held{{"editor", "forecast"}}, reach{renames: []string{"forecast"}}},
		"a reader of a document":           {[]held{{"reader", "forecast"}}, reach{}},
		"grants that overlap": {
			[]held{{"reader", everywhere}, {"editor", "acme"}, {"operator", "sales"}, {"editor", "forecast"}},
			reach{inAcme, underAcme, underSales, false},
		},
		"a role that renames and can't read": {[]held{{writeOnly, "acme"}}, reach{renames: inAcme}},
		"a role that creates and can't read": {[]held{{createOnly, "acme"}}, reach{nil, underAcme, underAcme, false}},
		"roles that only read":               {[]held{{documentsOnly, everywhere}, {unitsOnly, everywhere}}, reach{}},
		"no grants":                          {nil, reach{}},
	} {
		for _, kind := range []access.Kind{access.Human, access.Machine} {
			t.Run(name+" by a "+string(kind), func(t *testing.T) {
				o.assertCommands(t, o.caller(t, kind, tc.grants...), tc.want)
			})
		}
	}
	t.Run("an ID with no subject", func(t *testing.T) {
		o.assertCommands(t, as(uuid.New().String()), reach{})
	})
}

func TestCommands_ARefusedCallerNeverLearnsANameIsTaken(t *testing.T) {
	o := organize(t)
	editor := o.caller(t, access.Human, held{"editor", everywhere})
	for name, tc := range map[string]struct {
		parent any
		taken  string
		status int
	}{
		"a child's": {o.id(t, "acme"), "sales", http.StatusConflict},
		"a root's":  {nil, "acme", http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			p := o.createUnit(t, asCaller, tc.parent, tc.taken).Problem(t, http.StatusConflict)
			if p.Detail != "a unit with that name already exists under the same parent" {
				t.Fatalf("an operator's detail = %q, want the name taken", p.Detail)
			}
			o.assertNothingAdded(t, func() {
				free := refused(t, o.createUnit(t, editor, tc.parent, "free"), tc.status)
				assertSameAnswer(t, refused(t, o.createUnit(t, editor, tc.parent, tc.taken), tc.status), free)
			})
		})
	}
}

func TestCommands_ACreatorGetsNoGrant(t *testing.T) {
	o := organize(t)
	const everyGrant = "SELECT to_jsonb(g)::text FROM access_grant g ORDER BY 1"
	create := func(t *testing.T, caller webtest.Header) (unitPath, documentPath, documentID string) {
		t.Helper()
		before := texts(t, o.db, everyGrant)
		u := webtest.Decode[unit](t, o.createUnit(t, caller, o.id(t, "sales"), uuid.New().String()), http.StatusCreated)
		d := webtest.Decode[document](t, o.createDocument(t, caller, u.ID, "new"), http.StatusCreated)
		if after := texts(t, o.db, everyGrant); !slices.Equal(after, before) {
			t.Errorf("grants = %v, want them unchanged from %v", after, before)
		}
		return "/api/units/" + u.ID, "/api/documents/" + d.ID, d.ID
	}

	t.Run("one who can't read the unit", func(t *testing.T) {
		creator := o.caller(t, access.Machine, held{createOnly, "sales"})
		unitPath, documentPath, id := create(t, creator)
		_ = o.client.Get(t, unitPath, creator).Problem(t, http.StatusNotFound)
		_ = o.client.Get(t, documentPath, creator).Problem(t, http.StatusNotFound)
		_ = o.rename(t, creator, id, "renamed", 1).Problem(t, http.StatusNotFound)
	})
	t.Run("one whose grant on the unit ends", func(t *testing.T) {
		creator := o.caller(t, access.Human, held{"operator", "sales"})
		unitPath, documentPath, id := create(t, creator)
		o.client.Get(t, unitPath, creator).Expect(t, http.StatusOK)
		o.client.Get(t, documentPath, creator).Expect(t, http.StatusOK)
		o.rename(t, creator, id, "renamed", 1).Expect(t, http.StatusOK)

		if _, err := o.db.Pool.Exec("DELETE FROM access_grant WHERE subject_id = $1 AND resource_id = $2", creator.Value, o.id(t, "sales")); err != nil {
			t.Fatalf("delete the grant: %v", err)
		}
		_ = o.client.Get(t, unitPath, creator).Problem(t, http.StatusNotFound)
		_ = o.client.Get(t, documentPath, creator).Problem(t, http.StatusNotFound)
		_ = o.rename(t, creator, id, "renamed again", 2).Problem(t, http.StatusNotFound)
	})
}
