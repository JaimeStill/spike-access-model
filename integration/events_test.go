//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-web-sdk/webtest"

	"github.com/JaimeStill/spike-access-model/events"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

const follow = "warden events: "

func TestWarden_OnlyAServiceWideManagerFollowsTheEvents(t *testing.T) {
	w := openDemo(t)
	for _, caller := range []string{carol, hana, bob} {
		w.as(caller).refused(t, follow+"403 Forbidden: "+mayNotManage, "events", "--limit", "1")
		w.as(caller).refused(t, follow+"403 Forbidden: "+mayNotManage, "events", "--type", "spike.unit.created", "--after", "1:0", "--limit", "1")
	}
}

func TestWarden_AFollowFromACursorTheStreamDoesNotKnowIsRefused(t *testing.T) {
	w := openDemo(t)
	unknown := follow + "400 Bad Request: " + events.ErrUnknownCursor.Error() + ": "
	w.as(ivan).refused(t, unknown+`"1:0" was taken in a stream since recreated`, "events", "--after", "1:0", "--limit", "1")
	w.as(ivan).refused(t, unknown+`"nope" is not <created>:<sequence>`, "events", "--after", "nope", "--limit", "1")
	w.as(ivan).refused(t, unknown+`"01:0" is not <created>:<sequence>`, "events", "--type", "spike.unit.created", "--after", "01:0", "--limit", "1")
}

type followed struct {
	line   string
	cursor string
	ID     string          `json:"id"`
	Source string          `json:"source"`
	Type   string          `json:"type"`
	Sub    string          `json:"subject"`
	Caller string          `json:"caller"`
	Data   json.RawMessage `json:"data"`
}

func parseFollowed(t *testing.T, line string) followed {
	t.Helper()
	cursor, doc, ok := strings.Cut(line, " ")
	e := followed{line: line, cursor: cursor}
	if !ok || json.Unmarshal([]byte(doc), &e) != nil {
		t.Fatalf("line = %q, want a cursor and a CloudEvents document", line)
	}
	if id, err := uuid.Parse(e.ID); err != nil || id[6]>>4 != 7 {
		t.Errorf("line = %q, want an event under a UUIDv7", line)
	}
	return e
}

func (w *terminal) follow(t *testing.T, until func(followed) bool, args ...string) []followed {
	t.Helper()
	var all []followed
	w.service.Follow(t, func(line string) bool {
		e := parseFollowed(t, line)
		all = append(all, e)
		return until(e)
	}, append(args, "--as", ivan)...)
	return all
}

func is(typ, subject string) func(followed) bool {
	return func(e followed) bool { return e.Type == typ && e.Sub == subject }
}

func eventData(fields ...string) string {
	pairs := make([]string, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		value, _ := json.Marshal(fields[i+1])
		if fields[i] == "version" {
			value = []byte(fields[i+1])
		}
		pairs = append(pairs, strconv.Quote(fields[i])+":"+string(value))
	}
	return "{" + strings.Join(pairs, ",") + "}"
}

func assertEvent(t *testing.T, e followed, typ, subject, caller, want string) {
	t.Helper()
	if e.Type != typ || e.Sub != subject || e.Caller != caller || e.Source != "spike" || string(e.Data) != want {
		t.Errorf("event = %s, want %s about %s from spike for %s with %s", e.line, typ, subject, caller, want)
	}
}

