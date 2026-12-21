// Package modules is the parent of the feature modules (ADR 0031 §2).
//
// Each feature lives in its own subpackage, internal/modules/<module>, and exposes one Register
// function that mounts its routes on a given mux with given dependencies. A module test mounts
// the module on a test mux; cmd/api mounts all modules. A module never imports another module:
// shared code moves to internal/platform. This package holds no code.
package modules
