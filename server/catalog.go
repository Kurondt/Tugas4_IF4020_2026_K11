package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

type Product struct {
	ID    string  `json:"id"`
	NumID int     `json:"num_id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

type Discount struct {
	Code     string  `json:"code"`
	NumID    int     `json:"num_id"`
	Rate     float64 `json:"rate"`
	FixedCut float64 `json:"fixed_cut"`
}

type Catalog struct {
	Products    []Product  `json:"products"`
	Discounts   []Discount `json:"discounts"`
	productMap  map[string]Product
	discountMap map[string]Discount
	rawJSON     []byte
}

func LoadCatalog(path string) (*Catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read catalog: %w", err)
	}
	var cat Catalog
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("parse catalog: %w", err)
	}
	if len(cat.Products) == 0 {
		return nil, errors.New("catalog has no products")
	}
	if cat.Discounts == nil {
		cat.Discounts = []Discount{}
	}
	cat.productMap = make(map[string]Product, len(cat.Products))
	productNumIDs := make(map[int]struct{}, len(cat.Products))
	for _, p := range cat.Products {
		if p.ID == "" || p.Name == "" || p.Price < 0 || p.NumID < 0 {
			return nil, fmt.Errorf("invalid product entry: %q", p.ID)
		}
		if _, dup := cat.productMap[p.ID]; dup {
			return nil, fmt.Errorf("duplicate product id: %q", p.ID)
		}
		if _, dup := productNumIDs[p.NumID]; dup {
			return nil, fmt.Errorf("duplicate product num_id: %d", p.NumID)
		}
		productNumIDs[p.NumID] = struct{}{}
		cat.productMap[p.ID] = p
	}
	cat.discountMap = make(map[string]Discount, len(cat.Discounts))
	discountNumIDs := make(map[int]struct{}, len(cat.Discounts))
	for _, d := range cat.Discounts {
		if d.Code == "" || d.Rate < 0 || d.Rate > 1 || d.FixedCut < 0 || d.NumID < 0 {
			return nil, fmt.Errorf("invalid discount entry: %q", d.Code)
		}
		if _, dup := cat.discountMap[d.Code]; dup {
			return nil, fmt.Errorf("duplicate discount code: %q", d.Code)
		}
		if _, dup := discountNumIDs[d.NumID]; dup {
			return nil, fmt.Errorf("duplicate discount num_id: %d", d.NumID)
		}
		discountNumIDs[d.NumID] = struct{}{}
		cat.discountMap[d.Code] = d
	}
	raw, err := json.Marshal(cat)
	if err != nil {
		return nil, fmt.Errorf("marshal catalog: %w", err)
	}
	cat.rawJSON = raw
	return &cat, nil
}

func (c *Catalog) FindProduct(id string) (Product, bool) {
	p, ok := c.productMap[id]
	return p, ok
}

func (c *Catalog) FindDiscount(code string) (Discount, bool) {
	if strings.TrimSpace(code) == "" || code == "NONE" {
		if d, ok := c.discountMap["NONE"]; ok {
			return d, true
		}
		return Discount{Code: "NONE", NumID: 0, Rate: 0, FixedCut: 0}, true
	}
	d, ok := c.discountMap[code]
	return d, ok
}

func (c *Catalog) RawJSON() []byte {
	return c.rawJSON
}
