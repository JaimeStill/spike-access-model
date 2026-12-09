//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/standards-lab/go-core/process"
	"github.com/standards-lab/go-core/process/processtest"
	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/integration"
	"github.com/JaimeStill/spike-access-model/sdk/access"
)

type terminal struct {
	db      *pgtest.Database
	service *integration.Service
	caller  func(t *testing.T) string
	callers []string
}

func openTerminal(t *testing.T) *terminal {
	t.Helper()
	db := integration.Database(t)
	return &terminal{db: db, service: integration.Start(t, integration.Options{Database: db}), caller: func(t *testing.T) string {
		t.Helper()
		id := uuid.New()
		addOperator(t, db, id)
		return id.String()
	}}
}

func (w *terminal) run(t *testing.T, args ...string) processtest.Result {
	t.Helper()
	caller := w.caller(t)
	w.callers = append(w.callers, caller)
	return w.service.Warden(t, append(slices.Clone(args), "--as", caller)...)
}

func (w *terminal) succeed(t *testing.T, args ...string) string {
	t.Helper()
	res := w.run(t, args...)
	if res.Code != process.ExitOK || res.Stderr != "" {
		t.Fatalf("warden %q = exit %d, stderr %q, want success\nservice:\n%s", args, res.Code, res.Stderr, w.service.Output())
	}
	return res.Stdout
}

func (w *terminal) create(t *testing.T, kind string, args ...string) string {
	t.Helper()
	line := w.succeed(t, append([]string{kind, "create"}, args...)...)
	id := strings.TrimSuffix(strings.TrimPrefix(line, "created "+kind+" "), " at version 1\n")
	if _, err := uuid.Parse(id); err != nil {
		t.Fatalf("stdout = %q, want the created %s's ID at version 1", line, kind)
	}
	return id
}

func (w *terminal) refused(t *testing.T, reason string, args ...string) {
	t.Helper()
	res := w.run(t, args...)
	if res.Code != process.ExitFailure || res.Stdout != "" || res.Stderr != reason+"\n" {
		t.Errorf("warden %q = %+v, want exit %d with %q on stderr alone", args, res, process.ExitFailure, reason)
	}
}

func printed[T any](t *testing.T, stdout string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(stdout), &v); err != nil {
		t.Fatalf("stdout = %q: %v", stdout, err)
	}
	return v
}

var (
	callerRecord  = regexp.MustCompile(`msg=caller subject=(\S+)`)
	requestRecord = regexp.MustCompile(`msg=request .*url\.path=/api/`)
)

func (w *terminal) assertServiceSawOnlyItsCallers(t *testing.T) {
	t.Helper()
	if code := w.service.Stop(t); code != process.ExitOK {
		t.Errorf("service exit = %d, want %d", code, process.ExitOK)
	}
	log := w.service.Output()
	var logged []string
	for _, match := range callerRecord.FindAllStringSubmatch(log, -1) {
		logged = append(logged, match[1])
	}
	if !slices.Equal(logged, w.callers) {
		t.Errorf("the service logged callers %v, want %v:\n%s", logged, w.callers, log)
	}
	if got := len(requestRecord.FindAllString(log, -1)); got != len(w.callers) {
		t.Errorf("the service logged %d API requests, want %d:\n%s", got, len(w.callers), log)
	}
}

type titled struct {
	ID      string `json:"id"`
	UnitID  string `json:"unit_id"`
	Title   string `json:"title"`
	Version int64  `json:"version"`
}

func assertPages[T any](t *testing.T, w *terminal, want []T, list ...string) {
	t.Helper()
	const size = 2
	last := max(1, (len(want)+size-1)/size)
	for _, by := range []string{"page", "cursor"} {
		var rows []T
		next := ""
		for number := 1; number <= last; number++ {
			args := append(slices.Clone(list), "--size", strconv.Itoa(size))
			switch {
			case by == "page":
				args = append(args, "--page", strconv.Itoa(number))
			case number > 1:
				args = append(args, "--cursor", next)
			}
			p := printed[web.Page[T]](t, w.succeed(t, args...))
			if p.Total == nil || *p.Total != len(want) || p.More != (number < last) || (p.Next != "") != p.More {
				t.Fatalf("warden %q = %+v, want page %d of %d with a total of %d", args, p, number, last, len(want))
			}
			rows = append(rows, p.Items...)
			next = p.Next
		}
		if !reflect.DeepEqual(rows, want) {
			t.Errorf("%q by %s = %+v, want %+v", list, by, rows, want)
		}
	}
}

