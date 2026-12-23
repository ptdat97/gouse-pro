// Package domain chứa mô hình nghiệp vụ của module product:
// Product → Variant → SKU.
//
// Tầng này KHÔNG biết gì về database, HTTP hay JSON. Nó chỉ biết quy tắc
// nghiệp vụ. Quy tắc R2 của cmd/archcheck cưỡng chế điều đó.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
)

var (
	ErrEmptyName          = errors.New("product: tên sản phẩm không được rỗng")
	ErrEmptySlug          = errors.New("product: slug không được rỗng")
	ErrInvalidStatus      = errors.New("product: chuyển trạng thái không hợp lệ")
	ErrMissingBrand       = errors.New("product: sản phẩm phải thuộc một thương hiệu")
	ErrMissingCategory    = errors.New("product: sản phẩm phải thuộc một danh mục")
	ErrMissingSizeChart   = errors.New("product: sản phẩm thời trang phải có bảng size")
	ErrMissingMaterial    = errors.New("product: thiếu thành phần chất liệu")
	ErrMissingDescription = errors.New("product: thiếu mô tả")
	ErrNoImages           = errors.New("product: sản phẩm phải có ít nhất một ảnh")
	ErrNoVariants         = errors.New("product: sản phẩm phải có ít nhất một biến thể")

	// Bảy lỗi dưới đây TỪNG được tạo tại chỗ bằng `errors.New(...)` bên
	// trong thân hàm — tám chỗ, vì "đường dẫn ảnh rỗng" lặp ở hai nơi.
	// Chúng không có tên, nên:
	//
	//	- tầng HTTP không `errors.Is` được → rơi xuống nhánh mặc định → 500
	//	- `TestEveryDomainErrorHasANon500Path` quét biến `Err…` có tên, nên
	//	  KHÔNG thấy chúng — hàng rào có một điểm mù đúng hình dạng lỗi
	//
	// Gửi `product_type: "XYZ"` từng trả 500 "vui lòng thử lại" dù hàng rào
	// báo xanh. Sửa 19/09/2026; hàng rào nay cấm `errors.New` trong thân
	// hàm của domain — xem `TestDomainCreatesNoAdHocErrors`.
	ErrInvalidProductType = errors.New("product: loại sản phẩm không hợp lệ")
	ErrInvalidGender      = errors.New("product: đối tượng khách không hợp lệ")
	ErrNilVariant         = errors.New("product: biến thể rỗng")
	ErrEmptyRejectReason  = errors.New("product: phải nêu lý do từ chối")
	ErrEmptyImageURL      = errors.New("product: đường dẫn ảnh rỗng")
	ErrEmptyAttribute     = errors.New("product: thuộc tính có khóa hoặc giá trị rỗng")
	ErrNilSKU             = errors.New("product: SKU rỗng")

	// ErrTakenDown khi nhà bán bật lại hàng do NỀN TẢNG gỡ.
	ErrTakenDown           = errors.New("product: sản phẩm đã bị nền tảng gỡ")
	ErrNotTakenDown        = errors.New("product: sản phẩm không bị gỡ")
	ErrEmptyTakedownReason = errors.New("product: phải nêu lý do gỡ")
)

// ProductType phân loại sản phẩm.
//
// Cố ý lặp lại danh sách này ở cả catalog và product thay vì đưa vào kernel:
// quy tắc R4 giữ kernel tối thiểu, và hai module PHẢI tách rời được. Nếu
// dùng chung một kiểu, tách service sau này sẽ vướng.
//
// Giá trị chuỗi khớp nhau nên chuyển đổi ở ranh giới là an toàn.
type ProductType string

const (
	ProductTypeTop       ProductType = "TOP"
	ProductTypeBottom    ProductType = "BOTTOM"
	ProductTypeDress     ProductType = "DRESS"
	ProductTypeOuterwear ProductType = "OUTERWEAR"
	ProductTypeShoes     ProductType = "SHOES"
	ProductTypeBag       ProductType = "BAG"
	ProductTypeAccessory ProductType = "ACCESSORY"
)

