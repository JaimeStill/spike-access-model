package dataset_test

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/JaimeStill/spike-access-model/dataset"
)

type facts struct {
	*dataset.Dataset
	parents    map[uuid.UUID]uuid.UUID
	documents  map[uuid.UUID]dataset.Document
	kinds      map[uuid.UUID]dataset.Kind
	beneath    map[uuid.UUID]int
	grants     map[uuid.UUID][]dataset.Grant
	containers map[uuid.UUID][]uuid.UUID
	members    map[uuid.UUID][]uuid.UUID
	held       map[uuid.UUID][]string
	labels     map[uuid.UUID][]string
	sets       map[string]dataset.LabelSet
}

func gather(d *dataset.Dataset) *facts {
	f := &facts{
		Dataset:    d,
		parents:    map[uuid.UUID]uuid.UUID{},
		documents:  map[uuid.UUID]dataset.Document{},
		kinds:      map[uuid.UUID]dataset.Kind{},
		beneath:    map[uuid.UUID]int{},
		grants:     map[uuid.UUID][]dataset.Grant{},
		containers: map[uuid.UUID][]uuid.UUID{},
		members:    map[uuid.UUID][]uuid.UUID{},
		held:       map[uuid.UUID][]string{},
		labels:     map[uuid.UUID][]string{},
		sets:       map[string]dataset.LabelSet{},
	}
	for _, u := range d.Units {
		f.parents[u.ID] = uuid.Nil()
		if u.ParentID != nil {
			f.parents[u.ID] = *u.ParentID
		}
	}
	for _, doc := range d.Documents {
		f.documents[doc.ID] = doc
		for _, above := range f.unitsAbove(doc.UnitID) {
			f.beneath[above]++
		}
	}
	for _, s := range d.Subjects {
		f.kinds[s.ID] = s.Kind
	}
	for _, g := range d.Grants {
		f.grants[g.SubjectID] = append(f.grants[g.SubjectID], g)
	}
	for _, m := range d.Memberships {
		f.containers[m.MemberID] = append(f.containers[m.MemberID], m.GroupID)
		f.members[m.GroupID] = append(f.members[m.GroupID], m.MemberID)
	}
	for _, l := range d.SubjectLabels {
		f.held[l.SubjectID] = append(f.held[l.SubjectID], l.Label)
	}
	for _, l := range d.ResourceLabels {
		f.labels[l.ResourceID] = append(f.labels[l.ResourceID], l.Label)
	}
	modes := map[string]dataset.LabelSet{}
	for _, s := range d.LabelSets {
		modes[s.Name] = s
	}
	for _, l := range d.Labels {
		f.sets[l.Name] = modes[l.Set]
	}
	return f
}

func (f *facts) unitsAbove(unit uuid.UUID) []uuid.UUID {
	var path []uuid.UUID
	for ; unit != uuid.Nil(); unit = f.parents[unit] {
		path = append(path, unit)
	}
	return path
}

func (f *facts) isUnit(id uuid.UUID) bool {
	_, ok := f.parents[id]
	return ok
}

type size struct {
	name      string
	facts     func() *facts
	documents int
	largest   int
	roots     int
	units     int
	people    int
	groups    int
	nesting   int
	heavy     int
	many      int
	smallUnit int
	largeUnit int
	digest    string
}

func once(s dataset.Size) func() *facts {
	return sync.OnceValue(func() *facts { return gather(dataset.Generate(dataset.Seed, s)) })
}

