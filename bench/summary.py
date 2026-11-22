#!/usr/bin/env python3
"""Сводные таблицы по методике (5 замеров → отброс min/max → среднее 3) для отчёта."""
import csv, sys
from collections import defaultdict

RES = sys.argv[1] if len(sys.argv) > 1 else "results"

def trimmed(xs):
    xs = sorted(xs)
    if len(xs) >= 5: xs = xs[1:-1]
    return sum(xs)/len(xs)

def load(name):
    with open(f"{RES}/{name}") as f:
        return list(csv.DictReader(f))

rows = load('bench3.csv')
d = defaultdict(list)
for r in rows: d[(int(r['size']), int(r['threads']))].append(float(r['time_s']))
print("=== bench3: время (с) / ускорение / эффективность ===")
print("T | 500 t/S/E | 1000 t/S/E | 2000 t/S/E")
for t in sorted({k[1] for k in d}):
    line = f"{t:>3} |"
    for n in (500, 1000, 2000):
        if (n, t) in d:
            tm = trimmed(d[(n, t)]); t1 = trimmed(d[(n, 1)]); s = t1/tm
            line += f" {tm:7.3f} {s:5.2f} {s/t:5.2f} |"
    print(line)

rows = load('order.csv')
d = defaultdict(list)
for r in rows: d[r['order']].append(float(r['time_s']))
itj, ijk = trimmed(d['itj']), trimmed(d['ijk'])
print(f"\n=== order 2000: itj={itj:.2f}с ijk={ijk:.2f}с выигрыш={ijk/itj:.1f}x ===")

rows = load('tri.csv')
d = defaultdict(list)
for r in rows: d[(int(r['size']), r['mode'], int(r['threads']))].append(float(r['time_s']))
print("\n=== tri: static / dynamic (выигрыш dyn) ===")
for n in (500, 1000, 2000):
    for t in sorted({k[2] for k in d}):
        st, dy = trimmed(d[(n,'static',t)]), trimmed(d[(n,'dynamic',t)])
        print(f"  n={n} T={t:>3}: st={st:8.3f} dyn={dy:8.3f} x{st/dy:5.2f}")

rows = load('ipc.csv')
tx = defaultdict(list); mu = defaultdict(list)
for r in rows:
    tx[int(r['size'])].append(float(r['transfer_s'])); mu[int(r['size'])].append(float(r['multiply_s']))
print("\n=== ipc ===")
for n in sorted(tx):
    a, b = trimmed(tx[n]), trimmed(mu[n])
    print(f"  n={n}: перед={a:.3f}с умнож={b:.3f}с доля={a/(a+b)*100:.1f}%")

rows = load('pow.csv')
d = defaultdict(list)
for r in rows: d[(r['variant'], int(r['threads']))].append(float(r['time_s']))
print("\n=== pow ===")
t1p = trimmed(d[('pool',1)])
for t in sorted({k[1] for k in d}):
    p, rc = trimmed(d[('pool',t)]), trimmed(d[('recreate',t)])
    print(f"  T={t:>3}: pool={p:7.3f} S={t1p/p:5.2f} | recreate={rc:7.3f} S={t1p/rc:5.2f} | Δ={rc-p:+.3f}с ({(rc-p)/p*100:+.1f}%)")
