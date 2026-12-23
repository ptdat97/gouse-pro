package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
)

// MaxImportRows là số dòng tối đa một lần nhập.
//
// Lưu sản phẩm ghi lại toàn bộ biến thể trong một giao dịch, nên lô phải có trần.
const MaxImportRows = 200

var (
	ErrImportEmpty  = errors.New("product: tệp nhập không có dòng nào")
	ErrImportTooBig = errors.New("product: tệp nhập quá nhiều dòng")

	ErrImportNoAttributes    = errors.New("product: dòng thiếu cả màu lẫn size")
	ErrImportRepeatedVariant = errors.New("product: tổ hợp màu và size lặp trong tệp")
	ErrImportRepeatedCode    = errors.New("product: mã SKU lặp trong tệp")
)

// ImportRow là một dòng: một tổ hợp màu + size kèm đúng một SKU.
type ImportRow struct {
	Color    string
	Size     string
	ColorHex string
	SKU      NewSKUInput
}

// RowError là một lỗi ở một dòng. Row đếm từ 0.
type RowError struct {
	Row   int
	Field string
	Err   error
}

// ImportError gom MỌI lỗi của tệp: báo từng lỗi một thì tệp hai mươi lỗi là hai
// mươi lần tải lên.
type ImportError struct{ Rows []RowError }

func (e *ImportError) Error() string {
	return fmt.Sprintf("product: %d lỗi trong tệp nhập", len(e.Rows))
}

// ImportVariants thêm nhiều biến thể vào MỘT sản phẩm của nhà bán.
//
// Tất cả hoặc không gì: nhập được nửa tệp thì nhà bán phải tự tìm xem dòng nào đã
// vào, và tải lại cả tệp thì trùng mã.
func (s *Service) ImportVariants(
	ctx context.Context, sellerID, productID ids.ID, rows []ImportRow,
) (*domain.Product, error) {
	switch {
	case len(rows) == 0:
		return nil, ErrImportEmpty
	case len(rows) > MaxImportRows:
		return nil, ErrImportTooBig
	}

	return s.changeOwned(ctx, sellerID, productID, func(p *domain.Product) error {
		if !p.IsEditable() {
			return domain.ErrInvalidStatus
		}
		variants, err := s.buildImport(ctx, p, rows)
		if err != nil {
			return err
		}
		return p.AddVariantsFromSeller(variants, s.clock.Now())
	})
}

func (s *Service) buildImport(
	ctx context.Context, p *domain.Product, rows []ImportRow,
) ([]*domain.Variant, error) {
	now := s.clock.Now()
	var rowErrors []RowError
	fail := func(row int, field string, err error) {
		rowErrors = append(rowErrors, RowError{Row: row, Field: field, Err: err})
	}

	existingVariants := map[string]bool{}
	for _, v := range p.Variants() {
		existingVariants[v.AttributeKey()] = true
	}

	variants := make([]*domain.Variant, 0, len(rows))
	codeRows := map[string]int{}
	codes := make([]string, 0, len(rows))
	seenVariants := map[string]bool{}

	for i, row := range rows {
		attributes := map[string]string{}
		for key, value := range map[string]string{
			domain.AttrColor: row.Color, domain.AttrSize: row.Size, domain.AttrColorHex: row.ColorHex,
		} {
			if value = strings.TrimSpace(value); value != "" {
				attributes[key] = value
			}
		}
		var v *domain.Variant
		if attributes[domain.AttrColor] == "" && attributes[domain.AttrSize] == "" {
			fail(i, "color", ErrImportNoAttributes)
		} else if built, err := domain.NewVariant(domain.NewVariantParams{
			Attributes: attributes, Now: now,
		}); err != nil {
			field := "color"
			if errors.Is(err, domain.ErrInvalidColorHex) {
				field = "color_hex"
			}
			fail(i, field, err)
		} else {
			v = built
			key := v.AttributeKey()
			switch {
			case existingVariants[key]:
				fail(i, "color", domain.ErrDuplicateVariant)
			case seenVariants[key]:
				fail(i, "color", ErrImportRepeatedVariant)
			}
			seenVariants[key] = true
		}

		sku, err := domain.NewSKU(domain.NewSKUParams{
			Code: row.SKU.Code, Barcode: row.SKU.Barcode,
			WeightGram: row.SKU.WeightGram, Dimensions: row.SKU.Dimensions, Now: now,
		})
		if err != nil {
			fail(i, skuErrorField(err), err)
			continue
		}
		if _, repeated := codeRows[sku.Code()]; repeated {
			fail(i, "sku_code", ErrImportRepeatedCode)
			continue
		}
		codeRows[sku.Code()] = i
		codes = append(codes, sku.Code())
		if v == nil {
			continue
		}
		if err := v.AddSKU(sku, now); err != nil {
			fail(i, "sku_code", err)
			continue
		}
		variants = append(variants, v)
	}

	taken, err := s.products.TakenSKUCodes(ctx, codes)
	if err != nil {
		return nil, err
	}
	for _, code := range codes {
		if taken[code] {
			fail(codeRows[code], "sku_code", domain.ErrSKUCodeTaken)
		}
	}

	if len(rowErrors) > 0 {
		slices.SortStableFunc(rowErrors, func(a, b RowError) int { return a.Row - b.Row })
		return nil, &ImportError{Rows: rowErrors}
	}
	return variants, nil
}

func skuErrorField(err error) string {
	switch {
	case errors.Is(err, domain.ErrNegativeWeight):
		return "weight_gram"
	case errors.Is(err, domain.ErrNegativeDim):
		return "length_mm"
	}
	return "sku_code"
}
