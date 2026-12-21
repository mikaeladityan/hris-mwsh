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
    participant W as apps/web
    participant A as apps/api
    participant Q as worker (BullMQ)
    U->>W: submit form
    W->>A: POST /api/app/<base-path>
    A->>A: validate, write in one prisma.$transaction, logActivity
    A-->>W: 201
    A->>Q: enqueue <job> (when the flow has one)
    Q->>Q: process the job
```

## Jobs and cross-module calls

| Name | Queue (`src/config/queue.ts`) | Trigger | Lock / idempotency key | Retry | Status |
|---|---|---|---|---|---|
| `<job>` | `<QUEUE>` | after <event> | Redis `SET NX` `<key>` | <n> times, backoff | planned |
