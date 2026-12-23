package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/igoroutine-courses/microservices.ecommerce.gateway/internal/httpapi"
	cartv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	lomsv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stocksv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	notifierv1 "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

type backend struct {
	cart     cartv1.CartClient
	product  productv1.ProductServiceClient
	stocks   stocksv1.StocksClient
	notifier notifierv1.NotifierClient
	loms     lomsv1.LomsClient
}

const invalidRequest = "invalid request"

var marshalOptions = protojson.MarshalOptions{
	EmitUnpopulated: true,
	UseProtoNames:   true,
}

type Backend interface {
	Call(context.Context, string, json.RawMessage) (json.RawMessage, error)
}

var _ Backend = (*backend)(nil)

func New(cartAddress, lomsAddress, notifierAddress string) (*backend, func(), error) {
	creds := grpc.WithTransportCredentials(insecure.NewCredentials())

	cartConn, err := grpc.NewClient(cartAddress, creds)
	if err != nil {
		return nil, func() {}, err
	}

	lomsConn, err := grpc.NewClient(lomsAddress, creds)
	if err != nil {
		_ = cartConn.Close()
		return nil, func() {}, err
	}

	notifierConn, err := grpc.NewClient(notifierAddress, creds)
	if err != nil {
		_ = cartConn.Close()
		_ = lomsConn.Close()
		return nil, func() {}, err
	}

	closeConns := func() {
		_ = cartConn.Close()
		_ = lomsConn.Close()
		_ = notifierConn.Close()
	}

	return &backend{
		cart:     cartv1.NewCartClient(cartConn),
		product:  productv1.NewProductServiceClient(lomsConn),
		stocks:   stocksv1.NewStocksClient(lomsConn),
		notifier: notifierv1.NewNotifierClient(notifierConn),
		loms:     lomsv1.NewLomsClient(lomsConn),
	}, closeConns, nil
}

func unary[Req proto.Message, Resp proto.Message](
	ctx context.Context,
	raw json.RawMessage,
	msg Req,
	handler func(context.Context, Req, ...grpc.CallOption) (Resp, error),
) (json.RawMessage, error) {
	err := protojson.Unmarshal(raw, msg)
	if err != nil {
		return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
	}

	resp, err := handler(ctx, msg)
	if err != nil {
		return nil, grpcError(err)
	}

	return marshalOptions.Marshal(resp)
}

func (b *backend) createOrder(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(raw, &input); err != nil || input == nil {
		return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
	}

	if rawItems, ok := input["items"]; ok {
		var items []map[string]json.RawMessage
		if err := json.Unmarshal(rawItems, &items); err != nil {
			return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
		}
		for _, item := range items {
			delete(item, "name")
			delete(item, "price")
		}
		var err error
		input["items"], err = json.Marshal(items)
		if err != nil {
			return nil, err
		}
	}

	request, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}

	return unary(ctx, request, &lomsv1.CreateOrderRequest{}, b.loms.CreateOrder)
}

func (b *backend) sendNotification(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	var input map[string]json.RawMessage
	if err := json.Unmarshal(raw, &input); err != nil || input == nil {
		return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
	}
	var sequence int64
	if err := json.Unmarshal(input["sequence"], &sequence); err != nil || sequence <= 0 {
		return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
	}

	eventID, ok := input["event_id"]
	if !ok || input["operation_id"] != nil || input["operationId"] != nil {
		return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
	}
	delete(input, "event_id")
	input["operation_id"] = eventID

	request, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	return unary(ctx, request, &notifierv1.OrderStatusChangedNotificationRequest{}, b.notifier.SendOrderStatusChangedNotification)
}

func (b *backend) listCart(ctx context.Context, raw json.RawMessage) (json.RawMessage, error) {
	request := &cartv1.ListCartRequest{}
	err := protojson.Unmarshal(raw, request)
	if err != nil {
		return nil, &httpapi.Error{Code: httpapi.InvalidArgument, Message: invalidRequest}
	}

	stream, err := b.cart.ListCart(ctx, request)
	if err != nil {
		return nil, grpcError(err)
	}

	var result []byte
	for {
		var response *cartv1.ListCartResponse
		response, err = stream.Recv()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return nil, grpcError(err)
		}

		var frame []byte
		frame, err = marshalOptions.Marshal(response)
		if err != nil {
			return nil, err
		}

		result = append(result, `{"result":`...)
		result = append(result, frame...)
		result = append(result, "}\n"...)
	}
}

func grpcError(err error) error {
	st, ok := status.FromError(err)
	if !ok {
		return err
	}

	return &httpapi.Error{Code: int(st.Code()), Message: st.Message()}
}

func (b *backend) Call(ctx context.Context, path string, raw json.RawMessage) (json.RawMessage, error) {
	switch path {
	case "/v1/cart/list":
		return b.listCart(ctx, raw)
	case "/v1/cart/clear":
		return unary(ctx, raw, &cartv1.ClearCartRequest{}, b.cart.ClearCart)
	case "/v1/cart/item/add":
		return unary(ctx, raw, &cartv1.AddItemRequest{}, b.cart.AddItem)
	case "/v1/cart/item/set":
		return unary(ctx, raw, &cartv1.SetItemQuantityRequest{}, b.cart.SetItemQuantity)
	case "/v1/cart/item/delete":
		return unary(ctx, raw, &cartv1.DeleteItemRequest{}, b.cart.DeleteItem)
	case "/v1/cart/checkout":
		return unary(ctx, raw, &cartv1.CheckoutCartRequest{}, b.cart.CheckoutCart)
	case "/v1/product/create":
		return unary(ctx, raw, &productv1.CreateProductRequest{}, b.product.CreateProduct)
	case "/v1/product/list":
		return unary(ctx, raw, &productv1.ListProductsRequest{}, b.product.ListProducts)
	case "/v1/product/info":
		return unary(ctx, raw, &productv1.GetProductRequest{}, b.product.GetProduct)
	case "/v1/product/update":
		return unary(ctx, raw, &productv1.UpdateProductRequest{}, b.product.UpdateProduct)
	case "/v1/stock/info":
		return unary(ctx, raw, &stocksv1.GetStockRequest{}, b.stocks.GetStock)
	case "/v1/stock/set":
		return unary(ctx, raw, &stocksv1.SetStockRequest{}, b.stocks.SetStock)
	case "/v1/stock/receive":
		return unary(ctx, raw, &stocksv1.ReceiveStockRequest{}, b.stocks.ReceiveStock)
	case "/v1/notifications/send":
		return b.sendNotification(ctx, raw)
	case "/v1/order/create":
		return b.createOrder(ctx, raw)
	case "/v1/order/list":
		return unary(ctx, raw, &lomsv1.ListOrdersRequest{}, b.loms.ListOrders)
	case "/v1/order/info":
		return unary(ctx, raw, &lomsv1.GetOrderRequest{}, b.loms.GetOrder)
	case "/v1/order/pay":
		return unary(ctx, raw, &lomsv1.PayOrderRequest{}, b.loms.PayOrder)
	case "/v1/order/cancel":
		return unary(ctx, raw, &lomsv1.CancelOrderRequest{}, b.loms.CancelOrder)
	default:
		return nil, &httpapi.Error{Code: httpapi.Unimplemented, Message: "not implemented"}
	}
}
