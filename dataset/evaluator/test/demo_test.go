package evaluator_test

import (
	"encoding/json"
	"os"
	"testing"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/evaluator"
)

const finance = "5eed0002-0000-4000-8000-000000000005"

func demo(t *testing.T) *dataset.Dataset {
	t.Helper()
	text, err := os.ReadFile("../../../data/seeds/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Subjects []struct {
			ID   uuid.UUID
			Kind dataset.Kind
		}
		Memberships []struct {
			GroupID  uuid.UUID `json:"group_id"`
			MemberID uuid.UUID `json:"member_id"`
		}
		Units []struct {
			ID       uuid.UUID
			ParentID *uuid.UUID `json:"parent_id"`
			Name     string
		}
		Documents []struct {
			ID     uuid.UUID
			UnitID uuid.UUID `json:"unit_id"`
			Title  string
		}
		Grants []struct {
			SubjectID  uuid.UUID `json:"subject_id"`
			Role       string
			ResourceID *uuid.UUID `json:"resource_id"`
		}
		LabelSets     []dataset.LabelSet `json:"label_sets"`
		Labels        []dataset.Label
		SubjectLabels []struct {
			SubjectID uuid.UUID `json:"subject_id"`
			Label     string
		} `json:"subject_labels"`
		DocumentLabels []struct {
			DocumentID uuid.UUID `json:"document_id"`
			Label      string
		} `json:"document_labels"`
	}
	if err := json.Unmarshal(text, &state); err != nil {
		t.Fatal(err)
	}
	d := &dataset.Dataset{LabelSets: state.LabelSets, Labels: state.Labels}
	for _, s := range state.Subjects {
		d.Subjects = append(d.Subjects, dataset.Subject{ID: s.ID, Kind: s.Kind})
	}
	for _, m := range state.Memberships {
		d.Memberships = append(d.Memberships, dataset.Membership{GroupID: m.GroupID, MemberID: m.MemberID})
	}
	for _, u := range state.Units {
		d.Units = append(d.Units, dataset.Unit{ID: u.ID, ParentID: u.ParentID, Name: u.Name})
	}
	for _, doc := range state.Documents {
		d.Documents = append(d.Documents, dataset.Document{ID: doc.ID, UnitID: doc.UnitID, Title: doc.Title})
	}
	for _, g := range state.Grants {
		d.Grants = append(d.Grants, dataset.Grant{SubjectID: g.SubjectID, Role: g.Role, ResourceID: g.ResourceID})
	}
	for _, l := range state.SubjectLabels {
		d.SubjectLabels = append(d.SubjectLabels, dataset.SubjectLabel{SubjectID: l.SubjectID, Label: l.Label})
	}
	for _, l := range state.DocumentLabels {
		d.ResourceLabels = append(d.ResourceLabels, dataset.ResourceLabel{ResourceID: l.DocumentID, Label: l.Label})
	}
	return d
}

func TestDemo_EachCallerReadsTheHandWrittenAnswers(t *testing.T) {
	e := evaluate(t, demo(t))
	for name, tc := range map[string]struct {
		id                          string
		units, documents, inFinance []string
	}{
		"Alice": {
			id:        "5eed0001-0000-4000-8000-000000000001",
			units:     []string{"Engineering", "Platform", "Storage"},
			documents: []string{"Roadmap", "Runbook", "Backup plan"},
		},
		"Bob": {
			id:        "5eed0001-0000-4000-8000-000000000002",
			documents: []string{"Budget"},
			inFinance: []string{"Budget"},
		},
		"Carol": {
			id:        "5eed0001-0000-4000-8000-000000000003",
			units:     []string{"Northwind", "Engineering", "Platform", "Storage", "Finance"},
			documents: []string{"Handbook", "Roadmap", "Runbook", "Backup plan", "Budget"},
			inFinance: []string{"Budget"},
		},
		"Dave": {
			id:        "5eed0001-0000-4000-8000-000000000004",
			units:     []string{"Northwind", "Engineering", "Platform", "Storage", "Finance"},
			documents: []string{"Handbook", "Roadmap", "Backup plan", "Budget"},
			inFinance: []string{"Budget"},
		},
		"Erin": {id: "5eed0001-0000-4000-8000-000000000005"},
		"Finance reporter": {
			id:        "5eed0001-0000-4000-8000-000000000006",
			units:     []string{"Finance"},
			documents: []string{"Budget"},
			inFinance: []string{"Budget"},
		},
		"Frank": {
			id:        "5eed0001-0000-4000-8000-000000000011",
			units:     []string{"Engineering", "Platform", "Storage", "Finance"},
			documents: []string{"Handbook", "Roadmap", "Runbook", "Backup plan", "Budget", "Payroll"},
			inFinance: []string{"Budget", "Payroll"},
		},
		"Grace": {
			id:        "5eed0001-0000-4000-8000-000000000012",
			units:     []string{"Finance"},
			documents: []string{"Handbook", "Budget", "Payroll"},
			inFinance: []string{"Budget", "Payroll"},
		},
		"Backup agent": {
			id:        "5eed0001-0000-4000-8000-000000000013",
			units:     []string{"Engineering", "Platform", "Storage"},
			documents: []string{"Handbook", "Roadmap", "Runbook", "Backup plan"},
		},
		"Hana": {
			id:        "5eed0001-0000-4000-8000-000000000014",
			units:     []string{"Finance"},
			documents: []string{"Budget", "Payroll"},
			inFinance: []string{"Budget", "Payroll"},
		},
		"Ivan": {id: "5eed0001-0000-4000-8000-000000000015"},
		"the On call group": {
			id:        "5eed0001-0000-4000-8000-000000000010",
			units:     []string{"Engineering", "Platform", "Storage", "Finance"},
			documents: []string{"Handbook", "Roadmap", "Runbook", "Backup plan", "Budget", "Payroll"},
			inFinance: []string{"Budget", "Payroll"},
		},
		"the Staff group": {
			id:        "5eed0001-0000-4000-8000-000000000007",
			documents: []string{"Handbook"},
		},
		"an ID with no subject": {id: "5eed0001-0000-4000-8000-000000000099"},
	} {
		t.Run(name, func(t *testing.T) {
			caller := uuid.MustParse(tc.id)
			equal(t, "units", names(units(t, e, caller)), tc.units)
			equal(t, "documents", titles(documents(t, e, caller, evaluator.DocumentOptions{})), tc.documents)
			inFinance := documents(t, e, caller, evaluator.DocumentOptions{UnitID: uuid.MustParse(finance)})
			equal(t, "documents in Finance", titles(inFinance), tc.inFinance)
		})
	}
}
