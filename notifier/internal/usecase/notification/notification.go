package notification

import (
	"context"
	"strings"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

type inbox interface {
	Accept(context.Context, entity.OrderStatusChanged) error
}

type service struct {
	inbox inbox
}

func New(inbox inbox) *service {
	return &service{inbox: inbox}
}

func (s *service) SendOrderStatusChanged(ctx context.Context, event entity.OrderStatusChanged) error {
	event.OrderID = strings.ToLower(event.OrderID)
	event.UserID = strings.ToLower(event.UserID)
	event.OperationID = strings.ToLower(event.OperationID)
	return s.inbox.Accept(ctx, event)
}
