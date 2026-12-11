package data

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/standards-lab/go-core/event"
	"github.com/standards-lab/go-database/admin"
	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

var (
	//go:embed seeds/*.json
	seedFiles embed.FS

	//go:embed statements/*.sql
	seedStatements embed.FS
)

// Seed is one domain's part of the named states: the rows a state file
// holds under Key, whose table and statements are the domain's own.
type Seed interface {
	// Key names the domain's rows in a state file and in the seed's counts.
	Key() string
	// Apply adds each of rows, the state's JSON under Key, with its resource,
	// leaves what is already there as it is, and returns how many of the
	// domain's rows it added. For each row it adds, it raises into the
	// transaction's Events the event of the command that adds such a row,
	// with no caller extension attribute, and for a row already there none.
	Apply(ctx context.Context, tx *SeedTx, rows json.RawMessage) (int, error)
}

// SeedTx is the transaction a state is applied in, and the queue of the
// events it commits with the rows it adds.
type SeedTx struct {
	*sqlate.Tx
	Events *event.Queue
	seeder *Seeder
}

// AddResource adds a resource as access.Store's AddResource does, unless
// its ID is already in use, which is no error here.
func (tx *SeedTx) AddResource(ctx context.Context, resource access.Resource) error {
	s := tx.seeder
	_, err := addMissing(ctx, tx.Tx, s.hasResource, query.Args{"id": resource.ID.String()}, func() error {
		return s.access.AddResource(ctx, tx.Tx, resource)
	})
	return err
}

// AddResourceLabel adds a label to a resource as access.Store's
// AddResourceLabel does, unless the resource already includes it, and
// reports whether it added it.
func (tx *SeedTx) AddResourceLabel(ctx context.Context, label access.ResourceLabel) (bool, error) {
	s := tx.seeder
	args := query.Args{"resource_id": label.ResourceID.String(), "label": label.Label}
	n, err := addMissing(ctx, tx.Tx, s.hasResourceLabel, args, func() error {
		return s.access.AddResourceLabel(ctx, tx.Tx, label)
	})
	return n == 1, err
}

// Seeder applies the named states, each a file under seeds/, and is the
// admin service's Seeder. A state holds subjects, groups among them,
// memberships, grants, label sets, labels, and the labels subjects hold,
// which the Seeder adds through sdk/access, so the group closure is kept,
// and each domain's rows, which the domain's [Seed] adds. Each row the
// Seeder adds commits the event of the management command that adds such
// a row, of its [accessweb.Kinds], in the seed's transaction.
type Seeder struct {
	db               *Database
	access           *access.Store
	events           *Recorder
	kinds            accessweb.Kinds
	seeds            []Seed
	lock             query.Statement
	hasSubject       query.Rows[int64]
	hasResource      query.Rows[int64]
	hasMembership    query.Rows[int64]
	hasGrant         query.Rows[int64]
	hasLabelSet      query.Rows[int64]
	hasLabel         query.Rows[int64]
	hasSubjectLabel  query.Rows[int64]
	hasResourceLabel query.Rows[int64]
}

// NewSeeder builds the Seeder over the domains' seeds, in the order their
// tables depend on each other, emitting through events with kinds, and
// registers its own statements for the startup check. It performs no I/O.
func NewSeeder(db *Database, store *access.Store, events *Recorder, kinds accessweb.Kinds, seeds ...Seed) *Seeder {
	stmts := db.Catalog.MustCompile(seedStatements, "statements", db.Dialect())
	db.Register("seed", stmts)
	return &Seeder{
		db:               db,
		access:           store,
		events:           events,
		kinds:            kinds,
		seeds:            seeds,
		lock:             stmts.Statement("lock"),
		hasSubject:       stmts.Statement("has_subject").Scan(query.Scalar[int64]),
		hasResource:      stmts.Statement("has_resource").Scan(query.Scalar[int64]),
		hasMembership:    stmts.Statement("has_membership").Scan(query.Scalar[int64]),
		hasGrant:         stmts.Statement("has_grant").Scan(query.Scalar[int64]),
		hasLabelSet:      stmts.Statement("has_label_set").Scan(query.Scalar[int64]),
		hasLabel:         stmts.Statement("has_label").Scan(query.Scalar[int64]),
		hasSubjectLabel:  stmts.Statement("has_subject_label").Scan(query.Scalar[int64]),
		hasResourceLabel: stmts.Statement("has_resource_label").Scan(query.Scalar[int64]),
	}
}

// Verify is [Database.Verify]: the admin service checks every registered
// store's statements through its Seeder.
func (s *Seeder) Verify(ctx context.Context) error { return s.db.Verify(ctx) }

// States lists the state files by name, sorted.
func (s *Seeder) States() []string {
	entries, err := seedFiles.ReadDir("seeds")
	if err != nil {
		panic(fmt.Sprintf("data: %v", err))
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = strings.TrimSuffix(e.Name(), ".json")
	}
	return names
}

