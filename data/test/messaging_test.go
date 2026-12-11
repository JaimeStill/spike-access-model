package data_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/data"
)

type sink struct {
	events []event.Event
	inTx   bool
	err    error
}

func (s *sink) Write(_ context.Context, tx *sqlate.Tx, es ...event.Event) error {
	s.inTx = tx != nil
	s.events = append(s.events, es...)
	return s.err
}

func TestOnReset_CommitsTheResetEventInATransactionOfItsOwn(t *testing.T) {
	pool, rec := sqltest.Open(t)
	db := sqlate.Wrap(pool, sqltest.Dialect{})
	out := &sink{}
	reset := data.OnReset(db, event.NewRecorder[*sqlate.Tx](out, "spike", event.Options{}))

	if err := reset(t.Context(), "demo"); err != nil {
		t.Fatalf("OnReset: %v", err)
	}
	if want := []sqltest.Op{sqltest.OpBegin, sqltest.OpCommit}; !slices.Equal(rec.Ops(), want) {
		t.Errorf("ops = %v, want %v", rec.Ops(), want)
	}
	if len(out.events) != 1 || !out.inTx {
		t.Fatalf("events = %+v, in a transaction %t, want one in the transaction", out.events, out.inTx)
	}
	e := out.events[0]
	if e.Type != "spike.database.reset" || e.Type != data.StateReset.Type() || e.Subject != "demo" || e.Source != "spike" {
		t.Errorf("event = %+v, want spike.database.reset about demo from spike", e)
	}
	var state string
	if err := json.Unmarshal(e.Data, &state); err != nil || state != "demo" || e.DataContentType != "application/json" {
		t.Errorf("data = %s (%s), want the JSON string \"demo\"", e.Data, e.DataContentType)
	}
	if len(e.Extensions) != 0 {
		t.Errorf("extensions = %v, want none", e.Extensions)
	}
}

func TestOnReset_AFailedWriteRollsBackAndStopsTheReset(t *testing.T) {
	pool, rec := sqltest.Open(t)
	db := sqlate.Wrap(pool, sqltest.Dialect{})
	failed := errors.New("outbox unavailable")
	reset := data.OnReset(db, event.NewRecorder[*sqlate.Tx](&sink{err: failed}, "spike", event.Options{}))

	if err := reset(t.Context(), "demo"); !errors.Is(err, failed) {
		t.Errorf("OnReset = %v, want %v", err, failed)
	}
	if want := []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(rec.Ops(), want) {
		t.Errorf("ops = %v, want %v", rec.Ops(), want)
	}
}
