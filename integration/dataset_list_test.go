//go:build integration

package integration_test

import (
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const maxPageSize = 100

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

func (l listing[Got, Want]) assertMatches(t *testing.T, c getter, caller webtest.Header) {
	t.Helper()
	for number := 1; number <= l.pages(maxPageSize); number++ {
		l.page(t, c, caller, byNumber(number, maxPageSize))
	}
	if l.continues {
		l.walk(t, c, caller, maxPageSize)
	}
}

func unitListings(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID) []listing[datedUnit, dataset.Unit] {
	t.Helper()
	var all []listing[datedUnit, dataset.Unit]
	for _, o := range unitOrders {
		all = append(all, unitListing(t, e, subject, o))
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
	add := func(o order, filter evaluator.DocumentOptions) evaluator.List[dataset.Document] {
		l := documentListing(t, e, subject, o, filter)
		all = append(all, l)
		return l.want
	}
	unitID := unitForNone
	for _, o := range documentOrders {
		if want := add(o, evaluator.DocumentOptions{}); len(want) > 0 {
			unitID = fullestUnit(want)
		}
	}
	for _, o := range []order{{"title", true}, {"-updated_at", true}} {
		add(o, evaluator.DocumentOptions{UnitID: unitID})
		for _, pattern := range titlePatterns {
			add(o, evaluator.DocumentOptions{TitleLike: pattern})
			add(o, evaluator.DocumentOptions{UnitID: unitID, TitleLike: pattern})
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
	p := proofAt(t, dataset.Docs2K)
	d, e := p.data, p.evaluator
	serviceReader, _ := d.Reader(dataset.ServiceReader)
	requireATitleRepeatedAcrossPages(t, e, serviceReader)

	db := migratedByTheService(t)
	load(t, db, d)
	eachForm(t, func(t *testing.T, form access.Form) {
		c := integration.Start(t, integration.Options{Database: db, Env: under(form)}).Client()
		for _, reader := range p.readers {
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
