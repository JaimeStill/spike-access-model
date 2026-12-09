//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

var forms = []access.Form{access.Recursive, access.Closure}

func under(form access.Form) []string { return []string{"APP_ACCESS_FORM=" + string(form)} }

func eachForm(t *testing.T, test func(t *testing.T, form access.Form)) {
	t.Helper()
	for _, form := range forms {
		t.Run(string(form), func(t *testing.T) { test(t, form) })
	}
}

type membershipChange func(*access.Store, context.Context, *sqlate.Tx, access.Membership) error

func (o *organization) changeMembership(t *testing.T, change membershipChange, group, member webtest.Header) {
	t.Helper()
	sess := o.db.Session()
	store := access.New(sess.Dialect(), o.form)
	membership := access.Membership{GroupID: uuid.MustParse(group.Value), MemberID: uuid.MustParse(member.Value)}
	_, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, change(store, t.Context(), tx, membership)
	}, nil)
	if err != nil {
		t.Fatalf("change the membership %+v: %v", membership, err)
	}
}

type diamond struct{ top, left, right, bottom webtest.Header }

func (o *organization) diamond(t *testing.T) diamond {
	t.Helper()
	d := diamond{
		top:    o.caller(t, access.Group, held{"editor", "globex"}),
		left:   o.caller(t, access.Group, held{"reader", "sales"}),
		right:  o.caller(t, access.Group, held{documentsOnly, "ops"}),
		bottom: o.caller(t, access.Group, held{"editor", "forecast"}),
	}
	o.changeMembership(t, (*access.Store).AddMembership, d.top, d.left)
	o.changeMembership(t, (*access.Store).AddMembership, d.top, d.right)
	o.changeMembership(t, (*access.Store).AddMembership, d.left, d.bottom)
	o.changeMembership(t, (*access.Store).AddMembership, d.right, d.bottom)
	return d
}

func TestGroups_AMemberReadsAndRenamesWhatItsGroupGrants(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		group := o.caller(t, access.Group, held{"reader", "sales"}, held{"editor", "forecast"})
		person := o.caller(t, access.Human)
		machine := o.caller(t, access.Machine, held{"reader", "forecast"}, held{"reader", "west"})
		o.changeMembership(t, (*access.Store).AddMembership, group, person)
		o.changeMembership(t, (*access.Store).AddMembership, group, machine)

		units, documents := []string{"sales", "west"}, []string{"forecast", "leads", "pipeline"}
		o.assertReads(t, person, units, documents)
		o.assertReads(t, machine, units, documents)
		o.assertRenames(t, person, []string{"forecast"})

		o.changeMembership(t, (*access.Store).RemoveMembership, group, person)
		o.assertReads(t, person, nil, nil)
		o.assertRenames(t, person, nil)
	})
}

func TestGroups_AMemberOfNestedGroupsHoldsTheGrantsOfEveryLevel(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		d := o.diamond(t)
		person := o.caller(t, access.Human)
		machine := o.caller(t, access.Machine, held{"reader", "handbook"})
		o.changeMembership(t, (*access.Store).AddMembership, d.bottom, person)
		o.changeMembership(t, (*access.Store).AddMembership, d.bottom, machine)

		units := []string{"globex", "sales", "west"}
		documents := []string{"charter", "forecast", "leads", "pipeline", "runbook"}
		o.assertReads(t, person, units, documents)
		o.assertReads(t, machine, units, append([]string{"handbook"}, documents...))

		o.changeMembership(t, (*access.Store).RemoveMembership, d.left, d.bottom)
		o.assertReads(t, person, []string{"globex"}, []string{"charter", "forecast", "runbook"})

		o.changeMembership(t, (*access.Store).RemoveMembership, d.right, d.bottom)
		o.assertReads(t, person, nil, []string{"forecast"})

		o.changeMembership(t, (*access.Store).AddMembership, d.right, d.bottom)
		o.changeMembership(t, (*access.Store).AddMembership, d.left, d.bottom)
		o.assertReads(t, person, units, documents)
		o.assertRenames(t, person, []string{"charter", "forecast"})
	})
}

