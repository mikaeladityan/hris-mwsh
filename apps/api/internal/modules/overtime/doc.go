// Package overtime is the overtime module: overtime orders, realization, HR verification, and holiday work
// (docs/modules/overtime/).
//
// The contract of the module is locked in packages/contract/openapi/ (plan task T14). The package holds the store layer
// (queries.sql, store/), the order, lifecycle, verification, and holiday work services, the read side of the routes
// (service_read*.go), and the 15 routes with their handlers (routes.go, handler*.go; plan task T61). internal/app mounts
// the module in the wiring task T67.
package overtime
