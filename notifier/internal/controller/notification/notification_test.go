package notification

import (
	"context"
	"testing"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	v1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const id = "01900000-0000-7000-8000-000000000001"

type serviceStub struct {
	calls int
	err   error
	event entity.OrderStatusChanged
}

func (s *serviceStub) SendOrderStatusChanged(_ context.Context, e entity.OrderStatusChanged) error {
	s.calls++
	s.event = e
	return s.err
}
func TestNotificationController(t *testing.T) {
	for _, mode := range []string{"success", "failure", "invalid"} {
		t.Run(mode, func(t *testing.T) {
			s := &serviceStub{}
			c := New(s)
			user := id
			want := codes.OK
			if mode == "failure" {
				s.err = entity.ErrConflict
				want = codes.AlreadyExists
			}
			if mode == "invalid" {
				user = "invalid"
				want = codes.InvalidArgument
			}
			_, err := c.SendOrderStatusChangedNotification(t.Context(), &v1.OrderStatusChangedNotificationRequest{UserId: user, OrderId: id, OperationId: id, Status: "paid", Sequence: 1})
			if status.Code(err) != want {
				t.Fatal(err)
			}
			if mode == "invalid" {
				if s.calls != 0 {
					t.Fatal("invalid request reached service")
				}
			} else if s.calls != 1 || s.event != (entity.OrderStatusChanged{UserID: id, OrderID: id, OperationID: id, Status: "paid", Sequence: 1}) {
				t.Fatalf("service = %+v", s)
			}
		})
	}
}