// Seed applies the named state in one transaction, which a failure rolls
// back: the subjects, the memberships, the label sets, the labels, the
// labels subjects hold, each domain's rows, then the grants. It adds what is
// missing, leaves every existing row as it is, and returns how many rows it
// added under each key; it commits one event for each row it adds, in the
// order it adds them, and none for a row already there. Instances that seed
// at once take turns. A name with no file is admin.ErrUnknownState, and a
// key nothing reads is an error; both are refused before any I/O.
func (s *Seeder) Seed(ctx context.Context, name string) (admin.Seeded, error) {
	state, err := s.read(name)
	if err != nil {
		return nil, err
	}
	return s.db.Transact(ctx, s.events.Emit(ctx, func(tx *sqlate.Tx, q *event.Queue) (admin.Seeded, error) {
		if _, err := s.lock.Exec(ctx, tx, query.Args{"name": "seed"}); err != nil {
			return nil, err
		}
		added := admin.Seeded{}
		for _, part := range s.parts() {
			rows, ok := state[part.Key()]
			if !ok {
				continue
			}
			n, err := part.Apply(ctx, &SeedTx{Tx: tx, Events: q, seeder: s}, rows)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", name, part.Key(), err)
			}
			added[part.Key()] = n
		}
		return added, nil
	}), nil)
}

func (s *Seeder) parts() []Seed {
	return slices.Concat(
		[]Seed{subjects{}, memberships{}, labelSets{}, labels{}, subjectLabels{}},
		s.seeds,
		[]Seed{grants{}},
	)
}

func (s *Seeder) read(name string) (map[string]json.RawMessage, error) {
	file, err := seedFiles.ReadFile("seeds/" + name + ".json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %q", admin.ErrUnknownState, name)
	}
	if err != nil {
		return nil, err
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(file, &state); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	for _, key := range slices.Sorted(maps.Keys(state)) {
		if !slices.ContainsFunc(s.parts(), func(part Seed) bool { return part.Key() == key }) {
			return nil, fmt.Errorf("%s: nothing reads %q", name, key)
		}
	}
	return state, nil
}

