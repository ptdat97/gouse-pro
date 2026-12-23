package product_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/application"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
	"github.com/fashion-commerce/platform/internal/modules/product/infrastructure/inmemory"
	productpg "github.com/fashion-commerce/platform/internal/modules/product/infrastructure/postgres"
	"github.com/fashion-commerce/platform/internal/platform/testdb"
)

// treeCatalog là catalog giả chỉ biết quan hệ cha con của danh mục.
type treeCatalog struct{ descendants map[ids.ID][]ids.ID }

func (treeCatalog) BrandExists(context.Context, ids.ID) (bool, error) { return true, nil }
func (treeCatalog) CanSellerSellBrand(context.Context, ids.ID, ids.ID) (bool, string, error) {
	return true, "", nil
}
func (treeCatalog) CategoryExists(context.Context, ids.ID) (bool, error) { return true, nil }
func (c treeCatalog) CategoryDescendants(_ context.Context, id ids.ID) ([]ids.ID, error) {
	return c.descendants[id], nil
}
func (treeCatalog) SizeChartExistsFor(context.Context, ids.ID, string) (ids.ID, bool, error) {
	return "", false, nil
}
func (treeCatalog) GetSizeChart(context.Context, ids.ID) (application.SizeChartInfo, bool, error) {
	return application.SizeChartInfo{}, false, nil
}

