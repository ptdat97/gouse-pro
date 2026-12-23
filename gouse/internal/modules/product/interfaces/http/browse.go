package http

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/application"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
	"github.com/fashion-commerce/platform/internal/platform/apierror"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// browseFilter đọc phân trang và bộ lọc — CHUNG cho danh sách và tìm kiếm, để
// hai trang không lệch nhau về ý nghĩa của cùng một tham số.
func browseFilter(r *http.Request) (domain.Filter, error) {
	q := r.URL.Query()
	f := domain.Filter{Limit: defaultPageSize}

	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > maxPageSize {
			return f, apierror.Newf(apierror.CodeValidationFailed,
				"limit phải là số nguyên từ 1 đến %d", maxPageSize)
		}
		f.Limit = n
	}
	if raw := q.Get("cursor"); raw != "" {
		after, err := decodeCursor(raw)
		if err != nil {
			return f, err
		}
		f.AfterID = after
	}

	var err error
	if f.BrandID, err = optionalID(r, "brand_id", ids.PrefixBrand); err != nil {
		return f, err
	}
	if f.CollectionID, err = optionalID(r, "collection_id", ids.PrefixCollection); err != nil {
		return f, err
	}
	categoryID, err := optionalID(r, "category_id", ids.PrefixCategory)
	if err != nil {
		return f, err
	}
	if !categoryID.IsZero() {
		f.CategoryIDs = []ids.ID{categoryID}
	}

	// Bộ lọc theo THUỘC TÍNH biến thể và theo sản phẩm.
	//
	// Đây là cách người ta mua quần áo: lọc size mình mặc vừa và màu mình
	// thích, rồi mới nhìn. Danh mục không có hai bộ lọc này bắt khách mở
	// từng sản phẩm để biết có mua được không.
	f.Sizes = splitList(q.Get("size"))
	f.ColorFamilies = splitList(q.Get("color"))
	f.Gender = domain.GenderTarget(strings.ToUpper(strings.TrimSpace(q.Get("gender_target"))))
	f.ProductType = domain.ProductType(strings.ToUpper(strings.TrimSpace(q.Get("product_type"))))
	return f, nil
}

func optionalID(r *http.Request, name string, prefix ids.Prefix) (ids.ID, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return "", nil
	}
	id, err := ids.Parse(raw, prefix)
	if err != nil {
		return "", apierror.Newf(apierror.CodeValidationFailed, "%s không đúng định dạng", name)
	}
	return id, nil
}

func toProductSummaries(list []*domain.Product) []productSummary {
	out := make([]productSummary, 0, len(list))
	for _, p := range list {
		out = append(out, toProductSummary(p))
	}
	return out
}

func toPagination(page application.ProductPage) paginationJSON {
	if page.NextAfter.IsZero() {
		return paginationJSON{}
	}
	next := base64.RawURLEncoding.EncodeToString([]byte(page.NextAfter))
	return paginationJSON{NextCursor: &next, HasMore: true}
}

// decodeCursor từ chối con trỏ lạ thay vì đọc lại từ đầu: đọc lại từ đầu khiến
// client nối trang một vào cuối danh sách, mãi mãi.
func decodeCursor(raw string) (ids.ID, error) {
	bad := apierror.New(apierror.CodeValidationFailed, "cursor không hợp lệ")
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return "", bad
	}
	id, err := ids.Parse(string(decoded), ids.PrefixProduct)
	if err != nil {
		return "", bad
	}
	return id, nil
}
