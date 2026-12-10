//go:build integration

package integration_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func (o *organization) grantsOn(t *testing.T, caller webtest.Header, title string, want []string) {
	t.Helper()
	page := webtest.Decode[web.Page[grant]](t, o.client.Get(t, "/api/grants?resource_id="+o.id(t, title), caller), http.StatusOK)
	if got := grantStrings(page.Items); !slices.Equal(got, want) || page.Total == nil || *page.Total != len(want) {
		t.Errorf("the grants on %s = %+v, want %v", title, page, want)
	}
}

func (o *organization) assertCannotChange(t *testing.T, caller webtest.Header, title string) {
	t.Helper()
	o.assertCannotLabel(t, caller, title)
	before := o.storedDocument(t, title)
	for _, version := range []int64{1, 2} {
		unknown := refused(t, o.rename(t, caller, unknownID, "refused", version), http.StatusNotFound)
		unknown.problem.Instance = "/api/documents/" + o.id(t, title)
		assertSameAnswer(t, refused(t, o.rename(t, caller, o.id(t, title), "refused", version), http.StatusNotFound), unknown)
	}
	if after := o.storedDocument(t, title); !slices.Equal(after, before) {
		t.Errorf("%s = %v, want it unchanged from %v", title, after, before)
	}
}

func TestManagement_ALabelNobodyHoldsHidesTheDocumentUntilAnAdministratorGivesItToALabeler(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		administrator := o.caller(t, access.Human, held{"administrator", everywhere})
		operator := o.caller(t, access.Human, held{"operator", everywhere})
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		reader := o.caller(t, access.Machine)
		newcomer := o.caller(t, access.Human)
		forecast := o.id(t, "forecast")

		allUnits := []string{"acme", "globex", "ops", "sales", "west"}
		allDocuments := []string{"charter", "forecast", "handbook", "leads", "pipeline", "runbook"}
		notForecast := []string{"charter", "handbook", "leads", "pipeline", "runbook"}
		inSales := []string{"sales", "west"}

		c.Put(t, grantPath(reader, "reader", forecast), nil, administrator).Expect(t, http.StatusNoContent)
		readerGrant := []string{reader.Value + " reader " + forecast}
		readsForecast := func() {
			t.Helper()
			o.assertReads(t, operator, allUnits, allDocuments)
			o.assertReads(t, labeler, inSales, []string{"forecast", "leads", "pipeline"})
			o.assertReads(t, reader, nil, []string{"forecast"})
			o.assertReads(t, administrator, nil, nil)
			o.grantsOn(t, administrator, "forecast", readerGrant)
		}
		readsForecast()

		c.Post(t, "/api/label-sets", labelSet{Name: "project", Mode: "any"}, administrator).Expect(t, http.StatusCreated)
		c.Post(t, "/api/labels", labelBody{Name: "apollo", Set: "project"}, administrator).Expect(t, http.StatusCreated)
		o.addLabel(t, labeler, forecast, "apollo").Expect(t, http.StatusNoContent)

		o.assertReads(t, operator, allUnits, notForecast)
		o.assertReads(t, labeler, inSales, []string{"leads", "pipeline"})
		o.assertReads(t, reader, nil, nil)
		o.assertReads(t, administrator, nil, nil)
		for _, caller := range []webtest.Header{operator, labeler, reader, administrator} {
			o.assertCannotChange(t, caller, "forecast")
		}
		o.grantsOn(t, administrator, "forecast", []string{})
		grants := storedGrants(t, o, "")
		for _, method := range []string{"PUT", "DELETE"} {
			for _, path := range []string{grantPath(reader, "reader", forecast), grantPath(newcomer, "reader", forecast), grantPath(labeler, "labeler", forecast)} {
				if p := c.Do(t, method, path, nil, administrator).Problem(t, http.StatusNotFound); p.Detail != "" {
					t.Errorf("%s %s: detail = %q, want none, as for a resource that does not exist", method, path, p.Detail)
				}
			}
		}
		if got := storedGrants(t, o, ""); !slices.Equal(got, grants) {
			t.Errorf("grants = %v, want them unchanged from %v", got, grants)
		}

		c.Put(t, grantPath(newcomer, "operator", ""), nil, administrator).Expect(t, http.StatusNoContent)
		c.Put(t, grantPath(newcomer, "administrator", ""), nil, administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, newcomer, allUnits, notForecast)
		o.assertCannotChange(t, newcomer, "forecast")
		o.grantsOn(t, newcomer, "forecast", []string{})
		c.Delete(t, grantPath(newcomer, "operator", ""), administrator).Expect(t, http.StatusNoContent)
		c.Delete(t, grantPath(newcomer, "administrator", ""), administrator).Expect(t, http.StatusNoContent)
		if got := o.storedLabels(t, "forecast"); !slices.Equal(got, []string{"apollo"}) {
			t.Fatalf("forecast's labels = %v, want apollo", got)
		}

		c.Put(t, heldLabel(administrator, "apollo"), nil, administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, administrator, nil, nil)
		o.grantsOn(t, administrator, "forecast", readerGrant)
		c.Put(t, grantPath(newcomer, "reader", forecast), nil, administrator).Expect(t, http.StatusNoContent)
		c.Delete(t, grantPath(newcomer, "reader", forecast), administrator).Expect(t, http.StatusNoContent)

		c.Put(t, heldLabel(labeler, "apollo"), nil, administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, labeler, inSales, []string{"forecast", "leads", "pipeline"})
		o.assertReads(t, operator, allUnits, notForecast)
		o.removeLabel(t, labeler, forecast, "apollo").Expect(t, http.StatusNoContent)
		if got := o.storedLabels(t, "forecast"); len(got) != 0 {
			t.Errorf("forecast's labels = %v, want none", got)
		}
		readsForecast()
	})
}

