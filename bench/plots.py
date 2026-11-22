#!/usr/bin/env python3
"""Построение обязательных графиков лабораторной из сырых CSV.

Методика п. 6 задания: для каждой точки берут 5 замеров, отбрасывают
самое большое и самое маленькое значение и усредняют оставшиеся 3.
Это делает trimmed_mean().

Использование (из корня проекта):
    python3 bench/plots.py --results results --pcores 8 --lcores 12
"""

import argparse
import csv
import os
from collections import defaultdict

import matplotlib

matplotlib.use("Agg")  # без GUI: только файлы PNG
import matplotlib.pyplot as plt


def trimmed_mean(xs):
    xs = sorted(xs)
    if len(xs) >= 5:
        xs = xs[1:-1]  # отбросить min и max
    return sum(xs) / len(xs)


def load(path):
    with open(path, newline="") as f:
        return list(csv.DictReader(f))


def agg(rows, key_fields, val_field):
    """Сгруппировать замеры по ключу и усреднить по методике."""
    groups = defaultdict(list)
    for r in rows:
        key = tuple(r[k] for k in key_fields)
        groups[key].append(float(r[val_field]))
    return {k: trimmed_mean(v) for k, v in groups.items()}


def save(fig, out, name):
    path = os.path.join(out, name)
    fig.tight_layout()
    fig.savefig(path, dpi=150)
    plt.close(fig)
    print("сохранено:", path)


# Редкие деления оси X: подписывать каждое значение потоков нельзя —
# подписи 1..24 слипаются в нечитаемую кашу.
XTICKS = [1, 2, 3, 4, 6, 8, 12, 16, 24, 48, 96]


