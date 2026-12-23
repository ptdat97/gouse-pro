package app

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// approvedReturn dựng yêu cầu trả hàng ĐÃ DUYỆT, chờ nhà bán nhận hàng.
type approvedReturn struct {
	id, orderID, lineID, sellerID string
}

func (a *apiTest) buildApprovedReturn(t *testing.T) approvedReturn {
	t.Helper()
	orderID, lineID, sellerID := a.buildDeliveredOrder(t)
	return a.approveReturnOf(t, orderID, sellerID, lineID)
}

func (a *apiTest) approveReturnOf(
	t *testing.T, orderID, sellerID string, lineIDs ...string,
) approvedReturn {
	t.Helper()
	var lines []any
	for _, id := range lineIDs {
		lines = append(lines, map[string]any{
			"order_line_id": id, "quantity": 1, "reason_code": "DEFECTIVE",
		})
	}
	res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns",
		map[string]any{"lines": lines},
		merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"}))
	if res.code != http.StatusCreated {
		t.Fatalf("xin trả hàng: HTTP %d — %s", res.code, res.raw)
	}
	req, _ := res.body["return"].(map[string]any)
	id, _ := req["id"].(string)
	if err := a.mods.returns.Approve(context.Background(), id, sellerID); err != nil {
		t.Fatalf("duyệt: %v", err)
	}
	return approvedReturn{id: id, orderID: orderID, lineID: lineIDs[0], sellerID: sellerID}
}

// failWrites làm database TỪ CHỐI lượt ghi khớp điều kiện, tới khi gọi hàm trả về.
//
// Hỏng thật ở tầng database, không phải bản giả: thứ cần đo là những gì đã
// kịp nằm lại trong các bảng khác.
func (a *apiTest) failWrites(t *testing.T, table, event, condition string) (restore func()) {
	t.Helper()
	ctx := context.Background()
	if _, err := a.db.Pool().Exec(ctx, `
		CREATE OR REPLACE FUNCTION test_fail_write() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'hỏng có chủ ý trong bài test'; END $$`); err != nil {
		t.Fatalf("tạo hàm gây hỏng: %v", err)
	}
	if _, err := a.db.Pool().Exec(ctx, "CREATE TRIGGER test_fail_write BEFORE "+event+
		" ON "+table+" FOR EACH ROW WHEN ("+condition+
		") EXECUTE FUNCTION test_fail_write()"); err != nil {
		t.Fatalf("tạo trigger gây hỏng: %v", err)
	}
	restore = func() {
		if _, err := a.db.Pool().Exec(ctx,
			"DROP TRIGGER IF EXISTS test_fail_write ON "+table); err != nil {
			t.Errorf("gỡ trigger gây hỏng: %v", err)
		}
	}
	t.Cleanup(restore)
	return restore
}

