//go:build integration

package integration_test

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-core/process"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	ivan = "5eed0001-0000-4000-8000-000000000015"

	mayNotManage = "the caller may not manage access"
)

type subject struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

type managed struct {
	db                              *pgtest.Database
	service                         *integration.Service
	administrator, operator, reader webtest.Header
}

func manageUnder(t *testing.T, form access.Form) *managed {
	t.Helper()
	db := integration.Database(t)
	m := &managed{db: db, service: integration.Start(t, integration.Options{Database: db, Env: under(form)})}
	administrators, member := uuid.New(), uuid.New()
	addSubject(t, db, access.Subject{ID: administrators, Kind: access.Group}, access.Grant{SubjectID: administrators, Role: "administrator"})
	addSubject(t, db, access.Subject{ID: member, Kind: access.Human})
	sess := db.Session()
	_, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, access.New(sess.Dialect(), form).AddMembership(t.Context(), tx, access.Membership{GroupID: administrators, MemberID: member})
	}, nil)
	if err != nil {
		t.Fatalf("make the member an administrator: %v", err)
	}
	m.administrator = as(member.String())
	m.operator = callerWith(t, db, "operator")
	m.reader = callerWith(t, db, "reader")
	return m
}

func callerWith(t *testing.T, db *pgtest.Database, role string) webtest.Header {
	t.Helper()
	id := uuid.New()
	addSubject(t, db, access.Subject{ID: id, Kind: access.Human}, access.Grant{SubjectID: id, Role: role})
	return as(id.String())
}

func (m *managed) subjects(t *testing.T) []string {
	t.Helper()
	return texts(t, m.db, "SELECT id::text FROM access_subject ORDER BY id")
}

func listedIDs(subjects []subject) []string {
	out := make([]string, len(subjects))
	for i, s := range subjects {
		out[i] = s.ID
	}
	return out
}

func TestManagement_AnAdministratorCreatesEachKindAndListsThem(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		m := manageUnder(t, form)
		c := m.service.Client()
		var groups []string
		for _, kind := range []string{"human", "machine", "group"} {
			created := webtest.Decode[subject](t, c.Post(t, "/api/subjects", map[string]string{"kind": kind}, m.administrator), http.StatusCreated)
			id, err := uuid.Parse(created.ID)
			if err != nil || created.Kind != kind || id[6]>>4 != 7 {
				t.Errorf("created = %+v, want a %s under a UUIDv7", created, kind)
			}
			if !slices.Contains(m.subjects(t), created.ID) {
				t.Errorf("the %s %s was not stored", kind, created.ID)
			}
			if kind == "group" {
				groups = append(groups, created.ID)
			}
		}

		all := m.subjects(t)
		if got := listedIDs(pagesByNumber[subject](t, c, m.administrator, "/api/subjects?sort=id", len(all))); !slices.Equal(got, all) {
			t.Errorf("listed by number = %v, want %v", got, all)
		}
		if got := listedIDs(pagesByCursor[subject](t, c, m.administrator, "/api/subjects?sort=id", len(all))); !slices.Equal(got, all) {
			t.Errorf("listed by cursor = %v, want %v", got, all)
		}
		groups = append(groups, texts(t, m.db, "SELECT id::text FROM access_subject WHERE kind = 'group' AND id::text NOT IN ('"+strings.Join(groups, "','")+"')")...)
		slices.Sort(groups)
		if got := listedIDs(pagesByNumber[subject](t, c, m.administrator, "/api/subjects?kind=group&sort=id", len(groups))); !slices.Equal(got, groups) {
			t.Errorf("groups = %v, want %v", got, groups)
		}

		for _, kind := range []string{"robot", ""} {
			if p := c.Post(t, "/api/subjects", map[string]string{"kind": kind}, m.administrator).Problem(t, http.StatusBadRequest); p.Detail != access.ErrKindRefused.Error() {
				t.Errorf("kind %q: detail = %q, want %q", kind, p.Detail, access.ErrKindRefused)
			}
		}
		if p := c.Get(t, "/api/subjects?id[like]=0", m.administrator).Problem(t, http.StatusBadRequest); !strings.Contains(p.Detail, "like applies to a text field") {
			t.Errorf("a like filter on the ID: detail = %q", p.Detail)
		}
		if got := m.subjects(t); !slices.Equal(got, all) {
			t.Errorf("subjects = %v, want the refusals to add none to %v", got, all)
		}
	})
}

