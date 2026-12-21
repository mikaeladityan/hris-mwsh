#!/usr/bin/env bash
# apps/api/scripts/prisma-test-target.sh — usage: scripts/prisma-test-target.sh <prisma args...>
# Validates protocol, local host, port, database and shadow separation BEFORE the first connection.
set -euo pipefail
cd "$(dirname "$0")/.."
ENV_FILE="${PRISMA_TARGET_ENV_FILE:-.env.test}"
TEST_URL="$(grep -E '^DATABASE_URL=' "$ENV_FILE" | head -1 | cut -d= -f2- | tr -d '"')"
LOCAL_RE='^postgres(ql)?://[^@/]+@(127\.0\.0\.1|localhost):5432/hris_test(\?[^#]*)?$'
[[ "$TEST_URL" =~ $LOCAL_RE ]] || { echo "refusing: DATABASE_URL must be postgres(ql)://<user>@127.0.0.1|localhost:5432/hris_test" >&2; exit 1; }
# Pattern escapes `/`; the replacement must not (bash 3.2 keeps a literal backslash there).
SHADOW_URL="${TEST_URL/:5432\/hris_test/:5432/hris_shadow}"
SHADOW_RE='^postgres(ql)?://[^@/]+@(127\.0\.0\.1|localhost):5432/hris_shadow(\?[^#]*)?$'
[[ "$SHADOW_URL" =~ $SHADOW_RE && "$SHADOW_URL" != "$TEST_URL" ]] || { echo "refusing: shadow target invalid" >&2; exit 1; }
ADMIN_URL="${TEST_URL%%\?*}"; ADMIN_URL="${ADMIN_URL%/hris_test}/postgres"
echo "prisma target: $(sed -E 's#://[^@]+@#://***@#' <<<"${TEST_URL%%\?*}") | shadow: hris_shadow" >&2
# First connection happens only after every check above passed.
if ! psql "$ADMIN_URL" -tAc "SELECT 1 FROM pg_database WHERE datname = 'hris_shadow'" | grep -q 1; then
  psql "$ADMIN_URL" -c "CREATE DATABASE hris_shadow"
fi
exec env DATABASE_URL="$TEST_URL" SHADOW_DATABASE_URL="$SHADOW_URL" NODE_ENV=test bunx prisma "$@"
