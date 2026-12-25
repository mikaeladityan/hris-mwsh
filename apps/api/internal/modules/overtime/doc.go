// Package overtime is the overtime module: overtime orders, realization, HR verification, and holiday work
// (docs/modules/overtime/).
//
// The contract of the module is locked in packages/contract/openapi/ (plan task T14). This package holds the store
// layer so far (queries.sql, store/, service_store.go; plan task T54). It registers no route and has no handler: a route
// is added together with its real handler (docs/ai-development-flow.md §6.2).
package overtime
