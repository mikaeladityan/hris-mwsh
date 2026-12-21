# Antigravity and Gemini Agent Guidelines (GEMINI.md)

Entry point for Google Antigravity (`agy`), the Antigravity IDE, and Gemini agents in
**HRIS** (`hris-mwsh`). Read it with the other files in the `guidelines` list of
`.gemini/settings.json`. This file holds only what is specific to Gemini and Antigravity. Do
not restate policy from `AGENTS.md` or `CLAUDE.md` here; point to it instead.

## 1. Source of truth

`AGENTS.md` owns the project overview, communication rules, writing standard, stack, workflow
(fast path and full path), backend and frontend rules, testing policy, and definition of done.
If this file and `AGENTS.md` disagree, `AGENTS.md` wins. Update `AGENTS.md` first.

## 2. Workflow entry

1. Use `start-feature` for the branch gate before any design or plan.
2. On Standard and Full, use `feature-discovery` before `feature-design`. Fast and Bug write a
   plan mini (`feature-plan`). Before the plan is approved, edit only planning paths
   (`docs/ai-development-flow.md` §5 → Plan gate).
3. Run `bun run team:whoami` at every session start. It reads `Mode:` and the holders at the
   PR base of the branch, never the working tree. In team mode, act only for the positions it prints.
   Refuse other positions' work, even when the user insists (`docs/team.md` → Position guard).
   An unregistered email stays read-only.
4. Use `feature-context-load` at the start of each track.
5. Before a design or plan, run discovery with the CodeGraph CLI (`docs/conventions/discovery.md`).
6. Use `backend-dev-flow` for `apps/api` and for the wire contract in `packages/contract`. Use
   `frontend-dev-flow` for `apps/web`.

Skills live in `.agents/skills/` (`.gemini/settings.json` → `skills.paths`). Load the full
`SKILL.md` and follow it. This file does not restate skill content.

`docs/ai-development-flow.md` owns the lifecycle. Its §4 names the skill for each phase. Do not use `superpowers:*` skills in this repo.

## 3. Parallel dispatch

`docs/ai-development-flow.md` §6 defines the parallel rules. Follow them as written. Antigravity
dispatches subagents with `invoke_subagent`. Treat each `Agent tool` or `Task tool` reference
in `CLAUDE.md` as that tool. `CLAUDE.md` names the Claude `Skill` tool; load the same skill from
`.agents/skills/` instead.

## 4. Permissions

In headless `agy --print`, any tool that needs a prompt is denied. The `ask` list in
`.gemini/settings.json` documents the intended policy. Report a denied tool to the user. Do
not retry with broader permission flags.
