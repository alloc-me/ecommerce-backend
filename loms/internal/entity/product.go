package entity

type Product struct {
	Sku    string
	Name   string
	Price  int
	Active bool
}

type CreateProductCommand struct {
	Sku   string
	Name  string
	Price int
}

type UpdateProductCommand struct {
	Sku    string
	Name   string
	Price  int
	Active bool
}

type ListProductsResult struct {
	Products     []Product
	NextAfterSku string
}
