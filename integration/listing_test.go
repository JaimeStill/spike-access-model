//go:build integration || standing

package integration_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
	"github.com/JaimeStill/spike-access-model/sdk/access"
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

const partOfAnAllSet = "part-of-an-all-set"

func firstPersonBlockedByPartOfAnAllSet(t *testing.T, d *dataset.Dataset, e *evaluator.Evaluator) dataset.Reader {
	t.Helper()
	allAsAny := *d
	allAsAny.LabelSets = slices.Clone(d.LabelSets)
	for i := range allAsAny.LabelSets {
		allAsAny.LabelSets[i].Mode = dataset.Any
	}
	mistaken, err := evaluator.New(&allAsAny)
	if err != nil {
		t.Fatalf("the evaluator with every set marked any: %v", err)
	}
	read := func(e *evaluator.Evaluator, subject uuid.UUID) int {
		documents, err := e.Documents(subject, evaluator.DocumentOptions{})
		if err != nil {
			t.Fatalf("evaluate the documents of %s: %v", subject, err)
		}
		return len(documents)
	}
	for _, s := range d.Subjects {
		named := slices.ContainsFunc(d.Readers, func(r dataset.Reader) bool { return r.SubjectID == s.ID })
		if named || s.Kind != dataset.Human {
			continue
		}
		reads := read(e, s.ID)
		if blocked := read(mistaken, s.ID) - reads; blocked > 0 {
			t.Logf("%s is %s, who reads %d documents and would read %d more if every all set were any", partOfAnAllSet, s.ID, reads, blocked)
			return dataset.Reader{Name: partOfAnAllSet, SubjectID: s.ID}
		}
	}
	t.Fatal("no background person is blocked from a document by holding only part of its labels from an all set")
	return dataset.Reader{}
}

type proof struct {
	data      *dataset.Dataset
	evaluator *evaluator.Evaluator
	readers   []dataset.Reader
}

func proofAt(t *testing.T, size dataset.Size) proof {
	t.Helper()
	d := dataset.Generate(dataset.Seed, size)
	e, err := evaluator.New(d)
	if err != nil {
		t.Fatalf("the evaluator: %v", err)
	}
	return proof{d, e, append(slices.Clone(d.Readers), firstPersonBlockedByPartOfAnAllSet(t, d, e))}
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

func unitsPath(o order) string { return "/api/units" + listQuery(o, nil) }

func documentsPath(o order, filter evaluator.DocumentOptions) string {
	filters := url.Values{}
	if filter.UnitID != uuid.Nil() {
		filters.Set("unit_id", filter.UnitID.String())
	}
	if filter.TitleLike != "" {
		filters.Set("title[like]", filter.TitleLike)
	}
	return "/api/documents" + listQuery(o, filters)
}

func unitListing(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID, o order) listing[datedUnit, dataset.Unit] {
	t.Helper()
	want, err := e.Units(subject, evaluator.UnitOptions{Sort: o.sorts()})
	if err != nil {
		t.Fatalf("evaluate the units by %s: %v", o.sort, err)
	}
	return listing[datedUnit, dataset.Unit]{unitsPath(o), o.continues, want, sameUnit}
}

func documentListing(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID, o order, filter evaluator.DocumentOptions) listing[document, dataset.Document] {
	t.Helper()
	path := documentsPath(o, filter)
	filter.Sort = o.sorts()
	want, err := e.Documents(subject, filter)
	if err != nil {
		t.Fatalf("evaluate the documents by %s: %v", o.sort, err)
	}
	return listing[document, dataset.Document]{path, o.continues, want, sameDocument}
}

func listQuery(o order, filters url.Values) string {
	values := url.Values{"sort": {o.sort}}
	maps.Copy(values, filters)
	return "?" + values.Encode()
}
