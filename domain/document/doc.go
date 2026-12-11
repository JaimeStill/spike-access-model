// Package document is the document domain: titled documents, each in one
// unit. Titles need not be unique. It is served under /api/documents.
//
// The package's API:
//
//   - [Service], built by [New]: the domain's operations, one per endpoint,
//     and [Service.Seed] and [Service.LabelSeed], its parts of the named
//     states.
//   - [Sharer]: the share and revoke commands [Service.Share] and
//     [Service.Revoke] run, sdk/access's Manager, and [ShareCapability],
//     the capability they need on the document. A share and a revoke emit
//     the management routes' grant events, sdk/accessweb's Grant, and
//     answer sdk/access's refusals: 404 for a caller who may not share,
//     403 for a role a sharer may not give, and 409 for a conflict.
//   - [Routes]: the route group the composition root mounts.
//   - [Document]: the read shape, and [Label], a label on a document.
//   - [CreateDocument] and [RenameDocument]: the commands' inputs, which
//     validate themselves.
//   - [Identity]: a command's result.
//   - [DocumentCreated], [DocumentRenamed], [LabelAdded], and
//     [LabelRemoved]: the events the commands emit, with [DocumentData] and
//     [LabelData], and [Recorder], the recorder they emit through.
//   - [ErrValidation]: a command input's rejection, a 400.
//   - [ErrUnitMissing]: a create in a unit that does not exist or in
//     which the caller may not create a document, a 409.
//   - [ErrLabelMissing]: a label that does not exist, put on or taken off a
//     document the caller may label, a 409.
//   - [ErrLabelIncluded] and [ErrLabelNotIncluded]: a label put on a
//     document that already includes it, or taken off one that does not, a
//     409.
package document
