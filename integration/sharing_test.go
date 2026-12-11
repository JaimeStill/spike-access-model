//go:build integration

package integration_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	shareAdd    = "warden document share add: "
	shareRemove = "warden document share remove: "
)

func sharePath(id string, grantee webtest.Header, role string) string {
	return "/api/documents/" + id + "/shares/" + grantee.Value + "/" + url.PathEscape(role)
}

func (o *organization) share(t *testing.T, method string, caller webtest.Header, title string, grantee webtest.Header, role string) *webtest.Response {
	t.Helper()
	return o.client.Do(t, method, sharePath(o.id(t, title), grantee, role), nil, caller)
}

func (o *organization) assertShared(t *testing.T, method string, caller webtest.Header, title string, grantee webtest.Header, role string) {
	t.Helper()
	if r := o.share(t, method, caller, title, grantee, role); r.Status != http.StatusNoContent || len(r.Body) != 0 {
		t.Errorf("%s %s %s %s: answer = %d %s, want 204 and no body", method, title, grantee.Value, role, r.Status, r.Body)
	}
}

func (o *organization) assertShareProblem(t *testing.T, method string, caller webtest.Header, title string, grantee webtest.Header, role string, status int, detail string) {
	t.Helper()
	grants := storedGrants(t, o, "")
	if p := o.share(t, method, caller, title, grantee, role).Problem(t, status); p.Detail != detail {
		t.Errorf("%s %s %s %s: detail = %q, want %q", method, title, grantee.Value, role, p.Detail, detail)
	}
	if got := storedGrants(t, o, ""); !slices.Equal(got, grants) {
		t.Errorf("%s %s %s %s: grants = %v, want them unchanged from %v", method, title, grantee.Value, role, got, grants)
	}
}

func (o *organization) assertCannotShare(t *testing.T, caller webtest.Header, id string, grantees []webtest.Header) {
	t.Helper()
	grants := storedGrants(t, o, "")
	for _, method := range []string{"PUT", "DELETE"} {
		for _, grantee := range grantees {
			for _, role := range []string{"reader", "editor", "operator", "labeler", "administrator", "unknown"} {
				path := sharePath(id, grantee, role)
				unknown := refused(t, o.client.Do(t, method, sharePath(unknownID, grantee, role), nil, caller), http.StatusNotFound)
				unknown.problem.Instance = path
				assertSameAnswer(t, refused(t, o.client.Do(t, method, path, nil, caller), http.StatusNotFound), unknown)
			}
		}
	}
	if got := storedGrants(t, o, ""); !slices.Equal(got, grants) {
		t.Errorf("grants = %v, want them unchanged from %v", got, grants)
	}
}

func TestSharing_TheGranteeReadsFromTheNextRequestUntilARevoke(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		editor := o.caller(t, access.Human, held{"editor", "sales"})
		operator := o.caller(t, access.Human, held{"operator", everywhere})
		person, machine := o.caller(t, access.Human), o.caller(t, access.Machine)
		group, member := o.caller(t, access.Group), o.caller(t, access.Human)
		o.changeMembership(t, (*access.Store).AddMembership, group, member)

		for _, grantee := range []webtest.Header{person, machine, member} {
			o.assertReads(t, grantee, nil, nil)
		}
		o.assertShared(t, "PUT", editor, "forecast", person, "reader")
		o.assertShared(t, "PUT", editor, "leads", machine, "editor")
		o.assertShared(t, "PUT", operator, "runbook", group, "reader")
		o.assertReads(t, person, nil, []string{"forecast"})
		o.assertReads(t, machine, nil, []string{"leads"})
		o.assertReads(t, member, nil, []string{"runbook"})
		o.rename(t, machine, o.id(t, "leads"), "Leads", 1).Expect(t, http.StatusOK)

		o.assertShared(t, "DELETE", operator, "forecast", person, "reader")
		o.assertShared(t, "DELETE", editor, "leads", machine, "editor")
		o.assertShared(t, "DELETE", operator, "runbook", group, "reader")
		for _, grantee := range []webtest.Header{person, machine, member} {
			o.assertReads(t, grantee, nil, nil)
		}
		if got := storedGrants(t, o, "WHERE role IN ('reader', 'editor') AND subject_id IN ('"+person.Value+"', '"+machine.Value+"', '"+group.Value+"')"); len(got) != 0 {
			t.Errorf("the grantees' grants = %v, want none", got)
		}
	})
}

