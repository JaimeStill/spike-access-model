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
//   - [Store], built by [New]: adds rows in the caller's transaction with
//     [Store.AddSubject], [Store.AddResource], [Store.AddGrant], and
//     [Store.AddMembership], removes a membership with
//     [Store.RemoveMembership], and checks its statements against the live
//     schema with [Store.Verify].
//   - [Subject], with its [Kind], [Human], [Machine], or [Group]: who holds
//     grants.
//   - [Resource]: what a grant applies to.
//   - [Grant]: one subject's role on one resource, or service-wide.
//   - [Membership]: one subject's place in one group, which may itself be
//     a group's.
//   - [ErrSubjectExists] and [ErrResourceExists]: an ID already in use.
//   - [ErrParentRefused]: a parent that can't contain the resource.
//   - [ErrGroupRefused]: a membership in what isn't a group.
//   - [ErrCycleRefused]: a membership that would make a group contain
//     itself.
//   - [ErrSubjectMissing], [ErrRoleMissing], and [ErrResourceMissing]: a
//     grant or a membership that names what doesn't exist.
//
// # The decision
//
// A subject holds a capability on a resource when one of its grants, or of
// the grants of a group it is a member of, directly or through groups
// nested in groups at any depth, has a role with that capability, and the
// grant is service-wide, on the resource itself, or on the resource's
// parent or any ancestor of that parent. A subject's kind plays no part,
// and an ID with no subject holds nothing.
//
// A statement applies the decision by including the scope pattern as a
// subquery over its own ID column:
//
//	WHERE id IN ({{> access.scope}})
//
// The statement then takes two more parameters: access_subject, the
// subject's UUID, and access_capability, the capability's name.
package access
