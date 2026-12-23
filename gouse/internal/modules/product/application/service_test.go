package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/application"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
	"github.com/fashion-commerce/platform/internal/modules/product/infrastructure/inmemory"
)

var testNow = time.Date(2026, 8, 12, 10, 0, 0, 0, time.UTC)

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { return c.t }

// fakeCatalog giả lập module catalog.
//
// Viết tay thay vì dùng thư viện sinh mã: port chỉ có 3 phương thức, và
// bản giả viết tay cho phép mô tả rõ TÌNH HUỐNG NGHIỆP VỤ đang thử
// ("giấy ủy quyền hết hạn") thay vì chỉ khai báo giá trị trả về.
type fakeCatalog struct {
	brandExists   bool
	brandErr      error
	allowSell     bool
	denyReason    string
	sellErr       error
	sizeChartID   ids.ID
	sizeChartOK   bool
	sellCallCount int

	categoryMissing bool
	descendants     map[ids.ID][]ids.ID

	chart         *application.SizeChartInfo
	chartErr      error
	getChartCount int
}

func (f *fakeCatalog) BrandExists(context.Context, ids.ID) (bool, error) {
	return f.brandExists, f.brandErr
}

func (f *fakeCatalog) CanSellerSellBrand(context.Context, ids.ID, ids.ID) (bool, string, error) {
	f.sellCallCount++
	return f.allowSell, f.denyReason, f.sellErr
}

// CategoryExists: mặc định CÓ, trừ khi bài test đặt `categoryMissing`.
//
// Mặc định có để mọi bài test viết trước khi có kiểm tra này vẫn đo đúng
// thứ chúng đo.
func (f *fakeCatalog) CategoryExists(context.Context, ids.ID) (bool, error) {
	return !f.categoryMissing, nil
}

func (f *fakeCatalog) CategoryDescendants(_ context.Context, id ids.ID) ([]ids.ID, error) {
	return f.descendants[id], nil
}

func (f *fakeCatalog) SizeChartExistsFor(context.Context, ids.ID, string) (ids.ID, bool, error) {
	return f.sizeChartID, f.sizeChartOK, nil
}

func (f *fakeCatalog) GetSizeChart(context.Context, ids.ID) (application.SizeChartInfo, bool, error) {
	f.getChartCount++
	if f.chartErr != nil {
		return application.SizeChartInfo{}, false, f.chartErr
	}
	if f.chart == nil {
		return application.SizeChartInfo{}, false, nil
	}
	return *f.chart, true, nil
}

func newCatalogOK() *fakeCatalog {
	return &fakeCatalog{brandExists: true, allowSell: true}
}

func newService(t *testing.T, cat application.CatalogPort) *application.Service {
	t.Helper()
	return application.NewService(application.Deps{
		Products: inmemory.NewProductStore(),
		Catalog:  cat,
		Clock:    &fixedClock{t: testNow},
	})
}

func baseInput() application.CreateProductInput {
	return application.CreateProductInput{
		BrandID:             ids.MustNew(ids.PrefixBrand),
		CategoryID:          ids.MustNew(ids.PrefixCategory),
		SizeChartID:         ids.MustNew(ids.PrefixSizeChart),
		Name:                "Áo sơ mi linen Oxford",
		Slug:                "ao-so-mi-linen-oxford",
		Description:         "Áo sơ mi vải linen",
		MaterialComposition: "80% cotton, 20% linen",
		ProductType:         domain.ProductTypeTop,
		GenderTarget:        domain.GenderMen,
		Images:              []string{"https://cdn.example.com/1.jpg"},
	}
}

func TestCreateProduct(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())

	p, err := svc.CreateProduct(ctx, baseInput())
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	if p.Status() != domain.StatusDraft {
		t.Errorf("trạng thái = %q, mong DRAFT", p.Status())
	}
	if !p.IsPlatformCatalog() {
		t.Error("không truyền SellerID thì phải là danh mục chuẩn của nền tảng")
	}

	// Phải lưu thật, không chỉ trả về.
	got, err := svc.GetProduct(ctx, p.ID())
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if got.ID() != p.ID() {
		t.Error("sản phẩm không được lưu")
	}
}

