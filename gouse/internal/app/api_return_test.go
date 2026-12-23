package app

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/fashion-commerce/platform/internal/modules/fulfillment"
)

// buildDeliveredOrder dựng một đơn đã giao xong, trả (mã đơn, mã dòng, mã nhà bán).
func (a *apiTest) buildDeliveredOrder(t *testing.T) (string, string, string) {
	t.Helper()
	ctx := context.Background()

	checkoutID := a.buildCheckoutReadyToComplete("trahang@example.com", "0900321321")
	res := a.call(http.MethodPost, "/api/v1/checkout/"+checkoutID+"/complete",
		map[string]any{"payment_method": "COD"}, idemKey())
	if res.code != http.StatusOK && res.code != http.StatusCreated {
		t.Fatalf("hoàn tất: HTTP %d — %s", res.code, res.raw)
	}
	ord, _ := res.body["order"].(map[string]any)
	orderID, _ := ord["id"].(string)

	a.emitEvent(t)
	fo := a.findFulfillment(t, orderID)
	if fo.id == "" {
		t.Skip("không tạo được đơn thực hiện")
	}

	for _, b := range []func() error{
		func() error { return a.mods.fulfillment.ConfirmFulfillment(ctx, fo.sellerID, fo.id) },
		func() error { return a.mods.fulfillment.MarkPicking(ctx, fo.sellerID, fo.id) },
		func() error { return a.mods.fulfillment.MarkPacked(ctx, fo.sellerID, fo.id) },
		func() error {
			return a.mods.fulfillment.HandOverToCarrier(ctx, fulfillment.HandOverRequest{
				SellerID: fo.sellerID, FulfillmentID: fo.id,
				Provider: "ghn", TrackingNumber: "TRA-" + fo.id[4:14],
			})
		},
		func() error { return a.mods.fulfillment.MarkDelivered(ctx, fo.sellerID, fo.id) },
	} {
		if err := b(); err != nil {
			t.Fatalf("chuyển trạng thái đơn thực hiện: %v", err)
		}
	}
	a.emitEvent(t)

	var lineID string
	if err := a.db.Pool().QueryRow(ctx,
		`SELECT id FROM order_line WHERE order_id = $1 LIMIT 1`, orderID).
		Scan(&lineID); err != nil {
		t.Fatalf("đọc dòng hàng: %v", err)
	}
	return orderID, lineID, fo.sellerID
}

// TestACustomerReturnGoesEndToEnd — PH-37.
//
// Xin trả → nhà bán duyệt → nhận hàng → hoàn tiền, tất cả qua HTTP thật.
//
// Hai bất biến quan trọng nhất được kiểm ở TẦNG DATABASE, không qua
// response: hàng hoàn KHÔNG vào tồn khả dụng, và sổ cái CÓ bút toán hoàn.
func TestACustomerReturnGoesEndToEnd(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()

	orderID, lineID, sellerID := a.buildDeliveredOrder(t)

	res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1,
			"reason_code": "SIZE_TOO_SMALL", "reason_detail": "chật quá",
		}},
	}, merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"}))
	if res.code != http.StatusCreated {
		t.Fatalf("xin trả hàng: HTTP %d — %s", res.code, res.raw)
	}
	request, _ := res.body["return"].(map[string]any)
	requestID, _ := request["id"].(string)
	if tt, _ := request["status"].(string); tt != "REQUESTED" {
		t.Errorf("trạng thái đầu là %q, cần REQUESTED", tt)
	}

	// Tiền hoàn phải bằng giá thực trả của dòng.
	cash, _ := request["refund_amount"].(map[string]any)
	amount, _ := cash["amount"].(float64)
	if amount <= 0 {
		t.Errorf("số tiền hoàn là %v", amount)
	}

	// --- nhà bán duyệt rồi nhận hàng ---
	if err := a.mods.returns.Approve(ctx, requestID, sellerID); err != nil {
		t.Fatalf("duyệt: %v", err)
	}

	beforeAvailable := a.availableStock(t, orderID)
	beforeEntry := a.countRows("ledger_entry", "reference_id = $1", requestID)

	if err := a.mods.returns.ReceiveAndRefund(ctx, requestID, sellerID); err != nil {
		t.Fatalf("nhận hàng và hoàn tiền: %v", err)
	}

	// BẤT BIẾN 1: hàng hoàn KHÔNG vào tồn khả dụng.
	//
	// docs/07-workflows/return.md mục 4: vi phạm quy tắc này nghĩa là bán
	// lại hàng hỏng cho khách khác, và thiệt hại uy tín lớn hơn nhiều giá
	// trị món hàng.
	afterAvailable := a.availableStock(t, orderID)
	if afterAvailable != beforeAvailable {
		t.Errorf("tồn KHẢ DỤNG đổi %d → %d khi nhận hàng hoàn — "+
			"hàng hoàn phải vào trạng thái Returned, chờ kiểm định",
			beforeAvailable, afterAvailable)
	}

	// BẤT BIẾN 2: sổ cái có bút toán hoàn.
	if n := a.countRows("ledger_entry", "reference_id = $1", requestID) - beforeEntry; n < 1 {
		t.Errorf("có %d bút toán hoàn tiền, cần ít nhất 1 — "+
			"khách được trả hàng mà tiền không được đảo ngược", n)
	}
}

