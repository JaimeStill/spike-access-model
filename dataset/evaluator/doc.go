// Package evaluator computes the units and documents a subject reads from
// the base facts of a [dataset.Dataset], in the order, filters, and pages
// of the service's lists. It states the access rules a second time, from
// the project's documentation, so that its answers and the service's can
// disagree. It imports dataset and the standard library alone, and it uses
// no database.
//
// The package's API:
//
//   - [Evaluator]: the facts, from [New], with [Evaluator.Units] and
//     [Evaluator.Documents] listing what a subject reads.
//   - [UnitOptions] and [DocumentOptions]: the order and filters of a list,
//     with [Sort] naming one field to sort by.
//   - [List]: the rows, with [List.Page] giving one page.
package evaluator
