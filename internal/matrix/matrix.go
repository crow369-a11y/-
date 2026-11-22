// Package matrix — хранение, генерация и умножение матриц для лабораторной №2.
// Сторонние библиотеки (gonum и т. п.) не используются, всё написано вручную.
package matrix

import (
	"fmt"
	"math/rand"
	"strings"
)

// Matrix — матрица 64-битных целых, хранится как срез строк ([][]int64).
// Data[i] — строка i, её длина равна Cols. Элементы int64 выбраны, чтобы
// результат умножения не переполнялся (требование п. 1.4 задания).
type Matrix struct {
	Rows, Cols int
	Data       [][]int64
}

// New создаёт нулевую матрицу rows×cols.
func New(rows, cols int) *Matrix {
	m := &Matrix{Rows: rows, Cols: cols, Data: make([][]int64, rows)}
	for i := range m.Data {
		m.Data[i] = make([]int64, cols)
	}
	return m
}

// Clone возвращает глубокую копию матрицы (новые срезы, а не те же данные).
func (m *Matrix) Clone() *Matrix {
	c := New(m.Rows, m.Cols)
	for i := range m.Data {
		copy(c.Data[i], m.Data[i])
	}
	return c
}

// Random создаёт матрицу rows×cols со случайными целыми из [0; max).
// Генератор rng передаётся снаружи: с фиксированным зерном замеры
// воспроизводимы — при каждом запуске получаются одинаковые матрицы,
// и контрольная сумма должна совпадать от запуска к запуску.
func Random(rows, cols int, max int64, rng *rand.Rand) *Matrix {
	m := New(rows, cols)
	for i := 0; i < rows; i++ {
		row := m.Data[i]
		for j := range row {
			row[j] = rng.Int63n(max)
		}
	}
	return m
}

// Checksum возвращает сумму всех элементов — «контрольную сумму» результата.
// Она нужна и для проверки корректности, и чтобы компилятор не выбросил
// вычисления как неиспользуемые (п. 1.5 задания).
func (m *Matrix) Checksum() int64 {
	var sum int64
	for _, row := range m.Data {
		for _, v := range row {
			sum += v
		}
	}
	return sum
}

// Equal сравнивает размеры и поэлементно содержимое матриц.
func (a *Matrix) Equal(b *Matrix) bool {
	if a.Rows != b.Rows || a.Cols != b.Cols {
		return false
	}
	for i := range a.Data {
		for j := range a.Data[i] {
			if a.Data[i][j] != b.Data[i][j] {
				return false
			}
		}
	}
	return true
}

// String — текстовое представление. Использовать только для маленьких матриц
// (до 10×10), большие на экран не выводятся.
func (m *Matrix) String() string {
	var sb strings.Builder
	for _, row := range m.Data {
		for j, v := range row {
			if j > 0 {
				sb.WriteByte('\t')
			}
			sb.WriteString(fmt.Sprint(v))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

// checkDims проверяет совместимость размеров для умножения A(n×m)·B(m×k).
func checkDims(a, b *Matrix) error {
	if a.Cols != b.Rows {
		return fmt.Errorf("несовместимые размеры: A %d×%d и B %d×%d (число столбцов A должно равняться числу строк B)",
			a.Rows, a.Cols, b.Rows, b.Cols)
	}
	return nil
}

// MultiplySequential — эталонное однопоточное умножение (порядок циклов i→j→t).
// Служит источником правильного ответа в тестах: параллельный результат
// обязан совпадать с ним поэлементно.
func MultiplySequential(a, b *Matrix) (*Matrix, error) {
	if err := checkDims(a, b); err != nil {
		return nil, err
	}
	c := New(a.Rows, b.Cols)
	for i := 0; i < a.Rows; i++ {
		for j := 0; j < b.Cols; j++ {
			var sum int64
			for t := 0; t < a.Cols; t++ {
				sum += a.Data[i][t] * b.Data[t][j]
			}
			c.Data[i][j] = sum
		}
	}
	return c, nil
}
