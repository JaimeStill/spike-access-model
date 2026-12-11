// Package document holds the commands over the service's documents.
//
// The package exports:
//
//   - [Commands], which builds the document command: list, get, create,
//     rename, label list, add, and remove, and share add and remove, one
//     for each route under /api/documents
//   - [CreateDocument] and [RenameDocument], the bodies create and rename
//     send
package document
