package app_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/process"
)

const (
	callerID = "0198c5a0-0000-7000-8000-000000000001"
	unitID   = "0198c5a0-0000-7000-8000-000000000002"
	otherID  = "0198c5a0-0000-7000-8000-000000000003"
)

const identity = `{"id":"` + otherID + `","version":2}`

type service struct {
	url      string
	requests []request
}

type request struct {
	method, path, contentType, body string
	callers, ifMatch                []string
	query                           url.Values
}

func serve(t *testing.T, status int, contentType, reply string) *service {
	t.Helper()
	s := &service{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.requests = append(s.requests, request{
			method:      r.Method,
			path:        r.URL.EscapedPath(),
			contentType: r.Header.Get("Content-Type"),
			body:        string(body),
			callers:     r.Header.Values("Dev-Subject"),
			ifMatch:     r.Header.Values("If-Match"),
			query:       r.URL.Query(),
		})
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

func (s *service) only(t *testing.T) request {
	t.Helper()
	if len(s.requests) != 1 {
		t.Fatalf("the service received %d requests, want 1: %+v", len(s.requests), s.requests)
	}
	return s.requests[0]
}

type result struct {
	code           int
	stdout, stderr string
	built          []string
}

func run(t *testing.T, args ...string) result {
	t.Helper()
	a, stdout, stderr, built := newApp(t)
	code := a.Run(t.Context(), args)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String(), built: *built}
}

func runAs(t *testing.T, s *service, args ...string) result {
	t.Helper()
	t.Setenv("WARDEN_BASE", s.url)
	t.Setenv("WARDEN_AS", callerID)
	return run(t, args...)
}

func TestAPI_OneCommandPerRoute(t *testing.T) {
	for name, tc := range map[string]struct {
		args         []string
		status       int
		reply        string
		method, path string
		body         string
		query        string
		ifMatch      []string
		stdout       string
	}{
		"unit list": {
			args: []string{"unit", "list"}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/units", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"unit get": {
			args: []string{"unit", "get", unitID}, status: 200, reply: `{"name":"R&D"}`,
			method: "GET", path: "/api/units/" + unitID, stdout: "{\n  \"name\": \"R&D\"\n}\n",
		},
		"unit create at the root": {
			args: []string{"unit", "create", "--name", "Acme"}, status: 201, reply: identity,
			method: "POST", path: "/api/units", body: `{"parent_id":null,"name":"Acme"}`,
			stdout: "created unit " + otherID + " at version 2\n",
		},
		"unit create under a parent": {
			args: []string{"unit", "create", "--name", "Acme", "--parent", unitID}, status: 201, reply: identity,
			method: "POST", path: "/api/units", body: `{"parent_id":"` + unitID + `","name":"Acme"}`,
			stdout: "created unit " + otherID + " at version 2\n",
		},
		"document list": {
			args: []string{"document", "list"}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/documents", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"document get": {
			args: []string{"document", "get", strings.ToUpper(otherID)}, status: 200, reply: `{"title":"Plan"}`,
			method: "GET", path: "/api/documents/" + otherID, stdout: "{\n  \"title\": \"Plan\"\n}\n",
		},
		"document create": {
			args: []string{"document", "create", "--unit", unitID, "--title", "Plan"}, status: 201, reply: identity,
			method: "POST", path: "/api/documents", body: `{"unit_id":"` + unitID + `","title":"Plan"}`,
			stdout: "created document " + otherID + " at version 2\n",
		},
		"document rename": {
			args: []string{"document", "rename", otherID, "--version", "1", "--title", "Final"}, status: 200, reply: identity,
			method: "PUT", path: "/api/documents/" + otherID, body: `{"title":"Final"}`, ifMatch: []string{`"1"`},
			stdout: "renamed document " + otherID + ", now at version 2\n",
		},
		"document label list": {
			args: []string{"document", "label", "list", otherID}, status: 200, reply: `[{"name":"hr","set":"compartment","mode":"all"}]`,
			method: "GET", path: "/api/documents/" + otherID + "/labels",
			stdout: "[\n  {\n    \"name\": \"hr\",\n    \"set\": \"compartment\",\n    \"mode\": \"all\"\n  }\n]\n",
		},
		"document label add": {
			args: []string{"document", "label", "add", otherID, "hr"}, status: 204,
			method: "PUT", path: "/api/documents/" + otherID + "/labels/hr",
			stdout: "added label \"hr\" to document " + otherID + "\n",
		},
		"document label remove": {
			args: []string{"document", "label", "remove", otherID, "hr"}, status: 204,
			method: "DELETE", path: "/api/documents/" + otherID + "/labels/hr",
			stdout: "removed label \"hr\" from document " + otherID + "\n",
		},
		"document label add, a label that needs escaping": {
			args: []string{"document", "label", "add", otherID, "r&d/east %"}, status: 204,
			method: "PUT", path: "/api/documents/" + otherID + "/labels/r&d%2Feast%20%25",
			stdout: "added label \"r&d/east %\" to document " + otherID + "\n",
		},
		"document share add": {
			args: []string{"document", "share", "add", strings.ToUpper(otherID), strings.ToUpper(unitID), "reader"}, status: 204,
			method: "PUT", path: "/api/documents/" + otherID + "/shares/" + unitID + "/reader",
			stdout: "shared document " + otherID + " with " + unitID + " as \"reader\"\n",
		},
		"document share remove, a role that needs escaping": {
			args: []string{"document", "share", "remove", otherID, unitID, "r&d/lead %"}, status: 204,
			method: "DELETE", path: "/api/documents/" + otherID + "/shares/" + unitID + "/r&d%2Flead%20%25",
			stdout: "revoked \"r&d/lead %\" on document " + otherID + " from " + unitID + "\n",
		},
		"access subject create": {
			args: []string{"access", "subject", "create", "--kind", "machine"}, status: 201, reply: `{"id":"` + otherID + `","kind":"machine"}`,
			method: "POST", path: "/api/subjects", body: `{"kind":"machine"}`,
			stdout: "created machine " + otherID + "\n",
		},
		"access subject list": {
			args: []string{"access", "subject", "list"}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/subjects", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"access group create": {
			args: []string{"access", "group", "create"}, status: 201, reply: `{"id":"` + otherID + `","kind":"group"}`,
			method: "POST", path: "/api/subjects", body: `{"kind":"group"}`,
			stdout: "created group " + otherID + "\n",
		},
		"access group member list": {
			args: []string{"access", "group", "member", "list", strings.ToUpper(unitID)}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/subjects/" + unitID + "/members", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"access group member add": {
			args: []string{"access", "group", "member", "add", unitID, otherID}, status: 204,
			method: "PUT", path: "/api/subjects/" + unitID + "/members/" + otherID,
			stdout: "added " + otherID + " to group " + unitID + "\n",
		},
		"access group member remove": {
			args: []string{"access", "group", "member", "remove", unitID, otherID}, status: 204,
			method: "DELETE", path: "/api/subjects/" + unitID + "/members/" + otherID,
			stdout: "removed " + otherID + " from group " + unitID + "\n",
		},
		"access grant add service-wide": {
			args: []string{"access", "grant", "add", strings.ToUpper(otherID), "administrator"}, status: 204,
			method: "PUT", path: "/api/grants/" + otherID + "/administrator",
			stdout: "granted \"administrator\" to " + otherID + " service-wide\n",
		},
		"access grant add on a resource": {
			args: []string{"access", "grant", "add", otherID, "reader", "--resource", strings.ToUpper(unitID)}, status: 204,
			method: "PUT", path: "/api/grants/" + otherID + "/reader", query: "resource=" + unitID,
			stdout: "granted \"reader\" to " + otherID + " on " + unitID + "\n",
		},
		"access grant remove service-wide": {
			args: []string{"access", "grant", "remove", otherID, "operator"}, status: 204,
			method: "DELETE", path: "/api/grants/" + otherID + "/operator",
			stdout: "revoked \"operator\" from " + otherID + " service-wide\n",
		},
		"access grant remove on a resource, a role that needs escaping": {
			args: []string{"access", "grant", "remove", otherID, "r&d/lead %", "--resource", unitID}, status: 204,
			method: "DELETE", path: "/api/grants/" + otherID + "/r&d%2Flead%20%25", query: "resource=" + unitID,
			stdout: "revoked \"r&d/lead %\" from " + otherID + " on " + unitID + "\n",
		},
		"access grant list": {
			args: []string{"access", "grant", "list"}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/grants", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"access label-set create": {
			args: []string{"access", "label-set", "create", "--name", "clearance", "--mode", "all"}, status: 201, reply: `{"name":"clearance","mode":"all"}`,
			method: "POST", path: "/api/label-sets", body: `{"name":"clearance","mode":"all"}`,
			stdout: "created label set \"clearance\", marked all\n",
		},
		"access label-set list": {
			args: []string{"access", "label-set", "list"}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/label-sets", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"access label create": {
			args: []string{"access", "label", "create", "--name", "r&d/east %", "--set", "region"}, status: 201, reply: `{"name":"r&d/east %","set":"region"}`,
			method: "POST", path: "/api/labels", body: `{"name":"r\u0026d/east %","set":"region"}`,
			stdout: "created label \"r&d/east %\" in set \"region\"\n",
		},
		"access label list": {
			args: []string{"access", "label", "list"}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/labels", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"access subject label list": {
			args: []string{"access", "subject", "label", "list", strings.ToUpper(otherID)}, status: 200, reply: `{"items":[],"total":0}`,
			method: "GET", path: "/api/subjects/" + otherID + "/labels", stdout: "{\n  \"items\": [],\n  \"total\": 0\n}\n",
		},
		"access subject label add": {
			args: []string{"access", "subject", "label", "add", otherID, "hr"}, status: 204,
			method: "PUT", path: "/api/subjects/" + otherID + "/labels/hr",
			stdout: "added label \"hr\" to subject " + otherID + "\n",
		},
		"access subject label remove, a label that needs escaping": {
			args: []string{"access", "subject", "label", "remove", otherID, "r&d/east %"}, status: 204,
			method: "DELETE", path: "/api/subjects/" + otherID + "/labels/r&d%2Feast%20%25",
			stdout: "removed label \"r&d/east %\" from subject " + otherID + "\n",
		},
		"document label remove, a label of dots": {
			args: []string{"document", "label", "remove", otherID, "..."}, status: 204,
			method: "DELETE", path: "/api/documents/" + otherID + "/labels/...",
			stdout: "removed label \"...\" from document " + otherID + "\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, tc.status, "application/json", tc.reply)

			r := runAs(t, s, tc.args...)

			if r.code != process.ExitOK || r.stdout != tc.stdout || r.stderr != "" {
				t.Errorf("result = %+v, want code 0 and stdout %q", r, tc.stdout)
			}
			got := s.only(t)
			if got.method != tc.method || got.path != tc.path || got.body != tc.body || got.query.Encode() != tc.query {
				t.Errorf("request = %+v, want %s %s?%s with body %s", got, tc.method, tc.path, tc.query, tc.body)
			}
			if !slices.Equal(got.ifMatch, tc.ifMatch) {
				t.Errorf("If-Match = %q, want %q", got.ifMatch, tc.ifMatch)
			}
			if !slices.Equal(got.callers, []string{callerID}) {
				t.Errorf("Dev-Subject = %q, want %q", got.callers, callerID)
			}
			if tc.body != "" && got.contentType != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", got.contentType)
			}
		})
	}
}

