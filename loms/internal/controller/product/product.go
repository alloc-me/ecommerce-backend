package product

import (
	"context"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/converter"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
	productv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	"google.golang.org/protobuf/types/known/emptypb"
)

type productService interface {
	CreateProduct(ctx context.Context, command entity.CreateProductCommand) (entity.Product, error)

	GetProduct(ctx context.Context, sku string) (entity.Product, error)

	UpdateProduct(ctx context.Context, command entity.UpdateProductCommand) (entity.Product, error)

	ListProducts(ctx context.Context, afterSku string, limit int) (entity.ListProductsResult, error)
}

type controller struct {
	service productService
}

var _ productv1.ProductServiceServer = (*controller)(nil)

func New(service productService) *controller {
	return &controller{
		service: service,
	}
}

func (c *controller) CreateProduct(ctx context.Context, request *productv1.CreateProductRequest) (*productv1.CreateProductResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	product, err := c.service.CreateProduct(ctx, entity.CreateProductCommand{
		Sku:   request.GetSku(),
		Name:  request.GetName(),
		Price: int(request.GetPrice()),
	})
	if err != nil {
		return nil, converter.Error(err)
	}

	return &productv1.CreateProductResponse{
		Sku: product.Sku,
	}, nil
}

func (c *controller) GetProduct(ctx context.Context, request *productv1.GetProductRequest) (*productv1.GetProductResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	product, err := c.service.GetProduct(ctx, request.GetSku())
	if err != nil {
		return nil, converter.Error(err)
	}

	return &productv1.GetProductResponse{
		Sku:    product.Sku,
		Name:   product.Name,
		Price:  uint32(product.Price),
		Active: product.Active,
	}, nil
}

func (c *controller) ListProducts(ctx context.Context, request *productv1.ListProductsRequest) (*productv1.ListProductsResponse, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	result, err := c.service.ListProducts(ctx, request.GetAfterSku(), int(request.GetLimit()))
	if err != nil {
		return nil, converter.Error(err)
	}

	products := make([]*productv1.Product, 0, len(result.Products))

	for _, product := range result.Products {
		products = append(products, &productv1.Product{
			Sku:    product.Sku,
			Name:   product.Name,
			Price:  uint32(product.Price),
			Active: product.Active,
		})
	}

	return &productv1.ListProductsResponse{
		Products:     products,
		NextAfterSku: result.NextAfterSku,
	}, nil
}

func (c *controller) UpdateProduct(ctx context.Context, request *productv1.UpdateProductRequest) (*emptypb.Empty, error) {
	if err := converter.Validate(request); err != nil {
		return nil, err
	}

	_, err := c.service.UpdateProduct(ctx, entity.UpdateProductCommand{
		Sku:    request.GetSku(),
		Name:   request.GetName(),
		Price:  int(request.GetPrice()),
		Active: request.GetActive(),
	})

	if err != nil {
		return nil, converter.Error(err)
	}

	return &emptypb.Empty{}, nil
}
