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

func startWithOperator(t *testing.T, db *pgtest.Database, env ...string) *integration.Service {
	t.Helper()
	s := integration.Start(t, integration.Options{Database: db, Env: env})
	addOperator(t, db, uuid.MustParse(asCaller.Value))
	return s
}

func addOperator(t *testing.T, db *pgtest.Database, id uuid.UUID) {
	t.Helper()
	addSubject(t, db, access.Subject{ID: id, Kind: access.Human}, access.Grant{SubjectID: id, Role: "operator"})
}

func addSubject(t *testing.T, db *pgtest.Database, subject access.Subject, grants ...access.Grant) {
	t.Helper()
	sess := db.Session()
	store := access.New(sess.Dialect(), access.Recursive)
	_, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		if err := store.AddSubject(t.Context(), tx, subject); err != nil {
			return struct{}{}, err
		}
		for _, grant := range grants {
			if err := store.AddGrant(t.Context(), tx, grant); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	}, nil)
	if err != nil {
		t.Fatalf("add the subject %s with %+v: %v", subject.ID, grants, err)
	}
}
