// Package caller reads who a request says it is for. The service has no
// login: a request names its caller in a development header, which nothing
// verifies, and the service serves loopback only.
//
// The package's API:
//
//   - [Header]: the request header that holds the caller's ID, and the
//     authentication scheme a 401 names.
//   - [Require]: the middleware that refuses a request without one caller
//     and logs the caller of every other.
//   - [Subject]: the caller, as every domain operation takes it, and
//     [Subject.Raised], the options that raise an event for its command
//     with the [Extension] attribute, its ID.
//   - [From]: the caller of a request Require passed, for its handler.
package caller
