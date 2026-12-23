package entity

import "errors"

var (
	ErrMissing         = errors.New("not found")
	ErrInvalid         = errors.New("invalid input")
	ErrConflict        = errors.New("idempotency conflict")
	ErrState           = errors.New("operation not allowed")
	ErrStock           = errors.New("insufficient stock")
	ErrUnavailable     = errors.New("dependency unavailable")
	ErrDependency      = errors.New("dependency failed")
	ErrUnauthenticated = errors.New("authentication required")
	ErrForbidden       = errors.New("operation forbidden")
)

const MaxItemCount = 1000

type Item struct {
	Sku   string
	Count int
}

type CartItem struct {
	Item
	Name  string
	Price int
}

type Cart struct {
	Items      []CartItem
	TotalPrice int64
}
