package accessweb

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"strings"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const maxCommandBody = 1 << 16

// Routes is what the management route groups are built from. Every field
// is required.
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
}

type handler struct {
	Routes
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
// set lists one set's labels. A missing field is a wiring defect and
// panics, naming the field.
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
	}
	h := &handler{r}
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
	created, err := command(r.Context(), h.Database, func(ctx context.Context, tx *sqlate.Tx) (access.Subject, error) {
		return h.Manager.CreateSubject(ctx, tx, caller, access.Kind(body.Kind))
	})
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusCreated, subjectOf(created))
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
	return h.changeMembership(w, r, h.Manager.AddMembership)
}

func (h *handler) removeMembership(w http.ResponseWriter, r *http.Request) error {
	return h.changeMembership(w, r, h.Manager.RemoveMembership)
}

func (h *handler) changeMembership(w http.ResponseWriter, r *http.Request, change func(context.Context, *sqlate.Tx, uuid.UUID, access.Membership) error) error {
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
	_, err = command(r.Context(), h.Database, func(ctx context.Context, tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, change(ctx, tx, caller, access.Membership{GroupID: group, MemberID: member})
	})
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
	return h.changeGrant(w, r, h.Manager.AddGrant)
}

func (h *handler) removeGrant(w http.ResponseWriter, r *http.Request) error {
	return h.changeGrant(w, r, h.Manager.RemoveGrant)
}

func (h *handler) changeGrant(w http.ResponseWriter, r *http.Request, change func(context.Context, *sqlate.Tx, uuid.UUID, access.Grant) error) error {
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
	_, err = command(r.Context(), h.Database, func(ctx context.Context, tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, change(ctx, tx, caller, grant)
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
	_, err = command(r.Context(), h.Database, func(ctx context.Context, tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, h.Manager.AddLabelSet(ctx, tx, caller, access.LabelSet{Name: body.Name, Mode: access.Mode(body.Mode)})
	})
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
	_, err = command(r.Context(), h.Database, func(ctx context.Context, tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, h.Manager.AddLabel(ctx, tx, caller, access.Label{Name: body.Name, Set: body.Set})
	})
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
	return h.changeSubjectLabel(w, r, h.Manager.AddSubjectLabel)
}

func (h *handler) removeSubjectLabel(w http.ResponseWriter, r *http.Request) error {
	return h.changeSubjectLabel(w, r, h.Manager.RemoveSubjectLabel)
}

func (h *handler) changeSubjectLabel(w http.ResponseWriter, r *http.Request, change func(context.Context, *sqlate.Tx, uuid.UUID, access.SubjectLabel) error) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	subject, err := pathID(r, "subject")
	if err != nil {
		return err
	}
	label := access.SubjectLabel{SubjectID: subject, Label: r.PathValue("label")}
	_, err = command(r.Context(), h.Database, func(ctx context.Context, tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, change(ctx, tx, caller, label)
	})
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

func command[T any](ctx context.Context, db sqlate.Beginner, run func(context.Context, *sqlate.Tx) (T, error)) (T, error) {
	return sqlate.Transact(ctx, db, func(tx *sqlate.Tx) (T, error) { return run(ctx, tx) }, nil)
}

func list[T any](ctx context.Context, db sqlate.Beginner, read func(context.Context, sqlate.Session) (query.Collection[T], error)) (query.Collection[T], error) {
	return sqlate.Transact(ctx, db, func(tx *sqlate.Tx) (query.Collection[T], error) { return read(ctx, tx) }, &sql.TxOptions{ReadOnly: true})
}