func TestWarden_DrivesTheService(t *testing.T) {
	w := openTerminal(t)

	acme := w.create(t, "unit", "--name", "acme")
	units := []unit{{ID: acme, Name: "acme", Version: 1}}
	for i := range 4 {
		name := fmt.Sprintf("unit-%d", i)
		id := w.create(t, "unit", "--name", name, "--parent", acme)
		units = append(units, unit{ID: id, ParentID: &acme, Name: name, Version: 1})
	}
	child := units[1].ID

	var documents, inAcme, inChild []titled
	for i := range 7 {
		d := titled{UnitID: acme, Title: fmt.Sprintf("title-%d", i), Version: 1}
		if i%3 == 0 {
			d.UnitID = child
		}
		d.ID = w.create(t, "document", "--unit", d.UnitID, "--title", d.Title)
		if i == 4 {
			d.Title, d.Version = "title-4, renamed", 2
			line := w.succeed(t, "document", "rename", d.ID, "--version", "1", "--title", d.Title)
			if want := "renamed document " + d.ID + ", now at version 2\n"; line != want {
				t.Errorf("stdout = %q, want %q", line, want)
			}
			if got := printed[titled](t, w.succeed(t, "document", "get", d.ID)); got != d {
				t.Errorf("document = %+v, want %+v", got, d)
			}
		}
		documents = append(documents, d)
		if d.UnitID == child {
			inChild = append(inChild, d)
		} else {
			inAcme = append(inAcme, d)
		}
	}

	assertPages(t, w, units, "unit", "list", "--sort", "name")
	assertPages(t, w, documents, "document", "list", "--sort", "title")
	assertPages(t, w, inAcme, "document", "list", "--sort", "title", "--unit", acme)
	assertPages(t, w, inChild, "document", "list", "--sort", "title", "--unit", child)
	w.assertServiceSawOnlyItsCallers(t)
}

func TestWarden_PrintsTheServicesRefusal(t *testing.T) {
	w := openTerminal(t)
	acme := w.create(t, "unit", "--name", "acme")
	sales := w.create(t, "unit", "--name", "sales", "--parent", acme)
	plan := titled{UnitID: sales, Title: "final plan", Version: 2}
	plan.ID = w.create(t, "document", "--unit", sales, "--title", "plan")
	w.succeed(t, "document", "rename", plan.ID, "--version", "1", "--title", plan.Title)

	w.refused(t, "warden document rename: 412 Precondition Failed: the If-Match version is not the current version",
		"document", "rename", plan.ID, "--version", "1", "--title", "stale")
	w.refused(t, "warden unit create: 409 Conflict: a unit with that name already exists under the same parent",
		"unit", "create", "--name", "sales", "--parent", acme)

	assertPages(t, w, []titled{plan}, "document", "list")
	assertPages(t, w, []unit{{ID: acme, Name: "acme", Version: 1}, {ID: sales, ParentID: &acme, Name: "sales", Version: 1}}, "unit", "list", "--sort", "name")
	w.assertServiceSawOnlyItsCallers(t)
}

func TestWarden_SendsNothingWithoutACaller(t *testing.T) {
	w := openTerminal(t)
	for _, args := range [][]string{
		{"unit", "list"},
		{"unit", "create", "--name", "acme"},
	} {
		res := w.service.Warden(t, args...)
		if want := "warden " + args[0] + " " + args[1] + ": as: --as or WARDEN_AS: "; res.Code != process.ExitFailure || res.Stdout != "" || !strings.HasPrefix(res.Stderr, want) {
			t.Errorf("warden %q = %+v, want exit %d with %q on stderr alone", args, res, process.ExitFailure, want)
		}
	}

	if p := printed[web.Page[unit]](t, w.succeed(t, "unit", "list")); p.Total == nil || *p.Total != 0 {
		t.Errorf("units = %+v, want none", p)
	}
	w.assertServiceSawOnlyItsCallers(t)
}

