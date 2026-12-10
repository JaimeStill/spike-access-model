//go:build integration

package integration_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/process"

	"github.com/JaimeStill/spike-access-model/tools/warden/integration"
)

func TestCLI_Version(t *testing.T) {
	res := integration.Run(t, "version")

	if res.Code != process.ExitOK {
		t.Fatalf("code = %d, want %d; stderr = %q", res.Code, process.ExitOK, res.Stderr)
	}
	line, rest, found := strings.Cut(res.Stdout, "\n")
	if line == "" || !found || rest != "" {
		t.Errorf("stdout = %q, want one non-empty line", res.Stdout)
	}
	if res.Stderr != "" {
		t.Errorf("stderr = %q, want empty", res.Stderr)
	}
}

func TestCLI_RootHelp(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			res := integration.Run(t, args...)

			if res.Code != process.ExitUsage {
				t.Errorf("code = %d, want %d; stderr = %q", res.Code, process.ExitUsage, res.Stderr)
			}
			if !strings.Contains(res.Stdout, "version") {
				t.Errorf("stdout = %q, want the root help listing version", res.Stdout)
			}
			if res.Stderr != "" {
				t.Errorf("stderr = %q, want empty", res.Stderr)
			}
		})
	}
}

func TestCLI_UnknownCommand(t *testing.T) {
	res := integration.Run(t, "bogus")

	if res.Code != process.ExitUsage {
		t.Errorf("code = %d, want %d", res.Code, process.ExitUsage)
	}
	if want := `warden: unknown command "bogus"`; !strings.HasPrefix(res.Stderr, want) {
		t.Errorf("stderr = %q, want it to start with %q", res.Stderr, want)
	}
	if !strings.Contains(res.Stderr, "version") {
		t.Errorf("stderr = %q, want the usage listing version", res.Stderr)
	}
	if res.Stdout != "" {
		t.Errorf("stdout = %q, want empty", res.Stdout)
	}
}

func TestCLI_NoCaller(t *testing.T) {
	res := integration.Run(t, "unit", "list")

	if res.Code != process.ExitFailure {
		t.Errorf("code = %d, want %d", res.Code, process.ExitFailure)
	}
	if want := "warden unit list: as: --as or WARDEN_AS: "; !strings.HasPrefix(res.Stderr, want) {
		t.Errorf("stderr = %q, want it to start with %q", res.Stderr, want)
	}
	if res.Stdout != "" {
		t.Errorf("stdout = %q, want empty", res.Stdout)
	}
}

func TestCLI_AccessHelpListsEachNoun(t *testing.T) {
	res := integration.Run(t, "access")

	if res.Code != process.ExitUsage {
		t.Errorf("code = %d, want %d; stderr = %q", res.Code, process.ExitUsage, res.Stderr)
	}
	for _, noun := range []string{"subject", "group", "grant", "label-set", "label"} {
		if !regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(noun) + `\s{2,}\S`).MatchString(res.Stdout) {
			t.Errorf("stdout = %q, want the access help listing the %s command", res.Stdout, noun)
		}
	}
}

func TestCLI_AnUnknownKindIsAUsageError(t *testing.T) {
	res := integration.Run(t, "access", "subject", "create", "--kind", "person", "--as", "0198c5a0-0000-7000-8000-000000000001")

	if res.Code != process.ExitUsage {
		t.Errorf("code = %d, want %d", res.Code, process.ExitUsage)
	}
	if want := `--kind "person" is not human, machine, or group`; !strings.Contains(res.Stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", res.Stderr, want)
	}
	if res.Stdout != "" {
		t.Errorf("stdout = %q, want empty", res.Stdout)
	}
}