func (p ProductType) valid() bool {
	switch p {
	case ProductTypeTop, ProductTypeBottom, ProductTypeDress, ProductTypeOuterwear,
		ProductTypeShoes, ProductTypeBag, ProductTypeAccessory:
		return true
	}
	return false
}

// NeedsSizeChart cho biết loại sản phẩm này có bắt buộc bảng size không.
//
// Túi xách không có size — bắt buộc bảng size cho mọi loại sẽ chặn việc
// đăng bán những mặt hàng hợp lệ.
func (p ProductType) NeedsSizeChart() bool {
	switch p {
	case ProductTypeBag, ProductTypeAccessory:
		return false
	}
	return true
}

// GenderTarget là đối tượng khách hàng nhắm tới.
type GenderTarget string

const (
	GenderMen    GenderTarget = "MEN"
	GenderWomen  GenderTarget = "WOMEN"
	GenderUnisex GenderTarget = "UNISEX"
	GenderKids   GenderTarget = "KIDS"
)

func (g GenderTarget) valid() bool {
	switch g {
	case GenderMen, GenderWomen, GenderUnisex, GenderKids:
		return true
	}
	return false
}

// Status là trạng thái vòng đời sản phẩm.
//
// Xem docs/04-modules/product.md mục 6.
type Status string

const (
	StatusDraft         Status = "DRAFT"
	StatusPendingReview Status = "PENDING_REVIEW"
	StatusActive        Status = "ACTIVE"
	StatusInactive      Status = "INACTIVE"
	StatusArchived      Status = "ARCHIVED"
)

// canTransitionTo mã hóa máy trạng thái ở mục 6 của đặc tả module.
//
// Đặt luật chuyển trạng thái Ở ĐÂY, không rải rác trong các use case —
// nếu rải rác, mỗi chỗ sẽ quên một nhánh và trạng thái sẽ trôi.
func (s Status) canTransitionTo(next Status) bool {
	switch s {
	case StatusDraft:
		// Nháp có thể gửi duyệt hoặc bỏ hẳn.
		return next == StatusPendingReview || next == StatusArchived
	case StatusPendingReview:
		// Bị từ chối quay về DRAFT để sửa, không phải trạng thái riêng —
		// lý do từ chối lưu ở rejectionReason.
		return next == StatusActive || next == StatusDraft || next == StatusArchived
	case StatusActive:
		// PENDING_REVIEW: sửa NỘI DUNG của hàng đang bán đưa nó về hàng
		// chờ duyệt (quyết định 23/09/2026). Không có nhánh này thì hoặc
		// không sửa được gì, hoặc sửa xong khách thấy ngay nội dung chưa
		// ai duyệt — tức cửa sau để tráo ảnh sau khi đã được duyệt.
		//
		// KHÁC với bật lại từ INACTIVE: ở đó nội dung KHÔNG đổi.
		return next == StatusInactive || next == StatusArchived ||
			next == StatusPendingReview
	case StatusInactive:
		// Bật lại được, không cần duyệt lại: nội dung không đổi.
		//
		// PENDING_REVIEW: chỉ hàng bị nền tảng GỠ mới đi nhánh này, sau khi nhà
		// bán sửa theo lý do gỡ. `Edit` là chỗ kẹp điều kiện ấy.
		return next == StatusActive || next == StatusArchived ||
			next == StatusPendingReview
	case StatusArchived:
		// Ngừng vĩnh viễn. Không có đường ra.
		//
		// Cho phép bật lại sản phẩm đã lưu trữ sẽ làm hỏng giả định của
		// các module khác (đơn hàng cũ, báo cáo) rằng ARCHIVED là cuối cùng.
		return false
	}
	return false
}

