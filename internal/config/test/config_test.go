package config_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	libconfig "github.com/standards-lab/go-core/config"
	"github.com/standards-lab/go-core/logging"
	"github.com/standards-lab/go-web-sdk"

	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
)

func TestConfig_MergeOverlaysSetFields(t *testing.T) {
	base := &config.Config{ShutdownTimeout: libconfig.Duration(10 * time.Second)}
	base.Log.Level = logging.LevelInfo
	base.Server.Host = "0.0.0.0"

	overlay := &config.Config{}
	overlay.Log.Level = logging.LevelDebug
	overlay.Server.Host = "127.0.0.1"

	base.Merge(overlay)

	if base.Log.Level != logging.LevelDebug {
		t.Errorf("Log.Level = %s, want debug", base.Log.Level)
	}
	if base.Server.Host != "127.0.0.1" {
		t.Errorf("Server.Host = %s, want 127.0.0.1", base.Server.Host)
	}
	if got := base.ShutdownTimeout.Duration(); got != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 10s", got)
	}
}

func TestConfig_FinalizeDefaults(t *testing.T) {
	cfg := configtest.Minimal()
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	if got := cfg.ShutdownTimeout.Duration(); got != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 10s", got)
	}
	if cfg.Log.Level != logging.LevelInfo {
		t.Errorf("Log.Level = %s, want info", cfg.Log.Level)
	}
	if got := cfg.Server.Addr(); got != "127.0.0.1:8085" {
		t.Errorf("Server.Addr() = %s, want 127.0.0.1:8085", got)
	}
	if cfg.Messaging.Source != "spike" {
		t.Errorf("Messaging.Source = %q, want spike", cfg.Messaging.Source)
	}
	if n := cfg.NATS; n.Stream != "SPIKE" || n.Prefix != config.EventPrefix || n.Owner == nil || !*n.Owner || n.MaxAge != 0 {
		t.Errorf("NATS = %+v, want the owned stream SPIKE under %s, keeping every event", n, config.EventPrefix)
	}
}

func TestConfig_FinalizeKeepsASetMessagingBlock(t *testing.T) {
	cfg := configtest.Minimal()
	cfg.Messaging.Source = "elsewhere"
	cfg.NATS.Stream = "OTHER"
	cfg.NATS.Prefix = "other"
	cfg.NATS.Owner = new(false)
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if cfg.Messaging.Source != "elsewhere" || cfg.NATS.Stream != "OTHER" || cfg.NATS.Prefix != "other" || *cfg.NATS.Owner {
		t.Errorf("Messaging = %+v, NATS = %+v, want the values set kept", cfg.Messaging, cfg.NATS)
	}
}

func TestConfig_FinalizeRefusesAnInvalidMessagingBlock(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(*config.Config)
		want string
	}{
		"a relay poll":      {func(c *config.Config) { c.Messaging.RelayPoll = libconfig.Duration(-time.Second) }, "messaging: relay_poll must be positive"},
		"a NATS credential": {func(c *config.Config) { c.NATS.User = "app" }, "nats: "},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := configtest.Minimal()
			tc.set(cfg)
			if err := cfg.Finalize(""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Finalize = %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestConfig_FinalizeReadsEnvUnderPrefix(t *testing.T) {
	t.Setenv("SVC_LOG_LEVEL", "debug")
	t.Setenv("SVC_SERVER_PORT", "9090")
	t.Setenv("APP_LOG_LEVEL", "error")
	t.Setenv("APP_SERVER_PORT", "7070")

	cfg := configtest.Minimal()
	if err := cfg.Finalize("svc"); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	if cfg.Log.Level != logging.LevelDebug {
		t.Errorf("Log.Level = %s, want debug from SVC_LOG_LEVEL", cfg.Log.Level)
	}
	if cfg.Server.Port == nil || *cfg.Server.Port != 9090 {
		t.Errorf("Server.Port = %v, want 9090 from SVC_SERVER_PORT", cfg.Server.Port)
	}
}

func TestConfig_FinalizeEnvOverrides(t *testing.T) {
	t.Setenv("APP_SHUTDOWN_TIMEOUT", "30s")
	t.Setenv("APP_LOG_LEVEL", "debug")
	t.Setenv("APP_SERVER_PORT", "9090")

	cfg := configtest.Minimal()
	if err := cfg.Finalize("app"); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	if got := cfg.ShutdownTimeout.Duration(); got != 30*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 30s", got)
	}
	if cfg.Log.Level != logging.LevelDebug {
		t.Errorf("Log.Level = %s, want debug", cfg.Log.Level)
	}
	if cfg.Server.Port == nil || *cfg.Server.Port != 9090 {
		t.Errorf("Server.Port = %v, want 9090", cfg.Server.Port)
	}
}

func TestConfig_FinalizeRejectsNonPositiveShutdownTimeout(t *testing.T) {
	for _, v := range []string{"-5s", "0s"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("APP_SHUTDOWN_TIMEOUT", v)

			cfg := configtest.Minimal()
			err := cfg.Finalize("app")
			if err == nil {
				t.Fatalf("Finalize accepted shutdown_timeout %s", v)
			}
			if !strings.Contains(err.Error(), "shutdown_timeout must be positive") {
				t.Errorf("error = %v, want \"shutdown_timeout must be positive\"", err)
			}
		})
	}
}

