package integration

import (
	"bytes"
	"io"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/standards-lab/go-core/process/processtest"
)

// Gate relays connections to the PostgreSQL server [DSNEnv] names and holds
// back every client message that contains its text, so that a load stops at
// a point the test chose. A connection the client drops while held is
// dropped at the server too, with the message undelivered.
type Gate struct {
	// Env is the overrides that make a program connect through the gate.
	Env []string

	text     []byte
	reached  chan struct{}
	opened   chan struct{}
	reaching sync.Once
	opening  sync.Once
}

// HoldAt starts a Gate that holds back text, on an ephemeral loopback port,
// until the test ends.
func HoldAt(t testing.TB, text string) *Gate {
	t.Helper()
	server, err := url.Parse(serverDSN(t))
	if err != nil {
		t.Fatalf("parse %s: %v", DSNEnv, err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("gate: %v", err)
	}
	host, port, _ := net.SplitHostPort(l.Addr().String())
	g := &Gate{
		Env:     []string{"APP_DATABASE_HOST=" + host, "APP_DATABASE_PORT=" + port},
		text:    []byte(text),
		reached: make(chan struct{}),
		opened:  make(chan struct{}),
	}
	t.Cleanup(func() { _ = l.Close(); g.Open() })
	go func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			go g.relay(client, server.Host)
		}
	}()
	return g
}

// Await returns once a connection is held, and fails the test if none is
// within processtest.Failsafe.
func (g *Gate) Await(t testing.TB) {
	t.Helper()
	select {
	case <-g.reached:
	case <-time.After(processtest.Failsafe):
		t.Fatalf("no client sent %q within %s", g.text, processtest.Failsafe)
	}
}

// Open delivers the held messages and holds back no other.
func (g *Gate) Open() { g.opening.Do(func() { close(g.opened) }) }

func (g *Gate) relay(client net.Conn, target string) {
	defer func() { _ = client.Close() }()
	server, err := net.Dial("tcp", target)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	go func() {
		_, _ = io.Copy(client, server)
		_ = client.Close()
	}()

	chunks := make(chan []byte)
	done := make(chan struct{})
	defer close(done)
	go read(client, chunks, done)
	var recent []byte
	for chunk := range chunks {
		recent = append(recent, chunk...)
		if bytes.Contains(recent, g.text) && !g.hold(chunks, &chunk) {
			return
		}
		recent = bytes.Clone(recent[max(0, len(recent)-len(g.text)):])
		if _, err := server.Write(chunk); err != nil {
			return
		}
	}
}

func (g *Gate) hold(chunks <-chan []byte, held *[]byte) bool {
	g.reaching.Do(func() { close(g.reached) })
	for {
		select {
		case <-g.opened:
			return true
		case more, ok := <-chunks:
			if !ok {
				return false
			}
			*held = append(*held, more...)
		}
	}
}

func read(client net.Conn, chunks chan<- []byte, done <-chan struct{}) {
	defer close(chunks)
	for {
		buf := make([]byte, 64<<10)
		n, err := client.Read(buf)
		if n > 0 {
			select {
			case chunks <- buf[:n]:
			case <-done:
				return
			}
		}
		if err != nil {
			return
		}
	}
}
