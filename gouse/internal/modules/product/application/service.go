// Package application chứa các use case của module product.
//
// Tầng này điều phối: gọi domain để áp dụng quy tắc nghiệp vụ, gọi
// repository để đọc/ghi, gọi module khác qua port. Nó KHÔNG chứa quy tắc
// nghiệp vụ — quy tắc nằm ở domain.
package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/types"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
)

// Clock cho phép test kiểm soát thời gian.
//
// Không dùng time.Now() trực tiếp trong use case: test về thời điểm xuất
// bản cần thời gian xác định, không phụ thuộc lúc chạy test.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return types.Now() }

// SystemClock là đồng hồ thật, dùng ở production.
var SystemClock Clock = systemClock{}

// CatalogPort là những gì module product CẦN từ catalog.
//
// Định nghĩa Ở ĐÂY, ở phía người dùng, chứ không dùng thẳng interface của
// catalog. Đây là nguyên tắc "interface thuộc về bên gọi":
//
//   - product chỉ khai báo đúng 3 năng lực nó dùng, không phải toàn bộ API
//     của catalog
//   - test của product giả lập được catalog mà không cần dựng cả module
//   - catalog thêm phương thức mới không ảnh hưởng product
//
// Adapter nối port này với catalog.API nằm ở tầng ngoài (module.go), nên
// tầng application KHÔNG import catalog — giữ đúng quy tắc R1 và R8.
type CatalogPort interface {
	// BrandExists kiểm tra thương hiệu có tồn tại và đang hoạt động không.
	BrandExists(ctx context.Context, brandID ids.ID) (bool, error)

	// CanSellerSellBrand kiểm tra seller có được bán thương hiệu này không.
	//
	// Đây là hàng rào CHỐNG HÀNG GIẢ. Quy tắc nằm ở catalog (nơi sở hữu dữ
	// liệu ủy quyền); product chỉ hỏi và tuân theo.
	CanSellerSellBrand(ctx context.Context, brandID, sellerID ids.ID) (allowed bool, reason string, err error)

	// CategoryExists kiểm tra danh mục có tồn tại không.
	//
	// Thêm 19/09/2026. Trước đó cả TẠO lẫn SỬA đều ghi thẳng `category_id`
	// mà không hỏi catalog — một mã `cat_…` rác vẫn lưu được, và sản phẩm
	// ấy không bao giờ hiện dưới danh mục nào ở cửa hàng. Không có khóa
	// ngoại để chặn, vì danh mục thuộc module khác (quy tắc R2).
	CategoryExists(ctx context.Context, categoryID ids.ID) (bool, error)

	// CategoryDescendants lấy mọi danh mục con cháu, KHÔNG gồm chính nó.
	// Danh mục không tồn tại thì trả rỗng, không phải lỗi.
	CategoryDescendants(ctx context.Context, categoryID ids.ID) ([]ids.ID, error)

	// SizeChartExistsFor kiểm tra có bảng size cho (thương hiệu, loại sản
	// phẩm) không.
	SizeChartExistsFor(ctx context.Context, brandID ids.ID, productType string) (ids.ID, bool, error)

	// GetSizeChart lấy bảng size theo định danh, kèm SỐ ĐO THỰC TẾ.
	//
	// found=false khi bảng size không còn tồn tại. Đó KHÔNG phải lỗi: sản
	// phẩm vẫn bán được, chỉ là trang thiếu bảng số đo.
	GetSizeChart(ctx context.Context, id ids.ID) (chart SizeChartInfo, found bool, err error)
}

// SizeChartInfo là bảng size mà product lấy từ catalog để hiển thị.
//
// Đây là kiểu RIÊNG của product, không phải catalog.SizeChartView: tầng
// application không được import module khác (quy tắc R1). Adapter ở
// module.go dịch giữa hai kiểu.
type SizeChartInfo struct {
	ID      string
	System  string
	Note    string
	Entries []SizeChartEntryInfo
}

