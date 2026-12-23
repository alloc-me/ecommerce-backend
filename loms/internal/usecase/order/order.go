package order

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

const (
	DefaultListLimit    = 20
	MaxListLimit        = 100
	MaxPaymentAttempts  = 3
	notificationTimeout = 5 * time.Second
)

type (
	persistentOrders interface {
		orderRepository
		WithTx(ctx context.Context, fn func(context.Context) error) error
		LockOrderRequest(ctx context.Context, userID, requestID string) (string, error)
		RejectOrderRequest(ctx context.Context, userID, requestID, rejection string) error
		LockOrder(ctx context.Context, orderID string) (entity.Order, error)
		EnqueueNotification(ctx context.Context, order entity.Order, transition entity.Transition) error
	}

	orderRepository interface {
		CreateOrder(ctx context.Context, order entity.Order) error
		GetOrder(ctx context.Context, orderID string) (entity.Order, error)
		GetOrderByRequestID(ctx context.Context, userID, requestID string) (entity.Order, error)
		ListUserOrders(ctx context.Context, userID, afterOrderID string, limit int) ([]entity.Order, error)
		UpdateOrder(ctx context.Context, order entity.Order) (entity.Order, error)
	}

	productRepository interface {
		GetProduct(ctx context.Context, sku string) (entity.Product, error)
	}

	stocksRepository interface {
		ReserveStocks(ctx context.Context, items []entity.Item) error
		ReleaseStocks(ctx context.Context, items []entity.Item) error
		ConsumeStocks(ctx context.Context, items []entity.Item) error
	}

	billingClient interface {
		CreatePayment(ctx context.Context, externalID, userID string, amountMinor int64) (entity.Payment, error)
	}

	notificationClient interface {
		NotifyOrderStatusChanged(ctx context.Context, order entity.Order, transition entity.Transition) error
	}
)

type service struct {
	orders     orderRepository
	products   productRepository
	stocks     stocksRepository
	billing    billingClient
	notifier   notificationClient
	persistent persistentOrders
	creations  creations
}

func New(
	orders orderRepository,
	products productRepository,
	stocks stocksRepository,
	billing billingClient,
	notifier notificationClient,
) *service {
	return &service{
		orders:   orders,
		products: products,
		stocks:   stocks,
		billing:  billing,
		notifier: notifier,
	}
}

func NewPersistent(orders persistentOrders, products productRepository, stocks stocksRepository, billing billingClient) *service {
	return &service{orders: orders, products: products, stocks: stocks, billing: billing, persistent: orders}
}

func (s *service) withTx(ctx context.Context, fn func(context.Context) error) error {
	if s.persistent != nil {
		return s.persistent.WithTx(ctx, fn)
	}
	return fn(ctx)
}

func (s *service) orderForUpdate(ctx context.Context, orderID string) (entity.Order, error) {
	if s.persistent != nil {
		return s.persistent.LockOrder(ctx, orderID)
	}
	return s.orders.GetOrder(ctx, orderID)
}

func (s *service) notify(ctx context.Context, order entity.Order, transition entity.Transition) error {
	if s.persistent != nil {
		return s.persistent.EnqueueNotification(ctx, order, transition)
	}

	notifyCtx, cancel := context.WithTimeout(ctx, notificationTimeout)
	defer cancel()
	_ = s.notifier.NotifyOrderStatusChanged(notifyCtx, order, transition)
	return nil
}

func (s *service) GetOrder(ctx context.Context, orderID string) (entity.Order, error) {
	orderID = strings.ToLower(orderID)
	return s.orders.GetOrder(ctx, orderID)
}

