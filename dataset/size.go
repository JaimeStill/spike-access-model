package dataset

// Size names how much data [Generate] makes.
type Size int

const (
	// Docs2K is 2,000 documents: the shape of Docs100K, scaled down.
	Docs2K Size = iota
	// Docs20K is every row of Docs2K and ten times its documents.
	Docs20K
	// Docs100K is 100,000 documents.
	Docs100K
	// Docs1M is every row of Docs100K and ten times its documents.
	Docs1M
)

type extent struct {
	units     int
	documents int
}

type batch struct {
	people        int
	groups        int
	shared        int
	organizations []extent
}

type cast struct {
	heavyGrants int
	manyGroups  int
	nesting     []int

	small    extent
	large    extent
	labeled  extent
	top      extent
	deepest  extent
	machine  extent
	oneGroup extent
	overlap  extent
}

type scale struct {
	base   batch
	cast   cast
	growth batch
}

var small = scale{
	base: batch{
		people: 200, groups: 80, shared: 400,
		organizations: []extent{{80, 1_000}, {40, 500}, {24, 300}, {16, 200}},
	},
	cast: cast{
		heavyGrants: 200,
		manyGroups:  10,
		nesting:     []int{1, 3, 8, 14, 24},
		small:       extent{2, 20},
		large:       extent{16, 200},
		labeled:     extent{4, 100},
		top:         extent{4, 100},
		deepest:     extent{2, 50},
		machine:     extent{3, 50},
		oneGroup:    extent{3, 50},
		overlap:     extent{3, 50},
	},
	growth: batch{
		people: 1_800, groups: 720, shared: 3_600,
		organizations: []extent{{800, 10_000}, {256, 3_200}, {160, 2_000}, {112, 1_400}, {72, 900}, {40, 500}},
	},
}

var full = scale{
	base: batch{
		people: 5_000, groups: 700, shared: 20_000,
		organizations: []extent{{500, 50_000}, {250, 25_000}, {150, 15_000}, {100, 10_000}},
	},
	cast: cast{
		heavyGrants: 10_000,
		manyGroups:  100,
		nesting:     []int{1, 9, 40, 150, 300},
		small:       extent{3, 150},
		large:       extent{100, 10_000},
		labeled:     extent{10, 1_000},
		top:         extent{10, 1_000},
		deepest:     extent{5, 500},
		machine:     extent{5, 500},
		oneGroup:    extent{5, 500},
		overlap:     extent{5, 500},
	},
	growth: batch{
		people: 45_000, groups: 6_300, shared: 180_000,
		organizations: []extent{{5_000, 500_000}, {1_600, 160_000}, {1_000, 100_000}, {700, 70_000}, {450, 45_000}, {250, 25_000}},
	},
}
