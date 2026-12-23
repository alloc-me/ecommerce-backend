package tests

import "time"

type product struct {
	SKU    string `json:"sku"`
	Name   string `json:"name"`
	Price  uint64 `json:"price"`
	Active bool   `json:"active"`
}

type productPage struct {
	Products     []product `json:"products"`
	NextAfterSKU string    `json:"next_after_sku"`
}

type stock struct {
	Count uint64 `json:"count,string"`
}
type orderItem struct {
	SKU   string `json:"sku"`
	Count int    `json:"count"`
}
type item struct {
	SKU   string `json:"sku"`
	Count int    `json:"count"`
	Name  string `json:"name"`
	Price uint64 `json:"price"`
}
type basket struct {
	Items      []item `json:"items"`
	TotalPrice uint64 `json:"total_price"`
}
type createOrder struct {
	UserID    string      `json:"user_id"`
	RequestID string      `json:"request_id"`
	Items     []orderItem `json:"items"`
}
type orderCreated struct {
	OrderID string `json:"order_id"`
}
type orderResponse struct {
	Order *order `json:"order"`
}
type orderPage struct {
	Orders           []order `json:"orders"`
	NextAfterOrderID string  `json:"next_after_order_id"`
}
type order struct {
	OrderID          string       `json:"order_id"`
	UserID           string       `json:"user_id"`
	Status           string       `json:"status"`
	Items            []item       `json:"items"`
	TotalAmountMinor uint64       `json:"total_amount_minor,string"`
	Currency         string       `json:"currency"`
	Payment          *payment     `json:"payment"`
	Payments         []payment    `json:"payments"`
	History          []transition `json:"history"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}
type payment struct {
	PaymentID   string     `json:"payment_id"`
	ExternalID  string     `json:"external_id"`
	AmountMinor uint64     `json:"amount_minor,string"`
	Currency    string     `json:"currency"`
	Status      string     `json:"status"`
	Antifraud   *antifraud `json:"antifraud"`
}
type antifraud struct {
	RiskScore     float64 `json:"risk_score"`
	ModelVersion  string  `json:"model_version"`
	DeclineReason string  `json:"decline_reason"`
}
type transition struct {
	Status     string    `json:"status"`
	OccurredAt time.Time `json:"occurred_at"`
}
type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

const (
	awaitingPayment   = "ORDER_STATUS_AWAITING_PAYMENT"
	paymentPending    = "ORDER_STATUS_PAYMENT_PENDING"
	paid              = "ORDER_STATUS_PAID"
	cancelled         = "ORDER_STATUS_CANCELLED"
	failed            = "ORDER_STATUS_FAILED"
	paymentSucceeded  = "PAYMENT_STATUS_SUCCEEDED"
	paymentDeclined   = "PAYMENT_STATUS_DECLINED"
	paymentInProgress = "PAYMENT_STATUS_PENDING"
)
