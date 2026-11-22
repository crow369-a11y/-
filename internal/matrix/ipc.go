package matrix

import (
	"encoding/binary"
	"fmt"
	"io"
)

// Двоичный формат передачи одной матрицы (задание «4», IPC через pipe):
//
//	байты 0..7   : Rows, int64, little-endian
//	байты 8..15  : Cols, int64, little-endian
//	байты 16..   : Rows×Cols элементов int64 little-endian, построчно слева направо
//
// Двоичный формат вместо текстового выбран из-за скорости и размера:
// текст «123\t456\n» — 7–8 байт на число и медленный разбор, здесь — ровно
// 8 байт на элемент без какого-либо разбора (чтение готовых байтов в память).
//
// Получатель знает размеры из заголовка и читает ровно 16 + 8·Rows·Cols байт:
// так он однозначно понимает, что матрица передана целиком. Недобор байтов
// (обрыв канала, неполная запись) превращается в ошибку, а не в тихую порчу данных.

// EncodeMatrix записывает матрицу в w в двоичном формате.
func EncodeMatrix(w io.Writer, m *Matrix) error {
	hdr := make([]byte, 16)
	binary.LittleEndian.PutUint64(hdr[0:8], uint64(m.Rows))
	binary.LittleEndian.PutUint64(hdr[8:16], uint64(m.Cols))
	if _, err := w.Write(hdr); err != nil {
		return fmt.Errorf("запись заголовка: %w", err)
	}
	// Одна строка — один Write: меньше системных вызовов, чем на каждый элемент.
	buf := make([]byte, 8*m.Cols)
	for i := 0; i < m.Rows; i++ {
		for j, v := range m.Data[i] {
			binary.LittleEndian.PutUint64(buf[8*j:8*j+8], uint64(v))
		}
		if _, err := w.Write(buf); err != nil {
			return fmt.Errorf("запись строки %d: %w", i, err)
		}
	}
	return nil
}

// DecodeMatrix читает из r одну матрицу. Возвращает io.EOF, если данных
// не осталось вовсе (штатный конец потока), и содержательную ошибку, если
// данные оборвались посреди сообщения.
func DecodeMatrix(r io.Reader) (*Matrix, error) {
	var hdr [16]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		if err == io.EOF {
			return nil, io.EOF // чистый конец потока
		}
		return nil, fmt.Errorf("обрыв при чтении заголовка: %w", err)
	}
	rows := binary.LittleEndian.Uint64(hdr[0:8])
	cols := binary.LittleEndian.Uint64(hdr[8:16])
	if rows == 0 || cols == 0 || rows > 1_000_000 || cols > 1_000_000 || rows*cols > 1_000_000_000 {
		return nil, fmt.Errorf("нереалистичные размеры в заголовке: %d×%d (поток повреждён?)", rows, cols)
	}
	m := New(int(rows), int(cols))
	buf := make([]byte, 8*cols)
	for i := 0; i < int(rows); i++ {
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, fmt.Errorf("неожиданный конец данных: матрица передана не целиком (строка %d): %w", i, err)
		}
		for j := range m.Data[i] {
			m.Data[i][j] = int64(binary.LittleEndian.Uint64(buf[8*j : 8*j+8]))
		}
	}
	return m, nil
}
