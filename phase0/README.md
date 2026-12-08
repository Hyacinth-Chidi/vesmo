# Phase 0: 5SIM probe

Throwaway CLI to learn how 5SIM charges and refunds. Standard library only.

    python -I phase0/fivesim_probe.py <command> [args]

## API key

Either set an environment variable (PowerShell):

    $env:FIVESIM_API_KEY = "<your 5sim protocol key>"

Git Bash: `export FIVESIM_API_KEY=...`

Or create the file `%USERPROFILE%\.vesmo\fivesim_api_key` containing the key on its first line.
The env var wins if both exist. The key is never printed or logged. `cheapest` needs no key.

## Commands

- `profile`
- `cheapest [--country C]`
- `buy COUNTRY PRODUCT [--operator any] [--max-price 0.1234]`
- `check ID`
- `watch ID [--every 5]` (Ctrl-C prints the open order id)
- `cancel ID` / `ban ID` / `finish ID`
- `orders [--limit 10]`

Everything is appended with timestamps to `phase0/results/log.txt` (git-ignored).
HTTP errors print `HTTP <status>: <raw body>` and exit 2.

## Run-sheet

The paid experiments are defined in the plan's Task 2; follow them in order and record
balance/frozen_balance snapshots before and after each step.