func TestCreateProductRejectsUnknownBrand(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, &fakeCatalog{brandExists: false})

	if _, err := svc.CreateProduct(ctx, baseInput()); !errors.Is(err, application.ErrBrandNotFound) {
		t.Errorf("lỗi = %v, mong ErrBrandNotFound", err)
	}
}

// HÀNG RÀO CHỐNG HÀNG GIẢ. Seller không có ủy quyền không được tạo sản phẩm
// mang thương hiệu được bảo vệ.
func TestSellerWithoutPermissionCannotCreateProduct(t *testing.T) {
	ctx := context.Background()
	cat := &fakeCatalog{
		brandExists: true,
		allowSell:   false,
		denyReason:  "NO_AUTHORIZATION",
	}
	svc := newService(t, cat)

	in := baseInput()
	in.SellerID = ids.MustNew(ids.PrefixSeller)

	_, err := svc.CreateProduct(ctx, in)
	if !errors.Is(err, application.ErrNotAuthorized) {
		t.Fatalf("lỗi = %v, mong NotAuthorizedError", err)
	}

	// Lý do phải đi kèm để giao diện hiển thị hành động cụ thể.
	var authErr *application.NotAuthorizedError
	if !errors.As(err, &authErr) {
		t.Fatal("không lấy được chi tiết lỗi")
	}
	if authErr.Reason != "NO_AUTHORIZATION" {
		t.Errorf("lý do = %q, mong NO_AUTHORIZATION", authErr.Reason)
	}

	// Và KHÔNG được lưu gì.
	list, err := svc.ListProducts(ctx, domain.Filter{})
	if err != nil {
		t.Fatalf("ListProducts: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("đã lưu %d sản phẩm dù bị từ chối quyền bán", len(list))
	}
}

// Nền tảng tự tạo sản phẩm cho thương hiệu của mình thì KHÔNG cần kiểm tra
// ủy quyền — bắt buộc sẽ chặn chính own brand của nền tảng.
func TestPlatformProductNeedsNoSellPermissionCheck(t *testing.T) {
	ctx := context.Background()
	cat := &fakeCatalog{brandExists: true, allowSell: false, denyReason: "NO_AUTHORIZATION"}
	svc := newService(t, cat)

	if _, err := svc.CreateProduct(ctx, baseInput()); err != nil {
		t.Fatalf("nền tảng phải tạo được sản phẩm: %v", err)
	}
	if cat.sellCallCount != 0 {
		t.Errorf("đã gọi kiểm tra quyền bán %d lần, mong 0", cat.sellCallCount)
	}
}

// Bảng size gắn với (thương hiệu, loại sản phẩm) và catalog đã biết. Bắt
// người đăng bán tự tìm id là nguồn gốc của việc gắn sai hoặc bỏ trống.
func TestFallsBackToTheDefaultSizeChart(t *testing.T) {
	ctx := context.Background()
	sizeChartID := ids.MustNew(ids.PrefixSizeChart)
	cat := &fakeCatalog{
		brandExists: true, allowSell: true,
		sizeChartID: sizeChartID, sizeChartOK: true,
	}
	svc := newService(t, cat)

	in := baseInput()
	in.SizeChartID = "" // cố ý không chỉ định

	p, err := svc.CreateProduct(ctx, in)
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	if p.SizeChartID() != sizeChartID {
		t.Errorf("sizeChartID = %q, mong %q", p.SizeChartID(), sizeChartID)
	}
}

func TestAddVariantAndSKU(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())

	p, err := svc.CreateProduct(ctx, baseInput())
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}

	got, err := svc.AddVariant(ctx, application.AddVariantInput{
		ProductID:  p.ID(),
		Attributes: map[string]string{"color": "Trắng", "size": "M"},
		SKUs: []application.NewSKUInput{{
			Code:       "AO-WHT-M",
			WeightGram: 320,
			Dimensions: domain.Dimensions{LengthMM: 300, WidthMM: 220, HeightMM: 40},
		}},
	})
	if err != nil {
		t.Fatalf("AddVariant: %v", err)
	}
	if len(got.Variants()) != 1 || len(got.SKUs()) != 1 {
		t.Fatalf("biến thể = %d, SKU = %d, mong 1 và 1", len(got.Variants()), len(got.SKUs()))
	}

	// Tra ngược từ mã SKU phải ra đúng sản phẩm.
	bySKU, err := svc.GetProductBySKUCode(ctx, "AO-WHT-M")
	if err != nil {
		t.Fatalf("GetProductBySKUCode: %v", err)
	}
	if bySKU.ID() != p.ID() {
		t.Error("tra ngược mã SKU ra sản phẩm sai")
	}
}

