package dataset

import (
	"slices"
	"strconv"
	"uuid"
)

const (
	labelsPerSet   = 5
	labeledOneIn   = 10
	labeledPerTurn = 5
)

var labelSets = []LabelSet{
	{Name: "clearance", Mode: All},
	{Name: "training", Mode: All},
	{Name: "project", Mode: Any},
	{Name: "region", Mode: Any},
}

func (g *generator) addLabelSets() {
	for _, set := range labelSets {
		g.LabelSets = append(g.LabelSets, set)
		for n := range labelsPerSet {
			g.Labels = append(g.Labels, Label{Name: labelName(set.Name, n), Set: set.Name})
		}
	}
}

func labelName(set string, n int) string { return set + strconv.Itoa(n+1) }

func setsOf(mode Mode) []string {
	var names []string
	for _, set := range labelSets {
		if set.Mode == mode {
			names = append(names, set.Name)
		}
	}
	return names
}

func narrowLabel(mode Mode) string { return labelName(setsOf(mode)[0], 0) }

func (g *generator) addSubjectLabel(subject uuid.UUID, label string) {
	g.SubjectLabels = append(g.SubjectLabels, SubjectLabel{SubjectID: subject, Label: label})
}

func (g *generator) addRandomLabels(subject uuid.UUID, n int) {
	for _, i := range g.rng.Perm(len(g.Labels))[:n] {
		g.addSubjectLabel(subject, g.Labels[i].Name)
	}
}

func (g *generator) addLabeledPair(t tree, docs *documents) {
	g.addUnitGrant(g.reader(LabelsHeld), t.root)
	g.addUnitGrant(g.reader(LabelsMissing), t.root)
	needed := map[string]bool{}
	for _, document := range docs.atPositions[t.firstPosition : t.firstPosition+t.documents] {
		for _, label := range docs.labels[document] {
			needed[label] = true
		}
	}
	for _, l := range g.Labels {
		if needed[l.Name] {
			g.addSubjectLabel(g.reader(LabelsHeld), l.Name)
		}
	}
}

func (d *documents) label(narrow []tree) {
	turns := [labeledPerTurn][]Mode{{All}, {All}, {Any}, {Any}, {All, Any}}
	for block := range len(d.labels) / labeledOneIn {
		turn := block % labeledPerTurn
		if turn == 0 {
			d.rng.Shuffle(len(turns), func(i, j int) { turns[i], turns[j] = turns[j], turns[i] })
		}
		position := block*labeledOneIn + d.rng.IntN(labeledOneIn)
		isNarrow := slices.ContainsFunc(narrow, func(t tree) bool {
			return position >= t.firstPosition && position < t.firstPosition+t.documents
		})
		var labels []string
		for _, mode := range turns[turn] {
			if isNarrow {
				labels = append(labels, d.narrowLabels(mode)...)
			} else {
				labels = append(labels, d.wideLabels(mode)...)
			}
		}
		d.labels[d.atPositions[position]] = labels
	}
	for i, labels := range d.labels {
		for _, label := range labels {
			d.ResourceLabels = append(d.ResourceLabels, ResourceLabel{ResourceID: d.Documents[d.first+i].ID, Label: label})
		}
	}
}

func (d *documents) narrowLabels(mode Mode) []string {
	labels := []string{narrowLabel(mode)}
	for _, n := range d.rng.Perm(labelsPerSet - 1)[:1+d.rng.IntN(2)] {
		labels = append(labels, labelName(setsOf(mode)[0], n+1))
	}
	return labels
}

func (d *documents) wideLabels(mode Mode) []string {
	sets := setsOf(mode)
	d.rng.Shuffle(len(sets), func(i, j int) { sets[i], sets[j] = sets[j], sets[i] })
	if !d.oneIn(4) {
		sets = sets[:1]
	}
	var labels []string
	for _, set := range sets {
		for _, n := range d.rng.Perm(labelsPerSet)[:1+d.rng.IntN(3)] {
			labels = append(labels, labelName(set, n))
		}
	}
	return labels
}
