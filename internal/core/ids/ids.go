// Package ids gives each kind of identifier its own type, so they cannot be mixed up.
package ids

// RunUID identifies one play of a problem in our own records. The city's run id
// (such as "R-1") is not enough: a new Test Runner container starts at R-1 again.
type RunUID string