// Quy tắc 1: mã SKU duy nhất toàn hệ thống, kể cả giữa hai sản phẩm khác nhau.
func TestCannotAddSKUWithACodeUsedElsewhere(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())

	p1, err := svc.CreateProduct(ctx, baseInput())
	if err != nil {
		t.Fatalf("CreateProduct p1: %v", err)
	}
	if _, err := svc.AddVariant(ctx, application.AddVariantInput{
		ProductID:  p1.ID(),
		Attributes: map[string]string{"color": "Trắng", "size": "M"},
		SKUs:       []application.NewSKUInput{{Code: "TRUNG-MA", WeightGram: 300}},
	}); err != nil {
		t.Fatalf("AddVariant p1: %v", err)
	}

	in2 := baseInput()
	in2.Slug = "san-pham-hai"
	p2, err := svc.CreateProduct(ctx, in2)
	if err != nil {
		t.Fatalf("CreateProduct p2: %v", err)
	}

	_, err = svc.AddVariant(ctx, application.AddVariantInput{
		ProductID:  p2.ID(),
		Attributes: map[string]string{"color": "Đen", "size": "L"},
		SKUs:       []application.NewSKUInput{{Code: "TRUNG-MA", WeightGram: 300}},
	})
	if !errors.Is(err, domain.ErrSKUCodeTaken) {
		t.Errorf("lỗi = %v, mong ErrSKUCodeTaken", err)
	}
}

func TestPublishLifecycleThroughTheService(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())

	p := createEligibleProduct(t, svc)

	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}
	got, err := svc.Approve(ctx, p.ID())
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}
	if !got.IsVisibleToCustomer() {
		t.Error("sản phẩm đã duyệt phải hiển thị cho khách")
	}

	// Trạng thái phải được LƯU, không chỉ đổi trong bộ nhớ.
	reload, err := svc.GetProduct(ctx, p.ID())
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if reload.Status() != domain.StatusActive {
		t.Errorf("trạng thái đã lưu = %q, mong ACTIVE", reload.Status())
	}
}

// Giữa lúc gửi duyệt và lúc duyệt có thể đã nhiều ngày — giấy ủy quyền có
// thể đã hết hạn. Không kiểm tra lại nghĩa là hàng không còn được phép bán
// vẫn lên sàn.
func TestRechecksSellPermissionBeforePublish(t *testing.T) {
	ctx := context.Background()
	cat := newCatalogOK()
	svc := newService(t, cat)

	in := baseInput()
	in.SellerID = ids.MustNew(ids.PrefixSeller)
	p, err := svc.CreateProduct(ctx, in)
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	if _, err := svc.AddVariant(ctx, application.AddVariantInput{
		ProductID:  p.ID(),
		Attributes: map[string]string{"color": "Trắng", "size": "M"},
		SKUs:       []application.NewSKUInput{{Code: "AO-M", WeightGram: 300}},
	}); err != nil {
		t.Fatalf("AddVariant: %v", err)
	}
	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}

	// Giấy ủy quyền hết hạn TRONG LÚC chờ duyệt.
	cat.allowSell = false
	cat.denyReason = "AUTHORIZATION_EXPIRED"

	if _, err := svc.Approve(ctx, p.ID()); !errors.Is(err, application.ErrNotAuthorized) {
		t.Fatalf("lỗi = %v, mong NotAuthorizedError", err)
	}

	// Và sản phẩm KHÔNG được lên sàn.
	reload, err := svc.GetProduct(ctx, p.ID())
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	if reload.IsVisibleToCustomer() {
		t.Error("sản phẩm hết hạn ủy quyền vẫn lên sàn")
	}
}

