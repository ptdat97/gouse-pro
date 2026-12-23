package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/fashion-commerce/platform/internal/modules/identity"
)

// Tiền RỜI nền tảng phải vào sổ cái — P3-100.
//
// Tới 23/12/2026 cả hai đường tiền ra đều dừng trước sổ: đợt đối soát `PAID`
// chỉ đổi trạng thái, còn hoàn tiền khách không có bước ghi nhận đã chuyển.

const paidReason = "Đã chuyển khoản, mã giao dịch FT26357000123"

// TestPayingASettlementLowersTheSellersAvailableBalance.
func TestPayingASettlementLowersTheSellersAvailableBalance(t *testing.T) {
	a := newAPITest(t)
	id, seller := a.settlementDraft(t)
	finance := a.createAccountWithRole(t, identity.RoleOpsFinance)

	available := func() float64 {
		_, v := a.sellerBalance(t, seller.token)
		return v
	}
	var net int64
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT net_amount FROM settlement WHERE id = $1`, id).Scan(&net); err != nil {
		t.Fatalf("đọc đợt: %v", err)
	}
	before := available()

	sign := func(step string) {
		if r := a.call(http.MethodPost, "/api/v1/admin/settlements/"+id+"/"+step,
			map[string]any{"reason": paidReason},
			merge(idemKey(), bearer(finance))); r.code != http.StatusOK {
			t.Fatalf("%s: HTTP %d — %s", step, r.code, r.raw)
		}
	}
	sign("confirm")
	if v := available(); v != before {
		t.Errorf("mới CHỐT mà số dư đã đổi %v → %v", before, v)
	}
	sign("mark-paid")
	if v := available(); v != before-float64(net) {
		t.Errorf("đã trả %d mà số dư rút được %v → %v", net, before, v)
	}
	if v := a.creditBalance(t, "PLATFORM_CASH", "", id); v != net {
		t.Errorf("tiền mặt giảm %d, cần %d", v, net)
	}
}

// pendingRefund dựng một yêu cầu hoàn tiền đang chờ duyệt.
func (a *apiTest) pendingRefund(t *testing.T) (id, orderID string, amount int64) {
	t.Helper()
	o := a.placeTwoPackageOrder(t, "CARD", "")
	a.payOrder(t, o)
	a.cancelPackage(t, o.packages[1])
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT id, amount FROM refund_request WHERE order_id = $1`,
		o.id).Scan(&id, &amount); err != nil {
		t.Fatalf("đọc yêu cầu hoàn: %v", err)
	}
	return id, o.id, amount
}

// TestARefundClosesOnlyWhenTheMoneyIsSent.
func TestARefundClosesOnlyWhenTheMoneyIsSent(t *testing.T) {
	a := newAPITest(t)
	id, orderID, amount := a.pendingRefund(t)
	finance, financeID := a.createAccountWithRoleAndID(t, identity.RoleOpsFinance)
	support := a.createAccountWithRole(t, identity.RoleOpsSupport)
	sign := func(step, token, reason string) reply {
		return a.call(http.MethodPost, "/api/v1/admin/refund-requests/"+id+"/"+step,
			map[string]any{"reason": reason}, merge(idemKey(), bearer(token)))
	}
	owed := func() int64 {
		return a.creditBalance(t, "CUSTOMER_REFUND_PAYABLE", orderID, id)
	}

	requireError(t, sign("mark-paid", finance, paidReason), http.StatusConflict, "CONFLICT")
	if r := sign("approve", finance, paidReason); r.code != http.StatusOK {
		t.Fatalf("duyệt: HTTP %d — %s", r.code, r.raw)
	}
	if r := sign("mark-paid", support, paidReason); r.code != http.StatusForbidden {
		t.Errorf("OPS_SUPPORT ghi nhận chuyển tiền được: HTTP %d", r.code)
	}
	if r := sign("mark-paid", finance, "ok"); r.code != http.StatusBadRequest {
		t.Errorf("lý do ngắn: HTTP %d — %s", r.code, r.raw)
	}
	if v := owed(); v != amount {
		t.Fatalf("lượt bị từ chối làm khoản phải trả thành %d, cần %d", v, amount)
	}

	r := sign("mark-paid", finance, paidReason)
	if r.code != http.StatusOK {
		t.Fatalf("ghi nhận đã chuyển: HTTP %d — %s", r.code, r.raw)
	}
	got, _ := r.body["refund_request"].(map[string]any)
	if got["status"] != "PAID" || got["paid_by"] != financeID || got["paid_at"] == nil ||
		got["approved_by"] != financeID {
		t.Errorf("phản hồi thiếu trạng thái hoặc người ký: %s", r.raw)
	}
	if v := owed(); v != 0 {
		t.Errorf("đã chuyển tiền mà còn nợ khách %d", v)
	}
	if v := a.creditBalance(t, "PLATFORM_CASH", "", id); v != amount {
		t.Errorf("tiền mặt giảm %d, cần %d", v, amount)
	}
	if n := a.countRows("audit_log",
		"action = 'refund.mark_paid' AND resource_id = $1 AND actor_id = $2",
		id, financeID); n != 1 {
		t.Errorf("có %d vết kiểm toán, cần 1", n)
	}
	requireError(t, sign("mark-paid", finance, paidReason), http.StatusConflict, "CONFLICT")

	list := a.call(http.MethodGet, "/api/v1/admin/refund-requests?status=PAID&limit=100",
		nil, bearer(finance))
	found := false
	data, _ := list.body["data"].([]any)
	for _, x := range data {
		m, _ := x.(map[string]any)
		found = found || (m["id"] == id && m["paid_by"] == financeID)
	}
	if !found {
		t.Errorf("lọc PAID không thấy yêu cầu: HTTP %d — %s", list.code, list.raw)
	}
}

// TestTwoClicksAtOnceSendTheMoneyOnce — mỗi lượt một Idempotency-Key.
func TestTwoClicksAtOnceSendTheMoneyOnce(t *testing.T) {
	a := newAPITest(t)
	refundID, _, _ := a.pendingRefund(t)
	settlementID, _ := a.settlementDraft(t)
	finance := a.createAccountWithRole(t, identity.RoleOpsFinance)

	for path, id := range map[string]string{
		"refund-requests/" + refundID + "/approve": refundID,
		"settlements/" + settlementID + "/confirm": settlementID,
	} {
		if r := a.call(http.MethodPost, "/api/v1/admin/"+path,
			map[string]any{"reason": paidReason},
			merge(idemKey(), bearer(finance))); r.code != http.StatusOK {
			t.Fatalf("%s: HTTP %d — %s", path, r.code, r.raw)
		}
		base := "refund-requests/"
		if id == settlementID {
			base = "settlements/"
		}
		ok := 0
		for _, r := range a.callInParallelWithHeader(6, http.MethodPost,
			"/api/v1/admin/"+base+id+"/mark-paid",
			map[string]any{"reason": paidReason}, bearer(finance)) {
			switch r.code {
			case http.StatusOK:
				ok++
			case http.StatusConflict:
			default:
				t.Errorf("%s HTTP %d — %s", base, r.code, r.raw)
			}
		}
		n := a.countRows("ledger_entry",
			"reference_id = $1 AND entry_type = 'PAYOUT'", id)
		if ok != 1 || n != 1 {
			t.Errorf("%s %d lượt thành công, %d bút toán — cần 1 và 1", base, ok, n)
		}
	}
}
