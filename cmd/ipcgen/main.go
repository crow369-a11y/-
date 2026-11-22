// Процесс-генератор (задание «4», п. 3.1). Это отдельный процесс ОС: он
// генерирует две матрицы заданных размеров и передаёт их вычислителю через
// свой стандартный поток вывода (stdout), который вычислитель подключает
// как конец канала (pipe). Данные — двоичным форматом, служебные сообщения —
// в stderr, чтобы они не перемешивались с потоком данных.
//
// Запуск: ipcgen n m k [-seed=42]
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"time"

	"lab2/internal/matrix"
)

func main() {
	if len(os.Args) < 4 {
		fmt.Fprintln(os.Stderr, "использование: ipcgen n m k [-seed=42]")
		os.Exit(2)
	}
	n := atoiOrDie(os.Args[1], "n")
	m := atoiOrDie(os.Args[2], "m")
	k := atoiOrDie(os.Args[3], "k")

	fs := flag.NewFlagSet("ipcgen", flag.ExitOnError)
	seed := fs.Int64("seed", 42, "зерно генератора случайных чисел")
	fs.Parse(os.Args[4:])

	rng := rand.New(rand.NewSource(*seed))
	t0 := time.Now()
	a := matrix.Random(n, m, 10, rng)
	b := matrix.Random(m, k, 10, rng)
	fmt.Fprintf(os.Stderr, "генератор [%d]: сгенерировал A %d×%d и B %d×%d за %v\n",
		os.Getpid(), n, m, m, k, time.Since(t0).Round(time.Millisecond))

	// bufio.Writer накапливает байты в памяти и пишет в pipe крупными кусками —
	// меньше системных вызовов.
	out := bufio.NewWriterSize(os.Stdout, 1<<20) // буфер 1 МиБ
	if err := matrix.EncodeMatrix(out, a); err != nil {
		fmt.Fprintln(os.Stderr, "генератор: ошибка записи A:", err)
		os.Exit(1)
	}
	if err := matrix.EncodeMatrix(out, b); err != nil {
		fmt.Fprintln(os.Stderr, "генератор: ошибка записи B:", err)
		os.Exit(1)
	}
	// Flush обязателен: без него хвост данных остался бы в буфере и потерялся бы
	// при завершении процесса.
	if err := out.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "генератор: ошибка записи (pipe):", err)
		os.Exit(1)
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
