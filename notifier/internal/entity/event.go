package entity

import "errors"

var (
	ErrInvalid = errors.New("invalid notification")

	ErrConflict = errors.New("notification event conflicts with existing payload")
)

type OrderStatusChanged struct {
	OrderID     string
	UserID      string
	Status      string
	OperationID string
	Sequence    int64
}
