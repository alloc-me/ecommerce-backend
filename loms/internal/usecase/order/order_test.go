package order

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	orderrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/order"
	productrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/product"
	stockrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/stocks"
)

type stockStore interface {
	GetStock(context.Context, string) (int, error)
	SetStock(context.Context, string, int) error
}
type productStore interface {
	UpdateProduct(context.Context, entity.Product) (entity.Product, error)
	CreateProduct(context.Context, entity.Product) (entity.Product, error)
}

type billingFunc func(context.Context, string, string, int64) (entity.Payment, error)

func (f billingFunc) CreatePayment(ctx context.Context, e, u string, a int64) (entity.Payment, error) {
	return f(ctx, e, u, a)
}

type notifyFunc func(context.Context, entity.Order, entity.Transition) error

func (f notifyFunc) NotifyOrderStatusChanged(ctx context.Context, o entity.Order, tr entity.Transition) error {
	return f(ctx, o, tr)
}

func fixture(t *testing.T, b billingFunc) (*service, string) {
	t.Helper()
	ctx := t.Context()
	products := productrepo.NewInMemoryProductsRepository()
	stocks := stockrepo.NewInMemoryStocksRepository()
	if _, err := products.CreateProduct(ctx, entity.Product{Sku: "SKU", Name: "Original", Price: 125, Active: true}); err != nil {
		t.Fatal(err)
	}
	if err := stocks.SetStock(ctx, "SKU", 10); err != nil {
		t.Fatal(err)
	}
	s := New(orderrepo.NewInMemoryOrdersRepository(), products, stocks, b, notifyFunc(func(context.Context, entity.Order, entity.Transition) error { return entity.ErrUnavailable }))
	id, err := s.CreateOrder(ctx, entity.CreateOrderCommand{UserID: "USER", RequestID: "REQUEST", Items: []entity.Item{{Sku: "sku", Count: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	return s, id
}
func getOrder(t *testing.T, s *service, id string) entity.Order {
	t.Helper()
	o, err := s.GetOrder(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func stockCount(t *testing.T, s *service) int {
	t.Helper()
	count, err := s.stocks.(stockStore).GetStock(t.Context(), "SKU")
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestOrderSnapshotAndIdempotency(t *testing.T) {
	s, id := fixture(t, nil)
	ctx := t.Context()
	if _, err := s.products.(productStore).UpdateProduct(ctx, entity.Product{Sku: "SKU", Name: "Changed", Price: 999, Active: false}); err != nil {
		t.Fatal(err)
	}
	o := getOrder(t, s, id)
	if o.TotalAmountMinor != 250 || o.Items[0].Name != "Original" || o.Items[0].Price != 125 || o.UserID != "user" || o.Currency != "RUB" {
		t.Fatalf("snapshot = %+v", o)
	}
	command := entity.CreateOrderCommand{UserID: "USER", RequestID: "REQUEST", Items: []entity.Item{{Sku: "sku", Count: 2}}}
	again, err := s.CreateOrder(ctx, command)
	if err != nil || again != id {
		t.Fatalf("repeat = %s %v", again, err)
	}
	command.Items[0].Count = 3
	if _, err = s.CreateOrder(ctx, command); !errors.Is(err, entity.ErrConflict) {
		t.Fatal(err)
	}
	if stockCount(t, s) != 8 {
		t.Fatal("repeat reserved stock")
	}
	if err = s.CancelOrder(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err = s.CancelOrder(ctx, id); !errors.Is(err, entity.ErrState) {
		t.Fatal(err)
	}
	if stockCount(t, s) != 10 || getOrder(t, s, id).Status != entity.OrderStatusCancelled {
		t.Fatal("reserve not returned exactly once")
	}
	if err = s.PayOrder(ctx, id); !errors.Is(err, entity.ErrState) {
		t.Fatal(err)
	}
}

func TestPaymentSequences(t *testing.T) {
	for _, tc := range []struct {
		name            string
		steps           []string
		final           entity.OrderStatus
		payments, stock int
	}{
		{"success", []string{"success"}, entity.OrderStatusPaid, 1, 8},
		{"three declines", []string{"decline", "decline", "decline"}, entity.OrderStatusFailed, 3, 10},
		{"third payment succeeds", []string{"decline", "decline", "success"}, entity.OrderStatusPaid, 3, 8},
		{"transport retry does not consume attempt", []string{"unknown", "decline", "decline", "success"}, entity.OrderStatusPaid, 3, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ids []string
			calls := 0
			s, id := fixture(t, billingFunc(func(_ context.Context, external, user string, amount int64) (entity.Payment, error) {
				if user != "user" || amount != 250 || external == "" {
					t.Errorf("billing args = %s %s %d", external, user, amount)
				}
				ids = append(ids, external)
				step := tc.steps[calls]
				calls++
				if step == "unknown" {
					return entity.Payment{}, entity.ErrUnavailable
				}
				status := entity.PaymentStatusDeclined
				if step == "success" {
					status = entity.PaymentStatusSucceeded
				}
				return entity.Payment{ExternalID: external, PaymentID: fmt.Sprint(calls), AmountMinor: amount, Currency: entity.Currency, Status: status}, nil
			}))
			for i, step := range tc.steps {
				err := s.PayOrder(t.Context(), id)
				want := error(entity.ErrDeclined)
				if step == "success" {
					want = nil
				}
				if step == "unknown" {
					want = entity.ErrUnavailable
				}
				if !errors.Is(err, want) {
					t.Fatalf("step %d: %v, want %v", i, err, want)
				}
				o := getOrder(t, s, id)
				if step == "unknown" && (o.Status != entity.OrderStatusPaymentPending || len(o.Payments) != 1 || o.Payments[0].Status != entity.PaymentStatusPending || stockCount(t, s) != 8) {
					t.Fatalf("unknown result = %+v", o)
				}
				if i > 0 {
					if tc.steps[i-1] == "unknown" {
						if ids[i] != ids[i-1] {
							t.Fatal("retry changed external_id")
						}
					} else if ids[i] == ids[i-1] {
						t.Fatal("new attempt reused external_id")
					}
				}
			}
			o := getOrder(t, s, id)
			if o.Status != tc.final || len(o.Payments) != tc.payments || stockCount(t, s) != tc.stock {
				t.Fatalf("final order = %+v, stock = %d", o, stockCount(t, s))
			}
			err := s.PayOrder(t.Context(), id)
			if tc.final == entity.OrderStatusPaid {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.Is(err, entity.ErrState) {
				t.Fatal(err)
			}
			if calls != len(tc.steps) {
				t.Fatal("terminal order charged again")
			}
		})
	}
}

func TestCreateOrderFailureDoesNotReserveOtherItems(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []entity.Item
		want  error
	}{
		{"not enough stock", []entity.Item{{Sku: "SKU", Count: 1}, {Sku: "OTHER", Count: 1}}, entity.ErrStock},
		{"duplicate SKU", []entity.Item{{Sku: "sku", Count: 1}, {Sku: "SKU", Count: 1}}, entity.ErrInvalid},
		{"unknown SKU", []entity.Item{{Sku: "missing", Count: 1}}, entity.ErrMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := fixture(t, nil)
			if _, err := s.products.(productStore).CreateProduct(t.Context(), entity.Product{Sku: "OTHER", Price: 1, Active: true}); err != nil {
				t.Fatal(err)
			}
			_, err := s.CreateOrder(t.Context(), entity.CreateOrderCommand{UserID: "u", RequestID: "bad", Items: tc.items})
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v", err)
			}
			if stockCount(t, s) != 8 {
				t.Fatal("partial reservation")
			}
			if _, err = s.orders.GetOrderByRequestID(t.Context(), "u", "bad"); !errors.Is(err, entity.ErrMissing) {
				t.Fatal("failed order persisted")
			}
		})
	}
}

func TestConcurrentOrdersForLastItem(t *testing.T) {
	s, _ := fixture(t, nil)
	if err := s.stocks.(stockStore).SetStock(t.Context(), "SKU", 1); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			<-start
			_, err := s.CreateOrder(t.Context(), entity.CreateOrderCommand{UserID: "u", RequestID: fmt.Sprint(i), Items: []entity.Item{{Sku: "SKU", Count: 1}}})
			results <- err
		})
	}
	close(start)
	wg.Wait()
	close(results)
	success, failed := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, entity.ErrStock) {
			failed++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || failed != 1 || stockCount(t, s) != 0 {
		t.Fatalf("success=%d failed=%d stock=%d", success, failed, stockCount(t, s))
	}
}

type blockingOrderRepository struct {
	orderRepository
	started chan struct{}
	release chan struct{}
}

func (r *blockingOrderRepository) CreateOrder(ctx context.Context, order entity.Order) error {
	close(r.started)
	<-r.release
	return r.orderRepository.CreateOrder(ctx, order)
}

func TestConcurrentCreateOrderReusesReservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := fixture(t, nil)
		if err := s.stocks.(stockStore).SetStock(t.Context(), "SKU", 1); err != nil {
			t.Fatal(err)
		}

		r := &blockingOrderRepository{
			orderRepository: s.orders,
			started:         make(chan struct{}),
			release:         make(chan struct{}),
		}
		s.orders = r

		type result struct {
			id  string
			err error
		}
		results := make(chan result, 2)
		create := func() {
			id, err := s.CreateOrder(t.Context(), entity.CreateOrderCommand{
				UserID: "user", RequestID: "last-item", Items: []entity.Item{{Sku: "sku", Count: 1}},
			})
			results <- result{id: id, err: err}
		}
		go create()
		<-r.started
		go create()
		synctest.Wait()
		close(r.release)

		first, second := <-results, <-results
		if first.err != nil || second.err != nil || first.id == "" || first.id != second.id {
			t.Fatalf("orders = %+v and %+v", first, second)
		}
		if got := stockCount(t, s); got != 0 {
			t.Fatalf("stock after replay = %d", got)
		}
	})
}

