// Package app is the composition root. [New] describes the program's
// dependencies as one go-core graph and builds the command tree on
// go-cli-sdk over it; [App.Run] runs that tree, as a go-cli-sdk
// cli.Program, on the process arguments. Each architecture layer has one
// file:
//
//   - app.go: [App], [New], and [Nodes], which call the layer files'
//     define and mount functions in layer order, lowest first;
//   - infrastructure.go: defineInfrastructure, the lifecycle configuration,
//     the root flags' settings, and the client to the service;
//   - domain.go: mountDomain, which mounts each domain package's commands
//     over the client, with one root.Add call per domain. The domains have
//     no nodes of their own;
//   - version.go: the version command, which declares no nodes and prints
//     the main module's version, or (devel) when the binary carries none, as
//     under go test.
//
// envPrefix, in infrastructure.go, is the single constant every WARDEN_
// variable name derives from. The service's address and the caller each
// come from a root flag, --base and --as, or else from WARDEN_BASE and
// WARDEN_AS. A malformed flag is a usage error on any command, found before
// anything is built. A variable is read, and a missing caller reported, in
// the setting's node, so only a command that sends a request needs a
// caller, and it fails before it sends anything.
//
// A command declares the nodes it needs with Use; the dispatcher builds
// them, with the lifecycle configuration node, only when the command runs.
// A run that builds nothing, such as help, a usage error, or version, reads
// no configuration.
//
// The App publishes its composition: [App.Graph], [App.Nodes], and
// [App.Root] return the graph, a handle on each of its nodes, and the
// command tree. The program itself never calls them; they are for a caller
// that observes what a run builds, Replaces a node's constructor with a
// substitute, or adds a command over the nodes, before the App runs.
package app
