//go:build integration || standing

package integration_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"
)

var asCaller = webtest.Header{Name: "Dev-Subject", Value: "00000000-0000-7000-8000-0000000000aa"}

func as(id string) webtest.Header { return webtest.Header{Name: asCaller.Name, Value: id} }

var forms = []access.Form{access.Recursive, access.Closure}

func under(form access.Form) []string { return []string{"APP_ACCESS_FORM=" + string(form)} }

func eachForm(t *testing.T, test func(t *testing.T, form access.Form)) {
	t.Helper()
	for _, form := range forms {
		t.Run(string(form), func(t *testing.T) { test(t, form) })
	}
}

type unit struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
	Version  int64   `json:"version"`
}

type datedUnit struct {
	unit
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func sameUnit(got datedUnit, want dataset.Unit) bool {
	sameParent := got.ParentID == nil && want.ParentID == nil ||
		got.ParentID != nil && want.ParentID != nil && *got.ParentID == want.ParentID.String()
	return got.ID == want.ID.String() && sameParent && got.Name == want.Name && got.Version == 1 &&
		got.CreatedAt.Equal(want.CreatedAt) && got.UpdatedAt.Equal(want.UpdatedAt)
}

type document struct {
	ID        string    `json:"id"`
	UnitID    string    `json:"unit_id"`
	Title     string    `json:"title"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func sameDocument(got document, want dataset.Document) bool {
	return got.ID == want.ID.String() && got.UnitID == want.UnitID.String() && got.Title == want.Title && got.Version == 1 &&
		got.CreatedAt.Equal(want.CreatedAt) && got.UpdatedAt.Equal(want.UpdatedAt)
}

type order struct {
	sort      string
	continues bool
}

func (o order) sorts() []evaluator.Sort {
	var sorts []evaluator.Sort
	for field := range strings.SplitSeq(o.sort, ",") {
		name, descending := strings.CutPrefix(field, "-")
		sorts = append(sorts, evaluator.Sort{Field: name, Descending: descending})
	}
	return sorts
}

type getter interface {
	Get(t testing.TB, path string, headers ...webtest.Header) *webtest.Response
}

type listing[Got, Want any] struct {
	path      string
	continues bool
	want      evaluator.List[Want]
	same      func(Got, Want) bool
}

type position struct {
	query        string
	number, size int
}

func byNumber(number, size int) position {
	return position{fmt.Sprintf("page=%d", number), number, size}
}

func byCursor(cursor string, number, size int) position {
	return position{"cursor=" + url.QueryEscape(cursor), number, size}
}

func (l listing[Got, Want]) pages(size int) int { return max(1, (len(l.want)+size-1)/size) }

func (l listing[Got, Want]) page(t *testing.T, c getter, caller webtest.Header, at position) web.Page[Got] {
	t.Helper()
	target := fmt.Sprintf("%s&size=%d&%s", l.path, at.size, at.query)
	p := webtest.Decode[web.Page[Got]](t, c.Get(t, target, caller), http.StatusOK)
	want, more := l.want.Page(at.number, at.size), at.number < l.pages(at.size)
	if p.Total == nil {
		t.Fatalf("%s: page %d has no total", target, at.number)
	}
	if *p.Total != len(l.want) || len(p.Items) != len(want) || p.More != more || (p.Next != "") != (more && l.continues) {
		t.Errorf("%s: page %d has %d rows, total %d, more %t, next %q; want %d rows, total %d, more %t, a next cursor: %t",
			target, at.number, len(p.Items), *p.Total, p.More, p.Next, len(want), len(l.want), more, more && l.continues)
	}
	for i := range min(len(p.Items), len(want)) {
		if !l.same(p.Items[i], *want[i]) {
			t.Errorf("%s: page %d, row %d = %+v, want %+v", target, at.number, i+1, p.Items[i], *want[i])
			break
		}
	}
	return p
}

func (l listing[Got, Want]) walk(t *testing.T, c getter, caller webtest.Header, size int) []Got {
	t.Helper()
	var rows []Got
	cursor, pages := "", l.pages(size)
	for number := 1; number <= pages; number++ {
		p := l.page(t, c, caller, byCursor(cursor, number, size))
		rows = append(rows, p.Items...)
		if p.Next == "" && number < pages {
			t.Fatalf("%s: page %d of %d has no cursor to the next", l.path, number, pages)
		}
		cursor = p.Next
	}
	return rows
}

func listQuery(o order, filters url.Values) string {
	values := url.Values{"sort": {o.sort}}
	maps.Copy(values, filters)
	return "?" + values.Encode()
}
