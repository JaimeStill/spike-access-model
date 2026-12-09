//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/integration"
)

type document struct {
	ID        string    `json:"id"`
	UnitID    string    `json:"unit_id"`
	Title     string    `json:"title"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func createDocument(t *testing.T, c *webtest.Client, unitID, title string) string {
	t.Helper()
	r := c.Post(t, "/api/documents", map[string]any{"unit_id": unitID, "title": title}, asCaller)
	d := webtest.Decode[document](t, r, http.StatusCreated)
	if got := r.Header.Get("Location"); got != "/api/documents/"+d.ID {
		t.Errorf("Location = %q, want the document's path", got)
	}
	if d.Version != 1 {
		t.Errorf("version = %d, want 1", d.Version)
	}
	return d.ID
}

func findDocument(t *testing.T, c *webtest.Client, id string) document {
	t.Helper()
	return webtest.Decode[document](t, c.Get(t, "/api/documents/"+id, asCaller), http.StatusOK)
}

func TestDocuments_CreateReadAndConflict(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	acme := createUnit(t, c, nil, "Acme")
	for name, title := range map[string]string{
		"a title":           "Plan",
		"the same title":    "Plan",
		"the longest title": strings.Repeat("\U0001F4C4", 200),
	} {
		t.Run(name, func(t *testing.T) {
			id := createDocument(t, c, acme, title)
			if got := findDocument(t, c, id); got.ID != id || got.UnitID != acme || got.Title != title || got.Version != 1 {
				t.Errorf("document = %+v, want %q in %s at version 1", got, title, acme)
			}
		})
	}

	p := c.Post(t, "/api/documents", map[string]any{"unit_id": unknownID, "title": "Plan"}, asCaller).Problem(t, http.StatusConflict)
	if p.Detail != "the unit does not exist" {
		t.Errorf("detail = %q, want the missing unit", p.Detail)
	}
	_ = c.Get(t, "/api/documents/"+unknownID, asCaller).Problem(t, http.StatusNotFound)
}

func TestDocuments_InvalidInputIs400(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	acme := createUnit(t, c, nil, "Acme")
	id := createDocument(t, c, acme, "Plan")

	for _, query := range []string{"unit_id=nope", "version=nope", "title=%00", "unit_id[like]=0", "name=a", "sort=name", "cursor=nope", "page=0", "size=101"} {
		t.Run(query, func(t *testing.T) {
			_ = c.Get(t, "/api/documents?"+query, asCaller).Problem(t, http.StatusBadRequest)
		})
	}
	_ = c.Get(t, "/api/documents/nope", asCaller).Problem(t, http.StatusBadRequest)
	_ = c.Post(t, "/api/documents", `{"title":"Plan"}`, asCaller).Problem(t, http.StatusBadRequest)
	for name, title := range map[string]string{"blank": " ", "a NUL": "a\x00", "too long": strings.Repeat("a", 201)} {
		t.Run(name, func(t *testing.T) {
			_ = c.Post(t, "/api/documents", map[string]any{"unit_id": acme, "title": title}, asCaller).Problem(t, http.StatusBadRequest)
			_ = c.Put(t, "/api/documents/"+id, map[string]any{"title": title}, asCaller, webtest.IfMatch(1)).Problem(t, http.StatusBadRequest)
		})
	}
	if got := findDocument(t, c, id); got.Title != "Plan" || got.Version != 1 {
		t.Errorf("document = %+v, want it unchanged", got)
	}
}

func TestDocuments_ListPagesWithTheExactTotal(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	parent := createUnit(t, c, nil, "parent")
	child := createUnit(t, c, parent, "child")
	empty := createUnit(t, c, child, "empty")

	var all, inParent, inChild []string
	for i := range 11 {
		unitID, ids := parent, &inParent
		if i%3 == 0 {
			unitID, ids = child, &inChild
		}
		id := createDocument(t, c, unitID, fmt.Sprintf("title-%d", i/6))
		*ids = append(*ids, id)
		all = append(all, id)
	}

	for name, tc := range map[string]struct {
		filter string
		want   []string
	}{
		"every unit":                   {"", all},
		"a unit, not its descendants":  {"unit_id=" + parent, inParent},
		"a child, not its parent":      {"unit_id=" + child, inChild},
		"two units, each named itself": {"unit_id=" + parent + "&unit_id=" + child, all},
	} {
		for _, order := range []string{"title", "created_at", "version"} {
			t.Run(name+" by "+order, func(t *testing.T) {
				list := "/api/documents?" + tc.filter + "&sort=" + order
				byNumber := documentIDs(pagesByNumber[document](t, c, asCaller, list, len(tc.want)))
				byCursor := documentIDs(pagesByCursor[document](t, c, asCaller, list, len(tc.want)))
				if !slices.Equal(byNumber, tc.want) || !slices.Equal(byCursor, tc.want) {
					t.Errorf("by number %v, by cursor %v, want %v", byNumber, byCursor, tc.want)
				}
			})
		}
	}

	for _, unitID := range []string{empty, unknownID} {
		p := webtest.Decode[web.Page[document]](t, c.Get(t, "/api/documents?unit_id="+unitID, asCaller), http.StatusOK)
		if len(p.Items) != 0 || p.Total == nil || *p.Total != 0 || p.More {
			t.Errorf("documents in %s = %+v, want none", unitID, p)
		}
	}
}

func documentIDs(documents []document) []string {
	out := make([]string, len(documents))
	for i, d := range documents {
		out[i] = d.ID
	}
	return out
}

func TestDocuments_RenameNeedsTheCurrentVersion(t *testing.T) {
	c := startWithOperator(t, integration.Database(t)).Client()
	acme := createUnit(t, c, nil, "Acme")
	id := createDocument(t, c, acme, "Plan")
	other := createDocument(t, c, acme, "Plan")
	before := findDocument(t, c, id)
	rename := func(id, title string, headers ...webtest.Header) *webtest.Response {
		return c.Put(t, "/api/documents/"+id, map[string]any{"title": title}, append(headers, asCaller)...)
	}

	_ = rename(id, "Unguarded").Problem(t, http.StatusPreconditionRequired)
	_ = rename(id, "Malformed", webtest.Header{Name: "If-Match", Value: "1"}).Problem(t, http.StatusBadRequest)
	_ = rename(id, "Ahead", webtest.IfMatch(2)).Problem(t, http.StatusPreconditionFailed)
	_ = rename(unknownID, "Nowhere", webtest.IfMatch(1)).Problem(t, http.StatusNotFound)
	if got := findDocument(t, c, id); got != before {
		t.Errorf("document = %+v, want it unchanged from %+v", got, before)
	}

	got := webtest.Decode[document](t, rename(id, "Final plan", webtest.IfMatch(1)), http.StatusOK)
	if got.ID != id || got.Version != 2 {
		t.Errorf("renamed = %+v, want %s at version 2", got, id)
	}
	_ = rename(id, "Stale", webtest.IfMatch(1)).Problem(t, http.StatusPreconditionFailed)

	after := findDocument(t, c, id)
	if after.Title != "Final plan" || after.Version != 2 || after.UnitID != acme || !after.CreatedAt.Equal(before.CreatedAt) || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Errorf("document = %+v, want only its title, version, and update time changed from %+v", after, before)
	}
	if got := findDocument(t, c, other); got.Title != "Plan" || got.Version != 1 {
		t.Errorf("the other document = %+v, want it unchanged", got)
	}
}

func TestDocuments_OneOfTheRenamesAtAVersionWins(t *testing.T) {
	s := startWithOperator(t, integration.Database(t))
	c := s.Client()
	id := createDocument(t, c, createUnit(t, c, nil, "Acme"), "Plan")

	statuses := make([]int, 8)
	t.Run("at once", func(t *testing.T) {
		for i := range statuses {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				own := webtest.NewClient(s.URL())
				statuses[i] = own.Put(t, "/api/documents/"+id, map[string]any{"title": fmt.Sprintf("Plan %d", i)}, asCaller, webtest.IfMatch(1)).Status
			})
		}
	})

	winner := slices.Index(statuses, http.StatusOK)
	for i, status := range statuses {
		if i != winner && status != http.StatusPreconditionFailed {
			t.Errorf("statuses = %v, want one 200 and the rest 412", statuses)
			break
		}
	}
	if got := findDocument(t, c, id); winner < 0 || got.Title != fmt.Sprintf("Plan %d", winner) || got.Version != 2 {
		t.Errorf("document = %+v after %v, want the winner's title at version 2", got, statuses)
	}
}
