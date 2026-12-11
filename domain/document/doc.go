// Package document is the document domain: titled documents, each in one
// unit. Titles need not be unique. It is served under /api/documents.
//
// The package's API:
//
//   - [Service], built by [New]: the domain's operations, one per endpoint,
//     and [Service.Seed] and [Service.LabelSeed], its parts of the named
//     states.
//   - [Sharer]: the share and revoke commands [Service.Share] and
//     [Service.Revoke] run, sdk/access's Manager.
//   - [ShareCapability]: the capability a share and a revoke need on the
//     document.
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