// SizeChartEntryInfo là một dòng trong bảng size.
//
// Measurements dùng map vì số đo khác nhau theo loại sản phẩm: áo có
// chest_cm, quần có waist_cm, giày có foot_length_cm.
type SizeChartEntryInfo struct {
	Size         string
	Measurements map[string]string
}

// Service là tầng application của module product.
type Service struct {
	products      domain.ProductRepository
	searchSignals SearchSignalPublisher
	audit         AuditRecorder
	catalog       CatalogPort
	clock         Clock
}

// Deps gom các phụ thuộc — dễ đọc hơn hàm nhiều tham số cùng kiểu interface.
// SearchSignalPublisher báo rằng khách tìm mà KHÔNG ra kết quả.
//
// Là PORT do tầng application định nghĩa: nó không biết event bus hay
// supply-chain tồn tại. Chiều phụ thuộc vẫn là `product` → không ai, vì
// bên nhận chỉ nghe event.
//
// # Vì sao event chứ không phải gọi đồng bộ
//
// "Khách tìm không ra kết quả" là một SỰ VIỆC ĐÃ XẢY RA, không phải câu
// hỏi cần trả lời để quyết định. Kết quả tìm kiếm trả về không phụ thuộc
// việc ghi tín hiệu có thành công hay không — xem ADR-0006 phần 3.
type SearchSignalPublisher interface {
	PublishSearchNoResult(ctx context.Context, query string) error

	// PublishSearchPerformed ghi lượt tìm CÓ kết quả, kèm số kết quả.
	//
	// Số kết quả đi cùng từ khóa vì một lượt tìm ra 2 kết quả và một lượt
	// ra 200 nói hai chuyện khác nhau về độ phủ của danh mục.
	PublishSearchPerformed(ctx context.Context, query string, resultCount int) error
}

type Deps struct {
	Products domain.ProductRepository
	Catalog  CatalogPort
	Clock    Clock

	// SearchSignals có thể nil: tìm kiếm vẫn chạy, chỉ là không ghi tín
	// hiệu. Không chặn tìm kiếm vì mất một tín hiệu nhẹ hơn nhiều so với
	// mất khả năng tìm sản phẩm.
	SearchSignals SearchSignalPublisher

	// Audit ghi vết lệnh gỡ và khôi phục. Thiếu nó thì các thao tác ấy bị TỪ
	// CHỐI, không phải chạy mà không để lại vết.
	Audit AuditRecorder
}

func NewService(d Deps) *Service {
	clock := d.Clock
	if clock == nil {
		clock = SystemClock
	}
	return &Service{
		products:      d.Products,
		catalog:       d.Catalog,
		searchSignals: d.SearchSignals,
		audit:         d.Audit,
		clock:         clock,
	}
}

// Now trả về thời điểm hiện tại theo đồng hồ của service.
func (s *Service) Now() time.Time { return s.clock.Now() }

// ---------------------------------------------------------------- Tạo

// CreateProductInput là dữ liệu tạo sản phẩm mới.
type CreateProductInput struct {
	BrandID      ids.ID
	CollectionID ids.ID
	CategoryID   ids.ID
	SizeChartID  ids.ID

	Name        string
	Slug        string
	Description string

	CareInstructions    string
	MaterialComposition string
	OriginCountry       string

	ProductType  domain.ProductType
	GenderTarget domain.GenderTarget

	// SellerID rỗng nghĩa là nền tảng tự tạo (danh mục chuẩn).
	SellerID ids.ID
	Images   []string
}

