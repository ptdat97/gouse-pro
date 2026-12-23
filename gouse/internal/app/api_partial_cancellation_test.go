package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/fulfillment"
	"github.com/fashion-commerce/platform/internal/modules/identity"
	"github.com/fashion-commerce/platform/internal/platform/opsconfig"
)

// twoPackageOrder là một đơn hai nhà bán, mỗi nhà bán một gói.
type twoPackageOrder struct {
	id, phone string
	total     int64
	packages  []fulfillmentOrder
}

// placeTwoPackageOrder đặt đơn qua HTTP rồi phát event cho tới khi có hai gói.
func (a *apiTest) placeTwoPackageOrder(t *testing.T, method, couponCode string) twoPackageOrder {
	t.Helper()
	offerA, offerB := a.twoOffersDifferentSellers(t)
	if offerA == "" || offerB == "" {
		t.Fatal("không có đủ hai nhà bán bán được hàng")
	}
	for _, id := range []string{offerA, offerB} {
		if r := a.call(http.MethodPost, "/api/v1/cart/items",
			map[string]any{"offer_id": id, "quantity": 1}, idemKey()); r.code != http.StatusOK {
			t.Fatalf("thêm offer %s: HTTP %d — %s", id, r.code, r.raw)
		}
	}
	cart, _ := a.call(http.MethodGet, "/api/v1/cart", nil, nil).body["cart"].(map[string]any)
	cartID, _ := cart["id"].(string)

	suffix := ids.MustNew(ids.PrefixRequest).String()[25:30]
	o := twoPackageOrder{phone: "09005" + suffix}
	checkoutID := a.openCheckoutFromCart(t, cartID, newEmail("partial"+suffix), o.phone)
	if couponCode != "" {
		if r := a.call(http.MethodPost, "/api/v1/checkout/"+checkoutID+"/coupon",
			map[string]any{"code": couponCode}, idemKey()); r.code != http.StatusOK {
			t.Fatalf("áp mã: HTTP %d — %s", r.code, r.raw)
		}
	}
	res := a.call(http.MethodPost, "/api/v1/checkout/"+checkoutID+"/complete",
		map[string]any{"payment_method": method}, idemKey())
	if res.code != http.StatusOK && res.code != http.StatusCreated {
		t.Fatalf("hoàn tất phiên: HTTP %d — %s", res.code, res.raw)
	}
	ord, _ := res.body["order"].(map[string]any)
	o.id, _ = ord["id"].(string)
	total, _ := ord["total"].(map[string]any)
	amount, _ := total["amount"].(float64)
	o.total = int64(amount)
	a.emitEvent(t)

	rows, err := a.db.Pool().Query(context.Background(),
		`SELECT id, seller_id FROM fulfillment_order WHERE order_id = $1 ORDER BY fo_number`, o.id)
	if err != nil {
		t.Fatalf("đọc đơn thực hiện: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f fulfillmentOrder
		if err := rows.Scan(&f.id, &f.sellerID); err != nil {
			t.Fatalf("đọc đơn thực hiện: %v", err)
		}
		o.packages = append(o.packages, f)
	}
	if len(o.packages) != 2 {
		t.Fatalf("đơn có %d gói, cần 2", len(o.packages))
	}
	return o
}

// chargeShipping nâng ngưỡng để đơn thử CÓ phí vận chuyển.
//
// Hai món mẫu vượt ngưỡng miễn phí ship. Không nâng thì phí bằng 0 và mọi
// nhánh trả lại phí không bao giờ chạy — bài xanh mà không kiểm gì.
func (a *apiTest) chargeShipping(t *testing.T) {
	t.Helper()
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	if r := a.setConfig(t, admin, opsconfig.KeyFreeShippingThreshold, 100_000_000,
		"Nang nguong de don thu co phi van chuyen"); r.code != http.StatusOK {
		t.Fatalf("nâng ngưỡng: HTTP %d — %s", r.code, r.raw)
	}
}

// packagePrice là số khách trả cho MỘT gói: tiền hàng sau giảm và phí ship.
func (a *apiTest) packagePrice(t *testing.T, o twoPackageOrder, sellerID string) (lineID string, paid int64) {
	t.Helper()
	lineID, goods := a.lineOfSeller(t, o.id, sellerID)
	var fee int64
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT shipping_fee FROM "order" WHERE id = $1`, o.id).Scan(&fee); err != nil {
		t.Fatalf("đọc phí vận chuyển: %v", err)
	}
	if fee <= 0 {
		t.Fatal("đơn không có phí vận chuyển — bài này không kiểm được phép trả phí")
	}
	return lineID, goods + fee/2
}

func (a *apiTest) payOrder(t *testing.T, o twoPackageOrder) {
	t.Helper()
	if r := a.callPaymentWebhook(t, "cong-tt", map[string]any{
		"event_id": "evt_" + o.id, "event_type": "payment.succeeded",
		"data": map[string]any{
			"payment_intent_id": "pi_" + o.id, "amount": o.total, "currency": "VND",
			"metadata": map[string]any{"order_id": o.id},
		},
	}, paymentGatewaySecret); r.code != http.StatusOK {
		t.Fatalf("webhook thanh toán: HTTP %d — %s", r.code, r.raw)
	}
	a.emitEvent(t)
}

func (a *apiTest) deliverPackage(t *testing.T, fo fulfillmentOrder) {
	t.Helper()
	ctx, f := context.Background(), a.mods.fulfillment
	for _, step := range []func() error{
		func() error { return f.ConfirmFulfillment(ctx, fo.sellerID, fo.id) },
		func() error { return f.MarkPicking(ctx, fo.sellerID, fo.id) },
		func() error { return f.MarkPacked(ctx, fo.sellerID, fo.id) },
		func() error {
			return f.HandOverToCarrier(ctx, fulfillment.HandOverRequest{
				SellerID: fo.sellerID, FulfillmentID: fo.id,
				Provider: "ghn", TrackingNumber: "PC-" + fo.id[4:],
			})
		},
		func() error { return f.MarkDelivered(ctx, fo.sellerID, fo.id) },
	} {
		if err := step(); err != nil {
			t.Fatalf("giao gói %s: %v", fo.id, err)
		}
	}
	a.emitEvent(t)
}

func (a *apiTest) cancelPackage(t *testing.T, fo fulfillmentOrder) {
	t.Helper()
	if err := a.mods.fulfillment.CancelFulfillment(
		context.Background(), fo.sellerID, fo.id, "hết hàng trong kho"); err != nil {
		t.Fatalf("hủy gói: %v", err)
	}
	a.emitEvent(t)
}

// lineOfSeller trả mã dòng và số khách THỰC TRẢ cho dòng ấy.
func (a *apiTest) lineOfSeller(t *testing.T, orderID, sellerID string) (lineID string, paid int64) {
	t.Helper()
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT l.id, l.unit_price * l.quantity + COALESCE((
		         SELECT SUM(j.amount) FROM order_line_adjustment j
		          WHERE j.order_line_id = l.id), 0)
		  FROM order_line l WHERE l.order_id = $1 AND l.seller_id = $2`,
		orderID, sellerID).Scan(&lineID, &paid); err != nil {
		t.Fatalf("đọc dòng hàng: %v", err)
	}
	return lineID, paid
}