func TestAPI_ListsSendTheReadFlags(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"by number":        {[]string{"--page", "3", "--size", "2"}, "page=3&size=2"},
		"by cursor":        {[]string{"--cursor", "a+b/c=", "--size", "2"}, "cursor=a%2Bb%2Fc%3D&size=2"},
		"a sort":           {[]string{"--sort", "-created_at,version"}, "sort=-created_at,version"},
		"a filter":         {[]string{"--filter", "version=1"}, "version=1"},
		"an operator":      {[]string{"--filter", "name[like]=%a=b%"}, "name[like]=%25a%3Db%25"},
		"a valueless one":  {[]string{"--filter", "parent_id[null]"}, "parent_id[null]="},
		"repeated filters": {[]string{"--filter", "version=1", "--filter", "version=2"}, "version=1&version=2"},
	} {
		for _, domain := range []string{"unit", "document"} {
			t.Run(domain+" "+name, func(t *testing.T) {
				expectQuery(t, append([]string{domain, "list"}, tc.args...), tc.want)
			})
		}
	}
	t.Run("one unit's documents", func(t *testing.T) {
		expectQuery(t, []string{"document", "list", "--unit", unitID, "--page", "2"}, "page=2&unit_id="+unitID)
	})
	t.Run("two units' documents", func(t *testing.T) {
		expectQuery(t, []string{"document", "list", "--unit", unitID, "--unit", otherID}, "unit_id="+unitID+"&unit_id="+otherID)
	})
	t.Run("one kind of subject", func(t *testing.T) {
		expectQuery(t, []string{"access", "subject", "list", "--kind", "human", "--size", "2"}, "kind=human&size=2")
	})
	t.Run("two kinds of subject", func(t *testing.T) {
		expectQuery(t, []string{"access", "subject", "list", "--kind", "human", "--kind", "machine"}, "kind=human&kind=machine")
	})
	t.Run("a group's members", func(t *testing.T) {
		expectQuery(t, []string{"access", "group", "member", "list", unitID, "--cursor", "abc", "--filter", "kind=human"}, "cursor=abc&kind=human")
	})
	t.Run("grants", func(t *testing.T) {
		expectQuery(t, []string{"access", "grant", "list", "--filter", "resource_id[null]", "--filter", "role=reader", "--sort", "subject_id", "--size", "5"}, "resource_id[null]=&role=reader&size=5&sort=subject_id")
	})
	t.Run("label sets", func(t *testing.T) {
		expectQuery(t, []string{"access", "label-set", "list", "--filter", "mode=any", "--sort", "name"}, "mode=any&sort=name")
	})
	t.Run("one set's labels", func(t *testing.T) {
		expectQuery(t, []string{"access", "label", "list", "--set", "region", "--size", "2"}, "set=region&size=2")
	})
	t.Run("two sets' labels", func(t *testing.T) {
		expectQuery(t, []string{"access", "label", "list", "--set", "region", "--set", "clearance"}, "set=region&set=clearance")
	})
	t.Run("a subject's labels", func(t *testing.T) {
		expectQuery(t, []string{"access", "subject", "label", "list", otherID, "--cursor", "abc", "--filter", "set=region"}, "cursor=abc&set=region")
	})
	t.Run("groups", func(t *testing.T) {
		expectQuery(t, []string{"access", "group", "list", "--sort", "-id", "--page", "2"}, "kind=group&page=2&sort=-id")
	})
}