// TestYouCannotReturnAnothersOrder — bất biến BẢO MẬT.
func TestYouCannotReturnAnothersOrder(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID, _ := a.buildDeliveredOrder(t)

	// Không có số điện thoại của khách → không được đụng vào đơn.
	res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "CHANGED_MIND",
		}},
	}, idemKey())
	if res.code != http.StatusNotFound {
		t.Errorf("người lạ xin trả hàng: HTTP %d, cần 404 — %s", res.code, res.raw)
	}
}

// TestRequestingAReturnTwiceForOneItemIsBlocked.
//
// Không có chặn này, khách gửi hai yêu cầu cho cùng một món và được hoàn
// tiền hai lần cho một lần mua.
func TestRequestingAReturnTwiceForOneItemIsBlocked(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID, _ := a.buildDeliveredOrder(t)

	than := map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "CHANGED_MIND",
		}},
	}
	h := merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"})

	if res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", than, h); res.code != http.StatusCreated {
		t.Fatalf("lần đầu: HTTP %d — %s", res.code, res.raw)
	}

	h2 := merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"})
	again := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", than, h2)
	if again.code == http.StatusCreated {
		t.Error("xin trả LẦN HAI cho cùng một món vẫn thành công — " +
			"khách được hoàn tiền hai lần cho một lần mua")
	}
}

