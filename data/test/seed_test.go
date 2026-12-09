package data_test

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type part struct {
	key string
	err error
}

func (p part) Key() string { return p.key }

func (p part) Apply(_ context.Context, _ *data.SeedTx, rows json.RawMessage) (int, error) {
	decoded, err := data.SeedRows[json.RawMessage](rows)
	if err != nil {
		return 0, err
	}
	return len(decoded), p.err
}

func seeder(t *testing.T, seeds ...data.Seed) (*data.Seeder, *sqltest.Recorder) {
	t.Helper()
	pool, rec := sqltest.Open(t)
	db := data.New(sqlate.Wrap(pool, sqltest.Dialect{}), query.MustCatalog(query.Patterns()))
	return data.NewSeeder(db, access.New(db.Dialect(), access.Recursive), seeds...), rec
}

func TestSeed_RefusesAStateItCannotReadBeforeAnyIO(t *testing.T) {
	s, rec := seeder(t, part{key: "units"})
	if got := s.States(); !slices.Equal(got, []string{"demo"}) {
		t.Errorf("States = %v, want demo alone", got)
	}
	if _, err := s.Seed(t.Context(), "nope"); !errors.Is(err, admin.ErrUnknownState) || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("an unknown state = %v, want ErrUnknownState naming it", err)
	}
	if _, err := s.Seed(t.Context(), "demo"); err == nil || !strings.Contains(err.Error(), `nothing reads "documents"`) {
		t.Errorf("a state with an unread key = %v, want the key named", err)
	}
	if calls := rec.Calls(); len(calls) != 0 {
		t.Errorf("calls = %+v, want none", calls)
	}
}

func TestSeed_AFailedPartRollsTheStateBack(t *testing.T) {
	boom := errors.New("boom")
	s, rec := seeder(t, part{key: "units"}, part{key: "documents", err: boom})
	const seededSubjects = 6
	rec.Queue(sqltest.Response{})
	for range seededSubjects {
		rec.Queue(sqltest.Response{Columns: []string{"count"}, Rows: [][]driver.Value{{int64(0)}}}, sqltest.Response{Affected: 1})
	}

	if _, err := s.Seed(t.Context(), "demo"); !errors.Is(err, boom) || !strings.Contains(err.Error(), "demo documents: ") {
		t.Errorf("error = %v, want the documents' failure, named", err)
	}
	if n := rec.Pending(); n != 0 {
		t.Errorf("%d responses left, want every subject added first", n)
	}
	ops := rec.Ops()
	if ops[0] != sqltest.OpBegin || ops[len(ops)-1] != sqltest.OpRollback || slices.Contains(ops, sqltest.OpCommit) {
		t.Errorf("calls = %v, want one transaction, rolled back", ops)
	}
}

func TestSeedRows_RefusesAnUnknownField(t *testing.T) {
	type row struct {
		Name string `json:"name"`
	}
	rows, err := data.SeedRows[row](json.RawMessage(`[{"name":"Acme"}]`))
	if err != nil || !slices.Equal(rows, []row{{"Acme"}}) {
		t.Errorf("rows = %v, %v", rows, err)
	}
	if _, err := data.SeedRows[row](json.RawMessage(`[{"name":"Acme","code":"a"}]`)); err == nil || !strings.Contains(err.Error(), "code") {
		t.Errorf("error = %v, want the unknown field named", err)
	}
}
