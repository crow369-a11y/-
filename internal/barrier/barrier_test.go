package barrier

import (
	"sync"
	"sync/atomic"
	"testing"
)

// Многоразовость: N участников × R кругов; действие барьера должно выполниться
// ровно один раз за круг (только последним пришедшим). Если барьер не выдерживает
// многократного использования, счётчик или зависнет, или перевыполнится.
func TestBarrierReleasesAllAndReuses(t *testing.T) {
	const participants = 8
	const rounds = 100
	b := New(participants)
	var swaps atomic.Int64
	var wg sync.WaitGroup
	for r := 0; r < rounds; r++ {
		for i := 0; i < participants; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				b.AwaitWith(func() { swaps.Add(1) })
			}()
		}
		wg.Wait() // все прошли круг r — только после этого начинаем следующий
	}
	if got := swaps.Load(); got != rounds {
		t.Fatalf("действие барьера выполнилось %d раз, ожидается %d (по одному на круг)", got, rounds)
	}
}

// Между двумя кругами каждый участник увеличивает общий счётчик. Если барьер
// выпускает участников раньше, чем собрались все, то после барьера счётчик
// окажется меньше полного — это и есть «ранний выход», который портит A^p.
func TestBarrierSynchronizesBetweenPhases(t *testing.T) {
	const participants = 6
	const rounds = 50
	b := New(participants)
	var counter atomic.Int64
	var wg sync.WaitGroup
	for r := 0; r < rounds; r++ {
		counter.Store(0)
		for i := 0; i < participants; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				counter.Add(1)
				b.Await()
				// Здесь ВСЕ участники уже увеличили счётчик — иначе барьер сломан.
				if c := counter.Load(); c != participants {
					t.Errorf("круг %d: после барьера счётчик = %d, ожидается %d", r, c, participants)
				}
			}()
		}
		wg.Wait()
	}
}
