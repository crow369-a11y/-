package matrix

import (
	"fmt"
	"sync"
	"sync/atomic"

	"lab2/internal/barrier"
)

// DefaultMod — простое число, по модулю которого считаем возведение в степень.
// При p−1 последовательных умножениях элементы растут как 9^(2^шаг) и переполнили
// бы int64 уже на 4–6-м шаге (п. 4.1 задания). После приведения по mod элементы
// меньше mod ≈ 10⁹: произведение двух элементов < mod² ≈ 10¹⁸ < max int64 ≈ 9.2·10¹⁸,
// а остаток берётся ПОСЛЕ КАЖДОГО сложения — сумма не успевает переполниться.
const DefaultMod int64 = 1_000_000_007

// PowerParallel вычисляет A^p по модулю mod, используя threads постоянных
// горутин-воркеров. Воркеры создаются ОДИН РАЗ перед вычислениями и живут
// до конца (требование п. 4.1); в конце каждого шага все синхронизируются
// барьером, затем буферы чтения и записи меняются ролями.
func PowerParallel(a *Matrix, p, threads int, mod int64, progress *atomic.Int64) (*Matrix, error) {
	return powerPool(a, p, threads, mod, progress)
}

// PowerParallelRecreate — вариант для эксперимента: на каждом шаге горутины
// создаются заново и ждут через WaitGroup. Так делать не нужно (дороже);
// реализовано, чтобы измерить цену создания горутин на каждом шаге.
func PowerParallelRecreate(a *Matrix, p, threads int, mod int64, progress *atomic.Int64) (*Matrix, error) {
	if err := checkPowerArgs(a, p, threads, mod); err != nil {
		return nil, err
	}
	n := a.Rows
	r, w := normalizeMod(a.Clone(), mod), New(n, n)
	for step := 1; step < p; step++ {
		var wg sync.WaitGroup
		for t := 0; t < threads; t++ {
			lo, hi := BlockRange(n, threads, t)
			wg.Add(1)
			go func(lo, hi int) {
				defer wg.Done()
				scratch := make([]int64, n) // у каждой горутины СВОЙ буфер: общий был бы гонкой
				for i := lo; i < hi; i++ {
					mulRowInto(r, w, i, scratch, mod)
					if progress != nil {
						progress.Add(1)
					}
				}
			}(lo, hi)
		}
		wg.Wait()   // все горутины шага завершены — смена буферов безопасна
		r, w = w, r // старый r больше никому не нужен
	}
	return r, nil
}

// PowerNoBarrier — демонстрация для п. 4.1 (требование 6): барьер и второй
// буфер убраны, воркеры пишут в ту же матрицу, из которой читают, и начинают
// следующий шаг, не дожидаясь остальных. Результат портится: воркер читает
// чужие строки, часть из которых уже обновлена следующим шагом, а часть ещё
// нет — получается «смесь» шагов, не совпадающая с правильным ответом.
func PowerNoBarrier(a *Matrix, p, threads int, mod int64, progress *atomic.Int64) (*Matrix, error) {
	if err := checkPowerArgs(a, p, threads, mod); err != nil {
		return nil, err
	}
	n := a.Rows
	m := normalizeMod(a.Clone(), mod)
	var wg sync.WaitGroup
	for t := 0; t < threads; t++ {
		lo, hi := BlockRange(n, threads, t)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			scratch := make([]int64, n)
			for step := 1; step < p; step++ {
				for i := lo; i < hi; i++ {
					// Читаем и пишем ОДНУ матрицу m: собственная строка i ещё
					// не изменена (пишем через scratch в конце), но чужие строки
					// m[t] могут быть уже обновлены другими воркерами или нами
					// самими на предыдущем «шаге» без синхронизации.
					row := m.Data[i]
					for j := range scratch {
						scratch[j] = 0
					}
					for t2 := 0; t2 < n; t2++ {
						av := row[t2]
						Mt := m.Data[t2]
						for j := 0; j < n; j++ {
							scratch[j] = (scratch[j] + av*Mt[j]) % mod
						}
					}
					copy(m.Data[i], scratch)
					if progress != nil {
						progress.Add(1)
					}
				}
				// Барьера нет: сразу следующий шаг, пока другие ещё не закончили.
			}
		}(lo, hi)
	}
	wg.Wait()
	return m, nil
}

