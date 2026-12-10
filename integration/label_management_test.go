//go:build integration

package integration_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type labelSet struct {
	Name string `json:"name"`
	Mode string `json:"mode"`
}

type labelBody struct {
	Name string `json:"name"`
	Set  string `json:"set"`
}

func heldLabels(subject webtest.Header) string { return "/api/subjects/" + subject.Value + "/labels" }

func heldLabel(subject webtest.Header, name string) string {
	return heldLabels(subject) + "/" + url.PathEscape(name)
}

func (o *organization) storedLabelData(t *testing.T) []string {
	t.Helper()
	return texts(t, o.db, `SELECT 'set ' || name || ' ' || mode FROM access_label_set
		UNION ALL SELECT 'label ' || name || ' in ' || set_name FROM access_label
		UNION ALL SELECT 'held ' || label || ' by ' || subject_id::text FROM access_subject_label
		ORDER BY 1`)
}

func TestManagement_AnAdministratorLabelsAPersonWhoReadsTheLabeledDocumentOnTheNextRequest(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := organizeUnder(t, form)
		c := o.client
		administrator := o.caller(t, access.Human, held{"administrator", everywhere})
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		person := o.caller(t, access.Human, held{"reader", "sales"})
		group := o.caller(t, access.Group)
		o.changeMembership(t, (*access.Store).AddMembership, group, person)
		units := []string{"sales", "west"}
		everything, unlabeled := []string{"forecast", "leads", "pipeline"}, []string{"leads", "pipeline"}

		if got := webtest.Decode[labelSet](t, c.Post(t, "/api/label-sets", labelSet{Name: "project", Mode: "any"}, administrator), http.StatusCreated); got != (labelSet{Name: "project", Mode: "any"}) {
			t.Errorf("created set = %+v, want project, any", got)
		}
		if got := webtest.Decode[label](t, c.Post(t, "/api/labels", labelBody{Name: "apollo", Set: "project"}, administrator), http.StatusCreated); got != (label{Name: "apollo", Set: "project"}) {
			t.Errorf("created label = %+v, want apollo in project", got)
		}
		o.assertReads(t, person, units, everything)
		o.addLabel(t, labeler, o.id(t, "forecast"), "apollo").Expect(t, http.StatusNoContent)
		o.assertReads(t, person, units, unlabeled)

		c.Put(t, heldLabel(person, "apollo"), nil, administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, person, units, everything)
		if got := pagesByNumber[label](t, c, administrator, heldLabels(person)+"?sort=name", 1); !slices.Equal(got, []label{{Name: "apollo", Set: "project"}}) {
			t.Errorf("the person's labels = %+v, want apollo", got)
		}
		c.Delete(t, heldLabel(person, "apollo"), administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, person, units, unlabeled)

		c.Put(t, heldLabel(group, "apollo"), nil, administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, person, units, everything)
		if got := pagesByNumber[label](t, c, administrator, heldLabels(person)+"?sort=name", 0); len(got) != 0 {
			t.Errorf("the person's own labels = %+v, want none: the group holds apollo", got)
		}
		if got := pagesByCursor[label](t, c, administrator, heldLabels(group)+"?sort=name", 1); !slices.Equal(got, []label{{Name: "apollo", Set: "project"}}) {
			t.Errorf("the group's labels = %+v, want apollo", got)
		}
		c.Delete(t, heldLabel(group, "apollo"), administrator).Expect(t, http.StatusNoContent)
		o.assertReads(t, person, units, unlabeled)
	})
}

