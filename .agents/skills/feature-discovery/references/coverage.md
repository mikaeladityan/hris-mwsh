# Coverage, requirement quality, questions, and Ready

`feature-discovery` steps 4–7 use this file. The categories are a coverage taxonomy
for requirement clarification, extended with the domain of this product (`docs/product-context.md`) and the sources in
`references/sources.md`.

## 1. Coverage categories

Each row of the module `Coverage` table has one status: `Clear` (with its source), `Partial`,
`Missing`, or `N/A` (with a reason).

| # | Category | Clear when the docs state |
|---|---|---|
| C1 | Problem and outcome | The problem, who has it, the outcome, and the success signal |
| C2 | Actors, permissions, scope | Each actor (division, position, role), its permission keys, and its row scope (S01, S05). No organization isolation is assumed (S09) |
| C3 | Scope and non-goals | What is in, what is out, and why |
| C4 | Rules and examples | Each rule (`BRn`) with at least one example (`ACn`), negative cases included |
| C5 | Data, lifecycle, delete strategy | The entities, who owns them, the retention, and the delete strategy (D11). Posted records are never edited (S13) |
| C6 | States and transitions | Each status, each allowed transition, and who can trigger it (D12). For a write that stores a master data value the user saw: what a change before submit does (L459) |
| C7 | UX flow and list mode | The screens, the main path, the empty and error states, and the list mode per screen (`AGENTS.md` → Open decisions) |
| C8 | Edge, failure, and abuse cases | Concurrency, repeats, wrong order, partial failure, and the `Abuse cases` rows (D14, S11) |
| C9 | Integrations and background work | Google Sheets, S3 storage, the integration API, BullMQ jobs, and what happens when each fails (J01–J03) |
| C10 | Non-functional, privacy, compliance | Limits, volume, export caps (S18), audit (S02), personal data, money and stock invariants (S10, S12) |
| C11 | Impact on modules and the contract | The modules, callers, and `@hris/shared` contract changes affected (H06), from the findings |
| C12 | Terminology | Every term exists in `docs/product-context.md`, or the user approved a new one |
| C13 | Completion signal | The acceptance criteria that prove done; each one is an automated test or a QA black-box case |

## 2. Requirement quality

Check each `BRn` and `ACn` row (ISO/IEC/IEEE 29148). Fix a row that fails, or ask about it.

| Quality | Test |
|---|---|
| Necessary | Removing it leaves a gap in the outcome |
| Singular | It states one rule or one result |
| Unambiguous | One reading only; no "fast", "easy", "user-friendly", or "etc." |
| Complete | The reader needs no other text to apply it |
| Feasible | The stack and the open decisions in `AGENTS.md` allow it |
| Verifiable | A test or a QA black-box step can prove it |
| Traceable | It names its source: a user answer, a doc, or a URL |

## 3. Question format

```text
**Q<n> — <category>: <full question ending in "?">**
Kenapa penting: <one sentence: what the answer changes>
1. <recommended default> (rekomendasi) — <reason> [<source or [Guessing]>]
2. <option> — <trade-off>
3. <option> — <trade-off>
```

- Write the question in Indonesian (`AGENTS.md` → Language). Keep code terms as they are.
- The user can reply with a number, "default", or free text.
- Never ask a question that a finding or a source already answers.

## 4. Definition of Ready

All of these hold before the Ready stop:

- [ ] `Problem and impact` names the problem, the actors, the outcome, and the success signal.
- [ ] Every coverage category is `Clear` or `N/A`, or the user said "cukup" and each open item
      is an `ASSUMPTION` row.
- [ ] Every `BRn` has at least one `ACn` example and passes §2.
- [ ] Every question is answered or is an `ASSUMPTION` row.
- [ ] Each `Practice:` default has a source, or the question said `[Guessing]`.
- [ ] Money, stock, posted documents, permissions, exports, uploads, or imports → the
      `Abuse cases` rows exist (`module-documentation` rule 6).
- [ ] No rule assumes an organization boundary or isolation between deployments (S09).
- [ ] The feature fits the tier. If not, propose the split or the higher tier now.
