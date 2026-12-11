package document_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/domain/document"
	"github.com/JaimeStill/spike-access-model/internal/domaintest"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const (
	granteeID        = "00000000-0000-7000-8000-0000000000bb"
	managementEvents = "spike.access"
)

type shareCall struct {
	op                              string
	caller, subject, resource, role string
}

type sharer struct {
	err   error
	calls []shareCall
}

func (s *sharer) Share(_ context.Context, _ *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error {
	s.calls = append(s.calls, shareCall{"share", caller.String(), subject.String(), resource.String(), role})
	return s.err
}

func (s *sharer) Revoke(_ context.Context, _ *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error {
	s.calls = append(s.calls, shareCall{"revoke", caller.String(), subject.String(), resource.String(), role})
	return s.err
}

func target(ids ...string) sqltest.Response {
	r := sqltest.Response{Columns: []string{"id"}}
	for _, id := range ids {
		r.Rows = append(r.Rows, []driver.Value{id})
	}
	return r
}

func sharePath(role string) string {
	return "/documents/" + documentID + "/shares/" + granteeID + "/" + role
}

func TestShares_Answer204AndRaiseTheGrantEvent(t *testing.T) {
	for name, tc := range map[string]struct {
		method, op, event string
	}{
		"share":  {"PUT", "share", "spike.access.grant.added"},
		"revoke": {"DELETE", "revoke", "spike.access.grant.removed"},
	} {
		t.Run(name, func(t *testing.T) {
			s := &sharer{}
			h, db, events := serveSharing(t, s, target(documentID))
			rec := domaintest.Send(h, tc.method, sharePath("editor"), "")
			if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
				t.Errorf("answer = %d %s, want 204 and no body", rec.Code, rec.Body)
			}
			want := []shareCall{{tc.op, domaintest.Caller, granteeID, documentID, "editor"}}
			if !slices.Equal(s.calls, want) {
				t.Errorf("sharer calls = %+v, want %+v", s.calls, want)
			}
			if calls := statements(db); len(calls) != 1 || !slices.Equal(calls[0].Args, []any{documentID, domaintest.Caller, document.ShareCapability}) {
				t.Errorf("calls = %+v, want the document check alone, bound to the ID, the caller, and %s", calls, document.ShareCapability)
			}
			if ops := db.Ops(); ops[0] != sqltest.OpBegin || ops[len(ops)-1] != sqltest.OpCommit {
				t.Errorf("calls = %v, want one transaction, committed", ops)
			}
			written, inTx := events.Written()
			if len(written) != 1 || !inTx {
				t.Fatalf("events = %+v, in a transaction %t, want one in the transaction", written, inTx)
			}
			e := written[0]
			if e.Type != tc.event || e.Subject != granteeID {
				t.Errorf("event = %+v, want %s about %s", e, tc.event, granteeID)
			}
			data := `{"subject_id":"` + granteeID + `","role":"editor","resource_id":"` + documentID + `"}`
			if string(e.Data) != data {
				t.Errorf("data = %s, want %s", e.Data, data)
			}
			if !maps.Equal(e.Extensions, map[string]string{caller.Extension: domaintest.Caller}) {
				t.Errorf("extensions = %v, want the caller alone", e.Extensions)
			}
		})
	}
}

func TestShares_MapTheirRefusals(t *testing.T) {
	unreachable := sqltest.Response{Err: fmt.Errorf("%w: %s", sqlate.ErrConnectionFailed, domaintest.EngineText)}
	for name, tc := range map[string]struct {
		target     sqltest.Response
		err        error
		status     int
		detail     string
		reachShare bool
	}{
		"no document":            {target(), nil, http.StatusNotFound, "", false},
		"a caller who may not":   {target(documentID), access.ErrRefused, http.StatusNotFound, "", true},
		"a role outside the set": {target(documentID), access.ErrRoleRefused, http.StatusForbidden, access.ErrRoleRefused.Error(), true},
		"an unknown subject":     {target(documentID), fmt.Errorf("%w: %s", access.ErrSubjectMissing, domaintest.Constraint), http.StatusConflict, access.ErrSubjectMissing.Error(), true},
		"an existing grant":      {target(documentID), access.ErrGrantExists, http.StatusConflict, access.ErrGrantExists.Error(), true},
		"an absent grant":        {target(documentID), access.ErrGrantMissing, http.StatusConflict, access.ErrGrantMissing.Error(), true},
		"another failure":        {target(documentID), errors.New(domaintest.EngineText), http.StatusInternalServerError, "", true},
		"unreachable":            {unreachable, nil, http.StatusServiceUnavailable, "", false},
	} {
		for _, method := range []string{"PUT", "DELETE"} {
			t.Run(name+": "+method, func(t *testing.T) {
				s := &sharer{err: tc.err}
				h, db, events := serveSharing(t, s, tc.target)
				rec := domaintest.Send(h, method, sharePath("reader"), "")
				if problem := domaintest.Decode[web.Problem](t, rec, tc.status); problem.Detail != tc.detail {
					t.Errorf("detail = %q, want %q", problem.Detail, tc.detail)
				}
				if reached := len(s.calls) > 0; reached != tc.reachShare {
					t.Errorf("sharer calls = %+v, want the sharer reached: %t", s.calls, tc.reachShare)
				}
				assertNoEvent(t, events, db)
				for _, leak := range []string{domaintest.EngineText, domaintest.Constraint} {
					if strings.Contains(rec.Body.String(), leak) {
						t.Errorf("body = %s, want nothing of the engine's %q", rec.Body, leak)
					}
				}
			})
		}
	}
}
