// Package integration is the service's integration tier: the harness that
// runs the composed service as the binary and drives it through its
// production seams, and, under the integration build tag, the suite that
// asserts the service's behavior through its API. The harness is built on
// the SDKs' test toolkits, go-core's processtest and go-web-sdk's webtest;
// nothing in the runtime exists for the tests' sake.
//
//   - [Main] is the suite's TestMain: it builds cmd/server once per run.
//   - [Database] makes a throwaway database on the server [DSNEnv] names;
//     [DatabasePrefix] begins its name.
//   - [NATSEnv] names the NATS server every service process connects to.
//   - [Options] holds the database one service process runs on and the
//     APP_* overrides it adds.
//   - [Start] runs the service on a reserved port and returns once it is
//     live; [Launch] returns without waiting, and [Service.Ready] waits.
//   - [Run] runs the service once to its exit and returns its stdout,
//     stderr, and exit code apart, for a case whose service exits on its
//     own.
//   - [Service] is one running process: [Service.URL] and
//     [Service.Client] reach it, and the embedded processtest.Process stops
//     it and reads its output and exit code.
//   - [Service.Warden] runs the CLI, tools/warden, once against it, and
//     [Service.Follow] runs its events command until it prints the line a
//     test waits for.
//   - [LoadDataset] runs the dataset command once, and [StartDataset] returns
//     its [DatasetRun] while it loads, to kill or wait for. [Standing]
//     reaches a database the command names.
//   - [HoldAt] makes a [Gate], a relay to the PostgreSQL server that stops a
//     load at a chosen message.
//   - [Serve] runs the service without the race detector as a [Server], whose
//     requests may each take [PageTimeout], and [Loaded] reaches a database a
//     load left on the server [StandingEnv] names.
//
// The harness is untagged, so the check's build compiles it. The suite files
// have the integration tag, and the files of a second suite have the standing
// tag: it proves the lists over the two full-size databases, which it reads
// and leaves as they were. A file both suites use has either tag.
package integration
