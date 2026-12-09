//go:build integration

package integration_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const unknownLabel = "unknown"

var labelSets = []struct {
	set    access.LabelSet
	labels []string
}{
	{access.LabelSet{Name: "compartment", Mode: access.All}, []string{"hr", "finance"}},
	{access.LabelSet{Name: "region", Mode: access.Any}, []string{"emea", "amer"}},
}

var everyLabel = []string{"hr", "finance", "emea", "amer"}

type label struct {
	Name string `json:"name"`
	Set  string `json:"set"`
	Mode string `json:"mode"`
}

func labeledUnder(t *testing.T, form access.Form) *organization {
	t.Helper()
	o := organizeUnder(t, form)
	o.must(t, func(store *access.Store, tx *sqlate.Tx) error {
		for _, s := range labelSets {
			if err := store.AddLabelSet(t.Context(), tx, s.set); err != nil {
				return err
			}
			for _, name := range s.labels {
				if err := store.AddLabel(t.Context(), tx, access.Label{Name: name, Set: s.set.Name}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	o.hold(t, asCaller, everyLabel...)
	return o
}

func (o *organization) must(t *testing.T, change func(*access.Store, *sqlate.Tx) error) {
	t.Helper()
	sess := o.db.Session()
	store := access.New(sess.Dialect(), o.form)
	if _, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, change(store, tx)
	}, nil); err != nil {
		t.Fatalf("change the access data: %v", err)
	}
}

func (o *organization) hold(t *testing.T, caller webtest.Header, labels ...string) {
	t.Helper()
	o.must(t, func(store *access.Store, tx *sqlate.Tx) error {
		for _, name := range labels {
			if err := store.AddSubjectLabel(t.Context(), tx, access.SubjectLabel{SubjectID: uuid.MustParse(caller.Value), Label: name}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (o *organization) tag(t *testing.T, title string, labels ...string) {
	t.Helper()
	o.must(t, func(store *access.Store, tx *sqlate.Tx) error {
		for _, name := range labels {
			if err := store.AddResourceLabel(t.Context(), tx, access.ResourceLabel{ResourceID: uuid.MustParse(o.id(t, title)), Label: name}); err != nil {
				return err
			}
		}
		return nil
	})
}

func labelPath(id, name string) string {
	return "/api/documents/" + id + "/labels/" + url.PathEscape(name)
}

func (o *organization) addLabel(t *testing.T, caller webtest.Header, id, name string) *webtest.Response {
	t.Helper()
	return o.client.Put(t, labelPath(id, name), nil, caller)
}

func (o *organization) removeLabel(t *testing.T, caller webtest.Header, id, name string) *webtest.Response {
	t.Helper()
	return o.client.Delete(t, labelPath(id, name), caller)
}

func (o *organization) storedLabels(t *testing.T, title string) []string {
	t.Helper()
	return texts(t, o.db, "SELECT label FROM access_resource_label WHERE resource_id = '"+o.id(t, title)+"' ORDER BY 1")
}

func (o *organization) storedDocument(t *testing.T, title string) []string {
	t.Helper()
	return texts(t, o.db, "SELECT to_jsonb(d)::text FROM document d WHERE id = '"+o.id(t, title)+"'")
}

func (o *organization) assertLabelChange(t *testing.T, change func(webtest.Header, string, string) *webtest.Response, caller webtest.Header, title, name string, labels []string) {
	t.Helper()
	before := o.storedDocument(t, title)
	if r := change(caller, o.id(t, title), name); r.Status != http.StatusNoContent || len(r.Body) != 0 {
		t.Errorf("%s %s: answer = %d %s, want 204 and no body", title, name, r.Status, r.Body)
	}
	if got := o.storedLabels(t, title); !slices.Equal(got, labels) {
		t.Errorf("%s: labels = %v, want %v", title, got, labels)
	}
	if after := o.storedDocument(t, title); !slices.Equal(after, before) {
		t.Errorf("%s: document = %v, want it unchanged from %v", title, after, before)
	}
}

func (o *organization) assertLabelConflict(t *testing.T, change func(webtest.Header, string, string) *webtest.Response, caller webtest.Header, title, name, detail string) {
	t.Helper()
	before, labels := o.storedDocument(t, title), o.storedLabels(t, title)
	if p := change(caller, o.id(t, title), name).Problem(t, http.StatusConflict); p.Detail != detail {
		t.Errorf("%s %s: detail = %q, want %q", title, name, p.Detail, detail)
	}
	if got := o.storedLabels(t, title); !slices.Equal(got, labels) {
		t.Errorf("%s: labels = %v, want them unchanged from %v", title, got, labels)
	}
	if after := o.storedDocument(t, title); !slices.Equal(after, before) {
		t.Errorf("%s: document = %v, want it unchanged from %v", title, after, before)
	}
}

func (o *organization) assertCannotLabel(t *testing.T, caller webtest.Header, title string) {
	t.Helper()
	id, labels := o.id(t, title), o.storedLabels(t, title)
	names := append([]string{"hr", "amer", unknownLabel}, labels...)
	for method, change := range map[string]func(webtest.Header, string, string) *webtest.Response{
		"PUT":    func(c webtest.Header, id, name string) *webtest.Response { return o.addLabel(t, c, id, name) },
		"DELETE": func(c webtest.Header, id, name string) *webtest.Response { return o.removeLabel(t, c, id, name) },
	} {
		for _, name := range names {
			unknown := refused(t, change(caller, unknownID, name), http.StatusNotFound)
			unknown.problem.Instance = labelPath(id, name)
			assertSameAnswer(t, refused(t, change(caller, id, name), http.StatusNotFound), unknown)
			if got := o.storedLabels(t, title); !slices.Equal(got, labels) {
				t.Errorf("%s %s %s: labels = %v, want them unchanged from %v", method, title, name, got, labels)
			}
		}
	}
}

func TestLabels_AddAndRemoveAnswer204AndLeaveTheVersion(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		o.hold(t, labeler, "hr", "finance")
		add := func(c webtest.Header, id, name string) *webtest.Response { return o.addLabel(t, c, id, name) }
		remove := func(c webtest.Header, id, name string) *webtest.Response { return o.removeLabel(t, c, id, name) }

		o.assertLabelChange(t, add, labeler, "forecast", "hr", []string{"hr"})
		o.assertLabelChange(t, add, labeler, "forecast", "finance", []string{"finance", "hr"})
		o.assertLabelChange(t, remove, labeler, "forecast", "hr", []string{"finance"})
		o.assertLabelChange(t, remove, labeler, "forecast", "finance", nil)
	})
}

func TestLabels_ARepeatedChangeIs409ForACallerWhoMayLabel(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		o.hold(t, labeler, everyLabel...)
		add := func(c webtest.Header, id, name string) *webtest.Response { return o.addLabel(t, c, id, name) }
		remove := func(c webtest.Header, id, name string) *webtest.Response { return o.removeLabel(t, c, id, name) }
		const included, notIncluded = "the document already includes the label", "the document does not include the label"

		for _, caller := range []webtest.Header{labeler, asCaller} {
			o.assertLabelChange(t, add, caller, "forecast", "hr", []string{"hr"})
			o.assertLabelConflict(t, add, caller, "forecast", "hr", included)
			o.assertLabelConflict(t, remove, caller, "forecast", "emea", notIncluded)
			o.assertLabelChange(t, remove, caller, "forecast", "hr", nil)
			o.assertLabelConflict(t, remove, caller, "forecast", "hr", notIncluded)
			o.assertLabelConflict(t, remove, caller, "pipeline", "emea", notIncluded)
		}
	})
}

func TestLabels_OnlyALabelerOrAnOperatorMayLabel(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		add := func(c webtest.Header, id, name string) *webtest.Response { return o.addLabel(t, c, id, name) }
		remove := func(c webtest.Header, id, name string) *webtest.Response { return o.removeLabel(t, c, id, name) }

		for _, role := range []string{"reader", "editor"} {
			for _, on := range []string{everywhere, "sales", "forecast"} {
				refusedCaller := o.caller(t, access.Human, held{role, on})
				o.hold(t, refusedCaller, everyLabel...)
				o.assertCannotLabel(t, refusedCaller, "forecast")
			}
		}

		for _, role := range []string{"labeler", "operator"} {
			for _, on := range []string{everywhere, "sales", "forecast"} {
				permitted := o.caller(t, access.Machine, held{role, on})
				o.hold(t, permitted, everyLabel...)
				o.assertLabelChange(t, add, permitted, "forecast", "emea", []string{"emea"})
				o.assertLabelChange(t, remove, permitted, "forecast", "emea", nil)
			}
		}

		group := o.caller(t, access.Group, held{"labeler", "sales"})
		member := o.caller(t, access.Human)
		o.changeMembership(t, (*access.Store).AddMembership, group, member)
		o.assertLabelChange(t, add, member, "pipeline", "amer", []string{"amer"})
		o.changeMembership(t, (*access.Store).RemoveMembership, group, member)
		o.assertCannotLabel(t, member, "pipeline")
	})
}

func TestLabels_ACallerWhoCannotLabelTheDocumentGets404(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		o.tag(t, "forecast", "finance")
		blocked := o.caller(t, access.Human, held{"labeler", "sales"})
		o.hold(t, blocked, "hr")
		elsewhere := o.caller(t, access.Human, held{"labeler", "globex"})
		o.hold(t, elsewhere, everyLabel...)

		for name, tc := range map[string]struct {
			caller webtest.Header
			title  string
		}{
			"no capability":           {o.caller(t, access.Human), "forecast"},
			"a grant elsewhere":       {elsewhere, "forecast"},
			"blocked by a label":      {blocked, "forecast"},
			"an ID with no subject":   {as(uuid.New().String()), "forecast"},
			"a reader of the service": {o.caller(t, access.Machine, held{"reader", everywhere}), "pipeline"},
		} {
			t.Run(name, func(t *testing.T) {
				o.assertCannotLabel(t, tc.caller, tc.title)
			})
		}

		t.Run("a document that does not exist", func(t *testing.T) {
			for _, name := range []string{"hr", unknownLabel} {
				_ = o.addLabel(t, asCaller, unknownID, name).Problem(t, http.StatusNotFound)
				_ = o.removeLabel(t, asCaller, unknownID, name).Problem(t, http.StatusNotFound)
			}
		})
	})
}

