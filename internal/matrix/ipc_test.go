package matrix

import (
	"bytes"
	"io"
	"math/rand"
	"net"
	"testing"
)

// Кодирование → декодирование в буфере: принятая матрица равна отправленной.
func TestEncodeDecodeRoundtrip(t *testing.T) {
	rng := rand.New(rand.NewSource(10))
	a := Random(5, 7, 10, rng)
	b := Random(7, 3, 10, rng)

	var buf bytes.Buffer
	if err := EncodeMatrix(&buf, a); err != nil {
		t.Fatalf("EncodeMatrix(a): %v", err)
	}
	if err := EncodeMatrix(&buf, b); err != nil {
		t.Fatalf("EncodeMatrix(b): %v", err)
	}

	gotA, err := DecodeMatrix(&buf)
	if err != nil {
		t.Fatalf("DecodeMatrix(a): %v", err)
	}
	gotB, err := DecodeMatrix(&buf)
	if err != nil {
		t.Fatalf("DecodeMatrix(b): %v", err)
	}
	if !gotA.Equal(a) {
		t.Fatal("матрица A исказилась при передаче")
	}
	if !gotB.Equal(b) {
		t.Fatal("матрица B исказилась при передаче")
	}
	if _, err := DecodeMatrix(&buf); err != io.EOF {
		t.Fatalf("после двух матриц ожидали io.EOF, получили %v", err)
	}
}

// Передача «как между процессами»: net.Pipe даёт два соединённых конца,
// запись и чтение идут одновременно и блокируют друг друга — как настоящий
// pipe. Ловит ошибки, при которых отправитель и получатель рассинхронизируются.
func TestPipeRoundtrip(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	a := Random(6, 4, 10, rng)
	b := Random(4, 9, 10, rng)

	c1, c2 := net.Pipe()
	go func() {
		defer c1.Close()
		if err := EncodeMatrix(c1, a); err != nil {
			t.Errorf("отправитель: EncodeMatrix(a): %v", err)
			return
		}
		if err := EncodeMatrix(c1, b); err != nil {
			t.Errorf("отправитель: EncodeMatrix(b): %v", err)
		}
	}()

	gotA, err := DecodeMatrix(c2)
	if err != nil {
		t.Fatalf("приёмник: DecodeMatrix(a): %v", err)
	}
	gotB, err := DecodeMatrix(c2)
	if err != nil {
		t.Fatalf("приёмник: DecodeMatrix(b): %v", err)
	}
	c2.Close()
	if !gotA.Equal(a) || !gotB.Equal(b) {
		t.Fatal("матрицы исказились при передаче через pipe")
	}
}

// Обрыв потока посреди матрицы → ошибка, а не тихая порча данных.
func TestTruncatedPayloadFails(t *testing.T) {
	rng := rand.New(rand.NewSource(12))
	a := Random(4, 4, 10, rng)
	var buf bytes.Buffer
	if err := EncodeMatrix(&buf, a); err != nil {
		t.Fatalf("EncodeMatrix: %v", err)
	}
	data := buf.Bytes()

	// Обрезан последний элемент полезной нагрузки.
	if _, err := DecodeMatrix(bytes.NewReader(data[:len(data)-8])); err == nil {
		t.Fatal("ожидали ошибку при обрезанной полезной нагрузке")
	}
	// Обрезан заголовок (16 байт) наполовину.
	if _, err := DecodeMatrix(bytes.NewReader(data[:10])); err == nil {
		t.Fatal("ожидали ошибку при обрезанном заголовке")
	}
	// Мусор в заголовке (нереалистичные размеры) → ошибка.
	bad := append([]byte{}, data...)
	for i := 0; i < 8; i++ {
		bad[i] = 0xFF
	}
	if _, err := DecodeMatrix(bytes.NewReader(bad)); err == nil {
		t.Fatal("ожидали ошибку при мусорном заголовке")
	}
}
