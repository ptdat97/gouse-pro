package domain

import (
	"errors"
	"fmt"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
)

// RefundRequestStatus là trạng thái yêu cầu hoàn tiền.
type RefundRequestStatus string

const (
	RefundRequestPending  RefundRequestStatus = "PENDING"
	RefundRequestApproved RefundRequestStatus = "APPROVED"
	RefundRequestPaid     RefundRequestStatus = "PAID"
)

// RefundSource nói vì sao nợ khách.
type RefundSource string

const (
	// RefundSourceCancellation — khách đã trả tiền cho phần KHÔNG được giao.
	RefundSourceCancellation RefundSource = "CANCELLATION"
	// RefundSourceReturn — khách đã nhận hàng rồi trả lại.
	RefundSourceReturn RefundSource = "RETURN"
)

// ErrRefundRequestNotFound khi không có yêu cầu hoàn tiền này.
var ErrRefundRequestNotFound = errors.New("payment: không tìm thấy yêu cầu hoàn tiền")

// RefundRequest là một khoản tiền phải chuyển trả khách. Hai nguồn:
//
//	CANCELLATION  phần hàng không được giao. Không có hàng để kiểm, nên quản
//	              trị viên DUYỆT con số trước (quyết 23/12/2026, P3-96).
//	RETURN        hàng khách trả lại. Nhà bán nhận hàng là lúc phát sinh
//	              nghĩa vụ, nên yêu cầu mở thẳng ở APPROVED (P3-101).
//
// Cả hai đều cần NGƯỜI ký bước chuyển tiền; không khoản nào tự rời nền tảng.
//
// KHÔNG có trạng thái "từ chối": khách đã trả tiền cho món không được giao,
// nên khoản này luôn phải hoàn. Con số sai thì sửa bằng bút toán điều chỉnh.
type RefundRequest struct {
	ID          ids.ID
	OrderID     ids.ID
	OrderNumber string
	SellerID    ids.ID
	Amount      money.Money
	Status      RefundRequestStatus

	Source RefundSource
	// ReturnID là yêu cầu trả hàng gốc. Rỗng với CANCELLATION.
	ReturnID ids.ID

	// ApprovedBy rỗng với RETURN: không quản trị viên nào duyệt bước ấy.
	ApprovedAt time.Time
	ApprovedBy ids.ID

	PaidAt time.Time
	PaidBy ids.ID

	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int64
}

