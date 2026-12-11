// Command dataset loads one size of the generated data into a database of
// its own that stays:
//
//	dataset 100k
//	dataset 1m
//
// It reads the service's configuration for the server to reach. The package
// is the process entrypoint and nothing else: main.go derives the signal
// context, makes one call into the composition root, internal/standing, and
// exits with the code it returns.
package main
