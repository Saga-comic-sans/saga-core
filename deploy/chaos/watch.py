#!/usr/bin/env python3
"""Print the saga network's state changes as they happen, in plain language."""

import json
import os
import subprocess
import sys
import time

TARGET = os.environ.get("CHAOS_TARGET", "compose")
HOSPITALS = os.environ.get("CHAOS_HOSPITALS", "a b c").split()
HOST = os.environ.get("CHAOS_HOST", "localhost")
INTERVAL = float(os.environ.get("WATCH_INTERVAL", "2"))
NAMES = dict(p.split("=", 1) for p in os.environ.get("DEMO_NAMES", "a=Alger b=Oran c=Constantine d=Tlemcen").split())

RED, GREEN, YELLOW, CYAN, DIM, BOLD, RESET = "\033[31m", "\033[32m", "\033[33m", "\033[36m", "\033[2m", "\033[1m", "\033[0m"
GOOD = {"ok", "pd", "leader", "follower", "up"}


def name(node):
    return NAMES.get(node.removeprefix("node-"), node)


def fetch(h, port_inner, port_base, path):
    if TARGET == "incus":
        cmd = ["incus", "exec", f"hosp-{h}", "--", "curl", "-fsS", "--max-time", "3", f"http://127.0.0.1:{port_inner}{path}"]
    else:
        idx = HOSPITALS.index(h) + 1
        cmd = ["curl", "-fsS", "--max-time", "3", f"http://{HOST}:{port_base}{idx}{path}"]
    try:
        out = subprocess.run(cmd, capture_output=True, text=True, timeout=6).stdout
        return json.loads(out) if out else None
    except (subprocess.TimeoutExpired, json.JSONDecodeError, FileNotFoundError):
        return None


def snapshot():
    s = {}
    for h in HOSPITALS:
        node = f"node-{h}"
        d = fetch(h, 8080, 808, "/healthz")
        if d is None:
            s[f"{node}|api"] = "down"
        else:
            s[f"{node}|api"] = "up"
            s[f"{node}|status"] = d.get("status", "?")
            s[f"{node}|cluster"] = (d.get("cluster") or {}).get("source", "?")
            for peer, v in ((d.get("nats") or {}).get("peers") or {}).items():
                s[f"{node}|peer|{peer}"] = (v or {}).get("nats", "?")
        p = fetch(h, 7080, 708, "/status")
        if p is None:
            s[f"{node}|pd"] = "down"
        else:
            s[f"{node}|pd"] = p.get("role", "?")
            if p.get("role") == "leader":
                s["pd|leader"] = node
                s["pd|term"] = str(p.get("term", "?"))
    return s


def backup(h):
    d = fetch(h, 9080, 918, "/healthz")
    if d is None:
        return "down"
    b = d.get("backup") or {}
    q = b.get("queue_size", 0)
    if b.get("under_replicated"):
        return f"under ({q} queued)"
    return "ok" if not q else f"{q} queued"


def table(title):
    s = snapshot()
    peers = [f"node-{h}" for h in HOSPITALS]
    cell = lambda v: {"ok": f"{GREEN}ok{RESET}", "up": f"{GREEN}up{RESET}", "pd": "pd", "leader": f"{CYAN}leader{RESET}"}.get(v, f"{RED}{v}{RESET}" if v in ("down", "unreachable") else (f"{YELLOW}{v}{RESET}" if v not in ("follower", "-") else v))
    head = ["hospital", "backend", "PD", "membership"] + [f"→ {name(p)}" for p in peers] + ["backups"]
    rows = []
    for h in HOSPITALS:
        n = f"node-{h}"
        links = [("-" if p == n else s.get(f"{n}|peer|{p}", "?")) for p in peers]
        rows.append([name(n), s.get(f"{n}|status", s.get(f"{n}|api", "?")), s.get(f"{n}|pd", "?"), s.get(f"{n}|cluster", "?")] + links + [backup(h)])
    widths = [max(len(head[i]), *(len(r[i]) for r in rows)) for i in range(len(head))]
    print(f"\n  {BOLD}{title}{RESET}  {DIM}{time.strftime('%H:%M:%S')} · PD leader: {name(s['pd|leader']) if s.get('pd|leader') else 'none'}{RESET}")
    print("  " + "  ".join(f"{DIM}{head[i]:<{widths[i]}}{RESET}" for i in range(len(head))))
    for r in rows:
        print("  " + "  ".join(cell(r[i]) + " " * (widths[i] - len(r[i])) if i else f"{r[i]:<{widths[i]}}" for i in range(len(r))))
    sys.stdout.flush()


def describe(key, old, new):
    parts = key.split("|")
    if parts[0] == "pd":
        if parts[1] == "leader":
            return "★", CYAN, f"PD leader: {name(old) if old else 'none'} → {name(new) if new else 'none (election in progress)'}"
        return None
    who = name(parts[0])
    what = parts[1]
    if what == "api":
        return ("✖", RED, f"{who}: backend not answering") if new == "down" else ("✔", GREEN, f"{who}: backend answering again")
    if what == "status":
        return ("✔", GREEN, f"{who}: healthy again") if new == "ok" else ("⚠", YELLOW, f"{who}: {new}")
    if what == "cluster":
        if new == "cache":
            return "⚠", YELLOW, f"{who}: PD unreachable, keeps running on its cached member list"
        return "✔", GREEN, f"{who}: membership from PD again"
    if what == "pd":
        if new == "down":
            return "✖", RED, f"{who}: PD down"
        if old == "down":
            return "✔", GREEN, f"{who}: PD back as {new}"
        return "•", CYAN, f"{who}: PD {old} → {new}"
    if what == "peer":
        peer = name(parts[2])
        if new == "ok":
            return "✔", GREEN, f"{who} ⇄ {peer}: link restored"
        return "✖", RED, f"{who} ⇄ {peer}: link {new}"
    return None


def main():
    prev = snapshot()
    print(f"{DIM}  watching {', '.join(name('node-' + h) for h in HOSPITALS)} every {INTERVAL:g}s{RESET}", flush=True)
    while True:
        time.sleep(INTERVAL)
        cur = snapshot()
        for key in sorted(set(prev) | set(cur)):
            old, new = prev.get(key), cur.get(key)
            if old == new or new is None:
                continue
            d = describe(key, old, new)
            if d:
                icon, color, text = d
                print(f"  {DIM}{time.strftime('%H:%M:%S')}{RESET} {color}{icon} {text}{RESET}", flush=True)
        prev = cur


if __name__ == "__main__":
    try:
        if len(sys.argv) > 2 and sys.argv[1] == "--table":
            table(sys.argv[2])
            sys.exit(0)
        main()
    except KeyboardInterrupt:
        sys.exit(0)
