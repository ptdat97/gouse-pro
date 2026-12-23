package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	productdom "github.com/fashion-commerce/platform/internal/modules/product/domain"
	productpg "github.com/fashion-commerce/platform/internal/modules/product/infrastructure/postgres"
)

const takedownReason = "Khách báo hàng giả, thương hiệu đã xác nhận"

func asUser(token string) map[string]string {
	return merge(idemKey(), map[string]string{"Authorization": "Bearer " + token})
}

// sellableProduct trả một offer khách mua được cùng sản phẩm của nó.
func (a *apiTest) sellableProduct(t *testing.T) (offerID, productID string) {
	t.Helper()
	offerID = a.findSellableOffer()
	if offerID == "" {
		t.Fatal("dữ liệu mẫu không có offer nào bán được")
	}
	productID = a.productOfOffer(t, offerID)
	return offerID, productID
}

func (a *apiTest) productOfOffer(t *testing.T, offerID string) string {
	t.Helper()
	var id string
	err := a.db.Pool().QueryRow(context.Background(), `
		SELECT v.product_id FROM offer o
		  JOIN sku s ON s.id = o.sku_id JOIN variant v ON v.id = s.variant_id
		 WHERE o.id = $1`, offerID).Scan(&id)
	if err != nil {
		t.Fatalf("tìm sản phẩm của offer: %v", err)
	}
	return id
}

func (a *apiTest) staffProductAction(token, productID, action, reason string) reply {
	return a.call(http.MethodPost, "/api/v1/admin/products/"+productID+"/"+action,
		map[string]any{"reason": reason}, asUser(token))
}

// takeDownForTest gỡ sản phẩm và trả nó về chỗ cũ khi bài test xong: cả gói dùng
// chung một database.
func (a *apiTest) takeDownForTest(t *testing.T, token, productID string) {
	t.Helper()
	res := a.staffProductAction(token, productID, "take-down", takedownReason)
	if res.code != http.StatusOK {
		t.Fatalf("gỡ sản phẩm: HTTP %d — %s", res.code, res.raw)
	}
	t.Cleanup(func() {
		a.staffProductAction(token, productID, "restore", "Trả lại dữ liệu mẫu sau bài test")
	})
}

