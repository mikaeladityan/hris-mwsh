# L595 — Workers slipped on forbidden shell edits

Date: 2026-12-23 · Area: shell · Source: user · Status: active
Keywords: sed, heredoc, python, pipe, worker, edit, write, spec-rule

## Symptom

Workers edited files with `sed -i`, a heredoc, a python script, or a piped command. The worker spec already forbade these.

## Cause

The spec rule was a sentence in a prompt. Nothing blocked the command, so a worker repeated the habit under pressure.

## Rule

Edit files only with Edit or Write; never use sed -i, heredoc, python, or piped commands.

## Guard

none yet. The spec rule alone did not stop it. Follow-up: a permission deny list for these commands in the worker settings. Related: L008, L110.

## Evidence

User relay of 2026-12-23, "Process lessons". Observed in the legacy-gap job workers.
