package api

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
)

const problemMediaType = "application/problem+json"

// Refusal is the error of a request the service answered with an RFC 9457
// problem document. It reads as the status and the service's reason, as in
// "404 Not Found" or "409 Conflict: the unit does not exist".
type Refusal struct {
	Status int    `json:"-"`
	Detail string `json:"detail"`
}

func (r *Refusal) Error() string {
	line := statusLine(r.Status)
	if r.Detail != "" {
		line += ": " + r.Detail
	}
	return line
}

func refusal(req *http.Request, res *http.Response, body []byte) error {
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if media == problemMediaType {
		var r Refusal
		if err := json.Unmarshal(body, &r); err == nil {
			r.Status = res.StatusCode
			return &r
		}
	}
	return fmt.Errorf("%s %s: unexpected reply %s: %.200q", req.Method, req.URL.Redacted(), statusLine(res.StatusCode), body)
}

func statusLine(status int) string {
	return fmt.Sprintf("%d %s", status, http.StatusText(status))
}
