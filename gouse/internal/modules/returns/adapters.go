package returns

import (
	"context"
	"fmt"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/modules/inventory"
	"github.com/fashion-commerce/platform/internal/modules/order"
	"github.com/fashion-commerce/platform/internal/modules/payment"
	"github.com/fashion-commerce/platform/internal/modules/returns/application"
	"github.com/fashion-commerce/platform/internal/modules/returns/domain"
)

// Các adapter nối cổng ra của tầng application với API công khai của module
// khác. returns ở tầng giao dịch; order, payment, inventory đều nằm cùng
// tầng hoặc thấp hơn.

// ---------------------------------------------------------------- order

type orderAdapter struct{ api order.API }

var _ application.OrderPort = (*orderAdapter)(nil)

// GetOrderForReturn đổi góc nhìn đơn hàng thành đúng thứ việc trả hàng cần.
//
// Chỉ lấy trường dùng tới. Trả nguyên OrderView xuống tầng application sẽ
// buộc nó biết mọi thứ về đơn hàng, và mỗi lần order thêm trường là một
// lần returns phải đọc lại.
func (a *orderAdapter) GetOrderForReturn(
	ctx context.Context, orderID ids.ID,
) (application.Order, error) {
	v, err := a.api.GetOrder(ctx, orderID.String())
	if err != nil {
		return application.Order{}, err
	}

	ord := application.Order{
		ID: ids.ID(v.ID), Number: v.OrderNumber,
		// Trả hàng chỉ mở sau khi hàng ĐÃ tới tay khách. Cho phép sớm hơn
		// nghĩa là hoàn tiền cho món vẫn đang trên đường.
		Delivered: v.Status == order.StatusDelivered || v.Status == order.StatusCompleted,
	}

	// MỐC GIAO — điểm bắt đầu đếm hạn đổi trả.
	//
	// Rỗng với đơn cũ tạo trước khi cột này tồn tại (migration 000049).
	// Khi đó hạn KHÔNG được cưỡng chế — phía an toàn, vì chặn một yêu cầu
	// hợp lệ chỉ vì thiếu dữ liệu lịch sử là từ chối quyền của khách do
	// lỗi của hệ thống.
	if v.DeliveredAt != "" {
		t, err := time.Parse(time.RFC3339, v.DeliveredAt)
		if err != nil {
			return application.Order{}, fmt.Errorf(
				"returns: đọc mốc giao hàng của đơn %s: %w", v.ID, err)
		}
		ord.DeliveredAt = t
	}

	discount, err := toMoney(v.DiscountAmount)
	if err != nil {
		return application.Order{}, err
	}
	ord.OrderDiscount = discount

	for _, l := range v.Lines {
		total, err := toMoney(l.LineTotal)
		if err != nil {
			return application.Order{}, err
		}
		commission, err := toMoney(l.CommissionAmount)
		if err != nil {
			return application.Order{}, err
		}

		adjustments := money.Money{}
		for _, adj := range l.Adjustments {
			m, err := toMoney(adj.Amount)
			if err != nil {
				return application.Order{}, err
			}
			if adjustments.IsZero() {
				adjustments = m
				continue
			}
			if adjustments, err = adjustments.Add(m); err != nil {
				return application.Order{}, err
			}
		}
		if adjustments.IsZero() {
			if adjustments, err = money.New(0, total.Currency()); err != nil {
				return application.Order{}, err
			}
		}

		ord.Lines = append(ord.Lines, application.OrderLine{
			ID: ids.ID(l.ID), SKUID: ids.ID(l.SKUID), SellerID: ids.ID(l.SellerID),
			Quantity: l.Quantity, LineTotal: total,
			Active:           l.Status == order.LineStatusActive,
			TotalAdjustments: adjustments, Commission: commission,
		})
	}
	return ord, nil
}

// ---------------------------------------------------------------- inventory

type inventoryAdapter struct {
	api   inventory.API
	owner OwnerResolver
}

var _ application.InventoryPort = (*inventoryAdapter)(nil)