func TestManagement_AnAdministratorListsLabelsAndMeetsEachConflict(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		c := o.client
		administrator := o.caller(t, access.Human, held{"administrator", everywhere})
		holder := o.caller(t, access.Machine)
		c.Put(t, heldLabel(holder, "hr"), nil, administrator).Expect(t, http.StatusNoContent)

		wantSets := []labelSet{{Name: "compartment", Mode: "all"}, {Name: "region", Mode: "any"}}
		if got := pagesByNumber[labelSet](t, c, administrator, "/api/label-sets?sort=name", 2); !slices.Equal(got, wantSets) {
			t.Errorf("label sets by number = %+v, want %+v", got, wantSets)
		}
		if got := pagesByCursor[labelSet](t, c, administrator, "/api/label-sets?sort=-mode", 2); !slices.Equal(got, []labelSet{wantSets[1], wantSets[0]}) {
			t.Errorf("label sets by cursor, by mode descending = %+v", got)
		}
		wantLabels := []label{{Name: "amer", Set: "region"}, {Name: "emea", Set: "region"}, {Name: "finance", Set: "compartment"}, {Name: "hr", Set: "compartment"}}
		if got := pagesByNumber[label](t, c, administrator, "/api/labels?sort=name", 4); !slices.Equal(got, wantLabels) {
			t.Errorf("labels by number = %+v, want %+v", got, wantLabels)
		}
		if got := pagesByCursor[label](t, c, administrator, "/api/labels?sort=name", 4); !slices.Equal(got, wantLabels) {
			t.Errorf("labels by cursor = %+v, want %+v", got, wantLabels)
		}
		if got := pagesByNumber[label](t, c, administrator, "/api/labels?sort=name&set=region", 2); !slices.Equal(got, wantLabels[:2]) {
			t.Errorf("the region's labels = %+v, want %+v", got, wantLabels[:2])
		}
		if got := pagesByNumber[label](t, c, administrator, "/api/subjects/"+unknownID+"/labels?sort=name", 0); len(got) != 0 {
			t.Errorf("an unknown subject's labels = %+v, want none", got)
		}
		before := o.storedLabelData(t)

		for name, tc := range map[string]struct {
			method, path string
			body         any
			want         error
		}{
			"a set of a name in use":                 {"POST", "/api/label-sets", labelSet{Name: "region", Mode: "all"}, access.ErrLabelSetExists},
			"a label of a name in use, in a new set": {"POST", "/api/labels", labelBody{Name: "hr", Set: "region"}, access.ErrLabelExists},
			"a label in a set that doesn't exist":    {"POST", "/api/labels", labelBody{Name: "apollo", Set: "project"}, access.ErrLabelSetMissing},
			"a label given to no subject":            {"PUT", heldLabel(as(unknownID), "hr"), nil, access.ErrSubjectMissing},
			"a label that doesn't exist":             {"PUT", heldLabel(holder, unknownLabel), nil, access.ErrLabelMissing},
			"a label the subject holds":              {"PUT", heldLabel(holder, "hr"), nil, access.ErrSubjectLabelExists},
			"a label the subject doesn't hold":       {"DELETE", heldLabel(holder, "emea"), nil, access.ErrSubjectLabelMissing},
			"a label another subject holds":          {"DELETE", heldLabel(holder, "finance"), nil, access.ErrSubjectLabelMissing},
		} {
			if p := c.Do(t, tc.method, tc.path, tc.body, administrator).Problem(t, http.StatusConflict); p.Detail != tc.want.Error() {
				t.Errorf("%s: detail = %q, want %q", name, p.Detail, tc.want)
			}
		}
		for name, tc := range map[string]struct {
			method, path string
			body         any
			want         error
		}{
			"a set marked some":             {"POST", "/api/label-sets", labelSet{Name: "project", Mode: "some"}, access.ErrModeRefused},
			"a set of a blank name":         {"POST", "/api/label-sets", labelSet{Name: " ", Mode: "all"}, access.ErrNameRefused},
			"a label of a name of dots":     {"POST", "/api/labels", labelBody{Name: "..", Set: "region"}, access.ErrNameRefused},
			"a held label that isn't UTF-8": {"PUT", heldLabels(holder) + "/h%FFr", nil, access.ErrNameRefused},
		} {
			if p := c.Do(t, tc.method, tc.path, tc.body, administrator).Problem(t, http.StatusBadRequest); p.Detail != tc.want.Error() {
				t.Errorf("%s: detail = %q, want %q", name, p.Detail, tc.want)
			}
		}
		for _, request := range []struct{ method, path string }{
			{"PUT", "/api/subjects/nope/labels/hr"},
			{"DELETE", "/api/subjects/nope/labels/hr"},
			{"GET", "/api/subjects/nope/labels"},
		} {
			c.Do(t, request.method, request.path, nil, administrator).Expect(t, http.StatusBadRequest)
		}
		if after := o.storedLabelData(t); !slices.Equal(after, before) {
			t.Errorf("label data = %q, want it unchanged from %q", after, before)
		}
	})
}

