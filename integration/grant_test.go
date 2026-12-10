//go:build integration

package integration_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type grant struct {
	SubjectID  string  `json:"subject_id"`
	Role       string  `json:"role"`
	ResourceID *string `json:"resource_id"`
}

func (g grant) String() string {
	on := "service-wide"
	if g.ResourceID != nil {
		on = *g.ResourceID
	}
	return g.SubjectID + " " + g.Role + " " + on
}

func grantPath(subject webtest.Header, role, resource string) string {
	path := "/api/grants/" + subject.Value + "/" + role
	if resource != "" {
		path += "?resource=" + resource
	}
	return path
}

func grantStrings(grants []grant) []string {
	out := make([]string, len(grants))
	for i, g := range grants {
		out[i] = g.String()
	}
	slices.Sort(out)
	return out
}

func storedGrants(t *testing.T, o *organization, where string) []string {
	t.Helper()
	out := texts(t, o.db, "SELECT subject_id::text || ' ' || role || ' ' || COALESCE(resource_id::text, 'service-wide') FROM access_grant "+where)
	slices.Sort(out)
	return out
}

func (o *organization) listsGrants(t *testing.T, caller webtest.Header, want []string) {
	t.Helper()
	byNumber := grantStrings(pagesByNumber[grant](t, o.client, caller, "/api/grants?sort=role", len(want)))
	byCursor := grantStrings(pagesByCursor[grant](t, o.client, caller, "/api/grants?sort=subject_id", len(want)))
	if !slices.Equal(byNumber, want) || !slices.Equal(byCursor, want) {
		t.Errorf("grants by number %v, by cursor %v, want %v", byNumber, byCursor, want)
	}
}

func TestGrants_AUnitsManagerGrantsBeneathItAndTheGranteeReadsOnTheNextRequest(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		manager := o.caller(t, access.Human, held{"administrator", "acme"})
		grantee, deputy := o.caller(t, access.Human), o.caller(t, access.Machine)

		c.Put(t, grantPath(grantee, "reader", o.id(t, "sales")), nil, manager).Expect(t, http.StatusNoContent)
		o.assertReads(t, grantee, []string{"sales", "west"}, []string{"forecast", "leads", "pipeline"})
		c.Put(t, grantPath(grantee, "reader", o.id(t, "runbook")), nil, manager).Expect(t, http.StatusNoContent)
		o.assertReads(t, grantee, []string{"sales", "west"}, []string{"forecast", "leads", "pipeline", "runbook"})

		c.Put(t, grantPath(deputy, "administrator", o.id(t, "ops")), nil, manager).Expect(t, http.StatusNoContent)
		c.Put(t, grantPath(grantee, "editor", o.id(t, "ops")), nil, deputy).Expect(t, http.StatusNoContent)
		o.assertReads(t, grantee, []string{"ops", "sales", "west"}, []string{"forecast", "leads", "pipeline", "runbook"})

		c.Delete(t, grantPath(grantee, "reader", o.id(t, "sales")), manager).Expect(t, http.StatusNoContent)
		o.assertReads(t, grantee, []string{"ops"}, []string{"runbook"})
		c.Delete(t, grantPath(grantee, "editor", o.id(t, "ops")), deputy).Expect(t, http.StatusNoContent)
		c.Delete(t, grantPath(grantee, "reader", o.id(t, "runbook")), manager).Expect(t, http.StatusNoContent)
		o.assertReads(t, grantee, nil, nil)
	})
}