func TestSharing_ACallerWhoMayNotShareGets404AndWritesNothing(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		reader := o.caller(t, access.Human, held{"reader", "sales"})
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		elsewhere := o.caller(t, access.Human, held{"editor", "globex"})
		nobody := o.caller(t, access.Machine)
		editor := o.caller(t, access.Human, held{"editor", "sales"})
		grantee := o.caller(t, access.Human)
		o.assertShared(t, "PUT", editor, "forecast", grantee, "reader")
		grantees := []webtest.Header{grantee, o.caller(t, access.Human), as(unknownID)}

		for _, caller := range []webtest.Header{reader, labeler, elsewhere, nobody} {
			o.assertCannotShare(t, caller, o.id(t, "forecast"), grantees)
		}
		o.assertCannotShare(t, editor, o.id(t, "sales"), grantees)
		o.assertCannotShare(t, asCaller, o.id(t, "acme"), grantees)
		o.assertReads(t, grantee, nil, []string{"forecast"})
	})
}

func TestSharing_ARoleASharerMayNotGiveIs403(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		editor := o.caller(t, access.Human, held{"editor", "sales"})
		grantee := o.caller(t, access.Human, held{"labeler", "forecast"})
		stranger := o.caller(t, access.Human)
		roleRefused := access.ErrRoleRefused.Error()

		for _, sharer := range []webtest.Header{editor, asCaller} {
			for _, role := range []string{"labeler", "operator", "administrator", "unknown", documentsOnly} {
				for _, method := range []string{"PUT", "DELETE"} {
					o.assertShareProblem(t, method, sharer, "forecast", grantee, role, http.StatusForbidden, roleRefused)
					o.assertShareProblem(t, method, sharer, "forecast", stranger, role, http.StatusForbidden, roleRefused)
				}
			}
		}
		o.assertReads(t, stranger, nil, nil)
	})
}

func TestSharing_AConflictIs409AndWritesNothing(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		editor := o.caller(t, access.Human, held{"editor", "sales"})
		grantee := o.caller(t, access.Human)

		o.assertShareProblem(t, "PUT", editor, "forecast", as(unknownID), "reader", http.StatusConflict, access.ErrSubjectMissing.Error())
		o.assertShareProblem(t, "DELETE", editor, "forecast", grantee, "reader", http.StatusConflict, access.ErrGrantMissing.Error())
		o.assertShared(t, "PUT", editor, "forecast", grantee, "reader")
		o.assertShareProblem(t, "PUT", editor, "forecast", grantee, "reader", http.StatusConflict, access.ErrGrantExists.Error())
		o.assertShareProblem(t, "DELETE", editor, "forecast", grantee, "editor", http.StatusConflict, access.ErrGrantMissing.Error())
		o.assertShareProblem(t, "DELETE", editor, "pipeline", grantee, "reader", http.StatusConflict, access.ErrGrantMissing.Error())
		o.assertShared(t, "DELETE", editor, "forecast", grantee, "reader")
		o.assertShareProblem(t, "DELETE", editor, "forecast", grantee, "reader", http.StatusConflict, access.ErrGrantMissing.Error())
		o.assertReads(t, grantee, nil, nil)
	})
}

