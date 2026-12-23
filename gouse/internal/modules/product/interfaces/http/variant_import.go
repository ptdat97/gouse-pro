package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/application"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
	"github.com/fashion-commerce/platform/internal/platform/apierror"
)

type importVariantsBody struct {
	Rows []struct {
		Color      string `json:"color"`
		Size       string `json:"size"`
		ColorHex   string `json:"color_hex"`
		SKUCode    string `json:"sku_code"`
		Barcode    string `json:"barcode"`
		WeightGram int    `json:"weight_gram"`
		LengthMM   int    `json:"length_mm"`
		WidthMM    int    `json:"width_mm"`
		HeightMM   int    `json:"height_mm"`
	} `json:"rows"`
}

// importVariants phục vụ POST /api/v1/seller/products/{product_id}/variants/import.
//
// Trình duyệt đọc tệp CSV rồi gửi từng dòng dưới dạng JSON: người dùng xem trước
// được cái máy đọc ra, và máy chủ không phải đoán bảng mã hay dấu phân cách.
func (h *SellerHandler) importVariants(w http.ResponseWriter, r *http.Request) {
	var body importVariantsBody
	if err := decodeJSON(r, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	rows := make([]application.ImportRow, 0, len(body.Rows))
	for _, row := range body.Rows {
		rows = append(rows, application.ImportRow{
			Color: row.Color, Size: row.Size, ColorHex: row.ColorHex,
			SKU: application.NewSKUInput{
				Code: row.SKUCode, Barcode: row.Barcode, WeightGram: row.WeightGram,
				Dimensions: domain.Dimensions{
					LengthMM: row.LengthMM, WidthMM: row.WidthMM, HeightMM: row.HeightMM,
				},
			},
		})
	}
	h.changeOwn(w, r, func(ctx context.Context, sellerID, productID ids.ID) (*domain.Product, error) {
		return h.svc.ImportVariants(ctx, sellerID, productID, rows)
	})
}

func (h *SellerHandler) pause(w http.ResponseWriter, r *http.Request) {
	h.changeOwn(w, r, h.svc.PauseForSeller)
}

func (h *SellerHandler) resume(w http.ResponseWriter, r *http.Request) {
	h.changeOwn(w, r, h.svc.ResumeForSeller)
}

// changeOwn chạy một thao tác lên sản phẩm CỦA MÌNH; seller_id luôn lấy từ token.
func (h *SellerHandler) changeOwn(
	w http.ResponseWriter, r *http.Request,
	run func(ctx context.Context, sellerID, productID ids.ID) (*domain.Product, error),
) {
	sellerID, err := h.sellerID(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	pid, err := ids.Parse(r.PathValue("product_id"), ids.PrefixProduct)
	if err != nil {
		h.fail(w, r, apierror.New(apierror.CodeValidationFailed, "Mã sản phẩm không hợp lệ"))
		return
	}
	p, err := run(r.Context(), sellerID, pid)
	if err != nil {
		h.fail(w, r, translateWriteError(err))
		return
	}
	h.ok(w, r, http.StatusOK, toSellerProduct(p))
}

// translateImportError đổi lỗi từng dòng thành `field_errors`, với đường dẫn
// `rows[i].cột` để giao diện chỉ đúng ô.
func translateImportError(e *application.ImportError) error {
	fields := make([]apierror.FieldError, 0, len(e.Rows))
	for _, row := range e.Rows {
		translated := apierror.From(translateWriteError(row.Err))
		fields = append(fields, apierror.FieldError{
			Field:   fmt.Sprintf("rows[%d].%s", row.Row, row.Field),
			Code:    string(translated.Code),
			Message: translated.Message,
		})
	}
	return apierror.Newf(apierror.CodeValidationFailed,
		"Tệp có %d lỗi, chưa có dòng nào được nhập", len(e.Rows)).WithFieldErrors(fields...)
}

func asImportError(err error) (*application.ImportError, bool) {
	var e *application.ImportError
	return e, errors.As(err, &e)
}
