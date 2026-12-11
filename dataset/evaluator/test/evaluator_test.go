package evaluator_test

import (
	"slices"
	"testing"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
)

func evaluate(t *testing.T, d *dataset.Dataset) *evaluator.Evaluator {
	t.Helper()
	e, err := evaluator.New(d)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func units(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID, sort ...evaluator.Sort) evaluator.List[dataset.Unit] {
	t.Helper()
	list, err := e.Units(subject, evaluator.UnitOptions{Sort: sort})
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func documents(t *testing.T, e *evaluator.Evaluator, subject uuid.UUID, o evaluator.DocumentOptions) evaluator.List[dataset.Document] {
	t.Helper()
	list, err := e.Documents(subject, o)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func names(list evaluator.List[dataset.Unit]) []string {
	var all []string
	for _, u := range list {
		all = append(all, u.Name)
	}
	return all
}

func titles(list evaluator.List[dataset.Document]) []string {
	var all []string
	for _, d := range list {
		all = append(all, d.Title)
	}
	return all
}

func equal(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func id(n byte) uuid.UUID { return uuid.UUID{15: n} }

func asc(field string) evaluator.Sort { return evaluator.Sort{Field: field} }

func desc(field string) evaluator.Sort { return evaluator.Sort{Field: field, Descending: true} }
