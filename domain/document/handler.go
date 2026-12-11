package document

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const maxCommandBody = 1 << 16

type handler struct {
	service *Service
	limits  web.Limits
}

// Routes builds the domain's route group, /documents: the list, the read by
// ID, the create, the rename, a PUT by ID that names the document's current
// version in If-Match, and a document's labels: their list, a GET of
// /{id}/labels, and a PUT and a DELETE of /{id}/labels/{label}, which put
// the label on and take it off and answer 204, or 409 when the document
// already includes it or does not include it; and a document's shares, a
// PUT and a DELETE of /{id}/shares/{subject}/{role}, which give the subject
// the role on the document and take it away and answer 204. A share or a
// revoke answers 404 for an ID that names no document and for a caller who
// may not share it, 403 for a role a sharer may not give or take, and 409
// for a subject that does not exist, a grant it already holds, or one it
// does not hold. limits is the list's paging
// policy, and logger records the cause of every 5xx the group sends. The
// group needs caller.Require in front of it.
func Routes(service *Service, limits web.Limits, logger *slog.Logger) *web.Group {
	h := &handler{service: service, limits: limits}
	g := web.NewGroup("/documents")
	g.SetErrorWriter(web.NewErrorWriter(logger, status, data.Status))
	g.HandleErr("GET", "", h.list)
	g.HandleErr("GET", "/{id}", h.find)
	g.HandleErr("POST", "", h.create)
	g.HandleErr("PUT", "/{id}", h.rename)
	g.HandleErr("GET", "/{id}/labels", h.labels)
	g.HandleErr("PUT", "/{id}/labels/{label}", h.addLabel)
	g.HandleErr("DELETE", "/{id}/labels/{label}", h.removeLabel)
	g.HandleErr("PUT", "/{id}/shares/{subject}/{role}", h.share)
	g.HandleErr("DELETE", "/{id}/shares/{subject}/{role}", h.revoke)
	return g
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	q, err := web.ParseQuery(r.URL.Query(), h.limits)
	if err != nil {
		return err
	}
	items, paging, err := h.service.List(r.Context(), subject, q)
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusOK, web.NewPage(items, q, paging))
}

func (h *handler) find(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	id, err := web.PathUUID(r, "id")
	if err != nil {
		return err
	}
	d, err := h.service.Find(r.Context(), subject, id)
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusOK, d)
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	body, err := web.DecodeJSON[CreateDocument](w, r, maxCommandBody)
	if err != nil {
		return err
	}
	id, err := h.service.Create(r.Context(), subject, body)
	if err != nil {
		return err
	}
	w.Header().Set("Location", r.URL.Path+"/"+id.ID)
	return web.WriteJSON(w, http.StatusCreated, id)
}

func (h *handler) rename(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	id, err := web.PathUUID(r, "id")
	if err != nil {
		return err
	}
	version, err := web.IfMatch(r)
	if err != nil {
		return err
	}
	body, err := web.DecodeJSON[RenameDocument](w, r, maxCommandBody)
	if err != nil {
		return err
	}
	renamed, err := h.service.Rename(r.Context(), subject, id, version, body)
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusOK, renamed)
}

func (h *handler) labels(w http.ResponseWriter, r *http.Request) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	id, err := web.PathUUID(r, "id")
	if err != nil {
		return err
	}
	labels, err := h.service.Labels(r.Context(), subject, id)
	if err != nil {
		return err
	}
	return web.WriteJSON(w, http.StatusOK, labels)
}

func (h *handler) addLabel(w http.ResponseWriter, r *http.Request) error {
	return h.changeLabel(w, r, h.service.AddLabel)
}

func (h *handler) removeLabel(w http.ResponseWriter, r *http.Request) error {
	return h.changeLabel(w, r, h.service.RemoveLabel)
}

func (h *handler) changeLabel(w http.ResponseWriter, r *http.Request, change func(context.Context, caller.Subject, string, string) error) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	id, err := web.PathUUID(r, "id")
	if err != nil {
		return err
	}
	if err := change(r.Context(), subject, id, r.PathValue("label")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *handler) share(w http.ResponseWriter, r *http.Request) error {
	return h.changeShare(w, r, h.service.Share)
}

func (h *handler) revoke(w http.ResponseWriter, r *http.Request) error {
	return h.changeShare(w, r, h.service.Revoke)
}

func (h *handler) changeShare(w http.ResponseWriter, r *http.Request, change func(context.Context, caller.Subject, uuid.UUID, uuid.UUID, string) error) error {
	subject, err := caller.From(r.Context())
	if err != nil {
		return err
	}
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	grantee, err := pathID(r, "subject")
	if err != nil {
		return err
	}
	if err := change(r.Context(), subject, id, grantee, r.PathValue("role")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := web.PathUUID(r, name)
	if err != nil {
		return uuid.UUID{}, err
	}
	return uuid.Parse(id)
}

var shareConflicts = []error{access.ErrSubjectMissing, access.ErrGrantExists, access.ErrGrantMissing}

func status(err error) (web.Problem, bool) {
	switch {
	case errors.Is(err, ErrValidation):
		return web.Problem{Status: http.StatusBadRequest}, true
	case errors.Is(err, ErrUnitMissing):
		return web.Problem{Status: http.StatusConflict, Detail: ErrUnitMissing.Error()}, true
	case errors.Is(err, ErrLabelMissing):
		return web.Problem{Status: http.StatusConflict, Detail: ErrLabelMissing.Error()}, true
	case errors.Is(err, ErrLabelIncluded):
		return web.Problem{Status: http.StatusConflict, Detail: ErrLabelIncluded.Error()}, true
	case errors.Is(err, ErrLabelNotIncluded):
		return web.Problem{Status: http.StatusConflict, Detail: ErrLabelNotIncluded.Error()}, true
	case errors.Is(err, access.ErrRoleRefused):
		return web.Problem{Status: http.StatusForbidden, Detail: access.ErrRoleRefused.Error()}, true
	}
	for _, e := range shareConflicts {
		if errors.Is(err, e) {
			return web.Problem{Status: http.StatusConflict, Detail: e.Error()}, true
		}
	}
	return web.Problem{}, false
}
