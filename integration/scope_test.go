//go:build integration

package integration_test

import (
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	everywhere = ""

	documentsOnly = "documents-only"
	unitsOnly     = "units-only"
	writeOnly     = "write-only"
	createOnly    = "create-only"
)

var (
	unitsByName = []struct{ name, parent string }{
		{"acme", ""}, {"globex", ""}, {"ops", "acme"}, {"sales", "acme"}, {"west", "sales"},
	}
	documentsByTitle = []struct{ title, unit string }{
		{"charter", "globex"}, {"forecast", "sales"}, {"handbook", "acme"},
		{"leads", "west"}, {"pipeline", "sales"}, {"runbook", "ops"},
	}
)

type held struct{ role, on string }

type organization struct {
	db     *pgtest.Database
	form   access.Form
	client *webtest.Client
	ids    map[string]string
}

func organize(t *testing.T) *organization {
	t.Helper()
	return organizeUnder(t, access.Recursive)
}

func organizeUnder(t *testing.T, form access.Form) *organization {
	t.Helper()
	db := integration.Database(t)
	o := &organization{db: db, form: form, client: startWithOperator(t, db, under(form)...).Client(), ids: map[string]string{}}
	for _, u := range unitsByName {
		var parent any
		if u.parent != "" {
			parent = o.id(t, u.parent)
		}
		o.ids[u.name] = createUnit(t, o.client, parent, u.name)
	}
	for _, d := range documentsByTitle {
		o.ids[d.title] = createDocument(t, o.client, o.id(t, d.unit), d.title)
	}
	for _, statement := range []string{
		"INSERT INTO access_role (name) VALUES ('" + documentsOnly + "'), ('" + unitsOnly + "'), ('" + writeOnly + "'), ('" + createOnly + "')",
		"INSERT INTO access_role_capability (role, capability) VALUES ('" + documentsOnly + "', 'spike.document.read'), ('" + unitsOnly + "', 'spike.unit.read'), ('" + writeOnly + "', 'spike.document.rename'), ('" + createOnly + "', 'spike.document.create'), ('" + createOnly + "', 'spike.unit.create')",
	} {
		if _, err := db.Pool.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return o
}

func (o *organization) id(t *testing.T, name string) string {
	t.Helper()
	id, ok := o.ids[name]
	if !ok {
		t.Fatalf("no unit or document %q", name)
	}
	return id
}

func as(id string) webtest.Header { return webtest.Header{Name: asCaller.Name, Value: id} }

func (o *organization) caller(t *testing.T, kind access.Kind, grants ...held) webtest.Header {
	t.Helper()
	subject := access.Subject{ID: uuid.New(), Kind: kind}
	var added []access.Grant
	for _, g := range grants {
		grant := access.Grant{SubjectID: subject.ID, Role: g.role}
		if g.on != everywhere {
			grant.ResourceID = new(uuid.MustParse(o.id(t, g.on)))
		}
		added = append(added, grant)
	}
	addSubject(t, o.db, subject, added...)
	return as(subject.ID.String())
}

func titles(documents []document) []string {
	out := make([]string, len(documents))
	for i, d := range documents {
		out[i] = d.Title
	}
	return out
}

func (o *organization) assertReads(t *testing.T, caller webtest.Header, units, documents []string) {
	t.Helper()
	for query, keep := range map[string]func(name, parent string) bool{
		"":                                     func(string, string) bool { return true },
		"parent_id=" + o.id(t, "acme"):         func(_, parent string) bool { return parent == "acme" },
		"parent_id[null]=true":                 func(_, parent string) bool { return parent == "" },
		"name[like]=" + url.QueryEscape("%s%"): func(name, _ string) bool { return strings.Contains(name, "s") },
	} {
		want := []string{}
		for _, u := range unitsByName {
			if slices.Contains(units, u.name) && keep(u.name, u.parent) {
				want = append(want, u.name)
			}
		}
		list := "/api/units?sort=name&" + query
		byNumber := names(pagesByNumber[unit](t, o.client, caller, list, len(want)))
		byCursor := names(pagesByCursor[unit](t, o.client, caller, list, len(want)))
		if !slices.Equal(byNumber, want) || !slices.Equal(byCursor, want) {
			t.Errorf("%s: by number %v, by cursor %v, want %v", list, byNumber, byCursor, want)
		}
	}
	for query, keep := range map[string]func(title, unit string) bool{
		"":                                      func(string, string) bool { return true },
		"unit_id=" + o.id(t, "sales"):           func(_, unit string) bool { return unit == "sales" },
		"title[like]=" + url.QueryEscape("%r%"): func(title, _ string) bool { return strings.Contains(title, "r") },
	} {
		want := []string{}
		for _, d := range documentsByTitle {
			if slices.Contains(documents, d.title) && keep(d.title, d.unit) {
				want = append(want, d.title)
			}
		}
		list := "/api/documents?sort=title&" + query
		byNumber := titles(pagesByNumber[document](t, o.client, caller, list, len(want)))
		byCursor := titles(pagesByCursor[document](t, o.client, caller, list, len(want)))
		if !slices.Equal(byNumber, want) || !slices.Equal(byCursor, want) {
			t.Errorf("%s: by number %v, by cursor %v, want %v", list, byNumber, byCursor, want)
		}
	}

	for _, u := range unitsByName {
		if !slices.Contains(units, u.name) {
			o.assertUnknown(t, caller, "/api/units/", u.name)
			continue
		}
		got := webtest.Decode[unit](t, o.client.Get(t, "/api/units/"+o.id(t, u.name), caller), http.StatusOK)
		if got.Name != u.name {
			t.Errorf("unit = %+v, want %s", got, u.name)
		}
	}
	for _, d := range documentsByTitle {
		if !slices.Contains(documents, d.title) {
			o.assertUnknown(t, caller, "/api/documents/", d.title)
			continue
		}
		got := webtest.Decode[document](t, o.client.Get(t, "/api/documents/"+o.id(t, d.title), caller), http.StatusOK)
		if got.Title != d.title || got.UnitID != o.id(t, d.unit) {
			t.Errorf("document = %+v, want %s in %s", got, d.title, d.unit)
		}
	}
}

func (o *organization) assertUnknown(t *testing.T, caller webtest.Header, path, name string) {
	t.Helper()
	problem := func(id string) web.Problem {
		p := o.client.Get(t, path+id, caller).Problem(t, http.StatusNotFound)
		if p.Instance != path+id {
			t.Errorf("instance = %q, want the path asked for, %s%s", p.Instance, path, id)
		}
		p.Instance = ""
		delete(p.Extras, "request_id")
		return p
	}
	if got, want := problem(o.id(t, name)), problem(unknownID); !reflect.DeepEqual(got, want) {
		t.Errorf("%s%s = %#v, want an unknown ID's %#v", path, name, got, want)
	}
}

func TestReads_ShowWhatTheGrantsReach(t *testing.T) {
	o := organize(t)
	allUnits := []string{"acme", "globex", "ops", "sales", "west"}
	allDocuments := []string{"charter", "forecast", "handbook", "leads", "pipeline", "runbook"}
	inAcme := []string{"forecast", "handbook", "leads", "pipeline", "runbook"}

	for name, tc := range map[string]struct {
		grants           []held
		units, documents []string
	}{
		"the whole service":                   {[]held{{"reader", everywhere}}, allUnits, allDocuments},
		"a unit and what is beneath it":       {[]held{{"reader", "sales"}}, []string{"sales", "west"}, []string{"forecast", "leads", "pipeline"}},
		"a document, not its unit or sibling": {[]held{{"editor", "forecast"}}, nil, []string{"forecast"}},
		"overlapping grants in a unit": {
			[]held{{"reader", "acme"}, {"editor", "acme"}, {"reader", "sales"}, {"operator", "west"}, {"reader", "forecast"}, {"editor", "forecast"}},
			[]string{"acme", "ops", "sales", "west"}, inAcme,
		},
		"overlapping grants at every level": {
			[]held{{"reader", everywhere}, {"operator", everywhere}, {"reader", "acme"}, {"editor", "sales"}, {"reader", "forecast"}},
			allUnits, allDocuments,
		},
		"grants that do not overlap":         {[]held{{"reader", "globex"}, {"reader", "leads"}}, []string{"globex"}, []string{"charter", "leads"}},
		"a role that reads only documents":   {[]held{{documentsOnly, "acme"}}, nil, inAcme},
		"a role that reads only units":       {[]held{{unitsOnly, everywhere}}, allUnits, nil},
		"a role with neither read":           {[]held{{writeOnly, everywhere}, {writeOnly, "sales"}, {writeOnly, "forecast"}}, nil, nil},
		"a role for each, on its own branch": {[]held{{documentsOnly, "ops"}, {unitsOnly, "globex"}}, []string{"globex"}, []string{"runbook"}},
		"no grants":                          {nil, nil, nil},
	} {
		for _, kind := range []access.Kind{access.Human, access.Machine} {
			t.Run(name+" by a "+string(kind), func(t *testing.T) {
				o.assertReads(t, o.caller(t, kind, tc.grants...), tc.units, tc.documents)
			})
		}
	}
	t.Run("an ID with no subject", func(t *testing.T) {
		o.assertReads(t, as(uuid.New().String()), nil, nil)
	})
}

func TestReads_ACursorContinuesUnderItsSendersScope(t *testing.T) {
	o := organize(t)
	sales := o.caller(t, access.Human, held{"reader", "sales"})
	elsewhere := o.caller(t, access.Machine, held{"reader", "ops"}, held{"reader", "globex"})
	everything := o.caller(t, access.Human, held{"reader", everywhere})
	nothing := o.caller(t, access.Human)

	for name, tc := range map[string]struct {
		issued, sent webtest.Header
		want         []string
		total        *int
	}{
		"the one it was issued to":     {sales, sales, []string{"leads", "pipeline"}, new(3)},
		"one who reads other rows":     {sales, elsewhere, []string{"runbook"}, new(2)},
		"one who reads more":           {sales, everything, []string{"handbook", "leads", "pipeline", "runbook"}, new(6)},
		"one who reads less":           {everything, sales, []string{"forecast", "leads", "pipeline"}, new(3)},
		"one who reads nothing":        {everything, nothing, []string{}, new(0)},
		"an ID with no subject at all": {sales, as(uuid.New().String()), []string{}, new(0)},
	} {
		t.Run(name, func(t *testing.T) {
			const list = "/api/documents?sort=title"
			first := webtest.Decode[web.Page[document]](t, o.client.Get(t, list+"&size=1", tc.issued), http.StatusOK)
			if first.Next == "" {
				t.Fatalf("first page = %+v, want a cursor", first)
			}
			got := webtest.Decode[web.Page[document]](t, o.client.Get(t, list+"&size=10&cursor="+url.QueryEscape(first.Next), tc.sent), http.StatusOK)
			if !slices.Equal(titles(got.Items), tc.want) || !reflect.DeepEqual(got.Total, tc.total) || got.More {
				t.Errorf("continued page = %+v, want %v", got, tc.want)
			}
		})
	}
}
