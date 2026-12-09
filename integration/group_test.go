//go:build integration

package integration_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk/webtest"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type membershipChange func(*access.Store, context.Context, *sqlate.Tx, access.Membership) error

func changeMembership(t *testing.T, db *pgtest.Database, change membershipChange, group, member webtest.Header) {
	t.Helper()
	sess := db.Session()
	store := access.New(sess.Dialect(), access.Recursive)
	membership := access.Membership{GroupID: uuid.MustParse(group.Value), MemberID: uuid.MustParse(member.Value)}
	_, err := sess.Transact(t.Context(), func(tx *sqlate.Tx) (struct{}, error) {
		return struct{}{}, change(store, t.Context(), tx, membership)
	}, nil)
	if err != nil {
		t.Fatalf("change the membership %+v: %v", membership, err)
	}
}

func TestGroups_AMemberReadsAndRenamesWhatItsGroupGrants(t *testing.T) {
	o := organize(t)
	group := o.caller(t, access.Group, held{"reader", "sales"}, held{"editor", "forecast"})
	person := o.caller(t, access.Human)
	machine := o.caller(t, access.Machine, held{"reader", "forecast"}, held{"reader", "west"})
	changeMembership(t, o.db, (*access.Store).AddMembership, group, person)
	changeMembership(t, o.db, (*access.Store).AddMembership, group, machine)

	units, documents := []string{"sales", "west"}, []string{"forecast", "leads", "pipeline"}
	o.assertReads(t, person, units, documents)
	o.assertReads(t, machine, units, documents)
	o.assertRenames(t, person, []string{"forecast"})

	changeMembership(t, o.db, (*access.Store).RemoveMembership, group, person)
	o.assertReads(t, person, nil, nil)
	o.assertRenames(t, person, nil)
}