// availableStock đọc tổng tồn khả dụng của các SKU trong đơn.
func (a *apiTest) availableStock(t *testing.T, orderID string) int {
	t.Helper()
	var n int
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT coalesce(sum(i.quantity_available), 0)
		  FROM inventory_item i
		 WHERE i.sku_id IN (SELECT sku_id FROM order_line WHERE order_id = $1)`,
		orderID).Scan(&n); err != nil {
		t.Fatalf("đọc tồn kho: %v", err)
	}
	return n
}

// TestInspectionPutsReturnedGoodsBackOnSale.
//
// # Vì sao bước này quyết định
//
// Hàng hoàn về kho nằm ở trạng thái Returned và KHÔNG BAO GIỜ tự động vào
// Available — quy tắc bắt buộc, vì bán lại hàng hỏng gây thiệt hại uy tín
// lớn hơn nhiều giá trị món hàng.
//
// Nhưng không có bước ghi kết quả kiểm định thì hàng nằm CHẾT vĩnh viễn:
// nhà bán mất cả hàng lẫn tiền, và con số tồn kho ngày càng xa thực tế.
//
// Bài này đo cả hai chiều: hàng ĐẠT quay lại bán được, hàng LOẠI thì không.
//
// # Chống kiểm hai lần có HAI lớp, bài này không phân biệt được
//
//	domain RecordInspection  → từ chối khi dòng đã kiểm
//	bất biến của tồn kho      → không còn hàng ở Returned để chuyển
//
// Đã kiểm bằng cách phá: bỏ lớp domain thì bài này VẪN XANH, vì tồn kho
// chặn. Cả hai đều đúng và đều cần — nhưng lớp domain là thứ trả về lỗi
// đọc được cho nhà bán, còn tồn kho chỉ trả 500.
func TestInspectionPutsReturnedGoodsBackOnSale(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()

	orderID, lineID, sellerID := a.buildDeliveredOrder(t)
	tokSeller := a.logInAsSeller(t, sellerID)

	res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "SIZE_TOO_SMALL",
		}},
	}, merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"}))
	if res.code != http.StatusCreated {
		t.Fatalf("xin trả hàng: HTTP %d — %s", res.code, res.raw)
	}
	request, _ := res.body["return"].(map[string]any)
	requestID, _ := request["id"].(string)

	if err := a.mods.returns.Approve(ctx, requestID, sellerID); err != nil {
		t.Fatalf("duyệt: %v", err)
	}
	if err := a.mods.returns.ReceiveAndRefund(ctx, requestID, sellerID); err != nil {
		t.Fatalf("nhận hàng: %v", err)
	}

	before := a.stockByStatus(t, orderID)
	if before.refunded == 0 {
		t.Fatalf("sau khi nhận hàng, tồn Returned là 0 — hàng chưa vào kho")
	}

	// KIỂM ĐỊNH ĐẠT — qua HTTP, đường trước đây không tồn tại.
	got := a.call(http.MethodPost, "/api/v1/seller/returns/"+requestID+"/inspect",
		map[string]any{
			"lines": []any{map[string]any{"order_line_id": lineID, "passed": true}},
		}, merge(bearer(tokSeller), idemKey()))
	if got.code != http.StatusOK {
		t.Fatalf("kiểm định: HTTP %d — %s", got.code, got.raw)
	}

	// Đo MỨC THAY ĐỔI, không phải con số tuyệt đối: SKU dùng chung với
	// các bài khác trong cùng lượt chạy, và tổng tuyệt đối là đo cả dữ
	// liệu của người khác.
	after := a.stockByStatus(t, orderID)
	if after.available-before.available != 1 {
		t.Errorf("hàng ĐẠT kiểm định: khả dụng đổi %d → %d, cần +1 — "+
			"hàng hoàn không quay lại bán được và nằm chết trong kho",
			before.available, after.available)
	}
	if before.refunded-after.refunded != 1 {
		t.Errorf("tồn Returned đổi %d → %d, cần −1 — hàng không rời trạng "+
			"thái chờ kiểm định", before.refunded, after.refunded)
	}

	// KIỂM HAI LẦN phải bị chặn: hàng vào Available gấp đôi là tồn kho
	// tăng thêm số hàng không có thật.
	again := a.call(http.MethodPost, "/api/v1/seller/returns/"+requestID+"/inspect",
		map[string]any{
			"lines": []any{map[string]any{"order_line_id": lineID, "passed": true}},
		}, merge(bearer(tokSeller), idemKey()))
	if again.code == http.StatusOK {
		t.Error("kiểm định LẦN HAI vẫn thành công — tồn kho tăng thêm hàng không có thật")
	}
	if last := a.stockByStatus(t, orderID); last.available != after.available {
		t.Errorf("kiểm lần hai làm khả dụng đổi %d → %d", after.available, last.available)
	}
}

// TestScrappingGoodsRequiresAReason.
//
// Lý do loại là đầu vào cho việc làm việc với nhà cung cấp và quyết ai
// chịu chi phí. "Hỏng" không có mô tả thì không làm được gì với nó.
//
// Cũng có HAI lớp: kiểm ở domain và CHECK `return_line_fail_needs_note` ở
// database. Bỏ lớp domain thì bài vẫn xanh vì database chặn — nhưng khi
// đó nhà bán nhận 500 thay vì một thông điệp nói rõ thiếu gì.
func TestScrappingGoodsRequiresAReason(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()

	orderID, lineID, sellerID := a.buildDeliveredOrder(t)
	tokSeller := a.logInAsSeller(t, sellerID)

	res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "DEFECTIVE",
		}},
	}, merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"}))
	if res.code != http.StatusCreated {
		t.Fatalf("xin trả hàng: HTTP %d — %s", res.code, res.raw)
	}
	request, _ := res.body["return"].(map[string]any)
	requestID, _ := request["id"].(string)

	if err := a.mods.returns.Approve(ctx, requestID, sellerID); err != nil {
		t.Fatalf("duyệt: %v", err)
	}
	if err := a.mods.returns.ReceiveAndRefund(ctx, requestID, sellerID); err != nil {
		t.Fatalf("nhận hàng: %v", err)
	}

	// Loại hàng mà KHÔNG nêu lý do.
	got := a.call(http.MethodPost, "/api/v1/seller/returns/"+requestID+"/inspect",
		map[string]any{
			"lines": []any{map[string]any{"order_line_id": lineID, "passed": false}},
		}, merge(bearer(tokSeller), idemKey()))
	if got.code == http.StatusOK {
		t.Error("loại hàng KHÔNG nêu lý do vẫn được chấp nhận")
	}

	// Có lý do thì được, và hàng KHÔNG quay lại bán được.
	before := a.stockByStatus(t, orderID)
	ok := a.call(http.MethodPost, "/api/v1/seller/returns/"+requestID+"/inspect",
		map[string]any{
			"lines": []any{map[string]any{
				"order_line_id": lineID, "passed": false,
				"note": "rách đường may vai trái",
			}},
		}, merge(bearer(tokSeller), idemKey()))
	if ok.code != http.StatusOK {
		t.Fatalf("loại hàng có lý do: HTTP %d — %s", ok.code, ok.raw)
	}

	after := a.stockByStatus(t, orderID)
	if after.available != before.available {
		t.Errorf("hàng LOẠI vẫn vào khả dụng: %d → %d — bán lại hàng hỏng "+
			"cho khách khác", before.available, after.available)
	}
	if after.broken-before.broken != 1 {
		t.Errorf("hàng loại vào Damaged đổi %d → %d, cần +1",
			before.broken, after.broken)
	}
}

type stockStatus struct{ available, refunded, broken int }

func (a *apiTest) stockByStatus(t *testing.T, orderID string) stockStatus {
	t.Helper()
	var tk stockStatus
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT coalesce(sum(quantity_available), 0),
		       coalesce(sum(quantity_returned), 0),
		       coalesce(sum(quantity_damaged), 0)
		  FROM inventory_item
		 WHERE sku_id IN (SELECT sku_id FROM order_line WHERE order_id = $1)`,
		orderID).Scan(&tk.available, &tk.refunded, &tk.broken); err != nil {
		t.Fatalf("đọc tồn kho: %v", err)
	}
	return tk
}

