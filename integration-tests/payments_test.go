package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestApprovedUserAndPaymentReplay(t *testing.T) {
	cfg := setup(t)

	sku := newProduct(t, cfg, 1000000, 200)
	id := newOrder(
		t,
		cfg,
		approvedUser,
		orderItem{
			SKU:   sku,
			Count: 100,
		},
	)

	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusNoContent)
	first := getOrder(t, cfg, id)

	require.Equal(t, paid, first.Status)
	require.NotNil(t, first.Payment)
	require.Equal(t, paymentSucceeded, first.Payment.Status)
	requireID(t, first.Payment.PaymentID)
	requireID(t, first.Payment.ExternalID)
	require.EqualValues(t, 100000000, first.Payment.AmountMinor)
	require.Equal(t, "RUB", first.Payment.Currency)
	require.NotNil(t, first.Payment.Antifraud)
	require.Empty(t, first.Payment.Antifraud.DeclineReason)
	require.NotEmpty(t, first.Payment.Antifraud.ModelVersion)
	require.Equal(t, []payment{*first.Payment}, first.Payments)

	for range 3 {
		cfg.request(
			t,
			http.MethodPost,
			orderPath(id)+"/payments",
			map[string]any{},
			http.StatusNoContent,
		)
	}

	require.Equal(t, first, getOrder(t, cfg, id))
	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusConflict)
	require.EqualValues(t, 100, stockCount(t, cfg, sku))
}

func TestDeclinedUserAndThreePaymentLimit(t *testing.T) {
	cfg := setup(t)
	a, b := newProduct(t, cfg, 100, 10), newProduct(t, cfg, 100, 10)

	id := newOrder(
		t,
		cfg,
		declinedUser,
		orderItem{
			SKU:   a,
			Count: 2,
		},
		orderItem{
			SKU:   b,
			Count: 3,
		},
	)
	keys, ids := map[string]bool{}, map[string]bool{}

	var previous []payment

	for attempt := range 3 {
		requireError(
			t,
			cfg.request(
				t,
				http.MethodPost,
				orderPath(id)+"/payments",
				nil,
				http.StatusConflict,
			),
			http.StatusConflict,
			9,
		)
		current := getOrder(t, cfg, id)
		want := awaitingPayment

		if attempt == 2 {
			want = failed
		}

		require.Equal(t, want, current.Status)
		require.NotNil(t, current.Payment)
		require.Equal(t, paymentDeclined, current.Payment.Status)
		requireID(t, current.Payment.ExternalID)
		requireID(t, current.Payment.PaymentID)
		require.False(t, keys[current.Payment.ExternalID])
		require.False(t, ids[current.Payment.PaymentID])
		keys[current.Payment.ExternalID] = true
		ids[current.Payment.PaymentID] = true

		require.Len(t, current.Payments, attempt+1)

		if attempt > 0 {
			require.Equal(t, previous, current.Payments[:attempt])
		}

		require.Equal(t, *current.Payment, current.Payments[attempt])
		require.EqualValues(t, 500, current.Payment.AmountMinor)
		require.NotNil(t, current.Payment.Antifraud)
		require.Equal(t, "simulated_decline", current.Payment.Antifraud.DeclineReason)
		require.Len(t, current.History, 1+2*(attempt+1))
		previous = current.Payments

		for sku, count := range map[string]uint64{
			a: 8,
			b: 7,
		} {
			if attempt == 2 {
				count = 10
			}

			require.Equal(t, count, stockCount(t, cfg, sku))
		}
	}

	before := getOrder(t, cfg, id)

	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusConflict)
	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusConflict)
	require.Equal(t, before, getOrder(t, cfg, id))
	require.EqualValues(t, 10, stockCount(t, cfg, a))
	inbox := observeInbox(t)
	requireProcessed(t, inbox, id,
		notificationEvent{OrderID: id, UserID: declinedUser, Status: "awaiting_payment", Sequence: 1},
		notificationEvent{OrderID: id, UserID: declinedUser, Status: "failed", Sequence: 2},
	)

}

func TestLostPaymentResponseIsRecovered(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		lostResponseUser,
		orderItem{
			SKU:   sku,
			Count: 2,
		},
	)

	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusGatewayTimeout)
	pending := getOrder(t, cfg, id)

	require.Equal(t, paymentPending, pending.Status)
	require.NotNil(t, pending.Payment)
	require.Len(t, pending.Payments, 1)
	require.Equal(t, paymentInProgress, pending.Payment.Status)
	require.Empty(t, pending.Payment.PaymentID)
	require.Nil(t, pending.Payment.Antifraud)
	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusConflict)
	cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusNoContent)
	resolved := getOrder(t, cfg, id)

	require.Equal(t, paid, resolved.Status)
	require.Len(t, resolved.Payments, 1)
	require.Equal(t, pending.Payment.ExternalID, resolved.Payment.ExternalID)
	requireID(t, resolved.Payment.PaymentID)

	for range 2 {
		cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusNoContent)
	}

	require.Equal(t, resolved, getOrder(t, cfg, id))
	require.EqualValues(t, 8, stockCount(t, cfg, sku))
}

