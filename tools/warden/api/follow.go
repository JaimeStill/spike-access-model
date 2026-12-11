package api

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"

	"github.com/standards-lab/go-core/sse"
)

const (
	eventStreamMediaType = "text/event-stream"
	lastEventIDHeader    = "Last-Event-ID"
)

// Stream is one open server-sent event stream, which [Client.Follow]
// returns. Close it once done with it.
type Stream struct {
	body    io.ReadCloser
	decoder *sse.Decoder
}

// Follow opens the server-sent event stream at path, relative to the
// service's address, with query. A non-empty after is the cursor the
// stream resumes after, sent as Last-Event-ID. Follow returns once the
// service answers: with the open [Stream] on a 200 that carries an event
// stream, with a [Refusal] on a problem document, and with an error on any
// other answer. The wait for that answer is bounded at 30 seconds; the
// stream itself lasts until ctx ends or the service closes it.
func (c *Client) Follow(ctx context.Context, path string, query url.Values, after string) (*Stream, error) {
	target := c.base.JoinPath(path)
	target.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(CallerHeader, c.caller.String())
	req.Header.Set("Accept", eventStreamMediaType)
	if after != "" {
		req.Header.Set(lastEventIDHeader, after)
	}
	res, err := c.stream.Do(req)
	if err != nil {
		return nil, err
	}
	media, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode == http.StatusOK && media == eventStreamMediaType {
		return &Stream{body: res.Body, decoder: sse.NewDecoder(res.Body)}, nil
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: read the reply: %w", req.Method, req.URL.Redacted(), err)
	}
	return nil, refusal(req, res, body)
}

// Next returns the stream's next event, waiting for the service to send
// it. It returns io.EOF once the service closes the stream.
func (s *Stream) Next() (sse.Event, error) {
	return s.decoder.Next()
}

// Close closes the stream.
func (s *Stream) Close() error {
	return s.body.Close()
}
