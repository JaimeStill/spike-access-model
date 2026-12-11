package accessweb

import (
	"context"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/sqlate"
)

// Recorder is the recorder the route groups emit through, in each
// command's own transaction: go-messaging's Runtime.Recorder, which the
// service passes in [Routes].
type Recorder = event.Recorder[*sqlate.Tx]

const callerExtension = "caller"

type kinds struct {
	subjectCreated    event.EventKind[Subject]
	membershipAdded   event.EventKind[Membership]
	membershipRemoved event.EventKind[Membership]
	heldLabelGiven    event.EventKind[HeldLabel]
	heldLabelTaken    event.EventKind[HeldLabel]
	grantAdded        event.EventKind[Grant]
	grantRemoved      event.EventKind[Grant]
	labelSetCreated   event.EventKind[LabelSet]
	labelCreated      event.EventKind[Label]
}

func defineKinds(prefix string) kinds {
	return kinds{
		subjectCreated:    event.Define[Subject](prefix + ".subject.created"),
		membershipAdded:   event.Define[Membership](prefix + ".membership.added"),
		membershipRemoved: event.Define[Membership](prefix + ".membership.removed"),
		heldLabelGiven:    event.Define[HeldLabel](prefix + ".held_label.given"),
		heldLabelTaken:    event.Define[HeldLabel](prefix + ".held_label.taken"),
		grantAdded:        event.Define[Grant](prefix + ".grant.added"),
		grantRemoved:      event.Define[Grant](prefix + ".grant.removed"),
		labelSetCreated:   event.Define[LabelSet](prefix + ".label_set.created"),
		labelCreated:      event.Define[Label](prefix + ".label.created"),
	}
}

func raise[T any](q *event.Queue, kind event.EventKind[T], subject string, data T, caller uuid.UUID) {
	kind.Raise(q, subject, data, event.RaiseOptions{Extensions: map[string]string{callerExtension: caller.String()}})
}

func command[T any](ctx context.Context, db sqlate.Beginner, events *Recorder, run func(context.Context, *sqlate.Tx, *event.Queue) (T, error)) (T, error) {
	body := func(tx *sqlate.Tx) (T, error) { return run(ctx, tx, &event.Queue{}) }
	if events != nil {
		body = events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (T, error) { return run(ctx, tx, q) })
	}
	return sqlate.Transact(ctx, db, body, nil)
}

func change[T any](ctx context.Context, h *handler, caller uuid.UUID, run func(context.Context, *sqlate.Tx) error, kind event.EventKind[T], subject string, data T) error {
	_, err := command(ctx, h.Database, h.Recorder, func(ctx context.Context, tx *sqlate.Tx, q *event.Queue) (struct{}, error) {
		if err := run(ctx, tx); err != nil {
			return struct{}{}, err
		}
		raise(q, kind, subject, data, caller)
		return struct{}{}, nil
	})
	return err
}