func TestRejectAndResubmit(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())
	p := createEligibleProduct(t, svc)

	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}
	got, err := svc.Reject(ctx, p.ID(), "Ảnh mờ, thiếu ảnh mặt sau")
	if err != nil {
		t.Fatalf("Reject: %v", err)
	}
	if got.Status() != domain.StatusDraft {
		t.Errorf("trạng thái = %q, mong DRAFT", got.Status())
	}
	if got.RejectionReason() == "" {
		t.Error("phải lưu lý do từ chối")
	}

	// Sửa xong gửi lại được.
	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Errorf("gửi lại sau khi bị từ chối: %v", err)
	}
}

// Sản phẩm chưa duyệt KHÔNG được lọt vào danh sách hiển thị cho khách.
func TestUnapprovedProductStaysOffCustomerPages(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())
	coll := ids.MustNew(ids.PrefixCollection)

	// Một sản phẩm đã duyệt.
	approved := createEligibleProduct(t, svc, func(in *application.CreateProductInput) {
		in.Slug = "da-duyet"
		in.CollectionID = coll
	})
	if _, err := svc.SubmitForReview(ctx, approved.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}
	if _, err := svc.Approve(ctx, approved.ID()); err != nil {
		t.Fatalf("Approve: %v", err)
	}

	// Một sản phẩm còn nháp trong CÙNG bộ sưu tập.
	createEligibleProduct(t, svc, func(in *application.CreateProductInput) {
		in.Slug = "con-nhap"
		in.CollectionID = coll
	})

	got, err := svc.ListVisibleByCollection(ctx, coll)
	if err != nil {
		t.Fatalf("ListVisibleByCollection: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("số sản phẩm hiển thị = %d, mong 1", len(got))
	}
	if got[0].Slug() != "da-duyet" {
		t.Errorf("lộ sản phẩm chưa duyệt: %q", got[0].Slug())
	}
}

// Quên truyền sellerID phải thành LỖI RÕ RÀNG, không được âm thầm trả về
// dữ liệu của tất cả seller.
func TestMissingSellerIDErrorsInsteadOfReturningEverything(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())
	createEligibleProduct(t, svc)

	got, err := svc.ListSellerProducts(ctx, "", "")
	if !errors.Is(err, application.ErrSellerRequired) {
		t.Errorf("lỗi = %v, mong ErrSellerRequired", err)
	}
	if len(got) != 0 {
		t.Errorf("trả về %d sản phẩm dù thiếu sellerID", len(got))
	}
}

func TestSellerOnlySeesItsOwnProducts(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())

	sellerA := ids.MustNew(ids.PrefixSeller)
	sellerB := ids.MustNew(ids.PrefixSeller)

	createEligibleProduct(t, svc, func(in *application.CreateProductInput) {
		in.Slug = "cua-a"
		in.SellerID = sellerA
	})
	createEligibleProduct(t, svc, func(in *application.CreateProductInput) {
		in.Slug = "cua-b"
		in.SellerID = sellerB
	})

	got, err := svc.ListSellerProducts(ctx, sellerA, "")
	if err != nil {
		t.Fatalf("ListSellerProducts: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("số sản phẩm = %d, mong 1", len(got))
	}
	if got[0].Slug() != "cua-a" {
		t.Errorf("lộ sản phẩm của seller khác: %q", got[0].Slug())
	}
}

// createEligibleProduct tạo sản phẩm đã đủ điều kiện gửi duyệt.
func createEligibleProduct(
	t *testing.T, svc *application.Service, mutate ...func(*application.CreateProductInput),
) *domain.Product {
	t.Helper()
	ctx := context.Background()

	in := baseInput()
	for _, m := range mutate {
		m(&in)
	}
	// Slug và mã SKU phải khác nhau giữa các lần gọi.
	p, err := svc.CreateProduct(ctx, in)
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}

	if _, err := svc.AddVariant(ctx, application.AddVariantInput{
		ProductID:  p.ID(),
		Attributes: map[string]string{"color": "Trắng", "size": "M"},
		SKUs: []application.NewSKUInput{{
			Code:       "SKU-" + string(p.ID()),
			WeightGram: 320,
			Dimensions: domain.Dimensions{LengthMM: 300, WidthMM: 220, HeightMM: 40},
		}},
	}); err != nil {
		t.Fatalf("AddVariant: %v", err)
	}

	got, err := svc.GetProduct(ctx, p.ID())
	if err != nil {
		t.Fatalf("GetProduct: %v", err)
	}
	return got
}

// ---------------------------------------------------------------- Tìm kiếm

