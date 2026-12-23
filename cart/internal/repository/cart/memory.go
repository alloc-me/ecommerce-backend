package cart

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
)

type inMemoryCartsRepository struct {
	mtx   sync.RWMutex
	carts map[string]map[string]int
}

func NewInMemoryCartsRepository() *inMemoryCartsRepository {
	return &inMemoryCartsRepository{
		carts: make(map[string]map[string]int),
	}
}

func (r *inMemoryCartsRepository) AddItem(_ context.Context, userID, sku string, count, limit int) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if r.carts[userID][sku]+count > limit {
		return entity.ErrStock
	}

	if _, ok := r.carts[userID]; !ok {
		r.carts[userID] = make(map[string]int)
	}

	r.carts[userID][sku] += count
	return nil
}

func (r *inMemoryCartsRepository) SetItem(_ context.Context, userID, sku string, count, limit int) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if count > limit {
		return entity.ErrStock
	}

	if _, ok := r.carts[userID]; !ok {
		r.carts[userID] = make(map[string]int)
	}

	r.carts[userID][sku] = count
	return nil
}

func (r *inMemoryCartsRepository) DeleteItem(_ context.Context, userID, sku string) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	delete(r.carts[userID], sku)
	return nil
}

func (r *inMemoryCartsRepository) ClearCart(_ context.Context, userID string) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	delete(r.carts, userID)
	return nil
}

func (r *inMemoryCartsRepository) ListItems(_ context.Context, userID string) ([]entity.Item, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	skus := slices.Sorted(maps.Keys(r.carts[userID]))

	items := make([]entity.Item, 0, len(skus))
	for _, sku := range skus {
		items = append(items, entity.Item{
			Sku:   sku,
			Count: r.carts[userID][sku],
		})
	}
	return items, nil
}