func TestLabels_AnUnknownLabelIs409ForACallerWhoMayLabel(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		o.tag(t, "forecast", "hr")
		for _, caller := range []webtest.Header{labeler, asCaller} {
			for _, name := range []string{unknownLabel, "compartment", "HR"} {
				for _, r := range []*webtest.Response{
					o.addLabel(t, caller, o.id(t, "pipeline"), name),
					o.removeLabel(t, caller, o.id(t, "pipeline"), name),
				} {
					if p := r.Problem(t, http.StatusConflict); p.Detail != "the label does not exist" {
						t.Errorf("%s: detail = %q, want the label missing", name, p.Detail)
					}
				}
			}
		}
		if got := o.storedLabels(t, "pipeline"); len(got) != 0 {
			t.Errorf("labels = %v, want none", got)
		}
		o.assertCannotLabel(t, labeler, "forecast")
	})
}

func TestLabels_ALabelerAddingALabelItLacksLosesTheDocument(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		labeler := o.caller(t, access.Human, held{"labeler", "sales"})
		o.hold(t, labeler, "hr")
		units := []string{"sales", "west"}
		o.assertReads(t, labeler, units, []string{"forecast", "leads", "pipeline"})

		add := func(c webtest.Header, id, name string) *webtest.Response { return o.addLabel(t, c, id, name) }
		o.assertLabelChange(t, add, labeler, "forecast", "hr", []string{"hr"})
		o.assertReads(t, labeler, units, []string{"forecast", "leads", "pipeline"})

		o.assertLabelChange(t, add, labeler, "forecast", "finance", []string{"finance", "hr"})
		o.assertReads(t, labeler, units, []string{"leads", "pipeline"})
		o.assertCannotLabel(t, labeler, "forecast")

		o.assertLabelChange(t, add, labeler, "leads", "emea", []string{"emea"})
		o.assertReads(t, labeler, units, []string{"pipeline"})
	})
}