var sizes = []size{
	{
		name: "2k", facts: once(dataset.Docs2K),
		documents: 2_000, largest: 1_000, roots: 4, units: 160, people: 200, groups: 80,
		nesting: 50, heavy: 200, many: 10, smallUnit: 20, largeUnit: 200,
		digest: "2619964ff6780bda8d2dfd91f170003d188c23b8ce3cc007e833b7cab066e56d",
	},
	{
		name: "20k", facts: once(dataset.Docs20K),
		documents: 20_000, largest: 10_000, roots: 10, units: 1_600, people: 2_000, groups: 800,
		nesting: 50, heavy: 200, many: 10, smallUnit: 20, largeUnit: 200,
		digest: "329dd520e61a3a3411b3d516eac0f02014d7a26d13d14f70b6bfc3cb7a30ebd0",
	},
	{
		name: "100k", facts: once(dataset.Docs100K),
		documents: 100_000, largest: 50_000, roots: 4, units: 1_000, people: 5_000, groups: 700,
		nesting: 500, heavy: 10_000, many: 100, smallUnit: 150, largeUnit: 10_000,
		digest: "caba7873833069b1a487f7b8fd72b0c65f135fe03e59075389c6db97bc7f55ea",
	},
	{
		name: "1m", facts: once(dataset.Docs1M),
		documents: 1_000_000, largest: 500_000, roots: 10, units: 10_000, people: 50_000, groups: 7_000,
		nesting: 500, heavy: 10_000, many: 100, smallUnit: 150, largeUnit: 10_000,
		digest: "312ec28ab2d91e6c1b52c45b06efbc50b68664456d3c9ddf40ba5f8f2a4e7bcc",
	},
}

func eachSize(t *testing.T, check func(*testing.T, size, *facts)) {
	t.Helper()
	t.Parallel()
	for _, s := range sizes {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			check(t, s, s.facts())
		})
	}
}

func equal(t *testing.T, what string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", what, got, want)
	}
}

func digest(d *dataset.Dataset) string {
	h := sha256.New()
	w := bufio.NewWriter(h)
	ids := func(ids ...uuid.UUID) {
		for _, id := range ids {
			_, _ = w.Write(id[:])
		}
	}
	optional := func(id *uuid.UUID) {
		if id == nil {
			ids(uuid.Nil())
			return
		}
		ids(*id)
	}
	texts := func(texts ...string) {
		for _, s := range texts {
			_, _ = w.WriteString(s)
			_ = w.WriteByte(0)
		}
	}
	times := func(times ...time.Time) {
		for _, at := range times {
			_, _ = w.Write(binary.BigEndian.AppendUint64(w.AvailableBuffer(), uint64(at.UnixNano())))
		}
	}
	for _, r := range d.Units {
		ids(r.ID)
		optional(r.ParentID)
		texts(r.Name)
		times(r.CreatedAt, r.UpdatedAt)
	}
	for _, r := range d.Documents {
		ids(r.ID, r.UnitID)
		texts(r.Title)
		times(r.CreatedAt, r.UpdatedAt)
	}
	for _, r := range d.Subjects {
		ids(r.ID)
		texts(string(r.Kind))
	}
	for _, r := range d.Memberships {
		ids(r.GroupID, r.MemberID)
	}
	for _, r := range d.Grants {
		ids(r.SubjectID)
		texts(r.Role)
		optional(r.ResourceID)
	}
	for _, r := range d.LabelSets {
		texts(r.Name, string(r.Mode))
	}
	for _, r := range d.Labels {
		texts(r.Name, r.Set)
	}
	for _, r := range d.SubjectLabels {
		ids(r.SubjectID)
		texts(r.Label)
	}
	for _, r := range d.ResourceLabels {
		ids(r.ResourceID)
		texts(r.Label)
	}
	for _, r := range d.Readers {
		texts(r.Name)
		ids(r.SubjectID)
	}
	ids(d.Nesting...)
	ids(d.Chain...)
	_ = w.Flush()
	return hex.EncodeToString(h.Sum(nil))
}

func TestGenerate_PinsTheSeededRows(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		if got := digest(f.Dataset); got != s.digest {
			t.Errorf("digest = %s, want %s", got, s.digest)
		}
	})
}

