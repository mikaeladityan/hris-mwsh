# Research sources

`feature-discovery` step 2 and `docs/conventions/discovery.md` §2 use this order. A higher
source wins over a lower one. A source never overrides `docs/product-context.md`, a canonical
domain doc (for example `docs/modules/<module>/README.md`), or a user decision: list the conflict as a
question.

## Source order

| # | Source | Use for |
|---|---|---|
| 1 | Indonesian law and regulation (peraturan.bpk.go.id, jdih.*.go.id, pajak.go.id) | Personal data, tax invoices (e-Faktur), document retention, accounting records |
| 2 | Standards bodies (ISO, IEEE, OWASP, W3C) and the official docs of a library at the version in `AGENTS.md` → Stack | Security, accessibility, requirement quality, library behavior |
| 3 | Professional bodies and recognized guides (IIBA BABOK, APICS/ASCM, Agile Alliance) | Business analysis, inventory, purchasing, and production practice |
| 4 | Documentation of established ERP products in the same domain | How the market solves the same problem (for example purchase approval, stock valuation, goods receipt) |
| 5 | Practitioner articles and posts | Ideas only; confirm with a higher source before it becomes a default |

Cite the title and the URL in the `Practice:` line. Write the date when the fact can change.

## Practice that this flow is built on

| Practice | What this flow takes from it | Source |
|---|---|---|
| Elicitation tasks | Prepare, conduct, confirm, and record the results | IIBA BABOK v3, Elicitation and Collaboration, <https://www.iiba.org/contentassets/c7acae5a90d447dea6c0567a393b9028/all-task-cards-elicitation-and-collaboration.pdf> |
| Example Mapping | Rules, examples, and questions; split a big story | Matt Wynne, "Introducing Example Mapping", <https://medium.com/@mattwynne/introducing-example-mapping-42ccd15f8adf> |
| Definition of Ready | Clear, testable criteria before the work starts | Agile Alliance, "Definition of Ready", <https://agilealliance.org/glossary/definition-of-ready/> |
| Requirement quality | Necessary, singular, unambiguous, complete, feasible, verifiable, traceable | ISO/IEC/IEEE 29148:2018, summary at <https://www.modernrequirements.com/blogs/iso-29148-explained/> |
| Coverage taxonomy and Q → A log | Category status, at most 5 questions, a recommended option, answers applied at once | Local rule of this flow (`references/coverage.md`) |
| Agent interview | The agent interviews the user until the answers form a spec | Claude Code docs, "Best practices", <https://code.claude.com/docs/en/best-practices> |
| Abuse cases in refinement | Misuse of a valid workflow: out of order, repeated, concurrent | OWASP Top 10:2025 A06 Insecure Design, <https://top10.owasp.org/2025/A06_2025-Insecure_Design/>; OWASP Threat Modeling Cheat Sheet, <https://cheatsheetseries.owasp.org/cheatsheets/Threat_Modeling_Cheat_Sheet.html> |
| Personal data | Processing personal data needs a basis, a purpose, and protection | UU 27/2022 (Pelindungan Data Pribadi), <https://peraturan.bpk.go.id/Details/229798/uu-no-27-tahun-2022> |
