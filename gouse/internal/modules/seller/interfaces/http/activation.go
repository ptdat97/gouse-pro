package http

import (
	"net/http"

	"github.com/fashion-commerce/platform/internal/modules/seller/application"
	"github.com/fashion-commerce/platform/internal/platform/apierror"
	"github.com/fashion-commerce/platform/internal/platform/httpserver"
	"github.com/fashion-commerce/platform/internal/platform/logger"
)

type bankAccountRequest struct {
	Reason string `json:"reason"`
}

// bankAccountInput đọc phần chung của hai thao tác trên tài khoản nhận tiền.
// Trả ok=false khi đã ghi lỗi ra response.
func (h *Handler) bankAccountInput(
	w http.ResponseWriter, r *http.Request,
) (application.BankAccountInput, bool) {
	var in application.BankAccountInput

	ac, ok := httpserver.AuthContextFrom(r.Context())
	if !ok {
		h.log.ErrorContext(r.Context(),
			"thao tác tài khoản nhà bán chạy không qua Auth — kiểm tra nối dây")
		h.fail(w, r, apierror.ErrUnauthorized)
		return in, false
	}
	id, err := parseSellerID(r.PathValue("seller_id"))
	if err != nil {
		h.fail(w, r, err)
		return in, false
	}
	var req bankAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		h.fail(w, r, err)
		return in, false
	}
	return application.BankAccountInput{
		SellerID:  id,
		ActorID:   ac.UserID,
		Reason:    req.Reason,
		RequestID: logger.RequestIDFromContext(r.Context()),
	}, true
}

type revealedBankAccount struct {
	BankCode      string `json:"bank_code"`
	AccountNumber string `json:"account_number"`
	AccountHolder string `json:"account_holder"`
}

// revealBankAccount phục vụ POST .../reveal-bank-account
// (operationId: revealSellerBankAccount).
//
// POST dù là đọc: mỗi lần gọi ghi một dòng nhật ký, và lý do bằng tiếng Việt
// không đặt được vào header từ trình duyệt.
func (h *Handler) revealBankAccount(w http.ResponseWriter, r *http.Request) {
	in, ok := h.bankAccountInput(w, r)
	if !ok {
		return
	}
	sel, number, err := h.svc.RevealBankAccount(r.Context(), in)
	if err != nil {
		h.fail(w, r, translate(err))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	h.ok(w, r, revealedBankAccount{
		BankCode:      sel.BankAccount().BankCode,
		AccountNumber: number,
		AccountHolder: sel.BankAccount().Holder,
	})
}

// verifyBankAccount phục vụ POST .../verify-bank-account
// (operationId: verifySellerBankAccount).
func (h *Handler) verifyBankAccount(w http.ResponseWriter, r *http.Request) {
	in, ok := h.bankAccountInput(w, r)
	if !ok {
		return
	}
	sel, err := h.svc.VerifyBankAccountWithAudit(r.Context(), in)
	if err != nil {
		h.fail(w, r, translate(err))
		return
	}
	h.ok(w, r, approvedSeller{ID: sel.ID().String(), Status: string(sel.Status())})
}

// activateSeller phục vụ POST .../activate (operationId: activateSeller).
func (h *Handler) activateSeller(w http.ResponseWriter, r *http.Request) {
	ac, ok := httpserver.AuthContextFrom(r.Context())
	if !ok {
		h.log.ErrorContext(r.Context(),
			"activateSeller chạy không qua Auth — kiểm tra nối dây")
		h.fail(w, r, apierror.ErrUnauthorized)
		return
	}
	id, err := parseSellerID(r.PathValue("seller_id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	sel, err := h.svc.ActivateWithAudit(r.Context(), application.ActivateInput{
		SellerID:  id,
		ActorID:   ac.UserID,
		RequestID: logger.RequestIDFromContext(r.Context()),
	})
	if err != nil {
		h.fail(w, r, translate(err))
		return
	}
	h.ok(w, r, approvedSeller{ID: sel.ID().String(), Status: string(sel.Status())})
}
