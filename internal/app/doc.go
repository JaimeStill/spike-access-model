// Package app is the composition root. It describes the service as one
// go-core dependency graph, with one file for each architecture layer the
// service has, which defines the layer's nodes in its define function:
//
//   - infrastructure.go: defineInfrastructure, the lifecycle configuration
//     and the services the application is composed on;
//   - domain.go: defineDomain, the domain services, and their /api mount;
//   - admin.go: defineAdmin, the database's administrative service, which
//     has no mount;
//   - reactors.go: defineReactors, the messaging runtime and its relay;
//   - server.go: defineServer, the request edge: the readiness the probes
//     report, the router, and the server;
//   - routes.go: the list of mounts;
//   - middleware.go: the router-level middleware stack, outermost first.
//
// The package exports:
//
//   - [App], the described process, and [New], which describes it and
//     constructs nothing
//   - [Nodes], one handle per node of the graph
//   - [App.Graph] and [App.Nodes], which publish the graph and its handles,
//     so a caller can Observe or Replace a node before Run
//   - [App.Roots], the nodes a Build of the whole service starts from
//   - [Broker], the broker node's value
//   - [App.Run], which builds the graph, runs it under go-core's lifecycle
//     Coordinator until its context ends, and returns the exit code
//
// Nodes start in layer order and drain in reverse. The relay orders itself
// after the schema, so it publishes only once the outbox's migrations are
// applied. The server orders itself after the schema and the reactors group,
// so it is alone in the top layer: it starts after every other node and
// drains first, so in-flight requests complete before what they run on
// closes, and the relay's last pass publishes what they committed while
// they drained. A node that commits events outside a request Uses the
// relay's node, so it drains before the relay.
//
// # The layers
//
// The infrastructure layer holds the lifecycle config, the logger, the
// broker, and three nodes for the database. The broker is go-messaging's NATS
// JetStream provider, which owns the stream SPIKE under the prefix spike; it
// is ready while its connection is up, so a NATS server the service can't
// reach leaves it not ready, and one unreachable at start stops the start.
// The database node is the PostgreSQL pool. The sql node is the data
// package's session over that pool and the pattern catalog, sdk/access's
// patterns included. The access node is sdk/access's store, through which the
// domains add their resources. Both take the form the configuration's access
// block names, so the scope pattern and the store follow nested groups the
// same way. infrastructure.go is the service's only file that imports a
// PostgreSQL provider for the pool and the dialect; admin.go and reactors.go
// import go-messaging's PostgreSQL statements, and internal/schema, which
// lists the migration sets, its migrations. The database is schema-bound: a
// move to another engine changes those files, the migrations, and each
// statement whose header declares it native.
//
// The domain layer has one node for each package under domain/, each emitting
// its commands' events through the messaging runtime's recorder, and the
// management node, sdk/access's Manager. The /api group needs one caller on
// every request, through the caller package's middleware, which hands the
// caller to the handlers and also wraps the group's 404 and 405 answers: a
// request no route matches reaches no group middleware. The probes sit
// outside the group and need no caller. The management routes emit their
// commands' events through the same recorder, under the event prefix followed
// by .access. Beside the domains and the management routes, the group mounts
// the events package's follow route, over the broker's history, authorized by
// the management node; it sits under no timeout, which would end its stream.
//
// The administrative layer holds the schema, go-database's admin service
// over the pool. Its Start applies the pending migrations, go-messaging's
// outbox and inbox set first, then sdk/access's, then the service's own,
// then prepares every statement registered on the sql node, the domains',
// sdk/access's, the seeder's, and go-messaging's, against the live schema,
// so a statement that does not match the schema stops the start. Last, it
// applies the state the configuration names, if any, through the data
// package's seeder, which the layer builds from the domains' seeds and the
// management commands' event kinds, and which emits through the messaging
// runtime's recorder. It is ready only once all pass. Its reset hook commits
// the data package's reset event before a reset seeds. The service mounts no
// /admin route.
//
// The reactors layer holds the messaging runtime, built over the broker and
// go-messaging's PostgreSQL statements, whose recorder the reset, the seed,
// the domains' commands, and the management commands emit through, and the
// relay, which publishes each committed outbox row, oldest first, to the
// broker.
//
// The middleware stack runs RequestID ahead of RequestLogger, so a request's
// record holds its ID, and Recoverer inside both, so a handler's panic is
// logged as the 500 it becomes.
package app
