package announcement

// LockNamespaceRequest is the first key of the transaction advisory lock on an idempotency request key
// (LockRequestKey). The lock registry owns the meaning: .agents/skills/backend-database/references/queries.md →
// Lock namespace registry.
const LockNamespaceRequest int32 = 7_310_001
