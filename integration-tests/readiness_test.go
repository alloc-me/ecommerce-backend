package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

func waitForServices(ctx context.Context, c *config) error {
	wait := func(name string, check func(context.Context) error) error {
		var last error

		for {
			attempt, cancel := context.WithTimeout(ctx, 2*time.Second)
			last = check(attempt)

			cancel()

			if last == nil {
				return nil
			}

			select {
			case <-ctx.Done():
				return fmt.Errorf("%s: %w (last response: %v)", name, ctx.Err(), last)

			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	probe := func(ctx context.Context, actor *config, method, path string, body any, want int, target any) error {
		res, err := actor.send(ctx, method, path, body)

		if err != nil {
			return err
		}

		if res.Status != want {
			return fmt.Errorf("%s %s: HTTP %d: %s", method, path, res.Status, res.Body)
		}

		if target != nil {
			return json.Unmarshal(res.Body, target)
		}

		return nil
	}

	if err := wait("LOMS/catalog", func(ctx context.Context) error {
		var page productPage

		if err := probe(ctx, c, http.MethodGet, "/v1/products?limit=1", nil, http.StatusOK, &page); err != nil {
			return err
		}

		if page.Products == nil {
			return fmt.Errorf("missing products array")
		}

		return nil
	}); err != nil {
		return err
	}

	user := uniqueID()

	if err := wait("Cart", func(ctx context.Context) error {
		var frame struct {
			Result *basket `json:"result"`
		}

		if err := probe(ctx, c, http.MethodGet, cartPath(user), nil, http.StatusOK, &frame); err != nil {
			return err
		}

		if frame.Result == nil || frame.Result.Items == nil {
			return fmt.Errorf("missing cart envelope")
		}

		return nil
	}); err != nil {
		return err
	}

	if err := wait("Notifier", func(ctx context.Context) error {
		return probe(
			ctx,
			c,
			http.MethodPost,
			"/v1/notifications",
			newNotification(),
			http.StatusNoContent,
			nil,
		)
	}); err != nil {
		return err
	}

	sku, key := uniqueSKU(), uniqueID()

	if err := wait("LOMS/product creation", func(ctx context.Context) error {
		res, err := c.send(
			ctx,
			http.MethodPost,
			"/v1/products",
			map[string]any{
				"sku":   sku,
				"name":  "Readiness probe",
				"price": 1,
			},
		)

		if err != nil {
			return err
		}

		if res.Status != http.StatusCreated && res.Status != http.StatusConflict {
			return fmt.Errorf("create probe product: %d %s", res.Status, res.Body)
		}

		var p product

		if err = probe(ctx, c, http.MethodGet, productPath(sku), nil, http.StatusOK, &p); err != nil {
			return err
		}

		if p.SKU != sku || p.Price != 1 {
			return fmt.Errorf("unexpected probe product")
		}

		return nil
	}); err != nil {
		return err
	}

	if err := wait("LOMS/stocks", func(ctx context.Context) error {
		return probe(
			ctx,
			c,
			http.MethodPut,
			productPath(sku)+"/stock",
			map[string]int{"count": 1},
			http.StatusNoContent,
			nil,
		)
	}); err != nil {
		return err
	}

	if err := wait("Cart/LOMS", func(ctx context.Context) error {
		probeUser := uniqueID()

		return probe(
			ctx,
			c,
			http.MethodPost,
			cartPath(probeUser)+"/items",
			orderItem{
				SKU:   sku,
				Count: 1,
			},
			http.StatusNoContent,
			nil,
		)
	}); err != nil {
		return err
	}

	var created orderCreated

	if err := wait("LOMS/orders", func(ctx context.Context) error {
		if err := probe(
			ctx,
			c,
			http.MethodPost,
			"/v1/orders",
			createOrder{
				UserID:    approvedUser,
				RequestID: key,
				Items: []orderItem{
					{
						SKU:   sku,
						Count: 1,
					},
				},
			},
			http.StatusCreated,
			&created,
		); err != nil {
			return err
		}

		if created.OrderID == "" {
			return fmt.Errorf("missing order_id")
		}

		return nil
	}); err != nil {
		return err
	}

	return wait("Billing via order payment", func(ctx context.Context) error {
		if err := probe(
			ctx,
			c,
			http.MethodPost,
			orderPath(created.OrderID)+"/payments",
			nil,
			http.StatusNoContent,
			nil,
		); err != nil {
			return err
		}

		var result orderResponse

		if err := probe(
			ctx,
			c,
			http.MethodGet,
			orderPath(created.OrderID),
			nil,
			http.StatusOK,
			&result,
		); err != nil {
			return err
		}

		if result.Order == nil || result.Order.Status != paid || result.Order.Payment == nil || result.Order.Payment.PaymentID == "" {
			return fmt.Errorf("probe order is not paid")
		}

		return nil
	})
}
