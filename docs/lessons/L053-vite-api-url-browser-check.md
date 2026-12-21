# L053 — Set VITE_API_URL for a browser check

Retired: the browser never calls the API; the BFF does, through `API_URL` (2026-12-21, ADR 0033).

Date: 2026-10-27 · Area: tooling · Source: execution · Status: retired
Keywords: proxy, vite, nitro, cors, ipv6, browser, VITE_API_URL, login

## Symptom

Login failed in a browser check because the Vite `/api` proxy did not serve browser calls.

## Cause

The old web app called the API from the browser and needed the API origin and a CORS port.

## Rule

For a browser check, set VITE_API_URL to the API origin and serve the web on a CORS_ORIGINS port.

## Guard

none. The BFF design removed the browser call.

## Evidence

The original entry was folded and deleted. Its old owner file was `.agents/skills/frontend-testing/SKILL.md`.