func (s *service) ListOrders(ctx context.Context, userID, afterOrderID string, limit int) (entity.ListOrdersResult, error) {
	if limit < 0 || limit > MaxListLimit {
		return entity.ListOrdersResult{}, entity.ErrInvalid
	}

	if limit == 0 {
		limit = DefaultListLimit
	}

	userID = strings.ToLower(userID)
	afterOrderID = strings.ToLower(afterOrderID)

	orders, err := s.orders.ListUserOrders(ctx, userID, afterOrderID, limit+1)
	if err != nil {
		return entity.ListOrdersResult{}, err
	}

	if len(orders) == 0 || len(orders) != limit+1 {
		return entity.ListOrdersResult{Orders: orders, NextAfterOrderID: ""}, nil
	}

	return entity.ListOrdersResult{
		Orders:           orders[:limit],
		NextAfterOrderID: orders[limit-1].ID,
	}, nil
}

func (s *service) CreateOrder(ctx context.Context, command entity.CreateOrderCommand) (string, error) {
	command.UserID = strings.ToLower(command.UserID)
	command.RequestID = strings.ToLower(command.RequestID)
	command.Items = slices.Clone(command.Items)

	skus := make(map[string]struct{}, len(command.Items))
	for i := range command.Items {
		command.Items[i].Sku = strings.ToUpper(command.Items[i].Sku)

		if _, ok := skus[command.Items[i].Sku]; ok {
			return "", entity.ErrInvalid
		}
		skus[command.Items[i].Sku] = struct{}{}
	}

	if s.persistent != nil {
		return s.createPersistentOrder(ctx, command)
	}

	release, err := s.creations.acquire(ctx, command.UserID, command.RequestID)
	if err != nil {
		return "", err
	}
	defer release()
	return s.createOrder(ctx, command)
}

func (s *service) createPersistentOrder(ctx context.Context, command entity.CreateOrderCommand) (string, error) {
	var orderID string
	var rejection string
	err := s.withTx(ctx, func(ctx context.Context) error {
		var err error
		rejection, err = s.persistent.LockOrderRequest(ctx, command.UserID, command.RequestID)
		if err != nil || rejection != "" {
			return err
		}
		orderID, err = s.createOrder(ctx, command)
		return err
	})
	if err == nil {
		return orderID, orderRejectionError(rejection)
	}

	rejection = orderRejectionCode(err)
	if rejection == "" {
		return "", err
	}
	return s.recordOrderRejection(ctx, command, rejection)
}

func (s *service) recordOrderRejection(ctx context.Context, command entity.CreateOrderCommand, rejection string) (string, error) {
	var orderID string
	err := s.withTx(ctx, func(ctx context.Context) error {
		stored, err := s.persistent.LockOrderRequest(ctx, command.UserID, command.RequestID)
		if err != nil {
			return err
		}
		if stored != "" {
			rejection = stored
			return nil
		}
		order, err := s.orders.GetOrderByRequestID(ctx, command.UserID, command.RequestID)
		if err == nil {
			if !sameRequest(order, command) {
				return entity.ErrConflict
			}
			orderID, rejection = order.ID, ""
			return nil
		}
		if !errors.Is(err, entity.ErrMissing) {
			return err
		}
		return s.persistent.RejectOrderRequest(ctx, command.UserID, command.RequestID, rejection)
	})
	if err != nil {
		return "", err
	}
	return orderID, orderRejectionError(rejection)
}

var orderRejections = []struct {
	code string
	err  error
}{
	{"missing", entity.ErrMissing},
	{"state", entity.ErrState},
	{"stock", entity.ErrStock},
}

func orderRejectionCode(err error) string {
	for _, rejection := range orderRejections {
		if errors.Is(err, rejection.err) {
			return rejection.code
		}
	}
	return ""
}

func orderRejectionError(code string) error {
	if code == "" {
		return nil
	}
	for _, rejection := range orderRejections {
		if rejection.code == code {
			return rejection.err
		}
	}
	return errors.New("unknown stored order rejection")
}