// requireError khẳng định mã HTTP và mã lỗi trong thân phản hồi.
func requireError(t *testing.T, res reply, status int, code string) {
	t.Helper()
	body, _ := res.body["error"].(map[string]any)
	if got, _ := body["code"].(string); res.code != status || got != code {
		t.Errorf("HTTP %d %q, cần %d %q — %s", res.code, got, status, code, res.raw)
	}
}

// TestALateReturnRequestTellsTheCustomerWhy.
//
// Miền từ chối đơn quá hạn từ lâu và có test riêng, nhưng tầng HTTP không
// dịch lỗi ấy: khách nhận HTTP 500 "Đã có lỗi xảy ra", tưởng hệ thống hỏng và
// bấm lại mãi. Không ai thấy vì chưa màn hình nào gọi endpoint này.
func TestALateReturnRequestTellsTheCustomerWhy(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID, _ := a.buildDeliveredOrder(t)

	if _, err := a.db.Pool().Exec(context.Background(),
		`UPDATE "order" SET delivered_at = now() - interval '365 days' WHERE id = $1`,
		orderID); err != nil {
		t.Fatalf("lùi mốc giao hàng: %v", err)
	}

	res := a.call(http.MethodPost, "/api/v1/orders/"+orderID+"/returns", map[string]any{
		"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "CHANGED_MIND",
		}},
	}, merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"}))
	requireError(t, res, http.StatusConflict, "RETURN_WINDOW_EXPIRED")
}

