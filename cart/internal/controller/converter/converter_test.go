package converter

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/entity"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{{entity.ErrInvalid, codes.InvalidArgument}, {entity.ErrUnavailable, codes.Unavailable}, {entity.ErrDependency, codes.Internal}, {errors.New("unknown"), codes.Internal}, {context.Canceled, codes.Canceled}, {context.DeadlineExceeded, codes.DeadlineExceeded}, {entity.ErrMissing, codes.NotFound}, {entity.ErrConflict, codes.AlreadyExists}, {entity.ErrState, codes.FailedPrecondition}, {entity.ErrStock, codes.FailedPrecondition}} {
		t.Run(tc.code.String()+tc.err.Error(), func(t *testing.T) {
			if got := status.Code(Error(fmt.Errorf("wrapped: %w", tc.err))); got != tc.code {
				t.Fatalf("code = %v, want %v", got, tc.code)
			}
		})
	}
}
