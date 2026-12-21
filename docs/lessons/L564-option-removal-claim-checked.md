# L564 — Option text claimed a recipe field was removed on items

Date: 2026-12-16 · Area: process · Source: review · Status: active
Keywords: discovery, option, removed, use_size_calc, precedent, schema, feature-discovery

## Symptom

The S9b discovery option Q4 said items have no `use_size_calc`. The DESIGN r1 reviewer found `ProductionRecipeLine.use_size_calc` (`apps/api/prisma/schema.prisma:5163`) and its use in S3b (`apps/api/src/lib/planning/recipe-bom.utils.ts:55-58`). The user had answered from the wrong option text.

## Cause

The author assumed that the item model dropped every factor of the old formula, because S3b dropped the anchor group. Nobody read the item recipe model or the S3b BOM code before the option was written.

## Rule

Before an option says a field or step is removed, check schema.prisma and the precedent slice code.

## Guard

`.agents/skills/feature-discovery/SKILL.md` step 6, the option line next to L170 and L367 (S9a T23).

## Evidence

`docs/reviews/2026-12-16-item-s9-design-r1.md` (slice disc F1); fix commit "docs(prodev): design r1 fixes item slice S9".
