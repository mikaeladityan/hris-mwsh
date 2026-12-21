// Type-only bridge to the generated wire types of `@hris/contract` (ADR 0032 §5).
// A form schema declares the request it builds with `satisfies ContractSchema<"RequestX">`, so a change in
// `openapi.yaml` breaks the form at type check. The import is type-only and goes through the package link
// (`@hris/shared` depends on `@hris/contract`; the contract package has no dependency on shared).
import type { components, paths } from "@hris/contract/api.gen";

export type ContractSchema<K extends keyof components["schemas"]> = components["schemas"][K];

/** The query of one operation, as the generated `parameters.query`. */
export type ContractQuery<P extends keyof paths, M extends keyof paths[P]> =
  NonNullable<paths[P][M]> extends { parameters: { query?: infer Q } } ? NonNullable<Q> : never;
