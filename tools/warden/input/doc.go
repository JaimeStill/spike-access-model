// Package input reads what the domains' commands are given: their IDs,
// names, titles, and labels, and the list commands' flags. A command calls
// it from its Validate, so input it refuses is a usage error and sends
// nothing.
//
// The package exports:
//
//   - [ID], which parses a UUID
//   - [Text], which checks a name or a title against the service's rule
//   - [Label], which checks a label's name against the service's rule
//   - [ReadFlags], the flags every list command takes, with [ReadFlags.Bind]
//     and [ReadFlags.Query]
package input
