package access

import (
	"errors"
	"fmt"

	"github.com/standards-lab/sqlate"
)

var (
	// ErrSubjectExists reports a subject whose ID another already has.
	ErrSubjectExists = errors.New("a subject with that ID already exists")

	// ErrResourceExists reports a resource whose ID another already has.
	ErrResourceExists = errors.New("a resource with that ID already exists")

	// ErrParentRefused reports a parent that does not exist, can't contain
	// other resources, or is the resource itself.
	ErrParentRefused = errors.New("the parent does not exist or can't contain other resources")

	// ErrSubjectMissing reports a grant to, a membership of, or a label
	// given to a subject that does not exist.
	ErrSubjectMissing = errors.New("the subject does not exist")

	// ErrRoleMissing reports a grant of a role that does not exist.
	ErrRoleMissing = errors.New("the role does not exist")

	// ErrGroupRefused reports a membership in a subject that does not exist
	// or is not a group.
	ErrGroupRefused = errors.New("the group does not exist or is not a group")

	// ErrCycleRefused reports a membership that would make a group contain
	// itself, directly or through other groups.
	ErrCycleRefused = errors.New("the membership would make a group contain itself")

	// ErrResourceMissing reports a grant on, or a label put on, a resource
	// that does not exist.
	ErrResourceMissing = errors.New("the resource does not exist")

	// ErrModeRefused reports a label set whose mode is neither [All] nor
	// [Any].
	ErrModeRefused = errors.New("the label set's mode is neither all nor any")

	// ErrLabelSetMissing reports a label in a set that does not exist.
	ErrLabelSetMissing = errors.New("the label set does not exist")

	// ErrLabelMissing reports a label, given to a subject or put on a
	// resource, that does not exist.
	ErrLabelMissing = errors.New("the label does not exist")

	// ErrLabelSetExists reports a label set whose name another already has.
	ErrLabelSetExists = errors.New("a label set with that name already exists")

	// ErrLabelExists reports a label whose name another already has, in
	// any set.
	ErrLabelExists = errors.New("a label with that name already exists")

	// ErrSubjectLabelExists reports a label given to a subject that
	// already holds it.
	ErrSubjectLabelExists = errors.New("the subject already holds the label")

	// ErrResourceLabelExists reports a label put on a resource that
	// already includes it.
	ErrResourceLabelExists = errors.New("the resource already includes the label")

	// ErrGrantExists reports a grant the subject already holds.
	ErrGrantExists = errors.New("the subject already holds the grant")

	// ErrGrantMissing reports the removal of a grant the subject does not
	// hold.
	ErrGrantMissing = errors.New("the subject does not hold the grant")

	// ErrMembershipExists reports a membership a group already has.
	ErrMembershipExists = errors.New("the subject is already a member of the group")

	// ErrMembershipMissing reports the removal of a membership a group
	// does not have.
	ErrMembershipMissing = errors.New("the subject is not a member of the group")

	// ErrSubjectLabelMissing reports the removal of a label the subject
	// does not hold.
	ErrSubjectLabelMissing = errors.New("the subject does not hold the label")

	// ErrNameRefused reports a label set's or a label's name that is
	// blank, ".", or "..", longer than 200 characters, or not UTF-8, or
	// that holds a control character or U+FFFD, so it can't be stored as
	// text and name one path segment.
	ErrNameRefused = errors.New(`the name must not be blank, ".", or "..", must be at most 200 characters, and must be UTF-8 without a control character or U+FFFD`)

	// ErrKindRefused reports a subject whose kind is neither [Human],
	// [Machine], nor [Group].
	ErrKindRefused = errors.New("the subject's kind is neither human, machine, nor group")

	// ErrTargetRefused reports a grant on, or a label put on, the service
	// resource, [ServiceResource], which takes neither.
	ErrTargetRefused = errors.New("the service resource takes no grant and no label")

	// ErrRoleRefused reports a share or a revoke of a role outside the
	// shareable roles the service names, a role that does not exist
	// included.
	ErrRoleRefused = errors.New("the role is not one a sharer may give or take")

	// ErrRefused reports a management or a share command from a caller
	// that does not hold the management or the share capability where the
	// command needs it.
	ErrRefused = errors.New("the caller may not manage access")
)

var refusals = map[string]error{
	"access_pk_subject":                  ErrSubjectExists,
	"access_pk_resource":                 ErrResourceExists,
	"access_uq_resource_container":       ErrResourceExists,
	"access_uq_resource_parent":          ErrResourceExists,
	"access_fk_resource_parent":          ErrParentRefused,
	"access_cc_resource_parent_not_self": ErrParentRefused,
	"access_uq_grant":                    ErrGrantExists,
	"access_fk_grant_subject":            ErrSubjectMissing,
	"access_fk_grant_role":               ErrRoleMissing,
	"access_fk_grant_resource":           ErrResourceMissing,
	"access_pk_membership":               ErrMembershipExists,
	"access_fk_membership_group":         ErrGroupRefused,
	"access_fk_membership_member":        ErrSubjectMissing,
	"access_pk_label_set":                ErrLabelSetExists,
	"access_cc_label_set_mode":           ErrModeRefused,
	"access_pk_label":                    ErrLabelExists,
	"access_fk_label_set":                ErrLabelSetMissing,
	"access_pk_subject_label":            ErrSubjectLabelExists,
	"access_fk_subject_label_subject":    ErrSubjectMissing,
	"access_fk_subject_label_label":      ErrLabelMissing,
	"access_pk_resource_label":           ErrResourceLabelExists,
	"access_fk_resource_label_resource":  ErrResourceMissing,
	"access_fk_resource_label_label":     ErrLabelMissing,
}

func classify(err error) error {
	var violation *sqlate.ConstraintError
	if !errors.As(err, &violation) {
		return err
	}
	if refusal, ok := refusals[violation.Constraint]; ok {
		return fmt.Errorf("%w: %w", refusal, err)
	}
	return err
}
