package cart

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	cartrepo "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/repository/cart"
	checkoutrepo "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/repository/checkout"
)

type catalogStub struct {
	product              entity.Product
	stock                int
	productErr, stockErr error
}

func (c *catalogStub) GetProduct(_ context.Context, sku string) (entity.Product, error) {
	p := c.product
	p.Sku = sku
	return p, c.productErr
}
func (c *catalogStub) GetStock(context.Context, string) (int, error) { return c.stock, c.stockErr }

type orderFunc func(context.Context, string, string, []entity.Item) (string, error)

func (f orderFunc) CreateOrder(ctx context.Context, u, r string, i []entity.Item) (string, error) {
	return f(ctx, u, r, i)
}

func TestCartOperations(t *testing.T) {
	ctx := t.Context()
	s := New(cartrepo.NewInMemoryCartsRepository(), checkoutrepo.NewInMemoryCheckoutsRepository(), &catalogStub{product: entity.Product{Name: "Book", Price: 123, Active: true}, stock: 10}, nil)
	for range 2 {
		if err := s.AddItem(ctx, "ALICE", "book", 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddItem(ctx, "bob", "book", 1); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListCart(ctx, "alice")
	if err != nil || got.TotalPrice != 492 || len(got.Items) != 1 || got.Items[0].Count != 4 || got.Items[0].Sku != "BOOK" || got.Items[0].Name != "Book" {
		t.Fatalf("cart = %+v, %v", got, err)
	}
	if err = s.SetItemQuantity(ctx, "alice", "book", 3); err != nil {
		t.Fatal(err)
	}
	got, err = s.ListCart(ctx, "ALICE")
	if err != nil || got.TotalPrice != 369 || got.Items[0].Count != 3 {
		t.Fatalf("cart = %+v, %v", got, err)
	}
	bob, err := s.ListCart(ctx, "bob")
	if err != nil || bob.Items[0].Count != 1 {
		t.Fatalf("bob = %+v, %v", bob, err)
	}
	for range 2 {
		if err = s.DeleteItem(ctx, "alice", "book"); err != nil {
			t.Fatal(err)
		}
		if err = s.ClearCart(ctx, "alice"); err != nil {
			t.Fatal(err)
		}
	}
	got, err = s.ListCart(ctx, "alice")
	if err != nil || len(got.Items) != 0 {
		t.Fatalf("cart = %+v, %v", got, err)
	}
}

func TestUnavailableProductDoesNotChangeCart(t *testing.T) {
	for _, tc := range []struct {
		name    string
		catalog catalogStub
		count   int
		want    error
	}{
		{"unknown", catalogStub{productErr: entity.ErrMissing}, 1, entity.ErrMissing},
		{"inactive", catalogStub{product: entity.Product{Active: false}}, 1, entity.ErrState},
		{"catalog unavailable", catalogStub{productErr: entity.ErrUnavailable}, 1, entity.ErrUnavailable},
		{"stock unavailable", catalogStub{product: entity.Product{Active: true}, stockErr: entity.ErrUnavailable}, 1, entity.ErrUnavailable},
		{"insufficient stock", catalogStub{product: entity.Product{Active: true}, stock: 2}, 3, entity.ErrStock},
		{"maximum quantity", catalogStub{product: entity.Product{Active: true}, stock: 2000}, 1001, entity.ErrStock},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := cartrepo.NewInMemoryCartsRepository()
			s := New(repo, nil, &tc.catalog, nil)
			for _, act := range []func(context.Context, string, string, int) error{s.AddItem, s.SetItemQuantity} {
				if err := act(t.Context(), "u", "sku", tc.count); !errors.Is(err, tc.want) {
					t.Fatalf("error = %v, want %v", err, tc.want)
				}
			}
			items, err := repo.ListItems(t.Context(), "u")
			if err != nil || len(items) != 0 {
				t.Fatalf("items = %v, %v", items, err)
			}
		})
	}
}