func TestWarden_ActsAsMembersOfNestedGroups(t *testing.T) {
	units := func(ids ...string) []unit {
		return only(demoUnits, func(u unit) bool { return slices.Contains(ids, u.ID) })
	}
	documents := func(ids ...string) []titled {
		return only(demoDocuments, func(d titled) bool { return slices.Contains(ids, d.ID) })
	}
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		for _, tc := range []struct {
			caller    string
			units     []unit
			documents []titled
			read      string
		}{
			{frank, units(engineering, platform, storage, finance), demoDocuments, handbook},
			{grace, units(finance), documents(handbook, budget, payroll), payroll},
			{backupAgent, units(engineering, platform, storage), documents(handbook, roadmap, runbook, backupPlan), backupPlan},
		} {
			w.as(tc.caller)
			assertPages(t, w, tc.units, "unit", "list", "--sort", "id")
			assertPages(t, w, tc.documents, "document", "list", "--sort", "id")
			want := documents(tc.read)[0]
			if got := printed[titled](t, w.succeed(t, "document", "get", tc.read)); got != want {
				t.Errorf("document as %s = %+v, want %+v", tc.caller, got, want)
			}
		}

		renamed := titled{ID: backupPlan, UnitID: storage, Title: "Backup plan, on call", Version: 2}
		line := w.as(frank).succeed(t, "document", "rename", backupPlan, "--version", "1", "--title", renamed.Title)
		if want := "renamed document " + backupPlan + ", now at version 2\n"; line != want {
			t.Errorf("stdout = %q, want %q", line, want)
		}
		if got := printed[titled](t, w.as(backupAgent).succeed(t, "document", "get", backupPlan)); got != renamed {
			t.Errorf("document as the Backup agent = %+v, want %+v", got, renamed)
		}
		w.as(grace).refused(t, documentUnknown, "document", "get", backupPlan)
		w.refused(t, renameUnknown, "document", "rename", backupPlan, "--version", "2", "--title", "Refused")
		w.as(backupAgent).refused(t, renameUnknown, "document", "rename", backupPlan, "--version", "2", "--title", "Refused")
		w.assertServiceSawOnlyItsCallers(t)
	})
}

func TestWarden_HanaChangesPayrollsLabels(t *testing.T) {
	const (
		labelRefused  = "warden document label add: 404 Not Found"
		removeRefused = "warden document label remove: 404 Not Found"
		noSuchLabel   = "warden document label add: 409 Conflict: the label does not exist"
		included      = "warden document label add: 409 Conflict: the document already includes the label"
		notIncluded   = "warden document label remove: 409 Conflict: the document does not include the label"
	)
	payrollDocument := only(demoDocuments, func(d titled) bool { return d.ID == payroll })[0]
	compartment := []label{{"finance", "compartment", "all"}, {"hr", "compartment", "all"}}
	eachForm(t, func(t *testing.T, form access.Form) {
		w := openDemoUnder(t, form)
		assertLabels := func(t *testing.T, want []label) {
			t.Helper()
			if got := printed[[]label](t, w.as(hana).succeed(t, "document", "label", "list", payroll)); !slices.Equal(got, want) {
				t.Errorf("labels of Payroll = %+v, want %+v", got, want)
			}
		}
		change := func(t *testing.T, verb, line, repeated string) {
			t.Helper()
			if got := w.as(hana).succeed(t, "document", "label", verb, payroll, "hr"); got != line {
				t.Errorf("label %s stdout = %q, want %q", verb, got, line)
			}
			w.as(hana).refused(t, repeated, "document", "label", verb, payroll, "hr")
		}

		listed := w.as(hana).succeed(t, "document", "label", "list", payroll)
		if want := "[\n  {\n    \"name\": \"finance\",\n    \"set\": \"compartment\",\n    \"mode\": \"all\"\n  },\n  {\n    \"name\": \"hr\",\n    \"set\": \"compartment\",\n    \"mode\": \"all\"\n  }\n]\n"; listed != want {
			t.Errorf("label list stdout = %q, want %q", listed, want)
		}
		w.as(reporter).refused(t, documentUnknown, "document", "get", payroll)
		w.as(alice).refused(t, labelRefused, "document", "label", "add", payroll, "hr")
		w.as(alice).refused(t, removeRefused, "document", "label", "remove", payroll, "emea")
		w.as(hana).refused(t, noSuchLabel, "document", "label", "add", payroll, "legal")

		change(t, "remove", "removed label \"hr\" from document "+payroll+"\n", notIncluded)
		assertLabels(t, compartment[:1])
		if got := printed[titled](t, w.as(reporter).succeed(t, "document", "get", payroll)); got != payrollDocument {
			t.Errorf("Payroll as the Finance reporter = %+v, want %+v", got, payrollDocument)
		}

		change(t, "add", "added label \"hr\" to document "+payroll+"\n", included)
		assertLabels(t, compartment)
		w.as(reporter).refused(t, documentUnknown, "document", "get", payroll)
		w.assertServiceSawOnlyItsCallers(t)
	})
}
