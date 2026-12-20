package handlers

// Sessions and Keys name the one kind of caller a guard admits (A17). A
// guard says which by its Callers method, and a type can't have two methods
// of that name, so no guard admits both: staff and other people sign in with
// a session, a program calls with an API key, and each comes in through a
// guard of its own.
type (
	// Sessions is the kind of a guard that admits signed-in people only.
	Sessions struct{}
	// Keys is the kind of a guard that admits API keys only.
	Keys struct{}
)

// SessionGuard is a Guard that admits sessions and never an API key (A17).
// The routes generator asks for one where an OpenAPI document's operations
// list an HTTP bearer scheme, so a document that says "sessions" can only be
// mounted on a guard that admits them alone.
type SessionGuard interface {
	Guard
	Callers() Sessions
}

// KeyGuard is a Guard that admits API keys and never a session (A17). The
// routes generator asks for one where an OpenAPI document's operations list
// an API key scheme.
type KeyGuard interface {
	Guard
	Callers() Keys
}
