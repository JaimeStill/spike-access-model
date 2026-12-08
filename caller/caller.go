package caller

import (
	"log/slog"
	"net/http"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
)

// Header is the request header that holds the caller's ID, one UUID. It is
// also the scheme of the WWW-Authenticate challenge a 401 carries, which
// RFC 9110 section 15.5.2 requires.
const Header = "Dev-Subject"

// Require returns the middleware that needs one caller on each request. A
// request whose [Header] is missing, repeated, or not a UUID is answered
// with a 401 problem and reaches nothing behind the middleware. For every
// other request, Require logs an info record, "caller", with the ID in
// canonical form as subject and the request's correlation ID as request_id,
// the attribute the request's own record carries. It passes the caller to
// nothing. It panics on a nil logger.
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
			next.ServeHTTP(w, r)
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