func expectQuery(t *testing.T, args []string, want string) {
	t.Helper()
	s := serve(t, http.StatusOK, "application/json", `{}`)
	if r := runAs(t, s, args...); r.code != process.ExitOK {
		t.Fatalf("result = %+v, want code 0", r)
	}
	wanted, err := url.ParseQuery(want)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.only(t).query; got.Encode() != wanted.Encode() {
		t.Errorf("query = %v, want %v", got, wanted)
	}
}

func TestAPI_ListsShowTheTotalAndTheNextPage(t *testing.T) {
	s := serve(t, http.StatusOK, "application/json", `{"items":[{"version":9007199254740993}],"page":1,"size":1,"total":7,"more":true,"next":"token"}`+"\n")
	want := `{
  "items": [
    {
      "version": 9007199254740993
    }
  ],
  "page": 1,
  "size": 1,
  "total": 7,
  "more": true,
  "next": "token"
}
`
	for _, domain := range []string{"unit", "document"} {
		if r := runAs(t, s, domain, "list"); r.code != process.ExitOK || r.stdout != want {
			t.Errorf("%s list = %+v, want stdout %s", domain, r, want)
		}
	}
}

func TestAPI_RefusedInputIsAUsageErrorAndSendsNothing(t *testing.T) {
	long := strings.Repeat("a", 201)
	for _, tc := range []struct {
		want string
		args []string
	}{
		{`<id>: "nope" is not a UUID`, []string{"unit", "get", "nope"}},
		{`<id>: "nope" is not a UUID`, []string{"document", "get", "nope"}},
		{`<id>: "nope" is not a UUID`, []string{"document", "rename", "nope", "--version", "1", "--title", "Plan"}},
		{"required flag", []string{"unit", "create"}},
		{"--name must not be blank", []string{"unit", "create", "--name", " "}},
		{"--name must be at most 200 characters", []string{"unit", "create", "--name", long}},
		{"--name must hold no control character", []string{"unit", "create", "--name", "a\tb"}},
		{"--name must be UTF-8", []string{"unit", "create", "--name", "a\xff"}},
		{`--parent: "" is not a UUID`, []string{"unit", "create", "--name", "Acme", "--parent", ""}},
		{"--unit", []string{"document", "create", "--title", "Plan"}},
		{`--unit: "nope" is not a UUID`, []string{"document", "create", "--unit", "nope", "--title", "Plan"}},
		{"--title must not be blank", []string{"document", "create", "--unit", unitID, "--title", ""}},
		{"--version", []string{"document", "rename", otherID, "--title", "Plan"}},
		{`<id>: "nope" is not a UUID`, []string{"document", "label", "list", "nope"}},
		{`<id>: "nope" is not a UUID`, []string{"document", "label", "add", "nope", "hr"}},
		{`<id>: "nope" is not a UUID`, []string{"document", "label", "remove", "nope", "hr"}},
		{"2 arguments", []string{"document", "label", "add", otherID}},
		{"<label> must not be empty", []string{"document", "label", "add", otherID, ""}},
		{`<label> must not be "."`, []string{"document", "label", "remove", otherID, "."}},
		{`<label> must not be ".."`, []string{"document", "label", "add", otherID, ".."}},
		{"<label> must be UTF-8 and hold no NUL character", []string{"document", "label", "add", otherID, "a\xff"}},
		{`<id>: "nope" is not a UUID`, []string{"document", "share", "add", "nope", otherID, "reader"}},
		{`<subject>: "nope" is not a UUID`, []string{"document", "share", "remove", otherID, "nope", "reader"}},
		{"<role> must not be empty", []string{"document", "share", "add", otherID, unitID, ""}},
		{`<role> must not be ".."`, []string{"document", "share", "remove", otherID, unitID, ".."}},
		{"3 arguments", []string{"document", "share", "add", otherID, unitID}},
		{"--title must be at most 200 characters", []string{"document", "rename", otherID, "--version", "1", "--title", long}},
		{`--unit: "nope" is not a UUID`, []string{"document", "list", "--unit", "nope"}},
		{"--page, --cursor cannot be used together", []string{"unit", "list", "--page", "1", "--cursor", "token"}},
		{"--page must be at least 1", []string{"unit", "list", "--page", "0"}},
		{"--size must be at least 1", []string{"unit", "list", "--size", "0"}},
		{"--cursor must not be empty", []string{"unit", "list", "--cursor", ""}},
		{`--sort "name,-" has an empty field`, []string{"unit", "list", "--sort", "name,-"}},
		{`--filter "name" must be`, []string{"unit", "list", "--filter", "name"}},
		{`--filter "=a" must be`, []string{"unit", "list", "--filter", "=a"}},
		{`--filter "page=2" names no field; use --page`, []string{"unit", "list", "--filter", "page=2"}},
		{"required flag", []string{"access", "subject", "create"}},
		{`--kind "person" is not human, machine, or group`, []string{"access", "subject", "create", "--kind", "person"}},
		{`--kind "" is not human, machine, or group`, []string{"access", "subject", "create", "--kind", ""}},
		{`--kind "robot" is not human, machine, or group`, []string{"access", "subject", "list", "--kind", "robot"}},
		{"group list lists groups alone", []string{"access", "group", "list", "--filter", "kind=human"}},
		{"unknown command", []string{"access", "subject", "delete"}},
		{`<group>: "nope" is not a UUID`, []string{"access", "group", "member", "add", "nope", otherID}},
		{`<member>: "nope" is not a UUID`, []string{"access", "group", "member", "remove", unitID, "nope"}},
		{`<group>: "nope" is not a UUID`, []string{"access", "group", "member", "list", "nope"}},
		{"2 arguments", []string{"access", "group", "member", "add", unitID}},
		{"1 argument", []string{"access", "group", "member", "list"}},
		{"--page must be at least 1", []string{"access", "group", "member", "list", unitID, "--page", "0"}},
		{`<subject>: "nope" is not a UUID`, []string{"access", "grant", "add", "nope", "reader"}},
		{`<subject>: "nope" is not a UUID`, []string{"access", "grant", "remove", "nope", "reader"}},
		{"<role> must not be empty", []string{"access", "grant", "add", otherID, ""}},
		{`<role> must not be ".."`, []string{"access", "grant", "remove", otherID, ".."}},
		{`--resource: "nope" is not a UUID`, []string{"access", "grant", "add", otherID, "reader", "--resource", "nope"}},
		{`--resource: "" is not a UUID`, []string{"access", "grant", "remove", otherID, "reader", "--resource", ""}},
		{"2 arguments", []string{"access", "grant", "add", otherID}},
		{"--size must be at least 1", []string{"access", "grant", "list", "--size", "0"}},
		{"unknown command", []string{"access", "grant", "show"}},
		{"required flag", []string{"access", "label-set", "create", "--name", "clearance"}},
		{`--mode "some" is not all or any`, []string{"access", "label-set", "create", "--name", "clearance", "--mode", "some"}},
		{"--name must not be blank", []string{"access", "label-set", "create", "--name", " ", "--mode", "all"}},
		{"--name must be at most 200 characters", []string{"access", "label-set", "create", "--name", long, "--mode", "any"}},
		{`--name must not be ".."`, []string{"access", "label-set", "create", "--name", "..", "--mode", "any"}},
		{"required flag", []string{"access", "label", "create", "--name", "hr"}},
		{"--name must hold no control character", []string{"access", "label", "create", "--name", "h\tr", "--set", "clearance"}},
		{`--name must not be "."`, []string{"access", "label", "create", "--name", ".", "--set", "clearance"}},
		{"--set must be UTF-8", []string{"access", "label", "create", "--name", "hr", "--set", "a\xff"}},
		{"--size must be at least 1", []string{"access", "label", "list", "--size", "0"}},
		{"--page must be at least 1", []string{"access", "label-set", "list", "--page", "0"}},
		{`<subject>: "nope" is not a UUID`, []string{"access", "subject", "label", "list", "nope"}},
		{`<subject>: "nope" is not a UUID`, []string{"access", "subject", "label", "add", "nope", "hr"}},
		{"<label> must not be empty", []string{"access", "subject", "label", "add", otherID, ""}},
		{`<label> must not be ".."`, []string{"access", "subject", "label", "remove", otherID, ".."}},
		{"2 arguments", []string{"access", "subject", "label", "remove", otherID}},
		{`--type: type "spike.a b" must not contain whitespace`, []string{"events", "--type", "spike.a b"}},
		{`--type: type "spike..reset": an empty token`, []string{"events", "--type", "spike.unit.created", "--type", "spike..reset"}},
		{"--type: type: an empty type", []string{"events", "--type", ""}},
		{"--after must not be empty", []string{"events", "--after", ""}},
		{"--limit must be at least 1", []string{"events", "--limit", "0"}},
		{"no arguments", []string{"events", "spike.unit.created"}},
	} {
		t.Run(strings.Join(tc.args[:2], " ")+" "+tc.want, func(t *testing.T) {
			s := serve(t, http.StatusOK, "application/json", `{}`)
			r := runAs(t, s, tc.args...)
			if r.code != process.ExitUsage || !strings.Contains(r.stderr, tc.want) || r.stdout != "" {
				t.Errorf("result = %+v, want a usage error with %q", r, tc.want)
			}
			if len(r.built) != 0 || len(s.requests) != 0 {
				t.Errorf("built %q and sent %+v, want nothing", r.built, s.requests)
			}
		})
	}
}

