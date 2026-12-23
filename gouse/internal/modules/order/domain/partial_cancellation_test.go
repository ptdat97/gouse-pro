package domain_test

import (
	"testing"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/modules/order/domain"
)

// twoSellerOrder dựng đơn hai nhà bán: 300.000đ và 200.000đ, phí ship 30.000đ,
// giảm 50.000đ phân bổ 30.000đ / 20.000đ.
func twoSellerOrder(t *testing.T) (*domain.Order, *domain.Line, *domain.Line) {
	t.Helper()
	first := newLine(t, ids.MustNew(ids.PrefixSeller), 300_000, 1, 1000)
	second := newLine(t, ids.MustNew(ids.PrefixSeller), 200_000, 1, 1000)
	for l, amount := range map[*domain.Line]int64{first: -30_000, second: -20_000} {
		if err := l.AddAdjustment(domain.Adjustment{
			Type: domain.AdjustmentPromotion, Label: "Mã giảm 10%", Amount: vnd(amount),
			CostBearer: domain.BearerSeller,
		}, testNow); err != nil {
			t.Fatalf("AddAdjustment: %v", err)
		}
	}
	o, err := domain.NewOrder(domain.NewOrderParams{
		OrderNumber: "FC-2026-08-009999", CustomerID: ids.MustNew(ids.PrefixCustomer),
		Lines:       []*domain.Line{first, second},
		ShippingFee: vnd(30_000), DiscountAmount: vnd(50_000),
		IdempotencyKey: ids.MustNew(ids.PrefixRequest).String(), Now: testNow,
	})
	if err != nil {
		t.Fatalf("NewOrder: %v", err)
	}
	return o, first, second
}

func wantMoney(t *testing.T, what string, got money.Money, want int64) {
	t.Helper()
	if got.Amount() != want {
		t.Errorf("%s = %d, cần %d", what, got.Amount(), want)
	}
}

func TestCancellingOnePackageRefundsWhatWasActuallyPaidForIt(t *testing.T) {
	o, _, second := twoSellerOrder(t)
	if err := o.MarkPaid(testNow); err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}

	c, ok := o.CancelUnfulfilledLines([]ids.ID{second.ID()}, testNow)
	if !ok {
		t.Fatal("dòng còn hiệu lực mà không hủy được")
	}
	wantMoney(t, "Gross", c.Gross, 200_000)
	wantMoney(t, "Discount", c.Discount, 20_000)
	// Phí ship thu theo TỪNG gói: gói không đi thì trả lại phần của nó.
	wantMoney(t, "ShippingFee", c.ShippingFee, 15_000)
	wantMoney(t, "RefundDue", c.RefundDue, 195_000)
	// Món còn lại giữ nguyên giá đã giảm của nó, không gánh khoản giảm kia.
	wantMoney(t, "Total", o.Total(), 300_000-30_000+15_000)

	if _, again := o.CancelUnfulfilledLines([]ids.ID{second.ID()}, testNow); again {
		t.Error("tiến độ phát lại hủy cùng một dòng lần thứ hai — sẽ hoàn tiền hai lần")
	}
}

func TestAllPackagesCancelledOneByOneRefundsEverythingPaid(t *testing.T) {
	o, first, second := twoSellerOrder(t)
	paid := o.Total().Amount()
	if err := o.MarkPaid(testNow); err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}
	a, _ := o.CancelUnfulfilledLines([]ids.ID{second.ID()}, testNow)
	b, _ := o.CancelUnfulfilledLines([]ids.ID{first.ID()}, testNow)
	if got := a.RefundDue.Amount() + b.RefundDue.Amount(); got != paid {
		t.Errorf("hoàn tổng %d, khách đã trả %d", got, paid)
	}
	wantMoney(t, "Discount của gói cuối", b.Discount, 30_000)
}

func TestAnUnpaidOrderOwesNoRefund(t *testing.T) {
	o, _, second := twoSellerOrder(t)
	c, _ := o.CancelUnfulfilledLines([]ids.ID{second.ID()}, testNow)
	wantMoney(t, "RefundDue", c.RefundDue, 0)
}

func TestTheOrderIsDeliveredOnceEveryRemainingPackageArrived(t *testing.T) {
	progress := []domain.FulfillmentProgress{
		{Delivered: true, Shipped: true}, {Cancelled: true},
	}

	t.Run("dòng của gói hủy đã hủy", func(t *testing.T) {
		o, _, second := twoSellerOrder(t)
		_ = o.MarkPaid(testNow)
		o.CancelUnfulfilledLines([]ids.ID{second.ID()}, testNow)
		at := testNow.Add(time.Hour)
		o.RecalculateStatus(progress, at)
		if o.Status() != domain.StatusDelivered || !o.DeliveredAt().Equal(at) {
			t.Errorf("trạng thái %s, mốc giao %v — hạn đổi trả không bao giờ bắt đầu",
				o.Status(), o.DeliveredAt())
		}
	})

	t.Run("event cũ không mang mã dòng", func(t *testing.T) {
		o, _, _ := twoSellerOrder(t)
		_ = o.MarkPaid(testNow)
		o.RecalculateStatus(progress, testNow)
		if o.Status() == domain.StatusDelivered {
			t.Error("đơn thành DELIVERED khi món không giao vẫn còn hiệu lực")
		}
	})
}

