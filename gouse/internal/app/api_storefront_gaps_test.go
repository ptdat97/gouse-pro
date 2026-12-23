package app

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/types"
	"github.com/fashion-commerce/platform/internal/modules/promotion"
)

// issueCoupon tạo chương trình ĐANG CHẠY kèm một mã, cho sửa từng điều kiện.
func (a *apiTest) issueCoupon(
	t *testing.T, code string, adjust func(*promotion.CreatePromotionRequest),
) string {
	t.Helper()
	ctx := context.Background()
	req := promotion.CreatePromotionRequest{
		Name: "Thử " + code, Kind: "COUPON",
		DiscountType: "PERCENTAGE", DiscountBPS: 1000,
		StartsAt: types.Now().Add(-time.Hour), EndsAt: types.Now().Add(24 * time.Hour),
		Currency: "VND",
	}
	if adjust != nil {
		adjust(&req)
	}
	pr, err := a.mods.promotion.CreatePromotion(ctx, req)
	if err != nil {
		t.Fatalf("tạo chương trình: %v", err)
	}
	if err := a.mods.promotion.ActivatePromotion(ctx, pr.ID); err != nil {
		t.Fatalf("kích hoạt: %v", err)
	}
	if _, err := a.mods.promotion.CreateCoupon(ctx, promotion.CreateCouponRequest{
		PromotionID: pr.ID, Code: code,
	}); err != nil {
		t.Fatalf("tạo mã: %v", err)
	}
	return pr.ID
}

func amountOf(t *testing.T, body map[string]any, field string) int64 {
	t.Helper()
	m, _ := body[field].(map[string]any)
	n, ok := m["amount"].(float64)
	if !ok {
		t.Fatalf("thiếu %s trong %v", field, body)
	}
	return int64(n)
}

// TestARejectedCouponTellsTheCustomerWhy — P3-104.
//
// Mã gõ sai là chuyện thường ngày. Trước đây MỌI mã bị từ chối đều trả 500
// "Đã có lỗi xảy ra, vui lòng thử lại".
func TestARejectedCouponTellsTheCustomerWhy(t *testing.T) {
	a := newAPITest(t)
	a.issueCoupon(t, "TOITHIEU104", func(r *promotion.CreatePromotionRequest) {
		r.MinOrderAmount = 900_000_000
	})
	a.issueCoupon(t, "CHUATOI104", func(r *promotion.CreatePromotionRequest) {
		r.StartsAt = types.Now().Add(time.Hour)
	})
	checkoutID := a.buildCheckoutReadyToComplete("tuchoi104@example.com", "0900104104")
	path := "/api/v1/checkout/" + checkoutID

	for code, want := range map[string]string{
		"KHONGCO104":  "Mã giảm giá không tồn tại",
		"TOITHIEU104": "Đơn hàng chưa đạt giá trị tối thiểu của mã này",
		"CHUATOI104":  "Mã giảm giá chưa tới ngày áp dụng",
	} {
		res := a.call(http.MethodPost, path+"/coupon", map[string]any{"code": code}, idemKey())
		requireError(t, res, http.StatusUnprocessableEntity, "COUPON_NOT_APPLICABLE")
		e, _ := res.body["error"].(map[string]any)
		if e["message"] != want {
			t.Errorf("%s: message = %q, cần %q", code, e["message"], want)
		}
	}

	// Bị từ chối thì phiên giữ nguyên.
	res := a.call(http.MethodGet, path, nil, nil)
	if _, present := res.body["coupon_code"]; present || amountOf(t, res.body, "discount_amount") != 0 {
		t.Errorf("phiên bị đổi sau khi mã bị từ chối: %s", res.raw)
	}
}