func TestManagement_AnOperatorAndAReaderAreRefusedAndListNothing(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		m := manageUnder(t, form)
		c := m.service.Client()
		before := m.subjects(t)
		for name, caller := range map[string]webtest.Header{
			"an operator":           m.operator,
			"a reader":              m.reader,
			"an ID with no subject": as(uuid.New().String()),
		} {
			t.Run(name, func(t *testing.T) {
				for _, kind := range []string{"human", "robot"} {
					if p := c.Post(t, "/api/subjects", map[string]string{"kind": kind}, caller).Problem(t, http.StatusForbidden); p.Detail != mayNotManage {
						t.Errorf("kind %q: detail = %q, want %q", kind, p.Detail, mayNotManage)
					}
				}
				page := webtest.Decode[web.Page[subject]](t, c.Get(t, "/api/subjects", caller), http.StatusOK)
				if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 || page.More {
					t.Errorf("list = %+v, want an empty page with a total of 0", page)
				}
			})
		}
		if got := m.subjects(t); !slices.Equal(got, before) {
			t.Errorf("subjects = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestWarden_TheDemoAdministratorManagesSubjectsAndOthersAreRefused(t *testing.T) {
	w := openDemo(t)
	before := len(texts(t, w.db, "SELECT id::text FROM access_subject"))

	for _, args := range [][]string{
		{"access", "subject", "create", "--kind", "human"},
		{"access", "subject", "create", "--kind", "machine"},
		{"access", "subject", "create", "--kind", "group"},
		{"access", "group", "create"},
	} {
		line := w.as(ivan).succeed(t, args...)
		kind := "group"
		if args[1] == "subject" {
			kind = args[4]
		}
		id, valid := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "created "+kind+" ")
		if parsed, err := uuid.Parse(id); !valid || err != nil || parsed[6]>>4 != 7 {
			t.Errorf("stdout = %q, want the created %s's UUIDv7", line, kind)
		}
	}

	all := printed[web.Page[subject]](t, w.as(ivan).succeed(t, "access", "subject", "list", "--size", "100"))
	if all.Total == nil || *all.Total != before+4 || len(all.Items) != before+4 {
		t.Errorf("subject list = %+v, want the %d subjects", all, before+4)
	}
	groups := printed[web.Page[subject]](t, w.as(ivan).succeed(t, "access", "group", "list", "--size", "100"))
	kinds := printed[web.Page[subject]](t, w.as(ivan).succeed(t, "access", "subject", "list", "--kind", "group", "--size", "100"))
	if want := len(texts(t, w.db, "SELECT id::text FROM access_subject WHERE kind = 'group'")); groups.Total == nil || *groups.Total != want || !slices.Equal(groups.Items, kinds.Items) {
		t.Errorf("group list = %+v and subject list --kind group = %+v, want the %d groups in both", groups, kinds, want)
	}

	for _, caller := range []string{carol, bob} {
		w.as(caller).refused(t, "warden access subject create: 403 Forbidden: "+mayNotManage, "access", "subject", "create", "--kind", "human")
		w.as(caller).refused(t, "warden access group create: 403 Forbidden: "+mayNotManage, "access", "group", "create")
		for _, list := range [][]string{{"access", "subject", "list"}, {"access", "group", "list"}} {
			page := printed[web.Page[subject]](t, w.as(caller).succeed(t, list...))
			if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 {
				t.Errorf("%s as %s = %+v, want an empty page with a total of 0", list, caller, page)
			}
		}
	}
	if after := len(texts(t, w.db, "SELECT id::text FROM access_subject")); after != before+4 {
		t.Errorf("subjects = %d, want the %d before and the 4 Ivan created", after, before)
	}

	res := w.as(ivan).run(t, "access", "subject", "create", "--kind", "person")
	if res.Code != process.ExitUsage || !strings.Contains(res.Stderr, `--kind "person" is not human, machine, or group`) {
		t.Errorf("an unknown kind = %+v, want a usage error that sends nothing", res)
	}
}

func membersOf(group string) string { return "/api/subjects/" + group + "/members" }

func membership(group, member string) string { return membersOf(group) + "/" + member }

func (o *organization) nested(t *testing.T, ancestor, descendant string) bool {
	t.Helper()
	return len(texts(t, o.db, "SELECT ancestor_id::text FROM access_group_closure WHERE ancestor_id = '"+ancestor+"' AND descendant_id = '"+descendant+"'")) == 1
}

func TestManagement_AnAdministratorNestsGroupsAndAddsPeople(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		administrator := o.caller(t, access.Human, held{"administrator", everywhere})
		outer := o.caller(t, access.Group, held{"reader", "sales"}).Value
		created := func(kind string) string {
			t.Helper()
			return webtest.Decode[subject](t, c.Post(t, "/api/subjects", map[string]string{"kind": kind}, administrator), http.StatusCreated).ID
		}
		inner := created("group")
		person := created("human")
		others := []string{created("human"), created("machine"), created("human")}

		for _, path := range []string{membership(outer, inner), membership(inner, person)} {
			c.Put(t, path, nil, administrator).Expect(t, http.StatusNoContent)
		}
		if !o.nested(t, outer, inner) {
			t.Error("the group closure lacks the outer group over the inner")
		}
		o.assertReads(t, as(person), []string{"sales", "west"}, []string{"forecast", "leads", "pipeline"})

		for _, other := range others {
			c.Put(t, membership(inner, other), nil, administrator).Expect(t, http.StatusNoContent)
		}
		want := append([]string{person}, others...)
		slices.Sort(want)
		if got := listedIDs(pagesByNumber[subject](t, c, administrator, membersOf(inner)+"?sort=id", len(want))); !slices.Equal(got, want) {
			t.Errorf("members by number = %v, want %v", got, want)
		}
		if got := listedIDs(pagesByCursor[subject](t, c, administrator, membersOf(inner)+"?sort=id", len(want))); !slices.Equal(got, want) {
			t.Errorf("members by cursor = %v, want %v", got, want)
		}
		if got := listedIDs(pagesByNumber[subject](t, c, administrator, membersOf(outer)+"?kind=group", 1)); !slices.Equal(got, []string{inner}) {
			t.Errorf("the outer group's members = %v, want the inner group", got)
		}

		for name, tc := range map[string]struct {
			method, path string
			want         error
		}{
			"a cycle":                 {"PUT", membership(inner, outer), access.ErrCycleRefused},
			"a group in itself":       {"PUT", membership(inner, inner), access.ErrCycleRefused},
			"a group that is a human": {"PUT", membership(person, others[0]), access.ErrGroupRefused},
			"a missing group":         {"PUT", membership(uuid.New().String(), person), access.ErrGroupRefused},
			"a missing member":        {"PUT", membership(inner, uuid.New().String()), access.ErrSubjectMissing},
			"a duplicate":             {"PUT", membership(inner, person), access.ErrMembershipExists},
			"an absent membership":    {"DELETE", membership(outer, person), access.ErrMembershipMissing},
		} {
			if p := c.Do(t, tc.method, tc.path, nil, administrator).Problem(t, http.StatusConflict); p.Detail != tc.want.Error() {
				t.Errorf("%s: detail = %q, want %q", name, p.Detail, tc.want)
			}
		}
		for _, request := range []struct{ method, path string }{
			{"PUT", membership("nope", person)},
			{"DELETE", membership(inner, "nope")},
			{"GET", membersOf("nope")},
		} {
			c.Do(t, request.method, request.path, nil, administrator).Expect(t, http.StatusBadRequest)
		}
		for name, group := range map[string]string{"a group that does not exist": uuid.New().String(), "a subject that is not a group": person} {
			page := webtest.Decode[web.Page[subject]](t, c.Get(t, membersOf(group), administrator), http.StatusOK)
			if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 {
				t.Errorf("the members of %s = %+v, want an empty page with a total of 0", name, page)
			}
		}

		c.Delete(t, membership(outer, inner), administrator).Expect(t, http.StatusNoContent)
		if o.nested(t, outer, inner) {
			t.Error("the group closure keeps the outer group over the inner after the removal")
		}
		o.assertReads(t, as(person), nil, nil)
	})
}