func TestAPI_TheLongestNameIsCountedInCharacters(t *testing.T) {
	s := serve(t, http.StatusCreated, "application/json", identity)
	if r := runAs(t, s, "unit", "create", "--name", strings.Repeat("\U0001F4C4", 200)); r.code != process.ExitOK {
		t.Errorf("result = %+v, want code 0", r)
	}
}

func TestAPI_NoValidCallerSendsNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		env  string
		args []string
		code int
		want string
	}{
		"none":                         {"", nil, process.ExitFailure, "--as or WARDEN_AS: the service needs a caller"},
		"a malformed variable":         {"nope", nil, process.ExitFailure, `--as or WARDEN_AS: "nope" is not a UUID`},
		"a malformed flag":             {"", []string{"--as", "nope"}, process.ExitUsage, `--as: "nope" is not a UUID`},
		"a malformed flag, a good one": {callerID, []string{"--as", "nope"}, process.ExitUsage, `--as: "nope" is not a UUID`},
		"an empty flag, a good one":    {callerID, []string{"--as", ""}, process.ExitUsage, "--as: the service needs a caller"},
	} {
		for _, command := range [][]string{
			{"unit", "list"},
			{"unit", "get", unitID},
			{"unit", "create", "--name", "Acme"},
			{"document", "list"},
			{"document", "get", otherID},
			{"document", "create", "--unit", unitID, "--title", "Plan"},
			{"document", "rename", otherID, "--version", "1", "--title", "Plan"},
			{"document", "label", "list", otherID},
			{"document", "label", "add", otherID, "hr"},
			{"document", "label", "remove", otherID, "hr"},
			{"document", "share", "add", otherID, unitID, "reader"},
			{"document", "share", "remove", otherID, unitID, "reader"},
			{"access", "subject", "create", "--kind", "human"},
			{"access", "subject", "list"},
			{"access", "group", "create"},
			{"access", "group", "list"},
			{"access", "group", "member", "list", unitID},
			{"access", "group", "member", "add", unitID, otherID},
			{"access", "group", "member", "remove", unitID, otherID},
			{"access", "grant", "add", otherID, "reader", "--resource", unitID},
			{"access", "grant", "remove", otherID, "reader"},
			{"access", "grant", "list"},
			{"access", "label-set", "create", "--name", "clearance", "--mode", "all"},
			{"access", "label-set", "list"},
			{"access", "label", "create", "--name", "hr", "--set", "clearance"},
			{"access", "label", "list"},
			{"access", "subject", "label", "list", otherID},
			{"access", "subject", "label", "add", otherID, "hr"},
			{"access", "subject", "label", "remove", otherID, "hr"},
			{"events", "--limit", "1"},
		} {
			t.Run(name+" "+strings.Join(command[:2], " "), func(t *testing.T) {
				s := serve(t, http.StatusOK, "application/json", identity)
				t.Setenv("WARDEN_BASE", s.url)
				t.Setenv("WARDEN_AS", tc.env)
				r := run(t, append(command, tc.args...)...)
				if r.code != tc.code || !strings.Contains(r.stderr, tc.want) || r.stdout != "" {
					t.Errorf("result = %+v, want code %d and %q", r, tc.code, tc.want)
				}
				if len(s.requests) != 0 {
					t.Errorf("sent %+v, want nothing", s.requests)
				}
			})
		}
	}
}

