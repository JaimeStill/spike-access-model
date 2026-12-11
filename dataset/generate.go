package dataset

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"time"
	"uuid"
)

// Seed is the seed every consumer generates from, so that they all hold the
// same rows.
const Seed uint64 = 20260101

const (
	reader        = "reader"
	editor        = "editor"
	operator      = "operator"
	administrator = "administrator"
)

// Generate returns the dataset of one size. The same seed and size always
// give the same rows, in the same order. A grown size holds the rows of the
// smaller size first in every slice, and the rows it adds refer to the
// smaller size's subjects, units, and documents in one grant alone, the
// second one of [LargestOrganization]. Creation times differ and each ID
// follows its row's, across units, documents, and subjects. Generate panics
// on a size that isn't one of the constants.
func Generate(seed uint64, size Size) *Dataset {
	var s scale
	switch size {
	case Docs2K, Docs20K:
		s = small
	case Docs100K, Docs1M:
		s = full
	default:
		panic(fmt.Sprintf("dataset: unknown size %d", size))
	}
	g := &generator{
		Dataset:  &Dataset{},
		rng:      rand.New(rand.NewPCG(seed, 0)),
		now:      time.Date(2025, time.January, 1, 0, 0, 0, 0, time.UTC),
		titles:   titles(),
		children: map[int]int{},
	}
	g.addLabelSets()
	g.addBase(s.base, s.cast)
	if size == Docs20K || size == Docs1M {
		g.addGrowth(s.growth)
	}
	return g.Dataset
}

type generator struct {
	*Dataset
	rng      *rand.Rand
	now      time.Time
	titles   []string
	depths   []int
	children map[int]int
}

func (g *generator) addBase(b batch, c cast) {
	g.addReaders()
	people, machines := g.addPeople(b.people - len(g.Readers))
	g.addNesting(c.nesting)
	g.addChain(5)
	oneGroup := g.addGroups(1)
	manyGroups := g.addGroups(c.manyGroups)
	made := len(g.Nesting) + len(g.Chain) + len(oneGroup) + len(manyGroups)
	background := crowd{people: people, machines: machines, groups: g.addGroups(b.groups - made)}

	f := &forest{generator: g}
	first := f.plantOrganization(b.organizations[0], c.small, c.large)
	second := f.plantOrganization(b.organizations[1], c.labeled, c.top, c.deepest)
	third := f.plantOrganization(b.organizations[2], c.machine, c.oneGroup)
	fourth := f.plantOrganization(b.organizations[3], c.overlap)
	labeled, top, deepest := second.branches[0], second.branches[1], second.branches[2]
	overlap := fourth.branches[0]
	docs := f.addDocuments(labeled, top)

	g.addUnitGrant(g.reader(SmallUnit), first.branches[0].root)
	g.addUnitGrant(g.reader(LargeUnit), first.branches[1].root)
	g.addUnitGrant(g.reader(LargestOrganization), first.root)
	g.addUnitGrant(g.reader(OverlappingGrants), fourth.root)
	g.addUnitGrant(g.reader(OverlappingGrants), overlap.root)
	g.addUnitGrant(g.reader(MachineUnit), third.branches[0].root)
	g.addMembership(oneGroup[0], g.reader(OneGroup))
	g.addUnitGrant(oneGroup[0], third.branches[1].root)
	g.joinNesting(top, deepest)
	g.joinManyGroups(manyGroups)
	g.addLabeledPair(labeled, docs)
	g.addServiceReaders()
	g.addBackground(background, 0)

	one, shared := docs.pickUnlabeled(overlap)
	named := []share{{one, g.reader(OneDocument)}, {shared, g.reader(OverlappingGrants)}}
	for _, d := range g.rng.Perm(len(docs.labels)) {
		if len(named) == 2+c.heavyGrants {
			break
		}
		if d != one && d != shared {
			named = append(named, share{d, g.reader(HeavyRecipient)})
		}
	}
	docs.share(background, b.shared, named)
}

func (g *generator) addGrowth(b batch) {
	people, machines := g.addPeople(b.people)
	background := crowd{people: people, machines: machines, groups: g.addGroups(b.groups)}
	firstUnit := len(g.Units)
	f := &forest{generator: g}
	for _, o := range b.organizations {
		f.plantOrganization(o)
	}
	docs := f.addDocuments()
	g.addUnitGrant(g.reader(LargestOrganization), firstUnit)
	g.addBackground(background, firstUnit)
	docs.share(background, b.shared, nil)
}

func (g *generator) addServiceReaders() {
	for _, l := range g.Labels {
		g.addSubjectLabel(g.reader(ServiceOperator), l.Name)
	}
	g.Grants = append(g.Grants,
		Grant{SubjectID: g.reader(ServiceReader), Role: reader},
		Grant{SubjectID: g.reader(ServiceOperator), Role: operator},
		Grant{SubjectID: g.reader(ServiceAdministrator), Role: administrator},
	)
}

func (g *generator) addUnitGrant(subject uuid.UUID, unit int) {
	g.addGrant(subject, reader, g.Units[unit].ID)
}

func (g *generator) addGrant(subject uuid.UUID, role string, resource uuid.UUID) {
	g.Grants = append(g.Grants, Grant{SubjectID: subject, Role: role, ResourceID: &resource})
}

func (g *generator) readerOrEditor() string {
	if g.oneIn(3) {
		return editor
	}
	return reader
}

func (g *generator) tick() time.Time {
	g.now = g.now.Add(time.Duration(1+g.rng.IntN(60_000)) * time.Millisecond)
	return g.now
}

func (g *generator) newID(created time.Time) uuid.UUID {
	var id uuid.UUID
	binary.BigEndian.PutUint64(id[:8], uint64(created.UnixMilli())<<16|7<<12|g.rng.Uint64N(1<<12))
	binary.BigEndian.PutUint64(id[8:], 0b10<<62|g.rng.Uint64N(1<<62))
	return id
}

func (g *generator) updatedAfter(created time.Time) time.Time {
	return created.Add(time.Duration(g.rng.Int64N(int64(90*24*time.Hour/time.Microsecond))) * time.Microsecond)
}

func (g *generator) oneIn(n int) bool { return g.rng.IntN(n) == 0 }
