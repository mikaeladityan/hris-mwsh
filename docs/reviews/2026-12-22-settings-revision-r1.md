# Review: settings — revision after the start bundle (DESIGN + PLAN, scope-limited)

Stage: DESIGN + PLAN, scope-limited round (review-loop step 7) · Reviewer: codex:gpt-6-luna medium, `cli` row · Reviewed commit: 5ba553d · Delta: `git diff 5220650..5ba553d -- docs` · Date: 2026-12-22

## Slice RA reply

```text
Verdict: APPROVED  
Summary: No high or medium findings. D7–D10 are reflected across the changed requirements and screens; the `required`, `no cache`, and “Any Settings write” opposites are absent from the reviewed slice.

Findings:

Coverage: `/tmp/settings-module/review/rev-a.diff`, lines 1–212, read in chunks of at most 60 lines. Checked the changed sections against `docs/modules/act-as/README.md` BR7/BR12 and `docs/architecture/0036-settings-platform-placement.md` decision 4.  
Limitations: Did not inspect implementation, tests, or files outside the slice; this is a design and plan review only.
```

## Slice RB reply

```text
Verdict: REVISE  
Summary: The diff implements D7–D10 in the workflow and plan, but the cache design still permits a stale read during a concurrent commit. **[Certain]** The division trigger also leaves other changes to the division tree outside its stated invalidation rule.

Findings:
- id: F1
  severity: high
  rule: BR34
  path: docs/modules/settings/flow.md:130
  evidence: “Each `Resolve` first reads that one row. When the revision changed, the reader drops the whole cache and reads again.” A reader can read revision 10, then a writer commits a new version and increments the revision to 11, then the reader serves its cached revision-10 value. The revision check does not protect a read already in flight.
  fix: Define and implement a concurrency protocol that prevents serving cached data after an intervening commit, such as validating the revision after resolving and retrying if it changed.
- id: F2
  severity: medium
  rule: BR34
  path: docs/modules/settings/data.md:151
  evidence: “A trigger on `divisions` raises it when `parent_id` or `deleted_at` changes.” Changes to other fields used to identify, filter, or resolve division ancestors are not covered by this trigger, so the cache can retain an outdated ancestor map if those fields affect resolution.
  fix: Name every division field that affects the cached map and invalidate on changes to all of them, or narrow the cache description to the fields actually used.

Coverage: `/tmp/settings-module/review/rev-b.diff` lines 1–60, 61–120, 121–180, and 181–241.  
Limitations: I reviewed the supplied diff only. I could not inspect the current contents of the referenced README, code, or rules catalog, so I could not verify the D7–D10 decision text or rule citation existence.
```

## Dispositions

- RB F1 rejected, text clarified. BR34 asks that a committed change reach the next read. A read that starts before the commit may return the old value. On a miss the reader stores fresh rows under the revision it read first, so a commit between the two queries makes the next read drop them. `flow.md` → Reader now says this. Also, BR9 makes every new version start after the latest local date, so an in-flight read for the current business date returns the same value either way.
- RB F2 accepted. The trigger on `divisions` now also fires on `INSERT` and `DELETE`; `flow.md` names the three columns the map holds (`data.md`, plan N2).

## Result

Slice RA APPROVED. Slice RB: one fix applied, one clarification. The review cap of the DESIGN stage is spent (5 rounds plus this scope-limited round). The fix is two sentences in the slice that the reviewer read; the CODE review checks the trigger against the migration.