func cartAvailability(res reply, offerID string) string {
	cart := res.body
	if nested, ok := cart["cart"].(map[string]any); ok {
		cart = nested
	}
	var found string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if x["offer_id"] == offerID {
				found, _ = x["availability"].(string)
			}
			for _, child := range x {
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(cart)
	return found
}

// Điều kiện xong của CORE-7: gỡ rồi khách không mua được, KỂ CẢ hàng đã nằm trong
// giỏ và phiên thanh toán đã mở.
func TestTakenDownProductCannotBeBoughtAnywhere(t *testing.T) {
	a := newAPITest(t)
	staff := a.createAccountWithRole(t, "OPS_MERCHANDISING")
	offerID, otherOffer := a.twoOffersDifferentSellers(t)
	productID, otherProduct := a.productOfOffer(t, offerID), a.productOfOffer(t, otherOffer)
	checkoutID := a.buildCheckoutReadyToComplete("takedown@example.com", "0900111333")

	if got := cartAvailability(a.call(http.MethodGet, "/api/v1/cart", nil, nil), offerID); got != "IN_STOCK" {
		t.Fatalf("trước khi gỡ, món trong giỏ = %q", got)
	}
	ordersBefore := a.countRows(`"order"`, "")
	offersBefore := a.countRows("offer", "status = 'ACTIVE'")

	a.takeDownForTest(t, staff, productID)

	if res := a.call(http.MethodGet, "/api/v1/products/"+productID, nil, nil); res.code != http.StatusNotFound {
		t.Errorf("trang sản phẩm: HTTP %d, cần 404", res.code)
	}
	if res := a.call(http.MethodGet, "/api/v1/products/"+productID+"/offers", nil, nil); strings.Contains(res.raw, `"is_sellable":true`) {
		t.Errorf("danh sách chào bán vẫn cho mua: %s", res.raw)
	}
	if got := cartAvailability(a.call(http.MethodGet, "/api/v1/cart", nil, nil), offerID); got != "UNAVAILABLE" {
		t.Errorf("món trong giỏ = %q, cần UNAVAILABLE", got)
	}

	// Phiên đã mở TRƯỚC khi gỡ, đủ địa chỉ, chỉ còn bấm đặt hàng.
	res := a.call(http.MethodPost, "/api/v1/checkout/"+checkoutID+"/complete",
		map[string]any{"payment_method": "COD"}, idemKey())
	if res.code != http.StatusUnprocessableEntity || !strings.Contains(res.raw, "OFFER_NOT_AVAILABLE") {
		t.Errorf("hoàn tất phiên mở từ trước: HTTP %d — %s", res.code, res.raw)
	}
	if after := a.countRows(`"order"`, ""); after != ordersBefore {
		t.Errorf("số đơn %d → %d: hàng bị gỡ vẫn thành đơn", ordersBefore, after)
	}

	// Chỉ đụng MỘT sản phẩm: chào bán không đổi, nhà bán không bị đình chỉ.
	if after := a.countRows("offer", "status = 'ACTIVE'"); after != offersBefore {
		t.Errorf("gỡ một sản phẩm đổi trạng thái %d chào bán", offersBefore-after)
	}
	if res := a.call(http.MethodGet, "/api/v1/products/"+otherProduct+"/offers", nil, nil); !strings.Contains(res.raw, `"is_sellable":true`) {
		t.Errorf("sản phẩm KHÁC cũng ngừng bán: %s", res.raw)
	}
}

// Khách có hai món, một món bị gỡ: phải mua được món còn lại, không mắc kẹt với
// phiên cũ.
func TestCheckoutReopensWithoutTheTakenDownItem(t *testing.T) {
	a := newAPITest(t)
	staff := a.createAccountWithRole(t, "ADMIN")
	removedOffer, keptOffer := a.twoOffersDifferentSellers(t)
	productID := a.productOfOffer(t, removedOffer)
	if productID == a.productOfOffer(t, keptOffer) {
		t.Fatal("hai món cùng một sản phẩm — bài test không kiểm được gì")
	}

	var cartID string
	for _, offer := range []string{removedOffer, keptOffer} {
		res := a.call(http.MethodPost, "/api/v1/cart/items",
			map[string]any{"offer_id": offer, "quantity": 1}, idemKey())
		if res.code != http.StatusOK {
			t.Fatalf("thêm vào giỏ: HTTP %d — %s", res.code, res.raw)
		}
		cartID, _ = res.body["cart"].(map[string]any)["id"].(string)
	}
	first := a.openCheckoutFromCart(t, cartID, "reopen@example.com", "0900111444")

	a.takeDownForTest(t, staff, productID)

	second := a.openCheckoutFromCart(t, cartID, "reopen@example.com", "0900111444")
	if second == first {
		t.Fatal("trả lại phiên cũ có món bị gỡ — khách mắc kẹt tới khi hết hạn")
	}
	res := a.call(http.MethodPost, "/api/v1/checkout/"+second+"/complete",
		map[string]any{"payment_method": "COD"}, idemKey())
	if res.code != http.StatusCreated && res.code != http.StatusOK {
		t.Fatalf("mua món còn lại: HTTP %d — %s", res.code, res.raw)
	}
	held := a.countBySQL(t, `SELECT count(*) FROM reservation WHERE checkout_id = $1 AND status = 'ACTIVE'`, first)
	if held != 0 {
		t.Errorf("phiên cũ còn giữ %d lô hàng", held)
	}
}

func TestTakedownIsAuditedAndNeedsARealReason(t *testing.T) {
	a := newAPITest(t)
	staff := a.createAccountWithRole(t, "OPS_MERCHANDISING")
	_, productID := a.sellableProduct(t)

	for _, reason := range []string{"", "vi phạm", "xxxxxxxxxxxxxxxxxxxxxxxx"} {
		if res := a.staffProductAction(staff, productID, "take-down", reason); res.code != http.StatusBadRequest {
			t.Errorf("lý do %q: HTTP %d, cần 400", reason, res.code)
		}
	}
	// Lý do bị bác SAU khi đã ghi sản phẩm: giao dịch phải hoàn tác cả hai.
	if n := a.countRows("product", "id = $1 AND status = 'ACTIVE'", productID); n != 1 {
		t.Fatal("lý do bị bác mà sản phẩm đã bị gỡ")
	}

	before := a.auditCount(t, "product.take_down", productID)
	a.takeDownForTest(t, staff, productID)
	if got := a.auditCount(t, "product.take_down", productID) - before; got != 1 {
		t.Errorf("vết gỡ hàng = %d, cần 1", got)
	}

	restores := a.auditCount(t, "product.restore", productID)
	if res := a.staffProductAction(staff, productID, "restore", "Nhà bán đã nộp hóa đơn nhập hàng"); res.code != http.StatusOK || res.body["status"] != "ACTIVE" {
		t.Fatalf("khôi phục: HTTP %d — %s", res.code, res.raw)
	}
	if got := a.auditCount(t, "product.restore", productID) - restores; got != 1 {
		t.Errorf("vết khôi phục = %d, cần 1", got)
	}
}

type ownedProduct struct {
	id, slug, sellerID, sellerToken, staffToken string
}

func (p ownedProduct) path(suffix string) string { return "/api/v1/seller/products/" + p.id + suffix }

// buildOwnedProduct dựng một sản phẩm ĐANG BÁN của một nhà bán, qua API thật.
func (a *apiTest) buildOwnedProduct(t *testing.T) ownedProduct {
	t.Helper()
	sellerID := a.sampleSellerID(t)
	p := ownedProduct{
		sellerID: sellerID, sellerToken: a.createSellerToken(t, sellerID),
		staffToken: a.createAccountWithRole(t, "OPS_MERCHANDISING"),
		slug:       "takedown-" + strings.ToLower(ids.MustNew(ids.PrefixRequest).String()[22:]),
	}
	brandID, chartID, categoryID := a.openBrandAndSizeChart(t)
	res := a.call(http.MethodPost, "/api/v1/seller/products", map[string]any{
		"brand_id": brandID, "category_id": categoryID, "size_chart_id": chartID,
		"name": "Áo thử gỡ " + p.slug, "slug": p.slug, "description": "Dựng cho bài test gỡ hàng.",
		"material_composition": "100% cotton", "product_type": "TOP", "gender_target": "UNISEX",
		"images": []string{"https://cdn.example.com/a.jpg"},
	}, asUser(p.sellerToken))
	p.id, _ = res.body["id"].(string)
	if p.id == "" {
		t.Fatalf("tạo sản phẩm: HTTP %d — %s", res.code, res.raw)
	}
	a.requireOK(t, "thêm biến thể", a.importRows(p, importRow("Đen", "M", p.code(1))))
	a.publishOwned(t, p)
	return p
}

func (p ownedProduct) code(n int) string { return fmt.Sprintf("%s-%d", strings.ToUpper(p.slug), n) }

func (a *apiTest) publishOwned(t *testing.T, p ownedProduct) {
	t.Helper()
	a.requireOK(t, "gửi duyệt", a.call(http.MethodPost, p.path("/submit"), nil, asUser(p.sellerToken)))
	a.requireOK(t, "duyệt", a.call(http.MethodPost, "/api/v1/admin/products/"+p.id+"/approve", nil, asUser(p.staffToken)))
}

func (a *apiTest) requireOK(t *testing.T, step string, res reply) reply {
	t.Helper()
	if res.code != http.StatusOK {
		t.Fatalf("%s: HTTP %d — %s", step, res.code, res.raw)
	}
	return res
}

func TestSellerPausesOwnProductButCannotUndoATakedown(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	seller := func(action string) reply { return a.call(http.MethodPost, p.path(action), nil, asUser(p.sellerToken)) }

	if res := a.requireOK(t, "ngừng bán", seller("/pause")); res.body["status"] != "INACTIVE" || res.body["takedown"] != nil {
		t.Fatalf("ngừng bán: %s", res.raw)
	}
	if res := a.requireOK(t, "bán lại", seller("/resume")); res.body["status"] != "ACTIVE" {
		t.Fatalf("bán lại: %s", res.raw)
	}

	a.requireOK(t, "gỡ", a.staffProductAction(p.staffToken, p.id, "take-down", takedownReason))
	if res := seller("/resume"); res.code != http.StatusConflict {
		t.Errorf("nhà bán tự bật lại hàng bị gỡ: HTTP %d — %s", res.code, res.raw)
	}
	list := a.call(http.MethodGet, "/api/v1/seller/products?status=INACTIVE", nil, asUser(p.sellerToken))
	if !strings.Contains(list.raw, takedownReason) {
		t.Error("nhà bán không đọc được lý do gỡ")
	}

	// Khắc phục: sửa → chờ duyệt → duyệt, và lần duyệt ấy để lại vết.
	res := a.requireOK(t, "sửa", a.call(http.MethodPatch, p.path(""),
		map[string]any{"description": "Mô tả đã sửa theo lý do gỡ."}, asUser(p.sellerToken)))
	if res.body["status"] != "PENDING_REVIEW" || res.body["takedown"] == nil {
		t.Fatalf("sau khi sửa: %s", res.raw)
	}
	res = a.requireOK(t, "duyệt lại", a.call(http.MethodPost, "/api/v1/admin/products/"+p.id+"/approve", nil, asUser(p.staffToken)))
	if res.body["status"] != "ACTIVE" || res.body["takedown"] != nil {
		t.Fatalf("sau khi duyệt lại: %s", res.raw)
	}
	if got := a.auditCount(t, "product.restore", p.id); got != 1 {
		t.Errorf("duyệt lại hàng từng bị gỡ để lại %d vết, cần 1", got)
	}
}

func TestSellerCannotTouchAnotherShopsProduct(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	otherID := a.oneRow(t, `SELECT id FROM seller WHERE status = 'ACTIVE' AND id <> '`+p.sellerID+`' LIMIT 1`, "không có nhà bán thứ hai")
	p.sellerToken = a.createSellerToken(t, otherID)

	for name, res := range map[string]reply{
		"ngừng bán": a.call(http.MethodPost, p.path("/pause"), nil, asUser(p.sellerToken)),
		"bán lại":   a.call(http.MethodPost, p.path("/resume"), nil, asUser(p.sellerToken)),
		"nhập tệp":  a.importRows(p, importRow("Đỏ", "L", p.code(9))),
	} {
		if res.code != http.StatusNotFound {
			t.Errorf("%s hàng của gian khác: HTTP %d, cần 404", name, res.code)
		}
	}
}

// Nhà bán lưu bản đọc TRƯỚC lúc gỡ: không được ghi đè lên lệnh gỡ.
func TestStaleSellerSaveCannotEraseATakedown(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	ctx := context.Background()
	store := productpg.NewProductStore(a.db.Pool())

	stale, err := store.FindByID(ctx, ids.ID(p.id))
	if err != nil {
		t.Fatal(err)
	}
	a.requireOK(t, "gỡ", a.staffProductAction(p.staffToken, p.id, "take-down", takedownReason))
	if err := store.Save(ctx, stale); !errors.Is(err, productdom.ErrConcurrentUpdate) {
		t.Fatalf("lưu bản cũ: %v, cần ErrConcurrentUpdate", err)
	}
	got, err := a.mods.product.Service().GetProduct(ctx, ids.ID(p.id))
	if err != nil || !got.IsTakenDown() || got.IsVisibleToCustomer() {
		t.Fatalf("lệnh gỡ đã bị ghi đè: %v", err)
	}
}

func TestStaffFindsProductsByLinkNameAndStatus(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	find := func(query string) reply {
		return a.call(http.MethodGet, "/api/v1/admin/products?"+query, nil, asUser(p.staffToken))
	}
	for _, query := range []string{
		"q=" + p.id, "q=" + p.slug,
		"q=https://shop.example.com/products/" + p.id + "%3Fcolor%3Dden",
		"status=ACTIVE&q=th%E1%BB%AD+g%E1%BB%A1+" + p.slug,
	} {
		res := find(query)
		if list, _ := res.body["data"].([]any); len(list) != 1 || !isInList(res, p.id) {
			t.Errorf("%s: HTTP %d, %d kết quả — cần đúng sản phẩm này", query, res.code, len(list))
		}
	}
	if res := find("status=INACTIVE&q=" + p.id); isInList(res, p.id) {
		t.Error("lọc theo trạng thái bị bỏ qua khi tìm bằng mã")
	}
	if res := find("status=LIVE"); res.code != http.StatusBadRequest {
		t.Errorf("trạng thái lạ: HTTP %d, cần 400", res.code)
	}

	// Đi hết mọi trang: không trùng, không sót.
	//
	// Cỡ trang tính theo số sản phẩm đang có: cỡ cố định lớn hơn dữ liệu mẫu thì
	// chỉ có một trang và ranh giới giữa hai trang không bao giờ được thử.
	total := a.countRows("product", "")
	limit := min(max(total/3, 1), 100)
	seen := map[string]bool{}
	cursor := ""
	for page := 0; page <= total; page++ {
		res := find(fmt.Sprintf("limit=%d&cursor=%s", limit, cursor))
		list, _ := res.body["data"].([]any)
		for _, item := range list {
			id, _ := item.(map[string]any)["id"].(string)
			if seen[id] {
				t.Fatalf("sản phẩm %s xuất hiện hai lần", id)
			}
			seen[id] = true
		}
		paging, _ := res.body["pagination"].(map[string]any)
		next, _ := paging["next_cursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	if total < 2 || len(seen) != total {
		t.Errorf("đi hết trang thấy %d sản phẩm, database có %d", len(seen), total)
	}
}
