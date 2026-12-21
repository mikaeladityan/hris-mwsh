# HRIS — API

<p align="center">
  Backend service for HRIS. A stateless REST API built with Bun, Hono, and Prisma, featuring PASETO-based authentication and table-driven Role-Based Access Control (RBAC).
</p>

---

## 🚀 Features

- **Blazing Fast**: Powered by [Bun](https://bun.sh) and [Hono](https://hono.dev).
- **Type-Safe ORM**: Database interactions handled securely and cleanly with [Prisma](https://www.prisma.io).
- **Secure Authentication**: Implementation of PASETO v3.local tokens + Refresh Token Rotation.
- **Table-Driven RBAC**: Advanced Role-Based Access Control using divisions, positions, and permission keys.
- **Background Processing**: Reliable background tasks via Redis and BullMQ.
- **Strict Architecture**: Domain-driven directory structure with enforced architectural boundaries (Gate checks).

## 🛠️ Tech Stack

| Layer | Technology | Description |
|---|---|---|
| **Runtime** | [Bun](https://bun.sh) | Lightning-fast JavaScript runtime & package manager |
| **Framework** | [Hono](https://hono.dev) | Ultrafast web framework for the Edges |
| **ORM** | [Prisma](https://www.prisma.io) | Next-generation Node.js and TypeScript ORM |
| **Database** | PostgreSQL | Robust relational database |
| **Cache / Queue** | Redis + BullMQ | Message broker and background job processing |
| **Validation** | [Zod](https://zod.dev) | TypeScript-first schema validation |
| **Authentication** | PASETO | Platform-Agnostic Security Tokens (v3.local) |

## 📋 Prerequisites

Ensure you have the following installed on your machine:

- **[Bun](https://bun.sh)** exact version from root `package.json` → `packageManager` (currently 1.4.5).
- **PostgreSQL** >= 14
- **Redis** >= 7

## 🚀 Quick Start

From the monorepo root, run `bun run check:bun` before installation or quality
gates. If the version differs, install the pinned runtime:

```sh
curl -fsSL https://bun.sh/install | bash -s "bun-v1.4.5"
bun run check:bun
```

CI reads the same `package.json` pin. Root `prepare`/`gate` and API `test`
reject mismatched runtimes before invoking tools or newer test-runner flags.

Follow these steps to get the project up and running locally:

Run every command from the monorepo root. `AGENTS.md` → Local setup has the full list.

1. **Clone the repository:**
   ```sh
   git clone <repository-url> hris
   cd hris
   ```

2. **Set up environment variables:**
   ```sh
   cp apps/api/.env.example apps/api/.env
   # Open apps/api/.env and fill in your database and Redis credentials
   ```

3. **Install dependencies:**
   ```sh
   bun install
   ```

4. **Initialize the database:**
   ```sh
   (cd apps/api && bunx prisma migrate deploy && bunx prisma generate) # also after every pull that changes the schema
   SEED_TARGET_DB=<database name> bun run --cwd apps/api seed # the name must match DATABASE_URL
   ```

5. **Start the API server and the worker:**
   ```sh
   bun run --cwd apps/api dev
   ```
   *The server will be running at `http://localhost:3000`. The `dev` script also starts the worker.*

6. **Start only the background worker (optional):**
   ```sh
   bun run --cwd apps/api worker:dev
   ```

## 📂 Project Structure

The project follows a modular, feature-based architecture to maintain separation of concerns:

```text
src/
├── config/           # Centralized configuration (env, constants)
├── lib/              # Shared utilities (logger, error handling, etc.)
├── middleware/       # Global HTTP middlewares (auth, validation, etc.)
├── modules/          # Feature modules (Domain-Driven)
│   ├── application/  # Core modules (activity-log, master, me, rbac, user)
│   └── auth/         # Authentication and session management
├── queues/           # BullMQ queue definitions and workers
├── test/             # Test setup and architectural tests
├── types/            # Global TypeScript definitions
├── app.ts            # Hono application instance and route registration
├── server.ts         # HTTP Server entry point
└── worker.ts         # Background worker entry point
```

### Module Architecture

Each feature module is completely self-contained with the following layer flow:
1. **Database (`schema.prisma`)**: Define tables and relationships.
2. **Schema & DTO (`*.schema.ts`)**: Zod validation rules and type exports.
3. **Service (`*.service.ts`)**: Core business logic and Prisma calls.
4. **Controller & Routes (`*.controller.ts` & `*.routes.ts`)**: HTTP handlers and Hono route wiring.

## 💻 Commands

| Command | Description |
|---|---|
| `bun run dev` | Start development server with hot reload |
| `bun run start` | Start production server |
| `bun run worker` | Start background worker |
| `bun run worker:dev` | Start background worker with hot reload |
| `bun run typecheck` | Run TypeScript type-checking without emitting files |
| `bun test` | Run all tests sequentially with a test database |
| `bun run gate` | Run all checks (conventions, arch, typecheck) before committing |
| `bun run seed` | Seed the database with initial required data. Needs `SEED_TARGET_DB` set to the `DATABASE_URL` database name |
| `bun run gen:feature` | Scaffold a new feature module interactively |

## 📚 Documentation

Detailed documentation on API contracts, conventions, and error catalogs can be found in the `docs/` directory.

- **[Authentication Flow](docs/auth/README.md)**
- **[RBAC & Permissions](docs/application/rbac/README.md)**

---
## Test isolation

Destructive tests require `NODE_ENV=test`, a database named with `_test`, and
Redis separate from the local `.env` development target. `resetDatabase()` and
`flushRedis()` verify those boundaries before writes. If a Bun script launches
`bun test`, set `NODE_ENV=test` on the outer launcher too: inherited process env
outranks `.env.test` in the child. Do not override database credentials inline.

*Built by the IT Developer Team.*

