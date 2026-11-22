package matrix

import (
	"io"
	"math/rand"
	"sync/atomic"
	"testing"
)

// helpers -------------------------------------------------------------

// intMatrix строит матрицу из литерала — удобно для проверок с известным ответом.
func intMatrix(rows [][]int64) *Matrix {
	m := New(len(rows), len(rows[0]))
	for i := range rows {
		copy(m.Data[i], rows[i])
	}
	return m
}

func identity(n int) *Matrix {
	m := New(n, n)
	for i := 0; i < n; i++ {
		m.Data[i][i] = 1
	}
	return m
}

func mustMul(t *testing.T, a, b *Matrix, threads int, order string) *Matrix {
	t.Helper()
	c, err := MultiplyParallel(a, b, threads, order, nil)
	if err != nil {
		t.Fatalf("MultiplyParallel(%d потоков, %s): %v", threads, order, err)
	}
	return c
}

func wantProduct(t *testing.T, a, b, got *Matrix) {
	t.Helper()
	want, err := MultiplySequential(a, b)
	if err != nil {
		t.Fatalf("MultiplySequential: %v", err)
	}
	if !got.Equal(want) {
		t.Fatalf("результат не совпал с эталоном:\nполучено:\n%sхотелось:\n%s", got, want)
	}
}

// tests ----------------------------------------------------------------

// Известный результат для маленьких матриц: 2×2 на 2×2.
// Ловит любые фундаментальные ошибки в индексации и формуле умножения.
func TestKnownProduct2x2(t *testing.T) {
	a := intMatrix([][]int64{{1, 2}, {3, 4}})
	b := intMatrix([][]int64{{5, 6}, {7, 8}})
	want := intMatrix([][]int64{{19, 22}, {43, 50}})
	for _, threads := range []int{1, 2, 3, 7} {
		for _, order := range []string{"itj", "ijk"} {
			got := mustMul(t, a, b, threads, order)
			if !got.Equal(want) {
				t.Fatalf("T=%d order=%s: получено %s, хотелось %s", threads, order, got, want)
			}
		}
	}
}

// Прямоугольные матрицы 2×3 на 3×2: проверка, что размеры не перепутаны местами.
func TestKnownProduct2x3By3x2(t *testing.T) {
	a := intMatrix([][]int64{{1, 2, 3}, {4, 5, 6}})
	b := intMatrix([][]int64{{7, 8}, {9, 10}, {11, 12}})
	want := intMatrix([][]int64{{58, 64}, {139, 154}})
	for _, threads := range []int{1, 2, 5} {
		got := mustMul(t, a, b, threads, "itj")
		if !got.Equal(want) {
			t.Fatalf("T=%d: получено %s, хотелось %s", threads, got, want)
		}
	}
}

// A·E = A и A·0 = 0.
func TestIdentityAndZero(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	a := Random(5, 5, 10, rng)

	got := mustMul(t, a, identity(5), 3, "itj")
	if !got.Equal(a) {
		t.Fatal("A·E ≠ A")
	}

	z := New(5, 5)
	got = mustMul(t, a, z, 2, "itj")
	if !got.Equal(New(5, 5)) {
		t.Fatal("A·0 ≠ 0")
	}
}

// Несовместимые размеры → ошибка, а не паника или молчаливо неверный ответ.
func TestIncompatibleDims(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	a := Random(2, 3, 10, rng) // A 2×3
	b := Random(4, 2, 10, rng) // B 4×2 — 3 ≠ 4
	if _, err := MultiplyParallel(a, b, 2, "itj", nil); err == nil {
		t.Fatal("ожидали ошибку несовместимых размеров от MultiplyParallel, получили nil")
	}
	if _, err := MultiplySequential(a, b); err == nil {
		t.Fatal("ожидали ошибку несовместимых размеров от MultiplySequential, получили nil")
	}
}

// Краевые случаи: 1×1, одна строка, один столбец.
func TestEdgeSizes(t *testing.T) {
	cases := []struct{ n, m, k int }{
		{1, 1, 1}, // одна клетка
		{1, 4, 1}, // A — одна строка
		{4, 1, 3}, // B — одна строка, A — один столбец
		{3, 2, 1}, // результат — один столбец
	}
	for _, c := range cases {
		rng := rand.New(rand.NewSource(int64(c.n*100+c.m*10+c.k)))
		a := Random(c.n, c.m, 10, rng)
		b := Random(c.m, c.k, 10, rng)
		wantProduct(t, a, b, mustMul(t, a, b, 2, "itj"))
		wantProduct(t, a, b, mustMul(t, a, b, 7, "ijk"))
	}
}

// Многопоточный результат совпадает с последовательным при T = 1, 2, 3, 7
// и при T больше числа строк. Ошибки синхронизации не всегда проявляются
// при одном запуске, поэтому повторяем много раз (совет из п. 5 задания).
func TestParallelMatchesSequentialVariousThreads(t *testing.T) {
	for rep := 0; rep < 30; rep++ {
		rng := rand.New(rand.NewSource(int64(rep)))
		a := Random(7, 5, 10, rng)
		b := Random(5, 9, 10, rng)
		for _, threads := range []int{1, 2, 3, 7, 10} { // 10 > 7 строк
			wantProduct(t, a, b, mustMul(t, a, b, threads, "itj"))
		}
	}
}

// В конце прогресс равен ровно общему числу строк (требование п. 2.2).
func TestProgressReachesExactlyTotal(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	a := Random(6, 5, 10, rng)
	b := Random(5, 8, 10, rng)
	var progress atomic.Int64
	if _, err := MultiplyParallel(a, b, 3, "itj", &progress); err != nil {
		t.Fatalf("MultiplyParallel: %v", err)
	}
	if got := progress.Load(); got != 6 {
		t.Fatalf("прогресс = %d, ожидается ровно 6 (числу строк)", got)
	}
}

// Оба порядка циклов дают одинаковый результат (для эксперимента п. 2.4).
func TestOrdersGiveSameResult(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	a := Random(9, 8, 10, rng)
	b := Random(8, 7, 10, rng)
	itj := mustMul(t, a, b, 4, "itj")
	ijk := mustMul(t, a, b, 4, "ijk")
	if !itj.Equal(ijk) {
		t.Fatal("порядки itj и ijk дали разные результаты")
	}
}

// Контрольная сумма.
func TestChecksum(t *testing.T) {
	m := intMatrix([][]int64{{1, 2}, {3, 4}})
	if got := m.Checksum(); got != 10 {
		t.Fatalf("контрольная сумма = %d, ожидается 10", got)
	}
}

// Нет данных → io.EOF (штатный конец потока при чтении IPC).
func TestDecodeEmptyEOF(t *testing.T) {
	_, err := DecodeMatrix(emptyReader{})
	if err != io.EOF {
		t.Fatalf("ожидали io.EOF на пустом потоке, получили %v", err)
	}
}

type emptyReader struct{}

func (emptyReader) Read([]byte) (int, error) { return 0, io.EOF }