func TestWarden_TheDemoAdministratorGivesBackADocumentALabelNobodyHeldHid(t *testing.T) {
	everyDocument := []string{handbook, roadmap, runbook, backupPlan, budget, payroll}
	readers := map[string][]string{
		bob:      {budget},
		carol:    {handbook, roadmap, runbook, backupPlan, budget},
		dave:     {handbook, roadmap, backupPlan, budget},
		reporter: {budget},
		frank:    everyDocument,
		grace:    {handbook, budget, payroll},
		hana:     {budget, payroll},
	}
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		reads := func(caller string, documents []string) {
			t.Helper()
			want := only(demoDocuments, func(d titled) bool { return slices.Contains(documents, d.ID) })
			listed := printed[web.Page[titled]](t, w.as(caller).succeed(t, "document", "list", "--sort", "id", "--size", "100"))
			if !slices.Equal(listed.Items, want) || listed.Total == nil || *listed.Total != len(want) {
				t.Errorf("the documents as %s = %+v, want %+v", caller, listed, want)
			}
			if !slices.Contains(documents, budget) {
				w.refused(t, documentUnknown, "document", "get", budget)
				return
			}
			if got := printed[titled](t, w.succeed(t, "document", "get", budget)); got != demoDocuments[4] {
				t.Errorf("Budget as %s = %+v, want %+v", caller, got, demoDocuments[4])
			}
		}
		everyoneReads := func(hidden bool) {
			t.Helper()
			for caller, documents := range readers {
				if hidden {
					documents = only(documents, func(id string) bool { return id != budget })
				}
				reads(caller, documents)
			}
		}
		grantsOnBudget := func(caller string, want []string) {
			t.Helper()
			page := printed[web.Page[grant]](t, w.as(caller).succeed(t, "access", "grant", "list", "--filter", "resource_id="+budget))
			if got := grantStrings(page.Items); !slices.Equal(got, want) || page.Total == nil || *page.Total != len(want) {
				t.Errorf("the grants on Budget as %s = %+v, want %v", caller, page, want)
			}
		}
		bobsGrant := []string{bob + " reader " + budget}
		const (
			grantAdd    = "warden access grant add: 404 Not Found"
			labelAdd    = "warden document label add: 404 Not Found"
			labelRemove = "warden document label remove: 404 Not Found"
		)

		everyoneReads(false)
		grantsOnBudget(ivan, bobsGrant)
		w.as(ivan).succeed(t, "access", "label-set", "create", "--name", "project", "--mode", "any")
		w.as(ivan).succeed(t, "access", "label", "create", "--name", "apollo", "--set", "project")
		if got, want := w.as(hana).succeed(t, "document", "label", "add", budget, "apollo"), "added label \"apollo\" to document "+budget+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}

		everyoneReads(true)
		grantsOnBudget(ivan, []string{})
		w.as(ivan).refused(t, grantAdd, "access", "grant", "add", erin, "reader", "--resource", budget)
		w.as(ivan).refused(t, "warden access grant remove: 404 Not Found", "access", "grant", "remove", bob, "reader", "--resource", budget)
		for _, caller := range []string{carol, hana, ivan} {
			w.as(caller).refused(t, labelRemove, "document", "label", "remove", budget, "apollo")
			w.as(caller).refused(t, labelAdd, "document", "label", "add", budget, "hr")
		}
		w.as(carol).refused(t, renameUnknown, "document", "rename", budget, "--version", "1", "--title", "Refused")

		w.as(ivan).succeed(t, "access", "grant", "add", erin, "operator")
		w.as(ivan).succeed(t, "access", "grant", "add", hana, "operator")
		reads(erin, []string{handbook, roadmap, backupPlan})
		reads(hana, []string{handbook, roadmap, backupPlan, payroll})
		w.as(hana).refused(t, labelRemove, "document", "label", "remove", budget, "apollo")
		w.as(ivan).succeed(t, "access", "grant", "remove", erin, "operator")
		w.as(ivan).succeed(t, "access", "grant", "remove", hana, "operator")
		everyoneReads(true)

		if got, want := w.as(ivan).succeed(t, "access", "subject", "label", "add", ivan, "apollo"), "added label \"apollo\" to subject "+ivan+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		grantsOnBudget(ivan, bobsGrant)
		w.as(ivan).refused(t, documentUnknown, "document", "get", budget)
		w.as(ivan).succeed(t, "access", "subject", "label", "add", hana, "apollo")
		reads(hana, []string{budget, payroll})
		if got, want := w.as(hana).succeed(t, "document", "label", "remove", budget, "apollo"), "removed label \"apollo\" from document "+budget+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		everyoneReads(false)
		grantsOnBudget(ivan, bobsGrant)
	})
}