func TestEvents_EachDomainCommandEmitsOneEventForItsCaller(t *testing.T) {
	w := openDemo(t)
	const (
		created = "spike.document.created"
		renamed = "spike.document.renamed"
		added   = "spike.document.label.added"
		removed = "spike.document.label.removed"
	)
	u := w.as(carol).create(t, "unit", "--name", "Events", "--parent", northwind)
	marked := w.follow(t, is("spike.unit.created", u), "--type", "spike.unit.created")
	marker := marked[len(marked)-1]
	assertEvent(t, marker, "spike.unit.created", u, carol, `{"id":"`+u+`","parent_id":"`+northwind+`","name":"Events","version":1}`)

	d := w.as(carol).create(t, "document", "--unit", u, "--title", "Plan")
	w.as(bob).refused(t, renameUnknown, "document", "rename", d, "--version", "1", "--title", "Bob's")
	w.as(carol).succeed(t, "document", "rename", d, "--version", "1", "--title", "Renamed")
	w.as(carol).refused(t, renameStale, "document", "rename", d, "--version", "1", "--title", "Stale")
	w.as(bob).refused(t, noSuchUnit, "document", "create", "--unit", u, "--title", "Bob's")
	root := "Root " + uuid.New().String()
	w.as(dave).refused(t, rootRefused, "unit", "create", "--name", root)
	w.as(carol).succeed(t, "document", "label", "add", d, "amer")
	w.as(carol).refused(t, "warden document label add: 409 Conflict: the document already includes the label", "document", "label", "add", d, "amer")
	w.as(bob).refused(t, "warden document label add: 404 Not Found", "document", "label", "add", d, "emea")
	w.as(carol).succeed(t, "document", "label", "remove", d, "amer")
	w.as(carol).refused(t, "warden document label remove: 409 Conflict: the document does not include the label", "document", "label", "remove", d, "amer")
	w.as(carol).succeed(t, "document", "rename", d, "--version", "2", "--title", "Final")

	last := func(e followed) bool { return is(renamed, d)(e) && strings.Contains(string(e.Data), `"version":3`) }
	all := w.follow(t, last, "--after", marker.cursor)
	mine := only(all, func(e followed) bool {
		var row struct {
			UnitID string `json:"unit_id"`
			Name   string `json:"name"`
		}
		_ = json.Unmarshal(e.Data, &row)
		return e.Sub == u || e.Sub == d || row.UnitID == u || row.Name == root
	})
	want := []struct{ typ, data string }{
		{created, eventData("id", d, "unit_id", u, "title", "Plan", "version", "1")},
		{renamed, eventData("id", d, "unit_id", u, "title", "Renamed", "version", "2")},
		{added, eventData("document_id", d, "label", "amer")},
		{removed, eventData("document_id", d, "label", "amer")},
		{renamed, eventData("id", d, "unit_id", u, "title", "Final", "version", "3")},
	}
	if len(mine) != len(want) {
		t.Fatalf("the events about %s and %s = %d, want one for each command that succeeded, %d:\n%s", u, d, len(mine), len(want), lines(mine))
	}
	for i, e := range mine {
		assertEvent(t, e, want[i].typ, d, carol, want[i].data)
	}

	t.Run("a type filter follows only that type", func(t *testing.T) {
		for _, types := range [][]string{{renamed}, {added, removed}} {
			var args []string
			for _, typ := range types {
				args = append(args, "--type", typ)
			}
			until := last
			if types[0] == added {
				until = is(removed, d)
			}
			got := w.follow(t, until, append(args, "--after", marker.cursor)...)
			for _, e := range got {
				if !slices.Contains(types, e.Type) {
					t.Errorf("a follow of %v printed %s", types, e.line)
				}
			}
			ofD := only(got, func(e followed) bool { return e.Sub == d })
			wanted := only(mine, func(e followed) bool { return slices.Contains(types, e.Type) })
			if !slices.Equal(lines(ofD), lines(wanted)) {
				t.Errorf("a follow of %v printed about %s:\n%s\nwant:\n%s", types, d, lines(ofD), lines(wanted))
			}
		}
	})

	t.Run("a resumed follow has no gap and no duplicate", func(t *testing.T) {
		at := slices.IndexFunc(all, is(added, d))
		resumed := w.follow(t, last, "--after", all[at].cursor)
		if !slices.Equal(lines(resumed), lines(all[at+1:])) {
			t.Errorf("the follow after %s =\n%s\nwant the events that followed it:\n%s", all[at].cursor, lines(resumed), lines(all[at+1:]))
		}
	})
}

