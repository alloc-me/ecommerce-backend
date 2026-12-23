package app

import (
	"context"
	"net"
	"os/signal"
	"syscall"

	lomsgrpc "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/adapter/loms/grpc"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/config"
	cartctrl "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/cart"
	cartrepo "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/repository/postgres"
	cartuc "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/usecase/cart"
	cartv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	lomsv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stocksv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
)

func Run(logger *zap.Logger, cfg *config.Config) error {
	creds := grpc.WithTransportCredentials(insecure.NewCredentials())

	lomsConn, err := grpc.NewClient(cfg.Clients.LOMSGrpcAddr, creds)
	if err != nil {
		return err
	}
	defer lomsConn.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	repository, err := cartrepo.Open(ctx, cfg.PG)
	if err != nil {
		return err
	}
	defer repository.Close()

	lomsClient := lomsgrpc.New(
		productv1.NewProductServiceClient(lomsConn),
		stocksv1.NewStocksClient(lomsConn),
		lomsv1.NewLomsClient(lomsConn),
	)

	cartService := cartuc.NewPersistent(repository, lomsClient, lomsClient)

	cartController := cartctrl.New(cartService)

	return runGrpc(ctx, logger, cfg, cartController)
}

func runGrpc(ctx context.Context, logger *zap.Logger, cfg *config.Config, ctrl cartv1.CartServer) error {

	port := ":" + cfg.GRPC.Port
	lis, err := net.Listen("tcp", port)
	if err != nil {
		return err
	}

	s := grpc.NewServer()

	reflection.Register(s)
	cartv1.RegisterCartServer(s, ctrl)

	go func() {
		<-ctx.Done()
		s.GracefulStop()
	}()

	logger.Info("grpc server listening at port", zap.String("port", port))

	return s.Serve(lis)
}