// Product là aggregate root — trang sản phẩm khách nhìn thấy.
//
// RANH GIỚI AGGREGATE: Variant và SKU thuộc aggregate này (xem
// docs/02-domain/aggregates.md). Chúng không tồn tại độc lập và luôn được
// đọc/ghi cùng Product. Offer và Inventory thì KHÔNG — chúng thuộc module
// khác và chỉ tham chiếu bằng định danh.
type Product struct {
	id           ids.ID
	brandID      ids.ID
	collectionID ids.ID // rỗng nếu không thuộc bộ sưu tập nào
	categoryID   ids.ID
	sizeChartID  ids.ID

	name        string
	slug        string
	description string

	// Ba trường đặc thù thời trang. KHÔNG phải tùy chọn — thiếu chúng làm
	// tăng trực tiếp tỷ lệ hoàn hàng (docs/04-modules/product.md mục 4).
	careInstructions    string
	materialComposition string
	originCountry       string

	productType  ProductType
	genderTarget GenderTarget

	status          Status
	rejectionReason string

	// takedown khác nil khi NỀN TẢNG đã gỡ sản phẩm và chưa ai gỡ lệnh ấy.
	takedown *Takedown

	// version phục vụ khóa lạc quan. 0 = chưa từng lưu.
	version int

	// createdBySellerID rỗng nghĩa là danh mục chuẩn của nền tảng.
	createdBySellerID ids.ID

	images   []string
	variants []*Variant

	publishedAt time.Time
	createdAt   time.Time
	updatedAt   time.Time
}

type NewProductParams struct {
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

	ProductType  ProductType
	GenderTarget GenderTarget

	CreatedBySellerID ids.ID
	Images            []string

	Now time.Time
}

// NewProduct tạo sản phẩm mới ở trạng thái DRAFT.
//
// Chỉ kiểm tra những gì BẮT BUỘC để tồn tại như bản nháp. Yêu cầu đầy đủ
// (ảnh, mô tả, bảng size) được kiểm tra khi gửi duyệt — bắt buộc ngay từ
// đầu sẽ khiến không thể lưu nháp dở dang, điều người dùng luôn cần.
func NewProduct(p NewProductParams) (*Product, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return nil, ErrEmptyName
	}
	slug := strings.TrimSpace(p.Slug)
	if slug == "" {
		return nil, ErrEmptySlug
	}
	if p.BrandID.IsZero() {
		return nil, ErrMissingBrand
	}
	if p.CategoryID.IsZero() {
		return nil, ErrMissingCategory
	}
	if !p.ProductType.valid() {
		return nil, fmt.Errorf("%w: %s", ErrInvalidProductType, p.ProductType)
	}

	gender := p.GenderTarget
	if gender == "" {
		gender = GenderUnisex
	}
	if !gender.valid() {
		return nil, fmt.Errorf("%w: %s", ErrInvalidGender, gender)
	}

	id, err := ids.New(ids.PrefixProduct)
	if err != nil {
		return nil, err
	}

	now := p.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	return &Product{
		id:                  id,
		brandID:             p.BrandID,
		collectionID:        p.CollectionID,
		categoryID:          p.CategoryID,
		sizeChartID:         p.SizeChartID,
		name:                name,
		slug:                slug,
		description:         strings.TrimSpace(p.Description),
		careInstructions:    strings.TrimSpace(p.CareInstructions),
		materialComposition: strings.TrimSpace(p.MaterialComposition),
		originCountry:       strings.TrimSpace(p.OriginCountry),
		productType:         p.ProductType,
		genderTarget:        gender,
		status:              StatusDraft,
		createdBySellerID:   p.CreatedBySellerID,
		images:              append([]string(nil), p.Images...),
		createdAt:           now,
		updatedAt:           now,
	}, nil
}

