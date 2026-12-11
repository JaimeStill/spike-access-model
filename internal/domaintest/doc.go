// Package domaintest holds what the domains' handler tests share: a
// domain's routes over a scripted database, with no listener and no
// PostgreSQL.
//
// The package exports:
//
//   - [Serve], which builds a domain's routes over sqltest's scripted driver
//   - [Send], which records one request's response, and [Caller], who sends it
//   - [Decode], which reads a recorded response's JSON body
//   - [Violation], the response of a breached constraint, and [EngineText]
//     and [Constraint], what it holds that no response body may
//   - [ParentRefused], the response of a resource its parent can't contain
//   - [Events], a sink that holds what a domain's recorder writes, and
//     [Source], the source its recorder stamps
package domaintest
