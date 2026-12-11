package pool

import (
	"context"
	"errors"
	"sync"
)

var (
	ErrWorkers = errors.New("workers must be positive")
	ErrQueue   = errors.New("queue size must not be negative")
	ErrHandler = errors.New("handler must not be nil")
)

type (
	Order  struct{ ID int }
	Result struct {
		OrderID      int
		Confirmation string
		Err          error
	}
)
type Handler func(context.Context, Order) (string, error)

// Run возвращает результаты в порядке завершения. Ошибка отдельного заказа
// остаётся в Result.Err; отмена всей обработки возвращается вторым значением.
// handle обязан сам реагировать на ctx: пул не может прервать чужую функцию.
// 1. Реализуйте весь контракт `pool.Run`: число работников, ограниченная очередь, результаты, ошибки заказов, отмена и ожидание всех своих горутин.
// 2. Реализуйте `server.Run`: отдельный контекст завершения, `Shutdown`, принудительное закрытие по ошибке, ожидание `Serve`, сохранение причины ошибки.
func Run(ctx context.Context, workers, queueSize int, orders []Order, handle Handler) ([]Result, error) {
	if workers <= 0 {
		return nil, ErrWorkers
	}
	if queueSize < 0 {
		return nil, ErrQueue
	}
	if handle == nil {
		return nil, ErrHandler
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	jobs := make(chan Order, queueSize)
	results := make(chan Result)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(jobs)
		for _, order := range orders {
			select {
			case <-ctx.Done():
				return
			case jobs <- order:
			}
		}
	}()

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case order, ok := <-jobs:
					if !ok {
						return
					}

					confirmation, err := handle(ctx, order)
					select {
					case <-ctx.Done():
						return
					case results <- Result{order.ID, confirmation, err}:
					}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()
	result := make([]Result, 0, len(orders))
	for r := range results {
		result = append(result, r)
	}

	return result, ctx.Err()
}
