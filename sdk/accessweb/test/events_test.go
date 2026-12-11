package accessweb_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/sqltest"

	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

const (
	prefix = "spike.access"
	source = "spike"
)

type sink struct {
	written []event.Event
	inTx    bool
	err     error
}

func (s *sink) Write(_ context.Context, tx *sqlate.Tx, es ...event.Event) error {
	if s.err != nil {
		return s.err
	}
	s.inTx = tx != nil
	s.written = append(s.written, es...)
	return nil
}

func (s *sink) recorder() *accessweb.Recorder {
	return event.NewRecorder[*sqlate.Tx](s, source, event.Options{})
}

type emitting struct {
	name, method, path, body string
	status                   int
	typ, subject, data       string
}

func commands() []emitting {
	label := "/api/subjects/" + subjectID.String() + "/labels/apollo"
	return []emitting{
		{"subject create", "POST", "/api/subjects", `{"kind":"group"}`, http.StatusCreated, ".subject.created", created.ID.String(), `{"id":"` + created.ID.String() + `","kind":"group"}`},
		{"membership add", "PUT", joining, "", http.StatusNoContent, ".membership.added", groupID.String(), `{"group_id":"` + groupID.String() + `","member_id":"` + memberID.String() + `"}`},
		{"membership remove", "DELETE", joining, "", http.StatusNoContent, ".membership.removed", groupID.String(), `{"group_id":"` + groupID.String() + `","member_id":"` + memberID.String() + `"}`},
		{"held label give", "PUT", label, "", http.StatusNoContent, ".held_label.given", subjectID.String(), `{"subject_id":"` + subjectID.String() + `","label":"apollo"}`},
		{"held label take", "DELETE", label, "", http.StatusNoContent, ".held_label.taken", subjectID.String(), `{"subject_id":"` + subjectID.String() + `","label":"apollo"}`},
		{"service-wide grant add", "PUT", granting, "", http.StatusNoContent, ".grant.added", subjectID.String(), `{"subject_id":"` + subjectID.String() + `","role":"reader","resource_id":null}`},
		{"grant remove", "DELETE", onResource, "", http.StatusNoContent, ".grant.removed", subjectID.String(), `{"subject_id":"` + subjectID.String() + `","role":"reader","resource_id":"` + resourceID.String() + `"}`},
		{"label set create", "POST", "/api/label-sets", `{"name":"project","mode":"any"}`, http.StatusCreated, ".label_set.created", "project", `{"name":"project","mode":"any"}`},
		{"label create", "POST", "/api/labels", `{"name":"apollo","set":"project"}`, http.StatusCreated, ".label.created", "apollo", `{"name":"apollo","set":"project"}`},
	}
}

func TestEvents_EachCommandCommitsOneEventInItsTransaction(t *testing.T) {
	for _, c := range commands() {
		t.Run(c.name, func(t *testing.T) {
			events := &sink{}
			s := serveEmitting(t, &fake{}, fromHeader, events.recorder())
			if rec := s.do(c.method, c.path, c.body); rec.Code != c.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, c.status, rec.Body)
			}
			if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpCommit}; !slices.Equal(got, want) {
				t.Errorf("database calls = %v, want %v", got, want)
			}
			if len(events.written) != 1 || !events.inTx {
				t.Fatalf("written = %+v in a transaction %t, want one event in the command's", events.written, events.inTx)
			}
			e := events.written[0]
			if e.Type != prefix+c.typ || e.Subject != c.subject || e.Source != source || string(e.Data) != c.data {
				t.Errorf("event = %s about %q from %s with %s, want %s about %q from %s with %s", e.Type, e.Subject, e.Source, e.Data, prefix+c.typ, c.subject, source, c.data)
			}
			if want := map[string]string{"caller": callerID.String()}; !maps.Equal(e.Extensions, want) {
				t.Errorf("extensions = %v, want %v", e.Extensions, want)
			}
		})
	}
}

func TestEvents_ARefusedOrConflictingCommandEmitsNothing(t *testing.T) {
	for _, c := range commands() {
		for _, err := range []error{access.ErrRefused, access.ErrNameRefused, access.ErrSubjectMissing, errors.New("the engine broke")} {
			t.Run(c.name+" "+err.Error(), func(t *testing.T) {
				events := &sink{}
				s := serveEmitting(t, &fake{err: err}, fromHeader, events.recorder())
				if rec := s.do(c.method, c.path, c.body); rec.Code < http.StatusBadRequest {
					t.Fatalf("status = %d, want an error: %s", rec.Code, rec.Body)
				}
				if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(got, want) {
					t.Errorf("database calls = %v, want %v", got, want)
				}
				if len(events.written) != 0 {
					t.Errorf("written = %+v, want nothing", events.written)
				}
			})
		}
	}
}

func TestEvents_AnEventTheSinkCantWriteRollsTheCommandBack(t *testing.T) {
	for _, c := range commands() {
		t.Run(c.name, func(t *testing.T) {
			events := &sink{err: errors.New("the outbox broke")}
			s := serveEmitting(t, &fake{}, fromHeader, events.recorder())
			if rec := s.do(c.method, c.path, c.body); rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500: %s", rec.Code, rec.Body)
			}
			if got, want := s.ops(), []sqltest.Op{sqltest.OpBegin, sqltest.OpRollback}; !slices.Equal(got, want) {
				t.Errorf("database calls = %v, want %v", got, want)
			}
		})
	}
}

func TestEvents_WithoutARecorderTheRoutesAnswerAsWithOne(t *testing.T) {
	for _, c := range commands() {
		t.Run(c.name, func(t *testing.T) {
			bare := serve(t, &fake{}, fromHeader)
			emitted := serveEmitting(t, &fake{}, fromHeader, (&sink{}).recorder())
			without, with := bare.do(c.method, c.path, c.body), emitted.do(c.method, c.path, c.body)
			if without.Code != with.Code || without.Body.String() != with.Body.String() {
				t.Errorf("without a recorder: %d %s, with one: %d %s", without.Code, without.Body, with.Code, with.Body)
			}
			if !slices.Equal(bare.ops(), emitted.ops()) {
				t.Errorf("database calls without a recorder = %v, with one %v", bare.ops(), emitted.ops())
			}
		})
	}
}

func TestRoutes_GroupsNeedsAPrefixThatIsAnEventTypeWithARecorder(t *testing.T) {
	pool, _ := sqltest.Open(t)
	whole := accessweb.Routes{
		Manager:  &fake{},
		Database: sqlate.Wrap(pool, sqltest.Dialect{}),
		Caller:   fromHeader,
		Limits:   web.Limits{DefaultSize: 1, MaxSize: 1},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Recorder: (&sink{}).recorder(),
	}
	for _, bad := range []string{"", "spike..access", "spike.*", "spike access", "spike.access."} {
		t.Run(bad, func(t *testing.T) {
			r := whole
			r.Prefix = bad
			defer func() {
				if got, want := fmt.Sprint(recover()), "accessweb: Routes.Groups requires a Prefix that is an event type"; got != want {
					t.Errorf("panic = %q, want %q", got, want)
				}
			}()
			r.Groups()
		})
	}
	r := whole
	r.Recorder, r.Prefix = nil, ""
	if got := len(r.Groups()); got != 4 {
		t.Errorf("groups without a recorder or a prefix = %d, want 4", got)
	}
}