// creditBalance là số dư CÓ của một tài khoản trên các bút toán của tham chiếu.
func (a *apiTest) creditBalance(t *testing.T, account, ownerID string, references ...string) int64 {
	t.Helper()
	var v int64
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT COALESCE(SUM(CASE WHEN l.direction = 'CREDIT'
		                         THEN l.amount ELSE -l.amount END), 0)
		  FROM ledger_line l JOIN ledger_entry e ON e.id = l.entry_id
		 WHERE e.reference_id = ANY($1) AND l.account_type = $2
		   AND ($3 = '' OR l.account_owner_id = $3)`,
		references, account, ownerID).Scan(&v); err != nil {
		t.Fatalf("đọc số dư %s: %v", account, err)
	}
	return v
}

func (a *apiTest) requireNoStuckEvents(t *testing.T, orderID string) {
	t.Helper()
	if n := a.countRows("event_outbox",
		"last_error IS NOT NULL AND last_error <> '' AND payload::text LIKE '%' || $1 || '%'",
		orderID); n != 0 {
		var msg string
		_ = a.db.Pool().QueryRow(context.Background(), `
			SELECT event_type || ': ' || last_error FROM event_outbox
			 WHERE last_error <> '' AND payload::text LIKE '%' || $1 || '%' LIMIT 1`,
			orderID).Scan(&msg)
		t.Fatalf("%d event của đơn bị lỗi — %s", n, msg)
	}
}

func (a *apiTest) returnLine(o twoPackageOrder, lineID string) reply {
	return a.call(http.MethodPost, "/api/v1/orders/"+o.id+"/returns", map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "SIZE_TOO_SMALL",
		}},
	}, merge(idemKey(), map[string]string{"X-Guest-Phone": o.phone}))
}

// TestACODOrderClosesWhenTheOtherPackageIsCancelled — P3-96.
//
// Trước đây đơn này kẹt ở PARTIALLY_DELIVERED: không mốc giao, không thu COD,
// không trả hàng được, và khoản phải thu treo mãi.
func TestACODOrderClosesWhenTheOtherPackageIsCancelled(t *testing.T) {
	for name, cancelFirst := range map[string]bool{
		"hủy trước rồi giao": true, "giao trước rồi hủy": false,
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPITest(t)
			a.chargeShipping(t)
			o := a.placeTwoPackageOrder(t, "COD", "")
			kept, dropped := o.packages[0], o.packages[1]
			if cancelFirst {
				a.cancelPackage(t, dropped)
				a.deliverPackage(t, kept)
			} else {
				a.deliverPackage(t, kept)
				a.cancelPackage(t, dropped)
			}
			a.requireNoStuckEvents(t, o.id)

			var status string
			var hasDeliveredAt bool
			if err := a.db.Pool().QueryRow(context.Background(),
				`SELECT status, delivered_at IS NOT NULL FROM "order" WHERE id = $1`,
				o.id).Scan(&status, &hasDeliveredAt); err != nil {
				t.Fatalf("đọc đơn: %v", err)
			}
			if status != "DELIVERED" || !hasDeliveredAt {
				t.Errorf("trạng thái %s, có mốc giao = %v", status, hasDeliveredAt)
			}

			keptLine, _ := a.lineOfSeller(t, o.id, kept.sellerID)
			droppedLine, droppedPaid := a.packagePrice(t, o, dropped.sellerID)
			cash, receivable := a.ledgerBalance(t, o.id)
			if cash != o.total-droppedPaid || receivable != 0 {
				t.Errorf("tiền mặt %d (cần %d), phải thu %d (cần 0)",
					cash, o.total-droppedPaid, receivable)
			}
			if v := a.creditBalance(t, "SELLER_AVAILABLE", dropped.sellerID, o.id) +
				a.creditBalance(t, "SELLER_PAYABLE", dropped.sellerID, o.id); v != 0 {
				t.Errorf("nhà bán không giao vẫn được ghi có %d", v)
			}
			if n := a.countRows("refund_request", "order_id = $1", o.id); n != 0 {
				t.Errorf("COD chưa thu món bị hủy mà có %d yêu cầu hoàn tiền", n)
			}

			if r := a.returnLine(o, droppedLine); r.code != http.StatusConflict {
				t.Errorf("xin trả món chưa từng nhận: HTTP %d, cần 409 — %s", r.code, r.raw)
			}
			if r := a.returnLine(o, keptLine); r.code != http.StatusCreated {
				t.Errorf("xin trả món đã nhận: HTTP %d, cần 201 — %s", r.code, r.raw)
			}
		})
	}
}

// TestAPrepaidCancellationWaitsForApproval — tiền KHÔNG tự hoàn (quyết 23/12/2026).
func TestAPrepaidCancellationWaitsForApproval(t *testing.T) {
	for name, coupon := range map[string]string{
		"không giảm giá": "", "có mã giảm giá": "PARTIALCANCEL10",
	} {
		t.Run(name, func(t *testing.T) {
			a := newAPITest(t)
			if coupon != "" {
				a.buildCoupon(t, coupon, 1000)
			}
			a.chargeShipping(t)
			o := a.placeTwoPackageOrder(t, "CARD", coupon)
			a.payOrder(t, o)
			dropped := o.packages[1]
			_, want := a.packagePrice(t, o, dropped.sellerID)
			a.cancelPackage(t, dropped)
			a.requireNoStuckEvents(t, o.id)

			var id, status string
			var amount int64
			if err := a.db.Pool().QueryRow(context.Background(),
				`SELECT id, status, amount FROM refund_request WHERE order_id = $1`,
				o.id).Scan(&id, &status, &amount); err != nil {
				t.Fatalf("khách đã trả tiền mà không có yêu cầu hoàn: %v", err)
			}
			if status != "PENDING" || amount != want {
				t.Errorf("yêu cầu %s %d, cần PENDING %d", status, amount, want)
			}
			if _, receivable := a.ledgerBalance(t, o.id); receivable != -want {
				t.Errorf("phải thu %d, cần %d (khách đang dư)", receivable, -want)
			}
			if v := a.creditBalance(t, "CUSTOMER_REFUND_PAYABLE", "", o.id, id); v != 0 {
				t.Errorf("ghi phải hoàn %d TRƯỚC khi có người duyệt", v)
			}
			if v := a.creditBalance(t, "SELLER_AVAILABLE", dropped.sellerID, o.id) +
				a.creditBalance(t, "SELLER_PAYABLE", dropped.sellerID, o.id); v != 0 {
				t.Errorf("nhà bán không giao còn số dư %d", v)
			}

			path := "/api/v1/admin/refund-requests/" + id + "/approve"
			good := map[string]any{"reason": "Nhà bán hết hàng, khách đã thanh toán đủ"}
			support := a.createAccountWithRole(t, identity.RoleOpsSupport)
			finance, financeID := a.createAccountWithRoleAndID(t, identity.RoleOpsFinance)

			if r := a.call(http.MethodPost, path, good,
				merge(idemKey(), bearer(support))); r.code != http.StatusForbidden {
				t.Errorf("OPS_SUPPORT duyệt được: HTTP %d", r.code)
			}
			if r := a.call(http.MethodPost, path, map[string]any{"reason": "ok"},
				merge(idemKey(), bearer(finance))); r.code != http.StatusBadRequest {
				t.Errorf("lý do ngắn: HTTP %d, cần 400 — %s", r.code, r.raw)
			}
			if n := a.countRows("refund_request", "id = $1 AND status = 'PENDING'", id); n != 1 {
				t.Fatal("lần duyệt bị từ chối vẫn đổi trạng thái yêu cầu")
			}

			list := a.call(http.MethodGet, "/api/v1/admin/refund-requests?status=PENDING&limit=100",
				nil, bearer(finance))
			found := false
			data, _ := list.body["data"].([]any)
			for _, x := range data {
				m, _ := x.(map[string]any)
				found = found || m["id"] == id
			}
			if list.code != http.StatusOK || !found {
				t.Errorf("danh sách chờ duyệt không có yêu cầu: HTTP %d — %s", list.code, list.raw)
			}

			if r := a.call(http.MethodPost, path, good,
				merge(idemKey(), bearer(finance))); r.code != http.StatusOK {
				t.Fatalf("duyệt: HTTP %d — %s", r.code, r.raw)
			}
			if v := a.creditBalance(t, "CUSTOMER_REFUND_PAYABLE", "", o.id, id); v != want {
				t.Errorf("phải hoàn khách %d, cần %d", v, want)
			}
			if v := a.creditBalance(t, "ACCOUNTS_RECEIVABLE", "", o.id, id); v != 0 {
				t.Errorf("phải thu còn lệch %d sau khi duyệt", v)
			}
			if n := a.countRows("audit_log",
				"action = 'refund.approve' AND resource_id = $1 AND actor_id = $2",
				id, financeID); n != 1 {
				t.Errorf("có %d vết kiểm toán, cần 1", n)
			}
			if r := a.call(http.MethodPost, path, good,
				merge(idemKey(), bearer(finance))); r.code != http.StatusConflict {
				t.Errorf("duyệt lần hai: HTTP %d, cần 409", r.code)
			}
		})
	}
}

// TestEveryPackageCancelledRefundsTheWholePayment — gồm cả phí vận chuyển.
func TestEveryPackageCancelledRefundsTheWholePayment(t *testing.T) {
	a := newAPITest(t)
	const coupon = "PARTIALCANCELALL"
	a.buildCoupon(t, coupon, 1000)
	a.chargeShipping(t)
	o := a.placeTwoPackageOrder(t, "CARD", coupon)
	a.payOrder(t, o)
	a.cancelPackage(t, o.packages[0])
	a.cancelPackage(t, o.packages[1])
	a.requireNoStuckEvents(t, o.id)

	var refund int64
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT COALESCE(SUM(amount), 0) FROM refund_request WHERE order_id = $1`,
		o.id).Scan(&refund); err != nil {
		t.Fatalf("đọc yêu cầu hoàn: %v", err)
	}
	if refund != o.total {
		t.Errorf("hoàn %d, khách đã trả %d", refund, o.total)
	}
	if _, receivable := a.ledgerBalance(t, o.id); receivable != -o.total {
		t.Errorf("phải thu %d, cần %d", receivable, -o.total)
	}
	if v := a.creditBalance(t, "PLATFORM_REVENUE", "", o.id); v != 0 {
		t.Errorf("nền tảng còn doanh thu %d trên đơn không giao gì", v)
	}
}