func TestUnavailablePaymentRetainsReservationAndKey(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		unavailableUser,
		orderItem{
			SKU:   sku,
			Count: 2,
		},
	)

	var key string

	for range 4 {
		cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusServiceUnavailable)
		current := getOrder(t, cfg, id)

		require.Equal(t, paymentPending, current.Status)
		require.NotNil(t, current.Payment)
		require.Len(t, current.Payments, 1)

		if key == "" {
			key = current.Payment.ExternalID
		}

		require.Equal(t, key, current.Payment.ExternalID)
		require.Equal(t, paymentInProgress, current.Payment.Status)
		require.Empty(t, current.Payment.PaymentID)
		require.Nil(t, current.Payment.Antifraud)
	}

	cfg.request(t, http.MethodPost, orderPath(id)+"/cancellations", nil, http.StatusConflict)
	require.EqualValues(t, 8, stockCount(t, cfg, sku))
}

func TestPaymentDeadlineDoesNotMeanDecline(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		delayedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)

	defer cancel()

	_, err := cfg.send(ctx, http.MethodPost, orderPath(id)+"/payments", nil)

	require.True(t, errors.Is(err, context.DeadlineExceeded), "%v", err)
	require.Eventually(
		t,
		func() bool {
			res, err := cfg.send(t.Context(), http.MethodPost, orderPath(id)+"/payments", nil)

			return err == nil && res.Status == http.StatusNoContent
		},
		5*time.Second,
		50*time.Millisecond,
	)
	current := getOrder(t, cfg, id)

	require.Equal(t, paid, current.Status)
	require.Len(t, current.Payments, 1)
	require.Equal(t, paymentSucceeded, current.Payment.Status)
	require.EqualValues(t, 9, stockCount(t, cfg, sku))
}

func TestConcurrentPaymentHasOnePublicResult(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		approvedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	results := concurrent(
		t,
		32,
		func(int) (response, error) {
			return cfg.send(t.Context(), http.MethodPost, orderPath(id)+"/payments", nil)
		},
	)
	successes := 0

	for _, res := range results {
		if res.Status == http.StatusNoContent {
			successes++
		} else {
			requireError(t, res, http.StatusConflict, 9)
		}
	}

	require.Positive(t, successes)
	current := getOrder(t, cfg, id)

	require.Equal(t, paid, current.Status)
	require.Len(t, current.Payments, 1)
	require.Len(t, current.History, 3)
	require.EqualValues(t, 9, stockCount(t, cfg, sku))
}

func TestConcurrentThirdDeclineReleasesOnce(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 100, 10)
	id := newOrder(
		t,
		cfg,
		declinedUser,
		orderItem{
			SKU:   sku,
			Count: 2,
		},
	)

	for range 2 {
		cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusConflict)
	}

	results := concurrent(
		t,
		12,
		func(int) (response, error) {
			return cfg.send(t.Context(), http.MethodPost, orderPath(id)+"/payments", nil)
		},
	)

	for _, res := range results {
		requireError(t, res, http.StatusConflict, 9)
	}

	current := getOrder(t, cfg, id)

	require.Equal(t, failed, current.Status)
	require.Len(t, current.Payments, 3)
	require.Len(t, current.History, 7)
	require.EqualValues(t, 10, stockCount(t, cfg, sku))
}

func TestConcurrentPaymentAndCancellation(t *testing.T) {
	cfg := setup(t)

	for range 5 {
		sku := newProduct(t, cfg, 100, 10)
		id := newOrder(
			t,
			cfg,
			approvedUser,
			orderItem{
				SKU:   sku,
				Count: 2,
			},
		)
		results := concurrent(
			t,
			2,
			func(i int) (response, error) {
				operation := "payments"

				if i == 1 {
					operation = "cancellations"
				}

				return cfg.send(t.Context(), http.MethodPost, orderPath(id)+"/"+operation, nil)
			},
		)
		successes := 0

		for _, res := range results {
			if res.Status == http.StatusNoContent {
				successes++
			} else {
				requireError(t, res, http.StatusConflict, 9)
			}
		}

		require.Equal(t, 1, successes)
		current := getOrder(t, cfg, id)

		if current.Status == paid {
			require.EqualValues(t, 8, stockCount(t, cfg, sku))
		} else {
			require.Equal(t, cancelled, current.Status)
			require.EqualValues(t, 10, stockCount(t, cfg, sku))
		}
	}
}

func TestRealAntifraudDeclinesHighAmount(t *testing.T) {
	cfg := setup(t)
	sku := newProduct(t, cfg, 1000000, 200)
	id := newOrder(
		t,
		cfg,
		uniqueID(),
		orderItem{
			SKU:   sku,
			Count: 100,
		},
	)

	for range 3 {
		cfg.request(t, http.MethodPost, orderPath(id)+"/payments", nil, http.StatusConflict)
		current := getOrder(t, cfg, id)

		require.NotNil(t, current.Payment)
		require.NotNil(t, current.Payment.Antifraud)
		require.GreaterOrEqual(t, current.Payment.Antifraud.RiskScore, 0.8)
		require.Equal(t, "antifraud_high_risk", current.Payment.Antifraud.DeclineReason)
	}

	require.Equal(t, failed, getOrder(t, cfg, id).Status)
	require.EqualValues(t, 200, stockCount(t, cfg, sku))
}