func TestManagement_AnOperatorAndAReaderChangeNoMembershipAndListNoMember(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		group := o.caller(t, access.Group, held{"reader", "sales"}).Value
		member, outsider := o.caller(t, access.Human).Value, o.caller(t, access.Human).Value
		o.changeMembership(t, (*access.Store).AddMembership, as(group), as(member))
		before := texts(t, o.db, "SELECT group_id::text || member_id::text FROM access_membership ORDER BY 1")

		for name, caller := range map[string]webtest.Header{
			"an operator":           o.caller(t, access.Human, held{"operator", everywhere}),
			"a reader":              o.caller(t, access.Human, held{"reader", everywhere}),
			"a member of the group": as(member),
		} {
			t.Run(name, func(t *testing.T) {
				for _, request := range []struct{ method, path string }{
					{"PUT", membership(group, outsider)},
					{"PUT", membership(group, member)},
					{"PUT", membership(group, group)},
					{"PUT", membership(member, outsider)},
					{"DELETE", membership(group, member)},
					{"DELETE", membership(group, outsider)},
				} {
					if p := c.Do(t, request.method, request.path, nil, caller).Problem(t, http.StatusForbidden); p.Detail != mayNotManage {
						t.Errorf("%s %s: detail = %q, want %q", request.method, request.path, p.Detail, mayNotManage)
					}
				}
				page := webtest.Decode[web.Page[subject]](t, c.Get(t, membersOf(group), caller), http.StatusOK)
				if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 || page.More {
					t.Errorf("members = %+v, want an empty page with a total of 0", page)
				}
			})
		}
		if got := texts(t, o.db, "SELECT group_id::text || member_id::text FROM access_membership ORDER BY 1"); !slices.Equal(got, before) {
			t.Errorf("memberships = %v, want them unchanged from %v", got, before)
		}
	})
}