func TestSharing_ARevokeLeavesTheUnitAndGroupPathsInPlace(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		editor := o.caller(t, access.Human, held{"editor", "sales"})
		group := o.caller(t, access.Group, held{"reader", "pipeline"})
		grantee := o.caller(t, access.Human, held{"reader", "west"})
		o.changeMembership(t, (*access.Store).AddMembership, group, grantee)
		reaches := []string{"leads", "pipeline"}
		o.assertReads(t, grantee, []string{"west"}, reaches)

		for _, title := range reaches {
			o.assertShared(t, "PUT", editor, title, grantee, "reader")
			o.assertShared(t, "DELETE", editor, title, grantee, "reader")
		}
		o.assertReads(t, grantee, []string{"west"}, reaches)
	})
}

func TestWarden_AliceSharesRoadmapWithHanaAcrossUnits(t *testing.T) {
	w := openDemo(t)
	hanaReads := only(demoDocuments, func(d titled) bool { return slices.Contains([]string{budget, payroll}, d.ID) })
	withRoadmap := only(demoDocuments, func(d titled) bool { return slices.Contains([]string{roadmap, budget, payroll}, d.ID) })
	lists := func(want []titled) {
		t.Helper()
		listed := printed[web.Page[titled]](t, w.as(hana).succeed(t, "document", "list", "--sort", "id", "--size", "100"))
		if !slices.Equal(listed.Items, want) || listed.Total == nil || *listed.Total != len(want) {
			t.Errorf("the documents as Hana = %+v, want %+v", listed, want)
		}
	}

	lists(hanaReads)
	w.as(hana).refused(t, documentUnknown, "document", "get", roadmap)
	if got := w.as(alice).succeed(t, "document", "share", "add", roadmap, hana, "reader"); got != "shared document "+roadmap+" with "+hana+" as \"reader\"\n" {
		t.Errorf("stdout = %q, want one line naming the share", got)
	}
	lists(withRoadmap)
	if got := printed[titled](t, w.as(hana).succeed(t, "document", "get", roadmap)); got != demoDocuments[1] {
		t.Errorf("Roadmap as Hana = %+v, want %+v", got, demoDocuments[1])
	}
	w.as(hana).refused(t, shareAdd+"404 Not Found", "document", "share", "add", roadmap, bob, "reader")

	if got := w.as(alice).succeed(t, "document", "share", "remove", roadmap, hana, "reader"); got != "revoked \"reader\" on document "+roadmap+" from "+hana+"\n" {
		t.Errorf("stdout = %q, want one line naming the revoke", got)
	}
	lists(hanaReads)
	w.as(hana).refused(t, documentUnknown, "document", "get", roadmap)
}

func TestWarden_AShareRefusesWhatItMayNotDo(t *testing.T) {
	w := openDemo(t)
	w.as(hana).refused(t, shareAdd+"404 Not Found", "document", "share", "add", payroll, bob, "reader")
	w.as(alice).refused(t, shareAdd+"404 Not Found", "document", "share", "add", engineering, hana, "reader")
	w.as(alice).refused(t, shareRemove+"404 Not Found", "document", "share", "remove", unknownID, hana, "reader")
	w.as(alice).refused(t, shareAdd+"403 Forbidden: "+access.ErrRoleRefused.Error(), "document", "share", "add", roadmap, hana, "labeler")
	w.as(alice).refused(t, shareRemove+"403 Forbidden: "+access.ErrRoleRefused.Error(), "document", "share", "remove", roadmap, hana, "nope")
	w.as(alice).refused(t, shareAdd+"409 Conflict: "+access.ErrSubjectMissing.Error(), "document", "share", "add", roadmap, unknownID, "reader")
	w.as(alice).refused(t, shareRemove+"409 Conflict: "+access.ErrGrantMissing.Error(), "document", "share", "remove", roadmap, hana, "reader")
}