func TestListPropagatesCatalogFailure(t *testing.T) {
	repo := cartrepo.NewInMemoryCartsRepository()
	if err := repo.AddItem(t.Context(), "u", "SKU", 1, 10); err != nil {
		t.Fatal(err)
	}
	s := New(repo, nil, &catalogStub{productErr: entity.ErrUnavailable}, nil)
	if _, err := s.ListCart(t.Context(), "u"); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestCheckoutRetriesLostResponse(t *testing.T) {
	ctx := t.Context()
	repo := cartrepo.NewInMemoryCartsRepository()
	checkouts := checkoutrepo.NewInMemoryCheckoutsRepository()
	if err := repo.AddItem(ctx, "user", "SKU", 2, 10); err != nil {
		t.Fatal(err)
	}
	calls := 0
	s := New(repo, checkouts, nil, orderFunc(func(_ context.Context, u, r string, items []entity.Item) (string, error) {
		calls++
		if u != "user" || r != "request" || !reflect.DeepEqual(items, []entity.Item{{Sku: "SKU", Count: 2}}) {
			t.Errorf("LOMS arguments = %s %s %v", u, r, items)
		}
		if calls == 1 {
			return "", entity.ErrUnavailable
		}
		return "order", nil
	}))
	if _, err := s.CheckoutCart(ctx, "USER", "REQUEST"); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatal(err)
	}
	items, err := repo.ListItems(ctx, "user")
	if err != nil || len(items) != 1 || items[0].Count != 2 {
		t.Fatalf("lost cart: %v, %v", items, err)
	}
	if err := s.ClearCart(ctx, "USER"); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("clear during pending checkout: %v", err)
	}
	if _, err := s.CheckoutCart(ctx, "USER", "different"); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("new checkout during pending checkout: %v", err)
	}
	for range 2 {
		id, err := s.CheckoutCart(ctx, "USER", "REQUEST")
		if err != nil || id != "order" {
			t.Fatalf("checkout = %s %v", id, err)
		}
	}
	if calls != 2 {
		t.Fatalf("LOMS calls = %d", calls)
	}
	items, err = repo.ListItems(ctx, "user")
	if err != nil || len(items) != 0 {
		t.Fatalf("cart not cleared: %v, %v", items, err)
	}
	if _, err = s.CheckoutCart(ctx, "other", "request"); !errors.Is(err, entity.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = s.CheckoutCart(ctx, "user", "new"); !errors.Is(err, entity.ErrState) {
		t.Fatal(err)
	}
}

func TestConcurrentCartAdditions(t *testing.T) {
	repo := cartrepo.NewInMemoryCartsRepository()
	s := New(repo, nil, &catalogStub{product: entity.Product{Active: true}, stock: 100}, nil)
	start := make(chan struct{})
	results := make(chan error, 100)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() { <-start; results <- s.AddItem(t.Context(), "user", "sku", 1) })
	}
	close(start)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	items, err := repo.ListItems(t.Context(), "user")
	if err != nil || len(items) != 1 || items[0].Count != 100 {
		t.Fatalf("items = %v %v", items, err)
	}
}

type persistentCartStub struct {
	cartRepository
	checkoutRepository
	inTransaction bool
}

func (s *persistentCartStub) WithTx(ctx context.Context, fn func(context.Context) error) error {
	s.inTransaction = true
	defer func() { s.inTransaction = false }()
	return fn(ctx)
}

func (s *persistentCartStub) LockCart(context.Context, string) error {
	if !s.inTransaction {
		return errors.New("locking cart outside transaction")
	}
	return nil
}

func TestPersistentCheckoutKeepsNewCartOnReplay(t *testing.T) {
	ctx := t.Context()
	repo := &persistentCartStub{
		cartRepository:     cartrepo.NewInMemoryCartsRepository(),
		checkoutRepository: checkoutrepo.NewInMemoryCheckoutsRepository(),
	}
	catalog := &catalogStub{product: entity.Product{Active: true}, stock: 10}
	calls := 0
	s := NewPersistent(repo, catalog, orderFunc(func(_ context.Context, user, request string, items []entity.Item) (string, error) {
		if repo.inTransaction {
			t.Fatal("LOMS called inside a cart transaction")
		}
		if user != "user" || request != "request" || !reflect.DeepEqual(items, []entity.Item{{Sku: "SKU", Count: 2}}) {
			t.Fatalf("LOMS request = %s, %s, %v", user, request, items)
		}
		calls++
		if calls == 1 {
			return "", entity.ErrUnavailable
		}
		return "order", nil
	}))
	if err := s.AddItem(ctx, "USER", "sku", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckoutCart(ctx, "USER", "REQUEST"); !errors.Is(err, entity.ErrUnavailable) {
		t.Fatalf("first checkout = %v", err)
	}
	if err := s.ClearCart(ctx, "USER"); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("clear during pending checkout = %v", err)
	}
	if _, err := s.CheckoutCart(ctx, "USER", "another"); !errors.Is(err, entity.ErrConflict) {
		t.Fatalf("new checkout during pending checkout = %v", err)
	}
	if id, err := s.CheckoutCart(ctx, "USER", "REQUEST"); err != nil || id != "order" {
		t.Fatalf("retry = %q, %v", id, err)
	}

	if err := s.AddItem(ctx, "USER", "new", 1); err != nil {
		t.Fatal(err)
	}
	if id, err := s.CheckoutCart(ctx, "USER", "REQUEST"); err != nil || id != "order" {
		t.Fatalf("replay = %q, %v", id, err)
	}
	items, err := repo.ListItems(ctx, "user")
	if err != nil || !reflect.DeepEqual(items, []entity.Item{{Sku: "NEW", Count: 1}}) || calls != 2 {
		t.Fatalf("cart = %v, error = %v, LOMS calls = %d", items, err, calls)
	}
}
