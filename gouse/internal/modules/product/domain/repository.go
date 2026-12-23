package domain

import (
	"context"
	"errors"
	"strings"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
)

// ErrNotFound là lỗi chung khi không tìm thấy bản ghi.
//
// Định nghĩa ở tầng domain, không ở infrastructure: tầng application phải
// xử lý được "không tìm thấy" mà không cần biết dữ liệu đến từ PostgreSQL,
// bộ nhớ hay dịch vụ ngoài.
var ErrNotFound = errors.New("product: không tìm thấy")

// ErrSKUCodeTaken khi mã SKU đã thuộc về một sản phẩm khác.
//
// Quy tắc 1 (docs/04-modules/product.md mục 12): sku_code duy nhất TOÀN
// HỆ THỐNG. Trùng mã nghĩa là hai mặt hàng khác nhau dùng chung một định
// danh kho — tồn kho và đơn hàng sẽ trỏ nhầm chỗ.
var ErrSKUCodeTaken = errors.New("product: mã SKU đã được dùng")

// ErrConcurrentUpdate khi sản phẩm đã bị người khác sửa sau lúc mình đọc.
var ErrConcurrentUpdate = errors.New("product: sản phẩm vừa được người khác thay đổi")

// ErrSlugTaken khi slug đã thuộc về một sản phẩm khác.
//
// Slug nằm trên URL công khai; trùng slug nghĩa là hai sản phẩm tranh nhau
// một địa chỉ.
var ErrSlugTaken = errors.New("product: slug đã được dùng")

// ProductRepository là PORT — tầng domain định nghĩa cái nó cần, tầng
// infrastructure cài đặt.
//
// Hướng phụ thuộc này là điểm mấu chốt: domain không phụ thuộc database,
// database phụ thuộc domain. Nhờ vậy đổi PostgreSQL sang thứ khác không
// phải sửa một dòng nào trong domain.
type ProductRepository interface {
	// Save trả ErrConcurrentUpdate nếu có người khác vừa sửa cùng sản phẩm.
	Save(ctx context.Context, p *Product) error

	// SaveWithAudit lưu và chạy fn trong CÙNG một giao dịch: fn hỏng thì sản
	// phẩm giữ nguyên.
	SaveWithAudit(ctx context.Context, p *Product, fn func(ctx context.Context) error) error

	// TakenSKUCodes trả những mã đã có trên hệ thống, trong số các mã được hỏi.
	TakenSKUCodes(ctx context.Context, codes []string) (map[string]bool, error)

	FindByID(ctx context.Context, id ids.ID) (*Product, error)
	FindBySlug(ctx context.Context, slug string) (*Product, error)

	// FindByIDs nhận DANH SÁCH, không nhận một id.
	//
	// Thiết kế này bắt buộc bên gọi nghĩ theo lô và tránh vấn đề N+1:
	// hiển thị 50 sản phẩm phải là 1 truy vấn, không phải 50.
	FindByIDs(ctx context.Context, list []ids.ID) (map[ids.ID]*Product, error)

	// FindByCollection lấy sản phẩm thuộc một bộ sưu tập.
	FindByCollection(ctx context.Context, collectionID ids.ID) ([]*Product, error)

	// List lọc sản phẩm theo điều kiện.
	List(ctx context.Context, f Filter) ([]*Product, error)

	// ListSizes lấy các size đang có ở sản phẩm khách xem được, không trùng
	// (bỏ qua hoa thường) và CHƯA sắp xếp. categoryIDs rỗng là mọi danh mục.
	ListSizes(ctx context.Context, categoryIDs []ids.ID) ([]string, error)

	// FindBySKUCode tra ngược từ mã SKU về sản phẩm chứa nó.
	//
	// Cần cho quét mã vạch ở kho và cho việc kiểm tra tính duy nhất
	// toàn hệ thống của mã SKU (quy tắc 1).
	FindBySKUCode(ctx context.Context, code string) (*Product, error)

	// FindBySKUIDs tra ngược từ danh sách SKU về sản phẩm.
	//
	// Module cart và order giữ sku_id; khi hiển thị đơn hàng chúng cần tên
	// và ảnh sản phẩm. Không có hàm này, chúng sẽ phải gọi lặp từng cái.
	FindBySKUIDs(ctx context.Context, skuIDs []ids.ID) (map[ids.ID]*Product, error)
}