// fakeSearchSignals ghi lại từ khóa của CẢ HAI loại tín hiệu tìm kiếm.
//
// Tách hai danh sách chứ không gộp: nhầm "không ra kết quả" với "có ra
// kết quả" là nhầm hai câu hỏi trái ngược nhau, và một bài test gộp chúng
// sẽ xanh cả khi mã phát nhầm loại.
type fakeSearchSignals struct {
	queries     []string // không ra kết quả
	withResults []string // có ra kết quả
	resultCount []int
	err         error
}

func (f *fakeSearchSignals) PublishSearchNoResult(_ context.Context, q string) error {
	f.queries = append(f.queries, q)
	return f.err
}

func (f *fakeSearchSignals) PublishSearchPerformed(
	_ context.Context, q string, n int,
) error {
	f.withResults = append(f.withResults, q)
	f.resultCount = append(f.resultCount, n)
	return f.err
}

func newServiceWithSignals(
	t *testing.T, cat application.CatalogPort, sig application.SearchSignalPublisher,
) *application.Service {
	t.Helper()
	return application.NewService(application.Deps{
		Products:      inmemory.NewProductStore(),
		Catalog:       cat,
		Clock:         &fixedClock{t: testNow},
		SearchSignals: sig,
	})
}

// Tìm không ra kết quả GHI TÍN HIỆU nhu cầu.
//
// Đây là dữ liệu mà bán hàng một mình không bao giờ cho biết: khách MUỐN
// gì mà nền tảng KHÔNG CÓ. Không ghi hôm nay thì không tạo ngược được.
func TestSearchWithNoResultsWritesASignal(t *testing.T) {
	sig := &fakeSearchSignals{}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)
	ctx := context.Background()

	found, err := svc.Search(ctx, domain.Filter{Query: "áo khoác dạ oversize", Limit: 20})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(found.Products) != 0 {
		t.Fatalf("kho rỗng phải trả 0 kết quả, nhận %d", len(found.Products))
	}

	if len(sig.queries) != 1 {
		t.Fatalf("phải ghi ĐÚNG 1 tín hiệu, nhận %d", len(sig.queries))
	}
	if sig.queries[0] != "áo khoác dạ oversize" {
		t.Errorf("từ khóa bị đổi: %q", sig.queries[0])
	}
}

// Tín hiệu ghi hỏng KHÔNG được làm hỏng tìm kiếm.
//
// Khách đang đợi kết quả, không đợi hệ thống ghi số liệu.
func TestFailedSignalWriteDoesNotBreakSearch(t *testing.T) {
	sig := &fakeSearchSignals{err: errors.New("outbox hỏng")}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)

	if _, err := svc.Search(context.Background(), domain.Filter{Query: "không có gì", Limit: 20}); err != nil {
		t.Errorf("ghi tín hiệu hỏng KHÔNG được trả lỗi cho khách: %v", err)
	}
}

// CÓ kết quả thì KHÔNG ghi tín hiệu.
//
// Ghi cả khi tìm thấy sẽ làm loãng tín hiệu: "nhu cầu không được đáp ứng"
// trộn lẫn với "nhu cầu đã đáp ứng" thì không dùng để lập kế hoạch được.
func TestResultsFoundWritesNoSignal(t *testing.T) {
	sig := &fakeSearchSignals{}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)
	ctx := context.Background()

	p := createEligibleProduct(t, svc)
	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}
	if _, err := svc.Approve(ctx, p.ID()); err != nil {
		t.Fatalf("Approve: %v", err)
	}

	found, err := svc.Search(ctx, domain.Filter{Query: "linen", Limit: 20})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(found.Products) == 0 {
		t.Fatal("phải tìm thấy sản phẩm theo từ khóa trong tên")
	}
	if len(sig.queries) != 0 {
		t.Errorf("có kết quả thì KHÔNG ghi tín hiệu, nhận %v", sig.queries)
	}
}