def xticks_for(threads):
    tmax = max(threads)
    return [t for t in XTICKS if t <= tmax]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--results", default="results")
    ap.add_argument("--pcores", type=int, default=8, help="число физических ядер")
    ap.add_argument("--lcores", type=int, default=12, help="число логических процессоров")
    args = ap.parse_args()
    res = args.results

    # ---------- «3»: время и ускорение по числу потоков ----------
    rows = load(os.path.join(res, "bench3.csv"))
    times = agg(rows, ("size", "threads"), "time_s")
    sizes = sorted({int(r["size"]) for r in rows})
    threads = sorted({int(r["threads"]) for r in rows})

    fig, ax = plt.subplots(figsize=(8, 5))
    for n in sizes:
        ys = [times[(str(n), str(t))] for t in threads]
        ax.plot(threads, ys, marker="o", label=f"{n}×{n}")
    ax.set_title("Время умножения матриц в зависимости от числа потоков")
    ax.set_xlabel("Число потоков (горутин-воркеров)")
    ax.set_ylabel("Время умножения, с")
    ax.set_xticks(xticks_for(threads))
    ax.grid(True, alpha=0.4)
    ax.legend(title="Размер матрицы")
    save(fig, res, "bench3_time.png")

    fig, ax = plt.subplots(figsize=(8, 5))
    for n in sizes:
        t1 = times[(str(n), "1")]
        ys = [t1 / times[(str(n), str(t))] for t in threads]
        ax.plot(threads, ys, marker="o", label=f"{n}×{n}")
    ideal = list(range(1, threads[-1] + 1))
    ax.plot(ideal, ideal, "--", color="gray", label="Идеальное ускорение S = T")
    # Ограничиваем Y интересной областью: линия идеала S=T до 96 сделала бы
    # кривые данных плоской полоской у нуля.
    smax = 0.0
    for _n in sizes:
        _t1 = times[(str(_n), "1")]
        for _t in threads:
            smax = max(smax, _t1 / times[(str(_n), str(_t))])
    ymax = max(12, int(smax) + 2)
    ax.set_ylim(0, ymax)
    ax.set_xlim(0, max(threads) * 1.02)
    for x, lab, style, dy in ((args.pcores, f"Физические ядра ({args.pcores})", ":", 0.95),
                              (args.lcores, f"Логические процессоры ({args.lcores})", "-.", 0.80)):
        if x <= threads[-1]:
            ax.axvline(x, color="red", linestyle=style, alpha=0.7)
            ax.text(x + 0.8, ymax * dy, lab, color="red", fontsize=9)
    ax.set_title("Ускорение S(T) = t(1)/t(T) в зависимости от числа потоков")
    ax.set_xlabel("Число потоков")
    ax.set_ylabel("Ускорение, раз")
    ax.set_xticks(xticks_for(threads))
    ax.grid(True, alpha=0.4)
    ax.legend()
    save(fig, res, "bench3_speedup.png")

    fig, ax = plt.subplots(figsize=(8, 5))
    for n in sizes:
        t1 = times[(str(n), "1")]
        ys = [t1 / times[(str(n), str(t))] / t for t in threads]
        ax.plot(threads, ys, marker="o", label=f"{n}×{n}")
    ax.axhline(1.0, color="gray", linestyle="--", label="Идеал E = 1")
    ax.set_title("Эффективность E(T) = S(T)/T в зависимости от числа потоков")
    ax.set_xlabel("Число потоков")
    ax.set_ylabel("Эффективность, доля")
    ax.set_xticks(xticks_for(threads))
    ax.grid(True, alpha=0.4)
    ax.legend(title="Размер матрицы")
    save(fig, res, "bench3_efficiency.png")

    # ---------- «3»/п. 2.4: порядок циклов itj vs ijk ----------
    orows = load(os.path.join(res, "order.csv"))
    otimes = agg(orows, ("size", "order"), "time_s")
    n = max(int(r["size"]) for r in orows)
    v_itj = otimes[(str(n), "itj")]
    v_ijk = otimes[(str(n), "ijk")]
    fig, ax = plt.subplots(figsize=(8, 4.5))
    bars = ax.bar(["i→t→j (itj)", "i→j→t (ijk)"], [v_itj, v_ijk], color=["#2a9d8f", "#e76f51"])
    for bar, v in zip(bars, (v_itj, v_ijk)):
        ax.text(bar.get_x() + bar.get_width() / 2, v, f"{v:.2f} с",
                ha="center", va="bottom", fontsize=10)
    ax.set_title(f"Однопоточное умножение {n}×{n}: влияние порядка циклов\n"
                 f"(выигрыш i→t→j в {v_ijk / v_itj:.1f} раза)")
    ax.set_ylabel("Время умножения, с")
    ax.grid(True, axis="y", alpha=0.4)
    save(fig, res, "order.png")

    # ---------- «4»: static vs dynamic ----------
    trows = load(os.path.join(res, "tri.csv"))
    ttimes = agg(trows, ("size", "mode", "chunk", "threads"), "time_s")
    tsizes = sorted({int(r["size"]) for r in trows})
    tthreads = sorted({int(r["threads"]) for r in trows})
    fig, axes = plt.subplots(1, len(tsizes), figsize=(5 * len(tsizes), 4.5), sharey=False)
    if len(tsizes) == 1:
        axes = [axes]
    for ax, n in zip(axes, tsizes):
        for mode, style in (("static", "-"), ("dynamic", "-")):
            ys = [ttimes[(str(n), mode, "1", str(t))] for t in tthreads]
            ax.plot(tthreads, ys, marker="o", linestyle=style,
                    label={"static": "Статическое (блоки)",
                           "dynamic": "Динамическое (очередь строк)"}[mode])
        ax.set_title(f"Треугольная матрица {n}×{n}")
        ax.set_xlabel("Число потоков")
        ax.set_ylabel("Время умножения, с")
        ax.set_xticks(xticks_for(tthreads))
        ax.grid(True, alpha=0.4)
        ax.legend()
    fig.suptitle("Статическое и динамическое распределение строк", fontsize=13)
    save(fig, res, "tri_static_dynamic.png")

    # ---------- «4»: передача по pipe против умножения ----------
    irows = load(os.path.join(res, "ipc.csv"))
    itrans = agg(irows, ("size",), "transfer_s")
    imul = agg(irows, ("size",), "multiply_s")
    isizes = sorted({int(r["size"]) for r in irows})
    th = sorted({int(r["threads"]) for r in irows})[0]
    x = range(len(isizes))
    w = 0.38
    fig, ax = plt.subplots(figsize=(7, 4.5))
    b1 = ax.bar([i - w / 2 for i in x], [itrans[(str(n),)] for n in isizes], w,
                label="Передача матриц по pipe (с генерацией)")
    b2 = ax.bar([i + w / 2 for i in x], [imul[(str(n),)] for n in isizes], w,
                label=f"Многопоточное умножение (T={th})")
    for bars in (b1, b2):
        for bar in bars:
            v = bar.get_height()
            ax.text(bar.get_x() + bar.get_width() / 2, v, f"{v:.3f}", ha="center", va="bottom", fontsize=9)
    ax.set_xticks(list(x))
    ax.set_xticklabels([f"{n}×{n}" for n in isizes])
    ax.set_title("Время передачи данных между процессами и время умножения")
    ax.set_xlabel("Размер матриц")
    ax.set_ylabel("Время, с")
    ax.grid(True, axis="y", alpha=0.4)
    ax.legend()
    save(fig, res, "ipc_transfer_vs_multiply.png")

    # ---------- «5»: возведение в степень ----------
    prows = load(os.path.join(res, "pow.csv"))
    ptimes = agg(prows, ("variant", "threads"), "time_s")
    pthreads = sorted({int(r["threads"]) for r in prows})
    n = prows[0]["size"]
    p = prows[0]["p"]
    fig, (ax1, ax2) = plt.subplots(1, 2, figsize=(12, 4.8))
    for variant, style in (("pool", "-"), ("recreate", "--")):
        ys = [ptimes[(variant, str(t))] for t in pthreads]
        ax1.plot(pthreads, ys, marker="o", linestyle=style,
                 label={"pool": "Постоянные воркеры + барьер",
                        "recreate": "Воркеры создаются заново на шаг"}[variant])
    ax1.set_title(f"A^{p} для матрицы {n}×{n}: время")
    ax1.set_xlabel("Число потоков")
    ax1.set_ylabel("Время, с")
    ax1.set_xticks(xticks_for(pthreads))
    ax1.grid(True, alpha=0.4)
    ax1.legend()
    pool_t1 = ptimes[("pool", "1")]
    ax2.plot(pthreads, [pool_t1 / ptimes[("pool", str(t))] for t in pthreads],
             marker="o", label="Постоянные воркеры + барьер")
    rec_t1 = ptimes[("recreate", "1")]
    ax2.plot(pthreads, [rec_t1 / ptimes[("recreate", str(t))] for t in pthreads],
             marker="s", linestyle="--", label="Воркеры создаются заново")
    ideal = list(range(1, pthreads[-1] + 1))
    ax2.plot(ideal, ideal, "--", color="gray", label="Идеальное ускорение S = T")
    pmax = max(pool_t1 / ptimes[("pool", str(t))] for t in pthreads)
    ax2.set_ylim(0, max(12, int(pmax) + 2))
    ax2.set_title(f"A^{p} для матрицы {n}×{n}: ускорение")
    ax2.set_xlabel("Число потоков")
    ax2.set_ylabel("Ускорение, раз")
    ax2.set_xticks(xticks_for(pthreads))
    ax2.grid(True, alpha=0.4)
    ax2.legend()
    save(fig, res, "pow_time_speedup.png")


if __name__ == "__main__":
    main()
