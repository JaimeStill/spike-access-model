package accessweb

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const maxCommandBody = 1 << 16

// Routes is what the management route groups are built from. Every field
// is required but Recorder and Prefix, and Prefix is required with a
// Recorder.
type Routes struct {
	// Manager runs each route's command or list.
	Manager Manager
	// Database opens the transaction each route runs its command or list in.
	Database sqlate.Beginner
	// Caller returns the ID of the request's caller; its error is the
	// route's, a 500 unless it maps to another status.
	Caller func(*http.Request) (uuid.UUID, error)
	// Limits is the lists' paging policy.
	Limits web.Limits
	// Logger records the cause of every 5xx the groups send.
	Logger *slog.Logger
	// Recorder, when set, records each command's event in the command's
	// transaction; without one the groups emit nothing.
	Recorder *Recorder
	// Prefix is the namespace of the events' types, itself an event type
	// such as "spike.access".
	Prefix string
}

type handler struct {
	Routes
	kinds Kinds
}

// Groups builds the management route groups, each to be mounted under the
// service's API prefix behind the middleware that identifies the caller.
// /subjects has the subject create, a POST that takes a [CreateSubject]
// and answers 201 with the [Subject], and the subject list, a GET that
// answers a page of them; a filter on kind lists one kind. Its
// /{group}/members lists a group's direct members, a page of [Subject], and
// a PUT and a DELETE of /{group}/members/{member}, which take no body, add
// and remove a membership and answer 204. A path ID that isn't a UUID is a
// 400. /grants lists the grants the caller may manage, a page of [Grant];
// a filter on subject_id, role, or resource_id narrows it. A PUT and a
// DELETE of /grants/{subject}/{role}, which take no body, add and remove
// the grant of the role, by its name, to the subject, and answer 204; a
// resource query parameter, one UUID, makes it the grant on that resource,
// and without one the grant is service-wide. A resource that isn't one
// UUID is a 400, and a caller who may not manage the resource, which may
// not exist, gets 404, as for a resource it can't see. /subjects's
// /{subject}/labels lists the labels a subject holds directly, a page of
// [Label], and a PUT and a DELETE of /{subject}/labels/{label}, which take
// no body, give and take the label and answer 204. /label-sets has the
// label set create, a POST that takes a [LabelSet] and answers 201 with
// it, and the label set list, a GET that answers a page of them. /labels
// has the label create, a POST that takes a [Label] and answers 201 with
// it, and the label list, a GET that answers a page of them; a filter on
// set lists one set's labels. A missing field, or a Prefix with a Recorder
// that event.CheckType refuses, is a wiring defect and panics, naming the
// field.
//
// With a Recorder, each command that succeeds commits one event in its
// transaction, and a command that is refused, invalid, or in conflict, or
// whose transaction rolls back, commits none. Its type is the Prefix
// followed by .subject.created, .membership.added or .membership.removed,
// .held_label.given or .held_label.taken, .grant.added or .grant.removed,
// .label_set.created, or .label.created. Its data is what the command
// stored, or what a removal removed: a [Subject], a [Membership], a
// [HeldLabel], a [Grant], a [LabelSet], or a [Label]. Its subject is the
// subject's ID, the group's for a membership, the holder's for a held
// label, the grantee's for a grant, and the name of a label set or a
// label. Its caller extension attribute is the caller's ID.
func (r Routes) Groups() []*web.Group {
	switch {
	case r.Manager == nil:
		panic("accessweb: Routes.Groups requires a Manager")
	case r.Database == nil:
		panic("accessweb: Routes.Groups requires a Database")
	case r.Caller == nil:
		panic("accessweb: Routes.Groups requires a Caller")
	case r.Limits == web.Limits{}:
		panic("accessweb: Routes.Groups requires Limits")
	case r.Logger == nil:
		panic("accessweb: Routes.Groups requires a Logger")
	case r.Recorder != nil && event.CheckType(r.Prefix) != nil:
		panic("accessweb: Routes.Groups requires a Prefix that is an event type")
	}
	h := &handler{Routes: r}
	if r.Recorder != nil {
		h.kinds = DefineKinds(r.Prefix)
	}
	ew := web.NewErrorWriter(r.Logger, status)
	subjects := web.NewGroup("/subjects")
	subjects.SetErrorWriter(ew)
	subjects.HandleErr("POST", "", h.createSubject)
	subjects.HandleErr("GET", "", h.subjects)
	subjects.HandleErr("GET", "/{group}/members", h.members)
	subjects.HandleErr("PUT", "/{group}/members/{member}", h.addMembership)
	subjects.HandleErr("DELETE", "/{group}/members/{member}", h.removeMembership)
	subjects.HandleErr("GET", "/{subject}/labels", h.subjectLabels)
	subjects.HandleErr("PUT", "/{subject}/labels/{label}", h.addSubjectLabel)
	subjects.HandleErr("DELETE", "/{subject}/labels/{label}", h.removeSubjectLabel)
	grants := web.NewGroup("/grants")
	grants.SetErrorWriter(ew)
	grants.HandleErr("GET", "", h.grants)
	grants.HandleErr("PUT", "/{subject}/{role}", h.addGrant)
	grants.HandleErr("DELETE", "/{subject}/{role}", h.removeGrant)
	labelSets := web.NewGroup("/label-sets")
	labelSets.SetErrorWriter(ew)
	labelSets.HandleErr("POST", "", h.addLabelSet)
	labelSets.HandleErr("GET", "", h.labelSets)
	labels := web.NewGroup("/labels")
	labels.SetErrorWriter(ew)
	labels.HandleErr("POST", "", h.addLabel)
	labels.HandleErr("GET", "", h.labels)
	return []*web.Group{subjects, grants, labelSets, labels}
}

