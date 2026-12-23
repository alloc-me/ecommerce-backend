package controller

import (
	lomsv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stocksv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"google.golang.org/grpc"
)

type Controllers struct {
	Product productv1.ProductServiceServer
	Stocks  stocksv1.StocksServer
	Order   lomsv1.LomsServer
}

func (c Controllers) Register(s grpc.ServiceRegistrar) {
	productv1.RegisterProductServiceServer(s, c.Product)
	stocksv1.RegisterStocksServer(s, c.Stocks)
	lomsv1.RegisterLomsServer(s, c.Order)
}
