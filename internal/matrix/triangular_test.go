package matrix

import (
	"math/rand"
	"testing"
)

// Известный маленький пример: треугольная 3×3 на обычную 3×2.
// C[1][j] = A[1][0]·B[0][j] + A[1][1]·B[1][j] = 4·2+5·1 = 13 и т. д.
func TestTriKnownSmall(t *testing.T) {
	a := &TriMatrix{N: 3, Rows: [][]int64{{1}, {4, 5}, {7, 8, 9}}}
	b := intMatrix([][]int64{{2, 3}, {1, 0}, {6, 5}})
	want := intMatrix([][]int64{{2, 3}, {13, 12}, {76, 66}})

	for _, tc := range []struct {
		mode  string
		chunk int
	}{{"static", 1}, {"dynamic", 1}, {"dynamic", 2}} {
		got, err := MultiplyTri(a, b, 2, tc.mode, tc.chunk, nil)
		if err != nil {
			t.Fatalf("%s: %v", tc.mode, err)
		}
		if !got.Equal(want) {
			t.Fatalf("режим %s: получено %s, хотелось %s", tc.mode, got, want)
		}
	}
}

// Статический и динамический способы дают одинаковый результат, совпадающий
// с эталоном; каждая строка посчитана ровно один раз (иначе ответ бы отличался).
// Проверяем при T больше числа строк и при разных размерах порции,
// многократно — races не проявляются при каждом запуске.
func TestTriStaticEqualsDynamic(t *testing.T) {
	const n, k = 17, 6
	for rep := 0; rep < 20; rep++ {
		rng := rand.New(rand.NewSource(int64(100 + rep)))
		a := RandomTri(n, 10, rng)
		b := Random(n, k, 10, rng)
		want, err := MultiplyTriSequential(a, b)
		if err != nil {
			t.Fatalf("MultiplyTriSequential: %v", err)
		}
		for _, threads := range []int{1, 2, 3, 7, 25} { // 25 > n строк
			for _, chunk := range []int{1, 8} {
				got, err := MultiplyTri(a, b, threads, "dynamic", chunk, nil)
				if err != nil {
					t.Fatalf("dynamic(T=%d, chunk=%d): %v", threads, chunk, err)
				}
				if !got.Equal(want) {
					t.Fatalf("dynamic(T=%d, chunk=%d): результат не совпал с эталоном", threads, chunk)
				}
			}
			got, err := MultiplyTri(a, b, threads, "static", 1, nil)
			if err != nil {
				t.Fatalf("static(T=%d): %v", threads, err)
			}
			if !got.Equal(want) {
				t.Fatalf("static(T=%d): результат не совпал с эталоном", threads)
			}
		}
	}
}

// Несовместимые размеры треугольного умножения → ошибка.
func TestTriIncompatibleDims(t *testing.T) {
	rng := rand.New(rand.NewSource(5))
	a := RandomTri(4, 10, rng)
	b := Random(3, 5, 10, rng) // 3 строк вместо 4
	if _, err := MultiplyTri(a, b, 2, "static", 1, nil); err == nil {
		t.Fatal("ожидали ошибку несовместимых размеров, получили nil")
	}
}
