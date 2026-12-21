# Seed data

The HRIS seed holds no organisation data and no production records.

| File | Purpose |
| --- | --- |
| `rbac.ts` | Generic RBAC base: the System Division, the system Positions and Roles (Super Admin, Developer), and the level Positions (C-Level, Manager, Kepala Unit, Staff). Create-only and idempotent. |

`prisma/seed.ts` runs `seedRbac` and then upserts one Super Admin account.

Run from `apps/api`:

```sh
SEED_TARGET_DB=<database name> bun run db:seed
```

Optional environment:

| Variable | Default | Note |
| --- | --- | --- |
| `SEED_SUPERADMIN_EMAIL` | `superadmin@hris.local` | Email of the Super Admin account. |
| `SEED_SUPERADMIN_PASSWORD` | `ChangeMe123!` outside production | Required when `NODE_ENV=production`. Change the password after the first login. |

`SEED_TARGET_DB=<database name> bun run db:seed:rbac` seeds only the RBAC base and touches no account.