func (h *handler) createSubject(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	body, err := web.DecodeJSON[CreateSubject](w, r, maxCommandBody)
	if err != nil {
		return err
	}
	created, err := command(r.Context(), h.Database, h.Recorder, func(ctx context.Context, tx *sqlate.Tx, q *event.Queue) (Subject, error) {
		s, err := h.Manager.CreateSubject(ctx, tx, caller, access.Kind(body.Kind))
		if err != nil {
			return Subject{}, err
		}
		created := subjectOf(s)
		raise(q, h.kinds.SubjectCreated, created.ID.String(), created, caller)
		return created, nil
	})
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusCreated, created)
}

func (h *handler) subjects(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.Limits)
	if err != nil {
		return err
	}
	page, err := list(r.Context(), h.Database, func(ctx context.Context, s sqlate.Session) (query.Collection[access.Subject], error) {
		return h.Manager.Subjects(ctx, s, caller, readOf(q))
	})
	if err != nil {
		return err
	}
	return writeSubjects(w, q, page)
}

func (h *handler) members(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	group, err := pathID(r, "group")
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.Limits)
	if err != nil {
		return err
	}
	page, err := list(r.Context(), h.Database, func(ctx context.Context, s sqlate.Session) (query.Collection[access.Subject], error) {
		return h.Manager.Members(ctx, s, caller, group, readOf(q))
	})
	if err != nil {
		return err
	}
	return writeSubjects(w, q, page)
}

func (h *handler) addMembership(w http.ResponseWriter, r *http.Request) error {
	return h.changeMembership(w, r, h.Manager.AddMembership, h.kinds.MembershipAdded)
}

func (h *handler) removeMembership(w http.ResponseWriter, r *http.Request) error {
	return h.changeMembership(w, r, h.Manager.RemoveMembership, h.kinds.MembershipRemoved)
}

