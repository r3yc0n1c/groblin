#!/usr/bin/env python3
"""
bench_summary.py — parses `go test -bench` output and prints a table
you can copy straight into your resume or README.

Usage:
    go test ./internal/crawler/ -bench=. -benchtime=10s -benchmem -count=3 \
        | tee bench.txt
    python3 scripts/bench_summary.py bench.txt
"""

import re
import sys
from collections import defaultdict

BENCH_RE = re.compile(
    r"^(?P<name>Benchmark\S+)"          # BenchmarkFoo/bar-8
    r"\s+(?P<n>\d+)"                    # iterations
    r"\s+(?P<ns>[\d.]+)\s+ns/op"        # ns per op
    r"(?:.*?(?P<ppm>[\d.]+)\s+pages/min)?"  # optional pages/min custom metric
    r"(?:.*?(?P<bop>[\d.]+)\s+B/op)?"  # optional allocs
    r"(?:.*?(?P<aop>[\d.]+)\s+allocs/op)?", # optional allocs/op
    re.IGNORECASE,
)

def parse(path: str):
    rows = defaultdict(list)
    with open(path) as f:
        for line in f:
            m = BENCH_RE.match(line.strip())
            if not m:
                continue
            rows[m.group("name")].append({
                "n":   int(m.group("n")),
                "ns":  float(m.group("ns")),
                "ppm": float(m.group("ppm") or 0),
                "bop": float(m.group("bop") or 0),
                "aop": float(m.group("aop") or 0),
            })
    return rows

def avg(lst, key):
    vals = [r[key] for r in lst if r[key]]
    return sum(vals) / len(vals) if vals else 0

def fmt_ns(ns: float) -> str:
    if ns >= 1_000_000_000:
        return f"{ns/1e9:.2f} s"
    if ns >= 1_000_000:
        return f"{ns/1e6:.2f} ms"
    if ns >= 1_000:
        return f"{ns/1e3:.1f} µs"
    return f"{ns:.0f} ns"

def main():
    path = sys.argv[1] if len(sys.argv) > 1 else "bench.txt"
    rows = parse(path)

    print("\n" + "═" * 80)
    print("  CRAWLER BENCHMARK SUMMARY")
    print("═" * 80)
    print(f"  {'Benchmark':<42} {'Avg ns/op':>12} {'pages/min':>12} {'B/op':>8} {'allocs':>7}")
    print("  " + "─" * 78)

    highlight = None
    for name, runs in sorted(rows.items()):
        ns  = avg(runs, "ns")
        ppm = avg(runs, "ppm")
        bop = avg(runs, "bop")
        aop = avg(runs, "aop")

        ppm_str = f"{ppm:>10,.0f}" if ppm else "          –"
        bop_str = f"{bop:>6,.0f}" if bop else "     –"
        aop_str = f"{aop:>5,.0f}" if aop else "    –"

        short = name.replace("Benchmark", "").replace("_", " ")
        print(f"  {short:<42} {fmt_ns(ns):>12} {ppm_str}  {bop_str}  {aop_str}")

        if "Throughput" in name and ppm:
            highlight = ppm

    print("  " + "─" * 78)
    if highlight:
        print(f"\n  🏆  HEADLINE: {highlight:,.0f} pages / min  (use this on your resume)\n")
    print("═" * 80 + "\n")

    if highlight:
        print("Resume bullet point suggestion:")
        print(f'  "Built a concurrent Go web crawler achieving {highlight:,.0f}+ pages/min')
        print( '   across multiple e-commerce domains using Colly, goroutines, and')
        print( '   context-scoped timeouts; validated with Go benchmark tests."\n')

if __name__ == "__main__":
    main()
