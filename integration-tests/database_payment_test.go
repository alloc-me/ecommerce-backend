package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestDatabaseSlowPaymentPublishesPendingStateBeforeRPC(t *testing.T) {
	d := setupDatabase(t)
	sku := newProduct(t, d.first, 100, 10)
	id := newOrder(
		t,
		d.first,
		delayedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)

	defer cancel()

	type result struct {
		response response
		err      error
	}

	done := make(chan result, 1)

	go func() {
		res, err := d.first.send(ctx, http.MethodPost, orderPath(id)+"/payments", nil)

		done <- result{
			res,
			err,
		}
	}()

	var externalID string

	require.Eventually(
		t,
		func() bool {
			current, err := databaseReadOrder(t.Context(), d.second, id)

			if err != nil {
				return false
			}

			if current != nil && current.Status == paymentPending && current.Payment != nil {
				externalID = current.Payment.ExternalID

				return true
			}

			return false
		},
		800*time.Millisecond,
		10*time.Millisecond,
	)
	requireID(t, externalID)

	databaseFastRequest(
		t,
		d.second,
		http.MethodPost,
		orderPath(id)+"/cancellations",
		nil,
		http.StatusConflict,
	)
	completed := <-done

	require.NoError(t, completed.err)
	require.Equal(t, http.StatusNoContent, completed.response.Status, string(completed.response.Body))

	current := getOrder(t, d.second, id)

	require.Equal(t, paid, current.Status)
	require.Len(t, current.Payments, 1)
	require.Equal(t, externalID, current.Payment.ExternalID)
	require.EqualValues(t, 9, stockCount(t, d.second, sku))
}