func powerPool(a *Matrix, p, threads int, mod int64, progress *atomic.Int64) (*Matrix, error) {
	if err := checkPowerArgs(a, p, threads, mod); err != nil {
		return nil, err
	}
	n := a.Rows
	r := normalizeMod(a.Clone(), mod) // r — текущий результат (только чтение на шаге)
	w := New(n, n)                    // w — следующий результат (только запись на шаге)
	b := barrier.New(threads)

	var wg sync.WaitGroup
	for t := 0; t < threads; t++ {
		lo, hi := BlockRange(n, threads, t)
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			scratch := make([]int64, n) // личный буфер воркера, создаётся один раз
			for step := 1; step < p; step++ {
				for i := lo; i < hi; i++ {
					mulRowInto(r, w, i, scratch, mod)
					if progress != nil {
						progress.Add(1)
					}
				}
				// Барьер в конце каждого шага. Замыкание { r, w = w, r } захватывает
				// ПЕРЕМЕННЫЕ r и w (не их значения), поэтому обмен, выполненный
				// последним пришедшим под мьютексом барьера, виден всем воркерам
				// после выхода из барьера. Менять буферы местами безопасно именно
				// в этот момент: уже никто не читает r и никто не пишет w.
				b.AwaitWith(func() { r, w = w, r })
			}
		}(lo, hi)
	}
	wg.Wait()
	return r, nil // r сейчас указывает на последний записанный буфер
}

// mulRowInto вычисляет строку i произведения r·r (r — только чтение) и
// записывает её в w (только запись), приводя каждый элемент по модулю mod.
// Возвращает результат через личный буфер scratch, чтобы не аллоцировать память
// в горячем цикле.
func mulRowInto(r, w *Matrix, i int, scratch []int64, mod int64) {
	n := r.Cols
	Ri := r.Data[i]
	for j := range scratch {
		scratch[j] = 0 // сброс перед накоплением: буфер переиспользуется
	}
	for t := 0; t < n; t++ {
		av := Ri[t]
		Rt := r.Data[t]
		for j := 0; j < n; j++ {
			scratch[j] = (scratch[j] + av*Rt[j]) % mod
		}
	}
	copy(w.Data[i], scratch)
}

// PowerSequential — эталонное однопоточное возведение в степень (для тестов).
func PowerSequential(a *Matrix, p int, mod int64) (*Matrix, error) {
	if err := checkPowerArgs(a, p, 1, mod); err != nil {
		return nil, err
	}
	r := normalizeMod(a.Clone(), mod)
	scratch := make([]int64, a.Cols)
	w := New(a.Rows, a.Cols)
	for step := 1; step < p; step++ {
		for i := 0; i < r.Rows; i++ {
			mulRowInto(r, w, i, scratch, mod)
		}
		r, w = w, r // та же схема двух буферов
	}
	return r, nil
}

func checkPowerArgs(a *Matrix, p, threads int, mod int64) error {
	if a.Rows != a.Cols {
		return fmt.Errorf("матрица должна быть квадратной, получена %d×%d", a.Rows, a.Cols)
	}
	if p < 1 {
		return fmt.Errorf("показатель степени должен быть ≥ 1, получено %d", p)
	}
	if threads < 1 {
		return fmt.Errorf("число потоков должно быть ≥ 1, получено %d", threads)
	}
	if mod < 2 {
		return fmt.Errorf("модуль должен быть ≥ 2, получено %d", mod)
	}
	return nil
}

// normalizeMod приводит элементы матрицы по модулю mod: элементы должны быть
// неотрицательными и меньше mod, чтобы произведение av*Rt[j] не переполняло
// int64 на первом же шаге.
func normalizeMod(m *Matrix, mod int64) *Matrix {
	for _, row := range m.Data {
		for j, v := range row {
			row[j] = v % mod
		}
	}
	return m
}
