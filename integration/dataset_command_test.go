//go:build integration

package integration_test

import (
	"net"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/standards-lab/go-core/process/processtest"
	"github.com/standards-lab/sqlate/postgres/pgtest"

	"github.com/JaimeStill/spike-access-model/dataset"
	"github.com/JaimeStill/spike-access-model/integration"
)

const (
	loadedName  = "dataset_2k"
	workingName = "dataset_2k_loading"

	copyingDocuments = `copy "document"`
	addAnotherRow    = "INSERT INTO access_subject (id, kind) VALUES (gen_random_uuid(), 'human')"
)

func mustLoad(t *testing.T, env ...string) {
	t.Helper()
	r := integration.LoadDataset(t, env, "2k")
	if r.Code != 0 || r.Stderr != "" || !strings.HasPrefix(r.Stdout, "loaded dataset_2k: 2000 documents in ") || strings.Count(r.Stdout, "\n") != 1 {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q, want 0 and one line naming the database", r.Code, r.Stdout, r.Stderr)
	}
}

func wantRefused(t *testing.T, r processtest.Result, reason string) {
	t.Helper()
	if r.Code != 1 || r.Stdout != "" || !strings.HasPrefix(r.Stderr, "dataset load failed: ") || !strings.Contains(r.Stderr, reason) {
		t.Errorf("exit = %d, stdout = %q, stderr = %q, want 1 and a failure saying %q", r.Code, r.Stdout, r.Stderr, reason)
	}
}

func exists(t *testing.T, server *pgtest.Database, name string) bool {
	t.Helper()
	return slices.Contains(texts(t, server, "SELECT datname FROM pg_database"), name)
}

