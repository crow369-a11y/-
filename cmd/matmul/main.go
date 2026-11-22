// Задание на «3»: многопоточное умножение матриц с выводом прогресса.
//
// Запуск:
//
//	matmul n m k T [-order=itj|ijk] [-progress=true] [-seed=42] [-racy=false]
//
// Пример:
//
//	./matmul 2000 1500 1800 8
//
// Здесь A — 2000×1500, B — 1500×1800, 8 потоков (горутин-воркеров).
package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"lab2/internal/matrix"
)

func main() {
	if len(os.Args) < 5 {
		fmt.Fprintln(os.Stderr, "использование: matmul n m k T [-order=itj|ijk] [-progress=true] [-seed=42] [-racy=false]")
		os.Exit(2)
	}
	n := atoiOrDie(os.Args[1], "n")
	m := atoiOrDie(os.Args[2], "m")
	k := atoiOrDie(os.Args[3], "k")
	threads := atoiOrDie(os.Args[4], "T")

	fs := flag.NewFlagSet("matmul", flag.ExitOnError)
	order := fs.String("order", "itj", "порядок циклов: itj (дружелюбен к кэшу) или ijk (школьный)")
	showProgress := fs.Bool("progress", true, "печатать прогресс умножения")
	seed := fs.Int64("seed", 42, "зерно генератора случайных чисел (фиксирует матрицы)")
	racy := fs.Bool("racy", false, "показать демонстрацию гонки данных на счётчике без синхронизации")
	fs.Parse(os.Args[5:])

	rng := rand.New(rand.NewSource(*seed))
	fmt.Printf("A %d×%d · B %d×%d, потоков: %d, порядок циклов: %s\n", n, m, m, k, threads, *order)

	// Генерация матриц. Замер времени умножения начинается ПОСЛЕ неё (п. 1.4).
	t0 := time.Now()
	a := matrix.Random(n, m, 10, rng) // элементы из [0; 9]
	b := matrix.Random(m, k, 10, rng)
	fmt.Printf("Генерация матриц: %v (в замер не входит)\n", time.Since(t0).Round(time.Millisecond))

	// Общий счётчик выполненных строк. Атомарный тип: инкременты из разных
	// горутин не теряются и не вызывают гонку данных.
	var progress atomic.Int64
	var stopProgress func()
	if *showProgress {
		stopProgress = matrix.StartProgressPrinter(&progress, int64(n), 200*time.Millisecond)
	}

	start := time.Now() // ЗАМЕР: только умножение
	c, err := matrix.MultiplyParallel(a, b, threads, *order, &progress)
	elapsed := time.Since(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
	if stopProgress != nil {
		stopProgress() // печатает финальные ровно 100%
	}

	fmt.Printf("Время умножения: %.6f с\n", elapsed.Seconds())
	fmt.Printf("Контрольная сумма: %d\n", c.Checksum())
	if n <= 10 && k <= 10 {
		fmt.Printf("Матрица C (%d×%d):\n%s", n, k, c.String())
	}
	if *racy {
		demoRacyCounter()
	}
}

// demoRacyCounter показывает, что происходит с общим счётчиком БЕЗ синхронизации:
// несколько горутин одновременно делают counter++, часть обновлений теряется,
// потому что «прочитал — увеличил — записал» у двух горутин перемешивается.
// Запустите программу через `go run -race ./cmd/matmul ... -racy`, чтобы детектор
// гонок указал на конкретные строки.
func demoRacyCounter() {
	const goroutines = 4
	const perGoroutine = 1_000_000
	var counter int64 // обычная переменная, никакого atomic — доступ без синхронизации
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perGoroutine; i++ {
				counter++ // гонка данных: неатомарные чтение-изменение-запись
			}
		}()
	}
	wg.Wait()
	fmt.Printf("Демонстрация гонки: ожидалось %d инкрементов, фактически %d (потеряно %d)\n",
		goroutines*perGoroutine, counter, goroutines*perGoroutine-counter)
}

func atoiOrDie(s, what string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "некорректное значение %s (%q): %v\n", what, s, err)
		os.Exit(2)
	}
	return v
}
