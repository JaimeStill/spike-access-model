// Package events serves the service's event stream to a listening client:
// the follow route, which relays the JetStream stream the service owns over
// server-sent events under web-app-sdk's event wire contract, each event a
// CloudEvents 1.0 JSON-format document (go-core's event.EncodeJSON) whose id
// is the cursor a client resumes from. It reads the stream through
// go-messaging's History and leaves who may follow to an [Authority], so it
// imports sdk/access for its refusal alone.
//
// The package's API:
//
//   - [Routes]: the follow route's inputs, whose [Routes.Group] builds it,
//     GET /access-events.
//   - [Authority]: the service-wide management check a follow needs.
//   - [ProblemUnknownCursor]: the problem type of a refused cursor.
//   - [ErrValidation]: a refused type; [ErrUnknownCursor]: a refused
//     cursor; [ErrNotReady]: a stream that cannot be described.
package events