func TestGenerate_PinsLiteralRows(t *testing.T) {
	d := sizes[0].facts()
	root := d.Units[0]
	if want := (dataset.Unit{
		ID:        uuid.MustParse("01941f9d-d27a-71d2-a2bb-06de9690ee68"),
		Name:      "research1",
		CreatedAt: time.Date(2025, time.January, 1, 2, 7, 4, 314_000_000, time.UTC),
		UpdatedAt: time.Date(2025, time.February, 1, 15, 40, 7, 386_753_000, time.UTC),
	}); !reflect.DeepEqual(root, want) {
		t.Errorf("first unit = %+v, want %+v", root, want)
	}
	if want := (dataset.Document{
		ID:        uuid.MustParse("01941fea-d422-77dd-99d1-0c2ad795aaaf"),
		UnitID:    uuid.MustParse("01941fac-c5b7-7880-9fdc-af174d15d46d"),
		Title:     "contractagenda30",
		CreatedAt: time.Date(2025, time.January, 1, 3, 31, 11, 10_000_000, time.UTC),
		UpdatedAt: time.Date(2025, time.January, 22, 8, 3, 50, 523_377_000, time.UTC),
	}); d.Documents[0] != want {
		t.Errorf("first document = %+v, want %+v", d.Documents[0], want)
	}
}

func TestGenerate_RepeatsForOneSeedOnly(t *testing.T) {
	first := digest(dataset.Generate(7, dataset.Docs2K))
	if again := digest(dataset.Generate(7, dataset.Docs2K)); again != first {
		t.Errorf("seed 7 gave digest %s, then %s", first, again)
	}
	if other := digest(dataset.Generate(8, dataset.Docs2K)); other == first {
		t.Errorf("seeds 7 and 8 both gave digest %s", first)
	}
}

func TestGenerate_PanicsOnAnUnknownSize(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Generate returned for a size that isn't a constant")
		}
	}()
	dataset.Generate(dataset.Seed, dataset.Docs1M+1)
}

func TestGenerate_HoldsTheCounts(t *testing.T) {
	eachSize(t, func(t *testing.T, s size, f *facts) {
		roots, largest := 0, 0
		for unit, parent := range f.parents {
			if parent == uuid.Nil() {
				roots++
				largest = max(largest, f.beneath[unit])
			}
		}
		equal(t, "organizations", roots, s.roots)
		equal(t, "documents in the largest organization", largest, s.largest)
		equal(t, "units", len(f.Units), s.units)
		equal(t, "documents", len(f.Documents), s.documents)
		groups := 0
		for _, subject := range f.Subjects {
			if subject.Kind == dataset.Group {
				groups++
			}
		}
		equal(t, "groups", groups, s.groups)
		equal(t, "people and machines", len(f.Subjects)-groups, s.people)
		grants, shared := 0, map[uuid.UUID]bool{}
		for _, g := range f.Grants {
			if g.ResourceID != nil && !f.isUnit(*g.ResourceID) {
				grants++
				shared[*g.ResourceID] = true
			}
		}
		equal(t, "documents with grants of their own", len(shared), s.documents/5)
		equal(t, "grants on single documents", grants, s.documents*3/5)
		equal(t, "labeled documents", len(f.labels), s.documents/10)
	})
}

func added[T any](t *testing.T, what string, before, after []T) []T {
	t.Helper()
	if len(after) < len(before) || !reflect.DeepEqual(after[:len(before)], before) {
		t.Fatalf("the grown %s do not start with the smaller size's", what)
	}
	return after[len(before):]
}

