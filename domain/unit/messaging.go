package unit

import (
	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/sqlate"

	"github.com/JaimeStill/spike-access-model/caller"
)

// UnitCreated is the event a unit's create emits, committed in the
// transaction that creates the unit, so it is published exactly when the
// unit stands, and never for a create that fails. Its subject is the unit's
// ID, its data the unit as the insert stored it, and its caller extension
// attribute the ID of the caller who created it. Its type and its data are
// public API.
var UnitCreated = event.Define[UnitData]("spike.unit.created")

// Recorder is the recorder the package emits through, in the command's own
// transaction: go-messaging's Runtime.Recorder, which the composition root
// injects.
type Recorder = event.Recorder[*sqlate.Tx]

func raiseCreated(q *event.Queue, subject caller.Subject, u UnitData) {
	UnitCreated.Raise(q, u.ID, u, subject.Raised())
}
