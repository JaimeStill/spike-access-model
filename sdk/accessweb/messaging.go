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

// Kinds are the event kinds of the management commands under one prefix,
// one per command: the kinds [Routes.Groups] raises with a Recorder, and
// the kinds a service raises for the rows a seed adds, so each kind's type
// and data stay one contract.
type Kinds struct {
	SubjectCreated    event.EventKind[Subject]
	MembershipAdded   event.EventKind[Membership]
	MembershipRemoved event.EventKind[Membership]
	HeldLabelGiven    event.EventKind[HeldLabel]
	HeldLabelTaken    event.EventKind[HeldLabel]
	GrantAdded        event.EventKind[Grant]
	GrantRemoved      event.EventKind[Grant]
	LabelSetCreated   event.EventKind[LabelSet]
	LabelCreated      event.EventKind[Label]
}

// DefineKinds returns the [Kinds] whose types are prefix followed by
// .subject.created, .membership.added and .membership.removed,
// .held_label.given and .held_label.taken, .grant.added and .grant.removed,
// .label_set.created, and .label.created. A prefix that event.CheckType
// refuses panics.
func DefineKinds(prefix string) Kinds {
	return Kinds{
		SubjectCreated:    event.Define[Subject](prefix + ".subject.created"),
		MembershipAdded:   event.Define[Membership](prefix + ".membership.added"),
		MembershipRemoved: event.Define[Membership](prefix + ".membership.removed"),
		HeldLabelGiven:    event.Define[HeldLabel](prefix + ".held_label.given"),
		HeldLabelTaken:    event.Define[HeldLabel](prefix + ".held_label.taken"),
		GrantAdded:        event.Define[Grant](prefix + ".grant.added"),
		GrantRemoved:      event.Define[Grant](prefix + ".grant.removed"),
		LabelSetCreated:   event.Define[LabelSet](prefix + ".label_set.created"),
		LabelCreated:      event.Define[Label](prefix + ".label.created"),
	}
}

// RaiseGrant raises kind, [Kinds.GrantAdded] or [Kinds.GrantRemoved], on
// q for grant as the grant routes raise it: its subject the grantee's ID,
// its data grant, and its caller extension attribute caller's ID. A
// service's own share and revoke routes raise their grant events through
// it, in the command's transaction.
func RaiseGrant(q *event.Queue, kind event.EventKind[Grant], grant Grant, caller uuid.UUID) {
	raise(q, kind, grant.SubjectID.String(), grant, caller)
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