func TestGrants_AUnitsManagerIsRefusedOutsideItAndConflictsWithinIt(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		manager := o.caller(t, access.Human, held{"administrator", "acme"})
		administrator := o.caller(t, access.Human, held{"administrator", everywhere})
		grantee := o.caller(t, access.Human, held{"reader", "sales"})
		before := storedGrants(t, o, "")

		for name, path := range map[string]string{
			"a root outside it":             grantPath(grantee, "reader", o.id(t, "globex")),
			"a document outside it":         grantPath(grantee, "reader", o.id(t, "charter")),
			"a resource that doesn't exist": grantPath(grantee, "reader", unknownID),
			"the service resource":          grantPath(grantee, "reader", access.ServiceResource),
			"a missing subject outside it":  grantPath(as(uuid.New().String()), "reader", o.id(t, "globex")),
			"a missing role outside it":     grantPath(grantee, "owner", o.id(t, "globex")),
		} {
			for _, method := range []string{"PUT", "DELETE"} {
				p := c.Do(t, method, path, nil, manager).Problem(t, http.StatusNotFound)
				if p.Detail != "" {
					t.Errorf("%s %s: detail = %q, want none, as for a resource that does not exist", method, name, p.Detail)
				}
			}
		}
		for _, method := range []string{"PUT", "DELETE"} {
			if p := c.Do(t, method, grantPath(grantee, "reader", ""), nil, manager).Problem(t, http.StatusForbidden); p.Detail != mayNotManage {
				t.Errorf("%s a service-wide grant: detail = %q, want %q", method, p.Detail, mayNotManage)
			}
		}

		for name, tc := range map[string]struct {
			method, path string
			caller       webtest.Header
			want         error
		}{
			"a missing subject":            {"PUT", grantPath(as(uuid.New().String()), "reader", o.id(t, "sales")), manager, access.ErrSubjectMissing},
			"a missing role":               {"PUT", grantPath(grantee, "owner", o.id(t, "sales")), manager, access.ErrRoleMissing},
			"a duplicate":                  {"PUT", grantPath(grantee, "reader", o.id(t, "sales")), manager, access.ErrGrantExists},
			"an absent grant":              {"DELETE", grantPath(grantee, "editor", o.id(t, "sales")), manager, access.ErrGrantMissing},
			"the service resource":         {"PUT", grantPath(grantee, "reader", access.ServiceResource), administrator, access.ErrTargetRefused},
			"an absent grant service-wide": {"DELETE", grantPath(grantee, "reader", ""), administrator, access.ErrGrantMissing},
		} {
			if p := c.Do(t, tc.method, tc.path, nil, tc.caller).Problem(t, http.StatusConflict); p.Detail != tc.want.Error() {
				t.Errorf("%s: detail = %q, want %q", name, p.Detail, tc.want)
			}
		}
		for _, path := range []string{
			"/api/grants/nope/reader?resource=" + o.id(t, "sales"),
			grantPath(grantee, "reader", "nope"),
			grantPath(grantee, "reader", "") + "?resource=",
		} {
			c.Do(t, "PUT", path, nil, manager).Expect(t, http.StatusBadRequest)
		}
		if got := storedGrants(t, o, ""); !slices.Equal(got, before) {
			t.Errorf("grants = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestGrants_TheListShowsTheGrantsOnWhatTheCallerManages(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		manager := o.caller(t, access.Human, held{"administrator", "acme"})
		administrator := o.caller(t, access.Human, held{"administrator", everywhere})
		grantee := o.caller(t, access.Human, held{"reader", "globex"}, held{"reader", everywhere})
		for _, on := range []string{"sales", "leads", "acme"} {
			c.Put(t, grantPath(grantee, "editor", o.id(t, on)), nil, manager).Expect(t, http.StatusNoContent)
		}

		inAcme := []string{}
		for _, name := range []string{"acme", "ops", "sales", "west", "forecast", "handbook", "leads", "pipeline", "runbook"} {
			inAcme = append(inAcme, "'"+o.id(t, name)+"'")
		}
		beneath := storedGrants(t, o, "WHERE resource_id IN ("+strings.Join(inAcme, ", ")+")")
		if len(beneath) != 4 {
			t.Fatalf("grants in acme = %v, want the manager's and the three it made", beneath)
		}
		o.listsGrants(t, manager, beneath)
		o.listsGrants(t, administrator, storedGrants(t, o, ""))

		serviceWide := storedGrants(t, o, "WHERE resource_id IS NULL")
		if got := grantStrings(pagesByNumber[grant](t, c, administrator, "/api/grants?resource_id[null]=&sort=subject_id", len(serviceWide))); !slices.Equal(got, serviceWide) {
			t.Errorf("the service-wide grants = %v, want %v", got, serviceWide)
		}
		filtered := webtest.Decode[web.Page[grant]](t, c.Get(t, "/api/grants?subject_id="+grantee.Value+"&role=editor&resource_id="+o.id(t, "sales"), manager), http.StatusOK)
		if got, want := grantStrings(filtered.Items), []string{grantee.Value + " editor " + o.id(t, "sales")}; !slices.Equal(got, want) || filtered.Total == nil || *filtered.Total != 1 {
			t.Errorf("the grantee's editor grant on sales = %+v, want %v", filtered, want)
		}
		for _, query := range []string{"resource_id=" + o.id(t, "globex"), "resource_id[null]="} {
			page := webtest.Decode[web.Page[grant]](t, c.Get(t, "/api/grants?"+query, manager), http.StatusOK)
			if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 {
				t.Errorf("%s as the manager = %+v, want an empty page", query, page)
			}
		}
		if p := c.Get(t, "/api/grants?subject_id[like]=0", administrator).Problem(t, http.StatusBadRequest); !strings.Contains(p.Detail, "like applies to a text field") {
			t.Errorf("a like filter on the subject: detail = %q", p.Detail)
		}

		for name, caller := range map[string]webtest.Header{
			"an operator":           o.caller(t, access.Human, held{"operator", everywhere}),
			"a reader":              o.caller(t, access.Human, held{"reader", everywhere}),
			"the grantee":           grantee,
			"an ID with no subject": as(uuid.New().String()),
		} {
			t.Run(name, func(t *testing.T) {
				page := webtest.Decode[web.Page[grant]](t, c.Get(t, "/api/grants", caller), http.StatusOK)
				if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 || page.More {
					t.Errorf("grants = %+v, want an empty page with a total of 0", page)
				}
				for _, method := range []string{"PUT", "DELETE"} {
					c.Do(t, method, grantPath(grantee, "reader", o.id(t, "sales")), nil, caller).Expect(t, http.StatusNotFound)
					c.Do(t, method, grantPath(grantee, "editor", o.id(t, "acme")), nil, caller).Expect(t, http.StatusNotFound)
					if p := c.Do(t, method, grantPath(grantee, "reader", ""), nil, caller).Problem(t, http.StatusForbidden); p.Detail != mayNotManage {
						t.Errorf("%s a service-wide grant: detail = %q, want %q", method, p.Detail, mayNotManage)
					}
				}
			})
		}
	})
}

