// Package accessweb serves sdk/access's management over HTTP: a route group
// any service built on go-web-sdk mounts, over a [Manager] it declares and
// sdk/access's Manager satisfies. It imports sdk/access, go-web-sdk,
// sqlate, and the standard library, and nothing of the service that mounts
// it.
//
// The package's API:
//
//   - [Manager]: the management commands and lists the routes consume.
//   - [Routes]: the route groups' inputs, whose [Routes.Groups] builds
//     them.
//   - [CreateSubject]: the subject create's body.
//   - [Subject]: a subject as the routes present it, in the subject list
//     and a group's member list.
//
// # Statuses
//
// The groups answer a refused management command with 403 and a conflict,
// which a caller who may manage alone ever gets, with 409. A list a caller
// may not read is an empty page with a total of 0. A body, a query, a
// subject's kind, or a path ID the routes can't take is a 400, and a
// database that can't be reached is a 503.
package accessweb
