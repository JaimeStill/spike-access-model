// Command server runs the service. The package is the process entrypoint and
// nothing else: main.go derives the signal context, loads the configuration,
// hands both to the composition root, internal/app, and exits with the code
// its Run returns.
package main