func TestWarden_AUnitsManagerGrantsBeneathItsUnitAndOthersAreRefused(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		created := func(kind string) string {
			t.Helper()
			id, _ := strings.CutPrefix(strings.TrimSuffix(w.as(ivan).succeed(t, "access", "subject", "create", "--kind", kind), "\n"), "created "+kind+" ")
			return id
		}
		manager, newcomer := created("human"), created("human")

		if got, want := w.as(ivan).succeed(t, "access", "grant", "add", manager, "administrator", "--resource", engineering), `granted "administrator" to `+manager+" on "+engineering+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		if got, want := w.as(manager).succeed(t, "access", "grant", "add", newcomer, "reader", "--resource", storage), `granted "reader" to `+newcomer+" on "+storage+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		w.as(newcomer).assertReads(t, []string{storage}, []string{backupPlan})

		const add, remove = "warden access grant add: ", "warden access grant remove: "
		w.as(manager).refused(t, add+"404 Not Found", "access", "grant", "add", newcomer, "reader", "--resource", finance)
		w.as(manager).refused(t, add+"404 Not Found", "access", "grant", "add", newcomer, "reader", "--resource", northwind)
		w.as(manager).refused(t, add+"403 Forbidden: "+mayNotManage, "access", "grant", "add", newcomer, "reader")
		w.as(manager).refused(t, add+"409 Conflict: "+access.ErrGrantExists.Error(), "access", "grant", "add", newcomer, "reader", "--resource", storage)
		w.as(manager).refused(t, add+"409 Conflict: "+access.ErrRoleMissing.Error(), "access", "grant", "add", newcomer, "owner", "--resource", storage)
		w.as(manager).refused(t, remove+"409 Conflict: "+access.ErrGrantMissing.Error(), "access", "grant", "remove", newcomer, "editor", "--resource", storage)

		w.as(manager).refused(t, add+"404 Not Found", "access", "grant", "add", newcomer, "reader", "--resource", runbook)

		inEngineering := []string{engineering, platform, storage, roadmap, backupPlan}
		want := texts(t, w.db, "SELECT subject_id::text || ' ' || role || ' ' || resource_id::text FROM access_grant WHERE resource_id::text IN ('"+strings.Join(inEngineering, "','")+"')")
		slices.Sort(want)
		listed := printed[web.Page[grant]](t, w.as(manager).succeed(t, "access", "grant", "list", "--size", "100"))
		if got := grantStrings(listed.Items); !slices.Equal(got, want) || listed.Total == nil || *listed.Total != len(want) {
			t.Errorf("the manager's grants = %+v, want %v", listed, want)
		}
		unlabeled := texts(t, w.db, "SELECT subject_id::text || ' ' || role || ' ' || COALESCE(resource_id::text, 'service-wide') FROM access_grant WHERE resource_id IS NULL OR resource_id NOT IN (SELECT resource_id FROM access_resource_label)")
		slices.Sort(unlabeled)
		all := printed[web.Page[grant]](t, w.as(ivan).succeed(t, "access", "grant", "list", "--size", "100"))
		if got := grantStrings(all.Items); !slices.Equal(got, unlabeled) || all.Total == nil || *all.Total != len(unlabeled) {
			t.Errorf("Ivan's grants = %+v, want every grant but those on the labeled runbook and payroll, which he passes no label set of: %v", all, unlabeled)
		}
		w.as(ivan).refused(t, add+"404 Not Found", "access", "grant", "add", newcomer, "reader", "--resource", runbook)

		for _, caller := range []string{carol, bob} {
			w.as(caller).refused(t, add+"404 Not Found", "access", "grant", "add", newcomer, "reader", "--resource", storage)
			w.as(caller).refused(t, remove+"403 Forbidden: "+mayNotManage, "access", "grant", "remove", newcomer, "reader")
			page := printed[web.Page[grant]](t, w.as(caller).succeed(t, "access", "grant", "list"))
			if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 {
				t.Errorf("the grants as %s = %+v, want an empty page with a total of 0", caller, page)
			}
		}

		if got, want := w.as(manager).succeed(t, "access", "grant", "remove", newcomer, "reader", "--resource", storage), `revoked "reader" from `+newcomer+" on "+storage+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		w.as(newcomer).assertReads(t, nil, nil)
	})
}
