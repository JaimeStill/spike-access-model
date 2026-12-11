package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
	"uuid"
)

// CallerHeader is the request header that holds the caller's ID, one UUID.
const CallerHeader = "Dev-Subject"

const timeout = 30 * time.Second

// Client sends requests to one service as one caller. Each request is
// bounded at 30 seconds, but for a [Client.Follow], whose wait for the
// answer alone is, and none follows a redirect. A request the service
// answers with any status but the one its method expects fails, with a
// [Refusal] when the answer is a problem document.
type Client struct {
	base   *url.URL
	caller uuid.UUID
	http   *http.Client
	stream *http.Client
}

// New returns a Client that sends to the service at base, as caller. It
// sends nothing itself.
func New(base *url.URL, caller uuid.UUID) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = timeout
	return &Client{
		base:   base,
		caller: caller,
		http:   &http.Client{Timeout: timeout, CheckRedirect: noRedirect},
		stream: &http.Client{Transport: transport, CheckRedirect: noRedirect},
	}
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// Identity is the service's answer to a command: the ID of the row the
// command wrote and the version it left the row at.
type Identity struct {
	ID      uuid.UUID `json:"id"`
	Version int64     `json:"version"`
}

// Get reads path, relative to the service's address, with query, and
// returns the JSON the service answered with a 200.
func (c *Client) Get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	target := c.base.JoinPath(path)
	target.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	var body json.RawMessage
	err = c.send(req, http.StatusOK, &body)
	return body, err
}

// Create posts body, encoded as JSON, to path, and returns the created
// row's Identity from the service's 201.
func (c *Client) Create(ctx context.Context, path string, body any) (Identity, error) {
	req, err := c.command(ctx, http.MethodPost, path, body)
	if err != nil {
		return Identity{}, err
	}
	var id Identity
	err = c.send(req, http.StatusCreated, &id)
	return id, err
}

// Replace puts body, encoded as JSON, to path on the condition that the row
// there is still at version, which it names in If-Match, and returns the
// row's new Identity from the service's 200.
func (c *Client) Replace(ctx context.Context, path string, version int64, body any) (Identity, error) {
	req, err := c.command(ctx, http.MethodPut, path, body)
	if err != nil {
		return Identity{}, err
	}
	req.Header.Set("If-Match", fmt.Sprintf(`"%d"`, version))
	var id Identity
	err = c.send(req, http.StatusOK, &id)
	return id, err
}

// Put puts nothing to path, with query, and expects the service's 204.
func (c *Client) Put(ctx context.Context, path string, query url.Values) error {
	return c.empty(ctx, http.MethodPut, path, query)
}

// Delete deletes path, with query, and expects the service's 204.
func (c *Client) Delete(ctx context.Context, path string, query url.Values) error {
	return c.empty(ctx, http.MethodDelete, path, query)
}

func (c *Client) empty(ctx context.Context, method, path string, query url.Values) error {
	target := c.base.JoinPath(path)
	target.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, target.String(), nil)
	if err != nil {
		return err
	}
	return c.send(req, http.StatusNoContent, nil)
}

func (c *Client) command(ctx context.Context, method, path string, body any) (*http.Request, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.JoinPath(path).String(), bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func (c *Client) send(req *http.Request, want int, reply any) error {
	req.Header.Set(CallerHeader, c.caller.String())
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return fmt.Errorf("%s %s: read the reply: %w", req.Method, req.URL.Redacted(), err)
	}
	if res.StatusCode != want {
		return refusal(req, res, body)
	}
	if reply == nil {
		return nil
	}
	if err := json.Unmarshal(body, reply); err != nil {
		return fmt.Errorf("%s %s: read the reply: %w", req.Method, req.URL.Redacted(), err)
	}
	return nil
}
