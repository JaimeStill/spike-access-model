package dataset

import "uuid"

// The names of the readers, which every size includes under the same IDs.
// Each reader holds only what its name's comment says, holds the role
// reader unless the comment names another, and holds a label only where the
// comment says so. Nothing else in the data refers to these readers or to
// the groups made for them.
const (
	// NoGrants holds nothing.
	NoGrants = "no-grants"
	// OneDocument holds a grant, as a reader or an editor, on one unlabeled
	// document.
	OneDocument = "one-document"
	// HeavyRecipient holds a grant, as a reader or an editor, on each of
	// half the shared documents of the smaller size.
	HeavyRecipient = "heavy-recipient"
	// SmallUnit holds a grant on a unit with under 200 documents beneath it.
	SmallUnit = "small-unit"
	// LargeUnit holds a grant on a unit with a tenth of the smaller size's
	// documents beneath it.
	LargeUnit = "large-unit"
	// LargestOrganization holds a grant on the largest organization, and in
	// a grown size also on the largest one added.
	LargestOrganization = "largest-organization"
	// OverlappingGrants holds grants on an organization, a unit in it, and
	// an unlabeled document in that unit, the last as a reader or an editor.
	OverlappingGrants = "overlapping-grants"
	// MachineUnit is a machine that holds a grant on a unit.
	MachineUnit = "machine-unit"
	// OneGroup is a member of one group that isn't nested and holds a grant
	// on a unit.
	OneGroup = "one-group"
	// NestedGroup is a member of the last group of [Dataset.Nesting], which
	// two groups contain. That group and the nesting's top group each hold a
	// grant on a unit, and the top group holds one label.
	NestedGroup = "nested-group"
	// ManyGroups is a member of many groups that aren't nested, each with a
	// grant on a unit of its own.
	ManyGroups = "many-groups"
	// LabelsHeld holds a grant on a unit and every label on the documents
	// beneath it.
	LabelsHeld = "labels-held"
	// LabelsMissing holds the same grant as [LabelsHeld] and no label.
	LabelsMissing = "labels-missing"
	// ServiceReader is a reader service-wide.
	ServiceReader = "service-reader"
	// ServiceOperator is an operator service-wide and holds every label.
	ServiceOperator = "service-operator"
	// ServiceAdministrator is an administrator service-wide, a role that
	// reads no unit or document.
	ServiceAdministrator = "service-administrator"
)

var readerNames = []string{
	NoGrants,
	OneDocument,
	HeavyRecipient,
	SmallUnit,
	LargeUnit,
	LargestOrganization,
	OverlappingGrants,
	MachineUnit,
	OneGroup,
	NestedGroup,
	ManyGroups,
	LabelsHeld,
	LabelsMissing,
	ServiceReader,
	ServiceOperator,
	ServiceAdministrator,
}

// Reader is a subject to read as.
type Reader struct {
	Name      string
	SubjectID uuid.UUID
}

// Reader returns the subject of the reader named name, and false when no
// reader has that name.
func (d *Dataset) Reader(name string) (uuid.UUID, bool) {
	for _, r := range d.Readers {
		if r.Name == name {
			return r.SubjectID, true
		}
	}
	return uuid.UUID{}, false
}
