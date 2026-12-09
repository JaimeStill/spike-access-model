//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/middleware"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/integration"
)

const unknownID = "00000000-0000-7000-8000-000000000001"

var asCaller = webtest.Header{Name: "Dev-Subject", Value: "00000000-0000-7000-8000-0000000000aa"}

type unit struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	Version  int64   `json:"version"`
}

func createUnit(t *testing.T, c *webtest.Client, parent any, name string) string {
	t.Helper()
	r := c.Post(t, "/api/units", map[string]any{"parent_id": parent, "name": name}, asCaller)
	u := webtest.Decode[unit](t, r, http.StatusCreated)
	if got := r.Header.Get("Location"); got != "/api/units/"+u.ID {
		t.Errorf("Location = %q, want the unit's path", got)
	}
	return u.ID
}

func TestUnits_CreateReadAndConflict(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	root := createUnit(t, c, nil, "Acme")
	other := createUnit(t, c, nil, "Globex")
	child := createUnit(t, c, root, "Sales")
	createUnit(t, c, other, "Sales")

	if got := webtest.Decode[unit](t, c.Get(t, "/api/units/"+root, asCaller), http.StatusOK); got != (unit{ID: root, Name: "Acme", Version: 1}) {
		t.Errorf("root = %+v", got)
	}
	got := webtest.Decode[unit](t, c.Get(t, "/api/units/"+child, asCaller), http.StatusOK)
	if got.ParentID == nil || *got.ParentID != root || got.Name != "Sales" {
		t.Errorf("child = %+v, want Sales under %s", got, root)
	}

	const taken = "a unit with that name already exists under the same parent"
	for name, tc := range map[string]struct {
		parent any
		name   string
		detail string
	}{
		"a root's name":  {nil, "Acme", taken},
		"a child's name": {root, "Sales", taken},
		"no such parent": {unknownID, "Sales", "the parent unit does not exist"},
	} {
		t.Run(name, func(t *testing.T) {
			p := c.Post(t, "/api/units", map[string]any{"parent_id": tc.parent, "name": tc.name}, asCaller).Problem(t, http.StatusConflict)
			if p.Detail != tc.detail {
				t.Errorf("detail = %q, want %q", p.Detail, tc.detail)
			}
		})
	}
	_ = c.Get(t, "/api/units/"+unknownID, asCaller).Problem(t, http.StatusNotFound)
}

func TestUnits_InvalidInputIs400(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	for _, query := range []string{
		"parent_id=nope", "parent_id=urn:uuid:" + unknownID, "version=nope", "version=99999999999999999999",
		"created_at=nope", "created_at[ge]=2026-13-45", "name=%00",
		"version[like]=1", "id[like]=0", "code=a", "sort=code", "cursor=nope", "page=0", "size=101",
	} {
		t.Run(query, func(t *testing.T) {
			_ = c.Get(t, "/api/units?"+query, asCaller).Problem(t, http.StatusBadRequest)
		})
	}
	for name, body := range map[string]string{
		"a blank name":      `{"name":""}`,
		"a NUL":             `{"name":"a\u0000"}`,
		"a name too long":   `{"name":"` + strings.Repeat("a", 201) + `"}`,
		"a bad parent":      `{"name":"a","parent_id":"nope"}`,
		"an unknown member": `{"name":"a","code":"b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_ = c.Post(t, "/api/units", body, asCaller).Problem(t, http.StatusBadRequest)
		})
	}
}

func TestUnits_LongestNameFitsItsIndex(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	longest := strings.Repeat("\U0001F3E2", 200)
	createUnit(t, c, "urn:uuid:"+createUnit(t, c, nil, longest), longest)
}

func TestUnits_ListPagesWithTheExactTotal(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	list := func(query string) web.Page[unit] {
		t.Helper()
		return webtest.Decode[web.Page[unit]](t, c.Get(t, "/api/units?"+query, asCaller), http.StatusOK)
	}
	if empty := list(""); len(empty.Items) != 0 || empty.Total == nil || *empty.Total != 0 || empty.More {
		t.Errorf("empty list = %+v", empty)
	}

	root := createUnit(t, c, nil, "root")
	var want []string
	for i := range 7 {
		name := fmt.Sprintf("unit-%d", i)
		createUnit(t, c, root, name)
		want = append(want, name)
	}

	for _, order := range []string{"name", "created_at", "version,name", "-name"} {
		t.Run(order, func(t *testing.T) {
			wanted := slices.Clone(want)
			if order == "-name" {
				slices.Reverse(wanted)
			}
			base := "parent_id=" + root + "&sort=" + order
			byNumber := pagesByNumber[unit](t, c, asCaller, "/api/units?"+base, 7)
			byCursor := pagesByCursor[unit](t, c, asCaller, "/api/units?"+base, 7)
			if !slices.Equal(names(byNumber), wanted) || !slices.Equal(names(byCursor), wanted) {
				t.Errorf("by number %v, by cursor %v, want %v", names(byNumber), names(byCursor), wanted)
			}
		})
	}

	roots := list("parent_id[null]=true")
	if !slices.Equal(names(roots.Items), []string{"root"}) || *roots.Total != 1 {
		t.Errorf("roots = %+v, want the root alone", roots)
	}
}

func names(units []unit) []string {
	out := make([]string, len(units))
	for i, u := range units {
		out[i] = u.Name
	}
	return out
}

func TestUnits_CallerIsRequiredAndLogged(t *testing.T) {
	s := startWithOperator(t, integration.Database(t))
	c := s.Client()
	for name, headers := range map[string][]webtest.Header{
		"missing":   nil,
		"malformed": {{Name: asCaller.Name, Value: "alice"}},
	} {
		t.Run(name, func(t *testing.T) {
			r := c.Get(t, "/api/units", headers...)
			_ = r.Problem(t, http.StatusUnauthorized)
			if got := r.Header.Get("WWW-Authenticate"); got != "Dev-Subject" {
				t.Errorf("WWW-Authenticate = %q, want the Dev-Subject challenge", got)
			}
		})
	}

	r := c.Get(t, "/api/units", asCaller).Expect(t, http.StatusOK)
	want := "msg=caller subject=" + asCaller.Value + " request_id=" + r.Header.Get(middleware.RequestIDHeader)
	s.Await(t, "the caller's record", func() bool { return strings.Contains(s.Output(), want) })
}
