package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-core/sse"
	"github.com/standards-lab/go-messaging"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	typeParam  = "type"
	lastHeader = "Last-Event-ID"
)

// Authority decides who may follow: AuthorizeService returns nil for a
// caller who holds the management capability service-wide, and
// access.ErrRefused for any other, over s. sdk/accessweb's Manager
// satisfies it.
type Authority interface {
	AuthorizeService(ctx context.Context, s sqlate.Session, caller uuid.UUID) error
}

// Routes is what the follow route is built from. Every field is required.
type Routes struct {
	// Stream is the stream the route follows.
	Stream messaging.History
	// Prefix is the namespace of the stream's event types, which every type
	// a follow names must sit under.
	Prefix string
	// Authority decides whether the caller may follow.
	Authority Authority
	// Database is the session the authority check runs on.
	Database sqlate.Session
	// Caller returns the ID of the request's caller; its error is the
	// route's, a 500 unless it maps to another status.
	Caller func(*http.Request) (uuid.UUID, error)
	// Events serves the follow as a server-sent event stream.
	Events web.EventStream
	// Logger records the cause of every 5xx the group sends, and of a
	// follow that ends with an error.
	Logger *slog.Logger
}

type handler struct {
	Routes
}

// Group builds the route group /access-events, to be mounted under the
// service's API prefix behind the middleware that identifies the caller.
// Its GET serves web-app-sdk's event wire contract: each event's id is its
// cursor, <created>:<sequence>, the stream's creation time in Unix
// nanoseconds, as History.Info reports it, and the event's stream sequence,
// each in decimal; its data is the event's CloudEvents 1.0 JSON-format
// document. Each type query parameter narrows the follow to that type. A
// request without Last-Event-ID follows from the stream's oldest event, and
// one with it after the cursor it carries, with no gap and no duplicate;
// then each event as it is stored. The follow answers 200 and lasts until
// its request or the run context ends, or the stream is deleted or
// recreated under it, when it ends with nothing more written.
//
// Every refusal is a problem response, sent before the stream opens: a type
// that breaks go-core's event type rule or lies outside Prefix is a 400; a
// caller without the management capability service-wide, checked once, a
// 403; a cursor that is malformed, taken in a stream since recreated, or
// past the stream's last sequence a 400 of type [ProblemUnknownCursor]; and
// a stream that cannot be described a 503. A missing field is a wiring
// defect and panics, naming the field.
func (r Routes) Group() *web.Group {
	switch {
	case r.Stream == nil:
		panic("events: Routes.Group requires a Stream")
	case r.Prefix == "":
		panic("events: Routes.Group requires a Prefix")
	case r.Authority == nil:
		panic("events: Routes.Group requires an Authority")
	case r.Database == nil:
		panic("events: Routes.Group requires a Database")
	case r.Caller == nil:
		panic("events: Routes.Group requires a Caller")
	case r.Events == web.EventStream{}:
		panic("events: Routes.Group requires Events")
	case r.Logger == nil:
		panic("events: Routes.Group requires a Logger")
	}
	h := &handler{r}
	g := web.NewGroup("/access-events")
	g.SetErrorWriter(web.NewErrorWriter(r.Logger, status))
	g.HandleErr("GET", "", h.follow)
	return g
}

func (h *handler) follow(w http.ResponseWriter, r *http.Request) error {
	caller, err := h.Caller(r)
	if err != nil {
		return err
	}
	types := r.URL.Query()[typeParam]
	if err := h.check(types); err != nil {
		return err
	}
	var from position
	last := r.Header.Get(lastHeader)
	if last != "" {
		if from, err = parsePosition(last); err != nil {
			return err
		}
	}
	if err := h.Authority.AuthorizeService(r.Context(), h.Database, caller); err != nil {
		return err
	}
	info, err := h.Stream.Info(r.Context())
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	if last != "" {
		if err := from.within(info); err != nil {
			return err
		}
	}
	opts := messaging.StreamFollowOptions{Types: types, After: from.sequence, Created: info.Created}
	err = h.Events.Serve(w, r, func(ctx context.Context, s *web.EventSender) error {
		for entry, err := range h.Stream.FollowStream(ctx, opts) {
			if errors.Is(err, messaging.ErrStreamReplaced) {
				return nil
			}
			if err != nil {
				return err
			}
			data, err := event.EncodeJSON(entry.Event)
			if err != nil {
				return fmt.Errorf("events: encode the event at %d: %w", entry.Sequence, err)
			}
			id := position{created: info.Created, sequence: entry.Sequence}.String()
			if err := s.Send(sse.Event{ID: id, Data: data}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil && r.Context().Err() == nil {
		h.Logger.WarnContext(r.Context(), "events: the follow ended with an error", "error", err)
	}
	return nil
}

func (h *handler) check(types []string) error {
	for _, t := range types {
		if err := event.CheckType(t); err != nil {
			return fmt.Errorf("%w: type %q: %w", ErrValidation, t, err)
		}
		if !strings.HasPrefix(t, h.Prefix+".") {
			return fmt.Errorf("%w: type %q is not under %s", ErrValidation, t, h.Prefix)
		}
	}
	return nil
}

func status(err error) (web.Problem, bool) {
	switch {
	case errors.Is(err, access.ErrRefused):
		return web.Problem{Status: http.StatusForbidden, Detail: access.ErrRefused.Error()}, true
	case errors.Is(err, ErrUnknownCursor):
		return web.Problem{Type: ProblemUnknownCursor, Status: http.StatusBadRequest, Detail: err.Error()}, true
	case errors.Is(err, ErrValidation):
		return web.Problem{Status: http.StatusBadRequest, Detail: err.Error()}, true
	case errors.Is(err, ErrNotReady):
		return web.Problem{Status: http.StatusServiceUnavailable, Detail: ErrNotReady.Error()}, true
	case errors.Is(err, sqlate.ErrConnectionFailed):
		return web.Problem{Status: http.StatusServiceUnavailable}, true
	}
	return web.Problem{}, false
}
