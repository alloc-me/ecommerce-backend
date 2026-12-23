package entity

import "slices"

type Checkout struct {
	RequestID string
	UserID    string
	Items     []Item
	OrderID   string
}

func (c Checkout) Clone() Checkout {
	c.Items = slices.Clone(c.Items)
	return c
}
