package app_test

import (
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/internal/app"
	"github.com/JaimeStill/spike-access-model/internal/apptest"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

var (
	placeholder = regexp.MustCompile(`\$\d+`)
	notATable   = regexp.MustCompile(`(?i)\b(?:DISTINCT\s+FROM|FOR\s+UPDATE)\b`)
	tableNamed  = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+(\w+)`)
)

func namesADomainTable(statement string) bool {
	tables := tableNamed.FindAllStringSubmatch(notATable.ReplaceAllString(statement, ""), -1)
	return slices.ContainsFunc(tables, func(match []string) bool {
		return !strings.HasPrefix(match[1], access.Namespace+"_") && !strings.HasPrefix(match[1], "messaging_")
	})
}

func TestStatements_EachOverADomainTableIncludesTheScope(t *testing.T) {
	for _, form := range []access.Form{access.Recursive, access.Closure} {
		t.Run(string(form), func(t *testing.T) {
			cfg := configtest.Config(t)
			cfg.Access.Form = new(form)
			assertEachIncludesTheScope(t, app.New(cfg, io.Discard), form)
		})
	}
}

func assertEachIncludesTheScope(t *testing.T, a *app.App, form access.Form) {
	t.Helper()
	rec := apptest.ScriptDatabase(t, a)
	db := buildAsRun(t, a).Get(a.Nodes().SQL)
	if err := db.Verify(t.Context()); err != nil {
		t.Fatalf("Verify: %v", err)
	}

	const include = "id IN ("
	scoped := db.Catalog.MustCompile(fstest.MapFS{
		"statements/scoped.sql": {Data: []byte("--| tier: standard\nSELECT 1 WHERE " + include + "{{> access.scope}})")},
	}, "statements", db.Dialect()).Statement("scoped").Text()
	_, predicate, _ := strings.Cut(scoped, include)
	if reads := strings.Contains(predicate, "access_group_closure"); reads != (form == access.Closure) {
		t.Errorf("the %s form's predicate reads the group closure: %t", form, reads)
	}
	want := regexp.MustCompile(`\b` + regexp.QuoteMeta(include+placeholder.ReplaceAllString(predicate, "$$")))

	const seeds = "ON CONFLICT (id) DO NOTHING"
	scopedStatements := 0
	for _, call := range rec.Calls() {
		if call.Op != sqltest.OpPrepare || strings.Contains(call.SQL, seeds) || !namesADomainTable(call.SQL) {
			continue
		}
		if !want.MatchString(placeholder.ReplaceAllString(call.SQL, "$$")) {
			t.Errorf("a statement leaves out %s{{> access.scope}}):\n%s", include, call.SQL)
			continue
		}
		scopedStatements++
	}
	if scopedStatements == 0 {
		t.Error("no registered store prepared a scoped statement")
	}
}