func (h *handler) changeMembership(w http.ResponseWriter, r *http.Request, run func(context.Context, *sqlate.Tx, uuid.UUID, access.Membership) error, kind event.EventKind[Membership]) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	group, err := pathID(r, "group")
	if err != nil {
		return err
	}
	member, err := pathID(r, "member")
	if err != nil {
		return err
	}
	err = change(r.Context(), h, caller, func(ctx context.Context, tx *sqlate.Tx) error {
		return run(ctx, tx, caller, access.Membership{GroupID: group, MemberID: member})
	}, kind, group.String(), Membership{GroupID: group, MemberID: member})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handler) grants(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.Limits)
	if err != nil {
		return err
	}
	page, err := list(r.Context(), h.Database, func(ctx context.Context, s sqlate.Session) (query.Collection[access.Grant], error) {
		return h.Manager.Grants(ctx, s, caller, readOf(q))
	})
	if err != nil {
		return err
	}
	items := make([]Grant, len(page.Items))
	for i, g := range page.Items {
		items[i] = Grant{SubjectID: g.SubjectID, Role: g.Role, ResourceID: g.ResourceID}
	}
	return web.WriteJSON(w, http.StatusOK, web.NewPage(items, q, paging(page)))
}

func (h *handler) addGrant(w http.ResponseWriter, r *http.Request) error {
	return h.changeGrant(w, r, h.Manager.AddGrant, h.kinds.GrantAdded)
}

func (h *handler) removeGrant(w http.ResponseWriter, r *http.Request) error {
	return h.changeGrant(w, r, h.Manager.RemoveGrant, h.kinds.GrantRemoved)
}

func (h *handler) changeGrant(w http.ResponseWriter, r *http.Request, run func(context.Context, *sqlate.Tx, uuid.UUID, access.Grant) error, kind event.EventKind[Grant]) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	subject, err := pathID(r, "subject")
	if err != nil {
		return err
	}
	resource, err := resourceOf(r)
	if err != nil {
		return err
	}
	grant := access.Grant{SubjectID: subject, Role: r.PathValue("role"), ResourceID: resource}
	_, err = command(r.Context(), h.Database, h.Recorder, func(ctx context.Context, tx *sqlate.Tx, q *event.Queue) (struct{}, error) {
		if err := run(ctx, tx, caller, grant); err != nil {
			return struct{}{}, err
		}
		RaiseGrant(q, kind, Grant{SubjectID: grant.SubjectID, Role: grant.Role, ResourceID: grant.ResourceID}, caller)
		return struct{}{}, nil
	})
	switch {
	case err != nil && resource != nil:
		return concealed(err)
	case err != nil:
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handler) addLabelSet(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	body, err := web.DecodeJSON[LabelSet](w, r, maxCommandBody)
	if err != nil {
		return err
	}
	err = change(r.Context(), h, caller, func(ctx context.Context, tx *sqlate.Tx) error {
		return h.Manager.AddLabelSet(ctx, tx, caller, access.LabelSet{Name: body.Name, Mode: access.Mode(body.Mode)})
	}, h.kinds.LabelSetCreated, body.Name, body)
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusCreated, body)
}

func (h *handler) labelSets(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.Limits)
	if err != nil {
		return err
	}
	page, err := list(r.Context(), h.Database, func(ctx context.Context, s sqlate.Session) (query.Collection[access.LabelSet], error) {
		return h.Manager.LabelSets(ctx, s, caller, readOf(q))
	})
	if err != nil {
		return err
	}
	items := make([]LabelSet, len(page.Items))
	for i, set := range page.Items {
		items[i] = LabelSet{Name: set.Name, Mode: string(set.Mode)}
	}
	return web.WriteJSON(w, http.StatusOK, web.NewPage(items, q, paging(page)))
}

func (h *handler) addLabel(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	body, err := web.DecodeJSON[Label](w, r, maxCommandBody)
	if err != nil {
		return err
	}
	err = change(r.Context(), h, caller, func(ctx context.Context, tx *sqlate.Tx) error {
		return h.Manager.AddLabel(ctx, tx, caller, access.Label{Name: body.Name, Set: body.Set})
	}, h.kinds.LabelCreated, body.Name, body)
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusCreated, body)
}

