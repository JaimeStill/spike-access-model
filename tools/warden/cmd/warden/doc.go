// Command warden calls the service's API, one command per route, as the
// caller it is given:
//
//	warden --as <uuid> unit create --name Acme
//	warden --as <uuid> document list --unit <uuid> --size 10
//	warden --as <uuid> document rename <uuid> --version 1 --title Plan
//	warden --as <uuid> document label add <uuid> hr
//	warden --as <uuid> document share add <uuid> <uuid> reader
//
// --as, or WARDEN_AS, is the caller's UUID, and --base, or WARDEN_BASE, is
// the service's address. The package is the process entrypoint and nothing
// else: main.go derives the signal context, makes one call into the
// composition root, internal/app, and exits with the code it returns.
package main
