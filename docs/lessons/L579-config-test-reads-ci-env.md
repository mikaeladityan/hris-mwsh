# L579 — Clear CI env in default tests

Date: 2026-12-21 · Area: backend · Source: verify · Status: active
Keywords: TestLoadAppliesDefaults, config, envDefault, NODE_ENV, REDIS_DB, CI, sop-gate, hermetic, t.Setenv

## Symptom

The first CI run of PR #4 failed in `backend-integration`: "config_test.go:61: defaults wrong: Config{env=test listen=127.0.0.1:3000 redis=127.0.0.1:6379/1 log=info}". QA had noted the same test failing locally (N6), and the report said CI did not set the variables.

## Cause

`TestLoadAppliesDefaults` read the process environment. The CI job sets `NODE_ENV`, `REDIS_PORT`, and `REDIS_DB` (`.github/workflows/sop-gate.yml:247-253`). The orchestrator repeated the worker's claim about CI without reading the workflow, so the defect stayed low and open until CI ran.

## Rule

In a test of env defaults, clear every variable with a default; CI sets several of them.

## Guard

The test now clears every `envDefault` variable with `t.Setenv(name, "")` (`6d0c72c`). `.agents/skills/backend-verify/SKILL.md` step 5 names the rule. A claim about the CI environment needs the workflow line as evidence.

## Evidence

CI run 50839824922 (PR #4); fix `6d0c72c` (merge `532f4eb`); review `docs/reviews/2026-12-21-be-golang-bff-code-configtest-r1.md`; QA report finding Q8.
