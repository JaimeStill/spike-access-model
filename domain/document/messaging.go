package document

import (
	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/sqlate"

	"github.com/JaimeStill/spike-access-model/caller"
)

// The events the domain's commands emit, one per command, each committed in
// the transaction that makes the command's change true, so it is published
// exactly when the change stands, and never for a command that is refused,
// invalid, or in conflict. Each event's subject is the document's ID, and
// its caller extension attribute the ID of the caller whose command raised
// it. Reads emit nothing. Their types and their data are public API.
var (
	// DocumentCreated is the event a create emits, its data the document as
	// the insert stored it.
	DocumentCreated = event.Define[DocumentData]("spike.document.created")
	// DocumentRenamed is the event a rename emits, its data the document as
	// the rename left it, at its next version.
	DocumentRenamed = event.Define[DocumentData]("spike.document.renamed")
	// LabelAdded is the event a label's put emits, its data the label the
	// document now includes.
	LabelAdded = event.Define[LabelData]("spike.document.label.added")
	// LabelRemoved is the event a label's delete emits, its data the label
	// the delete took off the document.
	LabelRemoved = event.Define[LabelData]("spike.document.label.removed")
)

// Recorder is the recorder the package emits through, in the command's own
// transaction: go-messaging's Runtime.Recorder, which the composition root
// injects.
type Recorder = event.Recorder[*sqlate.Tx]

func raiseDocument(q *event.Queue, kind event.EventKind[DocumentData], subject caller.Subject, d DocumentData) {
	kind.Raise(q, d.ID, d, subject.Raised())
}

func raiseLabel(q *event.Queue, kind event.EventKind[LabelData], subject caller.Subject, l LabelData) {
	kind.Raise(q, l.DocumentID, l, subject.Raised())
}
