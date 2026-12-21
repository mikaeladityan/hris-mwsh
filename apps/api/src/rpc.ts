// Stable RPC surface for the frontend. Type-only re-export — importing this
// pulls NO runtime code (no Bun.serve, no Prisma) into the consumer.
export type { AppType } from "./app.js";
