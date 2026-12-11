// Package access holds the commands over the service's access management.
//
// The package exports:
//
//   - [Commands], which builds the access command: subject create and list,
//     one for each route under /api/subjects, and group create and list,
//     the same routes for groups alone, and group member list, add, and
//     remove, one for each route under /api/subjects/{group}/members, and
//     grant add, remove, and list, one for each route under /api/grants,
//     and subject label list, add, and remove, one for each route under
//     /api/subjects/{subject}/labels, label-set create and list, one for
//     each route under /api/label-sets, and label create and list, one for
//     each route under /api/labels
//   - [CreateSubject], the body subject create and group create send
//   - [LabelSet], the body label-set create sends
//   - [Label], the body label create sends
package access
