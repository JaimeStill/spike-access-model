//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"net/url"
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

func create(t *testing.T, c *webtest.Client, parent any, name string) string {
	t.Helper()
	r := c.Post(t, "/api/units", map[string]any{"parent_id": parent, "name": name}, asCaller)
	u := webtest.Decode[unit](t, r, http.StatusCreated)
	if got := r.Header.Get("Location"); got != "/api/units/"+u.ID {
		t.Errorf("Location = %q, want the unit's path", got)
	}
	return u.ID
}

func TestUnits_CreateReadAndConflict(t *testing.T) {
	c := integration.Start(t, integration.Options{}).Client()
	root := create(t, c, nil, "Acme")
	other := create(t, c, nil, "Globex")
	child := create(t, c, root, "Sales")
	create(t, c, other, "Sales")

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
	c := integration.Start(t, integration.Options{}).Client()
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
	c := integration.Start(t, integration.Options{}).Client()
	longest := strings.Repeat("\U0001F3E2", 200)
	create(t, c, "urn:uuid:"+create(t, c, nil, longest), longest)
}

func TestUnits_ListPagesWithTheExactTotal(t *testing.T) {
	c := integration.Start(t, integration.Options{}).Client()
	list := func(query string) web.Page[unit] {
		t.Helper()
		return webtest.Decode[web.Page[unit]](t, c.Get(t, "/api/units?"+query, asCaller), http.StatusOK)
	}
	if empty := list(""); len(empty.Items) != 0 || empty.Total == nil || *empty.Total != 0 || empty.More {
		t.Errorf("empty list = %+v", empty)
	}

	root := create(t, c, nil, "root")
	var want []string
	for i := range 7 {
		name := fmt.Sprintf("unit-%d", i)
		create(t, c, root, name)
		want = append(want, name)
	}

	for _, order := range []string{"name", "created_at", "version,name", "-name"} {
		t.Run(order, func(t *testing.T) {
			wanted := slices.Clone(want)
			if order == "-name" {
				slices.Reverse(wanted)
			}
			base := "parent_id=" + root + "&size=3&sort=" + order
			var byNumber, byCursor []string
			for page := 1; page <= 3; page++ {
				p := list(fmt.Sprintf("%s&page=%d", base, page))
				if p.Total == nil || *p.Total != 7 || p.Page != page || p.More != (page < 3) {
					t.Errorf("page %d = %+v, want a total of 7", page, p)
				}
				byNumber = append(byNumber, names(p)...)
			}
			for cursor, pages := "", 0; pages == 0 || cursor != ""; pages++ {
				p := list(base + "&cursor=" + url.QueryEscape(cursor))
				if p.Total == nil || *p.Total != 7 {
					t.Errorf("cursor page %d = %+v, want a total of 7", pages+1, p)
				}
				byCursor = append(byCursor, names(p)...)
				cursor = p.Next
			}
			if !slices.Equal(byNumber, wanted) || !slices.Equal(byCursor, wanted) {
				t.Errorf("by number %v, by cursor %v, want %v", byNumber, byCursor, wanted)
			}
		})
	}

	roots := list("parent_id[null]=true")
	if !slices.Equal(names(roots), []string{"root"}) || *roots.Total != 1 {
		t.Errorf("roots = %+v, want the root alone", roots)
	}
}

func names(p web.Page[unit]) []string {
	out := make([]string, len(p.Items))
	for i, u := range p.Items {
		out[i] = u.Name
	}
	return out
}

func TestUnits_CallerIsRequiredAndLogged(t *testing.T) {
	s := integration.Start(t, integration.Options{})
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
