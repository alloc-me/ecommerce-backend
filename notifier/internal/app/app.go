package app

import (
	"context"
	"net"

	"os/signal"
	"syscall"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/adapter/kafkaconsumer"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/config"
	notificationctrl "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/controller/notification"
	repository "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/repository/postgres"
	notificationuc "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/usecase/notification"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/delivery"
	notifierv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func Run(logger *zap.Logger, cfg *config.Config) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := repository.Open(ctx, cfg.PG)
	if err != nil {
		return err
	}
	defer db.Close()

	stopInbox, err := delivery.Start(ctx, cfg.Inbox, db, func(_ context.Context, job repository.InboxEvent) error {
		event := job.Event
		logger.Info("order status changed",
			zap.String("event_id", event.OperationID),
			zap.String("order_id", event.OrderID),
			zap.String("user_id", event.UserID),
			zap.String("status", event.Status),
			zap.Int64("sequence", event.Sequence),
		)
		return nil
	}, func(err error) {
		logger.Warn("inbox worker", zap.Error(err))
	})
	if err != nil {
		return err
	}
	defer stopInbox()

	notificationService := notificationuc.New(db)
	consumer, err := kafkaconsumer.New(cfg.Kafka, cfg.KafkaGroup, notificationService, logger)
	if err != nil {
		return err
	}
	defer consumer.Close()

	consumerCtx, stopConsumer := context.WithCancel(ctx)
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		consumer.Run(consumerCtx)
	}()
	defer func() {
		stopConsumer()
		<-consumerDone
	}()

	notificationController := notificationctrl.New(notificationService)

	return runGrpc(ctx, logger, cfg, notificationController)
}

func runGrpc(ctx context.Context, logger *zap.Logger, cfg *config.Config, ctrl notifierv1.NotifierServer) error {

	port := ":" + cfg.GRPC.Port
	lis, err := net.Listen("tcp", port)
	if err != nil {
		return err
	}

	s := grpc.NewServer()

	reflection.Register(s)
	notifierv1.RegisterNotifierServer(s, ctrl)

	go func() {
		<-ctx.Done()
		s.GracefulStop()
	}()

	logger.Info("grpc server listening at port", zap.String("port", port))

	return s.Serve(lis)
}
