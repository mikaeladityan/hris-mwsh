# L596 — Frontend tasks that render UI must always load frontend-design

Date: 2026-12-23 · Area: frontend · Source: user · Status: active
Keywords: frontend-design, SAP Fiori, floorplan, UI, skill, plan, REQUIRED SKILL

## Symptom

Agents built UI in `apps/web` without the SAP Fiori based skill `frontend-design`. The rules asked for it only for a "new or changed screen". A change to a dialog, form, or UI text slipped through.

## Cause

The trigger was narrow and left to the agent's judgment. A plan task did not list the skill, so `feature-execute` never loaded it.

## Rule

Load `frontend-design` before `frontend-ui` for every `apps/web` task that adds or changes a route, page, component, dialog, form, table, or UI text; only a pure logic task may skip it.

## Guard

Text rule in `AGENTS.md` → Frontend rules, `frontend-dev-flow` (layer 0), `feature-plan` (`REQUIRED SKILL` rule), and `feature-execute` (step 2). No machine check yet. Follow-up: a plan check that fails a UI task without `frontend-design`.

## Evidence

User instruction of 2026-12-23: "pastikan FE selalu memanggil skills SAP Fiori ya".
