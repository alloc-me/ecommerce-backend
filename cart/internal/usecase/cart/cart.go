package cart

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
)

const checkoutFinalizeTimeout = 5 * time.Second

type (
	persistentRepository interface {
		cartRepository
		checkoutRepository
		WithTx(ctx context.Context, fn func(context.Context) error) error
		LockCart(ctx context.Context, userID string) error
	}

	cartRepository interface {
		AddItem(ctx context.Context, userID, sku string, count, limit int) error
		SetItem(ctx context.Context, userID, sku string, count, limit int) error
		DeleteItem(ctx context.Context, userID, sku string) error
		ClearCart(ctx context.Context, userID string) error
		ListItems(ctx context.Context, userID string) ([]entity.Item, error)
	}

	checkoutRepository interface {
		GetCheckout(ctx context.Context, requestID string) (entity.Checkout, error)
		StartCheckout(ctx context.Context, checkout entity.Checkout) (entity.Checkout, error)
		FinishCheckout(ctx context.Context, requestID, orderID string) error
		HasPendingCheckout(ctx context.Context, userID string) (bool, error)
		AbortCheckout(ctx context.Context, requestID string) error
	}

	catalogClient interface {
		GetProduct(ctx context.Context, sku string) (entity.Product, error)
		GetStock(ctx context.Context, sku string) (int, error)
	}

	lomsClient interface {
		CreateOrder(ctx context.Context, userID, requestID string, items []entity.Item) (string, error)
	}
)

type service struct {
	carts      cartRepository
	checkouts  checkoutRepository
	catalog    catalogClient
	loms       lomsClient
	persistent persistentRepository

	mu            sync.Mutex
	checkoutCalls map[string]chan struct{}
}

func New(carts cartRepository, checkouts checkoutRepository, catalog catalogClient, loms lomsClient) *service {
	return &service{
		carts:         carts,
		checkouts:     checkouts,
		catalog:       catalog,
		loms:          loms,
		checkoutCalls: make(map[string]chan struct{}),
	}
}

func NewPersistent(repository persistentRepository, catalog catalogClient, loms lomsClient) *service {
	return &service{carts: repository, checkouts: repository, catalog: catalog, loms: loms, persistent: repository}
}

func (s *service) withCart(ctx context.Context, userID string, fn func(context.Context) error) error {
	if s.persistent != nil {
		return s.persistent.WithTx(ctx, func(ctx context.Context) error {
			if err := s.persistent.LockCart(ctx, userID); err != nil {
				return err
			}
			return fn(ctx)
		})
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(ctx)
}

func (s *service) mutateCart(ctx context.Context, userID string, fn func(context.Context) error) error {
	return s.withCart(ctx, userID, func(ctx context.Context) error {
		if err := s.checkCartMutable(ctx, userID); err != nil {
			return err
		}
		return fn(ctx)
	})
}

func (s *service) AddItem(ctx context.Context, userID, sku string, count int) error {
	userID = strings.ToLower(userID)
	sku = strings.ToUpper(sku)

	limit, err := s.availableCount(ctx, sku)
	if err != nil {
		return err
	}

	return s.mutateCart(ctx, userID, func(ctx context.Context) error {
		return s.carts.AddItem(ctx, userID, sku, count, limit)
	})
}

func (s *service) SetItemQuantity(ctx context.Context, userID, sku string, count int) error {
	userID = strings.ToLower(userID)
	sku = strings.ToUpper(sku)

	limit, err := s.availableCount(ctx, sku)
	if err != nil {
		return err
	}

	return s.mutateCart(ctx, userID, func(ctx context.Context) error {
		return s.carts.SetItem(ctx, userID, sku, count, limit)
	})
}

func (s *service) DeleteItem(ctx context.Context, userID, sku string) error {
	userID = strings.ToLower(userID)
	sku = strings.ToUpper(sku)

	return s.mutateCart(ctx, userID, func(ctx context.Context) error {
		return s.carts.DeleteItem(ctx, userID, sku)
	})
}

func (s *service) ClearCart(ctx context.Context, userID string) error {
	userID = strings.ToLower(userID)
	return s.mutateCart(ctx, userID, func(ctx context.Context) error {
		return s.carts.ClearCart(ctx, userID)
	})
}

func (s *service) ListCart(ctx context.Context, userID string) (entity.Cart, error) {
	userID = strings.ToLower(userID)

	items, err := s.carts.ListItems(ctx, userID)
	if err != nil {
		return entity.Cart{}, err
	}

	cart := entity.Cart{Items: make([]entity.CartItem, 0, len(items))}
	for _, item := range items {
		var product entity.Product
		product, err = s.catalog.GetProduct(ctx, item.Sku)
		if err != nil {
			return entity.Cart{}, err
		}

		cart.Items = append(cart.Items, entity.CartItem{
			Item:  item,
			Name:  product.Name,
			Price: product.Price,
		})
		cart.TotalPrice += int64(product.Price) * int64(item.Count)
	}

	return cart, nil
}

func (s *service) CheckoutCart(ctx context.Context, userID, requestID string) (string, error) {
	userID = strings.ToLower(userID)
	requestID = strings.ToLower(requestID)

	if s.persistent != nil {
		return s.checkoutPersistent(ctx, userID, requestID)
	}

	for {
		s.mu.Lock()
		checkout, err := s.prepareCheckout(ctx, userID, requestID)
		if err != nil || checkout.OrderID != "" {
			s.mu.Unlock()
			return checkout.OrderID, err
		}

		if done, ok := s.checkoutCalls[requestID]; ok {
			s.mu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}

		done := make(chan struct{})
		s.checkoutCalls[requestID] = done
		s.mu.Unlock()

		return s.completeCheckout(ctx, checkout, done)
	}
}

func (s *service) checkoutPersistent(ctx context.Context, userID, requestID string) (string, error) {
	var checkout entity.Checkout
	err := s.withCart(ctx, userID, func(ctx context.Context) error {
		var err error
		checkout, err = s.prepareCheckout(ctx, userID, requestID)
		return err
	})
	if err != nil || checkout.OrderID != "" {
		return checkout.OrderID, err
	}

	orderID, orderErr := s.loms.CreateOrder(ctx, userID, requestID, checkout.Items)
	if orderErr != nil && !orderRejected(orderErr) {
		return "", orderErr
	}

	finalizeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), checkoutFinalizeTimeout)
	defer cancel()
	err = s.withCart(finalizeCtx, userID, func(ctx context.Context) error {
		current, err := s.checkouts.GetCheckout(ctx, requestID)
		if orderErr != nil && (errors.Is(err, entity.ErrMissing) || err == nil && current.UserID != userID) {
			return nil
		}
		if err != nil {
			return err
		}
		if current.UserID != userID {
			return entity.ErrConflict
		}

		if current.OrderID != "" {
			orderID = current.OrderID
			orderErr = nil
			return nil
		}

		if orderErr != nil {
			return s.checkouts.AbortCheckout(ctx, requestID)
		}
		return s.finishCheckout(ctx, checkout, orderID)
	})
	if err != nil {
		return "", err
	}
	return orderID, orderErr
}

