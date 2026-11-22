// bench — измерительный стенд лабораторной. Запускает программы многократно,
// пишет «сырые» замеры в CSV. Обработку (методика п. 6: 5 замеров → отбросить
// min и max → усреднить 3 средних) и построение графиков делает bench/plots.py.
//
// Перед запуском соберите программы:
//
//	go build -o bin/ ./cmd/...
//
// Запуск (из корня модуля):
//
//	go run ./bench -suite=all -bin=bin -out=results -reps=5
//
// Суиты:
//
//	bench3 — время × потоки для размеров 500/1000/2000 (задание «3»)
//	order  — однопоточно itj vs ijk на самом большом размере (п. 2.4)
//	tri    — static vs dynamic для треугольной матрицы (задание «4»)
//	ipc    — время передачи по pipe и время умножения (задание «4»)
//	pow    — возведение в степень: pool vs recreate (задание «5»)
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"runtime"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	reTime   = regexp.MustCompile(`Время умножения: ([0-9.]+) с`)
	rePow    = regexp.MustCompile(`Время возведения в степень: ([0-9.]+) с`)
	reXfer   = regexp.MustCompile(`Время передачи: ([0-9.]+) с`)
	reSum    = regexp.MustCompile(`Контрольная сумма: (-?[0-9]+)`)
	reFailed = regexp.MustCompile(`ошибка|DATA RACE`)
)

type csvWriter struct {
	f *os.File
	w *bufio.Writer
}

func newCSV(outDir, name string) *csvWriter {
	f, err := os.Create(filepath.Join(outDir, name))
	if err != nil {
		fmt.Fprintf(os.Stderr, "не удалось создать %s: %v\n", name, err)
		os.Exit(1)
	}
	return &csvWriter{f: f, w: bufio.NewWriter(f)}
}

func (c *csvWriter) row(fields ...any) {
	for i, v := range fields {
		if i > 0 {
			c.w.WriteByte(',')
		}
		c.w.WriteString(fmt.Sprint(v))
	}
	c.w.WriteByte('\n')
}

func (c *csvWriter) close() {
	c.w.Flush()
	c.f.Close()
}

type bench struct {
	bin     string
	out     string
	reps    int
	threads []int
	sizes   []int
	pown    int
	powp    int
}

func main() {
	suite := flag.String("suite", "all", "bench3|order|tri|ipc|pow|all")
	binDir := flag.String("bin", "bin", "каталог с собранными программами")
	outDir := flag.String("out", "results", "каталог для CSV")
	reps := flag.Int("reps", 5, "замеров на точку (методика: 5, используются 3 средних)")
	sizes := flag.String("sizes", "500,1000,2000", "размеры квадратных матриц через запятую")
	pown := flag.Int("pown", 800, "размер матрицы для возведения в степень")
	powp := flag.Int("powp", 6, "показатель степени")
	flag.Parse()

	b := &bench{
		bin:     *binDir,
		out:     *outDir,
		reps:    *reps,
		threads: threadList(numCPU()),
		sizes:   parseIntList(*sizes),
		pown:    *pown,
		powp:    *powp,
	}
	if err := os.MkdirAll(b.out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	run := func(name string, fn func()) {
		fmt.Printf("=== суита %s ===\n", name)
		fn()
	}

	switch *suite {
	case "bench3":
		run("bench3", b.bench3)
	case "order":
		run("order", b.order)
	case "tri":
		run("tri", b.tri)
	case "ipc":
		run("ipc", b.ipc)
	case "pow":
		run("pow", b.pow)
	case "all":
		run("bench3", b.bench3)
		run("order", b.order)
		run("tri", b.tri)
		run("ipc", b.ipc)
		run("pow", b.pow)
	default:
		fmt.Fprintf(os.Stderr, "неизвестная суита %q\n", *suite)
		os.Exit(2)
	}
	fmt.Println("готово, CSV в", b.out)
}

// threadList строит список числа потоков по методике п. 2.3:
// 1..L с шагом 1, затем до 2L с шагом 2, затем 4L и 8L (перегрузка потоками).
func threadList(L int) []int {
	var ts []int
	for t := 1; t <= L; t++ {
		ts = append(ts, t)
	}
	for t := L + 2; t <= 2*L; t += 2 {
		ts = append(ts, t)
	}
	ts = append(ts, 4*L, 8*L)
	sort.Ints(ts)
	return ts
}

func numCPU() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("LAB2_LOGICAL_CPUS")))
	if err == nil && n > 0 {
		return n // переопределение для воспроизводимости на другой машине
	}
	return runtimeNumCPU()
}