func (s *service) createOrder(ctx context.Context, command entity.CreateOrderCommand) (string, error) {
	existing, err := s.orders.GetOrderByRequestID(ctx, command.UserID, command.RequestID)
	if err == nil && sameRequest(existing, command) {
		return existing.ID, nil
	}
	if err == nil {
		return "", entity.ErrConflict
	}
	if !errors.Is(err, entity.ErrMissing) {
		return "", err
	}

	items := make([]entity.OrderItem, 0, len(command.Items))
	var total int64
	for _, item := range command.Items {
		var product entity.Product
		product, err = s.products.GetProduct(ctx, item.Sku)
		if err != nil {
			return "", err
		}

		if !product.Active {
			return "", entity.ErrState
		}

		items = append(items, entity.OrderItem{
			Item:  item,
			Name:  product.Name,
			Price: product.Price,
		})
		total += int64(product.Price) * int64(item.Count)
	}

	if total > entity.MaxAmountMinor {
		return "", entity.ErrState
	}

	now := time.Now()
	order := entity.Order{
		ID:               uuid.Must(uuid.NewV7()).String(),
		UserID:           command.UserID,
		RequestID:        command.RequestID,
		Items:            items,
		TotalAmountMinor: total,
		Currency:         entity.Currency,
		Payments:         []entity.Payment{},
		CreatedAt:        now,
	}
	order.SetStatus(entity.Transition{
		Status:      entity.OrderStatusAwaitingPayment,
		OccurredAt:  now,
		OperationID: uuid.Must(uuid.NewV7()).String(),
	})

	err = s.stocks.ReserveStocks(ctx, command.Items)
	if err != nil {
		return "", err
	}

	createErr := s.orders.CreateOrder(ctx, order)
	if createErr != nil {
		if s.persistent != nil {
			return "", createErr
		}

		err = s.stocks.ReleaseStocks(context.WithoutCancel(ctx), command.Items)
		if err != nil {
			return "", err
		}

		if !errors.Is(createErr, entity.ErrConflict) {
			return "", createErr
		}

		existing, err = s.orders.GetOrderByRequestID(ctx, command.UserID, command.RequestID)
		if err != nil {
			return "", err
		}

		if !sameRequest(existing, command) {
			return "", entity.ErrConflict
		}

		return existing.ID, nil
	}

	if err := s.notify(ctx, order, order.History[len(order.History)-1]); err != nil {
		return "", err
	}
	return order.ID, nil
}

func (s *service) CancelOrder(ctx context.Context, orderID string) error {
	orderID = strings.ToLower(orderID)
	return s.withTx(ctx, func(ctx context.Context) error {
		return s.cancelOrder(ctx, orderID)
	})
}

func (s *service) cancelOrder(ctx context.Context, orderID string) error {
	order, err := s.orderForUpdate(ctx, orderID)
	if err != nil {
		return err
	}
	if order.Status != entity.OrderStatusAwaitingPayment {
		return entity.ErrState
	}

	transition := entity.Transition{
		Status:      entity.OrderStatusCancelled,
		OccurredAt:  time.Now(),
		OperationID: uuid.Must(uuid.NewV7()).String(),
	}
	order.SetStatus(transition)

	order, err = s.orders.UpdateOrder(ctx, order)
	if err != nil {
		return err
	}
	stockCtx := ctx
	if s.persistent == nil {
		stockCtx = context.WithoutCancel(ctx)
	}
	if err = s.stocks.ReleaseStocks(stockCtx, orderItems(order)); err != nil {
		return err
	}

	return s.notify(ctx, order, transition)
}

func (s *service) PayOrder(ctx context.Context, orderID string) error {
	orderID = strings.ToLower(orderID)

	var order entity.Order
	err := s.withTx(ctx, func(ctx context.Context) error {
		var err error
		order, err = s.startPayment(ctx, orderID)
		return err
	})
	if err != nil || order.Status == entity.OrderStatusPaid {
		return err
	}

	pending := order.Payments[len(order.Payments)-1]
	payment, err := s.billing.CreatePayment(ctx, pending.ExternalID, order.UserID, pending.AmountMinor)
	if err != nil {
		return err
	}
	if payment.ExternalID != pending.ExternalID ||
		(payment.Status != entity.PaymentStatusSucceeded && payment.Status != entity.PaymentStatusDeclined) {
		return entity.ErrDependency
	}

	finalizeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notificationTimeout)
	defer cancel()
	var result entity.PaymentStatus
	err = s.withTx(finalizeCtx, func(ctx context.Context) error {
		var finalizeErr error
		result, finalizeErr = s.finishPayment(ctx, orderID, payment)
		return finalizeErr
	})
	if err != nil {
		return err
	}
	if result == entity.PaymentStatusDeclined {
		return entity.ErrDeclined
	}
	return nil
}