// SeedRows decodes the rows a state holds under one key, refusing a field T
// does not have.
func SeedRows[T any](rows json.RawMessage) ([]T, error) {
	var out []T
	d := json.NewDecoder(bytes.NewReader(rows))
	d.DisallowUnknownFields()
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

type subjects struct{}

func (subjects) Key() string { return "subjects" }

func (subjects) Apply(ctx context.Context, tx *SeedTx, raw json.RawMessage) (int, error) {
	rows, err := SeedRows[struct {
		ID   uuid.UUID   `json:"id"`
		Kind access.Kind `json:"kind"`
		Name string      `json:"name"`
	}](raw)
	if err != nil {
		return 0, err
	}
	s, added := tx.seeder, 0
	for _, r := range rows {
		n, err := addMissing(ctx, tx.Tx, s.hasSubject, query.Args{"id": r.ID.String()}, func() error {
			return s.access.AddSubject(ctx, tx.Tx, access.Subject{ID: r.ID, Kind: r.Kind})
		})
		if err != nil {
			return 0, fmt.Errorf("%s: %w", r.Name, err)
		}
		if n == 1 {
			raise(tx, s.kinds.SubjectCreated, r.ID.String(), accessweb.Subject{ID: r.ID, Kind: string(r.Kind)})
		}
		added += n
	}
	return added, nil
}

type memberships struct{}

func (memberships) Key() string { return "memberships" }

func (memberships) Apply(ctx context.Context, tx *SeedTx, raw json.RawMessage) (int, error) {
	rows, err := SeedRows[struct {
		GroupID  uuid.UUID `json:"group_id"`
		MemberID uuid.UUID `json:"member_id"`
	}](raw)
	if err != nil {
		return 0, err
	}
	s, added := tx.seeder, 0
	for _, r := range rows {
		args := query.Args{"group_id": r.GroupID.String(), "member_id": r.MemberID.String()}
		n, err := addMissing(ctx, tx.Tx, s.hasMembership, args, func() error {
			return s.access.AddMembership(ctx, tx.Tx, access.Membership{GroupID: r.GroupID, MemberID: r.MemberID})
		})
		if err != nil {
			return 0, fmt.Errorf("%s in %s: %w", r.MemberID, r.GroupID, err)
		}
		if n == 1 {
			raise(tx, s.kinds.MembershipAdded, r.GroupID.String(), accessweb.Membership{GroupID: r.GroupID, MemberID: r.MemberID})
		}
		added += n
	}
	return added, nil
}

type grants struct{}

func (grants) Key() string { return "grants" }

func (grants) Apply(ctx context.Context, tx *SeedTx, raw json.RawMessage) (int, error) {
	rows, err := SeedRows[struct {
		SubjectID  uuid.UUID  `json:"subject_id"`
		Role       string     `json:"role"`
		ResourceID *uuid.UUID `json:"resource_id"`
	}](raw)
	if err != nil {
		return 0, err
	}
	s, added := tx.seeder, 0
	for _, r := range rows {
		args := query.Args{"subject_id": r.SubjectID.String(), "role": r.Role, "resource_id": nil}
		if r.ResourceID != nil {
			args["resource_id"] = r.ResourceID.String()
		}
		n, err := addMissing(ctx, tx.Tx, s.hasGrant, args, func() error {
			return s.access.AddGrant(ctx, tx.Tx, access.Grant{SubjectID: r.SubjectID, Role: r.Role, ResourceID: r.ResourceID})
		})
		if err != nil {
			return 0, fmt.Errorf("%s to %s: %w", r.Role, r.SubjectID, err)
		}
		if n == 1 {
			raise(tx, s.kinds.GrantAdded, r.SubjectID.String(), accessweb.Grant{SubjectID: r.SubjectID, Role: r.Role, ResourceID: r.ResourceID})
		}
		added += n
	}
	return added, nil
}

type labelSets struct{}

func (labelSets) Key() string { return "label_sets" }

func (labelSets) Apply(ctx context.Context, tx *SeedTx, raw json.RawMessage) (int, error) {
	rows, err := SeedRows[struct {
		Name string      `json:"name"`
		Mode access.Mode `json:"mode"`
	}](raw)
	if err != nil {
		return 0, err
	}
	s, added := tx.seeder, 0
	for _, r := range rows {
		n, err := addMissing(ctx, tx.Tx, s.hasLabelSet, query.Args{"name": r.Name}, func() error {
			return s.access.AddLabelSet(ctx, tx.Tx, access.LabelSet{Name: r.Name, Mode: r.Mode})
		})
		if err != nil {
			return 0, fmt.Errorf("%s: %w", r.Name, err)
		}
		if n == 1 {
			raise(tx, s.kinds.LabelSetCreated, r.Name, accessweb.LabelSet{Name: r.Name, Mode: string(r.Mode)})
		}
		added += n
	}
	return added, nil
}

type labels struct{}

func (labels) Key() string { return "labels" }

func (labels) Apply(ctx context.Context, tx *SeedTx, raw json.RawMessage) (int, error) {
	rows, err := SeedRows[struct {
		Name string `json:"name"`
		Set  string `json:"set"`
	}](raw)
	if err != nil {
		return 0, err
	}
	s, added := tx.seeder, 0
	for _, r := range rows {
		n, err := addMissing(ctx, tx.Tx, s.hasLabel, query.Args{"name": r.Name}, func() error {
			return s.access.AddLabel(ctx, tx.Tx, access.Label{Name: r.Name, Set: r.Set})
		})
		if err != nil {
			return 0, fmt.Errorf("%s in %s: %w", r.Name, r.Set, err)
		}
		if n == 1 {
			raise(tx, s.kinds.LabelCreated, r.Name, accessweb.Label{Name: r.Name, Set: r.Set})
		}
		added += n
	}
	return added, nil
}

type subjectLabels struct{}

func (subjectLabels) Key() string { return "subject_labels" }

func (subjectLabels) Apply(ctx context.Context, tx *SeedTx, raw json.RawMessage) (int, error) {
	rows, err := SeedRows[struct {
		SubjectID uuid.UUID `json:"subject_id"`
		Label     string    `json:"label"`
	}](raw)
	if err != nil {
		return 0, err
	}
	s, added := tx.seeder, 0
	for _, r := range rows {
		args := query.Args{"subject_id": r.SubjectID.String(), "label": r.Label}
		n, err := addMissing(ctx, tx.Tx, s.hasSubjectLabel, args, func() error {
			return s.access.AddSubjectLabel(ctx, tx.Tx, access.SubjectLabel{SubjectID: r.SubjectID, Label: r.Label})
		})
		if err != nil {
			return 0, fmt.Errorf("%s to %s: %w", r.Label, r.SubjectID, err)
		}
		if n == 1 {
			raise(tx, s.kinds.HeldLabelGiven, r.SubjectID.String(), accessweb.HeldLabel{SubjectID: r.SubjectID, Label: r.Label})
		}
		added += n
	}
	return added, nil
}

func addMissing(ctx context.Context, tx *sqlate.Tx, has query.Rows[int64], args query.Args, add func() error) (int, error) {
	n, err := has.One(ctx, tx, args)
	if err != nil || n > 0 {
		return 0, err
	}
	if err := add(); err != nil {
		return 0, err
	}
	return 1, nil
}

func raise[T any](tx *SeedTx, kind event.EventKind[T], subject string, data T) {
	kind.Raise(tx.Events, subject, data, event.RaiseOptions{})
}
