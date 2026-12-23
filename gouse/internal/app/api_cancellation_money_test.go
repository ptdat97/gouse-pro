package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/fashion-commerce/platform/internal/modules/identity"
)

// Bộ kiểm P3-97: tiền của đơn bị hủy, ở mọi thứ tự giữa HỦY và TRẢ TIỀN.
//
// Bất biến chung cho cả ba bài: tiền mặt đã thu − phần còn được giao = tổng
// yêu cầu hoàn đang chờ duyệt, và không đồng nào tự hoàn.

func (a *apiTest) cancelOrderAsCustomer(t *testing.T, o twoPackageOrder) {
	t.Helper()
	if r := a.call(http.MethodPost, "/api/v1/orders/"+o.id+"/cancel",
		map[string]any{"reason": "CHANGED_MIND"},
		merge(idemKey(), map[string]string{"X-Guest-Phone": o.phone})); r.code != http.StatusOK {
		t.Fatalf("khách hủy đơn: HTTP %d — %s", r.code, r.raw)
	}
	a.emitEvent(t)
}

func (a *apiTest) cancelOrderAsAdmin(t *testing.T, o twoPackageOrder) {
	t.Helper()
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	if r := a.call(http.MethodPost, "/api/v1/admin/orders/"+o.id+"/cancel",
		map[string]any{"reason": "Khách gọi tổng đài yêu cầu hủy đơn này"},
		merge(idemKey(), bearer(admin))); r.code != http.StatusOK {
		t.Fatalf("quản trị viên hủy đơn: HTTP %d — %s", r.code, r.raw)
	}
	a.emitEvent(t)
}

func (a *apiTest) orderStatusOf(t *testing.T, orderID string) (status string, paid bool) {
	t.Helper()
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT status, paid_at IS NOT NULL FROM "order" WHERE id = $1`,
		orderID).Scan(&status, &paid); err != nil {
		t.Fatalf("đọc đơn: %v", err)
	}
	return status, paid
}

// requireMoney kiểm tiền mặt, số chờ hoàn, và rằng sổ cái khớp hai con số ấy.
func (a *apiTest) requireMoney(t *testing.T, o twoPackageOrder, wantCash, wantRefund int64) {
	t.Helper()
	a.requireNoStuckEvents(t, o.id)
	var refund, approved int64
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(SUM(amount), 0), COUNT(*) FILTER (WHERE status <> 'PENDING')
		  FROM refund_request WHERE order_id = $1`, o.id).Scan(&refund, &approved); err != nil {
		t.Fatalf("đọc yêu cầu hoàn: %v", err)
	}
	if refund != wantRefund {
		t.Errorf("chờ hoàn %d, cần %d", refund, wantRefund)
	}
	if approved != 0 {
		t.Errorf("%d yêu cầu tự được duyệt — hoàn tiền phải có người ký", approved)
	}
	cash, receivable := a.ledgerBalance(t, o.id)
	if cash != wantCash || receivable != -wantRefund {
		t.Errorf("tiền mặt %d (cần %d), phải thu %d (cần %d)",
			cash, wantCash, receivable, -wantRefund)
	}
}

func (a *apiTest) requireNoRevenue(t *testing.T, o twoPackageOrder) {
	t.Helper()
	for _, account := range []string{"SELLER_PAYABLE", "SELLER_AVAILABLE", "PLATFORM_REVENUE"} {
		if v := a.creditBalance(t, account, "", o.id); v != 0 {
			t.Errorf("đơn đã hủy còn %s = %d", account, v)
		}
	}
}

func TestCancellingAPaidOrderOpensRefundsForTheWholePayment(t *testing.T) {
	for name, cancel := range map[string]func(*apiTest, *testing.T, twoPackageOrder){
		"khách hủy":         (*apiTest).cancelOrderAsCustomer,
		"quản trị viên hủy": (*apiTest).cancelOrderAsAdmin,
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPITest(t)
			coupon := map[string]string{
				"khách hủy": "WHOLECANCELA", "quản trị viên hủy": "WHOLECANCELB"}[name]
			a.buildCoupon(t, coupon, 1000)
			a.chargeShipping(t)
			o := a.placeTwoPackageOrder(t, "CARD", coupon)
			a.payOrder(t, o)
			cancel(a, t, o)

			a.requireMoney(t, o, o.total, o.total)
			a.requireNoRevenue(t, o)
			if status, _ := a.orderStatusOf(t, o.id); status != "CANCELLED" {
				t.Errorf("trạng thái %s, cần CANCELLED", status)
			}
		})
	}
}

func TestCancellingAnUnpaidOrderClearsTheReceivable(t *testing.T) {
	for _, method := range []string{"COD", "CARD"} {
		t.Run(method, func(t *testing.T) {
			a := newAPITest(t)
			a.chargeShipping(t)
			o := a.placeTwoPackageOrder(t, method, "")
			a.cancelOrderAsCustomer(t, o)
			a.requireMoney(t, o, 0, 0)
			a.requireNoRevenue(t, o)
		})
	}
}

// Khách đang ở trang của cổng thanh toán thì đơn bị hủy; tiền vẫn về.
func TestMoneyArrivingAfterCancellationIsRecordedAndRefundable(t *testing.T) {
	a := newAPITest(t)
	a.chargeShipping(t)
	o := a.placeTwoPackageOrder(t, "CARD", "")
	a.cancelOrderAsCustomer(t, o)
	a.payOrder(t, o)

	status, paid := a.orderStatusOf(t, o.id)
	if status != "CANCELLED" || !paid {
		t.Errorf("trạng thái %s, đã ghi nhận tiền = %v — cần CANCELLED, true", status, paid)
	}
	a.requireMoney(t, o, o.total, o.total)
	a.requireNoRevenue(t, o)
}

func TestAPackageCancelledBeforePaymentKeepsTheOrderPayable(t *testing.T) {
	a := newAPITest(t)
	a.buildCoupon(t, "BEFOREPAYMENT", 1000)
	a.chargeShipping(t)
	o := a.placeTwoPackageOrder(t, "CARD", "BEFOREPAYMENT")
	kept, dropped := o.packages[0], o.packages[1]
	a.cancelPackage(t, dropped)

	if status, _ := a.orderStatusOf(t, o.id); status != "PENDING_PAYMENT" {
		t.Fatalf("trạng thái %s — khách chưa trả tiền mà đường trả đã đóng", status)
	}
	_, want := a.packagePrice(t, o, dropped.sellerID)
	a.payOrder(t, o)
	a.requireMoney(t, o, o.total, want)

	// Gói còn lại phải được MỞ KHÓA: khách đã trả tiền cho nó.
	a.deliverPackage(t, kept)
	if status, _ := a.orderStatusOf(t, o.id); status != "DELIVERED" {
		t.Errorf("trạng thái %s sau khi giao gói còn lại, cần DELIVERED", status)
	}
	a.requireMoney(t, o, o.total, want)
}

// Mọi nhà bán lần lượt bỏ cuộc trước khi khách trả tiền.
func TestMoneyArrivingAfterEveryPackageWasDroppedIsRefundable(t *testing.T) {
	a := newAPITest(t)
	a.chargeShipping(t)
	o := a.placeTwoPackageOrder(t, "CARD", "")
	a.cancelPackage(t, o.packages[0])
	a.cancelPackage(t, o.packages[1])
	a.payOrder(t, o)
	a.requireMoney(t, o, o.total, o.total)
	a.requireNoRevenue(t, o)
}
