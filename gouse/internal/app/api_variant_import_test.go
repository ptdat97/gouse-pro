package app

import (
	"net/http"
	"strings"
	"testing"
)

func importRow(color, size, code string) map[string]any {
	return map[string]any{"color": color, "size": size, "sku_code": code, "weight_gram": 200}
}

func (a *apiTest) importRows(p ownedProduct, rows ...map[string]any) reply {
	if rows == nil {
		rows = []map[string]any{}
	}
	return a.call(http.MethodPost, p.path("/variants/import"), map[string]any{"rows": rows}, asUser(p.sellerToken))
}

func variantCount(res reply) int {
	list, _ := res.body["variants"].([]any)
	return len(list)
}

func TestVariantImportIsAllOrNothingAndReportsEveryRow(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	before := a.countRows("variant", "product_id = $1", p.id)

	broken := importRow("Be", "S", p.code(20))
	broken["weight_gram"] = -1
	badHex := importRow("Nâu", "S", p.code(21))
	badHex["color_hex"] = "nâu"
	res := a.importRows(p,
		importRow("Đỏ", "S", p.code(10)),                  // 0: đúng
		importRow("Đen", "M", p.code(11)),                 // 1: đã có trên sản phẩm
		importRow("đỏ", "s", p.code(12)),                  // 2: lặp dòng 0
		importRow("Đỏ", "L", strings.ToLower(p.code(10))), // 3: mã lặp dòng 0
		importRow("Đỏ", "XL", p.code(1)),                  // 4: mã đã có trên hệ thống
		importRow("Đỏ", "XXL", " "),                       // 5: thiếu mã
		importRow("", "", p.code(13)),                     // 6: thiếu cả màu và size
		broken,                                            // 7
		badHex,                                            // 8
	)
	if res.code != http.StatusBadRequest {
		t.Fatalf("tệp có lỗi: HTTP %d — %s", res.code, res.raw)
	}
	errorBody, _ := res.body["error"].(map[string]any)
	list, _ := errorBody["field_errors"].([]any)
	got := map[string]bool{}
	for _, item := range list {
		got[item.(map[string]any)["field"].(string)] = true
	}
	want := []string{
		"rows[1].color", "rows[2].color", "rows[3].sku_code", "rows[4].sku_code",
		"rows[5].sku_code", "rows[6].color", "rows[7].weight_gram", "rows[8].color_hex",
	}
	for _, field := range want {
		if !got[field] {
			t.Errorf("thiếu lỗi %s", field)
		}
	}
	if len(list) != len(want) {
		t.Errorf("%d lỗi, cần %d: %s", len(list), len(want), res.raw)
	}
	if after := a.countRows("variant", "product_id = $1", p.id); after != before {
		t.Errorf("tệp hỏng mà số biến thể %d → %d", before, after)
	}
}

func TestVariantImportOnALiveProductGoesBackToReview(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	res := a.requireOK(t, "nhập", a.importRows(p, importRow("Đỏ", "S", p.code(30)), importRow("Đỏ", "M", p.code(31))))
	if variantCount(res) != 3 || res.body["status"] != "PENDING_REVIEW" {
		t.Errorf("sau khi nhập: %d biến thể, %v", variantCount(res), res.body["status"])
	}
}

func TestVariantImportLimits(t *testing.T) {
	a := newAPITest(t)
	p := a.buildOwnedProduct(t)
	if res := a.importRows(p); res.code != http.StatusBadRequest {
		t.Errorf("tệp rỗng: HTTP %d", res.code)
	}
	rows := make([]map[string]any, 201)
	for i := range rows {
		rows[i] = importRow("Màu", p.code(100+i), p.code(100+i))
	}
	if res := a.importRows(p, rows...); res.code != http.StatusBadRequest {
		t.Errorf("201 dòng: HTTP %d", res.code)
	}
	if res := a.importRows(p, rows[:200]...); res.code != http.StatusOK || variantCount(res) != 201 {
		t.Errorf("200 dòng: HTTP %d, %d biến thể", res.code, variantCount(res))
	}
}