func (a *apiTest) returnStatus(t *testing.T, id string) string {
	t.Helper()
	var status string
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT status FROM return_request WHERE id = $1`, id).Scan(&status); err != nil {
		t.Fatalf("đọc trạng thái: %v", err)
	}
	return status
}

func (a *apiTest) ageReceipt(t *testing.T, id, interval string) {
	t.Helper()
	if _, err := a.db.Pool().Exec(context.Background(), `
		UPDATE return_request SET received_at = now() - $2::interval WHERE id = $1`,
		id, interval); err != nil {
		t.Fatalf("lùi mốc nhận hàng: %v", err)
	}
}

// requireReceivedOnce khẳng định hàng về kho và khoản phải hoàn đều ghi ĐÚNG MỘT LẦN.
func (a *apiTest) requireReceivedOnce(t *testing.T, r approvedReturn, returnedBefore, quantity int) {
	t.Helper()
	if s := a.returnStatus(t, r.id); s != "REFUNDED" {
		t.Errorf("trạng thái %q, cần REFUNDED", s)
	}
	if got := a.stockByStatus(t, r.orderID).refunded - returnedBefore; got != quantity {
		t.Errorf("tồn Returned đổi %+d, cần %+d", got, quantity)
	}
	if n := a.countRows("ledger_entry", "reference_id = $1", r.id); n != 1 {
		t.Errorf("có %d bút toán hoàn, cần đúng 1", n)
	}
	if n := a.countRows("refund_request", "return_request_id = $1", r.id); n != 1 {
		t.Errorf("có %d khoản chờ chuyển tiền cho khách, cần đúng 1", n)
	}
}

// TestReceivingAReturnResumesAfterAFailure — P3-102.
//
// Nhận hàng chạm ba module, không có giao dịch chung. Hỏng ở bất kỳ bước nào
// thì bấm lại phải chạy tiếp, và không bước nào được ghi hai lần.
func TestReceivingAReturnResumesAfterAFailure(t *testing.T) {
	for _, tc := range []struct{ name, table, event, condition string }{
		{"nhập kho", "inventory_movement", "INSERT", "NEW.reference_id::text = '%s'"},
		{"ghi sổ", "ledger_entry", "INSERT", "NEW.reference_id::text = '%s'"},
		{"đổi trạng thái", "return_request", "UPDATE",
			"NEW.id::text = '%s' AND NEW.status = 'REFUNDED'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPITest(t)
			r := a.buildApprovedReturn(t)
			seller := a.logInAsSeller(t, r.sellerID)
			before := a.stockByStatus(t, r.orderID).refunded
			path := "/api/v1/seller/returns/" + r.id + "/receive"

			restore := a.failWrites(t, tc.table, tc.event,
				strings.ReplaceAll(tc.condition, "%s", r.id))
			if res := a.call(http.MethodPost, path, nil,
				merge(bearer(seller), idemKey())); res.code != http.StatusInternalServerError {
				t.Fatalf("lượt bị làm hỏng: HTTP %d, cần 500 — %s", res.code, res.raw)
			}
			if s := a.returnStatus(t, r.id); s != "RECEIVED" {
				t.Fatalf("sau khi hỏng: trạng thái %q, cần RECEIVED", s)
			}
			restore()

			if res := a.call(http.MethodPost, path, nil,
				merge(bearer(seller), idemKey())); res.code != http.StatusOK {
				t.Fatalf("bấm lại: HTTP %d, cần 200 — %s", res.code, res.raw)
			}
			a.requireReceivedOnce(t, r, before, 1)

			// Đã xong thì bấm nữa là lỗi, và không ghi thêm gì.
			if res := a.call(http.MethodPost, path, nil,
				merge(bearer(seller), idemKey())); res.code != http.StatusConflict {
				t.Errorf("bấm khi đã xong: HTTP %d, cần 409 — %s", res.code, res.raw)
			}
			a.requireReceivedOnce(t, r, before, 1)
		})
	}
}

// TestSimultaneousResumesReceiveOnce: nhà bán bấm lại đúng lúc worker dọn.
//
// Chặn ghi ở từng bảng để mọi lượt đều kịp đọc "chưa xong" trước khi lượt nào
// ghi. Lượt thua chỉ được thấy kết quả của lượt thắng, không phải một lỗi:
// việc nhà bán yêu cầu ĐÃ xong.
func TestSimultaneousResumesReceiveOnce(t *testing.T) {
	for _, table := range []string{"inventory_movement", "return_request"} {
		t.Run(table, func(t *testing.T) {
			a := newAPITest(t)
			r := a.buildApprovedReturn(t)
			seller := a.logInAsSeller(t, r.sellerID)
			before := a.stockByStatus(t, r.orderID).refunded
			path := "/api/v1/seller/returns/" + r.id + "/receive"

			restore := a.failWrites(t, "inventory_movement", "INSERT",
				"NEW.reference_id::text = '"+r.id+"'")
			a.call(http.MethodPost, path, nil, merge(bearer(seller), idemKey()))
			restore()

			a.holdWrites(t, table)
			for _, res := range a.callInParallelWithHeader(
				4, http.MethodPost, path, nil, bearer(seller)) {
				if res.code != http.StatusOK {
					t.Errorf("HTTP %d, cần 200 — %s", res.code, res.raw)
				}
			}
			a.requireReceivedOnce(t, r, before, 1)
		})
	}
}

// TestTwoLinesOfOneSKUBothReturnToStock: kho chống trùng theo (SKU, yêu cầu),
// nên hai dòng cùng SKU phải được gộp — không thì mất dòng thứ hai.
func TestTwoLinesOfOneSKUBothReturnToStock(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID, sellerID := a.buildDeliveredOrder(t)
	var second string
	if err := a.db.Pool().QueryRow(context.Background(), `
		INSERT INTO order_line
		SELECT (jsonb_populate_record(l, jsonb_build_object('id',
			left(l.id::text, length(l.id::text) - 4) || 'ffff'))).*
		  FROM order_line l WHERE l.id = $1
		RETURNING id`, lineID).Scan(&second); err != nil {
		t.Fatalf("thêm dòng cùng SKU: %v", err)
	}
	r := a.approveReturnOf(t, orderID, sellerID, lineID, second)
	before := a.stockByStatus(t, orderID).refunded

	if err := a.mods.returns.ReceiveAndRefund(context.Background(), r.id, sellerID); err != nil {
		t.Fatalf("nhận hàng: %v", err)
	}
	a.requireReceivedOnce(t, r, before, 2)
}

// TestInspectingAStuckReturnFinishesItFirst: kiểm định khi đang dở phải hoàn
// tất nhận hàng trước, không thì hàng chưa vào Returned để mà chuyển đi.
func TestInspectingAStuckReturnFinishesItFirst(t *testing.T) {
	a := newAPITest(t)
	r := a.buildApprovedReturn(t)
	seller := a.logInAsSeller(t, r.sellerID)
	before := a.stockByStatus(t, r.orderID)

	restore := a.failWrites(t, "inventory_movement", "INSERT",
		"NEW.reference_id::text = '"+r.id+"'")
	a.call(http.MethodPost, "/api/v1/seller/returns/"+r.id+"/receive", nil,
		merge(bearer(seller), idemKey()))
	restore()

	res := a.call(http.MethodPost, "/api/v1/seller/returns/"+r.id+"/inspect",
		map[string]any{"lines": []any{
			map[string]any{"order_line_id": r.lineID, "passed": true},
		}}, merge(bearer(seller), idemKey()))
	if res.code != http.StatusOK {
		t.Fatalf("kiểm định: HTTP %d — %s", res.code, res.raw)
	}
	a.requireReceivedOnce(t, r, before.refunded, 0)
	if got := a.stockByStatus(t, r.orderID).available - before.available; got != 1 {
		t.Errorf("khả dụng đổi %+d, cần +1", got)
	}
}

// TestTheWorkerFinishesStuckReturns: không ai bấm lại thì khách vẫn được hoàn.
func TestTheWorkerFinishesStuckReturns(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()
	broken, stuck, fresh := a.buildApprovedReturn(t), a.buildApprovedReturn(t), a.buildApprovedReturn(t)

	restore := a.failWrites(t, "ledger_entry", "INSERT", "true")
	for _, r := range []approvedReturn{broken, stuck, fresh} {
		if err := a.mods.returns.ReceiveAndRefund(ctx, r.id, r.sellerID); err == nil {
			t.Fatal("lượt bị làm hỏng vẫn báo thành công")
		}
	}
	restore()
	a.ageReceipt(t, broken.id, "2 hours")
	a.ageReceipt(t, stuck.id, "1 hour")

	// Yêu cầu CŨ NHẤT vẫn hỏng: nó đứng đầu hàng và không được chặn ai.
	restore = a.failWrites(t, "ledger_entry", "INSERT",
		"NEW.reference_id::text = '"+broken.id+"'")
	n, err := a.mods.returns.FinishStuckReceipts(ctx, 2*time.Minute, 100)
	if n != 1 || err == nil || !strings.Contains(err.Error(), broken.id) {
		t.Errorf("hoàn tất %d (cần 1), lỗi %v (cần nêu mã %s)", n, err, broken.id)
	}
	for id, want := range map[string]string{
		broken.id: "RECEIVED", stuck.id: "REFUNDED", fresh.id: "RECEIVED",
	} {
		if got := a.returnStatus(t, id); got != want {
			t.Errorf("yêu cầu %s: %q, cần %q", id, got, want)
		}
	}
	restore()

	if n, err := a.mods.returns.FinishStuckReceipts(ctx, 2*time.Minute, 100); n != 1 || err != nil {
		t.Errorf("lượt sau: hoàn tất %d (cần 1), lỗi %v", n, err)
	}
	if n, err := a.mods.returns.FinishStuckReceipts(ctx, 2*time.Minute, 100); n != 0 || err != nil {
		t.Errorf("không còn gì mà vẫn hoàn tất %d, lỗi %v", n, err)
	}
	for _, r := range []approvedReturn{broken, stuck} {
		if n := a.countRows("ledger_entry", "reference_id = $1", r.id); n != 1 {
			t.Errorf("yêu cầu %s có %d bút toán, cần 1", r.id, n)
		}
	}
}
