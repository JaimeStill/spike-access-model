// Package config declares the service's layered configuration.
//
//   - [Config] is the root: the library capability blocks (log, server,
//     database, messaging, nats), the service-owned read policy, access
//     form, and startup seed, and the shutdown timeout.
//     The timeout comes from go-core's lifecycle.Config, embedded by value
//     and untagged, so shutdown_timeout is a top-level key, and
//     Config.Config is the block the composition root hands the lifecycle
//     Coordinator. Its Merge and Finalize delegate to each block's own, and
//     Finalize refuses a server host that isn't a literal loopback IP
//     address, and defaults the messaging source and the nats stream the
//     service owns.
//   - [EventPrefix] is the namespace of the service's event types.
//   - [ReadsConfig] is the service-owned read policy, with its own Merge and
//     Finalize; its Limits method hands the policy to a handler as
//     web.Limits. [ReadsEnv] records the environment-variable names its
//     Finalize read.
//   - [AccessConfig] is the service-owned block that chooses sdk/access's
//     form for nested groups, with its own Merge and Finalize; Finalize
//     refuses a form it doesn't name. [AccessEnv] records the
//     environment-variable name its Finalize read.
//   - [AdminConfig] is the service-owned block that names the startup seed,
//     with its own Merge and Finalize. [AdminEnv] records the
//     environment-variable name its Finalize read.
//   - [Load] reads the layered files, decoding each strictly, and finalizes
//     the result under the service's env prefix.
package config
