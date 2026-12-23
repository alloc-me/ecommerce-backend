package stocks

import (
	"context"
	"sync"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type receipt struct {
	Count int
	Sku   string
}

type inMemoryStocksRepository struct {
	mtx        sync.RWMutex
	stocks     map[string]int
	reserved   map[string]int
	operations map[string]receipt
}

func NewInMemoryStocksRepository() *inMemoryStocksRepository {
	return &inMemoryStocksRepository{
		stocks:     make(map[string]int),
		reserved:   make(map[string]int),
		operations: make(map[string]receipt),
	}
}

func (r *inMemoryStocksRepository) GetStock(_ context.Context, sku string) (int, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	return r.stocks[sku], nil
}

func (r *inMemoryStocksRepository) SetStock(_ context.Context, sku string, count int) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if count < 0 || count > entity.MaxStockCount-r.reserved[sku] {
		return entity.ErrState
	}

	r.stocks[sku] = count
	return nil
}

func (r *inMemoryStocksRepository) CheckReceipt(_ context.Context, sku string, count int, operationID string) (bool, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	return r.checkReceipt(sku, count, operationID)
}

func (r *inMemoryStocksRepository) checkReceipt(sku string, count int, operationID string) (bool, error) {
	prev, ok := r.operations[operationID]
	if ok && prev != (receipt{Count: count, Sku: sku}) {
		return true, entity.ErrConflict
	}
	return ok, nil
}

func (r *inMemoryStocksRepository) ReceiveStock(_ context.Context, sku string, count int, operationID string, limit int) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if exists, err := r.checkReceipt(sku, count, operationID); exists {
		return err
	}

	if count > limit-r.stocks[sku]-r.reserved[sku] {
		return entity.ErrState
	}

	r.stocks[sku] += count
	r.operations[operationID] = receipt{
		Sku:   sku,
		Count: count,
	}
	return nil
}

func (r *inMemoryStocksRepository) ReserveStocks(_ context.Context, items []entity.Item) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	for _, item := range items {
		if r.stocks[item.Sku] < item.Count {
			return entity.ErrStock
		}
	}

	for _, item := range items {
		r.stocks[item.Sku] -= item.Count
		r.reserved[item.Sku] += item.Count
	}

	return nil
}

func (r *inMemoryStocksRepository) ReleaseStocks(_ context.Context, items []entity.Item) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	for _, item := range items {
		r.stocks[item.Sku] += item.Count
		r.reserved[item.Sku] -= item.Count
	}

	return nil
}

func (r *inMemoryStocksRepository) ConsumeStocks(_ context.Context, items []entity.Item) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	for _, item := range items {
		r.reserved[item.Sku] -= item.Count
	}
	return nil
}