func parseIntList(s string) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v <= 0 {
			fmt.Fprintf(os.Stderr, "некорректный размер %q\n", p)
			os.Exit(2)
		}
		out = append(out, v)
	}
	return out
}

// exeName добавляет .exe на Windows.
func (b *bench) exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// runOnce запускает программу, возвращает (время умножения, контрольная сумма).
func (b *bench) runOnce(exe string, args ...string) (seconds float64, checksum int64) {
	out, err := capture(filepath.Join(b.bin, b.exeName(exe)), args...)
	if err != nil || reFailed.MatchString(out) {
		fmt.Fprintf(os.Stderr, "программа %s завершилась аварийно:\n%s\n", exe, out)
		os.Exit(1)
	}
	if exe == "matpow" {
		if m := rePow.FindStringSubmatch(out); m != nil {
			seconds, _ = strconv.ParseFloat(m[1], 64)
		}
	} else {
		if m := reTime.FindStringSubmatch(out); m != nil {
			seconds, _ = strconv.ParseFloat(m[1], 64)
		}
	}
	if m := reSum.FindStringSubmatch(out); m != nil {
		checksum, _ = strconv.ParseInt(m[1], 10, 64)
	}
	if seconds <= 0 || checksum == 0 {
		fmt.Fprintf(os.Stderr, "не удалось разобрать вывод программы %s:\n%s\n", exe, out)
		os.Exit(1)
	}
	return seconds, checksum
}

// expectSum проверяет постоянство контрольной суммы: одинаковые матрицы
// (фиксированное зерно) обязаны давать одинаковый результат при любом T.
func expectSum(label string, expected, got int64) {
	if expected == 0 {
		return
	}
	if expected != got {
		fmt.Fprintf(os.Stderr, "ОШИБКА КОРРЕКТНОСТИ %s: контрольная сумма изменилась: было %d, стало %d\n", label, expected, got)
		os.Exit(1)
	}
}

// --- суиты -----------------------------------------------------------

// bench3: время умножения в зависимости от числа потоков для каждого размера.
func (b *bench) bench3() {
	csv := newCSV(b.out, "bench3.csv")
	defer csv.close()
	csv.row("suite", "size", "threads", "rep", "time_s", "checksum")
	for _, n := range b.sizes {
		var expected int64
		for _, th := range b.threads {
			for rep := 1; rep <= b.reps; rep++ {
				sec, sum := b.runOnce("matmul", itoa(n), itoa(n), itoa(n), itoa(th), "-progress=false", "-seed=42")
				expectSum(fmt.Sprintf("matmul n=%d T=%d", n, th), orDefault(expected, sum), sum)
				expected = sum
				csv.row("bench3", n, th, rep, fmt.Sprintf("%.6f", sec), sum)
				fmt.Printf("bench3 n=%d T=%d rep=%d: %.6f с\n", n, th, rep, sec)
			}
		}
	}
}

// order: однопоточное время для двух порядков циклов на самом большом размере.
func (b *bench) order() {
	n := b.sizes[len(b.sizes)-1]
	csv := newCSV(b.out, "order.csv")
	defer csv.close()
	csv.row("suite", "size", "order", "rep", "time_s", "checksum")
	var expected int64
	for _, order := range []string{"itj", "ijk"} {
		for rep := 1; rep <= b.reps; rep++ {
			sec, sum := b.runOnce("matmul", itoa(n), itoa(n), itoa(n), "1", "-progress=false", "-seed=42", "-order="+order)
			expectSum(fmt.Sprintf("order=%s", order), orDefault(expected, sum), sum)
			expected = sum
			csv.row("order", n, order, rep, fmt.Sprintf("%.6f", sec), sum)
			fmt.Printf("order n=%d %s rep=%d: %.6f с\n", n, order, rep, sec)
		}
	}
}

