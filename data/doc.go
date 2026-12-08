// Package data is the service's database as the domains see it: the session
// grouped with the pattern catalog, the migrations, and the translation
// between a request's query and the library's collection read. It sits at
// the root because the domains import it and a root-level package never
// imports internal/*.
//
// The package's API:
//
//   - [Database], built by [New]: the session and the catalog.
//     [Database.Register] records a domain's store, and [Database.Verify]
//     checks every recorded store against the live schema.
//   - [Migrations] and [AppSet]: the service's own migration set.
//   - [Read] and [Paging]: a projection's collection read as a request
//     addressed it, and its outcome in the page envelope's terms.
//   - [Status]: the problem matcher over the libraries' errors.
package data
