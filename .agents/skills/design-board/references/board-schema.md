# Board JSON schema

File: `.design-board/<topic>.json`. Example: `../assets/examples/board.example.json`.

```jsonc
{
  "topic": "leave-request",                // used in the title and the output file name
  "title": "Leave request — design questions",    // optional
  "lead": "One line under the title",              // optional
  "questions": [
    {
      "id": "Q1",                          // optional, default Q<n>
      "topic": "States and transitions",   // optional badge; use the topic names from feature-design step 2
      "question": "Can a received transfer be reverted?",
      "why": "What this decision changes", // optional
      "rules": ["D12", "D14"],             // rule IDs this question decides
      "default": "A",                      // key of the recommended option
      "options": [
        {
          "key": "A",                      // optional, default A, B, C
          "title": "No revert",
          "summary": "One or two sentences",          // optional
          "mermaid": "stateDiagram-v2\n  [*] --> draft", // one of mermaid | wireframe
          "wireframe": "Sidebar @sidebar | Title @primary\nTable @table",
          "tradeoff": { "Cost": "low", "Risk": "...", "Reversible": "yes" } // same keys per question
        }
      ]
    }
  ]
}
```

Mermaid types that the board checks on every vendor upgrade: `erDiagram`, `stateDiagram-v2`,
`sequenceDiagram`, `flowchart`. Keep each diagram under 12 nodes.

## Typical question → card content

| Topic | Card content |
|---|---|
| States and transitions | `stateDiagram-v2`, one per option |
| Data and delete strategy (D11) | `erDiagram` with the tables that differ, plus `tradeoff` |
| Background work (J01–J03) | `sequenceDiagram` with and without the worker |
| List loading mode (FD04) | `wireframe` of the list with its footer (pager or "loading more") |
| Screen layout | `wireframe`, one per layout |
| Contract compatibility (H06) | `tradeoff` only |
