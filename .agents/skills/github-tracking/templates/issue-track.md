## <plan topic> — <track>

Plan: `docs/plans/YYYY-MM-DD-<topic>.md` · Module docs: `docs/modules/<module>/`
Owner: <agent:model or developer name from the plan's ownership table>
Branch: `<branch>` (track worktree `<branch>-<track>` when parallel)

### Tasks

- [ ] T1 <layer> — `<files>` · verify: `<Verification>`
- [ ] T2 <layer> — `<files>` · verify: `<Verification>`

### Gates

- [ ] G1 Security review (`backend-security-review` / `frontend-security-review`)
- [ ] G2 Code review by another model family or the other developer

A Fast job has no code review gate. In its issue, write the G2 line as `G2 n/a (Fast tier)`, with no box.
A Fast job whose tracks change no production source has no security check. There, write `G1 n/a (no production source)`, with no box.
Every other tier keeps the G1 box.

### Done when

Every box above is checked. In split mode, the track PR is merged into the plan branch.
Otherwise the final PR is merged into its PR base: `staging`, or `main` for `hotfix/*` (flow §2.0.1).
The ledger in the plan holds the evidence.
