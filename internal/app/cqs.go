// Package app holds the application-layer use cases — hiding and revealing a
// secret — expressed as CQS command/query handlers over the lib crypto and
// steganography primitives.
//
// All I/O (flag parsing, seed prompting, reading/writing files) stays in the
// cmd adapter; a handler takes in-memory inputs and returns a value object, so
// the use cases are unit-testable without a terminal or filesystem. There are
// deliberately no domain events and no message bus: this is a two-operation,
// synchronous CLI, so the routing/event machinery those imply would be
// ceremony without payoff.
package app

import "context"

// Command marks a state-changing request. Unlike a Query it may have side
// effects; unlike an event-sourced command it produces no domain events.
//
// Command and Query use distinct marker methods (rather than a shared Name)
// on purpose, so the two can't be used interchangeably where one is expected.
type Command interface{ CommandName() string }

// Query marks a read-only request that must not mutate observable state.
type Query interface{ QueryName() string }

// CommandHandler executes a Command and returns its typed result R. A pure CQS
// command would return only an error, but hide must hand back the stego image
// it produced, so the result is typed rather than void.
type CommandHandler[C Command, R any] interface {
	Handle(ctx context.Context, cmd C) (R, error)
}

// QueryHandler answers a Query, returning its typed result R.
type QueryHandler[Q Query, R any] interface {
	Handle(ctx context.Context, query Q) (R, error)
}
