// Package unit is the unit domain: the organization's tree of units, each
// with an optional parent and a name unique among its siblings, the roots
// being siblings of each other. It is served under /api/units.
//
// The package's API:
//
//   - [Service], built by [New]: the domain's operations, one per endpoint,
//     and [Service.Seed], its part of the named states.
//   - [Routes]: the route group the composition root mounts.
//   - [Unit]: the read shape.
//   - [CreateUnit]: the create command's input, which validates itself.
//   - [Identity]: a command's result.
//   - [UnitCreated]: the event a create emits, with [UnitData], and
//     [Recorder], the recorder it emits through.
//   - [ErrValidation]: a command input's rejection, a 400.
//   - [ErrNameTaken] and [ErrParentMissing]: a create the tree refuses, a
//     409, as is a parent under which the caller may not create a unit.
//   - [ErrRootRefused]: a root unit the caller may not create, a 403.
package unit
