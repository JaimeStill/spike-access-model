package dataset

import (
	"slices"
	"uuid"
)

const (
	blockSize = 10
	maxJoined = 3
	maxHeld   = 4
)

type crowd struct {
	people   []uuid.UUID
	machines []uuid.UUID
	groups   []uuid.UUID
}

func (c crowd) pick(g *generator) uuid.UUID {
	if g.oneIn(5) {
		return c.groups[g.rng.IntN(len(c.groups))]
	}
	return c.people[g.rng.IntN(len(c.people))]
}

func (g *generator) addSubject(kind Kind) uuid.UUID {
	id := g.newID(g.tick())
	g.Subjects = append(g.Subjects, Subject{ID: id, Kind: kind})
	return id
}

func (g *generator) addReaders() {
	for _, name := range readerNames {
		kind := Human
		if name == MachineUnit {
			kind = Machine
		}
		g.Readers = append(g.Readers, Reader{Name: name, SubjectID: g.addSubject(kind)})
	}
}

func (g *generator) reader(name string) uuid.UUID {
	id, ok := g.Reader(name)
	if !ok {
		panic("dataset: no reader named " + name)
	}
	return id
}

func (g *generator) addPeople(n int) (people, machines []uuid.UUID) {
	for i := range n {
		if i%10 == 9 {
			machines = append(machines, g.addSubject(Machine))
		} else {
			people = append(people, g.addSubject(Human))
		}
	}
	return people, machines
}

func (g *generator) addGroups(n int) []uuid.UUID {
	groups := make([]uuid.UUID, n)
	for i := range groups {
		groups[i] = g.addSubject(Group)
	}
	return groups
}

func (g *generator) addMembership(group, member uuid.UUID) {
	g.Memberships = append(g.Memberships, Membership{GroupID: group, MemberID: member})
}

func (g *generator) addChain(n int) {
	g.Chain = g.addGroups(n)
	for i := 1; i < n; i++ {
		g.addMembership(g.Chain[i-1], g.Chain[i])
	}
}

func (g *generator) addNesting(widths []int) {
	var above []uuid.UUID
	for depth, width := range widths {
		level := g.addGroups(width)
		for i, group := range level {
			if depth == 0 {
				continue
			}
			first := g.rng.IntN(len(above))
			g.addMembership(above[first], group)
			last := depth == len(widths)-1 && i == width-1
			if len(above) > 1 && (last || g.oneIn(10)) {
				second := (first + 1 + g.rng.IntN(len(above)-1)) % len(above)
				g.addMembership(above[second], group)
			}
		}
		g.Nesting = append(g.Nesting, level...)
		above = level
	}
}

func (g *generator) joinNesting(top, deepest tree) {
	last := g.Nesting[len(g.Nesting)-1]
	g.addMembership(last, g.reader(NestedGroup))
	g.addUnitGrant(last, deepest.root)
	g.addUnitGrant(g.Nesting[0], top.root)
	g.addSubjectLabel(g.Nesting[0], narrowLabel(Any))
}

func (g *generator) joinManyGroups(groups []uuid.UUID) {
	var units []int
	for _, u := range g.rng.Perm(len(g.Units)) {
		if g.Units[u].ParentID != nil {
			units = append(units, u)
		}
	}
	for i, group := range groups {
		g.addMembership(group, g.reader(ManyGroups))
		g.addUnitGrant(group, units[i])
	}
}

func (g *generator) addBackground(c crowd, firstUnit int) {
	g.nestBlocks(c.groups)
	units := g.Units[firstUnit:]
	grant := func(subject uuid.UUID) {
		g.addGrant(subject, g.readerOrEditor(), units[g.rng.IntN(len(units))].ID)
	}
	for _, person := range c.people {
		for _, group := range g.distinct(c.groups, g.rng.IntN(maxJoined+1)) {
			g.addMembership(group, person)
		}
		if g.oneIn(2) {
			grant(person)
		}
		if g.oneIn(3) {
			g.addRandomLabels(person, 1+g.rng.IntN(maxHeld))
		}
	}
	for _, machine := range c.machines {
		grant(machine)
	}
	for _, group := range c.groups {
		grant(group)
		if g.oneIn(5) {
			g.addRandomLabels(group, 1)
		}
	}
}

func (g *generator) distinct(groups []uuid.UUID, n int) []uuid.UUID {
	var picked []uuid.UUID
	for len(picked) < n {
		if group := groups[g.rng.IntN(len(groups))]; !slices.Contains(picked, group) {
			picked = append(picked, group)
		}
	}
	return picked
}

func (g *generator) nestBlocks(groups []uuid.UUID) {
	for start := 0; start+blockSize <= len(groups); start += 2 * blockSize {
		block := groups[start : start+blockSize]
		for i := 1; i < blockSize; i++ {
			g.addMembership(block[(i-1)/3], block[i])
		}
	}
}
