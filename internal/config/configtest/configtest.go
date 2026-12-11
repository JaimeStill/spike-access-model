package configtest

import (
	"net"
	"strconv"
	"testing"

	"github.com/standards-lab/go-core/logging"

	"github.com/JaimeStill/spike-access-model/internal/config"
)

// Minimal returns an unfinalized Config with every block's required fields
// set and nothing else, the base for a test that calls Finalize itself.
func Minimal() *config.Config {
	cfg := &config.Config{}
	cfg.Database.Name = "app"
	return cfg
}

// Config returns a finalized Config whose composition performs no I/O: the
// server on a loopback ephemeral port, debug logging so requests leave
// records, and the database and the NATS server at closed loopback ports,
// so a connection is refused at once. The empty prefix disables environment
// overrides.
func Config(t *testing.T) *config.Config {
	t.Helper()
	cfg := Minimal()
	cfg.Server.Host = "127.0.0.1"
	cfg.Server.Port = new(int)
	cfg.Log.Level = logging.LevelDebug
	cfg.Database.Host = "127.0.0.1"
	cfg.Database.Port = new(closedPort(t))
	cfg.Database.User = "app"
	cfg.NATS.URL = "nats://127.0.0.1:" + strconv.Itoa(closedPort(t))
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("finalize hermetic config: %v", err)
	}
	return cfg
}

func closedPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a port: %v", err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}
