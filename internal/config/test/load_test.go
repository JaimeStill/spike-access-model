package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func inDir(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	t.Chdir(dir)
	t.Setenv("APP_ENV", "")
	t.Setenv("APP_ADMIN_SEED", "")
	t.Setenv("APP_ACCESS_FORM", "")
	t.Setenv("APP_SHUTDOWN_TIMEOUT", "")
	t.Setenv("APP_SERVER_HOST", "")
	t.Setenv("APP_SERVER_PORT", "")
	t.Setenv("APP_DATABASE_HOST", "")
	t.Setenv("APP_DATABASE_PORT", "")
	t.Setenv("APP_DATABASE_NAME", "")
	t.Setenv("APP_DATABASE_USER", "")
	t.Setenv("APP_DATABASE_PASSWORD", "")
}

func TestLoad_ShutdownTimeoutIsTopLevelKey(t *testing.T) {
	inDir(t, map[string]string{"config.json": `{"database": {"name": "app"}, "shutdown_timeout": "3s"}`})

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.ShutdownTimeout.Duration(); got != 3*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 3s from the file", got)
	}
}

func TestLoad_ShutdownTimeoutDefaultsTo10s(t *testing.T) {
	inDir(t, map[string]string{"config.json": `{"database": {"name": "app"}}`})

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.ShutdownTimeout.Duration(); got != 10*time.Second {
		t.Errorf("ShutdownTimeout = %s, want the 10s default", got)
	}
}

func TestLoad_EnvOverridesFileShutdownTimeout(t *testing.T) {
	inDir(t, map[string]string{"config.json": `{"database": {"name": "app"}, "shutdown_timeout": "3s"}`})
	t.Setenv("APP_SHUTDOWN_TIMEOUT", "4s")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.ShutdownTimeout.Duration(); got != 4*time.Second {
		t.Errorf("ShutdownTimeout = %s, want 4s from APP_SHUTDOWN_TIMEOUT", got)
	}
}

func TestLoad_OverlayShutdownTimeout(t *testing.T) {
	cases := map[string]struct {
		overlay string
		want    time.Duration
	}{
		"overlay sets it":   {`{"shutdown_timeout": "7s"}`, 7 * time.Second},
		"overlay leaves it": {`{"log": {"level": "debug"}}`, 3 * time.Second},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			inDir(t, map[string]string{
				"config.json":      `{"database": {"name": "app"}, "shutdown_timeout": "3s"}`,
				"config.test.json": tc.overlay,
			})
			t.Setenv("APP_ENV", "test")

			cfg, err := config.Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.ShutdownTimeout.Duration(); got != tc.want {
				t.Errorf("ShutdownTimeout = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestLoad_RefusesOverlayHost(t *testing.T) {
	inDir(t, map[string]string{
		"config.json":      `{"server": {"host": "127.0.0.1"}}`,
		"config.test.json": `{"server": {"host": "0.0.0.0"}}`,
	})
	t.Setenv("APP_ENV", "test")

	_, err := config.Load()
	wantHostRefused(t, err, "0.0.0.0")
}

func TestLoad_CommittedFilesServeLoopbackRecursivelyAndSeedOnlyLocally(t *testing.T) {
	for env, seed := range map[string]string{"": "", "local": "demo"} {
		t.Run("APP_ENV="+env, func(t *testing.T) {
			files := map[string]string{}
			for _, name := range []string{"config.json", "config.local.json"} {
				body, err := os.ReadFile(filepath.Join("..", "..", "..", name))
				if err != nil {
					t.Fatalf("read the committed %s: %v", name, err)
				}
				files[name] = string(body)
			}
			inDir(t, files)
			t.Setenv("APP_ENV", env)

			cfg, err := config.Load()
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got := cfg.Server.Addr(); got != "127.0.0.1:8085" {
				t.Errorf("Server.Addr() = %s, want 127.0.0.1:8085", got)
			}
			if got := *cfg.Admin.Seed; got != seed {
				t.Errorf("Admin.Seed = %q, want %q", got, seed)
			}
			if got := *cfg.Access.Form; got != access.Recursive {
				t.Errorf("Access.Form = %q, want %q", got, access.Recursive)
			}
		})
	}
}

func TestLoad_CommittedFilesNameTheDevelopmentDatabaseAndBroker(t *testing.T) {
	files := map[string]string{}
	for name, committed := range map[string]string{
		"config.json":  "config.json",
		"secrets.json": "secrets.example.json",
	} {
		body, err := os.ReadFile(filepath.Join("..", "..", "..", committed))
		if err != nil {
			t.Fatalf("read the committed %s: %v", committed, err)
		}
		files[name] = string(body)
	}
	if strings.Contains(files["config.json"], "password") {
		t.Error("config.json holds a password; it belongs in secrets.json")
	}
	inDir(t, files)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	db := cfg.Database
	if db.Host != "127.0.0.1" || *db.Port != 5444 || db.Name != "app" || db.User != "app" || db.Password != "app" {
		t.Errorf("Database = %+v, want app:app@127.0.0.1:5444/app", db)
	}
	if got := cfg.NATS.URL; got != "nats://127.0.0.1:4244" {
		t.Errorf("NATS.URL = %q, want nats://127.0.0.1:4244", got)
	}
}

func TestLoad_RejectsUnknownTopLevelKeys(t *testing.T) {
	for _, key := range []string{"Config", "Env"} {
		t.Run(key, func(t *testing.T) {
			inDir(t, map[string]string{"config.json": `{"` + key + `": {}}`})

			_, err := config.Load()
			if err == nil {
				t.Fatalf("Load accepted a %q key", key)
			}
			if want := `unknown field "` + key + `"`; !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want %s", err, want)
			}
		})
	}
}