// TestAReturnRequestCannotMixSellers.
//
// Người duyệt là nhà bán, nên một yêu cầu trải hai gian hàng không ai duyệt
// trọn vẹn được. Đó là lỗi của REQUEST, không phải sự cố máy chủ.
func TestAReturnRequestCannotMixSellers(t *testing.T) {
	a := newAPITest(t)
	o := a.placeTwoPackageOrder(t, "COD", "")
	var lines []any
	for _, p := range o.packages {
		a.deliverPackage(t, p)
		lineID, _ := a.lineOfSeller(t, o.id, p.sellerID)
		lines = append(lines, map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": "CHANGED_MIND",
		})
	}
	a.emitEvent(t)

	res := a.call(http.MethodPost, "/api/v1/orders/"+o.id+"/returns",
		map[string]any{"lines": lines},
		merge(idemKey(), map[string]string{"X-Guest-Phone": o.phone}))
	requireError(t, res, http.StatusBadRequest, "VALIDATION_FAILED")
}

// returnQuantityTwo dựng một đơn ĐÃ GIAO có một dòng số lượng 2.
//
// Số lượng 1 che mất lỗi: yêu cầu thứ hai bị chặn vì hết hàng để trả, nên
// trông như khóa idempotency có tác dụng.
func (a *apiTest) returnQuantityTwo(t *testing.T) (orderID, lineID string) {
	t.Helper()
	orderID, lineID, _ = a.buildDeliveredOrder(t)
	if _, err := a.db.Pool().Exec(context.Background(), `
		UPDATE order_line SET quantity = 2 WHERE id = $1`, lineID); err != nil {
		t.Fatalf("nâng số lượng: %v", err)
	}
	return orderID, lineID
}