// OwnerResolver đổi mã nhà bán thành chủ sở hữu tồn kho.
//
// Nhà bán nội bộ giữ hàng dưới danh nghĩa NỀN TẢNG, nên hai thứ không phải
// lúc nào cũng là một — xem inventory.OwnerForSeller.
type OwnerResolver interface {
	InventoryOwnerID(ctx context.Context, sellerID string) (string, error)
}

func (a *inventoryAdapter) ReceiveReturnedGoods(
	ctx context.Context, skuID, sellerID ids.ID, qty int, returnID ids.ID,
) error {
	item, err := a.findRecord(ctx, skuID, sellerID)
	if err != nil {
		return err
	}

	// Hàng vào trạng thái Returned, KHÔNG phải Available — quy tắc bắt
	// buộc của docs/07-workflows/return.md mục 4. Bước kiểm định mới quyết
	// định món hàng đi đâu tiếp.
	return a.api.ReceiveReturn(ctx, item.ID, qty, returnID.String())
}

// findRecord tra bản ghi tồn kho của một SKU thuộc một nhà bán.
//
// Tách ra vì cả nhận hàng lẫn kiểm định đều cần: hai bản sao của phép tra
// này là hai chỗ để quên lọc theo chủ sở hữu.
func (a *inventoryAdapter) findRecord(
	ctx context.Context, skuID, sellerID ids.ID,
) (*inventory.ItemView, error) {
	owner := sellerID.String()
	if a.owner != nil {
		v, err := a.owner.InventoryOwnerID(ctx, sellerID.String())
		if err != nil {
			return nil, err
		}
		owner = v
	}

	// Tham số thứ ba là KHO, không phải chủ sở hữu — để rỗng rồi tự lọc.
	found, err := a.api.GetItemsBySKUs(ctx, []string{skuID.String()}, "")
	if err != nil {
		return nil, err
	}

	// Lọc theo CHỦ SỞ HỮU: một SKU có tồn kho của nhiều chủ cùng lúc, và
	// đó là lý do cái chợ tồn tại. Ghi vào bản ghi của người khác nghĩa là
	// cộng hàng cho nhà bán không liên quan.
	for i := range found[skuID.String()] {
		if found[skuID.String()][i].OwnerID == owner {
			return &found[skuID.String()][i], nil
		}
	}
	return nil, fmt.Errorf(
		"returns: không có bản ghi tồn kho cho SKU %s của chủ sở hữu %s",
		skuID, owner)
}

// RecordInspection chuyển hàng hoàn sang Available hoặc Damaged.
func (a *inventoryAdapter) RecordInspection(
	ctx context.Context, sellerID ids.ID, line domain.Lines,
) error {
	item, err := a.findRecord(ctx, line.SKUID, sellerID)
	if err != nil {
		return err
	}
	return a.api.ProcessReturnInspection(ctx, inventory.InspectionRequest{
		ItemID: item.ID, Quantity: line.Quantity,
		Passed: line.Inspection == domain.InspectionPassed,
		Reason: line.InspectionNote, PerformedBy: "returns",
		ReferenceID: line.ID.String(),
	})
}

// ---------------------------------------------------------------- payment

type paymentAdapter struct{ api payment.API }

var _ application.PaymentPort = (*paymentAdapter)(nil)

func (a *paymentAdapter) RecordRefund(
	ctx context.Context, in application.RefundInput,
) error {
	amount := func(m money.Money) payment.Amount {
		return payment.Amount{Value: m.Amount(), Currency: string(m.Currency())}
	}
	_, err := a.api.RecordRefund(ctx, payment.RefundRequest{
		OrderID:     in.OrderID.String(),
		OrderNumber: in.OrderNumber,
		RefundID:    in.ReturnID.String(),
		Amount:      amount(in.TotalRefund),

		SellerID:         in.SellerID.String(),
		SellerClawback:   amount(in.ReverseSellerPayable),
		PlatformClawback: amount(in.ReverseCommission),

		CreatedBy: "returns",
	})
	return err
}

func (a *paymentAdapter) RefundsPaidAt(
	ctx context.Context, returnIDs []string,
) (map[string]time.Time, error) {
	return a.api.RefundsPaidAt(ctx, returnIDs)
}

func toMoney(a order.Amount) (money.Money, error) {
	return money.New(a.Value, money.Currency(a.Currency))
}
