package config_test

import (
	"testing"

	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
)

func TestAdmin_FinalizeDefaultsToNoSeed(t *testing.T) {
	cfg := configtest.Minimal()
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if got := *cfg.Admin.Seed; got != "" {
		t.Errorf("Admin.Seed = %q, want none", got)
	}
}

func TestAdmin_MergeOverlaysASetSeed(t *testing.T) {
	for name, tc := range map[string]struct {
		overlay *string
		want    string
	}{
		"unset":        {nil, "demo"},
		"another name": {new("other"), "other"},
		"empty":        {new(""), ""},
	} {
		t.Run(name, func(t *testing.T) {
			base := &config.Config{Admin: config.AdminConfig{Seed: new("demo")}}
			base.Merge(&config.Config{Admin: config.AdminConfig{Seed: tc.overlay}})
			if got := *base.Admin.Seed; got != tc.want {
				t.Errorf("Admin.Seed = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAdmin_FinalizeEnvOverrides(t *testing.T) {
	for value, want := range map[string]string{"other": "other", "": "demo"} {
		t.Run("APP_ADMIN_SEED="+value, func(t *testing.T) {
			t.Setenv("APP_ADMIN_SEED", value)
			cfg := configtest.Minimal()
			cfg.Admin.Seed = new("demo")
			if err := cfg.Finalize("app"); err != nil {
				t.Fatalf("Finalize: %v", err)
			}
			if got := *cfg.Admin.Seed; got != want {
				t.Errorf("Admin.Seed = %q, want %q", got, want)
			}
			if cfg.Admin.Env != (config.AdminEnv{Seed: "APP_ADMIN_SEED"}) {
				t.Errorf("Admin.Env = %+v", cfg.Admin.Env)
			}
		})
	}
}
