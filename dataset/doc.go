// Package dataset generates the documents, units, subjects, grants,
// memberships, and labels that the service's lists are proven and measured
// on. Its rows are plain base facts in its own types, for any loader or
// evaluator to consume. It imports the standard library alone, so an
// evaluator built on it shares nothing with sdk/access, and it uses no
// database.
//
// The package's API:
//
//   - [Generate]: one [Size] of the data from a seed, as a [Dataset].
//     [Seed] is the seed every consumer shares.
//   - [Size]: [Docs2K], [Docs20K], [Docs100K], or [Docs1M].
//   - [Dataset]: the rows, with [Dataset.Readers] and [Dataset.Reader]
//     naming the subjects to read as, and [Dataset.Nesting] and
//     [Dataset.Chain] naming the groups to nest.
//   - [Reader]: a named subject, under one of the names [NoGrants],
//     [OneDocument], [HeavyRecipient], [SmallUnit], [LargeUnit],
//     [LargestOrganization], [OverlappingGrants], [MachineUnit],
//     [OneGroup], [NestedGroup], [ManyGroups], [LabelsHeld],
//     [LabelsMissing], [ServiceReader], [ServiceOperator], and
//     [ServiceAdministrator].
//   - [Unit] and [Document]: what is read.
//   - [Subject], with its [Kind], [Human], [Machine], or [Group]: who holds
//     grants.
//   - [Grant] and [Membership]: how a subject reaches what it reads.
//   - [LabelSet], with its [Mode], [All] or [Any], and [Label]: the labels.
//   - [SubjectLabel] and [ResourceLabel]: who holds a label, and which
//     document includes one.
package dataset