func TestConfig_FinalizeRejectsNonPositiveFileShutdownTimeout(t *testing.T) {
	cfg := configtest.Minimal()
	cfg.ShutdownTimeout = libconfig.Duration(-time.Second)
	err := cfg.Finalize("")
	if err == nil || !strings.Contains(err.Error(), "shutdown_timeout must be positive") {
		t.Errorf("Finalize = %v, want \"shutdown_timeout must be positive\"", err)
	}
}

func TestConfig_FinalizeRejectsUnparsableShutdownTimeout(t *testing.T) {
	t.Setenv("APP_SHUTDOWN_TIMEOUT", "soon")

	cfg := configtest.Minimal()
	err := cfg.Finalize("app")
	if err == nil {
		t.Fatal("Finalize accepted an unparsable APP_SHUTDOWN_TIMEOUT")
	}
	if !strings.Contains(err.Error(), "APP_SHUTDOWN_TIMEOUT") {
		t.Errorf("error = %v, want it to name APP_SHUTDOWN_TIMEOUT", err)
	}
}

func TestConfig_FinalizeEmptyPrefixReadsNoShutdownOverride(t *testing.T) {
	t.Setenv("APP_SHUTDOWN_TIMEOUT", "30s")
	t.Setenv("SHUTDOWN_TIMEOUT", "30s")

	cfg := configtest.Minimal()
	cfg.ShutdownTimeout = libconfig.Duration(3 * time.Second)
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if got := cfg.ShutdownTimeout.Duration(); got != 3*time.Second {
		t.Errorf("ShutdownTimeout = %s, want the configured 3s", got)
	}
}

func TestConfig_MergeOverlayShutdownTimeoutReplacesBase(t *testing.T) {
	base := &config.Config{ShutdownTimeout: libconfig.Duration(10 * time.Second)}
	base.Merge(&config.Config{ShutdownTimeout: libconfig.Duration(3 * time.Second)})

	if got := base.ShutdownTimeout.Duration(); got != 3*time.Second {
		t.Errorf("ShutdownTimeout = %s, want the overlay's 3s", got)
	}
}

func TestConfig_FinalizeAcceptsLoopbackHosts(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "127.0.0.2", "::1"} {
		t.Run(host, func(t *testing.T) {
			cfg := configtest.Minimal()
			cfg.Server.Host = host
			if err := cfg.Finalize(""); err != nil {
				t.Fatalf("Finalize: %v", err)
			}
			if cfg.Server.Host != host {
				t.Errorf("Server.Host = %s, want %s", cfg.Server.Host, host)
			}
		})
	}
}

var refusedHosts = []string{"0.0.0.0", "::", "192.168.1.10", "localhost", "127.0.0.1.example.com", "[::1]"}

func wantHostRefused(t *testing.T, err error, host string) {
	t.Helper()
	if err == nil {
		t.Fatalf("accepted the host %s", host)
	}
	want := "server: host must be a literal loopback IP address"
	if !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), strconv.Quote(host)) {
		t.Errorf("error = %v, want %q and the host %q", err, want, host)
	}
}

func TestConfig_FinalizeRefusesOtherHosts(t *testing.T) {
	for _, host := range refusedHosts {
		t.Run(host, func(t *testing.T) {
			cfg := configtest.Minimal()
			cfg.Server.Host = host
			wantHostRefused(t, cfg.Finalize(""), host)
		})
	}
}