func (a *apiTest) requestedQuantity(t *testing.T, orderID string) (requests, quantity int) {
	t.Helper()
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT count(DISTINCT r.id), COALESCE(sum(l.quantity), 0)
		  FROM return_request r JOIN return_line l ON l.return_request_id = r.id
		 WHERE r.order_id = $1`, orderID).Scan(&requests, &quantity); err != nil {
		t.Fatalf("đếm yêu cầu trả hàng: %v", err)
	}
	return requests, quantity
}

// TestResendingAReturnWithTheSameKeyCreatesNothingNew.
//
// Mạng đứt SAU khi máy chủ đã ghi, khách bấm lại. Trước 23/12/2026 module này
// nhận `Idempotency-Key` rồi bỏ qua: mua hai, xin trả một, bấm lại là thành
// hai yêu cầu và hai lần hoàn tiền.
func TestResendingAReturnWithTheSameKeyCreatesNothingNew(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID := a.returnQuantityTwo(t)
	path := "/api/v1/orders/" + orderID + "/returns"
	body := func(reason string) map[string]any {
		return map[string]any{"lines": []any{map[string]any{
			"order_line_id": lineID, "quantity": 1, "reason_code": reason,
		}}}
	}
	h := merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"})
	id := func(r reply) string {
		req, _ := r.body["return"].(map[string]any)
		s, _ := req["id"].(string)
		return s
	}

	first := a.call(http.MethodPost, path, body("DEFECTIVE"), h)
	if first.code != http.StatusCreated {
		t.Fatalf("lần đầu: HTTP %d — %s", first.code, first.raw)
	}
	again := a.call(http.MethodPost, path, body("DEFECTIVE"), h)
	if again.code != http.StatusCreated || id(again) != id(first) {
		t.Errorf("gửi lại cùng khóa: HTTP %d, yêu cầu %q, cần đúng yêu cầu cũ %q",
			again.code, id(again), id(first))
	}

	// Cùng khóa mà KHÁC nội dung là lỗi của client; trả yêu cầu cũ sẽ làm
	// khách tưởng nội dung mới đã được nhận.
	requireError(t, a.call(http.MethodPost, path, body("CHANGED_MIND"), h),
		http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")

	// Hạn đổi trả hết trong lúc mạng đứt: yêu cầu đã được nhận từ trước, nên
	// gửi lại vẫn phải thấy nó chứ không phải "đã quá hạn".
	if _, err := a.db.Pool().Exec(context.Background(),
		`UPDATE "order" SET delivered_at = now() - interval '365 days' WHERE id = $1`,
		orderID); err != nil {
		t.Fatalf("lùi mốc giao hàng: %v", err)
	}
	late := a.call(http.MethodPost, path, body("DEFECTIVE"), h)
	if late.code != http.StatusCreated || id(late) != id(first) {
		t.Errorf("gửi lại sau khi hết hạn: HTTP %d — %s", late.code, late.raw)
	}

	if n, q := a.requestedQuantity(t, orderID); n != 1 || q != 1 {
		t.Errorf("có %d yêu cầu, %d món — cần đúng 1 yêu cầu, 1 món", n, q)
	}
}

// holdWrites chặn GHI vào một bảng trong 700ms.
//
// Dựng thời điểm nguy hiểm thay vì chờ may: khóa bảng cho phép ĐỌC mà chặn
// GHI, nên mọi lượt đều kiểm xong rồi dừng ngay trước lúc ghi. Thả khóa là
// chúng ghi cùng lúc. Không có bước này thì bài xanh cả khi mã hở.
func (a *apiTest) holdWrites(t *testing.T, table string) {
	t.Helper()
	ctx := context.Background()
	gate, err := a.db.Pool().Begin(ctx)
	if err != nil {
		t.Fatalf("mở giao dịch chặn: %v", err)
	}
	if _, err := gate.Exec(ctx, "LOCK TABLE "+table+" IN SHARE MODE"); err != nil {
		_ = gate.Rollback(ctx)
		t.Fatalf("khóa bảng: %v", err)
	}

	// CHỈ goroutine này đụng tới `gate`, và bài test chờ nó xong: dọn dẹp ở
	// goroutine khác là đua dữ liệu trên cùng một giao dịch.
	released := make(chan struct{})
	go func() {
		defer close(released)
		time.Sleep(700 * time.Millisecond)
		_ = gate.Commit(ctx)
	}()
	t.Cleanup(func() { <-released })
}

// TestSimultaneousReturnsNeverExceedWhatWasBought.
//
// Mỗi lượt một khóa RIÊNG, nên khóa idempotency không giúp gì: chỉ phép kiểm
// số lượng nằm CÙNG giao dịch với phép ghi mới chặn được.
func TestSimultaneousReturnsNeverExceedWhatWasBought(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID := a.returnQuantityTwo(t)

	a.holdWrites(t, "return_request")
	replies := a.callInParallelWithHeader(4, http.MethodPost,
		"/api/v1/orders/"+orderID+"/returns", map[string]any{
			"lines": []any{map[string]any{
				"order_line_id": lineID, "quantity": 1, "reason_code": "DEFECTIVE",
			}},
		}, map[string]string{"X-Guest-Phone": "0900321321"})

	created := 0
	for _, r := range replies {
		switch r.code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Errorf("HTTP %d, cần 201 hoặc 409 — %s", r.code, r.raw)
		}
	}
	if _, q := a.requestedQuantity(t, orderID); created != 2 || q != 2 {
		t.Errorf("mua 2 món mà %d yêu cầu được nhận, tổng %d món xin trả — "+
			"mỗi món thừa là một lần hoàn tiền thừa", created, q)
	}
}

// TestSimultaneousResendsShareOneReturn: bấm liên tiếp với CÙNG khóa.
//
// Mọi lượt tra khóa trước khi lượt nào kịp ghi, nên chỉ lần tra BÊN TRONG
// giao dịch mới thấy yêu cầu của lượt thắng.
func TestSimultaneousResendsShareOneReturn(t *testing.T) {
	a := newAPITest(t)
	orderID, lineID := a.returnQuantityTwo(t)
	a.holdWrites(t, "return_request")

	replies := a.callInParallel(4, http.MethodPost,
		"/api/v1/orders/"+orderID+"/returns", map[string]any{
			"lines": []any{map[string]any{
				"order_line_id": lineID, "quantity": 1, "reason_code": "DEFECTIVE",
			}},
		}, merge(idemKey(), map[string]string{"X-Guest-Phone": "0900321321"}))

	for _, r := range replies {
		if r.code != http.StatusCreated {
			t.Errorf("HTTP %d, mọi lượt cần 201 — %s", r.code, r.raw)
		}
	}
	if n, q := a.requestedQuantity(t, orderID); n != 1 || q != 1 {
		t.Errorf("có %d yêu cầu, %d món — cần đúng 1 yêu cầu, 1 món", n, q)
	}
}
