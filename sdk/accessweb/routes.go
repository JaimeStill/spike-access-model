package accessweb

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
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
// answers a page of them; a filter on kind lists one kind. A missing field
// is a wiring defect and panics, naming the field.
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
	return []*web.Group{subjects}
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
	items := make([]Subject, len(page.Items))
	for i, s := range page.Items {
		items[i] = subjectOf(s)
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
