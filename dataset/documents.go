package dataset

import (
	"slices"
	"strconv"
	"uuid"
)

const maxHolders = 5

var (
	titleTopics = []string{
		"access", "annual", "budget", "capacity", "contract", "customer", "delivery", "equipment",
		"hiring", "incident", "inventory", "launch", "maintenance", "migration", "onboarding", "partner",
		"pricing", "product", "quality", "release", "safety", "travel", "vendor", "workplace",
	}
	titleForms = []string{
		"agenda", "analysis", "brief", "checklist", "digest", "estimate", "forecast", "guide",
		"handbook", "ledger", "memo", "minutes", "outline", "plan", "policy", "proposal",
		"record", "report", "review", "roadmap", "schedule", "statement", "summary", "survey",
	}
)

const titleNumbers = 30

func titles() []string {
	var all []string
	for _, topic := range titleTopics {
		for _, form := range titleForms {
			for n := range titleNumbers {
				all = append(all, topic+form+strconv.Itoa(n+1))
			}
		}
	}
	return all
}

type documents struct {
	*generator
	first       int
	atPositions []int
	labels      [][]string
}

type share struct {
	document int
	subject  uuid.UUID
}

func (f *forest) addDocuments(narrow ...tree) *documents {
	docs := &documents{
		generator:   f.generator,
		first:       len(f.Documents),
		atPositions: make([]int, len(f.homes)),
		labels:      make([][]string, len(f.homes)),
	}
	f.Documents = slices.Grow(f.Documents, len(f.homes))
	for i, position := range f.rng.Perm(len(f.homes)) {
		docs.atPositions[position] = i
		created := f.tick()
		f.Documents = append(f.Documents, Document{
			ID:        f.newID(created),
			UnitID:    f.Units[f.homes[position]].ID,
			Title:     f.titles[f.rng.IntN(len(f.titles))],
			CreatedAt: created,
			UpdatedAt: f.updatedAfter(created),
		})
	}
	docs.label(narrow)
	return docs
}

func (d *documents) share(c crowd, shared int, named []share) {
	taken := make(map[int]bool, len(named))
	for _, s := range named {
		taken[s.document] = true
	}
	holders := slices.Clone(named)
	for _, document := range d.rng.Perm(len(d.labels)) {
		if len(holders) == shared {
			break
		}
		if !taken[document] {
			holders = append(holders, share{document, c.pick(d.generator)})
		}
	}
	for i, s := range holders {
		subjects := []uuid.UUID{s.subject}
		for len(subjects) < 1+i%maxHolders {
			if subject := c.pick(d.generator); !slices.Contains(subjects, subject) {
				subjects = append(subjects, subject)
			}
		}
		for _, subject := range subjects {
			d.addGrant(subject, d.readerOrEditor(), d.Documents[d.first+s.document].ID)
		}
	}
}

func (d *documents) pickUnlabeled(within tree) (anywhere, inside int) {
	for position := within.firstPosition; ; position++ {
		if inside = d.atPositions[position]; d.labels[inside] == nil {
			break
		}
	}
	for {
		anywhere = d.rng.IntN(len(d.labels))
		if anywhere != inside && d.labels[anywhere] == nil {
			return anywhere, inside
		}
	}
}
