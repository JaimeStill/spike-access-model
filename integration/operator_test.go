//go:build integration

package integration_test

import (
	"testing"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

func startWithOperator(t *testing.T, db *pgtest.Database) *integration.Service {
	t.Helper()
	s := integration.Start(t, integration.Options{Database: db})
	addOperator(t, db, uuid.MustParse(asCaller.Value))
	return s
}

func addOperator(t *testing.T, db *pgtest.Database, id uuid.UUID) {
	t.Helper()
	sess := db.Session()
	store := access.New(sess.Dialect())
	_, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		if err := store.AddSubject(t.Context(), tx, access.Subject{ID: id, Kind: access.Human}); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, store.AddGrant(t.Context(), tx, access.Grant{SubjectID: id, Role: "operator"})
	}, nil)
	if err != nil {
		t.Fatalf("add the operator %s: %v", id, err)
	}
}
