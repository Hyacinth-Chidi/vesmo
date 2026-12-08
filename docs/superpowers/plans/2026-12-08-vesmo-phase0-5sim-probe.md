# Vesmo Phase 0: 5SIM Money-Behaviour Probe Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Learn from real 5SIM purchases how 5SIM charges, holds and refunds money, so the backend's order and ledger code is built on facts.

**Architecture:** A throwaway Python script (standard library only, no installs) calls the 5SIM API with the owner's key. A short run-sheet of experiments uses it, and the findings go into `docs/5sim-api-reference.md`. Nothing here ships.

**Tech Stack:** Python 3.13 (already installed), `urllib`, `json`, `argparse`.

**Spec:** `docs/superpowers/specs/2026-12-08-vesmo-design.md` §13 (Phase 0). API facts: `docs/5sim-api-reference.md`.

## Global Constraints

- The 5SIM API key is read **only** from the environment variable `FIVESIM_API_KEY`. It is never written to any file in the repo or printed.
- Base URL `https://5sim.net/v1`. Headers: `Authorization: Bearer <key>`, `Accept: application/json`.
- Total spend stays under **$2**. Always buy the cheapest in-stock offer.
- Every command prints the raw JSON response plus a one-line profile snapshot (`balance`, `frozen_balance`, `rating`) taken **after** the call.
- This is a spike: no unit tests. Correctness is checked by reading real responses.

## Review Focus

1. **5SIM returns a plain-text error body, not JSON** (for example `no free phones`). The script must print the HTTP status and raw body instead of crashing on JSON parsing.
2. **Cancel too soon is refused.** The script must report the refusal text and the time since purchase, so we learn any minimum wait.
3. **Key missing or wrong (401).** Print a clear message and exit non-zero, without echoing the key.
4. **The cheapest product has `count: 0` everywhere.** `cheapest` must skip out-of-stock offers.
5. **Ctrl-C during `watch`** must leave a note of the open order id, so it can still be cancelled by hand.

---

### Task 1: Probe script

**Files:**
- Create: `phase0/fivesim_probe.py`
- Create: `phase0/README.md` (how to set `FIVESIM_API_KEY` in PowerShell and Git Bash, and the run-sheet from Task 2)
- Create: `phase0/.gitignore` containing `results/`

**Interfaces:**
- Produces: CLI `python -I phase0/fivesim_probe.py <command> [args]` with these commands:

| Command | Calls | Prints |
|---|---|---|
| `profile` | `GET /user/profile` | full JSON |
| `cheapest [--country C]` | `GET /guest/prices` (or `?country=C`) | the 10 cheapest in-stock offers as `country product operator cost count rate` |
| `buy COUNTRY PRODUCT [--operator any] [--max-price 0.1234]` | `GET /user/buy/activation/{country}/{operator}/{product}[?maxPrice=]` | order JSON + profile snapshot |
| `check ID` | `GET /user/check/{id}` | order JSON + snapshot |
| `watch ID [--every 5]` | `check` in a loop until status is not `PENDING`/`RECEIVED` or SMS appears | one line per poll: time, status, sms count, snapshot |
| `cancel ID` / `ban ID` / `finish ID` | `GET /user/cancel|ban|finish/{id}` | response + snapshot + seconds since order `created_at` |
| `orders [--limit 10]` | `GET /user/orders?category=activation&limit=N&order=id&reverse=true` | JSON |

- Every command appends its full output with a timestamp to `phase0/results/log.txt`, so the findings can be written up from the log.

- [ ] **Step 1: Write `phase0/fivesim_probe.py` implementing the commands above**

  Use `urllib.request` with a 30 s timeout. On an HTTP error, print `HTTP <status>: <raw body>` and exit with code 2. `cheapest` parses with `json.loads(..., parse_float=decimal.Decimal)` and filters `count > 0`.

- [ ] **Step 2: Check it against the public endpoint (no key needed)**

  Run: `python -I phase0/fivesim_probe.py cheapest`
  Expected: 10 lines of in-stock offers, sorted by cost, all with `count > 0`.

- [ ] **Step 3: Check the missing-key path**

  Run (Git Bash): `env -u FIVESIM_API_KEY python -I phase0/fivesim_probe.py profile`
  Expected: a clear "FIVESIM_API_KEY not set" message, exit code 1, nothing printed that looks like a key.

- [ ] **Step 4: Commit** (if the repo exists yet; otherwise skip; the backend plan's Task 1 runs `git init`)

```bash
git add phase0/fivesim_probe.py phase0/README.md phase0/.gitignore
git commit -m "chore: add phase0 5SIM probe script"
```

### Task 2: Run the experiments and record the findings

**Needs the owner:** a 5SIM API key ("5sim protocol" type) set as `FIVESIM_API_KEY`, and about $1–2 on the 5SIM balance.

**Files:**
- Modify: `docs/5sim-api-reference.md`. Add a section `## Phase 0 results (YYYY-MM-DD)` and resolve each item under "UNVERIFIED".

- [ ] **Step 1: Baseline.** Run `profile` and record the `balance`, `frozen_balance` and `rating` values and their **currency** (compare with the 5SIM dashboard).
- [ ] **Step 2: Find a cheap offer.** Run `cheapest` and pick the cheapest in-stock country and product (C1, P1).
- [ ] **Step 3: maxPrice guard (should cost nothing).** Run `buy C1 P1 --operator any --max-price <half of the cheapest cost>`.
  Expected: refused. Record the exact error text and whether the balance changed.
- [ ] **Step 4: Cancel test.**
  - Run `buy C1 P1`, then `profile`.
  - Record how much was charged and whether it went to `frozen_balance`.
  - Immediately run `cancel ID`. If refused, retry every 30 s, recording each refusal text, until it succeeds.
  - Record the minimum wait, the status reached, and the balance after.
- [ ] **Step 5: Orders-list test.**
  - Run `buy C1 P1` again, and while it is open run `orders --limit 5`.
  - Record whether the open order appears, with `status` and an `sms` field.
  - Keep this order open for Step 6.
- [ ] **Step 6: Timeout test.**
  - Run `watch ID` on the order from Step 5 until 5SIM ends it (expect `TIMEOUT` after about 15 minutes).
  - Record the final status, when the refund appeared, and the balance.
- [ ] **Step 7: Ban test.**
  - Run `buy C1 P1`, then `ban ID`.
  - Record the response text, the status, and whether the balance is refunded. A refusal is also a finding.
- [ ] **Step 8: Rating.** Run `profile`. Record the `rating` compared with the Step 1 baseline.
- [ ] **Step 9: Write up.** In `docs/5sim-api-reference.md`:
  - fill in the Phase 0 section with the facts from Steps 1–8, quoting the exact error strings
  - remove each resolved item from "UNVERIFIED"
  - add one line per item saying whether the design (spec §7, §8, §9) holds or must change

  Specifically answer:
  - Is `maxPrice` with `operator=any` enforced?
  - Is there a minimum cancel wait?
  - Are TIMEOUT and BANNED refunded automatically?
  - Does the orders list show live SMS?
- [ ] **Step 10: Report.** Tell the owner the findings in plain words. If anything contradicts the spec, stop and revise the spec before backend Task 9 (orders, buying) begins.