func TestEvents_OneOfTheLabelChangesAtOnceEmits(t *testing.T) {
	w := openDemo(t)
	d := w.as(carol).create(t, "document", "--unit", northwind, "--title", "Raced")
	path := "/api/documents/" + d + "/labels/amer"
	asCarol := webtest.Header{Name: "Dev-Subject", Value: carol}
	race := func(t *testing.T, method string, conflict string) {
		t.Helper()
		statuses := make([]int, 8)
		details := make([]string, 8)
		t.Run(method, func(t *testing.T) {
			for i := range statuses {
				t.Run(fmt.Sprint(i), func(t *testing.T) {
					t.Parallel()
					r := webtest.NewClient(w.service.URL()).Do(t, method, path, nil, asCarol)
					statuses[i] = r.Status
					if r.Status == http.StatusConflict {
						details[i] = r.Problem(t, http.StatusConflict).Detail
					}
				})
			}
		})
		winner := slices.Index(statuses, http.StatusNoContent)
		for i, status := range statuses {
			if i != winner && (status != http.StatusConflict || details[i] != conflict) {
				t.Errorf("%s statuses = %v, details %q, want one 204 and the rest 409 %q", method, statuses, details, conflict)
				break
			}
		}
	}
	race(t, http.MethodPut, "the document already includes the label")
	race(t, http.MethodDelete, "the document does not include the label")
	w.as(carol).succeed(t, "document", "rename", d, "--version", "1", "--title", "Settled")

	all := w.follow(t, is("spike.document.renamed", d), "--type", "spike.document.label.added", "--type", "spike.document.label.removed", "--type", "spike.document.renamed")
	ofD := only(all, func(e followed) bool { return e.Sub == d })
	if len(ofD) != 3 {
		t.Fatalf("the events about %s =\n%s\nwant one put, one removal, and the rename", d, lines(ofD))
	}
	assertEvent(t, ofD[0], "spike.document.label.added", d, carol, eventData("document_id", d, "label", "amer"))
	assertEvent(t, ofD[1], "spike.document.label.removed", d, carol, eventData("document_id", d, "label", "amer"))
}

func lines(es []followed) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.line
	}
	return out
}

