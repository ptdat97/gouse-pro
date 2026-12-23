package app

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
)

// TestCatalogPagingThroughHTTP: `limit` và `cursor` khai trong đặc tả từ đầu mà
// máy chủ bỏ qua cả hai, nên sản phẩm thứ 51 không ai tới được.
func TestCatalogPagingThroughHTTP(t *testing.T) {
	a := newAPITest(t)
	name := a.cloneSampleProduct(t, 2)
	var active, named int
	if err := a.db.Pool().QueryRow(context.Background(), `
		SELECT count(*), count(*) FILTER (WHERE strpos(lower(name), lower($1)) > 0)
		  FROM product WHERE status = 'ACTIVE'`, name).Scan(&active, &named); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		route, key string
		want       int
	}{
		{"/api/v1/products?limit=1", "data", active},
		{"/api/v1/search?limit=1&q=" + url.QueryEscape(name), "products", named},
	} {
		seen, cursor := map[string]bool{}, ""
		for page := 0; ; page++ {
			if page > tc.want {
				t.Fatalf("%s: phân trang không kết thúc", tc.route)
			}
			res := a.call(http.MethodGet, tc.route+"&cursor="+cursor, nil, nil)
			if res.code != http.StatusOK {
				t.Fatalf("%s: HTTP %d — %s", tc.route, res.code, res.raw)
			}
			items, _ := res.body[tc.key].([]any)
			if len(items) != 1 {
				t.Fatalf("%s: trang %d có %d sản phẩm, cần 1", tc.route, page, len(items))
			}
			id := items[0].(map[string]any)["id"].(string)
			if seen[id] {
				t.Fatalf("%s: %s xuất hiện hai lần", tc.route, id)
			}
			seen[id] = true

			pagination := res.body["pagination"].(map[string]any)
			next, _ := pagination["next_cursor"].(string)
			if pagination["has_more"] != (next != "") {
				t.Fatalf("%s: has_more và next_cursor nói ngược nhau: %v", tc.route, pagination)
			}
			if next == "" {
				break
			}
			cursor = next
		}
		if len(seen) != tc.want {
			t.Errorf("%s: lật hết trang thấy %d sản phẩm, cần %d", tc.route, len(seen), tc.want)
		}
	}
}

// cloneSampleProduct nhân sản phẩm mẫu thêm `copies` bản, trả về tên chung của chúng.
func (a *apiTest) cloneSampleProduct(t *testing.T, copies int) (name string) {
	t.Helper()
	ctx := context.Background()
	for range copies {
		id := ids.MustNew(ids.PrefixProduct).String()
		tag, err := a.db.Pool().Exec(ctx, `
			INSERT INTO product
			SELECT (jsonb_populate_record(p, jsonb_build_object('id', $1::text, 'slug', lower($1::text)))).*
			  FROM product p WHERE status = 'ACTIVE' ORDER BY id LIMIT 1`, id)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("nhân sản phẩm mẫu: %d dòng, %v", tag.RowsAffected(), err)
		}
		t.Cleanup(func() {
			if _, err := a.db.Pool().Exec(ctx, `DELETE FROM product WHERE id = $1`, id); err != nil {
				t.Errorf("dọn sản phẩm: %v", err)
			}
		})
	}
	if err := a.db.Pool().QueryRow(ctx, `
		SELECT name FROM product WHERE status = 'ACTIVE' ORDER BY id LIMIT 1`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestCatalogSearchAppliesFilters(t *testing.T) {
	a := newAPITest(t)
	name := a.cloneSampleProduct(t, 0)
	size, _ := a.sampleSizeAndColorFamily(t)
	for value, wantAny := range map[string]bool{size: true, "SIZE-KHONG-CO": false} {
		res := a.call(http.MethodGet, "/api/v1/search?q="+url.QueryEscape(name)+
			"&size="+url.QueryEscape(value), nil, nil)
		items, _ := res.body["products"].([]any)
		if res.code != http.StatusOK || (len(items) > 0) != wantAny {
			t.Errorf("tìm %q size %q: HTTP %d, %d sản phẩm", name, value, res.code, len(items))
		}
	}
}

func TestCatalogRejectsBadPagingParameters(t *testing.T) {
	a := newAPITest(t)
	for _, base := range []string{"/api/v1/products?", "/api/v1/search?q=ao&"} {
		// "cHJkX3h4eA" giải mã được nhưng không phải mã sản phẩm.
		for _, bad := range []string{"limit=0", "limit=101", "limit=x", "cursor=!!", "cursor=cHJkX3h4eA", "category_id=x"} {
			if res := a.call(http.MethodGet, base+bad, nil, nil); res.code != http.StatusBadRequest {
				t.Errorf("%s%s: HTTP %d, cần 400", base, bad, res.code)
			}
		}
	}
}

// TestEveryOfferedSizeHasProducts: bộ lọc không được mời khách bấm vào chỗ trống.
func TestEveryOfferedSizeHasProducts(t *testing.T) {
	a := newAPITest(t)
	res := a.call(http.MethodGet, "/api/v1/products/sizes", nil, nil)
	if res.code != http.StatusOK {
		t.Fatalf("HTTP %d — %s", res.code, res.raw)
	}
	sizes, _ := res.body["data"].([]any)
	if len(sizes) == 0 {
		t.Fatal("dữ liệu mẫu có size mà danh sách size rỗng")
	}
	for _, size := range sizes {
		if a.countProducts(t, "size="+url.QueryEscape(size.(string))) == 0 {
			t.Errorf("size %v được mời chọn mà không có sản phẩm nào", size)
		}
	}
}
