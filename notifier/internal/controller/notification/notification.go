package notification

import (
	"context"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/controller/converter"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	notifierv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

type notificationService interface {
	SendOrderStatusChanged(ctx context.Context, event entity.OrderStatusChanged) error
}

type controller struct {
	service notificationService
}

var _ notifierv1.NotifierServer = (*controller)(nil)

func New(service notificationService) *controller {
	return &controller{service: service}
}

func (c *controller) SendOrderStatusChangedNotification(ctx context.Context, request *notifierv1.OrderStatusChangedNotificationRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.SendOrderStatusChanged(ctx, entity.OrderStatusChanged{
		OrderID:     request.GetOrderId(),
		UserID:      request.GetUserId(),
		Status:      request.GetStatus(),
		OperationID: request.GetOperationId(),
		Sequence:    request.GetSequence(),
	})
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}
