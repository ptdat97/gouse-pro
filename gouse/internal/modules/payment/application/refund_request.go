package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/modules/payment/domain"
)

// RefundRequestRepository lưu yêu cầu hoàn tiền.
type RefundRequestRepository interface {
	Create(ctx context.Context, r *domain.RefundRequest) error
	FindByID(ctx context.Context, id ids.ID) (*domain.RefundRequest, error)

	// ListByStatus trả yêu cầu của MỌI đơn; `status` rỗng = mọi trạng thái.
	ListByStatus(ctx context.Context, status string, limit int) ([]*domain.RefundRequest, error)

	// ApproveWithEntry ghi trạng thái, bút toán và vết kiểm toán trong CÙNG
	// một giao dịch.
	ApproveWithEntry(ctx context.Context, r *domain.RefundRequest,
		entry *domain.LedgerEntry, fn domain.TxFunc) error
}

// ShippingFeeKey là khóa idempotency của bút toán phí vận chuyển.
//
// Chuỗi đã nằm trong sổ cái BẤT BIẾN nên không đổi được: đổi là một event phát
// lại sẽ ghi phí lần thứ hai.
func ShippingFeeKey(orderID ids.ID) string { return "phi-ship:" + orderID.String() }

// DiscountKey là khóa idempotency của bút toán giảm giá. Xem ShippingFeeKey.
func DiscountKey(orderID ids.ID) string { return "giam-gia:" + orderID.String() }

// OrderRevenueKey là khóa idempotency của bút toán doanh thu một nhà bán.
func OrderRevenueKey(orderID, sellerID ids.ID) string {
	return "order-revenue:" + orderID.String() + ":" + sellerID.String()
}

// LineCancellationInput là phần hàng một nhà bán không giao nữa.
type LineCancellationInput struct {
	OrderID     ids.ID
	OrderNumber string
	SellerID    ids.ID

	Gross       money.Money
	Discount    money.Money
	ShippingFee money.Money
	RefundDue   money.Money

	CreatedBy string
}

// RecordLineCancellationWith đảo phần bán không thành và mở yêu cầu hoàn tiền.
//
// # Đảo doanh thu NGAY, hoàn tiền thì CHỜ DUYỆT
//
// Nhà bán không giao nghĩa là lần bán ấy không xảy ra: để doanh thu lại là số
// dư của họ hiện một khoản không bao giờ thành tiền. Còn chuyển tiền cho khách
// là một quyết định có người ký.
//
// Đơn chưa thu tiền (COD, trả trước chưa thanh toán) thì `RefundDue` bằng 0:
// phép đảo tự xóa khoản phải thu và không có gì để hoàn. Khách trả tiền SAU đó
// thì `order.paid` mang khoản trả thừa — xem RecordPaymentOnOrderPaid.
//
// PHẢI chạy trong giao dịch của dispatcher — cùng ràng buộc với
// RecordOrderRevenueWith.
func (s *Service) RecordLineCancellationWith(
	ctx context.Context, ledger domain.LedgerRepository,
	refunds RefundRequestRepository, in LineCancellationInput,
) error {
	if in.Gross.IsPositive() {
		// Không thấy bút toán gốc là LỖI, không phải bỏ qua: event đặt đơn
		// chưa xử lý xong, và dispatcher sẽ thử lại.
		original, err := ledger.FindByIdempotencyKey(
			ctx, OrderRevenueKey(in.OrderID, in.SellerID))
		if err != nil {
			return fmt.Errorf("payment: tìm doanh thu của đơn %s: %w", in.OrderID, err)
		}
		if _, err := s.ReverseEntryWith(ctx, ledger, ReverseEntryInput{
			EntryID:   original.ID(),
			Reason:    "phần hàng không được giao của đơn " + in.OrderNumber,
			ChangedBy: in.CreatedBy,
		}); err != nil {
			return fmt.Errorf("payment: đảo doanh thu của đơn %s: %w", in.OrderID, err)
		}
	}

	if in.Discount.IsPositive() {
		original, err := ledger.FindByIdempotencyKey(ctx, DiscountKey(in.OrderID))
		if err != nil {
			return fmt.Errorf("payment: tìm bút toán giảm giá của đơn %s: %w", in.OrderID, err)
		}
		entry, err := domain.NewCancelledDiscountEntry(domain.CancelledDiscountParams{
			OrderID: in.OrderID, SellerID: in.SellerID,
			Discount: in.Discount, Original: original,
			IdempotencyKey: "cancelled-discount:" + in.OrderID.String() +
				":" + in.SellerID.String(),
			CreatedBy: in.CreatedBy, Now: s.clock.Now(),
		})
		if err != nil {
			return err
		}
		if err := ledger.Append(ctx, entry); err != nil {
			return err
		}
	}

	if in.ShippingFee.IsPositive() {
		entry, err := domain.NewCancelledShippingEntry(domain.CancelledShippingParams{
			OrderID: in.OrderID, Fee: in.ShippingFee,
			IdempotencyKey: "cancelled-shipping:" + in.OrderID.String() +
				":" + in.SellerID.String(),
			CreatedBy: in.CreatedBy, Now: s.clock.Now(),
		})
		if err != nil {
			return err
		}
		if err := ledger.Append(ctx, entry); err != nil {
			return err
		}
	}

	if !in.RefundDue.IsPositive() {
		return nil
	}
	return s.OpenRefundRequestWith(
		ctx, refunds, in.OrderID, in.OrderNumber, in.SellerID, in.RefundDue)
}

