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
	comparison  = regexp.MustCompile(`(?i)\bDISTINCT\s+FROM\b`)
	tableNamed  = regexp.MustCompile(`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+(\w+)`)
)

func namesADomainTable(statement string) bool {
	tables := tableNamed.FindAllStringSubmatch(comparison.ReplaceAllString(statement, ""), -1)
	return slices.ContainsFunc(tables, func(match []string) bool {
		return !strings.HasPrefix(match[1], access.Namespace+"_")
	})
}

func TestStatements_EachOverADomainTableIncludesTheScope(t *testing.T) {
	a := app.New(configtest.Config(t), io.Discard)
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