// Tìm kiếm KHÔNG lộ sản phẩm chưa duyệt.
func TestSearchHidesUnapprovedProducts(t *testing.T) {
	sig := &fakeSearchSignals{}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)
	ctx := context.Background()

	// Tạo nhưng KHÔNG duyệt.
	createEligibleProduct(t, svc)

	found, err := svc.Search(ctx, domain.Filter{Query: "linen", Limit: 20})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(found.Products) != 0 {
		t.Errorf("sản phẩm chưa duyệt KHÔNG được lộ qua tìm kiếm, nhận %d", len(found.Products))
	}

	// Và vì khách không thấy gì, đây VẪN là nhu cầu không được đáp ứng.
	if len(sig.queries) != 1 {
		t.Errorf("phải ghi tín hiệu khi khách không thấy gì, nhận %d", len(sig.queries))
	}
}

// TestSizeChartOfReturnsNilWithoutAChart kiểm tra sản phẩm không gắn bảng size.
//
// Túi và phụ kiện không cần bảng size (ProductType.NeedsSizeChart). Với
// chúng KHÔNG được gọi sang catalog: một lời gọi chắc chắn không ra gì là
// độ trễ thừa trên mọi trang phụ kiện.
func TestSizeChartOfReturnsNilWithoutAChart(t *testing.T) {
	cat := newCatalogOK()
	svc := newService(t, cat)

	in := baseInput()
	in.ProductType = domain.ProductTypeBag
	in.SizeChartID = ""
	p, err := svc.CreateProduct(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}

	chart, err := svc.SizeChartOf(context.Background(), p)
	if err != nil {
		t.Fatalf("SizeChartOf lỗi: %v", err)
	}
	if chart != nil {
		t.Errorf("chart = %+v, mong nil khi sản phẩm không gắn bảng size", chart)
	}
	if cat.getChartCount != 0 {
		t.Errorf("gọi catalog %d lần, mong 0", cat.getChartCount)
	}
}

// TestSizeChartOfPropagatesCatalogError kiểm tra lỗi được ĐẨY LÊN, không nuốt.
//
// Tầng application không tự quyết định "thiếu bảng size thì thôi" — đó là
// quyết định trình bày và nó nằm ở handler. Nuốt lỗi ở đây sẽ khiến một
// catalog hỏng trông y hệt một sản phẩm không có bảng size, và không ai
// biết trang sản phẩm đang mất số đo.
func TestSizeChartOfPropagatesCatalogError(t *testing.T) {
	cat := newCatalogOK()
	cat.chartErr = errors.New("catalog sập")
	svc := newService(t, cat)

	p, err := svc.CreateProduct(context.Background(), baseInput())
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}

	if _, err := svc.SizeChartOf(context.Background(), p); err == nil {
		t.Fatal("mong lỗi khi catalog hỏng, nhận nil")
	}
}

// TestASuccessfulSearchIsAlsoADemandSignal.
//
// # Vì sao bài này tồn tại
//
// `SignalSearch` ("tìm kiếm CÓ kết quả") được khai trong domain của
// supply-chain từ đầu và KHÔNG có bên phát nào — chỉ nửa "không ra kết
// quả" được ghi.
//
// Thiếu vế này thì vế kia đọc sai: "áo khoác dạ" 240 lượt tìm không ra kết
// quả trông như một cơ hội lớn, mà không biết "áo sơ mi" được tìm 24.000
// lượt. Một con số không có mẫu số để so.
func TestASuccessfulSearchIsAlsoADemandSignal(t *testing.T) {
	sig := &fakeSearchSignals{}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)
	ctx := context.Background()

	p := createEligibleProduct(t, svc)
	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatalf("SubmitForReview: %v", err)
	}
	if _, err := svc.Approve(ctx, p.ID()); err != nil {
		t.Fatalf("Approve: %v", err)
	}

	found, err := svc.Search(ctx, domain.Filter{Query: "áo sơ mi", Limit: 20})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(found.Products) == 0 {
		t.Fatal("tìm không ra sản phẩm vừa đăng")
	}

	if len(sig.queries) != 0 {
		t.Errorf("tìm CÓ kết quả mà ghi tín hiệu 'không ra kết quả': %v",
			sig.queries)
	}
	if len(sig.withResults) != 1 {
		t.Fatalf("phải ghi ĐÚNG 1 tín hiệu tìm-có-kết-quả, nhận %d",
			len(sig.withResults))
	}
	if sig.withResults[0] != "áo sơ mi" {
		t.Errorf("từ khóa bị đổi: %q", sig.withResults[0])
	}
	if sig.resultCount[0] != len(found.Products) {
		t.Errorf("số kết quả ghi %d, thực tế %d", sig.resultCount[0], len(found.Products))
	}
}

