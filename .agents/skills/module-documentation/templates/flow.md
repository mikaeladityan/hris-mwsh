# <Module name> — Flows

## Status lifecycle

```mermaid
stateDiagram-v2
    [*] --> draft
    draft --> submitted: submit (<module>:<feature>:submit)
    submitted --> approved: approve (<module>:<feature>:approve)
    submitted --> draft: reject
    approved --> [*]
```

| Transition | Who | Guard | Side effects | Status |
|---|---|---|---|---|
| draft → submitted | <role> | <condition> | activity log; queue job `<job>` | planned |

## Main flow

```mermaid
sequenceDiagram
    actor U as User
    participant W as apps/web (BFF)
    participant A as apps/api
    participant Q as worker (River)
    U->>W: submit form
    W->>A: POST /api/app/<base-path> with the BFF credential
    A->>A: validate, write in one db.InTx, write the activity log
    A-->>W: 201
    A->>Q: insert <job> in the same transaction (when the flow has one)
    Q->>Q: process the job
```

## Jobs and cross-module calls

| Name | Job kind (`apps/api/internal/platform/jobs/jobs.go`) | Trigger | Unique rule / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| `<job>` | `<kind constant>` | after <event> | River unique args `<key>` | <n> times, backoff | planned |