func (s *service) startPayment(ctx context.Context, orderID string) (entity.Order, error) {
	order, err := s.orderForUpdate(ctx, orderID)
	if err != nil {
		return entity.Order{}, err
	}

	switch order.Status {
	case entity.OrderStatusPaid, entity.OrderStatusPaymentPending:
		return order, nil
	case entity.OrderStatusAwaitingPayment:
		order.Payments = append(order.Payments, entity.Payment{
			ExternalID:  uuid.Must(uuid.NewV7()).String(),
			AmountMinor: order.TotalAmountMinor,
			Currency:    entity.Currency,
			Status:      entity.PaymentStatusPending,
		})
		order.SetStatus(entity.Transition{
			Status:      entity.OrderStatusPaymentPending,
			OccurredAt:  time.Now(),
			OperationID: uuid.Must(uuid.NewV7()).String(),
		})
		return s.orders.UpdateOrder(ctx, order)
	default:
		return entity.Order{}, entity.ErrState
	}
}

func (s *service) finishPayment(ctx context.Context, orderID string, payment entity.Payment) (entity.PaymentStatus, error) {
	order, err := s.orderForUpdate(ctx, orderID)
	if err != nil {
		return "", err
	}

	attempt := slices.IndexFunc(order.Payments, func(saved entity.Payment) bool {
		return saved.ExternalID == payment.ExternalID
	})
	if attempt < 0 {
		return "", entity.ErrState
	}
	if completed := order.Payments[attempt].Status; completed != entity.PaymentStatusPending {
		return completed, nil
	}
	if order.Status != entity.OrderStatusPaymentPending || attempt != len(order.Payments)-1 {
		return "", entity.ErrState
	}
	order.Payments[attempt] = payment

	var status entity.OrderStatus
	switch {
	case payment.Status == entity.PaymentStatusSucceeded:
		status = entity.OrderStatusPaid
	case len(order.Payments) < MaxPaymentAttempts:
		status = entity.OrderStatusAwaitingPayment
	default:
		status = entity.OrderStatusFailed
	}

	transition := entity.Transition{
		Status:      status,
		OccurredAt:  time.Now(),
		OperationID: uuid.Must(uuid.NewV7()).String(),
	}
	order.SetStatus(transition)
	order, err = s.orders.UpdateOrder(ctx, order)
	if err != nil {
		return "", err
	}

	switch status {
	case entity.OrderStatusPaid:
		err = s.stocks.ConsumeStocks(ctx, orderItems(order))
	case entity.OrderStatusFailed:
		err = s.stocks.ReleaseStocks(ctx, orderItems(order))
	}
	if err != nil {
		return "", err
	}
	if status != entity.OrderStatusAwaitingPayment {
		if err = s.notify(ctx, order, transition); err != nil {
			return "", err
		}
	}
	return payment.Status, nil
}

func orderItems(order entity.Order) []entity.Item {
	items := make([]entity.Item, 0, len(order.Items))
	for _, item := range order.Items {
		items = append(items, item.Item)
	}
	return items
}

func sameRequest(order entity.Order, command entity.CreateOrderCommand) bool {
	if order.UserID != command.UserID || len(order.Items) != len(command.Items) {
		return false
	}

	counts := make(map[string]int, len(order.Items))
	for _, item := range order.Items {
		counts[item.Sku] = item.Count
	}

	for _, item := range command.Items {
		if count, ok := counts[item.Sku]; !ok || count != item.Count {
			return false
		}
	}

	return true
}