// OpenRefundRequestWith mở một yêu cầu hoàn tiền CHỜ DUYỆT.
func (s *Service) OpenRefundRequestWith(
	ctx context.Context, refunds RefundRequestRepository,
	orderID ids.ID, orderNumber string, sellerID ids.ID, amount money.Money,
) error {
	r, err := domain.NewRefundRequest(
		orderID, orderNumber, sellerID, amount, s.clock.Now())
	if err != nil {
		return err
	}
	return refunds.Create(ctx, r)
}

// ListRefundRequests liệt kê yêu cầu hoàn tiền cho mặt quản trị.
func (s *Service) ListRefundRequests(
	ctx context.Context, status string, limit int,
) ([]*domain.RefundRequest, error) {
	if s.refunds == nil {
		return nil, errors.New("payment: chưa nối kho yêu cầu hoàn tiền")
	}
	switch status {
	case "", string(domain.RefundRequestPending), string(domain.RefundRequestApproved):
	default:
		// Trạng thái lạ trả RỖNG, không trả tất cả — cùng quy tắc với
		// ListSettlementsForAdmin.
		return nil, nil
	}
	return s.refunds.ListByStatus(ctx, status, limit)
}

// ApproveRefundInput là dữ liệu duyệt một yêu cầu hoàn tiền.
type ApproveRefundInput struct {
	RefundRequestID ids.ID
	ApprovedBy      ids.ID

	// Reason BẮT BUỘC, tối thiểu 20 ký tự — `audit.WriteSensitive` kiểm.
	Reason    string
	RequestID string
}

// RefundApprovalRecord là dữ liệu ghi vào nhật ký khi duyệt hoàn tiền.
type RefundApprovalRecord struct {
	RefundRequestID ids.ID
	OrderID         ids.ID
	SellerID        ids.ID

	ActorID   string
	Reason    string
	RequestID string

	Amount   int64
	Currency string
}

// ApproveRefund duyệt hoàn tiền và ghi khoản phải trả khách vào sổ cái.
//
// KHÔNG chuyển tiền: việc chuyển xảy ra ngoài hệ thống, giống bước hoàn của
// `returns`. Duyệt lại một yêu cầu đã duyệt trả ErrInvalidStatus.
func (s *Service) ApproveRefund(
	ctx context.Context, in ApproveRefundInput,
) (*domain.RefundRequest, error) {
	if s.refunds == nil {
		return nil, errors.New("payment: chưa nối kho yêu cầu hoàn tiền")
	}
	if s.audit == nil {
		// Thất bại theo hướng ĐÓNG, cùng lý do với signSettlement.
		return nil, errors.New(
			"payment: chưa nối nhật ký kiểm toán — không duyệt hoàn tiền " +
				"mà không ghi được ai duyệt")
	}

	r, err := s.refunds.FindByID(ctx, in.RefundRequestID)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	if err := r.Approve(in.ApprovedBy, now); err != nil {
		return nil, err
	}
	entry, err := domain.NewRefundApprovedEntry(r, in.ApprovedBy.String(), now)
	if err != nil {
		return nil, err
	}

	err = s.refunds.ApproveWithEntry(ctx, r, entry, func(txCtx context.Context) error {
		return s.audit.RecordRefundApproved(txCtx, RefundApprovalRecord{
			RefundRequestID: r.ID, OrderID: r.OrderID, SellerID: r.SellerID,
			ActorID: in.ApprovedBy.String(), Reason: in.Reason,
			RequestID: in.RequestID,
			Amount:    r.Amount.Amount(), Currency: string(r.Amount.Currency()),
		})
	})
	if err != nil {
		return nil, fmt.Errorf("payment: duyệt hoàn tiền %s: %w", in.RefundRequestID, err)
	}
	return r, nil
}
