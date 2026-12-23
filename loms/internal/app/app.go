package app

import (
	"context"
	"net"
	"os/signal"
	"syscall"

	billinggrpc "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/adapter/billing/grpc"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/adapter/kafkapublisher"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller"
	orderctrl "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/order"
	productctrl "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/product"
	stocksctrl "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/stocks"
	repository "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/postgres"
	orderuc "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/usecase/order"
	productuc "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/usecase/product"
	stocksuc "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/usecase/stocks"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/delivery"
	billingv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/billing/api/billing/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

func Run(logger *zap.Logger, cfg *config.Config) error {
	creds := grpc.WithTransportCredentials(insecure.NewCredentials())

	billingConn, err := grpc.NewClient(cfg.Clients.BillingGRPCAddr, creds)
	if err != nil {
		return err
	}
	defer billingConn.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := repository.Open(ctx, cfg.PG)
	if err != nil {
		return err
	}
	defer db.Close()

	publisher := kafkapublisher.New(cfg.Kafka, cfg.Outbox.SendTimeout)
	defer publisher.Close()
	stopOutbox, err := delivery.Start(ctx, cfg.Outbox, db, func(ctx context.Context, event repository.OutboxEvent) error {
		return publisher.Publish(ctx, event.Event)
	}, func(err error) {
		logger.Warn("outbox worker", zap.Error(err))
	})
	if err != nil {
		return err
	}
	defer stopOutbox()

	productController := productctrl.New(productuc.New(db))
	stocksController := stocksctrl.New(stocksuc.New(db, db))
	orderService := orderuc.NewPersistent(db, db, db, billinggrpc.New(billingv1.NewBillingClient(billingConn)))

	orderController := orderctrl.New(orderService)

	ctrl := controller.Controllers{
		Product: productController,
		Stocks:  stocksController,
		Order:   orderController,
	}

	return runGrpc(ctx, logger, cfg, ctrl)
}

func runGrpc(ctx context.Context, logger *zap.Logger, cfg *config.Config, ctrl controller.Controllers) error {

	port := ":" + cfg.GRPC.Port
	lis, err := net.Listen("tcp", port)
	if err != nil {
		return err
	}

	s := grpc.NewServer()

	reflection.Register(s)
	ctrl.Register(s)

	go func() {
		<-ctx.Done()
		s.GracefulStop()
	}()

	logger.Info("grpc server listening at port", zap.String("port", port))

	return s.Serve(lis)
}
