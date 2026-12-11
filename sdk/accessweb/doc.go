// Package accessweb serves sdk/access's management over HTTP: a route group
// any service built on go-web-sdk mounts, over a [Manager] it declares and
// sdk/access's Manager satisfies. It imports sdk/access, go-web-sdk,
// sqlate, and the standard library, and nothing of the service that mounts
// it.
//
// The package's API:
//
//   - [Manager]: the management commands and lists the routes consume,
//     and the service-wide authority check.
//   - [Routes]: the route groups' inputs, whose [Routes.Groups] builds
//     them.
//   - [CreateSubject]: the subject create's body.
//   - [Subject]: a subject as the routes present it, in the subject list
//     and a group's member list.
//   - [Grant]: a grant as the routes present it, in the grant list.
//   - [LabelSet]: a label set as the routes take and present it, in its
//     create and its list.
//   - [Label]: a label as the routes take and present it, in its create,
//     the label list, and a subject's label list.
//
// # Statuses
//
// The groups answer a refused management command with 403, except a grant
// command that names a resource, which answers 404, so a caller who may not
// manage the resource can't learn that it exists. A conflict, which only
// a caller who may manage ever gets, is a 409. A list a caller may not
// read is an empty page with a total of 0. A body, a query, a subject's
// kind, a label set's mode, a label set's or a label's name, or a path ID
// the routes can't take is a 400, and a database that can't be reached is
// a 503.
package accessweb