// TestAReplayedCancellationRefundsOnce — event giao ÍT NHẤT một lần.
func TestAReplayedCancellationRefundsOnce(t *testing.T) {
	a := newAPITest(t)
	o := a.placeTwoPackageOrder(t, "CARD", "")
	a.payOrder(t, o)
	a.cancelPackage(t, o.packages[1])
	entries := a.countRows("ledger_entry", "reference_id = $1", o.id)

	// Tiến độ: xóa cả dấu đã xử lý, vì bước kế tiếp của gói kia phát lại đúng
	// tiến độ ấy dưới một mã event MỚI — miền đơn hàng phải tự chịu được.
	if _, err := a.db.Pool().Exec(context.Background(), `
		DELETE FROM event_processed WHERE event_id IN (
		    SELECT event_id FROM event_outbox
		     WHERE event_type = 'fulfillment.progress_changed'
		       AND payload::text LIKE '%' || $1 || '%')`, o.id); err != nil {
		t.Fatalf("xóa dấu đã xử lý: %v", err)
	}
	tag, err := a.db.Pool().Exec(context.Background(), `
		UPDATE event_outbox SET published_at = NULL, attempts = 0
		 WHERE event_type IN ('fulfillment.progress_changed', 'order.line_cancelled')
		   AND payload::text LIKE '%' || $1 || '%'`, o.id)
	if err != nil || tag.RowsAffected() < 2 {
		t.Fatalf("phát lại event: %d dòng, %v", tag.RowsAffected(), err)
	}
	if n := a.emitEvent(t); n < 2 {
		t.Fatalf("chỉ phát lại %d event — bài này không kiểm được gì", n)
	}
	a.requireNoStuckEvents(t, o.id)
	if n := a.countRows("ledger_entry", "reference_id = $1", o.id); n != entries {
		t.Errorf("phát lại làm số bút toán đổi %d → %d", entries, n)
	}
	if n := a.countRows("refund_request", "order_id = $1", o.id); n != 1 {
		t.Errorf("có %d yêu cầu hoàn tiền, cần 1", n)
	}
}

