// Package document is the document domain: titled documents, each in one
// unit. Titles need not be unique. It is served under /api/documents.
//
// The package's API:
//
//   - [Service], built by [New]: the domain's operations, one per endpoint,
//     and [Service.Seed], its part of the named states.
//   - [Routes]: the route group the composition root mounts.
//   - [Document]: the read shape.
//   - [CreateDocument] and [RenameDocument]: the commands' inputs, which
//     validate themselves.
//   - [Identity]: a command's result.
//   - [ErrValidation]: a command input's rejection, a 400.
//   - [ErrUnitMissing]: a create in a unit that does not exist or in
//     which the caller may not create a document, a 409.
package document
