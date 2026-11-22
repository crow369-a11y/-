package matrix

import (
	"math/rand"
	"sync/atomic"
	"testing"
)

// A¹ = A: при p=1 умножений нет, результат — сама матрица.
func TestPowerA1(t *testing.T) {
	rng := rand.New(rand.NewSource(6))
	a := Random(5, 5, 10, rng)
	got, err := PowerParallel(a, 1, 3, DefaultMod, nil)
	if err != nil {
		t.Fatalf("PowerParallel: %v", err)
	}
	if !got.Equal(a) {
		t.Fatal("A^1 ≠ A")
	}
}

// Eᵖ = E для единичной матрицы.
func TestPowerIdentity(t *testing.T) {
	e := identity(5)
	got, err := PowerParallel(e, 7, 3, DefaultMod, nil)
	if err != nil {
		t.Fatalf("PowerParallel: %v", err)
	}
	if !got.Equal(e) {
		t.Fatal("E^7 ≠ E")
	}
}

// Результат с барьером совпадает с последовательным при разных T.
// Многократные повторы ловят редкие ошибки синхронизации барьера.
func TestPowerParallelMatchesSequential(t *testing.T) {
	const p = 4
	for rep := 0; rep < 15; rep++ {
		rng := rand.New(rand.NewSource(int64(200 + rep)))
		a := Random(6, 6, 10, rng)
		want, err := PowerSequential(a, p, DefaultMod)
		if err != nil {
			t.Fatalf("PowerSequential: %v", err)
		}
		for _, threads := range []int{1, 2, 3, 5} {
			got, err := PowerParallel(a, p, threads, DefaultMod, nil)
			if err != nil {
				t.Fatalf("PowerParallel(T=%d): %v", threads, err)
			}
			if !got.Equal(want) {
				t.Fatalf("A^%d: многопоточный результат (T=%d) не совпал с последовательным", p, threads)
			}
			// вариант с пересозданием горутин тоже обязан давать верный ответ
			got, err = PowerParallelRecreate(a, p, threads, DefaultMod, nil)
			if err != nil {
				t.Fatalf("PowerParallelRecreate(T=%d): %v", threads, err)
			}
			if !got.Equal(want) {
				t.Fatalf("A^%d: вариант recreate (T=%d) не совпал с последовательным", p, threads)
			}
		}
	}
}

// Прогресс по всей работе: ровно (p−1)·n строк.
func TestPowerProgressTotal(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	a := Random(8, 8, 10, rng)
	var progress atomic.Int64
	if _, err := PowerParallel(a, 4, 3, DefaultMod, &progress); err != nil {
		t.Fatalf("PowerParallel: %v", err)
	}
	if got, want := progress.Load(), int64(3*8); got != want {
		t.Fatalf("прогресс = %d, ожидается ровно %d", got, want)
	}
}

// Демонстрация, что без барьера и без второго буфера результат портится:
// он обязан НЕ совпадать с правильным. Ловит «случайный» отказ от барьера.
func TestPowerNoBarrierDiffers(t *testing.T) {
	rng := rand.New(rand.NewSource(8))
	a := Random(8, 8, 10, rng)
	want, err := PowerSequential(a, 3, DefaultMod)
	if err != nil {
		t.Fatalf("PowerSequential: %v", err)
	}
	got, err := PowerNoBarrier(a, 3, 4, DefaultMod, nil)
	if err != nil {
		t.Fatalf("PowerNoBarrier: %v", err)
	}
	if got.Equal(want) {
		t.Fatal("режим без барьера дал правильный результат — так не должно быть")
	}
}

// Квадратность и другие некорректные аргументы → ошибка.
func TestPowerBadArgs(t *testing.T) {
	rng := rand.New(rand.NewSource(9))
	rect := Random(3, 4, 10, rng)
	if _, err := PowerParallel(rect, 2, 2, DefaultMod, nil); err == nil {
		t.Fatal("ожидали ошибку для неквадратной матрицы")
	}
	sq := Random(3, 3, 10, rng)
	if _, err := PowerParallel(sq, 0, 2, DefaultMod, nil); err == nil {
		t.Fatal("ожидали ошибку для p=0")
	}
	if _, err := PowerParallel(sq, 2, 0, DefaultMod, nil); err == nil {
		t.Fatal("ожидали ошибку для T=0")
	}
}
