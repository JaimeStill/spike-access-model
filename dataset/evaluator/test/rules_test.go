package evaluator_test

import (
	"testing"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
)

func TestDocuments_ReadableOnlyByPassingEverySetOnThem(t *testing.T) {
	const person = 9
	for name, tc := range map[string]struct {
		held []string
		want []string
	}{
		"no label":                   {nil, []string{"plain"}},
		"one label of the all set":   {[]string{"all1"}, []string{"plain"}},
		"both labels of the all set": {[]string{"all1", "all2"}, []string{"plain", "all"}},
		"one label of the any set":   {[]string{"any2"}, []string{"plain", "any"}},
		"one label of each set":      {[]string{"all1", "any1"}, []string{"plain", "any"}},
		"enough labels of both sets": {[]string{"all1", "all2", "any1"}, []string{"plain", "all", "any", "both"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := &dataset.Dataset{
				Units: []dataset.Unit{{ID: id(1), Name: "unit"}},
				Documents: []dataset.Document{
					{ID: id(2), UnitID: id(1), Title: "plain"},
					{ID: id(3), UnitID: id(1), Title: "all"},
					{ID: id(4), UnitID: id(1), Title: "any"},
					{ID: id(5), UnitID: id(1), Title: "both"},
				},
				Grants:    []dataset.Grant{{SubjectID: id(person), Role: "reader", ResourceID: new(id(1))}},
				LabelSets: []dataset.LabelSet{{Name: "every", Mode: dataset.All}, {Name: "some", Mode: dataset.Any}},
				Labels: []dataset.Label{
					{Name: "all1", Set: "every"}, {Name: "all2", Set: "every"},
					{Name: "any1", Set: "some"}, {Name: "any2", Set: "some"},
				},
				ResourceLabels: []dataset.ResourceLabel{
					{ResourceID: id(3), Label: "all1"}, {ResourceID: id(3), Label: "all2"},
					{ResourceID: id(4), Label: "any1"}, {ResourceID: id(4), Label: "any2"},
					{ResourceID: id(5), Label: "all1"}, {ResourceID: id(5), Label: "any1"}, {ResourceID: id(5), Label: "all2"},
				},
			}
			for _, label := range tc.held {
				d.SubjectLabels = append(d.SubjectLabels, dataset.SubjectLabel{SubjectID: id(person), Label: label})
			}
			equal(t, "documents", titles(documents(t, evaluate(t, d), id(person), evaluator.DocumentOptions{})), tc.want)
		})
	}
}

func TestUnits_ALabeledUnitBlocksNothingBeneathIt(t *testing.T) {
	d := &dataset.Dataset{
		Units:          []dataset.Unit{{ID: id(1), Name: "labeled"}, {ID: id(2), ParentID: new(id(1)), Name: "child"}},
		Documents:      []dataset.Document{{ID: id(3), UnitID: id(1), Title: "inside"}},
		Grants:         []dataset.Grant{{SubjectID: id(9), Role: "reader", ResourceID: new(id(1))}},
		LabelSets:      []dataset.LabelSet{{Name: "set", Mode: dataset.All}},
		Labels:         []dataset.Label{{Name: "label", Set: "set"}},
		ResourceLabels: []dataset.ResourceLabel{{ResourceID: id(1), Label: "label"}},
	}
	e := evaluate(t, d)
	equal(t, "units", names(units(t, e, id(9))), []string{"child"})
	equal(t, "documents", titles(documents(t, e, id(9), evaluator.DocumentOptions{})), []string{"inside"})
}

func TestNew_RefusesFactsItCannotJudge(t *testing.T) {
	for name, d := range map[string]*dataset.Dataset{
		"a unit before its parent": {
			Units: []dataset.Unit{{ID: id(2), ParentID: new(id(1))}, {ID: id(1)}},
		},
		"a document in a missing unit": {Documents: []dataset.Document{{ID: id(2), UnitID: id(1)}}},
		"an unknown role":              {Grants: []dataset.Grant{{SubjectID: id(9), Role: "owner"}}},
		"a label in no set": {
			Labels:         []dataset.Label{{Name: "label", Set: "set"}},
			ResourceLabels: []dataset.ResourceLabel{{ResourceID: id(1), Label: "label"}},
		},
		"an unknown mode": {
			LabelSets:      []dataset.LabelSet{{Name: "set", Mode: "most"}},
			Labels:         []dataset.Label{{Name: "label", Set: "set"}},
			ResourceLabels: []dataset.ResourceLabel{{ResourceID: id(1), Label: "label"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := evaluator.New(d); err == nil {
				t.Error("New accepted the dataset")
			}
		})
	}
}