// publishProduct tạo một sản phẩm ĐANG BÁN với các size cho trước.
func publishProduct(
	t *testing.T, svc *application.Service, name string, category ids.ID, sizes ...string,
) *domain.Product {
	t.Helper()
	ctx := context.Background()
	p, err := svc.CreateProduct(ctx, application.CreateProductInput{
		BrandID: ids.MustNew(ids.PrefixBrand), CategoryID: category,
		SizeChartID: ids.MustNew(ids.PrefixSizeChart),
		Name:        name, Slug: strings.ToLower(ids.MustNew(ids.PrefixProduct).String()[4:]),
		Description: "Mô tả", MaterialComposition: "100% cotton",
		CareInstructions: "Giặt máy", OriginCountry: "VN",
		ProductType: domain.ProductTypeTop, GenderTarget: domain.GenderUnisex,
		Images: []string{"https://cdn.example.com/1.jpg"},
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	for _, size := range sizes {
		if _, err := svc.AddVariant(ctx, application.AddVariantInput{
			ProductID:  p.ID(),
			Attributes: map[string]string{"color": "Trắng", "size": size},
			Images:     []string{"https://cdn.example.com/1.jpg"},
			SKUs: []application.NewSKUInput{{
				Code: "SKU-" + ids.MustNew(ids.PrefixSKU).String()[4:], WeightGram: 300,
				Dimensions: domain.Dimensions{LengthMM: 300, WidthMM: 200, HeightMM: 40},
			}},
		}); err != nil {
			t.Fatalf("AddVariant: %v", err)
		}
	}
	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}
	if _, err := svc.Approve(ctx, p.ID()); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	return p
}

// eachStore chạy cùng một bài trên cả hai kho: khác nhau là một kho sai.
func eachStore(t *testing.T, c treeCatalog, run func(*testing.T, *application.Service)) {
	t.Helper()
	t.Run("postgres", func(t *testing.T) {
		db := testdb.Open(t)
		if _, err := db.Pool().Exec(context.Background(),
			"TRUNCATE product, variant, sku CASCADE"); err != nil {
			t.Fatalf("dọn danh mục: %v", err)
		}
		run(t, application.NewService(application.Deps{
			Products: productpg.NewProductStore(db.Pool()), Catalog: c,
		}))
	})
	t.Run("inmemory", func(t *testing.T) {
		run(t, application.NewService(application.Deps{
			Products: inmemory.NewProductStore(), Catalog: c,
		}))
	})
}

func pageNames(page application.ProductPage) []string { return sortedNames(page.Products) }

func TestPagesCoverEveryProductExactlyOnce(t *testing.T) {
	eachStore(t, treeCatalog{}, func(t *testing.T, svc *application.Service) {
		ctx := context.Background()
		category := ids.MustNew(ids.PrefixCategory)
		var published []*domain.Product
		for i := range 5 {
			published = append(published, publishProduct(t, svc, fmt.Sprintf("Áo %d", i), category, "M"))
		}

		seen := map[ids.ID]int{}
		f, pages := domain.Filter{Limit: 2}, 0
		for {
			page, err := svc.Browse(ctx, f)
			if err != nil {
				t.Fatalf("Browse: %v", err)
			}
			pages++
			for _, p := range page.Products {
				seen[p.ID()]++
			}
			// Một món ở trang ĐÃ đọc bị gỡ giữa chừng: phân trang theo số thứ tự
			// sẽ dồn hàng lên và bỏ sót một món.
			if pages == 1 {
				if _, err := svc.Deactivate(ctx, page.Products[0].ID()); err != nil {
					t.Fatalf("Deactivate: %v", err)
				}
			}
			if page.NextAfter.IsZero() {
				break
			}
			if pages > 5 {
				t.Fatal("phân trang không bao giờ kết thúc")
			}
			f.AfterID = page.NextAfter
		}
		if pages != 3 {
			t.Errorf("5 sản phẩm, 2 mỗi trang: cần 3 trang, có %d", pages)
		}
		for _, p := range published {
			if seen[p.ID()] != 1 {
				t.Errorf("%s xuất hiện %d lần, cần đúng 1", p.Name(), seen[p.ID()])
			}
		}
	})
}

func TestLastFullPageHasNoNextPage(t *testing.T) {
	eachStore(t, treeCatalog{}, func(t *testing.T, svc *application.Service) {
		category := ids.MustNew(ids.PrefixCategory)
		publishProduct(t, svc, "Áo A", category, "M")
		publishProduct(t, svc, "Áo B", category, "M")
		page, err := svc.Browse(context.Background(), domain.Filter{Limit: 2})
		if err != nil {
			t.Fatalf("Browse: %v", err)
		}
		if len(page.Products) != 2 || !page.NextAfter.IsZero() {
			t.Errorf("trang vừa đủ: %d sản phẩm, next=%q; cần 2 và rỗng",
				len(page.Products), page.NextAfter)
		}
	})
}

func TestCategoryIncludesItsDescendants(t *testing.T) {
	women, shirts, men := ids.MustNew(ids.PrefixCategory), ids.MustNew(ids.PrefixCategory), ids.MustNew(ids.PrefixCategory)
	c := treeCatalog{descendants: map[ids.ID][]ids.ID{women: {shirts}}}

	eachStore(t, c, func(t *testing.T, svc *application.Service) {
		ctx := context.Background()
		publishProduct(t, svc, "Khăn nữ", women, "OS")
		publishProduct(t, svc, "Áo nữ", shirts, "XL", "S", "m")
		publishProduct(t, svc, "Quần nam", men, "31", "M")

		// Hàng đã gỡ không được góp size: khách bấm vào sẽ thấy trang trống.
		hidden := publishProduct(t, svc, "Áo đã gỡ", shirts, "3XL")
		if _, err := svc.Deactivate(ctx, hidden.ID()); err != nil {
			t.Fatalf("Deactivate: %v", err)
		}

		for _, tc := range []struct {
			name     string
			category ids.ID
			want     []string
			sizes    []string
		}{
			{"cha gồm cả con", women, []string{"Khăn nữ", "Áo nữ"}, []string{"S", "m", "XL", "OS"}},
			{"con chỉ gồm con", shirts, []string{"Áo nữ"}, []string{"S", "m", "XL"}},
			// Mã lạ phải ra RỖNG, không phải ra toàn bộ cửa hàng.
			{"danh mục lạ", ids.MustNew(ids.PrefixCategory), []string{}, nil},
		} {
			page, err := svc.Browse(ctx, domain.Filter{Limit: 10, CategoryIDs: []ids.ID{tc.category}})
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got := pageNames(page); !slices.Equal(got, tc.want) {
				t.Errorf("%s: %v, cần %v", tc.name, got, tc.want)
			}
			sizes, err := svc.ListSizes(ctx, tc.category)
			if err != nil {
				t.Fatalf("%s: ListSizes: %v", tc.name, err)
			}
			if !slices.Equal(sizes, tc.sizes) {
				t.Errorf("%s: size %v, cần %v", tc.name, sizes, tc.sizes)
			}
		}

		// "m" và "M" là MỘT lựa chọn, vì bộ lọc size không phân biệt hoa thường.
		all, err := svc.ListSizes(ctx, "")
		if err != nil {
			t.Fatalf("ListSizes: %v", err)
		}
		if want := []string{"S", "M", "XL", "31", "OS"}; !slices.Equal(all, want) {
			t.Errorf("size toàn cửa hàng %v, cần %v", all, want)
		}
	})
}

func TestSearchCombinesWithFiltersAndTreatsWildcardsLiterally(t *testing.T) {
	eachStore(t, treeCatalog{}, func(t *testing.T, svc *application.Service) {
		ctx := context.Background()
		category := ids.MustNew(ids.PrefixCategory)
		publishProduct(t, svc, "Áo 100% cotton", category, "M")
		publishProduct(t, svc, "Áo linen", category, "L")

		for _, tc := range []struct {
			name string
			f    domain.Filter
			want []string
		}{
			{"theo tên", domain.Filter{Query: "áo"}, []string{"Áo 100% cotton", "Áo linen"}},
			{"kèm size", domain.Filter{Query: "áo", Sizes: []string{"L"}}, []string{"Áo linen"}},
			{"dấu phần trăm", domain.Filter{Query: "0%"}, []string{"Áo 100% cotton"}},
			{"dấu gạch dưới", domain.Filter{Query: "_"}, []string{}},
			{"dấu gạch chéo", domain.Filter{Query: `\`}, []string{}},
		} {
			tc.f.Limit = 10
			page, err := svc.Search(ctx, tc.f)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got := pageNames(page); !slices.Equal(got, tc.want) {
				t.Errorf("%s: %v, cần %v", tc.name, got, tc.want)
			}
		}
	})
}