func TestLabels_ABlockedDocumentIsMissingFromListsAndTotals(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		editor := o.caller(t, access.Human, held{"editor", "sales"})
		blocked := o.caller(t, access.Machine, held{"editor", "sales"})
		units, inSales := []string{"sales", "west"}, []string{"forecast", "leads", "pipeline"}
		o.assertReads(t, editor, units, inSales)

		o.tag(t, "forecast", "hr", "finance")
		o.tag(t, "leads", "emea", "amer")
		o.assertReads(t, editor, units, []string{"pipeline"})
		o.assertReads(t, blocked, units, []string{"pipeline"})

		o.hold(t, editor, "hr", "amer")
		o.assertReads(t, editor, units, []string{"leads", "pipeline"})

		o.hold(t, editor, "finance")
		o.assertReads(t, editor, units, inSales)

		o.assertRenames(t, blocked, []string{"pipeline"})
		o.assertRenames(t, editor, inSales)
	})
}

func TestLabels_TheListShowsEachLabelWithItsSetAndMode(t *testing.T) {
	eachForm(t, func(t *testing.T, form access.Form) {
		o := labeledUnder(t, form)
		for _, name := range []string{"emea", "hr", "amer", "finance"} {
			o.addLabel(t, asCaller, o.id(t, "pipeline"), name).Expect(t, http.StatusNoContent)
		}
		reader := o.caller(t, access.Human, held{"reader", "sales"})
		o.hold(t, reader, everyLabel...)
		list := func(caller webtest.Header, title string) *webtest.Response {
			return o.client.Get(t, "/api/documents/"+o.id(t, title)+"/labels", caller)
		}

		want := []label{
			{"finance", "compartment", "all"}, {"hr", "compartment", "all"},
			{"amer", "region", "any"}, {"emea", "region", "any"},
		}
		if got := webtest.Decode[[]label](t, list(reader, "pipeline"), http.StatusOK); !slices.Equal(got, want) {
			t.Errorf("labels = %+v, want %+v", got, want)
		}
		if got := webtest.Decode[[]label](t, list(reader, "leads"), http.StatusOK); got == nil || len(got) != 0 {
			t.Errorf("an unlabeled document's labels = %#v, want an empty list", got)
		}

		blocked := o.caller(t, access.Human, held{"reader", "sales"})
		o.hold(t, blocked, "hr", "finance")
		for name, caller := range map[string]webtest.Header{
			"a reader elsewhere":       o.caller(t, access.Human, held{"reader", "globex"}),
			"a renamer who can't read": o.caller(t, access.Human, held{writeOnly, everywhere}),
			"blocked by a label":       blocked,
			"no grants":                o.caller(t, access.Machine),
		} {
			t.Run(name, func(t *testing.T) {
				unknown := refused(t, o.client.Get(t, "/api/documents/"+unknownID+"/labels", caller), http.StatusNotFound)
				unknown.problem.Instance = "/api/documents/" + o.id(t, "pipeline") + "/labels"
				assertSameAnswer(t, refused(t, list(caller, "pipeline"), http.StatusNotFound), unknown)
			})
		}
		_ = o.client.Get(t, "/api/documents/"+unknownID+"/labels", asCaller).Problem(t, http.StatusNotFound)
	})
}