func TestEvents_EachManagementCommandEmitsOneEventForItsCaller(t *testing.T) {
	w := openDemo(t)
	const prefix = "spike.access."
	subject := func(kind string) string {
		t.Helper()
		id, _ := strings.CutPrefix(strings.TrimSuffix(w.as(ivan).succeed(t, "access", "subject", "create", "--kind", kind), "\n"), "created "+kind+" ")
		return id
	}
	h := subject("human")
	marked := w.follow(t, is(prefix+"subject.created", h), "--type", prefix+"subject.created")
	marker := marked[len(marked)-1]
	assertEvent(t, marker, prefix+"subject.created", h, ivan, eventData("id", h, "kind", "human"))

	g := subject("group")
	set, lbl := "set-"+uuid.New().String(), "label-"+uuid.New().String()
	const (
		memberAdd    = "warden access group member add: "
		memberRemove = "warden access group member remove: "
		setCreate    = "warden access label-set create: "
		labelCreate  = "warden access label create: "
		labelAdd     = "warden access subject label add: "
		labelRemove  = "warden access subject label remove: "
		grantAdd     = "warden access grant add: "
		grantRemove  = "warden access grant remove: "
	)
	w.as(bob).refused(t, "warden access subject create: 403 Forbidden: "+mayNotManage, "access", "subject", "create", "--kind", "human")
	w.as(bob).refused(t, memberAdd+"403 Forbidden: "+mayNotManage, "access", "group", "member", "add", g, h)
	w.as(ivan).succeed(t, "access", "group", "member", "add", g, h)
	w.as(ivan).refused(t, memberAdd+"409 Conflict: "+access.ErrMembershipExists.Error(), "access", "group", "member", "add", g, h)
	w.as(ivan).succeed(t, "access", "group", "member", "remove", g, h)
	w.as(ivan).refused(t, memberRemove+"409 Conflict: "+access.ErrMembershipMissing.Error(), "access", "group", "member", "remove", g, h)
	w.as(bob).refused(t, setCreate+"403 Forbidden: "+mayNotManage, "access", "label-set", "create", "--name", set, "--mode", "any")
	w.as(ivan).succeed(t, "access", "label-set", "create", "--name", set, "--mode", "any")
	w.as(ivan).refused(t, setCreate+"409 Conflict: "+access.ErrLabelSetExists.Error(), "access", "label-set", "create", "--name", set, "--mode", "all")
	w.as(ivan).succeed(t, "access", "label", "create", "--name", lbl, "--set", set)
	w.as(ivan).refused(t, labelCreate+"409 Conflict: "+access.ErrLabelExists.Error(), "access", "label", "create", "--name", lbl, "--set", set)
	w.as(bob).refused(t, labelAdd+"403 Forbidden: "+mayNotManage, "access", "subject", "label", "add", h, lbl)
	w.as(ivan).succeed(t, "access", "subject", "label", "add", h, lbl)
	w.as(ivan).refused(t, labelAdd+"409 Conflict: "+access.ErrSubjectLabelExists.Error(), "access", "subject", "label", "add", h, lbl)
	w.as(ivan).succeed(t, "access", "subject", "label", "remove", h, lbl)
	w.as(ivan).refused(t, labelRemove+"409 Conflict: "+access.ErrSubjectLabelMissing.Error(), "access", "subject", "label", "remove", h, lbl)
	w.as(bob).refused(t, grantAdd+"404 Not Found", "access", "grant", "add", h, "reader", "--resource", storage)
	w.as(ivan).succeed(t, "access", "grant", "add", h, "reader", "--resource", storage)
	w.as(ivan).refused(t, grantAdd+"409 Conflict: "+access.ErrGrantExists.Error(), "access", "grant", "add", h, "reader", "--resource", storage)
	w.as(ivan).succeed(t, "access", "grant", "remove", h, "reader", "--resource", storage)
	w.as(ivan).refused(t, grantRemove+"409 Conflict: "+access.ErrGrantMissing.Error(), "access", "grant", "remove", h, "reader", "--resource", storage)

	all := w.follow(t, is(prefix+"grant.removed", h), "--after", marker.cursor)
	mine := only(all, func(e followed) bool { return slices.Contains([]string{h, g, set, lbl}, e.Sub) })
	want := []struct{ typ, subject, data string }{
		{"subject.created", g, eventData("id", g, "kind", "group")},
		{"membership.added", g, eventData("group_id", g, "member_id", h)},
		{"membership.removed", g, eventData("group_id", g, "member_id", h)},
		{"label_set.created", set, eventData("name", set, "mode", "any")},
		{"label.created", lbl, eventData("name", lbl, "set", set)},
		{"held_label.given", h, eventData("subject_id", h, "label", lbl)},
		{"held_label.taken", h, eventData("subject_id", h, "label", lbl)},
		{"grant.added", h, eventData("subject_id", h, "role", "reader", "resource_id", storage)},
		{"grant.removed", h, eventData("subject_id", h, "role", "reader", "resource_id", storage)},
	}
	if len(mine) != len(want) {
		t.Fatalf("the events about %s, %s, %s, and %s = %d, want one for each command that succeeded, %d:\n%s", h, g, set, lbl, len(mine), len(want), lines(mine))
	}
	for i, e := range mine {
		assertEvent(t, e, prefix+want[i].typ, want[i].subject, ivan, want[i].data)
	}
}
