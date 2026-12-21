## <topic> — <POS> <phase>

Position: `<POS>` · Holder: <name> (`<login>`) · Job: <job type> · Branch: `<branch>`
Plan: `docs/plans/YYYY-MM-DD-<topic>.md`, or `-` before the plan exists

### Work

<What this position does in this job: one or two lines from `docs/team.md` → Ownership per position.>

### Done when

<The "Done when" cell of the position in `docs/team.md` → Ownership per position.>

### Hand-off

Next position: `<NEXT>` (<next holder>). The hand-off commits the PRD row first. It then closes
this issue and comments on the issue of `<NEXT>`.

Hand-off comment (written to a file outside the repo; replace `<login>` with the next holder's
real GitHub login from `docs/team.md` → Positions):

```text
Hand-off from <POS> at <sha>: <what is done>. Next: <NEXT>, @<login>.
Branch: <branch>. Plan: <plan path>. Open items: <none | list>.
```