// RestoreProductParams dùng để dựng lại aggregate TỪ KHO LƯU TRỮ.
type RestoreProductParams struct {
	ID           ids.ID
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

	ProductType  ProductType
	GenderTarget GenderTarget

	Status          Status
	RejectionReason string
	Takedown        *Takedown
	Version         int

	CreatedBySellerID ids.ID
	Images            []string
	Variants          []*Variant

	PublishedAt time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// RestoreProduct dựng lại aggregate mà KHÔNG kiểm tra.
//
// Dữ liệu đã lưu từng hợp lệ theo luật lúc đó. Nếu luật đổi, việc kiểm tra
// lúc đọc sẽ làm hỏng chức năng đọc dữ liệu cũ — phải xử lý bằng migration,
// không phải bằng cách từ chối đọc.
//
// CHỈ tầng infrastructure được gọi hàm này.
func RestoreProduct(p RestoreProductParams) *Product {
	return &Product{
		id:                  p.ID,
		brandID:             p.BrandID,
		collectionID:        p.CollectionID,
		categoryID:          p.CategoryID,
		sizeChartID:         p.SizeChartID,
		name:                p.Name,
		slug:                p.Slug,
		description:         p.Description,
		careInstructions:    p.CareInstructions,
		materialComposition: p.MaterialComposition,
		originCountry:       p.OriginCountry,
		productType:         p.ProductType,
		genderTarget:        p.GenderTarget,
		status:              p.Status,
		rejectionReason:     p.RejectionReason,
		takedown:            p.Takedown.clone(),
		version:             p.Version,
		createdBySellerID:   p.CreatedBySellerID,
		images:              p.Images,
		variants:            p.Variants,
		publishedAt:         p.PublishedAt,
		createdAt:           p.CreatedAt,
		updatedAt:           p.UpdatedAt,
	}
}

// ---------------------------------------------------------------- Truy vấn

func (p *Product) ID() ids.ID                  { return p.id }
func (p *Product) BrandID() ids.ID             { return p.brandID }
func (p *Product) CollectionID() ids.ID        { return p.collectionID }
func (p *Product) CategoryID() ids.ID          { return p.categoryID }
func (p *Product) SizeChartID() ids.ID         { return p.sizeChartID }
func (p *Product) Name() string                { return p.name }
func (p *Product) Slug() string                { return p.slug }
func (p *Product) Description() string         { return p.description }
func (p *Product) CareInstructions() string    { return p.careInstructions }
func (p *Product) MaterialComposition() string { return p.materialComposition }
func (p *Product) OriginCountry() string       { return p.originCountry }
func (p *Product) Type() ProductType           { return p.productType }
func (p *Product) GenderTarget() GenderTarget  { return p.genderTarget }
func (p *Product) Status() Status              { return p.status }
func (p *Product) RejectionReason() string     { return p.rejectionReason }
func (p *Product) CreatedBySellerID() ids.ID   { return p.createdBySellerID }
func (p *Product) PublishedAt() time.Time      { return p.publishedAt }
func (p *Product) CreatedAt() time.Time        { return p.createdAt }
func (p *Product) UpdatedAt() time.Time        { return p.updatedAt }

// IsPlatformCatalog cho biết đây có phải danh mục chuẩn của nền tảng không.
//
// Sản phẩm chuẩn cho phép nhiều seller gắn offer vào cùng một trang thay vì
// mỗi seller tạo một trang trùng lặp — nền tảng của mô hình Offer.
func (p *Product) IsPlatformCatalog() bool { return p.createdBySellerID.IsZero() }

// IsVisibleToCustomer cho biết có hiển thị cho khách không.
//
// LƯU Ý: hiển thị được KHÔNG có nghĩa là mua được. Còn cần ít nhất một
// Offer đang hoạt động và còn hàng — hai khái niệm riêng, thuộc module khác.
func (p *Product) IsVisibleToCustomer() bool { return p.status == StatusActive }

// Images trả về bản sao để bên ngoài không sửa được trạng thái nội bộ.
func (p *Product) Images() []string {
	return append([]string(nil), p.images...)
}

// Variants trả về các biến thể.
//
// Trả bản sao của LÁT CẮT, nhưng con trỏ Variant vẫn là bản gốc: Variant
// thuộc cùng aggregate nên việc sửa nó qua phương thức của Product là hợp lệ.
func (p *Product) Variants() []*Variant {
	return append([]*Variant(nil), p.variants...)
}

// VariantByID tìm biến thể theo định danh.
func (p *Product) VariantByID(id ids.ID) (*Variant, bool) {
	for _, v := range p.variants {
		if v.ID() == id {
			return v, true
		}
	}
	return nil, false
}

// SKUs trả về toàn bộ SKU của mọi biến thể.
func (p *Product) SKUs() []*SKU {
	var out []*SKU
	for _, v := range p.variants {
		out = append(out, v.SKUs()...)
	}
	return out
}

// ---------------------------------------------------------------- Hành vi

// AddVariant thêm biến thể vào sản phẩm.
//
// Quy tắc 2 (mục 12): không trùng tổ hợp thuộc tính trong một Product.
// Kiểm tra ở ĐÂY chứ không ở tầng database vì tổ hợp thuộc tính là khái
// niệm nghiệp vụ — ràng buộc UNIQUE trên map thuộc tính rất khó biểu diễn.
func (p *Product) AddVariant(v *Variant, now time.Time) error {
	if v == nil {
		return ErrNilVariant
	}
	for _, existing := range p.variants {
		if existing.SameAttributesAs(v) {
			return ErrDuplicateVariant
		}
	}
	v.productID = p.id
	p.variants = append(p.variants, v)
	p.touch(now)
	return nil
}

// SubmitForReview chuyển sản phẩm sang chờ duyệt.
//
// Đây là chỗ áp dụng các kiểm tra tự động ở mục 6 của đặc tả. Kiểm tra tại
// thời điểm gửi duyệt, không phải lúc tạo — cho phép lưu nháp dở dang.
func (p *Product) SubmitForReview(now time.Time) error {
	// Kẹp ở đây chứ không dựa vào bảng chuyển trạng thái: bảng ấy cho hàng đang
	// bán và hàng bị gỡ về chờ duyệt, nhưng chỉ qua đường SỬA.
	if p.status != StatusDraft {
		return ErrInvalidStatus
	}
	if err := p.CheckReadyForReview(); err != nil {
		return err
	}
	return p.transition(StatusPendingReview, now)
}

// CheckReadyForReview kiểm tra sản phẩm đã đủ điều kiện gửi duyệt chưa.
//
// Tách riêng khỏi SubmitForReview để giao diện người dùng hiển thị được
// "còn thiếu gì" TRƯỚC khi người dùng bấm gửi — báo lỗi sau khi bấm là
// trải nghiệm tệ và làm seller bỏ dở việc đăng bán.
func (p *Product) CheckReadyForReview() error {
	return checkPreconditions(reviewPreconditions{
		descriptionText: p.description,
		imageList:       p.images,
		variantCount:    len(p.variants),
		sizeChartRef:    p.sizeChartID,
		productKind:     p.productType,
		material:        p.materialComposition,
	})
}

// reviewPreconditions là ảnh chụp những trường mà điều kiện gửi duyệt nhìn vào.
type reviewPreconditions struct {
	descriptionText string
	imageList       []string
	variantCount    int
	sizeChartRef    ids.ID
	productKind     ProductType
	material        string
}

// checkPreconditions giữ LUẬT ở một chỗ duy nhất.
//
// Nhận giá trị thay vì đọc `p`, để `Edit` kiểm được trạng thái SẮP CÓ trước
// khi chạm vào sản phẩm. Bản trước kiểm sau khi đổi: trạng thái giữ đúng
// nhưng các trường đã bị ghi đè trong bộ nhớ, và một bài test của chính
// luật "tất cả hoặc không gì" bắt được — ảnh bị gỡ dù lượt sửa bị từ chối.
func checkPreconditions(d reviewPreconditions) error {
	if d.descriptionText == "" {
		return ErrMissingDescription
	}
	if len(d.imageList) == 0 {
		return ErrNoImages
	}
	if d.variantCount == 0 {
		return ErrNoVariants
	}
	// Quy tắc 4: sản phẩm thời trang phải có bảng size — nhưng túi và phụ
	// kiện không có size.
	if d.productKind.NeedsSizeChart() && d.sizeChartRef.IsZero() {
		return ErrMissingSizeChart
	}
	// Chất liệu ảnh hưởng trực tiếp tỷ lệ hoàn hàng, nên là điều kiện bắt
	// buộc chứ không phải khuyến nghị.
	if d.material == "" {
		return ErrMissingMaterial
	}
	return nil
}

// Approve duyệt và xuất bản sản phẩm.
func (p *Product) Approve(now time.Time) error {
	if err := p.transition(StatusActive, now); err != nil {
		return err
	}
	// publishedAt chỉ đặt LẦN ĐẦU. Tạm ngừng rồi bán lại không phải là
	// xuất bản mới — báo cáo "sản phẩm mới trong tháng" sẽ sai nếu ghi đè.
	if p.publishedAt.IsZero() {
		p.publishedAt = now
	}
	p.rejectionReason = ""
	// Duyệt lại sau khi nhà bán sửa cũng là gỡ lệnh gỡ hàng.
	p.takedown = nil
	return nil
}

// Reject từ chối sản phẩm, đưa về DRAFT kèm lý do.
//
// Lý do là BẮT BUỘC: "sản phẩm bị từ chối" không cho seller biết phải sửa
// gì, dẫn tới gửi lại y nguyên và tốn thêm một vòng duyệt.
func (p *Product) Reject(reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrEmptyRejectReason
	}
	if err := p.transition(StatusDraft, now); err != nil {
		return err
	}
	p.rejectionReason = reason
	return nil
}

