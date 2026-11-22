// Задание на «5»: возведение квадратной матрицы в степень A^p.
// p−1 последовательных умножений: R₁ = A, Rₛ₊₁ = Rₛ · A.
//
// Потоки-воркеры создаются ОДИН РАЗ и живут до конца вычислений; в конце
// каждого шага они синхронизируются барьером (свой барьер на мьютексе и
// условной переменной), после чего два буфера меняются ролями.
//
// Запуск:
//
//	matpow n p T [-mode=pool|recreate|nobarrier] [-mod=1000000007] [-progress=true] [-seed=42]
//
// Пример:
//
//	./matpow 800 6 4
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
		fmt.Fprintln(os.Stderr, "использование: matpow n p T [-mode=pool|recreate|nobarrier] [-mod=1000000007] [-progress=true] [-seed=42]")
		os.Exit(2)
	}
	n := atoiOrDie(os.Args[1], "n")
	p := atoiOrDie(os.Args[2], "p")
	threads := atoiOrDie(os.Args[3], "T")

	fs := flag.NewFlagSet("matpow", flag.ExitOnError)
	mode := fs.String("mode", "pool", "pool: постоянные воркеры + барьер; recreate: воркеры создаются заново на каждом шаге; nobarrier: демонстрация работы без барьера (результат неверный)")
	mod := fs.Int64("mod", matrix.DefaultMod, "модуль арифметики (защита от переполнения)")
	showProgress := fs.Bool("progress", true, "печатать прогресс (всего (p−1)·n строк)")
	seed := fs.Int64("seed", 42, "зерно генератора случайных чисел")
	fs.Parse(os.Args[4:])

	rng := rand.New(rand.NewSource(*seed))
	fmt.Printf("A^%d, A %d×%d, потоков: %d, режим: %s, модуль: %d\n", p, n, n, threads, *mode, *mod)

	t0 := time.Now()
	a := matrix.Random(n, n, 10, rng)
	fmt.Printf("Генерация матрицы: %v (в замер не входит)\n", time.Since(t0).Round(time.Millisecond))

	// Прогресс по ВСЕЙ работе: (p−1)·n строк, счётчик копится через все шаги.
	var progress atomic.Int64
	var stopProgress func()
	if *showProgress {
		stopProgress = matrix.StartProgressPrinter(&progress, int64(p-1)*int64(n), 200*time.Millisecond)
	}

	start := time.Now()
	var c *matrix.Matrix
	var err error
	switch *mode {
	case "pool":
		c, err = matrix.PowerParallel(a, p, threads, *mod, &progress)
	case "recreate":
		c, err = matrix.PowerParallelRecreate(a, p, threads, *mod, &progress)
	case "nobarrier":
		c, err = matrix.PowerNoBarrier(a, p, threads, *mod, &progress)
	default:
		err = fmt.Errorf("неизвестный режим %q (допустимо pool, recreate, nobarrier)", *mode)
	}
	elapsed := time.Since(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ошибка:", err)
		os.Exit(1)
	}
	if stopProgress != nil {
		stopProgress()
	}

	fmt.Printf("Время возведения в степень: %.6f с\n", elapsed.Seconds())
	fmt.Printf("Контрольная сумма: %d\n", c.Checksum())
	if n <= 10 {
		fmt.Printf("Матрица A^%d (%d×%d):\n%s", p, n, n, c.String())
	}
	if *mode == "nobarrier" {
		fmt.Println("Внимание: режим nobarrier — результат «смесь шагов», он НЕ совпадает с правильным (см. отчёт).")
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
