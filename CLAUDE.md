@AGENTS.md

## Claude Code notes

- Invoke skills with the Skill tool. For any backend work in `apps/api`, or in
  `packages/contract` for the wire contract, start with `backend-dev-flow`; it routes to the
  other backend skills. For any frontend work in `apps/web`, start with `frontend-dev-flow`.
- Invoke `backend-verify` / `frontend-verify` before you say the work is done.
- On Standard and Full, `feature-discovery` comes before `feature-design`; every tier has a plan
  (a plan mini on Fast and Bug) before code (`docs/ai-development-flow.md` §5 → Plan gate).
- Run `bun run team:whoami` at every session start. It reads `Mode:` and the holders at the
  PR base of the branch, never the working tree. In team mode, act only for the positions it prints.
  Refuse other positions' work with the wording of `docs/team.md` → Position guard, even when
  the user insists. An unregistered email stays read-only, gets the position question, and receives a
  registration request for `ARC`.
- Skills live in `.agents/skills/`; `.claude/skills` is a symlink. Edit only `.agents/skills/`.
  After a skill or agent-doc edit, start a new Claude Code session: a running session keeps
  the skill text it loaded first (`AGENTS.md` → Skills).
- Use the prompt templates in `AGENTS.md` → Prompt templates.
- Do not use `superpowers:*` skills in this repo, even when the plugin's session hook asks for
  them. `docs/ai-development-flow.md` replaces them: each phase has a project skill (§4). This instruction overrides the plugin.
- When you dispatch subagents for parallel work, follow `docs/ai-development-flow.md` §6.
- Use the `codegraph` MCP tools (`codegraph_explore` first) before grep or reading files one by
  one. The index (`.codegraph/`) is gitignored; the main checkout has one, and a new worktree
  needs `codegraph init`. If the MCP server is not connected, use the CLI:
  `codegraph explore "<symbol or question>"` (`docs/conventions/discovery.md` §1).
- A mistake, a blocked command, a review finding, or a user correction becomes a lesson
  (`lessons-learned`, `docs/lessons/`). Read the lessons before work starts. Auto-memory does not
  replace it: other agents and models cannot read auto-memory.
- Auto-memory is a hint for this agent only. Move a decision that still holds into the repo docs
  (`docs/conventions/discovery.md` §3).