func TestPaymentPendingBlocksCancellation(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	s, id := fixture(t, billingFunc(func(_ context.Context, e, u string, a int64) (entity.Payment, error) {
		close(entered)
		<-release
		return entity.Payment{ExternalID: e, Status: entity.PaymentStatusSucceeded}, nil
	}))
	done := make(chan error, 1)
	go func() { done <- s.PayOrder(t.Context(), id) }()
	<-entered
	err := s.CancelOrder(t.Context(), id)
	close(release)
	payErr := <-done
	if !errors.Is(err, entity.ErrState) || payErr != nil || stockCount(t, s) != 8 || getOrder(t, s, id).Status != entity.OrderStatusPaid {
		t.Fatalf("cancel=%v pay=%v", err, payErr)
	}
}

func TestConcurrentPaymentRetriesUseOneExternalID(t *testing.T) {
	const n = 8
	entered := make(chan string, n)
	release := make(chan struct{})
	s, id := fixture(t, billingFunc(func(_ context.Context, e, u string, a int64) (entity.Payment, error) {
		entered <- e
		<-release
		return entity.Payment{ExternalID: e, Status: entity.PaymentStatusSucceeded}, nil
	}))
	results := make(chan error, n)
	go func() { results <- s.PayOrder(t.Context(), id) }()
	external := <-entered
	for range n - 1 {
		go func() { results <- s.PayOrder(t.Context(), id) }()
	}
	for range n - 1 {
		if got := <-entered; got != external {
			t.Errorf("external_id = %s, want %s", got, external)
		}
	}
	close(release)
	success := 0
	for range n {
		err := <-results
		if err == nil {
			success++
		} else if !errors.Is(err, entity.ErrState) {
			t.Fatal(err)
		}
	}
	o := getOrder(t, s, id)
	if success < 1 || len(o.Payments) != 1 || o.Status != entity.OrderStatusPaid || stockCount(t, s) != 8 {
		t.Fatalf("order = %+v, success=%d", o, success)
	}
}

