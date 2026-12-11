package loader_test

import (
	"errors"
	"testing"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/dataset/loader"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func TestLoad_AnotherDriverIsRefusedBeforeAnyStatement(t *testing.T) {
	pool, rec := sqltest.Open(t)
	db := sqlate.Wrap(pool, sqltest.Dialect{})
	err := loader.New(db, access.New(db.Dialect(), access.Recursive)).Load(t.Context(), dataset.Generate(dataset.Seed, dataset.Docs2K))
	if !errors.Is(err, loader.ErrDriver) {
		t.Errorf("err = %v, want ErrDriver", err)
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Errorf("calls = %v, want none", calls)
	}
}
