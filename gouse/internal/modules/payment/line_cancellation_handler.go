package payment

import (
	"context"
	"fmt"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/modules/payment/application"
	"github.com/fashion-commerce/platform/internal/platform/eventbus"
)

// ReverseSaleOnLinesCancelled nghe order.line_cancelled.
//
// Thiếu bên nhận này thì khi một nhà bán không giao, sổ cái vẫn nói nền tảng nợ
// họ tiền hàng, và khách đã trả tiền không có ai hoàn (P3-96).
type ReverseSaleOnLinesCancelled struct {
	module *Module
}

func NewLineCancellationHandler(m *Module) *ReverseSaleOnLinesCancelled {
	return &ReverseSaleOnLinesCancelled{module: m}
}

var _ eventbus.Handler = (*ReverseSaleOnLinesCancelled)(nil)

func (h *ReverseSaleOnLinesCancelled) Name() string {
	return "payment.reverse_sale_on_lines_cancelled"
}

func (h *ReverseSaleOnLinesCancelled) EventTypes() []string {
	return []string{eventbus.TypeOrderLineCancelled}
}

type linesCancelledPayload struct {
	OrderID     string `json:"order_id"`
	OrderNumber string `json:"order_number"`
	SellerID    string `json:"seller_id"`
	Gross       int64  `json:"gross_amount"`
	Discount    int64  `json:"discount_amount"`
	ShippingFee int64  `json:"shipping_amount"`
	RefundDue   int64  `json:"refund_amount"`
	Currency    string `json:"currency"`
}

func (h *ReverseSaleOnLinesCancelled) Handle(ctx context.Context, e eventbus.Event) error {
	var p linesCancelledPayload
	if err := e.Unmarshal(&p); err != nil {
		return fmt.Errorf("payment: đọc dữ liệu event order.line_cancelled: %w", err)
	}

	orderID, err := ids.Parse(p.OrderID, ids.PrefixOrder)
	if err != nil {
		return ErrInvalidID
	}
	sellerID, err := ids.Parse(p.SellerID, ids.PrefixSeller)
	if err != nil {
		return ErrInvalidID
	}

	in := application.LineCancellationInput{
		OrderID: orderID, OrderNumber: p.OrderNumber, SellerID: sellerID,
		CreatedBy: h.Name(),
	}
	for _, f := range []struct {
		dst    *money.Money
		amount int64
	}{
		{&in.Gross, p.Gross}, {&in.Discount, p.Discount},
		{&in.ShippingFee, p.ShippingFee}, {&in.RefundDue, p.RefundDue},
	} {
		if *f.dst, err = money.New(f.amount, money.Currency(p.Currency)); err != nil {
			return fmt.Errorf("payment: số tiền của order.line_cancelled: %w", err)
		}
	}
	return h.module.RecordLineCancellationInEventTx(ctx, in)
}