// TestTwoApproversAtOncePostOneRefund — hai người bấm Duyệt cùng lúc, mỗi
// người một Idempotency-Key, nên khóa idempotency không cứu được.
func TestTwoApproversAtOncePostOneRefund(t *testing.T) {
	a := newAPITest(t)
	o := a.placeTwoPackageOrder(t, "CARD", "")
	a.payOrder(t, o)
	a.cancelPackage(t, o.packages[1])
	var id string
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT id FROM refund_request WHERE order_id = $1`, o.id).Scan(&id); err != nil {
		t.Fatalf("đọc yêu cầu hoàn: %v", err)
	}
	finance := a.createAccountWithRole(t, identity.RoleOpsFinance)

	approved := 0
	for _, r := range a.callInParallelWithHeader(8, http.MethodPost,
		"/api/v1/admin/refund-requests/"+id+"/approve",
		map[string]any{"reason": "Nhà bán hết hàng, khách đã thanh toán đủ"},
		bearer(finance)) {
		switch r.code {
		case http.StatusOK:
			approved++
		case http.StatusConflict:
		default:
			t.Errorf("HTTP %d — %s", r.code, r.raw)
		}
	}
	if n := a.countRows("ledger_entry", "reference_id = $1", id); approved != 1 || n != 1 {
		t.Errorf("%d lượt duyệt thành công, %d bút toán — cần đúng 1 và 1", approved, n)
	}
}