func TestAPI_RootFlagsOverrideTheEnvironment(t *testing.T) {
	s := serve(t, http.StatusOK, "application/json", `{}`)
	t.Setenv("WARDEN_BASE", "nope")
	t.Setenv("WARDEN_AS", "nope")
	a, _, stderr, _ := newApp(t)

	if code := a.Run(t.Context(), []string{"--base", s.url + "/", "unit", "list", "--as", strings.ToUpper(otherID)}); code != process.ExitOK {
		t.Fatalf("code = %d, want 0; stderr = %q", code, stderr)
	}
	if got := s.only(t); got.path != "/api/units" || !slices.Equal(got.callers, []string{otherID}) {
		t.Errorf("request = %+v, want /api/units as %s", got, otherID)
	}

	if code := a.Run(t.Context(), []string{"unit", "list"}); code != process.ExitFailure || len(s.requests) != 1 {
		t.Errorf("the next run = code %d after %d requests, want the flags forgotten", code, len(s.requests))
	}
}

func TestAPI_TheAddressDefaultsToTheServices(t *testing.T) {
	t.Setenv("WARDEN_BASE", "")
	a, _, _, _ := newApp(t)
	sys, err := a.Graph().Build(a.Nodes().Base)
	if err != nil {
		t.Fatal(err)
	}
	if got := sys.Get(a.Nodes().Base).String(); got != "http://127.0.0.1:8085" {
		t.Errorf("base = %q, want the service's default address", got)
	}
}