func TestGenerate_GrownSizeContainsTheSmallerAndLeavesItAlone(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]size{{sizes[0], sizes[1]}, {sizes[2], sizes[3]}} {
		t.Run(pair[1].name, func(t *testing.T) {
			before, after := pair[0].facts(), pair[1].facts()
			original := func(id uuid.UUID) bool {
				_, document := before.documents[id]
				_, subject := before.kinds[id]
				return document || subject || before.isUnit(id)
			}
			fresh := func(what string, ids ...uuid.UUID) {
				t.Helper()
				for _, id := range ids {
					if original(id) {
						t.Errorf("an added %s refers to the original %s", what, id)
					}
				}
			}
			for _, u := range added(t, "units", before.Units, after.Units) {
				if u.ParentID != nil {
					fresh("unit", *u.ParentID)
				}
			}
			for _, d := range added(t, "documents", before.Documents, after.Documents) {
				fresh("document", d.UnitID)
			}
			added(t, "subjects", before.Subjects, after.Subjects)
			for _, m := range added(t, "memberships", before.Memberships, after.Memberships) {
				fresh("membership", m.GroupID, m.MemberID)
			}
			for _, l := range added(t, "held labels", before.SubjectLabels, after.SubjectLabels) {
				fresh("held label", l.SubjectID)
			}
			for _, l := range added(t, "document labels", before.ResourceLabels, after.ResourceLabels) {
				fresh("document label", l.ResourceID)
			}
			exceptions := 0
			for _, g := range added(t, "grants", before.Grants, after.Grants) {
				if g.SubjectID == named(t, after, dataset.LargestOrganization) {
					exceptions++
				} else {
					fresh("grant", g.SubjectID)
				}
				if g.ResourceID == nil {
					t.Errorf("an added grant to %s is service-wide", g.SubjectID)
					continue
				}
				fresh("grant", *g.ResourceID)
			}
			equal(t, "added grants to original subjects", exceptions, 1)
			equal(t, "added label sets", len(added(t, "label sets", before.LabelSets, after.LabelSets)), 0)
			equal(t, "added labels", len(added(t, "labels", before.Labels, after.Labels)), 0)
			equal(t, "added readers", len(added(t, "readers", before.Readers, after.Readers)), 0)
			if !slices.Equal(before.Nesting, after.Nesting) || !slices.Equal(before.Chain, after.Chain) {
				t.Error("the grown size names other groups as its nesting or chain")
			}
		})
	}
}

func TestGenerate_IDsFollowCreationTime(t *testing.T) {
	eachSize(t, func(t *testing.T, _ size, f *facts) {
		type row struct {
			id      uuid.UUID
			created time.Time
			updated time.Time
		}
		var rows []row
		for _, u := range f.Units {
			rows = append(rows, row{u.ID, u.CreatedAt, u.UpdatedAt})
		}
		for _, d := range f.Documents {
			rows = append(rows, row{d.ID, d.CreatedAt, d.UpdatedAt})
		}
		slices.SortFunc(rows, func(a, b row) int { return a.created.Compare(b.created) })
		reordered := false
		for i, r := range rows {
			if r.id[6]>>4 != 7 || r.id[8]>>6 != 0b10 {
				t.Fatalf("%s is not a UUIDv7", r.id)
			}
			millis := int64(0)
			for _, b := range r.id[:6] {
				millis = millis<<8 | int64(b)
			}
			if millis != r.created.UnixMilli() {
				t.Fatalf("%s holds time %d, want its row's %d", r.id, millis, r.created.UnixMilli())
			}
			if r.updated.Before(r.created) {
				t.Fatalf("%s was updated before it was created", r.id)
			}
			if i == 0 {
				continue
			}
			if !r.created.After(rows[i-1].created) {
				t.Fatalf("%s and %s were created at once", rows[i-1].id, r.id)
			}
			reordered = reordered || r.updated.Before(rows[i-1].updated)
		}
		if !reordered {
			t.Error("rows sort by update time as they do by creation time")
		}
		for i, s := range f.Subjects {
			if s.ID[6]>>4 != 7 || s.ID[8]>>6 != 0b10 {
				t.Fatalf("subject %s is not a UUIDv7", s.ID)
			}
			if i > 0 && slices.Compare(f.Subjects[i-1].ID[:], s.ID[:]) >= 0 {
				t.Fatalf("subject %s does not follow %s", s.ID, f.Subjects[i-1].ID)
			}
		}
	})
}