func TestManagement_AnOperatorALabelerAndAReaderChangeNoLabelAndListNone(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		c := o.client
		holder := o.caller(t, access.Human)
		o.hold(t, holder, "hr")
		before := o.storedLabelData(t)

		for name, caller := range map[string]webtest.Header{
			"an operator":           o.caller(t, access.Human, held{"operator", everywhere}),
			"a labeler":             o.caller(t, access.Human, held{"labeler", everywhere}),
			"a reader":              o.caller(t, access.Human, held{"reader", everywhere}),
			"an ID with no subject": as(uuid.New().String()),
		} {
			t.Run(name, func(t *testing.T) {
				for _, request := range []struct {
					method, path string
					body         any
				}{
					{"POST", "/api/label-sets", labelSet{Name: "project", Mode: "any"}},
					{"POST", "/api/label-sets", labelSet{Name: "region", Mode: "some"}},
					{"POST", "/api/label-sets", labelSet{Name: " ", Mode: "all"}},
					{"POST", "/api/labels", labelBody{Name: "apollo", Set: "region"}},
					{"POST", "/api/labels", labelBody{Name: "hr", Set: "project"}},
					{"PUT", heldLabel(holder, "emea"), nil},
					{"PUT", heldLabel(holder, "hr"), nil},
					{"PUT", heldLabel(as(unknownID), unknownLabel), nil},
					{"PUT", heldLabels(holder) + "/h%FFr", nil},
					{"DELETE", heldLabel(holder, "hr"), nil},
					{"DELETE", heldLabel(holder, "emea"), nil},
				} {
					if p := c.Do(t, request.method, request.path, request.body, caller).Problem(t, http.StatusForbidden); p.Detail != mayNotManage {
						t.Errorf("%s %s %+v: detail = %q, want %q", request.method, request.path, request.body, p.Detail, mayNotManage)
					}
				}
				for _, list := range []string{"/api/label-sets", "/api/labels", "/api/labels?set=region", heldLabels(holder)} {
					page := webtest.Decode[web.Page[label]](t, c.Get(t, list, caller), http.StatusOK)
					if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 || page.More {
						t.Errorf("%s = %+v, want an empty page with a total of 0", list, page)
					}
				}
			})
		}
		if after := o.storedLabelData(t); !slices.Equal(after, before) {
			t.Errorf("label data = %q, want it unchanged from %q", after, before)
		}
	})
}

