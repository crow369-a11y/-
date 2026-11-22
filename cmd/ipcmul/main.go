// Вычислитель (задание «4», п. 3.1). Запускает дочерний процесс-генератор,
// принимает от него матрицы через канал (pipe — это stdout дочернего процесса),
// замеряет время передачи, затем умножает матрицы многопоточно, как в задании «3»,
// с выводом прогресса.
//
// Запуск: ipcmul n m k T [-gen=путь] [-seed=42] [-progress=false]
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"time"

	"lab2/internal/matrix"
)

func main() {
	if len(os.Args) < 5 {
		fmt.Fprintln(os.Stderr, "использование: ipcmul n m k T [-gen=путь/к/ipcgen] [-seed=42] [-progress=false]")
		os.Exit(2)
	}
	n := atoiOrDie(os.Args[1], "n")
	m := atoiOrDie(os.Args[2], "m")
	k := atoiOrDie(os.Args[3], "k")
	threads := atoiOrDie(os.Args[4], "T")

	fs := flag.NewFlagSet("ipcmul", flag.ExitOnError)
	genPath := fs.String("gen", defaultGenPath(), "путь к исполняемому файлу процесса-генератора")
	showProgress := fs.Bool("progress", false, "печатать прогресс умножения")
	seed := fs.Int64("seed", 42, "зерно генератора случайных чисел")
	fs.Parse(os.Args[5:])

	// Запуск дочернего процесса-генератора. Родитель и потомок — независимые
	// процессы со своей памятью; единственный канал связи между ними — pipe.
	cmd := exec.Command(*genPath,
		strconv.Itoa(n), strconv.Itoa(m), strconv.Itoa(k),
		"-seed", strconv.FormatInt(*seed, 10))
	cmd.Stderr = os.Stderr // сообщения генератора видим, но они не попадают в поток данных
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "не удалось получить stdout генератора:", err)
		os.Exit(1)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "не удалось запустить генератор %q: %v\n(соберите его: go build -o bin/ ./cmd/...)\n", *genPath, err)
		os.Exit(1)
	}

	// Чтение матриц из канала. Замер начинается перед чтением и заканчивается,
	// когда обе матрицы приняты целиком: получатель знает размеры из заголовка
	// и читает ровно нужное число байтов, обрыв ловится как ошибка.
	readStart := time.Now()
	br := bufio.NewReaderSize(stdout, 1<<20)
	a, err := matrix.DecodeMatrix(br)
	if err != nil {
		fmt.Fprintln(os.Stderr, "не удалось принять матрицу A:", err)
		os.Exit(1)
	}
	b, err := matrix.DecodeMatrix(br)
	if err != nil {
		fmt.Fprintln(os.Stderr, "не удалось принять матрицу B:", err)
		os.Exit(1)
	}
	transfer := time.Since(readStart)
	if err := cmd.Wait(); err != nil {
		fmt.Fprintln(os.Stderr, "генератор завершился с ошибкой:", err)
		os.Exit(1)
	}
	fmt.Printf("Получено по pipe: A %d×%d, B %d×%d (время передачи, включая генерацию: %.6f с)\n",
		a.Rows, a.Cols, b.Rows, b.Cols, transfer.Seconds())

	// Дальше умножение — как в задании «3».
	var progress atomic.Int64
	var stopProgress func()
	if *showProgress {
		stopProgress = matrix.StartProgressPrinter(&progress, int64(a.Rows), 200*time.Millisecond)
	}
	start := time.Now()
	c, err := matrix.MultiplyParallel(a, b, threads, "itj", &progress)
	elapsed := time.Since(start)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ошибка умножения:", err)
		os.Exit(1)
	}
	if stopProgress != nil {
		stopProgress()
	}

	fmt.Printf("Время передачи: %.6f с\n", transfer.Seconds())
	fmt.Printf("Время умножения: %.6f с\n", elapsed.Seconds())
	fmt.Printf("Контрольная сумма: %d\n", c.Checksum())
}

// defaultGenPath ищет генератор в каталоге рядом с исполняемым файлом
// вычислителя (мы кладём оба в bin/), иначе рассчитывает на PATH.
func defaultGenPath() string {
	name := "ipcgen"
	if runtime.GOOS == "windows" {
		name = "ipcgen.exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return name
}

func atoiOrDie(s, what string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		fmt.Fprintf(os.Stderr, "некорректное значение %s (%q): %v\n", what, s, err)
		os.Exit(2)
	}
	return v
}
