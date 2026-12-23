# L598 — A QA worker never waits for a clock time

Date: 2026-12-23 · Area: process · Source: user · Status: active
Keywords: qa, worker, sleep, clock, wait, mail, not-run

## Symptom

A QA worker waited more than one hour in sleep loops for a clock time. It needed that time to create a test case. Queued mail did not reach it.

## Cause

The worker treated the clock time as a precondition. A worker that sleeps in a loop does not read its mail.

## Rule

Never make a test worker wait for a clock time; create the data through the app, or mark NOT RUN.

## Guard

none yet. Follow-up: add the rule to the QA worker spec. A QA or test worker creates the data through the app or API. Otherwise it marks the case NOT RUN and names the covering test. A worker uses no sleep over 60 seconds. Related: L011.

## Evidence

User relay of the 2026-12-23 pipeline run. Observed in the QA worker of that run.