func TestWarden_TheDemoAdministratorManagesLabelsAndOthersAreRefused(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		readsBudget := func(reads bool) {
			t.Helper()
			if !reads {
				w.as(grace).refused(t, documentUnknown, "document", "get", budget)
				return
			}
			if got := printed[titled](t, w.as(grace).succeed(t, "document", "get", budget)); got.ID != budget {
				t.Errorf("Grace reads %+v, want Budget", got)
			}
		}
		expect := func(got, want string) {
			t.Helper()
			if got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		}

		expect(w.as(ivan).succeed(t, "access", "label-set", "create", "--name", "project", "--mode", "any"), "created label set \"project\", marked any\n")
		expect(w.as(ivan).succeed(t, "access", "label", "create", "--name", "apollo", "--set", "project"), "created label \"apollo\" in set \"project\"\n")
		readsBudget(true)
		expect(w.as(hana).succeed(t, "document", "label", "add", budget, "apollo"), "added label \"apollo\" to document "+budget+"\n")
		readsBudget(false)

		expect(w.as(ivan).succeed(t, "access", "subject", "label", "add", grace, "apollo"), "added label \"apollo\" to subject "+grace+"\n")
		readsBudget(true)
		own := printed[web.Page[label]](t, w.as(ivan).succeed(t, "access", "subject", "label", "list", grace))
		if own.Total == nil || *own.Total != 1 || !slices.Equal(own.Items, []label{{Name: "apollo", Set: "project"}}) {
			t.Errorf("Grace's labels = %+v, want apollo", own)
		}
		expect(w.as(ivan).succeed(t, "access", "subject", "label", "remove", grace, "apollo"), "removed label \"apollo\" from subject "+grace+"\n")
		readsBudget(false)
		w.as(ivan).succeed(t, "access", "subject", "label", "add", financeStaff, "apollo")
		readsBudget(true)

		sets := printed[web.Page[labelSet]](t, w.as(ivan).succeed(t, "access", "label-set", "list", "--sort", "name"))
		if want := []labelSet{{Name: "compartment", Mode: "all"}, {Name: "project", Mode: "any"}, {Name: "region", Mode: "any"}}; sets.Total == nil || *sets.Total != 3 || !slices.Equal(sets.Items, want) {
			t.Errorf("label sets = %+v, want %+v", sets, want)
		}
		inProject := printed[web.Page[label]](t, w.as(ivan).succeed(t, "access", "label", "list", "--set", "project"))
		if inProject.Total == nil || *inProject.Total != 1 || !slices.Equal(inProject.Items, []label{{Name: "apollo", Set: "project"}}) {
			t.Errorf("the project's labels = %+v, want apollo", inProject)
		}

		const (
			setCreate   = "warden access label-set create: "
			labelCreate = "warden access label create: "
			add         = "warden access subject label add: "
			remove      = "warden access subject label remove: "
		)
		w.as(ivan).refused(t, setCreate+"409 Conflict: "+access.ErrLabelSetExists.Error(), "access", "label-set", "create", "--name", "project", "--mode", "all")
		w.as(ivan).refused(t, labelCreate+"409 Conflict: "+access.ErrLabelExists.Error(), "access", "label", "create", "--name", "apollo", "--set", "region")
		w.as(ivan).refused(t, labelCreate+"409 Conflict: "+access.ErrLabelSetMissing.Error(), "access", "label", "create", "--name", "gemini", "--set", "programme")
		w.as(ivan).refused(t, add+"409 Conflict: "+access.ErrLabelMissing.Error(), "access", "subject", "label", "add", grace, "gemini")
		w.as(ivan).refused(t, add+"409 Conflict: "+access.ErrSubjectMissing.Error(), "access", "subject", "label", "add", unknownID, "apollo")
		w.as(ivan).refused(t, add+"409 Conflict: "+access.ErrSubjectLabelExists.Error(), "access", "subject", "label", "add", financeStaff, "apollo")
		w.as(ivan).refused(t, remove+"409 Conflict: "+access.ErrSubjectLabelMissing.Error(), "access", "subject", "label", "remove", grace, "apollo")

		for _, caller := range []string{carol, hana, bob} {
			w.as(caller).refused(t, setCreate+"403 Forbidden: "+mayNotManage, "access", "label-set", "create", "--name", "gemini", "--mode", "all")
			w.as(caller).refused(t, labelCreate+"403 Forbidden: "+mayNotManage, "access", "label", "create", "--name", "gemini", "--set", "project")
			w.as(caller).refused(t, add+"403 Forbidden: "+mayNotManage, "access", "subject", "label", "add", grace, "apollo")
			w.as(caller).refused(t, remove+"403 Forbidden: "+mayNotManage, "access", "subject", "label", "remove", financeStaff, "apollo")
			for _, list := range [][]string{
				{"access", "label-set", "list"},
				{"access", "label", "list"},
				{"access", "subject", "label", "list", financeStaff},
			} {
				page := printed[web.Page[label]](t, w.as(caller).succeed(t, list...))
				if len(page.Items) != 0 || page.Total == nil || *page.Total != 0 {
					t.Errorf("%s as %s = %+v, want an empty page with a total of 0", list, caller, page)
				}
			}
		}
		readsBudget(true)
	})
}
