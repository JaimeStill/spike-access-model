package accessweb

import (
	"context"
	"uuid"

	"github.com/standards-lab/sqlate"
	"github.com/standards-lab/sqlate/query"

	"github.com/JaimeStill/spike-access-model/sdk/access"
)

// Manager is every management command and list the routes serve, the
// service-wide authority check, which a service's own routes that need
// management authority, such as an event follow, run alone, and the share
// commands, which a service's own routes for a resource run. A command
// runs in the transaction the route opens for it, and a list in the
// read-only one the route opens for it; caller is the ID the route's caller
// function returned. A command refuses a caller who may not manage with
// access.ErrRefused before it reads anything else, and reports a conflict
// with sdk/access's error for it; a list gives a caller who may not read it
// an empty page.
type Manager interface {
	// CreateSubject creates a subject of kind under an ID it generates
	// and returns it; a kind it doesn't know is access.ErrKindRefused.
	CreateSubject(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, kind access.Kind) (access.Subject, error)
	// Subjects returns one page of the subjects caller may list; a read
	// it refuses unwraps to query.ErrDirectives.
	Subjects(ctx context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Subject], error)
	// AddMembership makes a subject a member of a group; a group or a
	// member that doesn't exist, a group that isn't one, a membership
	// the group already has, and a cycle are each sdk/access's conflict.
	AddMembership(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, membership access.Membership) error
	// RemoveMembership removes a subject from a group; a membership the
	// group doesn't have is access.ErrMembershipMissing.
	RemoveMembership(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, membership access.Membership) error
	// Members returns one page of group's direct members caller may
	// list; a read it refuses unwraps to query.ErrDirectives.
	Members(ctx context.Context, s sqlate.Session, caller, group uuid.UUID, read access.Read) (query.Collection[access.Subject], error)
	// AddGrant adds a grant, refusing a caller who may not manage its
	// resource, or the service when it is service-wide, with
	// access.ErrRefused; a subject, a role, or a resource that doesn't
	// exist, a grant on the service resource, and a grant the subject
	// already holds are each sdk/access's conflict.
	AddGrant(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, grant access.Grant) error
	// RemoveGrant removes a grant, authorized as AddGrant is; a grant the
	// subject doesn't hold is access.ErrGrantMissing.
	RemoveGrant(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, grant access.Grant) error
	// Grants returns one page of the grants caller may manage; a read it
	// refuses unwraps to query.ErrDirectives.
	Grants(ctx context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Grant], error)
	// AddLabelSet adds a label set; a name it refuses is
	// access.ErrNameRefused, a mode it doesn't know is
	// access.ErrModeRefused, and a name in use is access.ErrLabelSetExists.
	AddLabelSet(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, set access.LabelSet) error
	// AddLabel adds a label to a set; a name it refuses is
	// access.ErrNameRefused, and a set that doesn't exist and a name in
	// use are each sdk/access's conflict.
	AddLabel(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, label access.Label) error
	// AddSubjectLabel gives a label to a subject; a name it refuses is
	// access.ErrNameRefused, and a subject or a label that doesn't exist
	// and a label the subject already holds are each sdk/access's
	// conflict.
	AddSubjectLabel(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, label access.SubjectLabel) error
	// RemoveSubjectLabel takes a label from a subject; a name it refuses
	// is access.ErrNameRefused, and a label the subject doesn't hold is
	// access.ErrSubjectLabelMissing.
	RemoveSubjectLabel(ctx context.Context, tx *sqlate.Tx, caller uuid.UUID, label access.SubjectLabel) error
	// LabelSets returns one page of the label sets caller may list; a
	// read it refuses unwraps to query.ErrDirectives.
	LabelSets(ctx context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.LabelSet], error)
	// Labels returns one page of the labels caller may list; a read it
	// refuses unwraps to query.ErrDirectives.
	Labels(ctx context.Context, s sqlate.Session, caller uuid.UUID, read access.Read) (query.Collection[access.Label], error)
	// SubjectLabels returns one page of the labels subject holds
	// directly that caller may list; a read it refuses unwraps to
	// query.ErrDirectives.
	SubjectLabels(ctx context.Context, s sqlate.Session, caller, subject uuid.UUID, read access.Read) (query.Collection[access.Label], error)
	// Share gives subject role on resource, refusing a caller who
	// doesn't hold the share capability on the resource, and a resource
	// that doesn't exist, with access.ErrRefused; then a role outside the
	// shareable roles is access.ErrRoleRefused, and a subject that
	// doesn't exist and a grant the subject already holds are each
	// sdk/access's conflict.
	Share(ctx context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error
	// Revoke takes role on resource from subject, whoever gave it,
	// authorized as Share is and refusing a role as Share does; a grant
	// the subject doesn't hold is access.ErrGrantMissing.
	Revoke(ctx context.Context, tx *sqlate.Tx, caller, subject uuid.UUID, role string, resource uuid.UUID) error
	// AuthorizeService refuses a caller who doesn't hold the management
	// capability service-wide with access.ErrRefused, and writes nothing.
	AuthorizeService(ctx context.Context, s sqlate.Session, caller uuid.UUID) error
}

var _ Manager = (*access.Manager)(nil)
