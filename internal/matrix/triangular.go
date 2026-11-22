package matrix

import (
	"fmt"
	"math/rand"
	"sync"
	"sync/atomic"
)

// TriMatrix — нижнетреугольная матрица n×n (задание «4», п. 3.2).
// Элементы выше главной диагонали равны нулю и НЕ хранятся:
// строка i содержит ровно i+1 элементов — A[i][0]…A[i][i].
// Так матрица естественно представляется срезом срезов РАЗНОЙ длины
// (jagged array) — это и есть «матрица со строками разной длины».
type TriMatrix struct {
	N    int
	Rows [][]int64
}

// RandomTri создаёт случайную нижнетреугольную матрицу n×n с элементами из [0; max).
func RandomTri(n int, max int64, rng *rand.Rand) *TriMatrix {
	t := &TriMatrix{N: n, Rows: make([][]int64, n)}
	for i := 0; i < n; i++ {
		t.Rows[i] = make([]int64, i+1)
		for j := 0; j <= i; j++ {
			t.Rows[i][j] = rng.Int63n(max)
		}
	}
	return t
}

// MultiplyTri умножает треугольную A(n×n) на обычную B(n×k) с threads воркерами.
//
// C[i][j] = Σ_{t=0..i} A[i][t]·B[t][j] — в строке i в (i+1) раз меньше-больше
// работы: на последнюю строку приходится в n раз больше умножений, чем на первую.
//
// mode — способ раздачи строк:
//   - "static": строки заранее делятся на threads непрерывных блоков поровну.
//     При таком разбросе объёма работы это плохой способ: последний блок
//     содержит самые «тяжёлые» строки (в сумме ≈ 2·T раз больше работы,
//     чем первый), и все воркеры ждут последнего.
//   - "dynamic": воркеры сами берут из общего атомарного счётчика следующую
//     порцию из chunk необработанных строк. Балансировка идеальная, плата —
//     атомарная операция на порцию.
//
// progress — общий счётчик обработанных строк (можно nil).
func MultiplyTri(a *TriMatrix, b *Matrix, threads int, mode string, chunk int, progress *atomic.Int64) (*Matrix, error) {
	if b.Rows != a.N {
		return nil, fmt.Errorf("несовместимые размеры: A треугольная %d×%d, B %d×%d (нужно b.Rows == a.N)",
			a.N, a.N, b.Rows, b.Cols)
	}
	if threads < 1 {
		return nil, fmt.Errorf("число потоков должно быть ≥ 1, получено %d", threads)
	}
	if mode == "dynamic" && chunk < 1 {
		return nil, fmt.Errorf("размер порции chunk должен быть ≥ 1, получено %d", chunk)
	}

	c := New(a.N, b.Cols)
	var wg sync.WaitGroup

	switch mode {
	case "static":
		for t := 0; t < threads; t++ {
			lo, hi := BlockRange(a.N, threads, t)
			wg.Add(1)
			go func(lo, hi int) {
				defer wg.Done()
				for i := lo; i < hi; i++ {
					triRow(a, b, c, i)
					if progress != nil {
						progress.Add(1)
					}
				}
			}(lo, hi)
		}
	case "dynamic":
		// Общий счётчик нерозданных строк. next.Add(chunk) атомарно сдвигает
		// счётчик и возвращает НОВОЕ значение, поэтому два воркера гарантированно
		// получают непересекающиеся порции строк — это «очередь работ» без мьютекса.
		var next atomic.Int64
		for t := 0; t < threads; t++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					start := int(next.Add(int64(chunk))) - chunk
					if start >= a.N {
						return // строк больше нет
					}
					end := min(start+chunk, a.N)
					for i := start; i < end; i++ {
						triRow(a, b, c, i)
						if progress != nil {
							progress.Add(1)
						}
					}
				}
			}()
		}
	default:
		return nil, fmt.Errorf("неизвестный режим %q (допустимо static или dynamic)", mode)
	}

	wg.Wait()
	return c, nil
}

// triRow вычисляет строку i результата: C[i][j] = Σ_{t=0..i} A[i][t]·B[t][j].
// Внешний цикл — по t (по элементам треугольной строки), внутренний — по j:
// B[t] и C[i] читаются/пишутся подряд, кэш используется эффективно.
// Хранение нулей выше диагонали пропускается само собой: их нет в памяти.
func triRow(a *TriMatrix, b *Matrix, c *Matrix, i int) {
	Ci := c.Data[i]
	Ai := a.Rows[i]
	for t := 0; t <= i; t++ { // t <= i: выше диагонали нули, они не хранятся
		av := Ai[t]
		Bt := b.Data[t]
		for j := 0; j < b.Cols; j++ {
			Ci[j] += av * Bt[j]
		}
	}
}

// MultiplyTriSequential — эталонное однопоточное умножение треугольной матрицы
// (для тестов: статический и динамический способы обязаны совпасть с ним).
func MultiplyTriSequential(a *TriMatrix, b *Matrix) (*Matrix, error) {
	c := New(a.N, b.Cols)
	for i := range a.Rows {
		triRow(a, b, c, i)
	}
	return c, nil
}