func TestConfig_FinalizeRefusesOtherHostsFromEnv(t *testing.T) {
	for _, host := range refusedHosts {
		t.Run(host, func(t *testing.T) {
			t.Setenv("APP_SERVER_HOST", host)

			cfg := configtest.Minimal()
			cfg.Server.Host = "127.0.0.1"
			wantHostRefused(t, cfg.Finalize("app"), host)
		})
	}
}

func TestConfig_FinalizeWrapsChildErrors(t *testing.T) {
	t.Setenv("APP_LOG_LEVEL", "verbose")

	cfg := configtest.Minimal()
	err := cfg.Finalize("app")
	if err == nil {
		t.Fatal("Finalize accepted an invalid log level")
	}
	if !strings.Contains(err.Error(), "log:") {
		t.Errorf("error = %v, want the log block wrap", err)
	}
}

func TestDatabase_FinalizeRequiresAName(t *testing.T) {
	cfg := &config.Config{}
	err := cfg.Finalize("")
	if err == nil || !strings.Contains(err.Error(), "database: database name required") {
		t.Errorf("Finalize = %v, want the database block's missing name", err)
	}
}

func TestDatabase_MergeOverlaysSetFields(t *testing.T) {
	base := configtest.Minimal()
	base.Database.Host = "127.0.0.1"

	overlay := &config.Config{}
	overlay.Database.Password = "secret"

	base.Merge(overlay)

	if base.Database.Name != "app" || base.Database.Host != "127.0.0.1" || base.Database.Password != "secret" {
		t.Errorf("Database = %+v, want the base's name and host with the overlay's password", base.Database)
	}
}

func TestReads_FinalizeDefaults(t *testing.T) {
	cfg := configtest.Minimal()
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	if got := cfg.Reads.Limits(); got != (web.Limits{DefaultSize: 20, MaxSize: 100}) {
		t.Errorf("Reads.Limits() = %+v, want {20 100}", got)
	}
	if cfg.Reads.Env != (config.ReadsEnv{}) {
		t.Errorf("Reads.Env = %+v, want empty under the empty prefix", cfg.Reads.Env)
	}
}

func TestReads_MergeOverlaysSetFields(t *testing.T) {
	base := &config.Config{}
	base.Reads.DefaultSize = new(10)
	base.Reads.MaxSize = new(50)

	overlay := &config.Config{}
	overlay.Reads.MaxSize = new(200)

	base.Merge(overlay)

	if got := *base.Reads.MaxSize; got != 200 {
		t.Errorf("Reads.MaxSize = %d, want 200", got)
	}
	if got := *base.Reads.DefaultSize; got != 10 {
		t.Errorf("Reads.DefaultSize = %d, want 10", got)
	}
}

func TestReads_FinalizeEnvOverrides(t *testing.T) {
	t.Setenv("APP_READS_DEFAULT_SIZE", "25")
	t.Setenv("APP_READS_MAX_SIZE", "250")

	cfg := configtest.Minimal()
	if err := cfg.Finalize("app"); err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	if got := cfg.Reads.Limits(); got != (web.Limits{DefaultSize: 25, MaxSize: 250}) {
		t.Errorf("Reads.Limits() = %+v, want {25 250}", got)
	}
	want := config.ReadsEnv{DefaultSize: "APP_READS_DEFAULT_SIZE", MaxSize: "APP_READS_MAX_SIZE"}
	if cfg.Reads.Env != want {
		t.Errorf("Reads.Env = %+v, want %+v", cfg.Reads.Env, want)
	}
}

func TestReads_FinalizeRejectsInvalidPolicy(t *testing.T) {
	cases := map[string]struct {
		defaultSize, maxSize string
		want                 string
	}{
		"default below one":    {"0", "100", "default_size"},
		"max below default":    {"20", "10", "max_size"},
		"default not a number": {"twenty", "100", "APP_READS_DEFAULT_SIZE"},
		"max not a number":     {"20", "many", "APP_READS_MAX_SIZE"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("APP_READS_DEFAULT_SIZE", tc.defaultSize)
			t.Setenv("APP_READS_MAX_SIZE", tc.maxSize)

			cfg := configtest.Minimal()
			err := cfg.Finalize("app")
			if err == nil {
				t.Fatal("Finalize accepted an invalid reads policy")
			}
			if !strings.Contains(err.Error(), "reads:") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want the reads block wrap naming %s", err, tc.want)
			}
		})
	}
}
