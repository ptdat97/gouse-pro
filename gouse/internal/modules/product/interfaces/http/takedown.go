package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/application"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
	"github.com/fashion-commerce/platform/internal/platform/apierror"
	"github.com/fashion-commerce/platform/internal/platform/httpserver"
	"github.com/fashion-commerce/platform/internal/platform/logger"
)

// takedownJSON là lệnh gỡ của nền tảng. Nhà bán đọc được NGUYÊN VĂN lý do: không
// biết sai gì thì không sửa được gì.
type takedownJSON struct {
	Reason string `json:"reason"`
	At     string `json:"at"`
}

func toTakedownJSON(t *domain.Takedown) *takedownJSON {
	if t == nil {
		return nil
	}
	return &takedownJSON{Reason: t.Reason, At: t.At.UTC().Format(time.RFC3339)}
}

type staffProductPage struct {
	Data       []sellerProduct `json:"data"`
	Pagination paginationJSON  `json:"pagination"`
}

// list phục vụ GET /api/v1/admin/products: tìm sản phẩm ở MỌI trạng thái, để gỡ
// hoặc cho bán lại.
func (h *AdminHandler) list(w http.ResponseWriter, r *http.Request) {
	f, err := staffFilter(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}

	// Xin dư một dòng để biết còn trang sau không.
	limit := f.Limit
	f.Limit = limit + 1
	items, err := h.svc.FindForStaff(r.Context(), f)
	if err != nil {
		h.fail(w, r, translateWriteError(err))
		return
	}
	page := application.ProductPage{Products: items}
	if len(items) > limit {
		page = application.ProductPage{Products: items[:limit], NextAfter: items[limit-1].ID()}
	}

	out := make([]sellerProduct, 0, len(page.Products))
	for _, p := range page.Products {
		out = append(out, toSellerProduct(p))
	}
	h.ok(w, r, http.StatusOK, staffProductPage{Data: out, Pagination: toPagination(page)})
}

func staffFilter(r *http.Request) (domain.Filter, error) {
	q := r.URL.Query()
	f := domain.Filter{
		Query: strings.TrimSpace(q.Get("q")),
		Limit: limitFrom(q.Get("limit"), 20, maxLimit),
	}
	if raw := strings.TrimSpace(q.Get("status")); raw != "" {
		f.Status = domain.Status(raw)
		if !f.Status.IsKnown() {
			// Gõ sai trạng thái mà trả danh sách rỗng thì người gỡ hàng tưởng
			// sản phẩm không tồn tại.
			return f, apierror.New(apierror.CodeValidationFailed, "status không hợp lệ")
		}
	}
	var err error
	if f.SellerID, err = optionalID(r, "seller_id", ids.PrefixSeller); err != nil {
		return f, err
	}
	if raw := q.Get("cursor"); raw != "" {
		if f.AfterID, err = decodeCursor(raw); err != nil {
			return f, err
		}
	}
	return f, nil
}

func (h *AdminHandler) takeDown(w http.ResponseWriter, r *http.Request) {
	h.staffAction(w, r, h.svc.TakeDown)
}

func (h *AdminHandler) restore(w http.ResponseWriter, r *http.Request) {
	h.staffAction(w, r, h.svc.Restore)
}

// staffAction chạy một thao tác cần LÝ DO và NGƯỜI LÀM. Độ dài lý do do nhật ký
// kiểm toán kiểm, trong cùng giao dịch.
func (h *AdminHandler) staffAction(
	w http.ResponseWriter, r *http.Request,
	run func(context.Context, application.StaffAction) (*domain.Product, error),
) {
	ac, ok := httpserver.AuthContextFrom(r.Context())
	if !ok {
		h.log.ErrorContext(r.Context(),
			"thao tác sản phẩm của nhân viên chạy không qua Auth — kiểm tra nối dây")
		h.fail(w, r, apierror.ErrUnauthorized)
		return
	}
	var body rejectBody
	if err := decodeJSON(r, &body); err != nil {
		h.fail(w, r, err)
		return
	}
	pid, err := ids.Parse(r.PathValue("product_id"), ids.PrefixProduct)
	if err != nil {
		h.fail(w, r, apierror.New(apierror.CodeValidationFailed, "Mã sản phẩm không hợp lệ"))
		return
	}

	p, err := run(r.Context(), application.StaffAction{
		ProductID: pid,
		ActorID:   ac.UserID,
		Reason:    strings.TrimSpace(body.Reason),
		RequestID: logger.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		h.fail(w, r, translateWriteError(err))
		return
	}
	h.ok(w, r, http.StatusOK, toSellerProduct(p))
}