// NewRefundRequest mở một yêu cầu chờ duyệt.
func NewRefundRequest(
	orderID ids.ID, orderNumber string, sellerID ids.ID,
	amount money.Money, now time.Time,
) (*RefundRequest, error) {
	if !amount.IsPositive() {
		return nil, fmt.Errorf("payment: số tiền hoàn phải lớn hơn 0, nhận %s", amount)
	}
	id, err := ids.New(ids.PrefixRefundRequest)
	if err != nil {
		return nil, err
	}
	return &RefundRequest{
		ID: id, OrderID: orderID, OrderNumber: orderNumber, SellerID: sellerID,
		Amount: amount, Status: RefundRequestPending,
		Source:    RefundSourceCancellation,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

// NewReturnRefundRequest mở yêu cầu CHỜ CHUYỂN TIỀN cho hàng khách trả lại.
//
// Không qua PENDING: bút toán phải trả khách ghi cùng lúc với yêu cầu này.
func NewReturnRefundRequest(
	returnID, orderID ids.ID, orderNumber string, sellerID ids.ID,
	amount money.Money, now time.Time,
) (*RefundRequest, error) {
	if returnID.IsZero() {
		return nil, errors.New("payment: hoàn tiền trả hàng phải có mã yêu cầu trả hàng")
	}
	r, err := NewRefundRequest(orderID, orderNumber, sellerID, amount, now)
	if err != nil {
		return nil, err
	}
	r.Source, r.ReturnID = RefundSourceReturn, returnID
	r.Status, r.ApprovedAt = RefundRequestApproved, now
	return r, nil
}

// Approve ký duyệt hoàn tiền. Chỉ duyệt được MỘT lần.
func (r *RefundRequest) Approve(by ids.ID, now time.Time) error {
	if by.IsZero() {
		return ErrMissingSigner
	}
	if r.Status != RefundRequestPending {
		return ErrInvalidStatus
	}
	r.Status = RefundRequestApproved
	r.ApprovedBy = by
	r.ApprovedAt = now
	r.UpdatedAt = now
	return nil
}

// MarkPaid ghi nhận tiền ĐÃ chuyển cho khách. Phải duyệt trước.
//
// Người duyệt được phép tự ký bước này, cùng lựa chọn với `Settlement.MarkPaid`.
func (r *RefundRequest) MarkPaid(by ids.ID, now time.Time) error {
	if by.IsZero() {
		return ErrMissingSigner
	}
	if r.Status != RefundRequestApproved {
		return ErrInvalidStatus
	}
	r.Status = RefundRequestPaid
	r.PaidBy = by
	r.PaidAt = now
	r.UpdatedAt = now
	return nil
}

// NewRefundPaidEntry đóng khoản phải trả khách khi tiền đã chuyển.
//
//	DEBIT   CUSTOMER_REFUND_PAYABLE   hết nợ khách
//	CREDIT  PLATFORM_CASH             tiền rời nền tảng
func NewRefundPaidEntry(r *RefundRequest, by string, now time.Time) (*LedgerEntry, error) {
	return NewLedgerEntry(NewEntryParams{
		Type:          EntryPayout,
		ReferenceType: "refund_request",
		ReferenceID:   r.ID,
		Description:   "Đã chuyển tiền hoàn cho khách của đơn " + r.OrderNumber,
		Lines: []Line{
			{
				Account:     Account{Type: AccountCustomerRefundPayable, OwnerID: r.OrderID},
				Direction:   Debit,
				Amount:      r.Amount,
				Description: "Đã hoàn tiền khách",
			},
			{
				Account:     Account{Type: AccountPlatformCash},
				Direction:   Credit,
				Amount:      r.Amount,
				Description: "Tiền chuyển ra khỏi nền tảng",
			},
		},
		IdempotencyKey: "refund-paid:" + r.ID.String(),
		CreatedBy:      by,
		Now:            now,
	})
}

// NewRefundApprovedEntry ghi nghĩa vụ hoàn tiền khi yêu cầu được duyệt.
//
//	DEBIT   ACCOUNTS_RECEIVABLE       khách hết dư
//	CREDIT  CUSTOMER_REFUND_PAYABLE   nền tảng phải chuyển trả
//
// Doanh thu đã đảo từ lúc nhà bán hủy, và phép đảo ấy ghi CÓ khoản phải thu
// của một đơn đã thu đủ tiền — tức khách đang dư đúng số này. Bút toán ở đây
// biến số dư ấy thành khoản phải trả, nên KHÔNG đụng tới doanh thu lần nữa.
func NewRefundApprovedEntry(r *RefundRequest, by string, now time.Time) (*LedgerEntry, error) {
	return NewLedgerEntry(NewEntryParams{
		Type:          EntryRefund,
		ReferenceType: "refund_request",
		ReferenceID:   r.ID,
		Description:   "Hoàn tiền phần hàng không được giao của đơn " + r.OrderNumber,
		Lines: []Line{
			{
				Account:     Account{Type: AccountAccountsReceivable},
				Direction:   Debit,
				Amount:      r.Amount,
				Description: "Khách đã trả cho phần không được giao",
			},
			{
				Account:     Account{Type: AccountCustomerRefundPayable, OwnerID: r.OrderID},
				Direction:   Credit,
				Amount:      r.Amount,
				Description: "Phải hoàn tiền khách",
			},
		},
		IdempotencyKey: "refund-approved:" + r.ID.String(),
		CreatedBy:      by,
		Now:            now,
	})
}

// CancelledDiscountParams là dữ liệu trả lại khoản giảm của phần bị hủy.
type CancelledDiscountParams struct {
	OrderID  ids.ID
	SellerID ids.ID

	// Discount là khoản giảm đi cùng phần hàng bị hủy.
	Discount money.Money

	// Original là bút toán giảm giá của đơn — nơi duy nhất nói bên nào đã chịu
	// bao nhiêu. Tỷ lệ chia đôi không nằm trong đơn hàng.
	Original *LedgerEntry

	IdempotencyKey string
	CreatedBy      string
	Now            time.Time
}

// NewCancelledDiscountEntry trả lại khoản giảm cho bên ĐÃ GÁNH nó.
//
//	DEBIT   ACCOUNTS_RECEIVABLE   phần giảm không còn áp dụng
//	CREDIT  SELLER_PAYABLE        phần nhà bán đã gánh
//	CREDIT  PLATFORM_REVENUE      phần nền tảng đã gánh
//
// Thiếu bút toán này thì nhà bán bị trừ tiền khuyến mãi cho món không bán
// được, và khoản phải thu của đơn lệch đúng bằng số ấy.
func NewCancelledDiscountEntry(p CancelledDiscountParams) (*LedgerEntry, error) {
	bySeller := money.Zero(p.Discount.Currency())
	for _, l := range p.Original.Lines() {
		if l.Direction == Debit && l.Account.Type == AccountSellerPayable &&
			l.Account.OwnerID == p.SellerID {
			var err error
			if bySeller, err = bySeller.Add(l.Amount); err != nil {
				return nil, err
			}
		}
	}
	if bySeller.Amount() > p.Discount.Amount() {
		bySeller = p.Discount
	}
	byPlatform, err := p.Discount.Sub(bySeller)
	if err != nil {
		return nil, err
	}

	lines := []Line{{
		Account:     Account{Type: AccountAccountsReceivable},
		Direction:   Debit,
		Amount:      p.Discount,
		Description: "Khoản giảm của phần bị hủy không còn áp dụng",
	}}
	if bySeller.IsPositive() {
		lines = append(lines, Line{
			Account:     Account{Type: AccountSellerPayable, OwnerID: p.SellerID},
			Direction:   Credit,
			Amount:      bySeller,
			Description: "Trả lại phần giảm giá nhà bán đã gánh",
		})
	}
	if byPlatform.IsPositive() {
		lines = append(lines, Line{
			Account:     Account{Type: AccountPlatformRevenue},
			Direction:   Credit,
			Amount:      byPlatform,
			Description: "Trả lại phần giảm giá nền tảng đã gánh",
		})
	}

	return NewLedgerEntry(NewEntryParams{
		Type:           EntryAdjustment,
		ReferenceType:  "order",
		ReferenceID:    p.OrderID,
		Description:    "Trả lại khoản giảm giá của phần hàng không được giao",
		Lines:          lines,
		IdempotencyKey: p.IdempotencyKey,
		CreatedBy:      p.CreatedBy,
		Now:            p.Now,
	})
}

// CancelledShippingParams là dữ liệu trả lại phí vận chuyển của gói bị hủy.
type CancelledShippingParams struct {
	OrderID        ids.ID
	Fee            money.Money
	IdempotencyKey string
	CreatedBy      string
	Now            time.Time
}

// NewCancelledShippingEntry xóa doanh thu phí vận chuyển của gói KHÔNG đi.
//
//	DEBIT   PLATFORM_REVENUE      phí của gói không được giao
//	CREDIT  ACCOUNTS_RECEIVABLE   khách không nợ khoản ấy
//
// Không đảo bút toán phí gốc: nó gộp phí của MỌI gói, mà các gói khác vẫn đi.
func NewCancelledShippingEntry(p CancelledShippingParams) (*LedgerEntry, error) {
	return NewLedgerEntry(NewEntryParams{
		Type:          EntryAdjustment,
		ReferenceType: "order",
		ReferenceID:   p.OrderID,
		Description:   "Trả lại phí vận chuyển của gói không được giao",
		Lines: []Line{
			{
				Account:     Account{Type: AccountPlatformRevenue},
				Direction:   Debit,
				Amount:      p.Fee,
				Description: "Phí vận chuyển của gói không được giao",
			},
			{
				Account:     Account{Type: AccountAccountsReceivable},
				Direction:   Credit,
				Amount:      p.Fee,
				Description: "Khách không phải trả phí của gói này",
			},
		},
		IdempotencyKey: p.IdempotencyKey,
		CreatedBy:      p.CreatedBy,
		Now:            p.Now,
	})
}