func (h *handler) labels(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.Limits)
	if err != nil {
		return err
	}
	page, err := list(r.Context(), h.Database, func(ctx context.Context, s sqlate.Session) (query.Collection[access.Label], error) {
		return h.Manager.Labels(ctx, s, caller, readOf(q))
	})
	if err != nil {
		return err
	}
	return writeLabels(w, q, page)
}

func (h *handler) subjectLabels(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	subject, err := pathID(r, "subject")
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.Limits)
	if err != nil {
		return err
	}
	page, err := list(r.Context(), h.Database, func(ctx context.Context, s sqlate.Session) (query.Collection[access.Label], error) {
		return h.Manager.SubjectLabels(ctx, s, caller, subject, readOf(q))
	})
	if err != nil {
		return err
	}
	return writeLabels(w, q, page)
}

func (h *handler) addSubjectLabel(w http.ResponseWriter, r *http.Request) error {
	return h.changeSubjectLabel(w, r, h.Manager.AddSubjectLabel, h.kinds.HeldLabelGiven)
}

func (h *handler) removeSubjectLabel(w http.ResponseWriter, r *http.Request) error {
	return h.changeSubjectLabel(w, r, h.Manager.RemoveSubjectLabel, h.kinds.HeldLabelTaken)
}

func (h *handler) changeSubjectLabel(w http.ResponseWriter, r *http.Request, run func(context.Context, *sqlate.Tx, uuid.UUID, access.SubjectLabel) error, kind event.EventKind[HeldLabel]) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	subject, err := pathID(r, "subject")
	if err != nil {
		return err
	}
	label := access.SubjectLabel{SubjectID: subject, Label: r.PathValue("label")}
	err = change(r.Context(), h, caller, func(ctx context.Context, tx *sqlate.Tx) error {
		return run(ctx, tx, caller, label)
	}, kind, subject.String(), HeldLabel{SubjectID: label.SubjectID, Label: label.Label})
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func resourceOf(r *http.Request) (*uuid.UUID, error) {
	values, named := r.URL.Query()["resource"]
	if !named {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, &web.QueryError{Param: "resource", Value: strings.Join(values, ","), Reason: "must be given once"}
	}
	id, err := uuid.Parse(values[0])
	if err != nil {
		return nil, &web.QueryError{Param: "resource", Value: values[0], Reason: "must be a UUID"}
	}
	return &id, nil
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := web.PathUUID(r, name)
	if err != nil {
		return uuid.UUID{}, err
	}
	return uuid.Parse(id)
}

func writeSubjects(w http.ResponseWriter, q web.Query, page query.Collection[access.Subject]) error {
	items := make([]Subject, len(page.Items))
	for i, s := range page.Items {
		items[i] = subjectOf(s)
	}
	return web.WriteJSON(w, http.StatusOK, web.NewPage(items, q, paging(page)))
}

func writeLabels(w http.ResponseWriter, q web.Query, page query.Collection[access.Label]) error {
	items := make([]Label, len(page.Items))
	for i, l := range page.Items {
		items[i] = Label{Name: l.Name, Set: l.Set}
	}
	return web.WriteJSON(w, http.StatusOK, web.NewPage(items, q, paging(page)))
}

func subjectOf(s access.Subject) Subject {
	return Subject{ID: s.ID, Kind: string(s.Kind)}
}

func list[T any](ctx context.Context, db sqlate.Beginner, read func(context.Context, sqlate.Session) (query.Collection[T], error)) (query.Collection[T], error) {
	return sqlate.Transact(ctx, db, func(tx *sqlate.Tx) (query.Collection[T], error) { return read(ctx, tx) }, &sql.TxOptions{ReadOnly: true})
}
