package document

import (
	"context"
	"uuid"

	"github.com/standards-lab/go-web-sdk"
	"github.com/standards-lab/sqlate"

	"github.com/JaimeStill/spike-access-model/caller"
	"github.com/JaimeStill/spike-access-model/data"
	"github.com/JaimeStill/spike-access-model/sdk/access"
	"github.com/JaimeStill/spike-access-model/sdk/accessweb"
)

// Service is the document domain service, one method per endpoint and
// [Service.Seed]. Queries return data; commands validate their input and
// return [Identity] only.
type Service struct {
	store *store
}

// ShareCapability is the capability a share and a revoke need on the
// document, which the composition root names to the [Sharer] as its share
// capability.
const ShareCapability = "spike.document.share"

// Sharer runs the share commands on a resource in the transaction the
// service opens for them: sdk/access's Manager, which sdk/accessweb's
// Manager declares. Each refuses a caller who doesn't hold the share
// capability on the resource with access.ErrRefused, then a role outside
// the shareable roles with access.ErrRoleRefused, and then reports
// sdk/access's conflict.
type Sharer interface {
	// Share gives subject role on resource.
	Share(ctx context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error
	// Revoke takes role on resource from subject, whoever gave it.
	Revoke(ctx context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error
}

// New builds the service over the database the domains share and registers
// its statements for the startup check. resources adds each document's
// resource, and events records each command's event in the command's
// transaction. sharer runs a share and a revoke, which raise kinds'
// GrantAdded and GrantRemoved, the management routes' grant events. It
// performs no I/O.
func New(db *data.Database, resources *access.Store, events *Recorder, sharer Sharer, kinds accessweb.Kinds) *Service {
	return &Service{store: newStore(db, resources, events, sharer, kinds)}
}

// List returns one page of the documents subject may read and the read's
// paging, honoring the query's page or cursor, sort, and filters. A filter on
// unit_id matches the documents in that unit alone, not those in its
// descendants. A refused query is the request's error, as [data.Read] states.
func (s *Service) List(ctx context.Context, subject caller.Subject, q web.Query) ([]Document, web.Paging, error) {
	return s.store.list(ctx, subject, q)
}

// Find returns the document with the given ID, or sql.ErrNoRows when there is
// none or subject may not read it.
func (s *Service) Find(ctx context.Context, subject caller.Subject, id string) (Document, error) {
	return s.store.find(ctx, subject, id)
}

// Create creates a document and its resource in one transaction and returns
// the document's identity; the two share an ID, and the unit is the
// resource's parent. An invalid input is [ErrValidation], and a unit that
// does not exist, or in which subject may not create a document, is
// [ErrUnitMissing]. It gives subject no grant on the document. A create
// commits [DocumentCreated] in its transaction.
func (s *Service) Create(ctx context.Context, subject caller.Subject, c CreateDocument) (Identity, error) {
	if err := c.Validate(); err != nil {
		return Identity{}, err
	}
	return s.store.create(ctx, subject, c)
}

// Rename replaces the title of the document with the given ID, when the
// document is at version, and returns its identity at the next version. An
// invalid input is [ErrValidation], a document at another version is
// query.ErrVersionMismatch, and one that does not exist, or that subject may
// not rename, is sql.ErrNoRows at any version. The guarded write, the read
// of the document it left, and [DocumentRenamed] commit in one transaction.
func (s *Service) Rename(ctx context.Context, subject caller.Subject, id string, version int64, r RenameDocument) (Identity, error) {
	if err := r.Validate(); err != nil {
		return Identity{}, err
	}
	return s.store.rename(ctx, subject, id, version, r)
}

// AddLabel puts the named label on the document with the given ID, without
// changing the document's version. It checks the label, writes, and
// commits [LabelAdded] in one transaction.
// subject needn't hold the label, and from the next read the label decides
// whether subject passes. A document that does not exist, or that subject
// may not label, is sql.ErrNoRows for any label, whether it exists or the
// document includes it; a label that does not exist is [ErrLabelMissing]; a
// label the document already includes is [ErrLabelIncluded]; and a label
// that is not UTF-8 or holds a NUL character is [ErrValidation]. Of two
// callers who put the same label on at once, one succeeds and the other
// gets [ErrLabelIncluded]; only the one that succeeds commits an event.
func (s *Service) AddLabel(ctx context.Context, subject caller.Subject, id, label string) error {
	if err := validLabel(label); err != nil {
		return err
	}
	return s.store.changeLabel(ctx, subject, id, label, true)
}

// RemoveLabel takes the named label off the document with the given ID,
// without changing the document's version. It refuses what
// [Service.AddLabel] refuses, with the same errors, except that a label the
// document does not include is [ErrLabelNotIncluded] and one it includes is
// taken off, committing [LabelRemoved] in the same transaction.
func (s *Service) RemoveLabel(ctx context.Context, subject caller.Subject, id, label string) error {
	if err := validLabel(label); err != nil {
		return err
	}
	return s.store.changeLabel(ctx, subject, id, label, false)
}

// Share gives grantee role on the document with the given ID, through the
// [Sharer], and commits the grant's event, its subject grantee and its
// caller extension subject, in one transaction. An ID that names no
// document, a unit's included, and a document on which subject doesn't
// hold the share capability are each sql.ErrNoRows, whatever the role and
// grantee; then a role outside the shareable roles, an unknown one
// included, is access.ErrRoleRefused; and a grantee that does not exist and
// a grant grantee already holds are access.ErrSubjectMissing and
// access.ErrGrantExists. A refused or conflicting share writes nothing and
// commits no event.
func (s *Service) Share(ctx context.Context, subject caller.Subject, id, grantee uuid.UUID, role string) error {
	return s.store.changeShare(ctx, subject, id, grantee, role, true)
}

// Revoke takes role on the document with the given ID from grantee,
// whoever gave it, and commits the grant's removal event in one
// transaction. It refuses what [Service.Share] refuses, with the same
// errors, except that a grant grantee doesn't hold is
// access.ErrGrantMissing. It removes only that grant, so grantee keeps any
// path to the document through a unit or a group.
func (s *Service) Revoke(ctx context.Context, subject caller.Subject, id, grantee uuid.UUID, role string) error {
	return s.store.changeShare(ctx, subject, id, grantee, role, false)
}

// Labels returns the labels on the document with the given ID, by set and
// then name, and none when it includes none; a document that does not exist,
// or that subject may not read, is sql.ErrNoRows.
func (s *Service) Labels(ctx context.Context, subject caller.Subject, id string) ([]Label, error) {
	return s.store.listLabels(ctx, subject, id)
}

// Seed is the domain's part of the named states, the rows a state holds
// under "documents", each committing [DocumentCreated] when the seed adds
// it. The composition root hands it to data.NewSeeder.
func (s *Service) Seed() data.Seed { return seed{s.store} }

// LabelSeed is the part of the named states that puts labels on documents,
// the rows a state holds under "document_labels", each a document's ID and
// a label's name, committing [LabelAdded] when the seed adds it. The
// composition root hands it to data.NewSeeder after [Service.Seed].
func (s *Service) LabelSeed() data.Seed { return labelSeed{} }