// prepaidOrder dựng đơn trả thẻ ba nhà bán với phí ship KHÔNG chia hết cho ba.
func prepaidOrder(t *testing.T) (*domain.Order, []*domain.Line) {
	t.Helper()
	lines := []*domain.Line{
		newLine(t, ids.MustNew(ids.PrefixSeller), 100_000, 1, 1000),
		newLine(t, ids.MustNew(ids.PrefixSeller), 200_000, 1, 1000),
		newLine(t, ids.MustNew(ids.PrefixSeller), 300_000, 1, 1000),
	}
	o, err := domain.NewOrder(domain.NewOrderParams{
		OrderNumber: "FC-2026-08-008888", CustomerID: ids.MustNew(ids.PrefixCustomer),
		Lines: lines, ShippingFee: vnd(10_000),
		PaymentMethod:  domain.PaymentMethodCard,
		IdempotencyKey: ids.MustNew(ids.PrefixRequest).String(), Now: testNow,
	})
	if err != nil {
		t.Fatalf("NewOrder: %v", err)
	}
	return o, lines
}

// Hoàn trước hay sau khi trả tiền phải ra CÙNG con số, không lệch một đồng.
func TestRefundsAtPaymentAddUpToTheOverpayment(t *testing.T) {
	o, lines := prepaidOrder(t)
	o.CancelUnfulfilledLines([]ids.ID{lines[0].ID()}, testNow)
	o.CancelUnfulfilledLines([]ids.ID{lines[1].ID()}, testNow)
	if err := o.MarkPaid(testNow); err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}
	refunds := o.RefundsOwedAtPayment()
	if len(refunds) != 2 {
		t.Fatalf("%d khoản hoàn, cần 2", len(refunds))
	}
	var sum int64
	for _, r := range refunds {
		sum += r.Amount.Amount()
	}
	if want := o.PlacedTotal().Amount() - o.Total().Amount(); sum != want {
		t.Errorf("tổng hoàn %d, khách trả thừa %d", sum, want)
	}
}

func TestOnlyPrepaidOrdersAcceptMoneyAfterCancellation(t *testing.T) {
	prepaid, _ := prepaidOrder(t)
	_ = prepaid.Cancel(testNow)
	if err := prepaid.MarkPaid(testNow); err != nil {
		t.Errorf("đơn trả trước đã hủy từ chối tiền đã về: %v", err)
	}
	if prepaid.Status() != domain.StatusCancelled {
		t.Errorf("tiền về làm đơn đã hủy sống lại: %s", prepaid.Status())
	}
	if err := prepaid.MarkPaid(testNow); err == nil {
		t.Error("ghi nhận thu tiền LẦN HAI — sẽ mở yêu cầu hoàn lần hai")
	}

	// Không có phương thức thanh toán thì không cổng nào đang chờ thu.
	other := newOrder(t, newLine(t, ids.MustNew(ids.PrefixSeller), 100_000, 1, 1000))
	_ = other.Cancel(testNow)
	if err := other.MarkPaid(testNow); err == nil {
		t.Error("đơn không trả trước đã hủy mà vẫn nhận tiền")
	}
}

// Các gói của đơn đã hủy được hủy LẦN LƯỢT; trạng thái không được lùi.
func TestAWholeCancellationDoesNotRegressWhilePackagesClose(t *testing.T) {
	o, _ := prepaidOrder(t)
	_ = o.Cancel(testNow)
	o.RecalculateStatus([]domain.FulfillmentProgress{{Cancelled: true}, {}, {}}, testNow)
	if o.Status() != domain.StatusCancelled {
		t.Errorf("trạng thái lùi về %s", o.Status())
	}
}

// Khoản giảm CHƯA phân bổ xuống dòng: cộng giá từng dòng sẽ hoàn NHIỀU hơn số
// khách đã trả, đúng bằng khoản giảm ấy.
func TestRefundsNeverExceedThePaymentWhenDiscountIsUnallocated(t *testing.T) {
	lines := []*domain.Line{
		newLine(t, ids.MustNew(ids.PrefixSeller), 100_000, 1, 1000),
		newLine(t, ids.MustNew(ids.PrefixSeller), 200_000, 1, 1000),
	}
	o, err := domain.NewOrder(domain.NewOrderParams{
		OrderNumber: "FC-2026-08-007777", CustomerID: ids.MustNew(ids.PrefixCustomer),
		Lines: lines, DiscountAmount: vnd(50_000),
		PaymentMethod:  domain.PaymentMethodCard,
		IdempotencyKey: ids.MustNew(ids.PrefixRequest).String(), Now: testNow,
	})
	if err != nil {
		t.Fatalf("NewOrder: %v", err)
	}
	_ = o.Cancel(testNow)
	if err := o.MarkPaid(testNow); err != nil {
		t.Fatalf("MarkPaid: %v", err)
	}
	var sum int64
	for _, r := range o.RefundsOwedAtPayment() {
		sum += r.Amount.Amount()
	}
	if sum != 250_000 {
		t.Errorf("hoàn %d, khách chỉ trả 250000", sum)
	}
}
