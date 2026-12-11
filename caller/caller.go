package caller

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-web-sdk"
)

// Header is the request header that holds the caller's ID, one UUID. It is
// also the scheme of the WWW-Authenticate challenge a 401 sends, which
// RFC 9110 section 15.5.2 requires.
const Header = "Dev-Subject"

// Extension is the name of the CloudEvents extension attribute that carries
// the ID of the caller whose command raised an event.
const Extension = "caller"

// Subject is who a request is for: the ID its [Header] holds and nothing
// looked up about it, so it may name no subject sdk/access knows. It is its
// own type so that no document's or unit's ID passes for it.
type Subject struct {
	ID uuid.UUID
}

// Raised returns the options that raise an event for s's command: the
// [Extension] attribute set to its ID, in canonical form.
func (s Subject) Raised() event.RaiseOptions {
	return event.RaiseOptions{Extensions: map[string]string{Extension: s.ID.String()}}
}

type contextKey struct{}

// From returns the caller [Require] put in a request's context. Only a
// handler calls it, and passes the caller on as an argument. A context
// Require did not prepare is an error, not a caller with no grants.
func From(ctx context.Context) (Subject, error) {
	s, ok := ctx.Value(contextKey{}).(Subject)
	if !ok {
		return Subject{}, errors.New("caller: the request did not pass Require")
	}
	return s, nil
}

// Require returns the middleware that needs one caller on each request. A
// request whose [Header] is missing, repeated, or not a UUID is answered
// with a 401 problem and reaches nothing behind the middleware. For every
// other request, Require logs an info record, "caller", with the ID in
// canonical form as subject and the request's correlation ID as request_id,
// the attribute the request's own record holds, and passes the caller to
// the handler, which reads it with [From]. It panics on a nil logger.
func Require(logger *slog.Logger) web.Middleware {
	ew := web.NewErrorWriter(logger)
	return func(next http.Handler) http.Handler {
		return web.Handle(func(w http.ResponseWriter, r *http.Request) error {
			values := r.Header.Values(Header)
			if len(values) != 1 {
				return refuse(w)
			}
			id, err := uuid.Parse(values[0])
			if err != nil {
				return refuse(w)
			}
			requestID, _ := web.RequestIDFrom(r.Context())
			logger.LogAttrs(r.Context(), slog.LevelInfo, "caller",
				slog.String("subject", id.String()),
				slog.String("request_id", requestID),
			)
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, Subject{ID: id})))
			return nil
		}, ew)
	}
}

func refuse(w http.ResponseWriter) error {
	w.Header().Set("WWW-Authenticate", Header)
	return web.Problem{
		Status: http.StatusUnauthorized,
		Detail: "the request needs one " + Header + " header holding one UUID",
	}
}
