// Package api sends requests to the service's HTTP API as one caller.
//
// The package exports:
//
//   - [Client], bound to the service's address and the caller, and [New],
//     which builds one
//   - [Client.Get], [Client.Create], [Client.Replace], [Client.Put], and
//     [Client.Delete], the five kinds of request the service takes
//   - [Identity], what a create or a replace returns
//   - [Refusal], the error of a request the service refused
//   - [CallerHeader], the request header that names the caller
package api
