package app_test

import (
	"io"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/internal/app"
	"github.com/JaimeStill/spike-access-model/internal/apptest"
	"github.com/JaimeStill/spike-access-model/internal/config/configtest"
)

var placeholder = regexp.MustCompile(`\$\d+`)

func TestReadModels_EachIncludesTheScope(t *testing.T) {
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

	const countedPage = "sqlate_total"
	readModels := 0
	for _, call := range rec.Calls() {
		if call.Op != sqltest.OpPrepare || !strings.Contains(call.SQL, countedPage) {
			continue
		}
		readModels++
		if !want.MatchString(placeholder.ReplaceAllString(call.SQL, "$$")) {
			t.Errorf("a read model leaves out %s{{> access.scope}}):\n%s", include, call.SQL)
		}
	}
	if readModels == 0 {
		t.Error("no registered store prepared a read model")
	}
}