func TestGroups_AGroupAsTheCallerHoldsItsOwnGrantsAndItsContainers(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		d := o.diamond(t)

		o.assertReads(t, d.top, []string{"globex"}, []string{"charter"})
		o.assertReads(t, d.right, []string{"globex"}, []string{"charter", "runbook"})
		o.assertReads(t, d.bottom, []string{"globex", "sales", "west"}, []string{"charter", "forecast", "leads", "pipeline", "runbook"})
		o.assertReads(t, d.left, []string{"globex", "sales", "west"}, []string{"charter", "forecast", "leads", "pipeline"})
		o.assertRenames(t, d.left, []string{"charter"})
	})
}

type exchange struct {
	Status int
	Body   any
}

func answers(t *testing.T, s *integration.Service, callers []string) map[string]exchange {
	t.Helper()
	c := s.Client()
	out := map[string]exchange{}
	record := func(key string, r *webtest.Response) {
		var body any
		if err := json.Unmarshal(r.Body, &body); err != nil {
			t.Fatalf("%s: decode %q: %v", key, r.Body, err)
		}
		if problem, ok := body.(map[string]any); ok {
			delete(problem, "request_id")
		}
		out[key] = exchange{r.Status, body}
	}
	for _, id := range callers {
		caller := as(id)
		for _, list := range []string{"/api/units?sort=id&size=100", "/api/documents?sort=id&size=100", "/api/documents?sort=id&size=2&page=2"} {
			record(id+" GET "+list, c.Get(t, list, caller))
		}
		for _, u := range demoUnits {
			record(id+" GET unit "+u.ID, c.Get(t, "/api/units/"+u.ID, caller))
		}
		for _, d := range demoDocuments {
			record(id+" GET document "+d.ID, c.Get(t, "/api/documents/"+d.ID, caller))
			record(id+" PUT document "+d.ID, c.Put(t, "/api/documents/"+d.ID, map[string]any{"title": "Stale"}, caller, webtest.IfMatch(2)))
		}
	}
	return out
}

func TestGroups_OneDatabaseAnswersAlikeUnderEitherForm(t *testing.T) {
	callers := []string{alice, bob, carol, dave, erin, reporter, staff, engineeringStaff, financeStaff, onCall, frank, grace, backupAgent, hana, unknownID}
	db := integration.Database(t)
	seen := map[access.Form]map[string]exchange{}
	for _, form := range forms {
		s := integration.Start(t, local(db, under(form)...))
		seen[form] = answers(t, s, callers)
		stop(t, s)
	}
	for i, form := range forms {
		s := integration.Start(t, local(db, under(form)...))
		current := int64(i + 1)
		renamed := webtest.Decode[titled](t, s.Client().Put(t, "/api/documents/"+backupPlan, map[string]any{"title": "Backup plan " + string(form)}, as(frank), webtest.IfMatch(current)), http.StatusOK)
		if renamed.Version != current+1 {
			t.Errorf("%s: renamed = %+v, want version %d", form, renamed, current+1)
		}
		_ = s.Client().Put(t, "/api/documents/"+backupPlan, map[string]any{"title": "Refused"}, as(grace), webtest.IfMatch(current+1)).Problem(t, http.StatusNotFound)
		stop(t, s)
	}

	statuses := map[int]int{}
	for _, e := range seen[access.Recursive] {
		statuses[e.Status]++
	}
	if statuses[http.StatusOK] == 0 || statuses[http.StatusNotFound] == 0 || statuses[http.StatusPreconditionFailed] == 0 {
		t.Errorf("statuses = %v, want reads, refusals, and stale renames among them", statuses)
	}
	recursive, closure := seen[access.Recursive], seen[access.Closure]
	for key, want := range recursive {
		if got := closure[key]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: closure %+v, recursive %+v", key, got, want)
		}
	}
	if len(closure) != len(recursive) {
		t.Errorf("closure answered %d requests, recursive %d", len(closure), len(recursive))
	}
}

func TestGroups_TheSettingChoosesTheForm(t *testing.T) {
	db := integration.Database(t)
	stop(t, integration.Start(t, local(db)))
	const unpair = "DELETE FROM access_group_closure WHERE ancestor_id = '" + staff + "' AND descendant_id = '" + onCall + "'"
	if _, err := db.Pool.Exec(unpair); err != nil {
		t.Fatalf("%s: %v", unpair, err)
	}
	for form, status := range map[access.Form]int{access.Recursive: http.StatusOK, access.Closure: http.StatusNotFound} {
		s := integration.Start(t, integration.Options{Database: db, Env: under(form)})
		s.Client().Get(t, "/api/documents/"+handbook, as(frank)).Expect(t, status)
		stop(t, s)
	}
}