func TestListOrdersPagination(t *testing.T) {
	s, firstID := fixture(t, nil)
	for _, request := range []string{"second", "third"} {
		if _, err := s.CreateOrder(t.Context(), entity.CreateOrderCommand{UserID: "user", RequestID: request, Items: []entity.Item{{Sku: "SKU", Count: 1}}}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := s.ListOrders(t.Context(), "USER", "", 2)
	if err != nil || len(first.Orders) != 2 || first.Orders[0].ID != firstID || first.NextAfterOrderID != first.Orders[1].ID {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	last, err := s.ListOrders(t.Context(), "USER", first.NextAfterOrderID, 2)
	if err != nil || len(last.Orders) != 1 || last.NextAfterOrderID != "" || last.Orders[0].ID <= first.NextAfterOrderID {
		t.Fatalf("last page = %+v, %v", last, err)
	}
	all, err := s.ListOrders(t.Context(), "user", "", 0)
	if err != nil || len(all.Orders) != 3 {
		t.Fatalf("default page = %+v, %v", all, err)
	}
	other, err := s.ListOrders(t.Context(), "other", "", 2)
	if err != nil || len(other.Orders) != 0 {
		t.Fatalf("other user's orders = %+v, %v", other, err)
	}
	for _, limit := range []int{-1, 101} {
		if _, err := s.ListOrders(t.Context(), "user", "", limit); !errors.Is(err, entity.ErrInvalid) {
			t.Fatal(err)
		}
	}
}