func TestAPI_AMalformedAddressFails(t *testing.T) {
	t.Setenv("WARDEN_AS", callerID)
	for _, base := range []string{"127.0.0.1:8085", "localhost:8085", "ftp://127.0.0.1", "http://", "http://:8085", "http://127.0.0.1/?a=b"} {
		t.Run(base, func(t *testing.T) {
			t.Setenv("WARDEN_BASE", base)
			if r := run(t, "unit", "list"); r.code != process.ExitFailure || !strings.Contains(r.stderr, "--base or WARDEN_BASE: ") {
				t.Errorf("from the environment = %+v, want a failure naming the setting", r)
			}
			if r := run(t, "unit", "list", "--base", base); r.code != process.ExitUsage || !strings.Contains(r.stderr, "--base: ") {
				t.Errorf("from the flag = %+v, want a usage error", r)
			}
		})
	}
}

func TestAPI_ARefusalPrintsTheServicesReason(t *testing.T) {
	for name, tc := range map[string]struct {
		args   []string
		status int
		reply  string
		want   string
	}{
		"a stale rename": {
			[]string{"document", "rename", otherID, "--version", "1", "--title", "Plan"}, http.StatusPreconditionFailed,
			`{"title":"Precondition Failed","status":412,"detail":"the If-Match version is not the current version"}`,
			"warden document rename: 412 Precondition Failed: the If-Match version is not the current version\n",
		},
		"a taken name": {
			[]string{"unit", "create", "--name", "Acme"}, http.StatusConflict,
			`{"status":409,"detail":"a unit with that name already exists under the same parent"}`,
			"warden unit create: 409 Conflict: a unit with that name already exists under the same parent\n",
		},
		"a filter": {
			[]string{"document", "list", "--filter", "name=a"}, http.StatusBadRequest,
			`{"status":400,"detail":"unknown field"}`,
			"warden document list: 400 Bad Request: unknown field\n",
		},
		"a label the caller may not change": {
			[]string{"document", "label", "add", otherID, "hr"}, http.StatusNotFound,
			`{"title":"Not Found","status":404}`,
			"warden document label add: 404 Not Found\n",
		},
		"an unknown label": {
			[]string{"document", "label", "remove", otherID, "hr"}, http.StatusConflict,
			`{"status":409,"detail":"the label does not exist"}`,
			"warden document label remove: 409 Conflict: the label does not exist\n",
		},
		"a label already included": {
			[]string{"document", "label", "add", otherID, "hr"}, http.StatusConflict,
			`{"status":409,"detail":"the document already includes the label"}`,
			"warden document label add: 409 Conflict: the document already includes the label\n",
		},
		"a role a sharer may not give": {
			[]string{"document", "share", "add", otherID, unitID, "operator"}, http.StatusForbidden,
			`{"status":403,"detail":"the role is not one a sharer may give or take"}`,
			"warden document share add: 403 Forbidden: the role is not one a sharer may give or take\n",
		},
		"a grant the subject does not hold": {
			[]string{"document", "share", "remove", otherID, unitID, "reader"}, http.StatusConflict,
			`{"status":409,"detail":"the subject does not hold the grant"}`,
			"warden document share remove: 409 Conflict: the subject does not hold the grant\n",
		},
		"a label not included": {
			[]string{"document", "label", "remove", otherID, "hr"}, http.StatusConflict,
			`{"status":409,"detail":"the document does not include the label"}`,
			"warden document label remove: 409 Conflict: the document does not include the label\n",
		},
		"a malformed label": {
			[]string{"document", "label", "add", otherID, "hr"}, http.StatusBadRequest,
			`{"status":400,"detail":"invalid command: label must be UTF-8 and hold no NUL character"}`,
			"warden document label add: 400 Bad Request: invalid command: label must be UTF-8 and hold no NUL character\n",
		},
		"a caller who may not manage access": {
			[]string{"access", "subject", "create", "--kind", "human"}, http.StatusForbidden,
			`{"title":"Forbidden","status":403,"detail":"the caller may not manage access"}`,
			"warden access subject create: 403 Forbidden: the caller may not manage access\n",
		},
		"a membership change from a caller who may not manage access": {
			[]string{"access", "group", "member", "add", unitID, otherID}, http.StatusForbidden,
			`{"title":"Forbidden","status":403,"detail":"the caller may not manage access"}`,
			"warden access group member add: 403 Forbidden: the caller may not manage access\n",
		},
		"a cycle": {
			[]string{"access", "group", "member", "add", unitID, otherID}, http.StatusConflict,
			`{"title":"Conflict","status":409,"detail":"the membership would make a group contain itself"}`,
			"warden access group member add: 409 Conflict: the membership would make a group contain itself\n",
		},
		"an absent membership": {
			[]string{"access", "group", "member", "remove", unitID, otherID}, http.StatusConflict,
			`{"title":"Conflict","status":409,"detail":"the subject is not a member of the group"}`,
			"warden access group member remove: 409 Conflict: the subject is not a member of the group\n",
		},
		"a label set from a caller who may not manage access": {
			[]string{"access", "label-set", "create", "--name", "clearance", "--mode", "all"}, http.StatusForbidden,
			`{"title":"Forbidden","status":403,"detail":"the caller may not manage access"}`,
			"warden access label-set create: 403 Forbidden: the caller may not manage access\n",
		},
		"a label in a set that doesn't exist": {
			[]string{"access", "label", "create", "--name", "hr", "--set", "clearance"}, http.StatusConflict,
			`{"title":"Conflict","status":409,"detail":"the label set does not exist"}`,
			"warden access label create: 409 Conflict: the label set does not exist\n",
		},
		"a label the subject already holds": {
			[]string{"access", "subject", "label", "add", otherID, "hr"}, http.StatusConflict,
			`{"title":"Conflict","status":409,"detail":"the subject already holds the label"}`,
			"warden access subject label add: 409 Conflict: the subject already holds the label\n",
		},
		"a grant on a resource the caller may not manage": {
			[]string{"access", "grant", "add", otherID, "reader", "--resource", unitID}, http.StatusNotFound,
			`{"title":"Not Found","status":404}`,
			"warden access grant add: 404 Not Found\n",
		},
		"a service-wide grant from a caller who may not manage access": {
			[]string{"access", "grant", "remove", otherID, "reader"}, http.StatusForbidden,
			`{"title":"Forbidden","status":403,"detail":"the caller may not manage access"}`,
			"warden access grant remove: 403 Forbidden: the caller may not manage access\n",
		},
		"a duplicate grant": {
			[]string{"access", "grant", "add", otherID, "reader", "--resource", unitID}, http.StatusConflict,
			`{"title":"Conflict","status":409,"detail":"the subject already holds the grant"}`,
			"warden access grant add: 409 Conflict: the subject already holds the grant\n",
		},
		"a follow from a caller who may not manage access": {
			[]string{"events"}, http.StatusForbidden,
			`{"title":"Forbidden","status":403,"detail":"the caller may not manage access"}`,
			"warden events: 403 Forbidden: the caller may not manage access\n",
		},
		"an unknown cursor": {
			[]string{"events", "--after", "1:5", "--limit", "1"}, http.StatusBadRequest,
			`{"type":"urn:standards-lab:problem:unknown-cursor","status":400,"detail":"the stream does not know the cursor: \"1:5\" was taken in a stream since recreated"}`,
			"warden events: 400 Bad Request: the stream does not know the cursor: \"1:5\" was taken in a stream since recreated\n",
		},
		"a type outside the service's": {
			[]string{"events", "--type", "lab.unit.created"}, http.StatusBadRequest,
			`{"status":400,"detail":"invalid event follow: type \"lab.unit.created\" is not under spike"}`,
			"warden events: 400 Bad Request: invalid event follow: type \"lab.unit.created\" is not under spike\n",
		},
		"no detail": {
			[]string{"unit", "get", unitID}, http.StatusNotFound,
			`{"title":"Not Found","status":404}`,
			"warden unit get: 404 Not Found\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := serve(t, tc.status, "application/problem+json", tc.reply)
			r := runAs(t, s, tc.args...)
			if r.code != process.ExitFailure || r.stderr != tc.want || r.stdout != "" {
				t.Errorf("result = %+v, want code 1 and stderr %q", r, tc.want)
			}
			_ = s.only(t)
		})
	}
}