// Deactivate tạm ngừng bán.
func (p *Product) Deactivate(now time.Time) error {
	return p.transition(StatusInactive, now)
}

// Reactivate bán lại sau khi tạm ngừng.
//
// Hàng do nền tảng gỡ thì KHÔNG bật lại bằng đường này: đó là thao tác của
// nhà bán, và cho phép nó là biến lệnh gỡ thành một lời đề nghị.
func (p *Product) Reactivate(now time.Time) error {
	if p.IsTakenDown() {
		return ErrTakenDown
	}
	return p.transition(StatusActive, now)
}

// Archive ngừng bán vĩnh viễn.
//
// KHÔNG xóa dữ liệu (quy tắc 5): đơn hàng cũ vẫn trỏ tới sản phẩm này và
// phải hiển thị được lịch sử mua hàng.
func (p *Product) Archive(now time.Time) error {
	return p.transition(StatusArchived, now)
}

func (p *Product) transition(next Status, now time.Time) error {
	if !p.status.canTransitionTo(next) {
		return ErrInvalidStatus
	}
	p.status = next
	p.touch(now)
	return nil
}

// EditParams là những gì nhà bán SỬA ĐƯỢC trên một sản phẩm nháp.
//
// Con trỏ nil = GIỮ NGUYÊN. Đó là ngữ nghĩa của PATCH: gửi một trường thì
// chỉ đổi trường đó, không phải gửi lại toàn bộ sản phẩm.
//
// # Vì sao KHÔNG có BrandID
//
// Thương hiệu được kiểm quyền bán (`CanSellerSellBrand`) ĐÚNG MỘT LẦN, lúc
// tạo. Cho sửa thương hiệu ở đây là mở một đường vòng qua hàng rào chống
// hàng giả: tạo dưới một thương hiệu OPEN, rồi đổi sang thương hiệu được
// bảo hộ mà gian hàng không có quyền bán.
//
// Nhầm thương hiệu thì tạo sản phẩm mới. Đắt hơn một chút cho nhà bán, rẻ
// hơn rất nhiều so với việc hàng rào có một cửa sau.
type EditParams struct {
	Name                *string
	Slug                *string
	Description         *string
	CareInstructions    *string
	MaterialComposition *string
	OriginCountry       *string
	CategoryID          *ids.ID
	SizeChartID         *ids.ID
	ProductType         *ProductType
	GenderTarget        *GenderTarget

	// Images THAY THẾ toàn bộ danh sách, không nối thêm.
	//
	// `AddImage` có sẵn chỉ nối thêm — một ảnh sai thì không gỡ được. Thay
	// cả danh sách cho phép gỡ, đổi thứ tự (ảnh đầu là ảnh bìa), và thêm,
	// bằng cùng một phép.
	Images *[]string
}

