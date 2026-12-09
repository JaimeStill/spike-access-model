package config_test

import (
	"strings"
	"testing"

	"github.com/JaimeStill/spike-access-model/internal/config"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func TestAccess_FinalizeDefaultsToTheRecursiveForm(t *testing.T) {
	cfg := configtest.Minimal()
	if err := cfg.Finalize(""); err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	if got := *cfg.Access.Form; got != access.Recursive {
		t.Errorf("Access.Form = %q, want %q", got, access.Recursive)
	}
}

func TestAccess_FinalizeAcceptsEitherForm(t *testing.T) {
	for _, form := range []access.Form{access.Recursive, access.Closure} {
		t.Run(string(form), func(t *testing.T) {
			cfg := configtest.Minimal()
			cfg.Access.Form = new(form)
			if err := cfg.Finalize(""); err != nil {
				t.Fatalf("Finalize: %v", err)
			}
			if got := *cfg.Access.Form; got != form {
				t.Errorf("Access.Form = %q, want %q", got, form)
			}
		})
	}
}

func TestAccess_FinalizeRefusesAnotherFormNamingBoth(t *testing.T) {
	for _, form := range []access.Form{"", "Closure", "nested"} {
		t.Run(string(form), func(t *testing.T) {
			cfg := configtest.Minimal()
			cfg.Access.Form = new(form)
			err := cfg.Finalize("")
			if err == nil {
				t.Fatalf("Finalize accepted the form %q", form)
			}
			want := `access: form must be "recursive" or "closure", got "` + string(form) + `"`
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error = %v, want %s", err, want)
			}
		})
	}
}

func TestAccess_MergeOverlaysASetForm(t *testing.T) {
	for name, tc := range map[string]struct {
		overlay *access.Form
		want    access.Form
	}{
		"unset":       {nil, access.Closure},
		"another set": {new(access.Recursive), access.Recursive},
	} {
		t.Run(name, func(t *testing.T) {
			base := &config.Config{Access: config.AccessConfig{Form: new(access.Closure)}}
			base.Merge(&config.Config{Access: config.AccessConfig{Form: tc.overlay}})
			if got := *base.Access.Form; got != tc.want {
				t.Errorf("Access.Form = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAccess_FinalizeEnvOverrides(t *testing.T) {
	for value, want := range map[string]access.Form{"closure": access.Closure, "": access.Recursive} {
		t.Run("APP_ACCESS_FORM="+value, func(t *testing.T) {
			t.Setenv("APP_ACCESS_FORM", value)
			cfg := configtest.Minimal()
			cfg.Access.Form = new(access.Recursive)
			if err := cfg.Finalize("app"); err != nil {
				t.Fatalf("Finalize: %v", err)
			}
			if got := *cfg.Access.Form; got != want {
				t.Errorf("Access.Form = %q, want %q", got, want)
			}
			if cfg.Access.Env != (config.AccessEnv{Form: "APP_ACCESS_FORM"}) {
				t.Errorf("Access.Env = %+v", cfg.Access.Env)
			}
		})
	}

	t.Setenv("APP_ACCESS_FORM", "graph")
	err := configtest.Minimal().Finalize("app")
	if err == nil || !strings.Contains(err.Error(), `got "graph"`) {
		t.Errorf("error = %v, want the variable's form refused", err)
	}
}