// CreateProduct tạo sản phẩm mới ở trạng thái DRAFT.
//
// Kiểm tra quyền bán TRƯỚC khi tạo: để seller tạo xong cả sản phẩm rồi mới
// báo "bạn không được bán thương hiệu này" là lãng phí công sức của họ và
// tạo ra dữ liệu rác phải dọn.
func (s *Service) CreateProduct(ctx context.Context, in CreateProductInput) (*domain.Product, error) {
	ok, err := s.catalog.BrandExists(ctx, in.BrandID)
	if err != nil {
		return nil, fmt.Errorf("kiểm tra thương hiệu: %w", err)
	}
	if !ok {
		return nil, ErrBrandNotFound
	}

	// Danh mục RỖNG để miền báo ErrMissingCategory — đó là lỗi "thiếu",
	// khác lỗi "không tồn tại" ở đây.
	if !in.CategoryID.IsZero() {
		categoryOK, err := s.catalog.CategoryExists(ctx, in.CategoryID)
		if err != nil {
			return nil, fmt.Errorf("kiểm tra danh mục: %w", err)
		}
		if !categoryOK {
			return nil, ErrCategoryNotFound
		}
	}

	// Hàng rào chống hàng giả: chỉ kiểm tra khi có seller. Nền tảng tự tạo
	// sản phẩm cho thương hiệu của mình thì không cần ủy quyền.
	if !in.SellerID.IsZero() {
		allowed, reason, err := s.catalog.CanSellerSellBrand(ctx, in.BrandID, in.SellerID)
		if err != nil {
			return nil, fmt.Errorf("kiểm tra quyền bán: %w", err)
		}
		if !allowed {
			return nil, &NotAuthorizedError{BrandID: in.BrandID, SellerID: in.SellerID, Reason: reason}
		}
	}

	// Tự tra bảng size nếu bên gọi không chỉ định.
	//
	// Bảng size gắn với (thương hiệu, loại sản phẩm) và catalog đã biết —
	// bắt người đăng bán tự tìm id bảng size là nguồn gốc của việc gắn sai
	// hoặc bỏ trống.
	sizeChartID := in.SizeChartID
	if sizeChartID.IsZero() && in.ProductType.NeedsSizeChart() {
		if id, found, err := s.catalog.SizeChartExistsFor(ctx, in.BrandID, string(in.ProductType)); err == nil && found {
			sizeChartID = id
		}
	}

	p, err := domain.NewProduct(domain.NewProductParams{
		BrandID:             in.BrandID,
		CollectionID:        in.CollectionID,
		CategoryID:          in.CategoryID,
		SizeChartID:         sizeChartID,
		Name:                in.Name,
		Slug:                in.Slug,
		Description:         in.Description,
		CareInstructions:    in.CareInstructions,
		MaterialComposition: in.MaterialComposition,
		OriginCountry:       in.OriginCountry,
		ProductType:         in.ProductType,
		GenderTarget:        in.GenderTarget,
		CreatedBySellerID:   in.SellerID,
		Images:              in.Images,
		Now:                 s.clock.Now(),
	})
	if err != nil {
		return nil, err
	}

	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// AddVariantInput là dữ liệu thêm biến thể kèm các SKU của nó.
type AddVariantInput struct {
	ProductID ids.ID

	// SellerID là gian hàng ĐANG thao tác, lấy từ token của người gọi.
	//
	// Rỗng nghĩa là nền tảng tự sửa danh mục chuẩn — không kiểm chủ sở
	// hữu. Có giá trị thì PHẢI khớp chủ sở hữu sản phẩm.
	SellerID ids.ID

	Attributes map[string]string
	Images     []string
	SKUs       []NewSKUInput
}

// NewSKUInput là dữ liệu một SKU.
type NewSKUInput struct {
	Code       string
	Barcode    string
	WeightGram int
	Dimensions domain.Dimensions
}

// AddVariant thêm biến thể và SKU vào sản phẩm.
//
// Thêm cả biến thể lẫn SKU trong MỘT use case vì biến thể không có SKU là
// vô nghĩa: không đếm kho được, không bán được. Tách làm hai lời gọi sẽ tạo
// ra trạng thái trung gian hỏng nếu lời gọi thứ hai thất bại.
func (s *Service) AddVariant(ctx context.Context, in AddVariantInput) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, in.ProductID)
	if err != nil {
		return nil, err
	}
	if err := checkOwnership(p, in.SellerID); err != nil {
		return nil, err
	}

	now := s.clock.Now()

	v, err := domain.NewVariant(domain.NewVariantParams{
		Attributes: in.Attributes,
		Images:     in.Images,
		Now:        now,
	})
	if err != nil {
		return nil, err
	}

	for _, si := range in.SKUs {
		// Quy tắc 1: mã SKU duy nhất toàn hệ thống. Kiểm tra ở đây để báo
		// lỗi rõ ràng; ràng buộc ở tầng kho là chốt chặn cuối cho trường
		// hợp hai request đồng thời.
		if existing, err := s.products.FindBySKUCode(ctx, si.Code); err == nil && existing.ID() != p.ID() {
			return nil, fmt.Errorf("%w: %s", domain.ErrSKUCodeTaken, si.Code)
		} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}

		sku, err := domain.NewSKU(domain.NewSKUParams{
			Code:       si.Code,
			Barcode:    si.Barcode,
			WeightGram: si.WeightGram,
			Dimensions: si.Dimensions,
			Now:        now,
		})
		if err != nil {
			return nil, err
		}
		if err := v.AddSKU(sku, now); err != nil {
			return nil, err
		}
	}

	// Nhà bán thêm biến thể vào hàng đã duyệt thì phải duyệt lại; nền tảng tự
	// sửa danh mục chuẩn thì không.
	if in.SellerID.IsZero() {
		err = p.AddVariant(v, now)
	} else {
		err = p.AddVariantsFromSeller([]*domain.Variant{v}, now)
	}
	if err != nil {
		return nil, err
	}
	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// ---------------------------------------------------------------- Xuất bản

