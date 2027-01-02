package commerce

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"github.com/nico-barbas/kit/types"
)

type (
	MarketID         int64
	BrandID          int64
	CategoryID       int64
	ProductID        int64
	ProductImageID   int64
	ProductVariantID int64
	ImageID          int64
)

// NOTE(nico): do we care about the created_at and updated_at in those canonical types? Probably

type (
	Market struct {
		ID       MarketID `db:"id" json:"id"`
		Slug     string   `db:"slug" json:"slug"`
		Label    string   `db:"label" json:"label"`
		Currency Currency `db:"currency" json:"currency"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	Brand struct {
		ID          BrandID               `db:"id" json:"id"`
		Slug        string                `db:"slug" json:"slug"`
		Label       string                `db:"label" json:"label"`
		Description string                `db:"description" json:"description"`
		LogoURLID   types.Option[ImageID] `db:"logo_url_id" json:"logo_url_id"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	Category struct {
		ID               CategoryID               `db:"id" json:"id"`
		ParentID         types.Option[CategoryID] `db:"parent_id" json:"parent_id"`
		Slug             string                   `db:"slug" json:"slug"`
		Label            string                   `db:"label" json:"label"`
		RelativePosition int32                    `db:"relative_position" json:"relative_position"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	Product struct {
		ID          ProductID `db:"id" json:"id"`
		BrandID     BrandID   `db:"brand_id" json:"brand_id"`
		Slug        string    `db:"slug" json:"slug"`
		Label       string    `db:"label" json:"label"`
		Description string    `db:"description" json:"description"`

		PublishStatus ProductPublishStatus    `db:"publish_status" json:"publish_status"`
		PublishedAt   types.Option[time.Time] `db:"published_at" json:"published_at"`
		// This is the content package brought in but I need to clean the structure
		// HowToUse string `db:"how_to_use" json:"how_to_use"`
		// Panels   map[string]string

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	ProductCategory struct {
		CategoryID       CategoryID `db:"category_id" json:"category_id"`
		ProductID        ProductID  `db:"product_id" json:"product_id"`
		RelativePosition int32      `db:"relative_position" json:"relative_position"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	ProductRelation struct {
		ProductID        ProductID           `db:"product_id" json:"product_id"`
		RelatedProductID ProductID           `db:"related_product_id" json:"related_product_id"`
		Kind             ProductRelationKind `db:"kind" json:"kind"`
		RelativePosition int32               `db:"relative_position" json:"relative_position"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	ProductImage struct {
		ID               ProductImageID `db:"id" json:"id"`
		ProductID        ProductID      `db:"product_id" json:"product_id"`
		ImageID          ImageID        `db:"image_id" json:"image_id"`
		RelativePosition int32          `db:"relative_position" json:"relative_position"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	ProductVariant struct {
		ID               ProductVariantID `db:"id" json:"id"`
		ProductID        ProductID        `db:"product_id" json:"product_id"`
		RelativePosition int32            `db:"relative_position" json:"relative_position"`
		SKU              string           `db:"sku" json:"sku"`

		StockStatus   ProductStockStatus `db:"stock_status" json:"stock_status"`
		StockQuantity types.Option[int]  `db:"stock_quantity" json:"stock_quantity"`

		ImageURLID types.Option[ProductImageID] `db:"image_url_id" json:"image_url_id"`

		// TODO(nico): All the attribute crap I need to clean

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	ProductVariantPrice struct {
		ProductVariantID ProductVariantID `db:"product_variant_id" json:"product_variant_id"`
		MarketID         MarketID         `db:"market_id" json:"market_id"`

		Currency       Currency            `db:"currency" json:"currency"`
		PriceCents     int64               `db:"price_cents" json:"price_cents"`
		SalePriceCents types.Option[int64] `db:"sale_price_cents" json:"sale_price_cents"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	Image struct {
		ID    ImageID `db:"id" json:"id"`
		Label string  `db:"label" json:"label"`
		URL   string  `db:"url" json:"url"`

		UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
	}

	ProductRelationKind  uint32
	ProductStockStatus   uint32
	ProductPublishStatus uint32
)

const (
	ProductStockStatusInvalid ProductStockStatus = iota
	ProductStockStatusInStock
	ProductStockStatusOutOfStock
	ProductStockStatusBackorder
	ProductStockStatus_MAX
)

var productStockStatusStringLookup = [ProductStockStatus_MAX]string{
	ProductStockStatusInvalid:    "invalid",
	ProductStockStatusInStock:    "in_stock",
	ProductStockStatusOutOfStock: "out_of_stock",
	ProductStockStatusBackorder:  "backorder",
}

var ErrInvalidProductStockStatus = errors.New("invalid product stock status")

func (s ProductStockStatus) String() string {
	if s == ProductStockStatusInvalid || s >= ProductStockStatus_MAX {
		s = ProductStockStatusInvalid
	}

	return productStockStatusStringLookup[s]
}

func (s ProductStockStatus) MarshalText() ([]byte, error) {
	if s == ProductStockStatusInvalid || s >= ProductStockStatus_MAX {
		return nil, ErrInvalidProductStockStatus
	}

	return []byte(s.String()), nil
}

func (s *ProductStockStatus) UnmarshalText(text []byte) error {
	v := string(text)
	var out ProductStockStatus
	for status, l := range productStockStatusStringLookup {
		if v == l {
			out = ProductStockStatus(status)
			break
		}
	}

	if out == ProductStockStatusInvalid || out >= ProductStockStatus_MAX {
		return fmt.Errorf("%w: %s", ErrInvalidProductStockStatus, v)
	}

	*s = out
	return nil
}

func (s *ProductStockStatus) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return s.UnmarshalText([]byte(v))
	case []byte:
		return s.UnmarshalText(v)
	default:
		return fmt.Errorf("%w: cannot scan %T", ErrInvalidProductStockStatus, src)
	}
}

func (s ProductStockStatus) Value() (driver.Value, error) {
	b, err := s.MarshalText()
	return string(b), err
}

const (
	ProductRelationKindInvalid ProductRelationKind = iota
	ProductRelationKindComplement
	ProductRelationKindUpgrade
	ProductRelationKindAlternative
	ProductRelationKindRefill
	ProductRelationKind_MAX
)

var productRelationKindStringLookup = [ProductRelationKind_MAX]string{
	ProductRelationKindInvalid:     "invalid",
	ProductRelationKindComplement:  "complement",
	ProductRelationKindUpgrade:     "upgrade",
	ProductRelationKindAlternative: "alternative",
	ProductRelationKindRefill:      "refill",
}

var ErrInvalidProductRelationKind = errors.New("invalid product relation")

func (r ProductRelationKind) String() string {
	if r == ProductRelationKindInvalid || r >= ProductRelationKind_MAX {
		r = ProductRelationKindInvalid
	}

	return productRelationKindStringLookup[r]
}

func (r ProductRelationKind) MarshalText() ([]byte, error) {
	if r == ProductRelationKindInvalid || r >= ProductRelationKind_MAX {
		return nil, ErrInvalidProductRelationKind
	}

	return []byte(r.String()), nil
}

func (r *ProductRelationKind) UnmarshalText(text []byte) error {
	v := string(text)
	var out ProductRelationKind
	for kind, l := range productRelationKindStringLookup {
		if v == l {
			out = ProductRelationKind(kind)
			break
		}
	}

	if out == ProductRelationKindInvalid || out >= ProductRelationKind_MAX {
		return fmt.Errorf("%w: %s", ErrInvalidProductRelationKind, v)
	}

	*r = out
	return nil
}

func (r *ProductRelationKind) Scan(src any) error {
	switch v := src.(type) {
	case string:
		return r.UnmarshalText([]byte(v))
	case []byte:
		return r.UnmarshalText(v)
	default:
		return fmt.Errorf("%w: cannot scan %T", ErrInvalidProductRelationKind, src)
	}
}

func (r ProductRelationKind) Value() (driver.Value, error) {
	b, err := r.MarshalText()
	return string(b), err
}

const (
	ProductPublishStatusInvalid ProductPublishStatus = iota
	ProductPublishStatusDraft
	ProductPublishStatusUnpublished
	ProductPublishStatusPublished
	ProductPublishStatus_MAX
)