func count(t *testing.T, db *pgtest.Database, table string) int {
	t.Helper()
	n, err := strconv.Atoi(texts(t, db, "SELECT count(*)::text FROM "+table)[0])
	if err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func wantComplete(t *testing.T, server, db *pgtest.Database) {
	t.Helper()
	if exists(t, server, workingName) {
		t.Errorf("%s exists after a complete load, want it gone", workingName)
	}
	wantEveryMigration(t, db)
	d := dataset.Generate(dataset.Seed, dataset.Docs2K)
	const serviceResource = 1
	for table, want := range map[string]int{
		"unit":                  len(d.Units),
		"document":              len(d.Documents),
		"access_resource":       len(d.Units) + len(d.Documents) + serviceResource,
		"access_subject":        len(d.Subjects),
		"access_membership":     len(d.Memberships),
		"access_grant":          len(d.Grants),
		"access_label":          len(d.Labels),
		"access_subject_label":  len(d.SubjectLabels),
		"access_resource_label": len(d.ResourceLabels),
	} {
		if got := count(t, db, table); got != want {
			t.Errorf("%s holds %d rows, want the dataset's %d", table, got, want)
		}
	}
	if stale := texts(t, db, "SELECT relname FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind = 'r' AND reltuples < 0"); len(stale) > 0 {
		t.Errorf("tables never analyzed = %v, want none", stale)
	}
}

func TestDatasetCommand_ARerunReplacesItsDatabaseAndTouchesNoOther(t *testing.T) {
	server, db := integration.Database(t), integration.Standing(t, loadedName)
	others := []*pgtest.Database{integration.Database(t), integration.Standing(t, "dataset_20k")}
	if _, err := server.Pool.Exec("CREATE DATABASE dataset_20k"); err != nil {
		t.Fatalf("make another size's database: %v", err)
	}
	for _, other := range others {
		if _, err := other.Pool.Exec("CREATE TABLE kept AS SELECT 1 AS id"); err != nil {
			t.Fatalf("fill another database: %v", err)
		}
	}

	mustLoad(t)
	wantComplete(t, server, db)
	if _, err := db.Pool.Exec(addAnotherRow); err != nil {
		t.Fatalf("change the loaded database: %v", err)
	}
	mustLoad(t)
	wantComplete(t, server, db)

	for _, other := range others {
		if got := tableNames(t, other); !slices.Equal(got, []string{"public.kept"}) || count(t, other, "kept") != 1 {
			t.Errorf("tables of another database = %v, want public.kept alone, with its row", got)
		}
	}
}

func TestDatasetCommand_AKilledLoadIsNeverTakenForACompleteOne(t *testing.T) {
	server, db := integration.Database(t), integration.Standing(t, loadedName)
	killMidway := func() {
		t.Helper()
		gate := integration.HoldAt(t, copyingDocuments)
		run := integration.StartDataset(t, gate.Env, "2k")
		gate.Await(t)
		wantRefused(t, integration.LoadDataset(t, nil, "2k"), "another load of dataset_2k is running")
		run.Kill()
		processtest.WaitFor(t, "the killed load's sessions to end", func() bool {
			return len(texts(t, server, "SELECT datname FROM pg_stat_activity WHERE datname IN ('postgres', '"+workingName+"')")) == 0
		})
		if !exists(t, server, workingName) {
			t.Fatalf("%s doesn't exist, want the killed load's", workingName)
		}
	}

	killMidway()
	if exists(t, server, loadedName) {
		t.Errorf("%s exists after a killed first load, want none", loadedName)
	}
	mustLoad(t)
	wantComplete(t, server, db)

	if _, err := db.Pool.Exec(addAnotherRow); err != nil {
		t.Fatalf("change the loaded database: %v", err)
	}
	changed := count(t, db, "access_subject")
	killMidway()
	if got := count(t, db, "access_subject"); got != changed {
		t.Errorf("subjects after a killed rerun = %d, want the earlier database's %d", got, changed)
	}
	mustLoad(t)
	wantComplete(t, server, db)
}

func TestDatasetCommand_ADatabaseInUseIsLeftAsItWas(t *testing.T) {
	const inUse = "dataset_2k is in use"
	server, db := integration.Database(t), integration.Standing(t, loadedName)
	mustLoad(t)
	if _, err := db.Pool.Exec(addAnotherRow); err != nil {
		t.Fatalf("change the loaded database: %v", err)
	}
	changed := count(t, db, "access_subject")

	gate := integration.HoldAt(t, copyingDocuments)
	run := integration.StartDataset(t, gate.Env, "2k")
	gate.Await(t)
	s := integration.Start(t, integration.Options{Database: db})
	gate.Open()
	wantRefused(t, run.Wait(t), inUse)

	wantRefused(t, integration.LoadDataset(t, nil, "2k"), inUse)
	if got := count(t, db, "access_subject"); got != changed {
		t.Errorf("subjects after refused loads = %d, want %d", got, changed)
	}
	if code := s.Stop(t); code != 0 {
		t.Errorf("the service exited with %d, want 0:\n%s", code, s.Output())
	}
	mustLoad(t)
	wantComplete(t, server, db)
}

func TestDatasetCommand_AnUnusableSizeIsRefusedBeforeConnecting(t *testing.T) {
	unreachable := []string{"APP_DATABASE_PORT=" + strconv.Itoa(processtest.FreePort(t))}
	wantRefused(t, integration.LoadDataset(t, unreachable, "2k"), net.JoinHostPort("127.0.0.1", strings.TrimPrefix(unreachable[0], "APP_DATABASE_PORT=")))

	for name, args := range map[string][]string{
		"none":     nil,
		"unknown":  {"3k"},
		"a name":   {"dataset_2k"},
		"two":      {"2k", "20k"},
		"the help": {"--help"},
	} {
		t.Run(name, func(t *testing.T) {
			r := integration.LoadDataset(t, unreachable, args...)
			if r.Code != 2 || r.Stdout != "" || !strings.Contains(r.Stderr, "usage: dataset <size>") {
				t.Errorf("exit = %d, stdout = %q, stderr = %q, want 2 and the usage", r.Code, r.Stdout, r.Stderr)
			}
		})
	}
}