// TestPagingIsNotANewDemandSignal.
//
// Khách lật sang trang hai của cùng một từ khóa không phải một lần hỏi
// mới. Đếm mỗi trang một lượt sẽ thổi phồng đúng những từ khóa ra NHIỀU
// kết quả nhất — tức làm tín hiệu nghiêng về thứ danh mục đã phục vụ tốt,
// ngược với điều nó tồn tại để tìm.
func TestPagingIsNotANewDemandSignal(t *testing.T) {
	sig := &fakeSearchSignals{}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)
	ctx := context.Background()

	if _, err := svc.Search(ctx, domain.Filter{
		Query: "áo khoác", Limit: 20, AfterID: ids.MustNew(ids.PrefixProduct),
	}); err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(sig.queries)+len(sig.withResults) != 0 {
		t.Errorf("trang thứ hai cũng ghi tín hiệu: khong_ra=%v co_ra=%v",
			sig.queries, sig.withResults)
	}
}

// Tìm "áo" rồi lọc tiếp ra rỗng không có nghĩa là sàn không có áo.
func TestNarrowedSearchIsNotADemandSignal(t *testing.T) {
	sig := &fakeSearchSignals{}
	svc := newServiceWithSignals(t, newCatalogOK(), sig)

	if _, err := svc.Search(context.Background(), domain.Filter{
		Query: "áo khoác", Limit: 20, Sizes: []string{"XS"},
	}); err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(sig.queries)+len(sig.withResults) != 0 {
		t.Errorf("tìm kèm bộ lọc vẫn ghi tín hiệu: %v %v", sig.queries, sig.withResults)
	}
}

// Giấy ủy quyền có thể bị thu hồi trong lúc hàng tạm ngừng: bật lại phải hỏi lại.
func TestResumeRechecksSellPermission(t *testing.T) {
	ctx := context.Background()
	cat := newCatalogOK()
	svc := newService(t, cat)
	in := baseInput()
	in.SellerID = ids.MustNew(ids.PrefixSeller)
	p := publishForTest(t, svc, in)

	if _, err := svc.PauseForSeller(ctx, in.SellerID, p.ID()); err != nil {
		t.Fatal(err)
	}
	cat.allowSell = false
	if _, err := svc.ResumeForSeller(ctx, in.SellerID, p.ID()); !errors.Is(err, application.ErrNotAuthorized) {
		t.Fatalf("bật lại khi đã mất quyền bán: %v", err)
	}
	cat.allowSell = true
	if _, err := svc.ResumeForSeller(ctx, in.SellerID, p.ID()); err != nil {
		t.Fatal(err)
	}
}

// Kho bộ nhớ không nối nhật ký: gỡ hàng mà không ghi vết được thì phải từ chối.
func TestTakeDownIsRefusedWithoutAnAuditLog(t *testing.T) {
	ctx := context.Background()
	svc := newService(t, newCatalogOK())
	in := baseInput()
	in.SellerID = ids.MustNew(ids.PrefixSeller)
	p := publishForTest(t, svc, in)
	if _, err := svc.TakeDown(ctx, application.StaffAction{ProductID: p.ID(), Reason: "Nghi hàng giả"}); err == nil {
		t.Fatal("gỡ được hàng mà không để lại vết")
	}
	got, err := svc.GetProduct(ctx, p.ID())
	if err != nil || got.IsTakenDown() {
		t.Fatalf("sản phẩm đã đổi dù bị từ chối: %v", err)
	}
}

func publishForTest(
	t *testing.T, svc *application.Service, in application.CreateProductInput,
) *domain.Product {
	t.Helper()
	ctx := context.Background()
	p, err := svc.CreateProduct(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.ImportVariants(ctx, in.SellerID, p.ID(), []application.ImportRow{
		{Color: "Đen", Size: "M", SKU: application.NewSKUInput{Code: "PUB-" + p.ID().String()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitForReview(ctx, p.ID()); err != nil {
		t.Fatal(err)
	}
	if p, err = svc.Approve(ctx, p.ID()); err != nil {
		t.Fatal(err)
	}
	return p
}
