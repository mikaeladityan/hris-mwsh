"""Reusable Playwright login + navigation helper for HRIS (apps/web).

Not a test runner — a browser-evidence helper. Vitest remains the test suite;
this exists so UI work can produce the browser and visual evidence that
`docs/testing/browser-ui.md` describes.

Run it only after the user said yes to the browser gate
(`frontend-testing` SKILL.md → "Browser and E2E gate (FQ06)").

Prerequisites (same section):
  - Postgres + Redis running, `apps/api/.env` pointed at the DEV database
  - `bun run --cwd apps/api seed` has been run at least once
  - `python3 -m playwright install chromium`

Credentials are READ FROM THE ENVIRONMENT and are never defaulted here — a
committed skill asset must not carry a working login. Export them in your shell
(or a gitignored `.env.local` you source) before running:

    export E2E_EMAIL='...'        # a seeded ACTIVE account
    export E2E_PASSWORD='...'
    export E2E_BASE_URL='http://localhost:3001'   # optional, this is the default

Usage: keep your automation script in .design-board/qa/<topic>/, never /tmp (L208).
Run it with PYTHONPATH=.agents/skills/frontend-testing/scripts. `python3 -I` ignores
PYTHONPATH and does not put the script folder on sys.path. Under -I, the caller adds
this folder to sys.path itself before the import:

    import sys
    sys.path.insert(0, "/abs/path/to/.agents/skills/frontend-testing/scripts")
    from browser_session import login, shot
    with login() as (browser, page):
        page.goto("http://localhost:3001/user", wait_until="domcontentloaded")
        page.wait_for_selector("main")   # an element that the page shows when ready
        shot(page, "user-list")

Do not wait for "networkidle". On the Vite dev server it did not settle (flow trial,
2026-10-20). Wait for an element of the page instead.

The first page load on a new Vite dev server compiles the app and is slow. The
timeouts here are high for that reason (E2E_TIMEOUT_MS, default 120000).
"""

from __future__ import annotations

import os
import pathlib
import sys
from contextlib import contextmanager

from playwright.sync_api import sync_playwright

BASE_URL = os.environ.get("E2E_BASE_URL", "http://localhost:3001")
# Default under the repo root, never /tmp: a restart deletes /tmp (L208).
REPO_ROOT = pathlib.Path(__file__).resolve().parents[4]
SHOT_DIR = pathlib.Path(os.environ.get("E2E_SHOT_DIR", REPO_ROOT / ".design-board/qa/browser-evidence"))
TIMEOUT_MS = int(os.environ.get("E2E_TIMEOUT_MS", "120000"))


def _require_credentials() -> tuple[str, str]:
    email = os.environ.get("E2E_EMAIL")
    password = os.environ.get("E2E_PASSWORD")
    if not email or not password:
        sys.exit(
            "E2E_EMAIL and E2E_PASSWORD must be set (a seeded ACTIVE account).\n"
            "This helper intentionally ships no default credentials."
        )
    return email, password


def shot(page, name: str) -> pathlib.Path:
    """Full-page screenshot into SHOT_DIR. Returns the path for the report."""
    SHOT_DIR.mkdir(parents=True, exist_ok=True)
    path = SHOT_DIR / f"{name}.png"
    page.screenshot(path=str(path), full_page=True)
    return path


@contextmanager
def login(headless: bool = True, capture_console: bool = True):
    """Launch chromium, sign in, and yield (browser, page) past the auth guard.

    The session cookie `__Host-hris_session` belongs to the web app (the BFF)
    on :3001, and the CSRF check compares the Origin header with APP_ORIGIN.
    ALWAYS drive the app through the origin that APP_ORIGIN names. The browser
    never calls the Go API on :3000.
    """
    email, password = _require_credentials()

    with sync_playwright() as p:
        browser = p.chromium.launch(headless=headless)
        page = browser.new_page()
        page.set_default_timeout(TIMEOUT_MS)
        page.set_default_navigation_timeout(TIMEOUT_MS)

        if capture_console:
            page.on("console", lambda m: print(f"[console:{m.type}] {m.text}"))
            page.on("pageerror", lambda e: print(f"[pageerror] {e}"))

        # "networkidle" did not settle on the Vite dev server (flow trial,
        # 2026-10-20). Wait for the login form instead.
        page.goto(f"{BASE_URL}/login", wait_until="domcontentloaded")
        page.wait_for_selector('input[name="email"]')

        # react-hook-form registers by `name`; labels mix Indonesian and English,
        # so name selectors are the stable choice.
        page.fill('input[name="email"]', email)
        page.fill('input[name="password"]', password)
        page.click('button[type="submit"]')

        # LoginForm redirects to `next` or "/" after router.invalidate().
        page.wait_for_url(lambda url: "/login" not in url)
        page.wait_for_load_state("domcontentloaded")

        try:
            yield browser, page
        finally:
            browser.close()


if __name__ == "__main__":
    with login() as (_browser, page):
        print("logged in, landed on:", page.url)
        print("evidence:", shot(page, "dashboard"))
