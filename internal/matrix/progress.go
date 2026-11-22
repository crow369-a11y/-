package matrix

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// StartProgressPrinter запускает отдельную горутину-принтер, которая раз в
// interval проверяет общий счётчик выполненных строк и печатает «Прогресс: X%»,
// когда меняется целый процент. Печатать чаще смысла нет: вывод в консоль —
// медленная операция, и при печати после каждого элемента программа тратила
// бы время на печать, а не на умножение (п. 2.2 задания).
//
// \r (возврат каретки) возвращает курсор в начало строки, поэтому проценты
// перерисовываются на месте, а не плодят строки.
//
// Возвращает функцию stop: её вызывают после завершения вычислений — она
// останавливает принтер и печатает финальные ровно 100%.
func StartProgressPrinter(counter *atomic.Int64, total int64, interval time.Duration) (stop func()) {
	if total <= 0 {
		total = 1
	}
	done := make(chan struct{})     // сигнал «заканчивай работу»
	finished := make(chan struct{}) // сигнал «горутина завершилась»
	var once sync.Once              // stop должен сработать один раз даже при двойном вызове

	go func() {
		defer close(finished)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		last := int64(-1)
		for {
			select {
			case <-ticker.C:
				pct := percent(counter.Load(), total)
				if pct != last {
					last = pct
					fmt.Printf("\rПрогресс: %d%%  ", pct)
				}
			case <-done:
				return
			}
		}
	}()

	return func() {
		once.Do(func() {
			close(done)
			<-finished // ждём выхода принтера, чтобы он не напечатал что-то после нас
			// Финальная печать: счётчик к этому моменту равен total → ровно 100%.
			fmt.Printf("\rПрогресс: %d%%\n", percent(counter.Load(), total))
		})
	}
}

func percent(done, total int64) int64 {
	p := done * 100 / total
	if p > 100 {
		p = 100
	}
	if p < 0 {
		p = 0
	}
	return p
}
