//go:build integration

package integration_test

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const maxPageSize = 100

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

var (
	unitOrders = []order{
		{"id", true},
		{"-id", true},
		{"parent_id", false},
		{"-parent_id", false},
		{"name", true},
		{"-name", true},
		{"version", true},
		{"-version", true},
		{"created_at", true},
		{"-created_at", true},
		{"updated_at", true},
		{"-updated_at", true},
		{"version,name", true},
		{"-version,name", false},
		{"-parent_id,name", false},
	}
	documentOrders = []order{
		{"id", true},
		{"-id", true},
		{"unit_id", true},
		{"-unit_id", true},
		{"title", true},
		{"-title", true},
		{"version", true},
		{"-version", true},
		{"created_at", true},
		{"-created_at", true},
		{"updated_at", true},
		{"-updated_at", true},
		{"-unit_id,-title", true},
		{"unit_id,-title", false},
		{"-title,updated_at", false},
	}
	titlePatterns = []string{"budget%", "%report_", `%pl_n\1%`}
)

type listing[Got, Want any] struct {
	path      string
	continues bool
	want      evaluator.List[Want]
	same      func(Got, Want) bool
}

func (l listing[Got, Want]) assertMatches(t *testing.T, c *webtest.Client, caller webtest.Header) {
	t.Helper()
	pages := max(1, (len(l.want)+maxPageSize-1)/maxPageSize)
	assertPage := func(position string, number int) string {
		t.Helper()
		target := fmt.Sprintf("%s&size=%d&%s", l.path, maxPageSize, position)
		p := webtest.Decode[web.Page[Got]](t, c.Get(t, target, caller), http.StatusOK)
		want, more := l.want.Page(number, maxPageSize), number < pages
		if p.Total == nil {
			t.Fatalf("%s: page %d has no total", target, number)
		}
		if *p.Total != len(l.want) || len(p.Items) != len(want) || p.More != more || (p.Next != "") != (more && l.continues) {
			t.Errorf("%s: page %d has %d rows, total %d, more %t, next %q; want %d rows, total %d, more %t, a next cursor: %t",
				target, number, len(p.Items), *p.Total, p.More, p.Next, len(want), len(l.want), more, more && l.continues)
		}
		for i := range min(len(p.Items), len(want)) {
			if !l.same(p.Items[i], *want[i]) {
				t.Errorf("%s: page %d, row %d = %+v, want %+v", target, number, i+1, p.Items[i], *want[i])
				break
			}
		}
		return p.Next
	}
	for number := 1; number <= pages; number++ {
		assertPage(fmt.Sprintf("page=%d", number), number)
	}
	if !l.continues {
		return
	}
	cursor := ""
	for number := 1; number <= pages; number++ {
		cursor = assertPage("cursor="+url.QueryEscape(cursor), number)
		if cursor == "" && number < pages {
			t.Fatalf("%s: page %d of %d has no cursor to the next", l.path, number, pages)
		}
	}
}

func listQuery(o order, filters url.Values) string {
	values := url.Values{"sort": {o.sort}}
	maps.Copy(values, filters)
	return "?" + values.Encode()
}

func unitListings(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID) []listing[datedUnit, dataset.Unit] {
	t.Helper()
	var all []listing[datedUnit, dataset.Unit]
	for _, o := range unitOrders {
		want, err := e.Units(subject, evaluator.UnitOptions{Sort: o.sorts()})
		if err != nil {
			t.Fatalf("evaluate the units by %s: %v", o.sort, err)
		}
		all = append(all, listing[datedUnit, dataset.Unit]{"/api/units" + listQuery(o, nil), o.continues, want, sameUnit})
	}
	return all
}

func fullestUnit(documents evaluator.List[dataset.Document]) uuid.UUID {
	counts := map[uuid.UUID]int{}
	var fullest uuid.UUID
	for _, d := range documents {
		counts[d.UnitID]++
		if counts[d.UnitID] > counts[fullest] {
			fullest = d.UnitID
		}
	}
	return fullest
}

func documentListings(t *testing.T, e *evaluator.Evaluator, subject, unitForNone uuid.UUID) []listing[document, dataset.Document] {
	t.Helper()
	var all []listing[document, dataset.Document]
	add := func(o order, unitID uuid.UUID, pattern string) evaluator.List[dataset.Document] {
		want, err := e.Documents(subject, evaluator.DocumentOptions{Sort: o.sorts(), UnitID: unitID, TitleLike: pattern})
		if err != nil {
			t.Fatalf("evaluate the documents by %s: %v", o.sort, err)
		}
		filters := url.Values{}
		if unitID != uuid.Nil() {
			filters.Set("unit_id", unitID.String())
		}
		if pattern != "" {
			filters.Set("title[like]", pattern)
		}
		all = append(all, listing[document, dataset.Document]{"/api/documents" + listQuery(o, filters), o.continues, want, sameDocument})
		return want
	}
	unitID := unitForNone
	for _, o := range documentOrders {
		if want := add(o, uuid.Nil(), ""); len(want) > 0 {
			unitID = fullestUnit(want)
		}
	}
	for _, o := range []order{{"title", true}, {"-updated_at", true}} {
		add(o, unitID, "")
		for _, pattern := range titlePatterns {
			add(o, uuid.Nil(), pattern)
			add(o, unitID, pattern)
		}
	}
	return all
}

func requireATitleRepeatedAcrossPages(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID) {
	t.Helper()
	list, err := e.Documents(subject, evaluator.DocumentOptions{Sort: []evaluator.Sort{{Field: "title"}}})
	if err != nil {
		t.Fatalf("evaluate the documents by title: %v", err)
	}
	for i := maxPageSize; i < len(list); i += maxPageSize {
		if list[i].Title == list[i-1].Title {
			return
		}
	}
	t.Fatal("no title repeats from the end of one page to the start of the next")
}

func TestDataset_EveryReadersListsMatchTheEvaluator(t *testing.T) {
	d := dataset.Generate(dataset.Seed, dataset.Docs2K)
	e, err := evaluator.New(d)
	if err != nil {
		t.Fatalf("the evaluator: %v", err)
	}
	serviceReader, _ := d.Reader(dataset.ServiceReader)
	requireATitleRepeatedAcrossPages(t, e, serviceReader)

	db := migratedByTheService(t)
	load(t, db, d)
	eachForm(t, func(t *testing.T, form access.Form) {
		c := integration.Start(t, integration.Options{Database: db, Env: under(form)}).Client()
		for _, reader := range d.Readers {
			t.Run(reader.Name, func(t *testing.T) {
				t.Parallel()
				caller := as(reader.SubjectID.String())
				for _, l := range unitListings(t, e, reader.SubjectID) {
					l.assertMatches(t, c, caller)
				}
				for _, l := range documentListings(t, e, reader.SubjectID, d.Documents[0].UnitID) {
					l.assertMatches(t, c, caller)
				}
			})
		}
	})
}