// SubmitForReview gửi sản phẩm đi duyệt.
// SubmitForReviewOwned gửi duyệt, kèm KIỂM CHỦ SỞ HỮU.
//
// Ranh giới bảo mật của nhà bán nằm ở đây chứ không ở tầng HTTP: tầng HTTP
// lấy sellerID từ token, nhưng nếu việc so khớp chỉ nằm ở đó thì một
// đường mới thêm sau này quên so là đủ để nhà bán A gửi duyệt sản phẩm
// của B.
func (s *Service) SubmitForReviewOwned(
	ctx context.Context, sellerID, productID ids.ID,
) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if err := checkOwnership(p, sellerID); err != nil {
		return nil, err
	}
	return s.SubmitForReview(ctx, productID)
}

// EditForSeller sửa một sản phẩm của gian hàng.
//
// Kiểm chủ sở hữu TRƯỚC khi áp dụng, và trả ErrNotFound khi khác chủ —
// cùng lý do `checkOwnership` ghi: một lỗi riêng cho "có nhưng không phải của
// bạn" là đủ để dò mã sản phẩm chưa phát hành của đối thủ.
//
// Quy tắc "trạng thái nào sửa được", "sửa hàng đang bán thì phải duyệt
// lại" và "tất cả hoặc không gì" nằm ở MIỀN
// (`Product.Sua`), không ở đây: đặt chúng ở tầng này nghĩa là một bên
// gọi khác của miền — một lệnh vận hành, một job — đi vòng qua được.
func (s *Service) EditForSeller(
	ctx context.Context, sellerID, productID ids.ID, in domain.EditParams,
) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if err := checkOwnership(p, sellerID); err != nil {
		return nil, err
	}

	// Danh mục đổi thì phải kiểm nó TỒN TẠI — CÙNG kiểm tra với lúc tạo.
	// Không có bước này, sửa danh mục là đường ghi một mã rác vào sản phẩm.
	if in.CategoryID != nil && !in.CategoryID.IsZero() {
		ok, err := s.catalog.CategoryExists(ctx, *in.CategoryID)
		if err != nil {
			return nil, fmt.Errorf("kiểm tra danh mục: %w", err)
		}
		if !ok {
			return nil, ErrCategoryNotFound
		}
	}

	if err := p.Edit(in, s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// checkOwnership khẳng định sản phẩm thuộc về gian hàng này.
//
// Trả ErrNotFound chứ KHÔNG phải lỗi "không có quyền" khi khác chủ: một
// mã lỗi riêng xác nhận sản phẩm tồn tại, và đó là đủ để dò mã sản phẩm
// chưa phát hành của đối thủ — cùng lý do trang chi tiết trả 404 cho sản
// phẩm chưa duyệt.
//
// sellerID rỗng = nền tảng tự thao tác, bỏ qua kiểm tra.
func checkOwnership(p *domain.Product, sellerID ids.ID) error {
	if sellerID.IsZero() {
		return nil
	}
	if p.CreatedBySellerID() != sellerID {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Service) SubmitForReview(ctx context.Context, id ids.ID) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := p.SubmitForReview(s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// Approve duyệt và xuất bản sản phẩm.
//
// Kiểm tra LẠI quyền bán ngay trước khi xuất bản. Giữa lúc gửi duyệt và
// lúc duyệt có thể đã nhiều ngày — giấy ủy quyền có thể đã hết hạn hoặc bị
// thu hồi. Không kiểm tra lại nghĩa là hàng không còn được phép bán vẫn
// lên sàn.
func (s *Service) Approve(ctx context.Context, id ids.ID) (*domain.Product, error) {
	return s.ApproveByStaff(ctx, StaffAction{ProductID: id})
}

// ApproveByStaff duyệt và ghi vết khi việc duyệt GỠ một lệnh gỡ hàng.
//
// Hàng từng bị gỡ, nhà bán sửa rồi gửi lại: duyệt nó là cho lên kệ lại thứ nền
// tảng đã lấy xuống, nên phải biết ai làm — như khi khôi phục trực tiếp.
func (s *Service) ApproveByStaff(ctx context.Context, in StaffAction) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, in.ProductID)
	if err != nil {
		return nil, err
	}
	if err := s.checkBrandPermission(ctx, p); err != nil {
		return nil, err
	}

	takedown := p.Takedown()
	if err := p.Approve(s.clock.Now()); err != nil {
		return nil, err
	}
	if takedown == nil {
		if err := s.products.Save(ctx, p); err != nil {
			return nil, err
		}
		return p, nil
	}

	in.Reason = "Duyệt lại sau khi nhà bán sửa. Lý do gỡ trước đó: " + takedown.Reason
	return s.saveWithAudit(ctx, p, ActionRestore, in, nil)
}

// checkBrandPermission hỏi lại hàng rào chống hàng giả trước khi cho lên kệ.
func (s *Service) checkBrandPermission(ctx context.Context, p *domain.Product) error {
	sellerID := p.CreatedBySellerID()
	if sellerID.IsZero() {
		return nil
	}
	allowed, reason, err := s.catalog.CanSellerSellBrand(ctx, p.BrandID(), sellerID)
	if err != nil {
		return fmt.Errorf("kiểm tra quyền bán: %w", err)
	}
	if !allowed {
		return &NotAuthorizedError{BrandID: p.BrandID(), SellerID: sellerID, Reason: reason}
	}
	return nil
}

// Reject từ chối sản phẩm kèm lý do.
func (s *Service) Reject(ctx context.Context, id ids.ID, reason string) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := p.Reject(reason, s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// Deactivate tạm ngừng bán sản phẩm.
func (s *Service) Deactivate(ctx context.Context, id ids.ID) (*domain.Product, error) {
	return s.changeStatus(ctx, id, func(p *domain.Product, now time.Time) error {
		return p.Deactivate(now)
	})
}

// Reactivate bán lại sản phẩm.
func (s *Service) Reactivate(ctx context.Context, id ids.ID) (*domain.Product, error) {
	return s.changeStatus(ctx, id, func(p *domain.Product, now time.Time) error {
		return p.Reactivate(now)
	})
}

// Archive ngừng bán vĩnh viễn.
func (s *Service) Archive(ctx context.Context, id ids.ID) (*domain.Product, error) {
	return s.changeStatus(ctx, id, func(p *domain.Product, now time.Time) error {
		return p.Archive(now)
	})
}

func (s *Service) changeStatus(
	ctx context.Context, id ids.ID, apply func(*domain.Product, time.Time) error,
) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := apply(p, s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// ---------------------------------------------------------------- Đọc

func (s *Service) GetProduct(ctx context.Context, id ids.ID) (*domain.Product, error) {
	return s.products.FindByID(ctx, id)
}

// SizeChartOf lấy bảng size của một sản phẩm để hiển thị trên trang chi tiết.
//
// # Vì sao nó đáng một lời gọi sang catalog
//
// Sai size là nguyên nhân hoàn hàng SỐ MỘT trong thời trang
// (docs/01-business/kpi.md mục 3), và `api/paths/storefront.yaml` hứa đúng
// trường này ở chi tiết sản phẩm. Không có endpoint bảng size nào khác, nên
// nếu ở đây không trả thì khách KHÔNG có đường nào tới số đo.
//
// Chỉ dùng cho CHI TIẾT (một sản phẩm, một lời gọi). Danh sách sản phẩm
// không gọi — ở đó nó thành N+1 và đặc tả cũng không khai trường này.
//
// Bảng size thiếu trả về nil, không trả lỗi: xem ghi chú ở CatalogPort.
func (s *Service) SizeChartOf(ctx context.Context, p *domain.Product) (*SizeChartInfo, error) {
	if p == nil || p.SizeChartID().IsZero() {
		return nil, nil
	}
	chart, found, err := s.catalog.GetSizeChart(ctx, p.SizeChartID())
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return &chart, nil
}

func (s *Service) GetProductBySlug(ctx context.Context, slug string) (*domain.Product, error) {
	return s.products.FindBySlug(ctx, slug)
}

func (s *Service) GetProductsByIDs(ctx context.Context, list []ids.ID) (map[ids.ID]*domain.Product, error) {
	return s.products.FindByIDs(ctx, list)
}

func (s *Service) GetProductsBySKUIDs(ctx context.Context, skuIDs []ids.ID) (map[ids.ID]*domain.Product, error) {
	return s.products.FindBySKUIDs(ctx, skuIDs)
}

func (s *Service) GetProductBySKUCode(ctx context.Context, code string) (*domain.Product, error) {
	return s.products.FindBySKUCode(ctx, code)
}

func (s *Service) ListProducts(ctx context.Context, f domain.Filter) ([]*domain.Product, error) {
	return s.products.List(ctx, f)
}

// Search tìm sản phẩm theo từ khóa, và GHI TÍN HIỆU khi không ra kết quả.
//
// # Không ra kết quả là dữ liệu quý nhất ở đây
//
// Dữ liệu bán hàng chỉ cho biết khách mua gì. Tìm kiếm không ra kết quả cho
// biết khách MUỐN gì mà nền tảng KHÔNG CÓ — thứ không suy ra được từ đơn
// hàng, và không tạo ngược được nếu hôm nay không ghi.
//
// Chỉ trả sản phẩm ACTIVE: hàng chưa duyệt không được lộ qua tìm kiếm.
//
// # Chỉ ghi khi câu hỏi là câu hỏi MỚI
//
// Trang sau không phải nhu cầu mới. Và tìm "áo" rồi lọc size XS ra rỗng không có
// nghĩa là sàn không có áo — ghi nó thành SEARCH_NO_RESULT là ghi sai.
func (s *Service) Search(ctx context.Context, f domain.Filter) (ProductPage, error) {
	f.Query = strings.TrimSpace(f.Query)
	if f.Query == "" {
		return ProductPage{}, nil
	}

	page, err := s.Browse(ctx, f)
	if err != nil {
		return ProductPage{}, err
	}

	// Ghi tín hiệu SAU khi có kết quả, và KHÔNG chặn nếu ghi hỏng: khách
	// đang đợi kết quả tìm kiếm, không đợi hệ thống ghi số liệu.
	if s.searchSignals != nil && f.AfterID.IsZero() && !f.Narrowed() {
		if len(page.Products) == 0 {
			_ = s.searchSignals.PublishSearchNoResult(ctx, f.Query)
		} else {
			_ = s.searchSignals.PublishSearchPerformed(ctx, f.Query, len(page.Products))
		}
	}
	return page, nil
}

// ProductPage là một trang sản phẩm. NextAfter rỗng nghĩa là đã hết.
type ProductPage struct {
	Products  []*domain.Product
	NextAfter ids.ID
}

// Browse lấy MỘT TRANG sản phẩm khách xem được, gồm cả hàng ở danh mục con.
//
// f.Limit phải dương. Đọc dư một dòng để biết còn trang sau hay không, thay vì
// trả về một nút "Xem thêm" dẫn tới trang trống.
func (s *Service) Browse(ctx context.Context, f domain.Filter) (ProductPage, error) {
	if f.Limit <= 0 {
		return ProductPage{}, errors.New("product: phân trang cần limit dương")
	}
	categoryIDs, err := s.withDescendants(ctx, f.CategoryIDs)
	if err != nil {
		return ProductPage{}, err
	}

	limit := f.Limit
	f.OnlyVisible = true
	f.CategoryIDs = categoryIDs
	f.Limit = limit + 1

	list, err := s.products.List(ctx, f)
	if err != nil {
		return ProductPage{}, err
	}
	if len(list) <= limit {
		return ProductPage{Products: list}, nil
	}
	return ProductPage{Products: list[:limit], NextAfter: list[limit-1].ID()}, nil
}

// ListSizes lấy các size khách lọc được, xếp theo cách người mua đọc.
func (s *Service) ListSizes(ctx context.Context, categoryID ids.ID) ([]string, error) {
	var categoryIDs []ids.ID
	if !categoryID.IsZero() {
		var err error
		if categoryIDs, err = s.withDescendants(ctx, []ids.ID{categoryID}); err != nil {
			return nil, err
		}
	}
	sizes, err := s.products.ListSizes(ctx, categoryIDs)
	if err != nil {
		return nil, err
	}
	domain.SortSizes(sizes)
	return sizes, nil
}

// withDescendants thêm danh mục con cháu. Luôn GIỮ các mã gốc: trả về rỗng cho
// một danh mục lạ sẽ thành "không lọc", và khách thấy toàn bộ cửa hàng.
func (s *Service) withDescendants(ctx context.Context, roots []ids.ID) ([]ids.ID, error) {
	out := slices.Clone(roots)
	for _, id := range roots {
		descendants, err := s.catalog.CategoryDescendants(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, descendants...)
	}
	return out, nil
}

// ListVisibleByCollection lấy sản phẩm HIỂN THỊ ĐƯỢC của một bộ sưu tập.
//
// Dùng cho trang bộ sưu tập ở storefront. Lọc theo trạng thái nằm trong
// truy vấn, không ở tầng hiển thị — sản phẩm chưa duyệt không bao giờ rời
// khỏi kho.
func (s *Service) ListVisibleByCollection(ctx context.Context, collectionID ids.ID) ([]*domain.Product, error) {
	return s.products.List(ctx, domain.Filter{
		CollectionID: collectionID,
		OnlyVisible:  true,
	})
}

// ListSellerProducts lấy sản phẩm của MỘT seller.
//
// BẢO MẬT: sellerID là bắt buộc. Nếu rỗng, hàm trả lỗi thay vì trả tất cả
// sản phẩm — một lỗi lập trình ở tầng gọi sẽ thành rò rỉ dữ liệu toàn sàn.
func (s *Service) ListSellerProducts(
	ctx context.Context, sellerID ids.ID, status domain.Status,
) ([]*domain.Product, error) {
	if sellerID.IsZero() {
		return nil, ErrSellerRequired
	}
	return s.products.List(ctx, domain.Filter{SellerID: sellerID, Status: status})
}
