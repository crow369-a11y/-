// Задание на «4», п. 3.2–3.3: умножение нижнетреугольной матрицы (строки
// разной длины) на обычную, сравнение статического и динамического распределения.
//
// Запуск:
//
//	matmultri n k T [-mode=static|dynamic] [-chunk=1] [-progress=true] [-seed=42]
//
// Пример:
//
//	./matmultri 2000 2000 8 dynamic
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"lab2/internal/matrix"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "использование: matmultri n k T [-mode=static|dynamic] [-chunk=1] [-progress=true] [-seed=42]")
		os.Exit(2)
	}
	n := atoiOrDie(os.Args[1], "n")
	k := atoiOrDie(os.Args[2], "k")
	threads := atoiOrDie(os.Args[3], "T")

	fs := flag.NewFlagSet("matmultri", flag.ExitOnError)
	mode := fs.String("mode", "static", "раздача строк: static (блоки поровну) или dynamic (воркеры берут порции из счётчика)")
	chunk := fs.Int("chunk", 1, "размер порции строк в dynamic-режиме")
	showProgress := fs.Bool("progress", true, "печатать прогресс умножения")
	seed := fs.Int64("seed", 42, "зерно генератора случайных чисел")
	fs.Parse(os.Args[4:])

	rng := rand.New(rand.NewSource(*seed))
	fmt.Printf("A — нижнетреугольная %d×%d (хранится %d элементов), B %d×%d, потоков: %d, режим: %s, порция: %d\n",
		n, n, n*(n+1)/2, n, k, threads, *mode, *chunk)

	t0 := time.Now()
	a := matrix.RandomTri(n, 10, rng)
	b := matrix.Random(n, k, 10, rng)
	fmt.Printf("Генерация матриц: %v (в замер не входит)\n", time.Since(t0).Round(time.Millisecond))

	var progress atomic.Int64
	var stopProgress func()
	if *showProgress {
		stopProgress = matrix.StartProgressPrinter(&progress, int64(n), 200*time.Millisecond)
	}

	start := time.Now()
	c, err := matrix.MultiplyTri(a, b, threads, *mode, *chunk, &progress)
	elapsed := time.Since(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
	if stopProgress != nil {
		stopProgress()
	}

	fmt.Printf("Время умножения: %.6f с\n", elapsed.Seconds())
	fmt.Printf("Контрольная сумма: %d\n", c.Checksum())
	if n <= 10 && k <= 10 {
		fmt.Printf("Матрица C (%d×%d):\n%s", n, k, c.String())
	}
}

func atoiOrDie(s, what string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "некорректное значение %s (%q): %v\n", what, s, err)
		os.Exit(2)
	}
	return v
}