// Filter là điều kiện lọc sản phẩm.
//
// Trường rỗng nghĩa là không lọc theo tiêu chí đó.
type Filter struct {
	BrandID ids.ID

	// CategoryIDs khớp BẤT KỲ danh mục nào trong danh sách.
	//
	// Là danh sách vì chọn "Nữ" phải ra cả hàng gắn ở "Nữ › Áo". Cây danh mục
	// thuộc module catalog, nên tầng application mở rộng cây TRƯỚC khi lọc.
	CategoryIDs []ids.ID

	CollectionID ids.ID
	ProductType  ProductType
	Gender       GenderTarget
	Status       Status

	// SellerID lọc theo người tạo.
	//
	// QUAN TRỌNG cho bảo mật: seller chỉ được thấy sản phẩm của MÌNH.
	// Lọc phải nằm trong TRUY VẤN, không phải ở tầng hiển thị — lọc ở tầng
	// hiển thị nghĩa là dữ liệu seller khác đã rời khỏi database và chỉ
	// cần một lỗi nhỏ là rò rỉ.
	SellerID ids.ID

	// OnlyVisible chỉ lấy sản phẩm khách xem được (ACTIVE).
	OnlyVisible bool

	// Query là từ khóa tìm kiếm, khớp theo tên sản phẩm.
	//
	// Tìm kiếm MVP là SQL cơ bản (mvp.md mục 4): so khớp chuỗi con, không
	// dấu, không xếp hạng liên quan. Chỉ mục tìm kiếm riêng là hạ tầng
	// thêm KHI ĐO ĐƯỢC nhu cầu — xem future-phases.md.
	Query string

	// Sizes lọc theo size của BIẾN THỂ. Khớp bất kỳ giá trị nào trong danh sách.
	//
	// Bộ lọc quan trọng nhất của một sàn thời trang: khách chỉ mặc vừa một
	// hai size, và danh mục không lọc được size là danh mục họ phải mở
	// từng sản phẩm mới biết có mua được không.
	Sizes []string

	// ColorFamilies lọc theo NHÓM màu, không phải tên màu cụ thể.
	//
	// Xem domain.InferColorFamily để biết vì sao lọc theo nhóm.
	ColorFamilies []string

	Limit  int
	Offset int

	// AfterID đọc tiếp SAU sản phẩm này, theo đúng thứ tự `List` trả về.
	//
	// Mốc theo khóa chứ không phải Offset: hàng mới đăng hay vừa bị gỡ giữa hai
	// lần lật trang không làm khách thấy trùng hoặc sót món nào.
	AfterID ids.ID
}

// Narrowed cho biết bộ lọc có thu hẹp danh mục, KHÔNG tính từ khóa tìm kiếm.
func (f Filter) Narrowed() bool {
	return !f.BrandID.IsZero() || len(f.CategoryIDs) > 0 || !f.CollectionID.IsZero() ||
		f.ProductType != "" || f.Gender != "" ||
		len(f.NormalizedSizes()) > 0 || len(f.NormalizedColorFamilies()) > 0
}

// NormalizedSizes và NormalizedColorFamilies trả danh sách lọc ĐÃ CHUẨN HÓA.
//
// # Vì sao nằm ở MIỀN chứ không ở từng kho
//
// So sánh không phân biệt hoa thường là một QUY TẮC của bộ lọc, không
// phải chi tiết của PostgreSQL. Mỗi kho tự chuẩn hóa nghĩa là hai kho có
// thể chuẩn hóa khác nhau — và bản in-memory chạy trong test sẽ xanh cho
// hành vi mà production không có.
//
// Đó không phải lo xa: tới 24/09/2026 bản in-memory BỎ QUA hẳn hai bộ lọc
// này, nên mọi lượt chạy ở môi trường phát triển đều trả về toàn bộ danh
// mục bất kể lọc màu nào — lúc ấy `MODULES_STORAGE` mặc định là `memory`.
// Mặc định nay là `postgres`, nhưng phép so khớp vẫn phải ở một chỗ.
//
// Size về CHỮ THƯỜNG: người bán gõ "m", "M", "Free size" tùy ý.
// Nhóm màu về CHỮ HOA: nhóm là hằng số hệ thống, không phải chuỗi người
// dùng nhập — xem ColorFamily.
func (f Filter) NormalizedSizes() []string { return normalizeFilterValues(f.Sizes, strings.ToLower) }

func (f Filter) NormalizedColorFamilies() []string {
	return normalizeFilterValues(f.ColorFamilies, strings.ToUpper)
}

// MatchesVariants trả true nếu bộ lọc biến thể KHÔNG loại sản phẩm này.
//
// Tương đương hai mệnh đề EXISTS của bản PostgreSQL: mỗi bộ lọc cần ÍT
// NHẤT MỘT biến thể chưa lưu trữ khớp; danh sách rỗng thì không lọc.
func (f Filter) MatchesVariants(variantList []*Variant) bool {
	return attributeMatches(variantList, AttrSize, f.NormalizedSizes(), strings.ToLower) &&
		attributeMatches(variantList, AttrColorFamily, f.NormalizedColorFamilies(), strings.ToUpper)
}

func attributeMatches(
	variantList []*Variant, attrKey string, accepted []string, normalize func(string) string,
) bool {
	if len(accepted) == 0 {
		return true
	}
	for _, v := range variantList {
		if v == nil || v.Status() == StatusArchived {
			continue
		}
		value := normalize(v.Attributes()[attrKey])
		for _, x := range accepted {
			if value == x {
				return true
			}
		}
	}
	return false
}

// normalizeFilterValues trả NIL khi không có gì để lọc, không phải mảng rỗng.
//
// Điều kiện SQL bên PostgreSQL dùng `$n::text[] IS NULL` để bỏ qua bộ lọc.
// Một mảng rỗng KHÔNG phải "không lọc" — nó là "không khớp gì cả", và khi
// ấy danh mục trả về trắng trơn.
func normalizeFilterValues(v []string, f func(string) string) []string {
	if len(v) == 0 {
		return nil
	}
	out := make([]string, 0, len(v))
	for _, x := range v {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, f(x))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
