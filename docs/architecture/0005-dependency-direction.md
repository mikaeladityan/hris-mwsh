# 0005 Dependency direction and injection

Status: Accepted (2026-11-05); superseded by [ADR 0031](0031-go-api.md) on 2026-12-21. History only.

## Context

Generic guidance for Hono and other light frameworks applies Clean or Hexagonal Architecture:
a repository port per module, an adapter class for Prisma, use-case classes with constructor
injection, a composition root per module, and an `index.ts` as the module's public API. Coding
agents propose this layout by default. In this repo it fails `check:arch` (N1, N2, N2b) and the
rules A01, A05, A06, A07, and G10.

The repo already applies dependency injection (DI) and dependency inversion (DIP) in a lighter
form. Before this record, the reasons were spread over several rules. This record maps each
DI and DIP term to the form this repo uses, so that agents and reviewers read one answer.

## Decision

This repo keeps functional services and injects dependencies as function parameters. Use this table
when a design, a plan, or a review mentions a DI or DIP term.

| Term | Generic form | Repo form | Rule |
|---|---|---|---|
| Inject the database client | Repository constructor takes the client | Service function takes `db: Prisma.TransactionClient = prisma` when a caller may pass its transaction | A05 |
| Transaction boundary | Unit of work; repositories bound to one transaction | The caller opens `prisma.$transaction(async (tx) => …)` and passes `tx` to every helper. `check:conventions` R011 rejects a missing `tx` | D03, A05 |
| Repository port | `UserRepository` interface + Prisma adapter | None. The service is the data-access layer. Tests use the real test Postgres | A05, T04 |
| External IO port | Interface + adapter class | A small module in `src/lib/` (`s3.ts`, `google-sheets.ts`). Tests replace it with `spyOn` | A07 |
| Composition root | Bootstrap code creates and wires every object | Singletons only in `src/config/`. Routes mount in their parent route or in `app.routes.ts` | A06 |
| Module public API | `index.ts` barrel per module | No barrel. A feature never imports another feature's service; shared code goes to `src/lib/` or `@hris/shared` | A02, G10 |
| Dependency direction | infrastructure → application → domain | route → controller → service → schema; `src/lib/` never imports `src/modules/`; no cycles | A03, A04, A08 |
| Request scope | Container resolves per-request objects | The controller reads the actor from the Hono context and passes it as a plain argument | A04 |

```mermaid
flowchart LR
    route["route<br/>validate + requirePerm"] --> controller["controller"]
    controller --> service["service<br/>(data access)"]
    service --> schema["schema<br/>(@hris/shared re-export)"]
    service --> config["src/config<br/>prisma, redisClient"]
    service --> lib["src/lib<br/>s3, google-sheets, errors"]
    lib -.->|never| service
```

An interface is allowed when two or more implementations exist in production code, for
example two providers of one capability chosen at runtime. A test double is not a second
implementation, because `spyOn` covers it. Put a business-agnostic interface in `src/lib/`.
Choose the implementation in `src/config/` or in the caller, never through a container.

## Consequences

- Service tests run against the test Postgres. They are slower than tests with a fake
  repository, but they prove the SQL, the constraints, and the locks.
- A change of ORM changes every service. ADR 0001 selects Prisma, and no replacement is planned.
- A default `db = prisma` compiles when a caller forgets `tx`. Then the write runs outside the
  transaction. R011 checks the calls inside a `$transaction` callback. It resolves each callee
  through the type checker, which adds about 3 seconds to `check:conventions`.
- R011 follows a type alias of `TransactionClient` and a local alias of `prisma`
  (`const client = prisma`), up to five alias steps. It does not follow the client through an object property or a
  function return value.
- R011 does not check a helper that receives `db` and forgets to forward it to the next helper.
  The code review checks these cases (D03).

## Revisit when

- A capability gets a second production implementation, for example a second storage provider.
- A module moves into its own package or service, and needs a stable public API.
- The service test suite becomes the bottleneck of CI, and fake repositories would cut the time.
