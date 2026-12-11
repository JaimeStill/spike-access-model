package dataset

import (
	"slices"
	"strconv"
	"uuid"
)

const (
	maxDepth    = 6
	noUnit      = -1
	ownedByRoot = 3
)

var unitWords = []string{
	"audit", "benefits", "billing", "compliance", "design", "engineering", "facilities", "finance",
	"legal", "logistics", "marketing", "operations", "payroll", "procurement", "research", "sales",
	"security", "strategy", "support", "training",
}

type tree struct {
	root          int
	firstPosition int
	documents     int
	branches      []tree
}

type forest struct {
	*generator
	homes []int
}

func (f *forest) plantOrganization(size extent, branches ...extent) tree {
	rest := size
	for _, b := range branches {
		rest.units -= b.units
		rest.documents -= b.documents
	}
	organization := f.plant(noUnit, rest)
	for _, b := range branches {
		organization.branches = append(organization.branches, f.plant(organization.root, b))
	}
	return organization
}

func (f *forest) plant(parent int, size extent) tree {
	root := len(f.Units)
	f.addUnit(parent)
	for i := 1; i < size.units; i++ {
		above := root + i - 1
		if parent != noUnit || i >= maxDepth {
			above = root + f.rng.IntN(i)
			for f.depths[above] == maxDepth {
				above = root + f.rng.IntN(i)
			}
		}
		f.addUnit(above)
	}
	planted := tree{root: root, firstPosition: len(f.homes), documents: size.documents}
	f.fill(root, size)
	return planted
}

func (f *forest) fill(root int, size extent) {
	counts := make([]int, size.units)
	counts[0] = ownedByRoot
	bounds := make([]int, size.units)
	total := 0
	for i := range bounds {
		if i == 0 || !f.oneIn(10) {
			total += 1 << f.rng.IntN(10)
		}
		bounds[i] = total
	}
	for range size.documents - ownedByRoot {
		i, _ := slices.BinarySearch(bounds, 1+f.rng.IntN(total))
		counts[i]++
	}
	for i, n := range counts {
		f.homes = append(f.homes, slices.Repeat([]int{root + i}, n)...)
	}
}

func (g *generator) addUnit(parent int) {
	var parentID *uuid.UUID
	depth := 1
	if parent != noUnit {
		parentID = new(g.Units[parent].ID)
		depth = g.depths[parent] + 1
	}
	g.children[parent]++
	created := g.tick()
	g.Units = append(g.Units, Unit{
		ID:        g.newID(created),
		ParentID:  parentID,
		Name:      unitWords[g.rng.IntN(len(unitWords))] + strconv.Itoa(g.children[parent]),
		CreatedAt: created,
		UpdatedAt: g.updatedAfter(created),
	})
	g.depths = append(g.depths, depth)
}
