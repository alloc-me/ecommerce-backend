package stocks

import (
	"context"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/converter"
	stocksv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

type stocksService interface {
	GetStock(ctx context.Context, sku string) (int, error)

	SetStock(ctx context.Context, sku string, count int) error

	ReceiveStock(ctx context.Context, sku string, count int, operationID string) error
}

type controller struct {
	service stocksService
}

var _ stocksv1.StocksServer = (*controller)(nil)

func New(service stocksService) *controller {
	return &controller{
		service: service,
	}
}

func (c *controller) GetStock(ctx context.Context, request *stocksv1.GetStockRequest) (*stocksv1.GetStockResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	count, err := c.service.GetStock(ctx, request.GetSku())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &stocksv1.GetStockResponse{
		Count: uint64(count),
	}, nil
}

func (c *controller) SetStock(ctx context.Context, request *stocksv1.SetStockRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.SetStock(ctx, request.GetSku(), int(request.GetCount()))
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}

func (c *controller) ReceiveStock(ctx context.Context, request *stocksv1.ReceiveStockRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	err := c.service.ReceiveStock(ctx, request.GetSku(), int(request.GetCount()), request.GetOperationId())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}
