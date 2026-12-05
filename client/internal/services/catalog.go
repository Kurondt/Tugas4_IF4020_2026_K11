package services

import (
	"context"
	"math"

	"tugas4-ckks-store/client/internal/remote"
)

func (c *Service) Catalog(ctx context.Context) (remote.Catalog, *Problem) {
	catalog, problem := c.upstream.Catalog(ctx)
	return catalog, fromRemote(problem)
}

func positive(value float64) bool {
	return value > 0 && !math.IsInf(value, 0)
}

func resolve(catalog remote.Catalog, line OrderLine) (remote.Product, remote.Discount, bool) {
	for _, item := range catalog.Products {
		if item.ID != line.ProductID {
			continue
		}
		for _, rule := range catalog.Discounts {
			if rule.Code == line.DiscountCode {
				return item, rule, true
			}
		}
		break
	}
	return remote.Product{}, remote.Discount{}, false
}