// tri: статическое и динамическое распределение для треугольной матрицы.
func (b *bench) tri() {
	csv := newCSV(b.out, "tri.csv")
	defer csv.close()
	csv.row("suite", "size", "mode", "chunk", "threads", "rep", "time_s", "checksum")
	for _, n := range b.sizes {
		var expected int64
		for _, th := range b.threads {
			for _, mode := range []string{"static", "dynamic"} {
				for _, chunk := range []int{1} {
					for rep := 1; rep <= b.reps; rep++ {
						sec, sum := b.runOnce("matmultri", itoa(n), itoa(n), itoa(th),
							"-mode="+mode, "-chunk="+itoa(chunk), "-progress=false", "-seed=42")
						expectSum(fmt.Sprintf("tri n=%d %s", n, mode), orDefault(expected, sum), sum)
						expected = sum
						csv.row("tri", n, mode, chunk, th, rep, fmt.Sprintf("%.6f", sec), sum)
						fmt.Printf("tri n=%d %s chunk=%d T=%d rep=%d: %.6f с\n", n, mode, chunk, th, rep, sec)
					}
				}
			}
		}
	}
}

// ipc: время передачи матриц по pipe и время умножения при фиксированном T.
func (b *bench) ipc() {
	th := b.threads[len(b.threads)/2] // «разумное» число потоков — половина списка
	if th > numCPU() {
		th = numCPU()
	}
	csv := newCSV(b.out, "ipc.csv")
	defer csv.close()
	csv.row("suite", "size", "threads", "rep", "transfer_s", "multiply_s", "checksum")
	for _, n := range b.sizes {
		var expected int64
		for rep := 1; rep <= b.reps; rep++ {
			out, err := capture(filepath.Join(b.bin, b.exeName("ipcmul")), itoa(n), itoa(n), itoa(n), itoa(th),
				"-gen="+filepath.Join(b.bin, genName()), "-progress=false", "-seed=42")
			if err != nil || reFailed.MatchString(out) {
				fmt.Fprintf(os.Stderr, "ipcmul завершился аварийно:\n%s\n", out)
				os.Exit(1)
			}
			tx := 0.0
			if m := reXfer.FindStringSubmatch(out); m != nil {
				tx, _ = strconv.ParseFloat(m[1], 64)
			}
			sec, sum := 0.0, int64(0)
			if m := reTime.FindStringSubmatch(out); m != nil {
				sec, _ = strconv.ParseFloat(m[1], 64)
			}
			if m := reSum.FindStringSubmatch(out); m != nil {
				sum, _ = strconv.ParseInt(m[1], 10, 64)
			}
			expectSum(fmt.Sprintf("ipc n=%d", n), orDefault(expected, sum), sum)
			expected = sum
			csv.row("ipc", n, th, rep, fmt.Sprintf("%.6f", tx), fmt.Sprintf("%.6f", sec), sum)
			fmt.Printf("ipc n=%d T=%d rep=%d: передача %.6f с, умножение %.6f с\n", n, th, rep, tx, sec)
		}
	}
}

// pow: возведение в степень, постоянные воркеры (pool) против создания заново (recreate).
func (b *bench) pow() {
	csv := newCSV(b.out, "pow.csv")
	defer csv.close()
	csv.row("suite", "size", "p", "variant", "threads", "rep", "time_s", "checksum")
	var expected int64
	for _, variant := range []string{"pool", "recreate"} {
		for _, th := range b.threads {
			for rep := 1; rep <= b.reps; rep++ {
				sec, sum := b.runOnce("matpow", itoa(b.pown), itoa(b.powp), itoa(th),
					"-mode="+variant, "-progress=false", "-seed=42")
				expectSum(fmt.Sprintf("pow %s T=%d", variant, th), orDefault(expected, sum), sum)
				expected = sum
				csv.row("pow", b.pown, b.powp, variant, th, rep, fmt.Sprintf("%.6f", sec), sum)
				fmt.Printf("pow %s n=%d p=%d T=%d rep=%d: %.6f с\n", variant, b.pown, b.powp, th, rep, sec)
			}
		}
	}
}

// --- утилиты ---------------------------------------------------------

func itoa(v int) string { return strconv.Itoa(v) }

func orDefault(v, def int64) int64 {
	if v == 0 {
		return def
	}
	return v
}