func TestAPI_AReplyTheServiceNeverSendsFails(t *testing.T) {
	for name, tc := range map[string]struct {
		status      int
		contentType string
		reply       string
		want        string
	}{
		"another server's error": {http.StatusBadGateway, "text/html", "<p>down</p>", `unexpected reply 502 Bad Gateway: "<p>down</p>"`},
		"a malformed problem":    {http.StatusConflict, "application/problem+json", "{", `unexpected reply 409 Conflict: "{"`},
		"a redirect":             {http.StatusFound, "text/plain", "moved", `unexpected reply 302 Found: "moved"`},
		"another success":        {http.StatusAccepted, "application/json", identity, "unexpected reply 202 Accepted"},
		"a page that isn't JSON": {http.StatusOK, "text/html", "<p>hello</p>", "read the reply"},
	} {
		for _, command := range [][]string{
			{"unit", "list"},
			{"document", "rename", otherID, "--version", "1", "--title", "Plan"},
			{"document", "label", "list", otherID},
		} {
			t.Run(name+" "+strings.Join(command[:2], " "), func(t *testing.T) {
				s := serve(t, tc.status, tc.contentType, tc.reply)
				r := runAs(t, s, command...)
				if r.code != process.ExitFailure || !strings.Contains(r.stderr, tc.want) || r.stdout != "" {
					t.Errorf("result = %+v, want code 1 and %q", r, tc.want)
				}
				_ = s.only(t)
			})
		}
	}
}

func TestAPI_ALabelChangeFailsWithoutA204(t *testing.T) {
	for _, command := range [][]string{
		{"document", "label", "add", otherID, "hr"},
		{"document", "label", "remove", otherID, "hr"},
	} {
		t.Run(command[2], func(t *testing.T) {
			s := serve(t, http.StatusOK, "application/json", identity)
			r := runAs(t, s, command...)
			if want := "unexpected reply 200 OK"; r.code != process.ExitFailure || !strings.Contains(r.stderr, want) || r.stdout != "" {
				t.Errorf("result = %+v, want code 1 and %q", r, want)
			}
			_ = s.only(t)
		})
	}
}

func TestAPI_AnUnreachableServiceFails(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	if r := runAs(t, &service{url: srv.URL}, "unit", "list"); r.code != process.ExitFailure || !strings.Contains(r.stderr, srv.URL+"/api/units") {
		t.Errorf("result = %+v, want a failure naming the address", r)
	}
}
