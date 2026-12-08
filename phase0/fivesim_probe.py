"""Throwaway probe for the 5SIM API (Vesmo Phase 0). Standard library only.

Usage: python -I phase0/fivesim_probe.py <command> [args]
Never prints or logs the API key.
"""
import argparse
import decimal
import json
import os
import sys
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

BASE = "https://5sim.net/v1"
KEY_FILE = os.path.expanduser("~/.vesmo/fivesim_api_key")
LOG = Path(__file__).resolve().parent / "results" / "log.txt"
OPEN_STATUSES = {"PENDING", "RECEIVED"}


def now():
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def emit(text):
    """Print and append to the log with a timestamp."""
    print(text)
    try:
        LOG.parent.mkdir(parents=True, exist_ok=True)
        with open(LOG, "a", encoding="utf-8") as f:
            f.write(f"[{now()}] {text}\n")
    except OSError as e:
        print(f"(log write failed: {e})", file=sys.stderr)


def die(code, text):
    emit(text)
    sys.exit(code)


def load_key():
    key = os.environ.get("FIVESIM_API_KEY", "").strip()
    if key:
        return key
    try:
        with open(KEY_FILE, encoding="utf-8") as f:
            key = f.readline().strip()
    except OSError:
        key = ""
    if not key:
        print(f"FIVESIM_API_KEY not set and no key file at {KEY_FILE}", file=sys.stderr)
        sys.exit(1)
    return key


def http_get(path, auth=True, **kw):
    """GET BASE+path. Returns raw body text. Exits 2 on any HTTP/network error."""
    headers = {"Accept": "application/json"}
    if auth:
        headers["Authorization"] = "Bearer " + load_key()
    req = urllib.request.Request(BASE + path, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            return r.read().decode("utf-8", "replace")
    except urllib.error.HTTPError as e:
        body = e.read().decode("utf-8", "replace")
        die(2, f"HTTP {e.code}: {body}")
    except (urllib.error.URLError, OSError) as e:
        die(2, f"Network error: {e}")


def parse(body):
    try:
        return json.loads(body)
    except ValueError:
        return body  # plain-text success body


def pretty(obj):
    return obj if isinstance(obj, str) else json.dumps(obj, indent=2, ensure_ascii=False)


def api(path):
    return parse(http_get(path))


def snapshot():
    p = api("/user/profile")
    if isinstance(p, dict):
        return f"snapshot: balance={p.get('balance')} frozen_balance={p.get('frozen_balance')}"
    return f"snapshot: {p}"


def cmd_profile(a):
    emit(pretty(api("/user/profile")))


def cmd_cheapest(a):
    path = "/guest/prices" + (f"?country={a.country}" if a.country else "")
    data = json.loads(http_get(path, auth=False), parse_float=decimal.Decimal)
    rows = []
    for country, prods in data.items():
        for product, ops in prods.items():
            for op, v in ops.items():
                if isinstance(v, dict) and v.get("count", 0) > 0 and "cost" in v:
                    rows.append((v["cost"], country, product, op, v["count"], v.get("rate", "-")))
    rows.sort(key=lambda r: (r[0], r[1], r[2], r[3]))
    emit("country product operator cost count rate")
    for cost, country, product, op, count, rate in rows[:10]:
        emit(f"{country} {product} {op} {cost} {count} {rate}")


def cmd_buy(a):
    path = f"/user/buy/activation/{a.country}/{a.operator}/{a.product}"
    if a.max_price:
        path += f"?maxPrice={a.max_price}"
    emit(pretty(api(path)))
    emit(snapshot())


def cmd_check(a):
    emit(pretty(api(f"/user/check/{a.id}")))
    emit(snapshot())


def cmd_watch(a):
    try:
        while True:
            o = api(f"/user/check/{a.id}")
            status = o.get("status") if isinstance(o, dict) else None
            sms = o.get("sms") or [] if isinstance(o, dict) else []
            emit(f"{now()} status={status} sms={len(sms)} {snapshot()}")
            if sms or status not in OPEN_STATUSES:
                emit(pretty(o))
                return
            time.sleep(a.every)
    except KeyboardInterrupt:
        emit(f"Interrupted. Order {a.id} may still be open; check it with: check {a.id}")
        sys.exit(130)


def make_action(name):
    def run(a):
        created = None
        pre = api(f"/user/check/{a.id}")
        if isinstance(pre, dict):
            created = pre.get("created_at")
        resp = api(f"/user/{name}/{a.id}")
        emit(pretty(resp))
        emit(snapshot())
        if isinstance(resp, dict) and resp.get("created_at"):
            created = resp["created_at"]
        if created:
            t = datetime.fromisoformat(created.replace("Z", "+00:00"))
            secs = (datetime.now(timezone.utc) - t).total_seconds()
            emit(f"seconds since created_at: {secs:.0f}")
        else:
            emit("seconds since created_at: unknown")
    return run


def cmd_orders(a):
    emit(pretty(api(f"/user/orders?category=activation&limit={a.limit}&order=id&reverse=true")))


def main():
    p = argparse.ArgumentParser(description="5SIM API probe")
    sub = p.add_subparsers(dest="cmd", required=True)
    sub.add_parser("profile").set_defaults(fn=cmd_profile)
    s = sub.add_parser("cheapest")
    s.add_argument("--country")
    s.set_defaults(fn=cmd_cheapest)
    s = sub.add_parser("buy")
    s.add_argument("country")
    s.add_argument("product")
    s.add_argument("--operator", default="any")
    s.add_argument("--max-price")
    s.set_defaults(fn=cmd_buy)
    s = sub.add_parser("check")
    s.add_argument("id")
    s.set_defaults(fn=cmd_check)
    s = sub.add_parser("watch")
    s.add_argument("id")
    s.add_argument("--every", type=float, default=5)
    s.set_defaults(fn=cmd_watch)
    for name in ("cancel", "ban", "finish"):
        s = sub.add_parser(name)
        s.add_argument("id")
        s.set_defaults(fn=make_action(name))
    s = sub.add_parser("orders")
    s.add_argument("--limit", type=int, default=10)
    s.set_defaults(fn=cmd_orders)
    a = p.parse_args()
    emit(f"$ {a.cmd} " + " ".join(sys.argv[2:]))
    a.fn(a)


if __name__ == "__main__":
    main()
