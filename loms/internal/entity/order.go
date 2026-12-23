package entity

import (
	"errors"
	"slices"
	"time"
)

var (
	ErrMissing      = errors.New("not found")
	ErrInvalid      = errors.New("invalid input")
	ErrConflict     = errors.New("idempotency conflict")
	ErrDuplicateSKU = errors.New("SKU already exists")
	ErrState        = errors.New("operation not allowed")
	ErrStock        = errors.New("insufficient stock")
	ErrDeclined     = errors.New("payment declined")
	ErrUnavailable  = errors.New("dependency unavailable")
	ErrDependency   = errors.New("dependency failed")
)

const (
	Currency       = "RUB"
	MaxAmountMinor = 4_294_967_295
)

type OrderStatus string

const (
	OrderStatusAwaitingPayment OrderStatus = "awaiting_payment"
	OrderStatusPaymentPending  OrderStatus = "payment_pending"
	OrderStatusPaid            OrderStatus = "paid"
	OrderStatusCancelled       OrderStatus = "cancelled"
	OrderStatusFailed          OrderStatus = "failed"
)

type PaymentStatus string

const (
	PaymentStatusPending   PaymentStatus = "pending"
	PaymentStatusSucceeded PaymentStatus = "succeeded"
	PaymentStatusDeclined  PaymentStatus = "declined"
)

type Item struct {
	Sku   string
	Count int
}

type OrderItem struct {
	Item
	Name  string
	Price int
}

type Antifraud struct {
	RiskScore     float64
	ModelVersion  string
	DeclineReason string
}

type Payment struct {
	PaymentID   string
	ExternalID  string
	AmountMinor int64
	Currency    string
	Status      PaymentStatus
	Antifraud   *Antifraud
}

type Transition struct {
	Status      OrderStatus
	OccurredAt  time.Time
	OperationID string
}

type Order struct {
	ID               string
	UserID           string
	RequestID        string
	Status           OrderStatus
	Items            []OrderItem
	TotalAmountMinor int64
	Currency         string
	Payments         []Payment
	History          []Transition
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Version          int
}

func (o Order) Clone() Order {
	o.Items = slices.Clone(o.Items)
	o.History = slices.Clone(o.History)
	o.Payments = slices.Clone(o.Payments)

	for i := range o.Payments {
		if o.Payments[i].Antifraud != nil {
			antifraud := *o.Payments[i].Antifraud
			o.Payments[i].Antifraud = &antifraud
		}
	}

	return o
}

func (o *Order) SetStatus(transition Transition) {
	o.Status = transition.Status
	o.UpdatedAt = transition.OccurredAt
	o.History = append(o.History, transition)
}

type CreateOrderCommand struct {
	UserID    string
	RequestID string
	Items     []Item
}

type ListOrdersResult struct {
	Orders           []Order
	NextAfterOrderID string
}
