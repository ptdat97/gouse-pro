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

// buildReceivedReturn dựng yêu cầu đã NHẬN HÀNG xong, chờ kiểm định.
func (a *apiTest) buildReceivedReturn(t *testing.T) approvedReturn {
	t.Helper()
	r := a.buildApprovedReturn(t)
	if err := a.mods.returns.ReceiveAndRefund(context.Background(), r.id, r.sellerID); err != nil {
		t.Fatalf("nhận hàng: %v", err)
	}
	return r
}

func (a *apiTest) inspect(r approvedReturn, seller string, passed bool, note string) reply {
	return a.call(http.MethodPost, "/api/v1/seller/returns/"+r.id+"/inspect",
		map[string]any{"lines": []any{map[string]any{
			"order_line_id": r.lineID, "passed": passed, "note": note,
		}}}, merge(bearer(seller), idemKey()))
}

func (a *apiTest) returnLineID(t *testing.T, r approvedReturn) string {
	t.Helper()
	var id string
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT id FROM return_line WHERE return_request_id = $1`, r.id).Scan(&id); err != nil {
		t.Fatalf("đọc dòng trả hàng: %v", err)
	}
	return id
}

// requireStockChange so MỨC THAY ĐỔI tồn kho: SKU dùng chung với các bài khác.
func (a *apiTest) requireStockChange(
	t *testing.T, r approvedReturn, before stockStatus, want stockStatus,
) {
	t.Helper()
	after := a.stockByStatus(t, r.orderID)
	got := stockStatus{
		available: after.available - before.available,
		refunded:  after.refunded - before.refunded,
		broken:    after.broken - before.broken,
	}
	if got != want {
		t.Errorf("tồn kho đổi %+v, cần %+v", got, want)
	}
}

// TestInspectionResumesAfterAFailure — P3-103.
//
// Kết quả lưu ở returns, hàng chuyển ở inventory. Hỏng ở giữa thì bấm lại phải
// chạy tiếp theo ĐÚNG kết quả đã lưu, và hàng chỉ chuyển một lần.
func TestInspectionResumesAfterAFailure(t *testing.T) {
	for _, tc := range []struct {
		name, table, event, condition string
		passed                        bool
		note                          string
		want                          stockStatus
	}{
		{"chuyển kho hỏng, hàng đạt", "inventory_movement", "INSERT",
			"NEW.movement_type = 'INSPECT_PASS'", true, "",
			stockStatus{available: 1, refunded: -1}},
		{"chuyển kho hỏng, hàng loại", "inventory_movement", "INSERT",
			"NEW.movement_type = 'INSPECT_FAIL'", false, " rách vai ",
			stockStatus{broken: 1, refunded: -1}},
		{"đã chuyển mà chưa kịp đánh dấu", "return_line", "UPDATE",
			"NEW.stock_moved_at IS NOT NULL", true, "",
			stockStatus{available: 1, refunded: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPITest(t)
			r := a.buildReceivedReturn(t)
			seller := a.logInAsSeller(t, r.sellerID)
			before := a.stockByStatus(t, r.orderID)

			restore := a.failWrites(t, tc.table, tc.event, tc.condition)
			if res := a.inspect(r, seller, tc.passed, tc.note); res.code != http.StatusInternalServerError {
				t.Fatalf("lượt bị làm hỏng: HTTP %d, cần 500 — %s", res.code, res.raw)
			}
			restore()

			// Đổi ý sau khi kết quả đã lưu: hàng có thể đã chuyển rồi.
			requireError(t, a.inspect(r, seller, !tc.passed, "đổi ý"),
				http.StatusConflict, "CONFLICT")

			if res := a.inspect(r, seller, tc.passed, tc.note); res.code != http.StatusOK {
				t.Fatalf("bấm lại: HTTP %d, cần 200 — %s", res.code, res.raw)
			}
			a.requireStockChange(t, r, before, tc.want)

			requireError(t, a.inspect(r, seller, tc.passed, tc.note),
				http.StatusConflict, "CONFLICT")
			a.requireStockChange(t, r, before, tc.want)
		})
	}
}

// TestSimultaneousInspectionResumesMoveStockOnce: bấm lại đúng lúc worker dọn.
func TestSimultaneousInspectionResumesMoveStockOnce(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()
	// Hai yêu cầu đang chờ kiểm: còn đủ hàng ở Returned để chuyển THỪA, nên
	// bất biến số lượng của kho không che giúp.
	r := a.buildReceivedReturn(t)
	a.buildReceivedReturn(t)
	seller := a.logInAsSeller(t, r.sellerID)
	before := a.stockByStatus(t, r.orderID)

	restore := a.failWrites(t, "inventory_movement", "INSERT", "true")
	a.inspect(r, seller, true, "")
	restore()

	a.holdWrites(t, "inventory_movement")
	swept := make(chan error, 1)
	go func() {
		_, err := a.mods.returns.FinishStuckInspections(ctx, -time.Minute, 100)
		swept <- err
	}()
	for _, res := range a.callInParallelWithHeader(3, http.MethodPost,
		"/api/v1/seller/returns/"+r.id+"/inspect", map[string]any{
			"lines": []any{map[string]any{"order_line_id": r.lineID, "passed": true}},
		}, bearer(seller)) {
		if res.code != http.StatusOK {
			t.Errorf("HTTP %d, cần 200 — %s", res.code, res.raw)
		}
	}
	if err := <-swept; err != nil {
		t.Errorf("worker: %v", err)
	}
	a.requireStockChange(t, r, before, stockStatus{available: 1, refunded: -1})
	if n := a.countRows("inventory_movement", "reference_id = $1", a.returnLineID(t, r)); n != 1 {
		t.Errorf("có %d dòng nhật ký kiểm định, cần 1", n)
	}
}

// TestTheWorkerFinishesStuckInspections: hàng đã kiểm không nằm chết ở Returned
// chỉ vì không ai bấm lại.
func TestTheWorkerFinishesStuckInspections(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()
	broken, stuck, fresh, uninspected := a.buildReceivedReturn(t), a.buildReceivedReturn(t),
		a.buildReceivedReturn(t), a.buildReceivedReturn(t)

	restore := a.failWrites(t, "inventory_movement", "INSERT", "true")
	for _, r := range []approvedReturn{broken, stuck, fresh} {
		if res := a.inspect(r, a.logInAsSeller(t, r.sellerID), true, ""); res.code != http.StatusInternalServerError {
			t.Fatalf("lượt bị làm hỏng: HTTP %d — %s", res.code, res.raw)
		}
	}
	restore()
	for id, age := range map[string]string{broken.id: "2 hours", stuck.id: "1 hour"} {
		if _, err := a.db.Pool().Exec(ctx, `
			UPDATE return_line SET inspected_at = now() - $2::interval
			 WHERE return_request_id = $1`, id, age); err != nil {
			t.Fatalf("lùi mốc kiểm định: %v", err)
		}
	}
	moved := func(r approvedReturn) bool {
		return a.countRows("return_line",
			"return_request_id = $1 AND stock_moved_at IS NOT NULL", r.id) == 1
	}

	// Yêu cầu CŨ NHẤT vẫn hỏng: nó đứng đầu hàng và không được chặn ai.
	restore = a.failWrites(t, "inventory_movement", "INSERT",
		"NEW.reference_id = '"+a.returnLineID(t, broken)+"'")
	n, err := a.mods.returns.FinishStuckInspections(ctx, 2*time.Minute, 100)
	if n != 1 || err == nil || !strings.Contains(err.Error(), broken.id) {
		t.Errorf("hoàn tất %d (cần 1), lỗi %v (cần nêu mã %s)", n, err, broken.id)
	}
	if moved(broken) || !moved(stuck) || moved(fresh) || moved(uninspected) {
		t.Errorf("đã chuyển: hỏng=%v kẹt=%v mới=%v chưa kiểm=%v, chỉ được chuyển cái kẹt",
			moved(broken), moved(stuck), moved(fresh), moved(uninspected))
	}
	restore()

	for _, want := range []int{1, 0} {
		if n, err := a.mods.returns.FinishStuckInspections(ctx, 2*time.Minute, 100); n != want || err != nil {
			t.Errorf("lượt sau: hoàn tất %d (cần %d), lỗi %v", n, want, err)
		}
	}
}

// TestAnUninspectedLineIsReportedEmpty: đặc tả quy ước RỖNG là chưa kiểm.
//
// API từng trả `PENDING`; trang nhà bán hiểu là đã kiểm và không bao giờ hiện
// biểu mẫu kiểm định.
func TestAnUninspectedLineIsReportedEmpty(t *testing.T) {
	a := newAPITest(t)
	r := a.buildReceivedReturn(t)
	seller := a.logInAsSeller(t, r.sellerID)
	reported := func() any {
		res := a.call(http.MethodGet, "/api/v1/seller/returns?limit=100", nil, bearer(seller))
		rows, _ := res.body["data"].([]any)
		for _, row := range rows {
			if m, _ := row.(map[string]any); m["id"] == r.id {
				items, _ := m["items"].([]any)
				item, _ := items[0].(map[string]any)
				return item["inspection"]
			}
		}
		t.Fatalf("không thấy yêu cầu trong danh sách: HTTP %d — %s", res.code, res.raw)
		return nil
	}
	if got := reported(); got != "" {
		t.Errorf("chưa kiểm: inspection = %q, cần rỗng", got)
	}
	a.inspect(r, seller, true, "")
	if got := reported(); got != "PASSED" {
		t.Errorf("đã kiểm: inspection = %q, cần PASSED", got)
	}
}
