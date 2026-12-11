// Package accessweb serves sdk/access's management over HTTP: a route group
// any service built on go-web-sdk mounts, over a [Manager] it declares and
// sdk/access's Manager satisfies, and emits each management command's
// event through a recorder the service may pass. It imports sdk/access,
// go-core's event package, go-web-sdk, sqlate, and the standard library,
// and nothing of the service that mounts it.
//
// The package's API:
//
//   - [Manager]: the management commands and lists the routes consume,
//     the service-wide authority check, and the share commands, Share and
//     Revoke, which the service's own routes for a resource run; the
//     groups serve no route for them.
//   - [Routes]: the route groups' inputs, whose [Routes.Groups] builds
//     them.
//   - [Recorder]: the recorder the groups emit through.
//   - [Kinds], built by [DefineKinds]: the management commands' event
//     kinds under one prefix, which the groups raise and a service's seed
//     raises for the rows it adds.
//   - [RaiseGrant]: the construction of a grant's event, which the grant
//     routes and a service's own share and revoke routes raise through.
//   - [CreateSubject]: the subject create's body.
//   - [Subject]: a subject as the routes present it, in the subject list,
//     a group's member list, and the create's event.
//   - [Grant]: a grant as the routes present it, in the grant list and a
//     grant's events.
//   - [LabelSet]: a label set as the routes take and present it, in its
//     create, its list, and the create's event.
//   - [Label]: a label as the routes take and present it, in its create,
//     the label list, a subject's label list, and the create's event.
//   - [Membership]: a membership's events' data.
//   - [HeldLabel]: a held label's events' data.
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
