package checkout

import (
	"context"
	"sync"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
)

type inMemoryCheckoutsRepository struct {
	mtx       sync.RWMutex
	checkouts map[string]entity.Checkout
	pending   map[string]string
}

func NewInMemoryCheckoutsRepository() *inMemoryCheckoutsRepository {
	return &inMemoryCheckoutsRepository{
		checkouts: make(map[string]entity.Checkout),
		pending:   make(map[string]string),
	}
}

func (r *inMemoryCheckoutsRepository) GetCheckout(_ context.Context, requestID string) (entity.Checkout, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	checkout, ok := r.checkouts[requestID]
	if !ok {
		return entity.Checkout{}, entity.ErrMissing
	}

	return checkout.Clone(), nil
}

func (r *inMemoryCheckoutsRepository) StartCheckout(_ context.Context, checkout entity.Checkout) (entity.Checkout, error) {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	if existing, ok := r.checkouts[checkout.RequestID]; ok {
		return existing.Clone(), nil
	}

	if _, ok := r.pending[checkout.UserID]; ok {
		return entity.Checkout{}, entity.ErrConflict
	}

	r.checkouts[checkout.RequestID] = checkout.Clone()
	r.pending[checkout.UserID] = checkout.RequestID
	return checkout, nil
}

func (r *inMemoryCheckoutsRepository) FinishCheckout(_ context.Context, requestID, orderID string) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	checkout, ok := r.checkouts[requestID]
	if !ok {
		return entity.ErrMissing
	}

	if checkout.OrderID != "" {
		return nil
	}

	delete(r.pending, checkout.UserID)
	checkout.OrderID = orderID
	r.checkouts[requestID] = checkout
	return nil
}

func (r *inMemoryCheckoutsRepository) HasPendingCheckout(_ context.Context, userID string) (bool, error) {
	r.mtx.RLock()
	defer r.mtx.RUnlock()

	_, exists := r.pending[userID]
	return exists, nil
}

func (r *inMemoryCheckoutsRepository) AbortCheckout(_ context.Context, requestID string) error {
	r.mtx.Lock()
	defer r.mtx.Unlock()

	checkout, exists := r.checkouts[requestID]
	if exists && checkout.OrderID == "" {
		delete(r.pending, checkout.UserID)
		delete(r.checkouts, requestID)
	}
	return nil
}