// TestAFreeShippingCouponSurvivesAShippingChange — P3-104.
//
// Khách nhập mã rồi mới chọn (hay đổi) cách giao là thứ tự bình thường. Trước
// đây lượt chọn ấy tính lại phí từ đầu và thu tiền ship như không có mã.
func TestAFreeShippingCouponSurvivesAShippingChange(t *testing.T) {
	a := newAPITest(t)
	promotionID := a.issueCoupon(t, "FREESHIP104", func(r *promotion.CreatePromotionRequest) {
		r.Kind, r.DiscountType, r.DiscountBPS = "FREE_SHIPPING", "FREE_SHIP", 0
	})
	checkoutID := a.buildCheckoutReadyToComplete("freeship104@example.com", "0900104105")
	path := "/api/v1/checkout/" + checkoutID

	res := a.call(http.MethodGet, path, nil, nil)
	feeBefore := amountOf(t, res.body, "shipping_fee")
	if feeBefore == 0 {
		t.Fatal("đơn thử không có phí ship nên bài này không đo được gì")
	}

	res = a.call(http.MethodPost, path+"/coupon", map[string]any{"code": "FREESHIP104"}, idemKey())
	if res.code != http.StatusOK || amountOf(t, res.body, "shipping_fee") != 0 {
		t.Fatalf("áp mã: HTTP %d — %s", res.code, res.raw)
	}
	if res.body["coupon_code"] != "FREESHIP104" {
		t.Errorf("coupon_code = %v — giao diện không biết mã đang áp", res.body["coupon_code"])
	}

	res = a.call(http.MethodPatch, path+"/shipping-method",
		map[string]any{"shipping_method": "EXPRESS"}, idemKey())
	if fee := amountOf(t, res.body, "shipping_fee"); res.code != http.StatusOK || fee != 0 {
		t.Errorf("đổi cách giao: HTTP %d, phí ship %d, cần 0 — mã mất tác dụng", res.code, fee)
	}

	// Gỡ mã thì quyền miễn phí đi theo.
	a.call(http.MethodPatch, path+"/shipping-method",
		map[string]any{"shipping_method": "STANDARD"}, idemKey())
	res = a.call(http.MethodDelete, path+"/coupon", nil, idemKey())
	if fee := amountOf(t, res.body, "shipping_fee"); fee != feeBefore {
		t.Errorf("gỡ mã: phí ship %d, cần %d", fee, feeBefore)
	}

	// Đi trọn đơn: đơn thật không thu phí, và lượt dùng được ghi.
	a.call(http.MethodPost, path+"/coupon", map[string]any{"code": "FREESHIP104"}, idemKey())
	res = a.call(http.MethodPost, path+"/complete", map[string]any{"payment_method": "COD"}, idemKey())
	if res.code != http.StatusOK && res.code != http.StatusCreated {
		t.Fatalf("đặt đơn: HTTP %d — %s", res.code, res.raw)
	}
	placed, _ := res.body["order"].(map[string]any)
	var fee int64
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT shipping_fee FROM "order" WHERE id = $1`, placed["id"]).Scan(&fee); err != nil {
		t.Fatalf("đọc đơn: %v", err)
	}
	if fee != 0 {
		t.Errorf("đơn thu %d tiền ship dù mã miễn phí", fee)
	}
	a.emitEvent(t)
	if n, _ := a.validUsesLeft(t, promotionID); n != 1 {
		t.Errorf("ghi %d lượt dùng mã, cần 1", n)
	}
}

// TestACustomerCanRemoveAWishlistItem: bỏ lỡ tay lưu, và chỉ bỏ của MÌNH.
func TestACustomerCanRemoveAWishlistItem(t *testing.T) {
	a := newAPITest(t)
	var productID string
	if err := a.db.Pool().QueryRow(context.Background(),
		`SELECT id FROM product LIMIT 1`).Scan(&productID); err != nil {
		t.Skip("không có sản phẩm nào")
	}
	mine := bearer(a.registerAndLogIn(newEmail("boluu")))
	other := bearer(a.registerAndLogIn(newEmail("boluukhac")))
	saved := func(h map[string]string) int {
		res := a.call(http.MethodGet, "/api/v1/me/wishlist", nil, h)
		data, _ := res.body["data"].([]any)
		return len(data)
	}
	for _, h := range []map[string]string{mine, other} {
		if res := a.call(http.MethodPost, "/api/v1/me/wishlist",
			map[string]any{"product_id": productID}, merge(idemKey(), h)); res.code != http.StatusCreated {
			t.Fatalf("lưu: HTTP %d — %s", res.code, res.raw)
		}
	}

	path := "/api/v1/me/wishlist/" + productID
	if res := a.call(http.MethodDelete, path, nil, nil); res.code != http.StatusUnauthorized {
		t.Errorf("chưa đăng nhập: HTTP %d, cần 401", res.code)
	}
	for range 2 { // gọi lại vẫn là 204
		if res := a.call(http.MethodDelete, path, nil, mine); res.code != http.StatusNoContent {
			t.Errorf("bỏ lưu: HTTP %d, cần 204 — %s", res.code, res.raw)
		}
	}
	if m, o := saved(mine), saved(other); m != 0 || o != 1 {
		t.Errorf("còn %d món của mình (cần 0), %d món của người khác (cần 1)", m, o)
	}
}