func TestWarden_AShareDoesNotLiftPayrollsLabels(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		bobReads := only(demoDocuments, func(d titled) bool { return d.ID == budget })
		withPayroll := only(demoDocuments, func(d titled) bool { return d.ID == budget || d.ID == payroll })
		lists := func(want []titled) {
			t.Helper()
			listed := printed[web.Page[titled]](t, w.as(bob).succeed(t, "document", "list", "--sort", "id", "--size", "100"))
			if !slices.Equal(listed.Items, want) || listed.Total == nil || *listed.Total != len(want) {
				t.Errorf("the documents as Bob = %+v, want %+v", listed, want)
			}
		}

		w.as(ivan).succeed(t, "access", "grant", "add", grace, "editor", "--resource", finance)
		w.as(grace).succeed(t, "document", "share", "add", payroll, bob, "editor")
		lists(bobReads)
		w.as(bob).refused(t, documentUnknown, "document", "get", payroll)
		w.as(bob).refused(t, renameUnknown, "document", "rename", payroll, "--version", "1", "--title", "Bob's")
		w.as(bob).refused(t, shareAdd+"404 Not Found", "document", "share", "add", payroll, hana, "reader")
		w.as(bob).refused(t, "warden document label remove: 404 Not Found", "document", "label", "remove", payroll, "hr")

		for _, label := range []string{"hr", "finance"} {
			w.as(ivan).succeed(t, "access", "subject", "label", "add", bob, label)
		}
		lists(withPayroll)
		if got := printed[titled](t, w.as(bob).succeed(t, "document", "get", payroll)); got.ID != payroll {
			t.Errorf("Payroll as Bob = %+v, want it", got)
		}
	})
}

func TestEvents_EachShareAndRevokeEmitsOneGrantEvent(t *testing.T) {
	w := openDemo(t)
	const prefix = "spike.access."
	g, _ := strings.CutPrefix(strings.TrimSuffix(w.as(ivan).succeed(t, "access", "subject", "create", "--kind", "human"), "\n"), "created human ")
	marked := w.follow(t, is(prefix+"subject.created", g), "--type", prefix+"subject.created")
	marker := marked[len(marked)-1]

	w.as(bob).refused(t, shareAdd+"404 Not Found", "document", "share", "add", roadmap, g, "reader")
	w.as(alice).refused(t, shareAdd+"403 Forbidden: "+access.ErrRoleRefused.Error(), "document", "share", "add", roadmap, g, "operator")
	w.as(alice).succeed(t, "document", "share", "add", roadmap, g, "reader")
	w.as(alice).refused(t, shareAdd+"409 Conflict: "+access.ErrGrantExists.Error(), "document", "share", "add", roadmap, g, "reader")
	w.as(carol).succeed(t, "document", "share", "remove", roadmap, g, "reader")
	w.as(alice).refused(t, shareRemove+"409 Conflict: "+access.ErrGrantMissing.Error(), "document", "share", "remove", roadmap, g, "reader")
	w.as(alice).succeed(t, "document", "share", "add", roadmap, g, "editor")
	w.as(alice).succeed(t, "document", "share", "remove", roadmap, g, "editor")

	last := func(e followed) bool {
		return is(prefix+"grant.removed", g)(e) && strings.Contains(string(e.Data), `"role":"editor"`)
	}
	mine := only(w.follow(t, last, "--after", marker.cursor), func(e followed) bool { return e.Sub == g })
	want := []struct{ typ, caller, role string }{
		{"grant.added", alice, "reader"},
		{"grant.removed", carol, "reader"},
		{"grant.added", alice, "editor"},
		{"grant.removed", alice, "editor"},
	}
	if len(mine) != len(want) {
		t.Fatalf("the events about %s = %d, want one for each share and revoke that succeeded, %d:\n%s", g, len(mine), len(want), lines(mine))
	}
	for i, e := range mine {
		assertEvent(t, e, prefix+want[i].typ, g, want[i].caller, eventData("subject_id", g, "role", want[i].role, "resource_id", roadmap))
	}
}
