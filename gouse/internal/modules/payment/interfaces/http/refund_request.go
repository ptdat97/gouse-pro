package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/payment/application"
	"github.com/fashion-commerce/platform/internal/modules/payment/domain"
	"github.com/fashion-commerce/platform/internal/platform/apierror"
	"github.com/fashion-commerce/platform/internal/platform/httpserver"
	"github.com/fashion-commerce/platform/internal/platform/logger"
)

// refundRequestJSON khớp components/schemas.yaml#/RefundRequest.
type refundRequestJSON struct {
	ID          string     `json:"id"`
	OrderID     string     `json:"order_id"`
	OrderNumber string     `json:"order_number"`
	SellerID    string     `json:"seller_id"`
	Amount      amountJSON `json:"amount"`
	Status      string     `json:"status"`
	CreatedAt   string     `json:"created_at"`
	ApprovedAt  string     `json:"approved_at,omitempty"`
	ApprovedBy  string     `json:"approved_by,omitempty"`
}

func toRefundRequestJSON(r *domain.RefundRequest) refundRequestJSON {
	out := refundRequestJSON{
		ID: r.ID.String(), OrderID: r.OrderID.String(),
		OrderNumber: r.OrderNumber, SellerID: r.SellerID.String(),
		Amount: amountJSON{
			Amount: r.Amount.Amount(), Currency: string(r.Amount.Currency()),
		},
		Status:     string(r.Status),
		CreatedAt:  r.CreatedAt.UTC().Format(time.RFC3339),
		ApprovedBy: r.ApprovedBy.String(),
	}
	if !r.ApprovedAt.IsZero() {
		out.ApprovedAt = r.ApprovedAt.UTC().Format(time.RFC3339)
	}
	return out
}

// listRefundRequests phục vụ GET /api/v1/admin/refund-requests.
func (h *Handler) listRefundRequests(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListRefundRequests(r.Context(),
		r.URL.Query().Get("status"), readLimit(r))
	if err != nil {
		h.fail(w, r, translateRefundRequest(err))
		return
	}
	out := make([]refundRequestJSON, 0, len(list))
	for _, item := range list {
		out = append(out, toRefundRequestJSON(item))
	}
	h.ok(w, r, map[string]any{"data": out})
}

// approveRefundRequest phục vụ POST .../refund-requests/{id}/approve.
//
// Cùng bộ lớp bảo vệ với ký đợt đối soát (settlement_signing.go): người ký lấy từ
// token, lý do bắt buộc, khóa idempotency, vết kiểm toán cùng giao dịch.
func (h *Handler) approveRefundRequest(w http.ResponseWriter, r *http.Request) {
	ac, ok := httpserver.AuthContextFrom(r.Context())
	if !ok {
		h.log.ErrorContext(r.Context(),
			"duyệt hoàn tiền chạy không qua Auth — kiểm tra nối dây")
		h.fail(w, r, apierror.ErrUnauthorized)
		return
	}
	if _, ok := httpserver.IdempotencyKeyFrom(r.Context()); !ok {
		h.log.ErrorContext(r.Context(),
			"duyệt hoàn tiền chạy không qua RequireIdempotencyKey")
		h.fail(w, r, apierror.New(apierror.CodeValidationFailed,
			"Thiếu header Idempotency-Key"))
		return
	}

	id, err := ids.Parse(r.PathValue("refund_request_id"), ids.PrefixRefundRequest)
	if err != nil {
		h.fail(w, r, translateRefundRequest(domain.ErrRefundRequestNotFound))
		return
	}
	var req signSettlementRequest
	if err := decodeJSON(r, &req); err != nil {
		h.fail(w, r, err)
		return
	}

	approved, err := h.svc.ApproveRefund(r.Context(), application.ApproveRefundInput{
		RefundRequestID: id,
		ApprovedBy:      ids.ID(ac.UserID),
		Reason:          req.Reason,
		RequestID:       logger.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		h.fail(w, r, translateRefundRequest(err))
		return
	}
	h.ok(w, r, map[string]any{"refund_request": toRefundRequestJSON(approved)})
}

func translateRefundRequest(err error) error {
	switch {
	case errors.Is(err, domain.ErrRefundRequestNotFound):
		return apierror.New(apierror.CodeNotFound, "Không tìm thấy yêu cầu hoàn tiền")
	case errors.Is(err, domain.ErrInvalidStatus),
		errors.Is(err, domain.ErrVersionConflict):
		return apierror.New(apierror.CodeConflict,
			"Yêu cầu hoàn tiền này đã được duyệt")
	case errors.Is(err, domain.ErrMissingSigner):
		return apierror.New(apierror.CodeUnauthorized,
			"Không xác định được người duyệt")
	}
	return translate(err)
}