func TestWarden_TheDemoAdministratorManagesMembersAndOthersAreRefused(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		documents := func(caller string) []titled {
			t.Helper()
			return printed[web.Page[titled]](t, w.as(caller).succeed(t, "document", "list", "--sort", "id", "--size", "100")).Items
		}
		if got := documents(erin); len(got) != 0 {
			t.Fatalf("Erin reads %+v before any membership, want nothing", got)
		}
		graces := documents(grace)

		if got, want := w.as(ivan).succeed(t, "access", "group", "member", "add", financeStaff, erin), "added "+erin+" to group "+financeStaff+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		if got := documents(erin); len(got) == 0 || !reflect.DeepEqual(got, graces) {
			t.Errorf("Erin in Finance staff reads %+v, want what Grace, a member alone, reads: %+v", got, graces)
		}
		members := printed[web.Page[subject]](t, w.as(ivan).succeed(t, "access", "group", "member", "list", financeStaff, "--sort", "id"))
		if want := []string{erin, onCall, grace}; members.Total == nil || *members.Total != len(want) || !slices.Equal(listedIDs(members.Items), want) {
			t.Errorf("Finance staff's members = %+v, want %v", members, want)
		}

		const add = "warden access group member add: "
		w.as(ivan).refused(t, add+"409 Conflict: "+access.ErrCycleRefused.Error(), "access", "group", "member", "add", onCall, staff)
		w.as(ivan).refused(t, add+"409 Conflict: "+access.ErrGroupRefused.Error(), "access", "group", "member", "add", erin, grace)
		w.as(ivan).refused(t, add+"409 Conflict: "+access.ErrMembershipExists.Error(), "access", "group", "member", "add", financeStaff, erin)

		for _, caller := range []string{carol, bob} {
			w.as(caller).refused(t, add+"403 Forbidden: "+mayNotManage, "access", "group", "member", "add", financeStaff, bob)
			w.as(caller).refused(t, "warden access group member remove: 403 Forbidden: "+mayNotManage, "access", "group", "member", "remove", financeStaff, erin)
			page := printed[web.Page[subject]](t, w.as(caller).succeed(t, "access", "group", "member", "list", financeStaff))
			if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 {
				t.Errorf("the members as %s = %+v, want an empty page with a total of 0", caller, page)
			}
		}

		if got, want := w.as(ivan).succeed(t, "access", "group", "member", "remove", financeStaff, erin), "removed "+erin+" from group "+financeStaff+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		if got := documents(erin); len(got) != 0 {
			t.Errorf("Erin reads %+v after the removal, want nothing", got)
		}
		w.as(ivan).refused(t, "warden access group member remove: 409 Conflict: "+access.ErrMembershipMissing.Error(), "access", "group", "member", "remove", financeStaff, erin)
	})
}
