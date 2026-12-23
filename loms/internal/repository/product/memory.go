package product

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type inMemoryProductsRepository struct {
	mtx      sync.RWMutex
	products map[string]entity.Product
}

func NewInMemoryProductsRepository() *inMemoryProductsRepository {
	return &inMemoryProductsRepository{
		products: make(map[string]entity.Product),
	}
}

func (r *inMemoryProductsRepository) CreateProduct(_ context.Context, product entity.Product) (entity.Product, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.products[product.Sku]; ok {
		return entity.Product{}, entity.ErrDuplicateSKU
	}

	r.products[product.Sku] = product
	return product, nil
}

func (r *inMemoryProductsRepository) GetProduct(_ context.Context, sku string) (entity.Product, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	product, ok := r.products[sku]
	if !ok {
		return entity.Product{}, entity.ErrMissing
	}

	return product, nil
}

func (r *inMemoryProductsRepository) UpdateProduct(_ context.Context, product entity.Product) (entity.Product, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if _, ok := r.products[product.Sku]; !ok {
		return entity.Product{}, entity.ErrMissing
	}

	r.products[product.Sku] = product
	return product, nil
}

func (r *inMemoryProductsRepository) ListProducts(_ context.Context, afterSku string, limit int) ([]entity.Product, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	if limit < 0 {
		return []entity.Product{}, entity.ErrInvalid
	}

	if limit == 0 {
		return []entity.Product{}, nil
	}

	skus := slices.Sorted(maps.Keys(r.products))

	from, ok := slices.BinarySearch(skus, afterSku)
	if ok {
		from++
	}

	result := make([]entity.Product, 0, limit)
	for i := 0; i < min(limit, len(skus)-from); i++ {
		result = append(result, r.products[skus[i+from]])
	}
	return result, nil
}