// Sua sửa thông tin sản phẩm.
//
// # Hai trạng thái sửa được, và chúng KẾT THÚC khác nhau
//
//	DRAFT   chỉ nhà bán thấy → sửa xong vẫn là DRAFT.
//	ACTIVE  khách đang thấy  → sửa xong về PENDING_REVIEW, tức TẠM ẨN
//	        khỏi cửa hàng cho tới khi có người duyệt lại.
//
// Vế thứ hai là quyết định ngày 23/09/2026. Cho sửa hàng đang bán mà KHÔNG
// duyệt lại là mở cửa sau: đăng một trang sạch, chờ duyệt xong, rồi tráo
// ảnh và tên. Cấm hẳn thì một lỗi chính tả cũng buộc nhà bán đăng lại sản
// phẩm mới — và họ sẽ làm thế, để lại danh mục đầy bản trùng.
//
// Đưa về hàng chờ duyệt trả đúng giá của việc sửa: nội dung mới phải qua
// mắt người như nội dung cũ đã qua.
//
//	PENDING_REVIEW  người kiểm duyệt ĐANG xem. Sửa lúc này là đổi thứ họ
//	                đang duyệt ngay dưới tay họ.
//	INACTIVE        tạm ngừng bán — bật lại KHÔNG cần duyệt vì nội dung
//	                không đổi. Cho sửa ở đây sẽ phá giả định ấy.
//	ARCHIVED        ngừng vĩnh viễn, không có đường ra.
//
// "Bị trả về" cũng là DRAFT (`Reject` đưa về đó), nên sửa theo lý do từ
// chối rồi gửi lại là đường đi tự nhiên.
//
// # Tất cả hoặc không gì
//
// Kiểm MỌI trường trước, rồi mới đổi. Kiểm tới đâu đổi tới đó thì một
// trường hỏng ở giữa để lại sản phẩm sửa dở — một nửa theo ý cũ, một nửa
// theo ý mới, và không ai biết nửa nào.
func (p *Product) Edit(in EditParams, now time.Time) error {
	if !p.IsEditable() {
		return ErrInvalidStatus
	}
	// Hàng bị nền tảng gỡ sửa được để KHẮC PHỤC, và đi cùng đường với hàng đang
	// bán: phải đủ điều kiện, rồi về hàng chờ duyệt.
	published := p.status != StatusDraft

	// ---- Kiểm, chưa đổi gì.
	var name, slug string
	if in.Name != nil {
		if name = strings.TrimSpace(*in.Name); name == "" {
			return ErrEmptyName
		}
	}
	if in.Slug != nil {
		if slug = strings.TrimSpace(*in.Slug); slug == "" {
			return ErrEmptySlug
		}
	}
	if in.CategoryID != nil && in.CategoryID.IsZero() {
		// Gửi danh mục RỖNG khác với không gửi: nó nghĩa là "bỏ danh mục",
		// mà sản phẩm không tồn tại được nếu thiếu danh mục.
		return ErrMissingCategory
	}
	if in.ProductType != nil && !in.ProductType.valid() {
		return fmt.Errorf("%w: %s", ErrInvalidProductType, *in.ProductType)
	}
	if in.GenderTarget != nil && !in.GenderTarget.valid() {
		return fmt.Errorf("%w: %s", ErrInvalidGender, *in.GenderTarget)
	}
	var imageList []string
	if in.Images != nil {
		imageList = make([]string, 0, len(*in.Images))
		for _, u := range *in.Images {
			u = strings.TrimSpace(u)
			if u == "" {
				return ErrEmptyImageURL
			}
			imageList = append(imageList, u)
		}
	}

	// Hàng ĐANG BÁN: kiểm trạng thái SẮP CÓ, TRƯỚC khi đổi gì.
	//
	// Một sản phẩm ACTIVE đã từng đủ điều kiện. Nhưng lượt sửa có thể gỡ
	// hết ảnh, và khi ấy nó rơi vào hàng chờ duyệt ở trạng thái KHÔNG BAO
	// GIỜ duyệt được — nhà bán mất hàng đang bán mà không hiểu vì sao.
	if published {
		upcoming := reviewPreconditions{
			descriptionText: p.description,
			imageList:       p.images,
			variantCount:    len(p.variants),
			sizeChartRef:    p.sizeChartID,
			productKind:     p.productType,
			material:        p.materialComposition,
		}
		if in.Description != nil {
			upcoming.descriptionText = strings.TrimSpace(*in.Description)
		}
		if in.Images != nil {
			upcoming.imageList = imageList
		}
		if in.SizeChartID != nil {
			upcoming.sizeChartRef = *in.SizeChartID
		}
		if in.ProductType != nil {
			upcoming.productKind = *in.ProductType
		}
		if in.MaterialComposition != nil {
			upcoming.material = strings.TrimSpace(*in.MaterialComposition)
		}
		if err := checkPreconditions(upcoming); err != nil {
			return err
		}
	}

	// ---- Mọi thứ hợp lệ: áp dụng.
	if in.Name != nil {
		p.name = name
	}
	if in.Slug != nil {
		p.slug = slug
	}
	if in.Description != nil {
		p.description = strings.TrimSpace(*in.Description)
	}
	if in.CareInstructions != nil {
		p.careInstructions = strings.TrimSpace(*in.CareInstructions)
	}
	if in.MaterialComposition != nil {
		p.materialComposition = strings.TrimSpace(*in.MaterialComposition)
	}
	if in.OriginCountry != nil {
		p.originCountry = strings.TrimSpace(*in.OriginCountry)
	}
	if in.CategoryID != nil {
		p.categoryID = *in.CategoryID
	}
	if in.SizeChartID != nil {
		p.sizeChartID = *in.SizeChartID
	}
	if in.ProductType != nil {
		p.productType = *in.ProductType
	}
	if in.GenderTarget != nil {
		p.genderTarget = *in.GenderTarget
	}
	if in.Images != nil {
		p.images = imageList
	}

	if published {
		if err := p.transition(StatusPendingReview, now); err != nil {
			return err
		}
		// Lý do từ chối CŨ phải xóa: nó nói về lượt duyệt trước. Để lại thì
		// màn hình nhà bán hiện "Bị trả về" cho một sản phẩm vừa tự nguyện
		// gửi đi duyệt lại.
		p.rejectionReason = ""
	}

	p.touch(now)
	return nil
}

// AddImage thêm ảnh sản phẩm.
func (p *Product) AddImage(url string, now time.Time) error {
	url = strings.TrimSpace(url)
	if url == "" {
		return ErrEmptyImageURL
	}
	p.images = append(p.images, url)
	p.touch(now)
	return nil
}

// AssignSizeChart gắn bảng size.
func (p *Product) AssignSizeChart(id ids.ID, now time.Time) {
	p.sizeChartID = id
	p.touch(now)
}

func (p *Product) touch(now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	p.updatedAt = now
}
