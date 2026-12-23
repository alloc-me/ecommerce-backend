package order

import (
	"context"
	"slices"
	"sync"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type requestKey struct {
	userID    string
	requestID string
}

type inMemoryOrdersRepository struct {
	mtx      sync.RWMutex
	orders   map[string]entity.Order
	requests map[requestKey]string
}

func NewInMemoryOrdersRepository() *inMemoryOrdersRepository {
	return &inMemoryOrdersRepository{
		orders:   make(map[string]entity.Order),
		requests: make(map[requestKey]string),
	}
}

func (r *inMemoryOrdersRepository) CreateOrder(_ context.Context, order entity.Order) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	key := requestKey{userID: order.UserID, requestID: order.RequestID}
	if _, ok := r.requests[key]; ok {
		return entity.ErrConflict
	}

	r.orders[order.ID] = order.Clone()
	r.requests[key] = order.ID
	return nil
}

func (r *inMemoryOrdersRepository) GetOrder(_ context.Context, orderID string) (entity.Order, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	order, ok := r.orders[orderID]
	if !ok {
		return entity.Order{}, entity.ErrMissing
	}

	return order.Clone(), nil
}

func (r *inMemoryOrdersRepository) GetOrderByRequestID(_ context.Context, userID, requestID string) (entity.Order, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	orderID, ok := r.requests[requestKey{userID: userID, requestID: requestID}]
	if !ok {
		return entity.Order{}, entity.ErrMissing
	}

	return r.orders[orderID].Clone(), nil
}

func (r *inMemoryOrdersRepository) ListUserOrders(_ context.Context, userID, afterOrderID string, limit int) ([]entity.Order, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	if limit < 0 {
		return []entity.Order{}, entity.ErrInvalid
	}

	if limit == 0 {
		return []entity.Order{}, nil
	}

	orderIDs := make([]string, 0, len(r.orders))
	for orderID, order := range r.orders {
		if order.UserID == userID {
			orderIDs = append(orderIDs, orderID)
		}
	}

	slices.Sort(orderIDs)

	from, ok := slices.BinarySearch(orderIDs, afterOrderID)
	if ok {
		from++
	}

	result := make([]entity.Order, 0, limit)
	for i := 0; i < min(limit, len(orderIDs)-from); i++ {
		result = append(result, r.orders[orderIDs[i+from]].Clone())
	}
	return result, nil
}

func (r *inMemoryOrdersRepository) UpdateOrder(_ context.Context, order entity.Order) (entity.Order, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	current, ok := r.orders[order.ID]
	if !ok {
		return entity.Order{}, entity.ErrMissing
	}

	if current.Version != order.Version {
		return entity.Order{}, entity.ErrState
	}

	order.Version++
	r.orders[order.ID] = order.Clone()
	return order, nil
}
