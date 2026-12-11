package data

import (
	"context"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/sqlate"
)

// StateReset is the event a state reset emits, once per reset: its subject
// the name of the state the reset applied, and its data that name, a JSON
// string. A reset reverts every set, which drops every row and every
// unpublished outbox row, so it emits no event per row it removes: a
// consumer that holds a copy of the service's rows discards them on
// StateReset, and the seed's events, which follow it on the stream, rebuild
// them. Its type and its data are public API.
var StateReset = event.Define[string]("spike.database.reset")

// Recorder is the recorder the package emits through: go-messaging's
// Runtime.Recorder, which the composition root injects.
type Recorder = event.Recorder[*sqlate.Tx]

// OnReset returns the hook the composition root sets as go-database's
// admin.Options.OnReset: it commits [StateReset] for the state in a
// transaction of its own on db, which holds the outbox write alone. The
// admin service runs the hook after the reset's apply and before its seed,
// so the event commits ahead of every seed event on the stream, and a
// failed write stops the reset before it seeds.
func OnReset(db sqlate.Beginner, events *Recorder) func(ctx context.Context, state string) error {
	return func(ctx context.Context, state string) error {
		_, err := sqlate.Transact(ctx, db, events.Emit(ctx, func(_ *sqlate.Tx, q *event.Queue) (struct{}, error) {
			StateReset.Raise(q, state, state, event.RaiseOptions{})
			return struct{}{}, nil
		}), nil)
		return err
	}
}