func (s *service) checkCartMutable(ctx context.Context, userID string) error {
	if s.checkouts == nil {
		return nil
	}
	pending, err := s.checkouts.HasPendingCheckout(ctx, userID)
	if err != nil {
		return err
	}
	if pending {
		return entity.ErrConflict
	}
	return nil
}

func (s *service) prepareCheckout(ctx context.Context, userID, requestID string) (entity.Checkout, error) {
	checkout, err := s.checkouts.GetCheckout(ctx, requestID)
	if err == nil {
		if checkout.UserID != userID {
			return entity.Checkout{}, entity.ErrConflict
		}
		return checkout, nil
	}
	if !errors.Is(err, entity.ErrMissing) {
		return entity.Checkout{}, err
	}

	if err = s.checkCartMutable(ctx, userID); err != nil {
		return entity.Checkout{}, err
	}

	items, err := s.carts.ListItems(ctx, userID)
	if err != nil {
		return entity.Checkout{}, err
	}
	if len(items) == 0 {
		return entity.Checkout{}, entity.ErrState
	}

	return s.checkouts.StartCheckout(ctx, entity.Checkout{
		RequestID: requestID,
		UserID:    userID,
		Items:     items,
	})
}

func (s *service) completeCheckout(ctx context.Context, checkout entity.Checkout, done chan struct{}) (string, error) {
	orderID, err := s.loms.CreateOrder(ctx, checkout.UserID, checkout.RequestID, checkout.Items)

	s.mu.Lock()
	defer func() {
		delete(s.checkoutCalls, checkout.RequestID)
		close(done)
		s.mu.Unlock()
	}()

	finalizeCtx := context.WithoutCancel(ctx)
	if err != nil {
		if orderRejected(err) {
			if abortErr := s.checkouts.AbortCheckout(finalizeCtx, checkout.RequestID); abortErr != nil {
				return "", abortErr
			}
		}
		return "", err
	}

	if err = s.finishCheckout(finalizeCtx, checkout, orderID); err != nil {
		return "", err
	}
	return orderID, nil
}

func orderRejected(err error) bool {
	return errors.Is(err, entity.ErrUnauthenticated) || errors.Is(err, entity.ErrForbidden) ||
		errors.Is(err, entity.ErrMissing) || errors.Is(err, entity.ErrInvalid) ||
		errors.Is(err, entity.ErrState) || errors.Is(err, entity.ErrConflict)
}

func (s *service) finishCheckout(ctx context.Context, checkout entity.Checkout, orderID string) error {
	if err := s.carts.ClearCart(ctx, checkout.UserID); err != nil {
		return err
	}
	return s.checkouts.FinishCheckout(ctx, checkout.RequestID, orderID)
}

func (s *service) availableCount(ctx context.Context, sku string) (int, error) {
	product, err := s.catalog.GetProduct(ctx, sku)
	if err != nil {
		return 0, err
	}

	if !product.Active {
		return 0, entity.ErrState
	}

	stock, err := s.catalog.GetStock(ctx, sku)
	if err != nil {
		return 0, err
	}

	return min(stock, entity.MaxItemCount), nil
}
