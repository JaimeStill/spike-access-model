// Package access decides authorization in the database of the service that
// uses it: who holds which role on which resource, and the SQL predicate
// that selects the resources a subject's grants reach. It imports the
// standard library and sqlate alone, and its tables reference none of the
// service's.
//
// The package's API:
//
//   - [Migrations]: the tables' migration set, recorded in [Table].
//   - [Patterns]: the pattern source a service registers in its catalog,
//     under [Namespace]. Its one pattern, scope, is the predicate.
//   - [Form], [Recursive] or [Closure]: how nested groups are followed,
//     given to both [Patterns] and [New].
//   - [ServiceResource]: the ID of the service resource, which stands for
//     the whole service.
//   - [Manager], built by [NewManager] over a Store, the management
//     capability's name, the share capability's name, and the shareable
//     roles: the management commands,
//     [Manager.CreateSubject], [Manager.AddMembership],
//     [Manager.RemoveMembership], [Manager.AddGrant],
//     [Manager.RemoveGrant], [Manager.AddLabelSet], [Manager.AddLabel],
//     [Manager.AddSubjectLabel], and [Manager.RemoveSubjectLabel], and
//     lists, [Manager.Subjects], [Manager.Members], [Manager.Grants],
//     [Manager.LabelSets], [Manager.Labels], and [Manager.SubjectLabels],
//     each authorized by the scope pattern,
//     [Manager.AuthorizeService], the service-wide authority check alone,
//     and the share commands, [Manager.Share] and [Manager.Revoke].
//   - [Read]: one page of a management list.
//   - [Store], built by [New]: adds rows in the caller's transaction with
//     [Store.AddSubject], [Store.AddResource], [Store.AddGrant],
//     [Store.AddMembership], [Store.AddLabelSet], [Store.AddLabel],
//     [Store.AddSubjectLabel], and [Store.AddResourceLabel], removes them
//     with [Store.RemoveGrant], [Store.RemoveMembership], and
//     [Store.RemoveSubjectLabel], and checks its statements against the
//     live schema with [Store.Verify].
//   - [Subject], with its [Kind], [Human], [Machine], or [Group]: who holds
//     grants.
//   - [Resource]: what a grant applies to.
//   - [Grant]: one subject's role on one resource, or service-wide.
//   - [Membership]: one subject's place in one group, which may itself be
//     a group's.
//   - [LabelSet], with its [Mode], [All] or [Any]: a named set of labels.
//   - [Label]: one label in one set.
//   - [SubjectLabel]: one subject's label.
//   - [ResourceLabel]: one label on one resource.
//   - [ErrSubjectExists] and [ErrResourceExists]: an ID already in use.
//   - [ErrLabelSetExists] and [ErrLabelExists]: a name already in use.
//   - [ErrSubjectLabelExists] and [ErrResourceLabelExists]: a label the
//     subject already holds or the resource already includes.
//   - [ErrGrantExists] and [ErrMembershipExists]: a grant the subject
//     already holds, or a membership the group already has.
//   - [ErrGrantMissing], [ErrMembershipMissing], and
//     [ErrSubjectLabelMissing]: the removal of a grant, a membership, or a
//     subject's label that isn't there.
//   - [ErrParentRefused]: a parent that can't contain the resource.
//   - [ErrGroupRefused]: a membership in what isn't a group.
//   - [ErrCycleRefused]: a membership that would make a group contain
//     itself.
//   - [ErrSubjectMissing], [ErrRoleMissing], and [ErrResourceMissing]: a
//     grant, a membership, or a label that names what doesn't exist.
//   - [ErrModeRefused]: a label set whose mode is neither all nor any.
//   - [ErrNameRefused]: a label set's or a label's name that can't be
//     stored as text and name one path segment.
//   - [ErrLabelSetMissing] and [ErrLabelMissing]: a label, or a subject's
//     or a resource's label, that names what doesn't exist.
//   - [ErrKindRefused]: a subject whose kind is none of the three.
//   - [ErrTargetRefused]: a grant or a label on the service resource.
//   - [ErrRoleRefused]: a share or a revoke of a role outside the
//     shareable roles.
//   - [ErrRefused]: a management or a share command the caller may not
//     run.
//
// # The decision
//
// A subject holds a capability on a resource when one of its grants, or of
// the grants of a group it is a member of, directly or through groups
// nested in groups at any depth, has a role with that capability, and the
// grant is service-wide, on the resource itself, or on the resource's
// parent or any ancestor of that parent, and the subject passes every
// label set present on the resource. A subject holds its own labels and
// those of every group it is a member of at any depth. It passes an [All]
// set when it holds every label the resource includes from the set, and an
// [Any] set when it holds at least one of them. A resource with no labels
// blocks no one, and a resource's labels block nothing beneath it. A
// subject's kind plays no part, and an ID with no subject holds nothing.
//
// A statement applies the decision by including the scope pattern as a
// subquery over its own ID column:
//
//	WHERE id IN ({{> access.scope}})
//
// The statement then takes two more parameters: access_subject, the
// subject's UUID, and access_capability, the capability's name.
//
// # Management
//
// What isn't a resource, such as the subjects, the label sets, the labels,
// and the labels subjects hold, is managed service-wide: a [Manager] tests
// the scope pattern on [ServiceResource] under the management capability,
// which the service names and its role grants service-wide. A grant on a
// resource is managed on the resource: a [Manager] tests the scope pattern
// on the resource under the same capability, so a grant of it on a
// container lets its holder grant anything beneath the container, the
// management capability's own role included. [Manager.Grants] shows a
// caller the grants on what it manages, and the service-wide grants when
// it manages service-wide.
//
// # Sharing
//
// [Manager.Share] and [Manager.Revoke] give and take a grant on one
// resource, a container or not. A [Manager] tests the scope pattern
// on the resource under the share capability, which the service names, so
// a grant of it on a container lets its holder share anything beneath the
// container. A sharer gives and takes only the shareable roles the service
// names, and takes a grant of one whoever gave it.
//
// The package names no capability or role of its own.
package access
