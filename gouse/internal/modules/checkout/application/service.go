// Package application chứa các use case của module checkout.
//
// Đây là tầng ĐIỀU PHỐI của hệ thống: nó gọi cart, inventory, marketplace
// và order, nhưng gần như không sở hữu luật nghiệp vụ nào của riêng mình.
//
// Điều khó nhất ở đây không phải logic mà là XỬ LÝ THẤT BẠI GIỮA CHỪNG:
// StartCheckout giữ hàng cho từng món rồi mới tạo phiên, nên một lỗi ở
// bước sau sẽ để lại hàng bị khóa mà không phiên nào tham chiếu tới —
// khóa vĩnh viễn cho tới khi có người phát hiện thủ công.
package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/kernel/types"
	"github.com/fashion-commerce/platform/internal/modules/checkout/domain"
	"github.com/fashion-commerce/platform/internal/platform/metrics"
)

// Clock cho phép test kiểm soát thời gian.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return types.Now() }

var SystemClock Clock = systemClock{}

var (
	// ErrOutOfStock khi không giữ đủ hàng cho giỏ.
	ErrOutOfStock = errors.New("checkout: không đủ hàng")

	// ErrStockConflict khi KHÔNG giữ được hàng vì tranh chấp đồng thời,
	// chứ không phải vì hết hàng.
	//
	// # Vì sao phải tách khỏi ErrOutOfStock
	//
	// Với KHÁCH thì hai thứ giống nhau — "không mua được món này" — nên
	// thông điệp trả ra vẫn là một. Nhưng với NỀN TẢNG chúng khác hẳn:
	//
	//	hết hàng    sự thật nghiệp vụ; thử lại vô ích, hàng không tự có
	//	tranh chấp  vấn đề năng lực; thử lại ĐƯỢC, hàng vẫn còn nguyên
	//
	// Gộp hai thứ vào một nhãn khiến chỉ số nói dối theo hướng nguy hiểm
	// nhất: nền tảng từ chối bán trong khi kho đầy, và bảng theo dõi ghi
	// "hết hàng" nên không ai đi tìm nguyên nhân thật.
	//
	// Đo tải 04/09 dựng lại đúng chuyện đó: 43/500 lượt bị từ chối vì
	// "không đủ số lượng" trong khi tồn kho còn hơn 49.000 đơn vị.
	//
	// Module inventory ĐÃ tách sẵn (ErrInsufficientStock vs ErrConflict)
	// và ghi rõ chúng "khác hoàn toàn"; chỗ này chỉ giữ lại phân biệt đó
	// thay vì làm mất nó.
	ErrStockConflict = errors.New("checkout: tranh chấp tồn kho, thử lại được")

	// ErrEmptyCart khi giỏ không có món nào mua được.
	ErrEmptyCart = errors.New("checkout: giỏ hàng không có món nào mua được")

	// ErrProductTakenDown khi nền tảng gỡ một sản phẩm SAU lúc khách mở phiên.
	ErrProductTakenDown = errors.New("checkout: sản phẩm đã bị gỡ khỏi cửa hàng")
)

// ---------------------------------------------------------------- Cổng ra

// CartPort là những gì checkout cần từ module cart.
type CartPort interface {
	// LoadPurchasable trả các món MUA ĐƯỢC của giỏ.
	//
	// Chỉ món mua được: giỏ giữ cả món hết hàng để khách thấy và quyết
	// định, nhưng chúng không được vào phiên thanh toán.
	LoadPurchasable(ctx context.Context, cartID ids.ID) (CartSnapshot, error)

	// MarkConverted đánh dấu giỏ đã thành đơn.
	MarkConverted(ctx context.Context, cartID ids.ID) error

	// ActiveCartID trả giỏ đang dùng của một người mua.
	//
	// Có mặt ở đây để tầng HTTP KHÔNG nhận cart_id từ client: giỏ nào là
	// của ai do máy chủ quyết định từ danh tính người gọi. Cho client chỉ
	// định nghĩa là ai cũng mở được phiên thanh toán trên giỏ người khác.
	ActiveCartID(ctx context.Context, customerID, sessionID string) (ids.ID, error)
}

// ProductPort là những gì checkout cần từ module product.
type ProductPort interface {
	// TakenDownSKUs trả những SKU thuộc sản phẩm bị NỀN TẢNG gỡ.
	//
	// Hẹp hơn "không còn bán": nhà bán tạm ngừng hoặc sửa mô tả thì phiên đang mở
	// vẫn hoàn tất được — giá đã chốt, hàng đã giữ cho khách. Hàng vi phạm thì
	// không.
	TakenDownSKUs(ctx context.Context, skuIDs []ids.ID) (map[ids.ID]bool, error)
}

// CartSnapshot là ảnh chụp giỏ tại thời điểm bắt đầu checkout.
type CartSnapshot struct {
	CartID     ids.ID
	CustomerID ids.ID

	// GuestEmail và GuestPhone để notification liên hệ được với khách
	// vãng lai.
	//
	// Bắt buộc phải có trong payload: module notification KHÔNG được gọi
	// ngược lại checkout hay customer để lấy — nó phụ thuộc toàn hệ thống
	// thì không tách được, và một module lỗi làm hỏng cả việc gửi email.
	GuestEmail string
	GuestPhone string

	Currency money.Currency
	Items    []CartItemSnapshot
}

// CartItemSnapshot là một món mua được trong giỏ.
//
// Giá ở đây là giá HIỆN TẠI của giỏ — nó sẽ được ĐÓNG BĂNG khi vào phiên.
type CartItemSnapshot struct {
	CartItemID ids.ID
	OfferID    ids.ID
	SKUID      ids.ID
	SellerID   ids.ID

	// SellerName và HandlingTimeHours để dựng NHÓM GIAO HÀNG: mỗi nhóm
	// hiển thị tên nhà bán và ngày giao dự kiến RIÊNG (checkout.md mục 7).
	//
	// Đi qua giỏ chứ không tra thẳng marketplace: `cart` là ranh giới đọc
	// offer, `checkout` đóng băng thứ cart đưa sang — cùng đường với giá
	// và tỷ lệ hoa hồng.
	SellerName        string
	HandlingTimeHours int

	ProductName        string
	VariantDescription string
	UnitPrice          money.Money
	Quantity           int

	SourceContentID ids.ID
	SourceCreatorID ids.ID
}

// InventoryPort là những gì checkout cần từ module inventory.
type InventoryPort interface {
	// FindItemsForSKUs tra bản ghi tồn kho của nhiều SKU.
	FindItemsForSKUs(ctx context.Context, skuIDs []ids.ID) (map[ids.ID][]StockItem, error)

	// Reserve giữ hàng. Đây là nơi DUY NHẤT trong hệ thống khóa tồn kho
	// cho khách hàng.
	//
	// Cài đặt PHẢI trả ErrStockConflict khi không giữ được vì tranh
	// chấp đồng thời, và một lỗi khác khi thật sự hết hàng. Trộn hai thứ
	// làm chỉ số nói dối — xem chú thích ở ErrStockConflict.
	Reserve(ctx context.Context, itemID, checkoutID ids.ID, qty int, ttl time.Duration) (ids.ID, error)

	Release(ctx context.Context, reservationID ids.ID) error
	Extend(ctx context.Context, reservationID ids.ID, d time.Duration) error
}

// StockItem là một bản ghi tồn kho khả dụng.
type StockItem struct {
	ItemID    ids.ID
	Available int

	// OwnerID là CHỦ SỞ HỮU số hàng này — không phải kho chứa nó.
	//
	// Bắt buộc để giữ hàng đúng: một SKU có thể có tồn kho của nhiều chủ
	// (đó chính là điều làm nên cái chợ), và giữ nhầm chủ là trừ hàng của
	// người không bán được món đó.
	OwnerID ids.ID
}

// SellerPort trả những gì checkout cần biết về nhà bán ngoài hoa hồng.
//
// Tách khỏi CommissionPort vì đây là câu hỏi khác: hoa hồng là TIỀN, chủ
// sở hữu tồn kho là TÀI SẢN. Gộp hai thứ vào một cổng khiến cái tên không
// còn nói đúng nó làm gì.
type SellerPort interface {
	// InventoryOwnerID trả chủ sở hữu tồn kho của nhà bán này.
	//
	// Với nhà bán ngoài là chính họ; với own brand (seller NỘI BỘ) là nền
	// tảng. Quy tắc nằm ở inventory.OwnerForSeller.
	InventoryOwnerID(ctx context.Context, sellerID ids.ID) (ids.ID, error)
}

// CommissionPort trả tỷ lệ hoa hồng của seller.
//
// Chỉ TỶ LỆ, không phải số tiền: tính tiền ở hai nơi sẽ ra hai con số khi
// quy tắc làm tròn khác nhau.
type CommissionPort interface {
	RateForSeller(ctx context.Context, sellerID ids.ID) (types.BasisPoints, error)
}

// EventPublisher phát domain event.
//
// Là PORT do tầng application định nghĩa, nên nó không biết outbox hay
// database — chỉ biết "có một sự thật cần thông báo".
//
// Ngữ cảnh truyền vào PHẢI mang giao dịch của kho lưu trữ (xem
// domain.TxFunc): event ghi ở giao dịch khác nghĩa là phiên có thể chuyển
// COMPLETED trong khi event không tồn tại, và tồn kho sẽ mãi ở Reserved
// cho một đơn đã bán xong.
type EventPublisher interface {
	PublishCheckoutCompleted(ctx context.Context, e CheckoutCompleted) error

	// PublishCheckoutStarted và PublishCheckoutExpired là hai KHÚC GIỮA
	// của phễu chuyển đổi.
	//
	// Không có chúng, analytics chỉ biết hai đầu — thêm giỏ và đặt đơn —
	// nên câu "khách rơi ở đâu" không trả lời được: rơi giữa GIỎ và phiên
	// thanh toán, hay rơi TRONG phiên, là hai vấn đề khác nhau với hai
	// cách chữa khác nhau. Đo trên dữ liệu thật lúc thêm: 9.668 lượt thêm
	// giỏ, 3.207 đơn, và 8.714 phiên KHÔNG hề được ghi nhận — trong đó
	// 5.522 phiên bỏ dở.
	PublishCheckoutStarted(ctx context.Context, e CheckoutStarted) error
	PublishCheckoutExpired(ctx context.Context, e CheckoutExpired) error
}

// CheckoutStarted là sự thật "phiên thanh toán đã mở VÀ hàng đã giữ xong".
//
// Đây là THÔNG BÁO việc đã xảy ra, không phải mệnh lệnh giữ hàng: việc giữ
// đã chạy ĐỒNG BỘ trước đó, vì checkout phải biết NGAY có giữ được hay
// không để quyết định có mở phiên hay không. Phát event rồi đi tiếp sẽ có
// lúc khách thấy màn hình thanh toán cho hàng đã hết.
type CheckoutStarted struct {
	CheckoutID ids.ID
	CartID     ids.ID
	CustomerID ids.ID

	// LineCount và Subtotal cho phép analytics đo giá trị phiên bỏ dở mà
	// không phải gọi ngược lại checkout.
	LineCount int
	Subtotal  money.Money
}

// CheckoutExpired là sự thật "phiên hết hạn, hàng ĐÃ được nhả".
//
// Hàng nhả ĐỒNG BỘ trong cùng thao tác dọn, không qua event: nhả qua event
// nghĩa là có khoảng thời gian phiên đã chết mà hàng vẫn khóa, và nếu event
// thất bại thì hàng khóa vĩnh viễn.
type CheckoutExpired struct {
	CheckoutID ids.ID
	CartID     ids.ID
	CustomerID ids.ID

	LineCount int
	Subtotal  money.Money
}

// CheckoutCompleted là sự thật "phiên thanh toán đã tạo đơn thành công".
//
// Payload chứa ĐỦ thông tin để bên nhận xử lý mà KHÔNG phải gọi ngược lại:
// inventory cần reservationID để commit, và nó không nên phải hỏi checkout.
type CheckoutCompleted struct {
	CheckoutID ids.ID
	OrderID    ids.ID

	// OrderNumber là mã hiển thị, dùng để đánh số đơn thực hiện: -A, -B, -C.
	OrderNumber string

	CartID     ids.ID
	CustomerID ids.ID

	// GuestEmail và GuestPhone để notification liên hệ được với khách
	// vãng lai.
	//
	// Bắt buộc phải có trong payload: module notification KHÔNG được gọi
	// ngược lại checkout hay customer để lấy — nó phụ thuộc toàn hệ thống
	// thì không tách được, và một module lỗi làm hỏng cả việc gửi email.
	GuestEmail string
	GuestPhone string

	// VisitID là mã LƯỢT TRUY CẬP đã đặt đơn — THÊM Ở PHIÊN BẢN 9.
	//
	// `analytics` BẮT BUỘC phải có nó. Trước đó nó rơi về mã phiên thanh
	// toán, và mã ấy không giao với mã lượt truy cập của sự kiện xem hàng
	// — nên tử số và mẫu số của `conversion_rate` nằm ở hai không gian mã
	// khác nhau và tỷ lệ bằng 0 vĩnh viễn (ADR-0020).
	VisitID string

	// PaymentMethod là cách khách chọn trả tiền — THÊM Ở PHIÊN BẢN 2.
	//
	// Fulfillment BẮT BUỘC phải có nó: nó quyết định đơn thực hiện sinh ra
	// đã được phép giao hàng chưa. COD được phép ngay (tiền về lúc giao);
	// đơn trả trước phải chờ `order.paid` (ADR-0018 phần A2).
	//
	// Vì bên nhận không làm đúng việc nếu thiếu trường này, nó là ca TĂNG
	// PHIÊN BẢN theo ADR-0016 phần 1 — không phải trường thuần hiển thị.
	PaymentMethod string

	// ShippingFee là phí vận chuyển khách trả — THÊM Ở PHIÊN BẢN 3.
	//
	// Payment BẮT BUỘC phải có nó. Bút toán doanh thu trước nay chỉ ghi
	// tổng dòng HÀNG, nên khoản phí vận chuyển khách trả không nằm ở đâu
	// trong sổ cái cả. Lỗ hổng đó vô hình cho tới ADR-0018: khi bút toán
	// thu tiền ghi CÓ khoản phải thu đúng bằng số tiền khách trả, phần
	// chênh lệch lộ ra thành số dư phải thu ÂM.
	ShippingFee money.Money

	// DiscountAmount là khoản giảm giá — THÊM Ở PHIÊN BẢN 4.
	//
	// Payment BẮT BUỘC phải có nó, và lệch theo hướng NGƯỢC với phí vận
	// chuyển: bút toán doanh thu ghi tổng dòng hàng GỐC, còn khách chỉ
	// trả phần đã trừ. Không ghi khoản giảm thì sau khi thu tiền, khoản
	// phải thu còn dư đúng bằng số đã giảm — khách "nợ" vĩnh viễn một
	// khoản không ai đòi.
	DiscountAmount money.Money

	// CouponCode là mã giảm giá đã áp — THÊM Ở PHIÊN BẢN 7.
	//
	// `promotion` BẮT BUỘC phải có nó để ghi nhận lượt dùng. Không ghi thì
	// MỌI giới hạn của mã đều vô hiệu: `CountByCustomer` luôn trả 0, bộ
	// đếm tổng không tăng nên `max_uses` không bao giờ chạm, và ngân sách
	// khuyến mãi không bao giờ cạn. Một mã phát ra dùng được vô hạn lần
	// bởi vô hạn người.
	CouponCode string

	// ShippingMethod là phương thức vận chuyển khách đã chọn — THÊM Ở
	// PHIÊN BẢN 8.
	//
	// `fulfillment` BẮT BUỘC phải có nó: đơn thực hiện lưu phương thức
	// giao, và `payment` tra giá trả hãng vận chuyển theo đúng trường đó
	// (ADR-0018). Trước phiên bản này, trường `shipping_method` của đơn
	// thực hiện RỖNG trên cả 3.207 dòng — không ai từng gán nó — nên bút
	// toán chi phí hãng im lặng vì MỘT lý do thứ hai, độc lập với việc
	// chưa khai giá, và không chú thích nào nói ra.
	ShippingMethod string

	// DiscountAllocations là bảng chia chi phí khoản giảm — THÊM Ở PHIÊN BẢN 6.
	//
	// Thay cho `discount_seller_id` của phiên bản 5: một mã gian hàng chỉ
	// nói được "ai chịu TRỌN", không nói được chương trình CHIA ĐÔI mỗi
	// bên gánh bao nhiêu đồng. Payment ghi một dòng NỢ cho mỗi phần.
	//
	// Rỗng nghĩa là nền tảng gánh trọn.
	DiscountAllocations []domain.DiscountCostAllocation

	// ShippingAddress là nơi hàng phải đến.
	//
	// SELLER cần nó để in phiếu giao hàng. Không có nó thì họ biết nhặt gì
	// mà không biết gửi đi đâu — và họ KHÔNG được phép mở đơn hàng gốc để
	// tra, vì ở đó có cả hàng của seller khác và email khách.
	ShippingAddress domain.Address

	Currency money.Currency

	// Reservations là các dòng hàng đã giữ chỗ, kèm đủ dữ liệu cho mọi
	// bên nhận.
	Reservations []ReservedLine
}

// ReservedLine là một dòng hàng đã giữ chỗ.
//
// Chứa ĐỦ dữ liệu cho mọi bên nhận: inventory cần reservationID để commit,
// fulfillment cần lineID và tiền để tách đơn, supply-chain cần skuID và
// số lượng để ghi tín hiệu.
//
// Nhồi đủ ngay từ đầu là chủ ý: nếu thiếu, mỗi bên nhận sẽ phải gọi ngược
// lại checkout — đúng thứ kiến trúc event sinh ra để tránh.
type ReservedLine struct {
	ReservationID   ids.ID
	InventoryItemID ids.ID

	// LineID là dòng hàng trong ĐƠN HÀNG, không phải trong phiên.
	//
	// fulfillment gom các dòng theo seller và lưu lại danh sách này để
	// biết gói nào chứa món nào.
	LineID ids.ID

	SKUID    ids.ID
	SellerID ids.ID
	Quantity int

	// ProductName để notification viết được email mà không phải gọi ngược
	// module product.
	ProductName string

	// VariantDescription ("Trắng / M") là thứ SELLER cần để nhặt đúng hàng.
	//
	// Với thời trang, tên sản phẩm KHÔNG đủ: cùng một chiếc áo có năm size
	// và ba màu nằm ở năm ô kệ khác nhau. Thiếu nó thì seller phải mở đơn
	// hàng gốc — mà họ không được phép xem đơn gốc.
	VariantDescription string

	// UnitPrice ĐÃ ĐÓNG BĂNG. Có cả nó lẫn LineTotal là chủ ý: chia
	// LineTotal cho Quantity là phép chia số nguyên, và nó làm tròn sai
	// với những giá không chia hết.
	UnitPrice money.Money

	// Tiền ĐÃ ĐÓNG BĂNG, để seller đối soát phần của mình mà không cần
	// thấy toàn bộ đơn hàng.
	LineTotal        money.Money
	CommissionAmount money.Money
}

// OrderPort là những gì checkout cần từ module order.
type OrderPort interface {
	// PlaceOrder tạo đơn từ các con số ĐÃ CHỐT.
	//
	// Mọi con số truyền xuống là con số khách ĐÃ NHÌN THẤY ở màn hình
	// thanh toán. Module order không tra lại giá — đó là thiết kế, không
	// phải thiếu sót.
	PlaceOrder(ctx context.Context, in PlaceOrderInput) (PlacedOrder, error)

	// GetOrder đọc lại một đơn ĐÃ tạo, cho đường THỬ LẠI.
	//
	// Phiên đã hoàn tất thì `CompleteCheckout` thoát sớm và không đi qua
	// `PlaceOrder`, nên nó không có gì trong tay ngoài mã đơn cất trên
	// phiên. Thiếu hàm này thì lần thử lại trả về mã đơn RỖNG — xem chú
	// thích ở nhánh "Lớp 1".
	GetOrder(ctx context.Context, orderID ids.ID) (PlacedOrder, error)
}

// ShippingPort là những gì checkout CẦN từ fulfillment: một con số phí.
//
// Khai HẸP thay vì nhận cả `fulfillment.API`: checkout không có việc gì
// với lô hàng, hãng vận chuyển hay tiến độ giao. Một interface rộng buộc
// mọi bản giả trong test phải cài hàng chục phương thức nó không dùng.
type ShippingPort interface {
	// EstimateShipping trả tổng phí VÀ chi tiết theo từng nguồn.
	//
	// Chi tiết cần cho `shipping_groups` — mục 7 của đặc tả quyết định
	// hiển thị thời gian giao RIÊNG cho từng nhóm. Trước 17/09 cổng này
	// chỉ lấy tổng và vứt phần còn lại, kèm chú thích nói trang hiển thị
	// "hỏi thẳng fulfillment" — nhưng KHÔNG có endpoint nào như vậy, nên
	// bảng kê theo nhóm không tồn tại ở bất kỳ đâu.
	EstimateShipping(
		ctx context.Context, method string, sellerIDs []string, currency string,
	) (ShippingEstimate, error)
}

// ShippingEstimate là kết quả ước tính mà checkout cần.
type ShippingEstimate struct {
	Total int64

	// TheoNguon là phí và số ngày vận chuyển của TỪNG nguồn hàng.
	PerSource []FeePerSource
}

// FeePerSource là ước tính cho một kiện.
type FeePerSource struct {
	SellerID string
	Amount   int64

	// Days là thời gian VẬN CHUYỂN, không gồm thời gian chuẩn bị hàng.
	Days int
}

// PolicyPort cấp hai con số kinh doanh sửa được lúc chạy (ADR-0015).
//
// Khai ở đây thay vì đọc thẳng `opsconfig`: tầng application không cần
// biết cấu hình nằm ở đâu, và bản giả trong test đặt được giá trị mà không
// phải dựng cả một kho cấu hình.
type PolicyPort interface {
	// DefaultHandlingHours dùng cho dòng hàng không biết thời gian chuẩn bị.
	DefaultHandlingHours() int

	// TaxRateBP là thuế suất theo phần vạn (800 = 8%).
	TaxRateBP() int32

	// FreeShippingThreshold là tiền hàng tối thiểu để miễn phí vận chuyển.
	FreeShippingThreshold() int64
}

// PaymentPort là những gì checkout CẦN từ payment.
type PaymentPort interface {
	// NewIntent ghi số tiền hệ thống CHỜ THU cho một đơn trả trước.
	//
	// IDEMPOTENT theo đơn. Phương thức KHÔNG trả trước (COD, hoặc rỗng)
	// trả lỗi mà `LaPhuongThucKhongTraTruoc` nhận ra được — bên gọi BỎ
	// QUA, vì đó là câu trả lời đúng chứ không phải hỏng.
	NewIntent(ctx context.Context, orderID ids.ID, amount money.Money, payMethod string) error

	// IsIntentNotNeeded phân biệt "COD, không cần intent" với "hỏng thật".
	IsIntentNotNeeded(err error) bool
}

// completionGrace là quãng thời gian phiên được giữ thêm trong lúc tạo đơn.
//
// Chọn 30 giây vì việc còn lại chỉ là hai lượt ghi database. Rộng rãi so
// với thực tế nhưng vẫn đủ ngắn để hàng không bị khóa lâu nếu tiến trình
// chết giữa chừng — và nó TỰ hết, không để lại trạng thái nào phải dọn.
const completionGrace = 30 * time.Second

// AllocationLine là một dòng hàng đưa đi phân bổ giảm giá.
type AllocationLine struct {
	LineID ids.ID

	// Total là giá trị dòng, dùng làm TỶ LỆ phân bổ.
	Total money.Money
}

// PlaceOrderInput là dữ liệu tạo đơn.
type PlaceOrderInput struct {
	CustomerID ids.ID
	GuestEmail string
	GuestPhone string

	ShippingAddress domain.Address

	Currency       money.Currency
	ShippingFee    money.Money
	DiscountAmount money.Money
	TaxAmount      money.Money

	Lines          []PlaceOrderLine
	IdempotencyKey string

	// SourceCheckoutID là phiên thanh toán này. Xem migrations/000029:
	// nó cưỡng chế "một phiên sinh tối đa một đơn" ở tầng database, thứ
	// mà ba lớp kiểm ở tầng ứng dụng đều không giữ nổi khi chạy song song.
	SourceCheckoutID ids.ID

	// PaymentMethod là cách khách chọn để trả tiền, lấy từ thân request
	// của `complete`.
	//
	// Checkout KHÔNG lưu trường này lên aggregate: nó xuất hiện ở đúng một
	// thời điểm — lúc hoàn tất — và đi thẳng vào đơn. Cất nó lên phiên sẽ
	// tạo một bản sao thứ hai của cùng một sự thật, mà phiên thì bị dọn đi
	// sau khi hoàn tất còn đơn thì sống mãi.
	PaymentMethod string
}

// PlaceOrderLine là một dòng hàng với con số đã đóng băng.
type PlaceOrderLine struct {
	OfferID  ids.ID
	SKUID    ids.ID
	SellerID ids.ID

	ProductName        string
	VariantDescription string
	UnitPrice          money.Money
	Quantity           int
	CommissionRate     types.BasisPoints

	// AttributedCreatorID là creator được QUY CÔNG cho dòng này.
	//
	// Chở từ giỏ qua phiên tới đơn. Kernel không tính hoa hồng creator và
	// không biết tỷ lệ — đó là việc của module affiliate, và tỷ lệ đóng
	// băng trong bảng `attribution` của nó.
	AttributedCreatorID ids.ID

	// AttributedContentID là nội dung dẫn tới lượt mua. Rỗng = không có.
	//
	// Chuỗi này tới migration 000060 mới đi hết: trước đó `order_line`
	// không có cột nội dung, nên nó dừng ở `checkout_line` và
	// `attribution.content_id` của affiliate luôn rỗng (P3-84).
	AttributedContentID ids.ID

	// DiscountBearer là bên gánh phần giảm của dòng này.
	//
	// Đóng băng từ phiên thanh toán (xem migration 000046). Trước đây tầng
	// adapter gán cứng "PLATFORM", nên chương trình do nhà bán tự chạy vẫn
	// bị ghi là nền tảng gánh — và đối soát cuối kỳ trừ nhầm bên.
	DiscountBearer string

	// GiamGia là phần giảm ĐÃ PHÂN BỔ cho dòng này, số DƯƠNG.
	//
	// Đóng băng vào đơn hàng để việc trả hàng tính đúng giá thực trả.
	Discount money.Money
}

// PlacedOrder là kết quả tạo đơn.
type PlacedOrder struct {
	OrderID     ids.ID
	OrderNumber string

	// PaymentMethod là phương thức ĐÃ GHI VÀO ĐƠN.
	//
	// Trả về từ module order thay vì dội lại thân request, và khác biệt
	// đó chỉ lộ ra ở đường THỬ LẠI: gọi lại cùng khóa idempotency với một
	// phương thức khác phải nhận về phương thức của đơn ĐÃ tạo, không phải
	// cái vừa gửi. Dội lại thân request sẽ báo cho khách một điều không
	// đúng với thứ nằm trong database.
	PaymentMethod string

	// Lines nối dòng của PHIÊN với dòng của ĐƠN vừa tạo.
	//
	// Cần vì hai bên đánh mã ĐỘC LẬP: phiên sinh `cln_…`, đơn sinh
	// `oln_…`. Event `checkout.completed` phải mang mã của ĐƠN (xem
	// `ReservedLine.LineID`), nên chỗ duy nhất biết được cả hai là đây —
	// ngay sau khi đơn được tạo.
	Lines []PlacedOrderLine

	// Replayed = true nghĩa là đơn đã tồn tại từ lần gọi trước.
	Replayed bool
}

// PlacedOrderLine là một dòng của đơn vừa tạo.
//
// Ghép theo OFFER chứ không theo vị trí trong mảng: thứ tự dòng là chuyện
// nội bộ của module order, còn "một offer chỉ xuất hiện một lần trong giỏ"
// là bất biến có thật — `cart.AddItem` cộng dồn số lượng vào dòng cũ thay
// vì thêm dòng mới.
type PlacedOrderLine struct {
	OfferID ids.ID
	LineID  ids.ID
}

// ---------------------------------------------------------------- Service

// Service là tầng application của module checkout.
type Service struct {
	checkouts   domain.Repository
	carts       CartPort
	products    ProductPort
	inventory   InventoryPort
	commissions CommissionPort
	sellers     SellerPort
	orders      OrderPort
	payments    PaymentPort
	shipping    ShippingPort
	policy      PolicyPort
	promotions  PromotionPort
	clock       Clock
	events      EventPublisher
}

// PromotionPort là những gì checkout CẦN từ promotion.
//
// Kiểm tra mã và TÍNH số tiền giảm nằm ở module promotion — checkout chỉ
// ghi lại kết quả. Tính ở đây nghĩa là quy tắc khuyến mãi tồn tại ở hai
// nơi, và sớm muộn hai nơi ra hai con số khác nhau.
type PromotionPort interface {
	// ValidateCoupon kiểm tra mã và trả số tiền giảm.
	//
	// Đây là đường ĐỌC: KHÔNG ghi nhận lượt dùng. Khách gõ mã rồi bỏ giỏ
	// hàng là chuyện thường, và ghi nhận ngay sẽ làm mã hết lượt vì những
	// người chưa mua gì.
	// AllocateDiscount chia số tiền giảm xuống từng dòng hàng THEO TỶ LỆ.
	//
	// Kết quả PHẢI được đóng băng vào đơn hàng: khi khách trả lại một món,
	// số tiền hoàn là giá dòng TRỪ phần giảm đã phân bổ cho nó. Không lưu
	// lại thì nền tảng hoàn nhiều hơn đã thu — và module returns hiện phải
	// TỪ CHỐI hoàn tự động những đơn như vậy.
	//
	// Tổng các phần luôn bằng ĐÚNG số tiền giảm; phần dư của phép chia
	// được rải chứ không biến mất.
	AllocateDiscount(
		ctx context.Context, discount money.Money, placedLines []AllocationLine) (map[ids.ID]money.Money, error)

	// ValidateCoupon kiểm tra mã, trả số tiền giảm VÀ bên phải chịu.
	//
	// `sellerID` là gian hàng của phiên khi phiên CHỈ có một nguồn hàng;
	// rỗng khi có nhiều. Mã riêng của một gian hàng, và mã do gian hàng
	// tự chịu chi phí, đều cần biết con số này — thiếu nó thì module
	// promotion không chia được chi phí và trả lỗi.
	//
	// `benChiu` là kết quả của `AllocateCost` bên promotion, KHÔNG phải
	// một giá trị checkout tự đoán. Trước đây nó bị vứt đi và tầng adapter
	// gán cứng "PLATFORM" — nên chương trình do nhà bán chạy vẫn bị ghi là
	// nền tảng gánh.
	ValidateCoupon(
		ctx context.Context, code, customerID string, sellerID ids.ID,
		orderTotal money.Money,
	) (res PromoResult, err error)
}

// PromoResult là kết quả kiểm tra một mã giảm giá.
//
// Gộp thành struct thay vì bốn giá trị trả về: danh sách đã dài tới mức
// gọi sai thứ tự vẫn biên dịch được, và `benChiu` với `allocations` nói cùng
// một chuyện ở hai mức chi tiết nên chúng phải đi cùng nhau.
type PromoResult struct {
	Discount     money.Money
	FreeShipping bool
	Bearer       string
	Allocations  []domain.DiscountCostAllocation
}

type Deps struct {
	Checkouts   domain.Repository
	Carts       CartPort
	Products    ProductPort
	Inventory   InventoryPort
	Commissions CommissionPort
	Sellers     SellerPort
	Orders      OrderPort
	Clock       Clock

	// Payments có thể nil: khi đó KHÔNG tạo ý định thanh toán, và mọi đơn
	// trả trước sẽ không có gì để webhook đối chiếu vào.
	//
	// Chấp nhận được ở test tầng dưới. Ở production thì không: thiếu nó
	// nghĩa là khách trả tiền qua thẻ mà hệ thống không bao giờ ghi nhận.
	Payments PaymentPort

	// Shipping ước tính phí vận chuyển. Thiếu nó thì `SetShippingMethod`
	// TỪ CHỐI thay vì đoán một con số.
	Shipping ShippingPort

	// Policy cấp thuế suất và ngưỡng miễn phí ship. Thiếu nó thì dùng
	// MẶC ĐỊNH trong `opsconfig` — không phải 0.
	//
	// Rơi về 0 sẽ làm mọi đơn không có thuế và mọi đơn được miễn phí ship,
	// im lặng. Thà dùng con số mặc định đã được cân nhắc.
	Policy PolicyPort

	// Promotions có thể nil: phiên thanh toán vẫn chạy, chỉ là không áp
	// được mã giảm giá. Không chặn cả luồng mua hàng vì một tính năng phụ.
	Promotions PromotionPort

	// Events có thể nil: khi đó phiên vẫn hoạt động nhưng KHÔNG phát event.
	//
	// Chấp nhận được khi chạy test tầng dưới. KHÔNG chấp nhận được ở
	// production: thiếu event nghĩa là tồn kho không chuyển sang Committed.
	Events EventPublisher
}

func NewService(d Deps) *Service {
	clock := d.Clock
	if clock == nil {
		clock = SystemClock
	}
	return &Service{
		checkouts:   d.Checkouts,
		carts:       d.Carts,
		products:    d.Products,
		inventory:   d.Inventory,
		commissions: d.Commissions,
		sellers:     d.Sellers,
		orders:      d.Orders,
		payments:    d.Payments,
		shipping:    d.Shipping,
		policy:      d.Policy,
		promotions:  d.Promotions,
		clock:       clock,
		events:      d.Events,
	}
}

func (s *Service) Now() time.Time { return s.clock.Now() }

// Repo trả kho lưu trữ đang dùng.
//
// Dành cho test dựng nhiều Service chia sẻ cùng một database — mô phỏng
// nhiều tiến trình API cùng chạy, thứ cần thiết để kiểm chứng tranh chấp.
func (s *Service) Repo() domain.Repository { return s.checkouts }

// ---------------------------------------------------------------- Bắt đầu

// StartCheckoutInput là dữ liệu mở một phiên thanh toán.
type StartCheckoutInput struct {
	CartID     ids.ID
	GuestEmail string
	GuestPhone string
	TTL        time.Duration
}

// StartCheckout mở phiên thanh toán từ một giỏ hàng.
//
// BỐN BƯỚC, theo đúng thứ tự ở mục 4 của đặc tả:
//
//  1. Đọc giỏ, lấy các món MUA ĐƯỢC
//  2. GIỮ TỒN KHO cho từng món (TTL 15 phút)
//  3. ĐÓNG BĂNG giá vào từng dòng
//  4. Tạo phiên
//
// THỨ TỰ NÀY KHÔNG ĐẢO ĐƯỢC. Đóng băng giá trước khi giữ hàng nghĩa là có
// lúc khách thấy giá đã chốt cho món không mua được.
//
// XỬ LÝ THẤT BẠI GIỮA CHỪNG là phần quan trọng nhất của hàm này: giữ được
// hàng cho ba món rồi món thứ tư hết hàng thì BA reservation kia phải được
// nhả. Không nhả thì hàng bị khóa 15 phút cho một phiên chưa từng tồn tại,
// và với hàng khan hiếm thì đó là ba lần mất đơn.
func (s *Service) StartCheckout(
	ctx context.Context, in StartCheckoutInput,
) (*domain.Checkout, error) {
	// Đã có phiên đang chạy cho giỏ này thì trả lại phiên đó.
	//
	// Khách bấm "Thanh toán", quay lại giỏ, bấm lần nữa — mở phiên thứ hai
	// sẽ giữ hàng LẦN THỨ HAI cho cùng một giỏ, tức là khóa gấp đôi số
	// hàng thật cần.
	existing, err := s.checkouts.FindActiveByCart(ctx, in.CartID)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if err == nil && !existing.IsExpired(s.clock.Now()) {
		removed, err := s.firstTakenDownLine(ctx, existing)
		if err != nil {
			return nil, err
		}
		if removed == nil {
			return existing, nil
		}
		// Phiên cũ không bao giờ hoàn tất được nữa. Hủy và mở phiên mới từ giỏ,
		// nếu không khách mắc kẹt với nó tới khi hết hạn, mất luôn các món khác.
		if err := s.Cancel(ctx, existing.ID()); err != nil {
			return nil, err
		}
	}

	snap, err := s.carts.LoadPurchasable(ctx, in.CartID)
	if err != nil {
		return nil, err
	}
	if len(snap.Items) == 0 {
		return nil, ErrEmptyCart
	}

	now := s.clock.Now()
	ttl := in.TTL
	if ttl <= 0 {
		ttl = domain.DefaultTTL
	}

	// Mã phiên sinh TRƯỚC khi giữ hàng: reservation cần biết nó thuộc về
	// phiên nào, và inventory dùng mã đó để dọn khi phiên chết.
	checkoutID, err := ids.New(ids.PrefixCheckout)
	if err != nil {
		return nil, err
	}

	lines, reservations, err := s.reserveAll(ctx, checkoutID, snap, ttl, now)
	if err != nil {
		// Đếm ở đây chứ không ở tầng HTTP: tầng HTTP chỉ thấy "500" hoặc
		// "409", còn chỗ này biết bước nào hỏng và vì sao. Một hệ thống có
		// thể trả 200 cho mọi request trong khi không ai đặt được đơn.
		metrics.RecordFailure(metrics.StageReservation, failureReason(err))

		// Nhả MỌI thứ đã giữ được. Đây là nhánh dễ bỏ quên nhất của cả
		// module, và bỏ quên nó nghĩa là mỗi lần một món hết hàng thì các
		// món khác trong giỏ bị khóa vô ích 15 phút.
		s.releaseAll(ctx, reservations)
		return nil, err
	}

	c, err := domain.NewCheckout(domain.NewCheckoutParams{
		ID:         checkoutID,
		CartID:     snap.CartID,
		CustomerID: snap.CustomerID,
		GuestEmail: in.GuestEmail,
		GuestPhone: in.GuestPhone,
		Currency:   snap.Currency,
		Lines:      lines,
		TTL:        ttl,
		Now:        now,
	})
	if err != nil {
		s.releaseAll(ctx, reservations)
		return nil, err
	}
	// SaveWithEvents chứ không Save: event mở phiên phải ghi CÙNG giao
	// dịch với phiên. Ghi rời thì phiên tồn tại mà event không, và phễu
	// chuyển đổi báo tỷ lệ CAO hơn sự thật — sai theo hướng dễ chịu, tức
	// là hướng không ai đi tìm.
	if err := s.checkouts.SaveWithEvents(ctx, c, func(txCtx context.Context) error {
		if s.events == nil {
			return nil
		}
		return s.events.PublishCheckoutStarted(txCtx, CheckoutStarted{
			CheckoutID: c.ID(),
			CartID:     c.CartID(),
			CustomerID: c.CustomerID(),
			LineCount:  len(c.Lines()),
			Subtotal:   c.Subtotal(),
		})
	}); err != nil {
		s.releaseAll(ctx, reservations)
		return nil, err
	}
	return c, nil
}

// reserveAll giữ hàng cho mọi món và đóng băng giá vào từng dòng.
//
// Trả về cả danh sách reservation đã tạo, KỂ CẢ khi lỗi: bên gọi cần chúng
// để nhả. Trả nil khi lỗi sẽ làm mất dấu những gì đã khóa.
func (s *Service) reserveAll(
	ctx context.Context, checkoutID ids.ID, snap CartSnapshot,
	ttl time.Duration, now time.Time,
) ([]*domain.Line, []ids.ID, error) {
	skuIDs := make([]ids.ID, 0, len(snap.Items))
	for _, it := range snap.Items {
		skuIDs = append(skuIDs, it.SKUID)
	}

	// MỘT lượt gọi cho cả giỏ, không phải một lượt mỗi món.
	stock, err := s.inventory.FindItemsForSKUs(ctx, skuIDs)
	if err != nil {
		return nil, nil, err
	}

	var (
		lines        []*domain.Line
		reservations []ids.ID
	)

	// Chủ sở hữu tồn kho của từng seller, tra một lần cho mỗi seller chứ
	// không phải mỗi món: giỏ 10 món của cùng một nhà bán chỉ cần 1 lượt.
	owners := make(map[ids.ID]ids.ID, 4)

	for _, it := range snap.Items {
		owner, ok := owners[it.SellerID]
		if !ok {
			resolved, err := s.sellers.InventoryOwnerID(ctx, it.SellerID)
			if err != nil {
				return nil, reservations, err
			}
			owners[it.SellerID] = resolved
			owner = resolved
		}

		itemID, ok := pickStockItem(stock[it.SKUID], it.Quantity, owner)
		if !ok {
			return nil, reservations, fmt.Errorf("%w: %s (cần %d)",
				ErrOutOfStock, it.ProductName, it.Quantity)
		}

		reservationID, err := s.inventory.Reserve(ctx, itemID, checkoutID, it.Quantity, ttl)
		if err != nil {
			// Gói CẢ HAI lỗi: khách vẫn thấy "không mua được món này"
			// (ErrOutOfStock giữ nguyên nên tầng HTTP không đổi), nhưng
			// nguyên nhân thật sống sót để chỉ số phân loại đúng.
			//
			// Dùng %v cho lỗi gốc như bản trước là làm mất nguyên nhân:
			// errors.Is không xuyên qua %v được.
			return nil, reservations, fmt.Errorf("%w: %s: %w",
				ErrOutOfStock, it.ProductName, err)
		}
		reservations = append(reservations, reservationID)

		rate, err := s.commissionRate(ctx, it.SellerID)
		if err != nil {
			return nil, reservations, err
		}

		line, err := domain.NewLine(domain.NewLineParams{
			CartItemID:         it.CartItemID,
			OfferID:            it.OfferID,
			SKUID:              it.SKUID,
			SellerID:           it.SellerID,
			SellerName:         it.SellerName,
			HandlingTimeHours:  it.HandlingTimeHours,
			ProductName:        it.ProductName,
			VariantDescription: it.VariantDescription,
			// ĐÓNG BĂNG: từ đây tới lúc tạo đơn, con số này không đổi dù
			// seller có sửa giá.
			UnitPrice:      it.UnitPrice,
			Quantity:       it.Quantity,
			CommissionRate: rate,

			// Chở nguồn quy công từ giỏ. Phiên thanh toán không dùng nó;
			// `order_line.attributed_creator_id` mới là nơi nó tới.
			SourceContentID: it.SourceContentID,
			SourceCreatorID: it.SourceCreatorID,

			ReservationID:   reservationID,
			InventoryItemID: itemID,
			Now:             now,
		})
		if err != nil {
			return nil, reservations, err
		}
		lines = append(lines, line)
	}

	return lines, reservations, nil
}

// pickStockItem chọn kho để lấy hàng.
//
// # Chủ sở hữu là điều kiện LOẠI TRỪ, không phải thứ tự ưu tiên
//
// Khách mua offer của một nhà bán cụ thể, nên hàng phải lấy từ số hàng
// CỦA CHÍNH nhà bán đó. Bản ghi tồn kho của chủ khác không phải "lựa chọn
// kém hơn" — nó không phải lựa chọn.
//
// Đây từng là lỗi thật (P3-18, sửa 19/08): hàm này lấy bản ghi đầu tiên
// còn đủ hàng bất kể của ai, nên mua qua offer của nhà bán A lại trừ kho
// của nhà bán B. Chợ tồn tại để NHIỀU nhà bán chào cùng một SKU, nên đó
// là trường hợp thường chứ không phải trường hợp biên. Không bên nào thấy
// lỗi: A giao hàng từ số tồn hệ thống tưởng còn nguyên, B hụt hàng vì
// những đơn chưa bao giờ nhận.
//
// KHÔNG có đường lùi về kho của chủ khác khi hết hàng. "Mượn tạm" là đúng
// cái lỗi vừa sửa, chỉ khác là có chủ đích.
//
// # Trong số hàng của đúng chủ: kho ĐẦU TIÊN còn đủ
//
// Đơn giản và đủ cho MVP. Chọn kho gần khách nhất sẽ giảm phí ship và
// thời gian giao, nhưng cần biết địa chỉ — thứ khách chưa nhập tại thời
// điểm này. Đổi sang tiêu chí đó là việc của giai đoạn sau, và nó chỉ
// ảnh hưởng hàm này.
func pickStockItem(items []StockItem, need int, owner ids.ID) (ids.ID, bool) {
	for _, it := range items {
		if it.OwnerID != owner {
			continue
		}
		if it.Available >= need {
			return it.ItemID, true
		}
	}
	return "", false
}

// releaseAll nhả mọi reservation, bỏ qua lỗi từng cái.
//
// Bỏ qua lỗi CÓ CHỦ Ý: hàm này chạy trên đường xử lý lỗi, và dừng lại ở
// cái đầu tiên thất bại sẽ để những cái sau bị khóa luôn. Reservation nào
// không nhả được vẫn còn TTL — tiến trình nền của inventory sẽ dọn.
func (s *Service) releaseAll(ctx context.Context, reservations []ids.ID) {
	for _, id := range reservations {
		_ = s.inventory.Release(ctx, id)
	}
}

func (s *Service) commissionRate(
	ctx context.Context, sellerID ids.ID,
) (types.BasisPoints, error) {
	if s.commissions == nil || sellerID.IsZero() {
		return types.BasisPoints{}, nil
	}
	return s.commissions.RateForSeller(ctx, sellerID)
}

// ---------------------------------------------------------------- Sửa phiên

// ActiveCartID trả giỏ đang dùng của người mua.
//
// Tầng HTTP gọi hàm này thay vì nhận `cart_id` từ client.
func (s *Service) ActiveCartID(
	ctx context.Context, customerID, sessionID string,
) (ids.ID, error) {
	return s.carts.ActiveCartID(ctx, customerID, sessionID)
}

func (s *Service) GetCheckout(ctx context.Context, id ids.ID) (*domain.Checkout, error) {
	c, err := s.checkouts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	s.attachShippingGroups(ctx, c)
	return c, nil
}

// attachShippingGroups dựng bảng kê phí và ngày giao theo TỪNG nhà bán.
//
// # Vì sao gắn ở đây chứ không lưu vào database
//
// Bảng kê là trạng thái DẪN XUẤT: phí đã nằm trên phiên, dòng hàng đã nằm
// trên phiên, biểu phí đọc từ cấu hình vận hành trong bộ nhớ nên phép ước
// tính không chạm database. Lưu thêm một bản chỉ tạo ra thứ thứ hai phải
// giữ cho khớp với thứ nhất.
//
// # Hỏng thì BỎ QUA, không chặn
//
// Thiếu bảng kê làm trang thanh toán mất một khối hiển thị; chặn lại làm
// khách không thanh toán được. Hai hậu quả không cùng hạng.
func (s *Service) attachShippingGroups(ctx context.Context, c *domain.Checkout) {
	if c == nil || s.shipping == nil || c.ShippingMethod() == "" {
		return
	}

	sellers := make([]string, 0, len(c.SellerIDs()))
	for _, sid := range c.SellerIDs() {
		sellers = append(sellers, sid.String())
	}
	if len(sellers) == 0 {
		return
	}

	estimate, err := s.shipping.EstimateShipping(
		ctx, c.ShippingMethod(), sellers, string(c.Currency()))
	if err != nil {
		return
	}

	perSource := make([]domain.SourceFee, 0, len(estimate.PerSource))
	for _, n := range estimate.PerSource {
		amount, err := money.New(n.Amount, c.Currency())
		if err != nil {
			return
		}
		perSource = append(perSource, domain.SourceFee{
			SellerID: ids.ID(n.SellerID), Fee: amount, Days: n.Days,
		})
	}

	// Dùng CÙNG đường giải nghĩa chính sách với phép tính phí, để giờ
	// chuẩn bị mặc định không có hai nguồn.
	cs, err := s.moneyPolicy(c.Currency())
	if err != nil {
		return
	}
	c.SetShippingGroups(perSource, cs.DefaultHandlingHours, s.clock.Now())
}

// SetShippingAddress đặt địa chỉ giao hàng.
func (s *Service) SetShippingAddress(
	ctx context.Context, id ids.ID, addr domain.Address,
) (*domain.Checkout, error) {
	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		return c.SetShippingAddress(addr, now)
	})
}

// SetShipping đặt phương thức và phí vận chuyển.
func (s *Service) SetShipping(
	ctx context.Context, id ids.ID, method string, fee money.Money,
) (*domain.Checkout, error) {
	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		return c.SetShipping(method, fee, now)
	})
}

// ShippingMethod là phương thức vận chuyển khách chọn được.
type ShippingMethod string

const (
	ShippingStandard ShippingMethod = "STANDARD"
	ShippingExpress  ShippingMethod = "EXPRESS"
)

// ErrUnknownShippingMethod khi phương thức không nằm trong danh sách.
var ErrUnknownShippingMethod = errors.New("checkout: phương thức vận chuyển không hợp lệ")

// ErrShippingEstimateNotWired: bản dựng này chưa nối cổng ước tính phí vận chuyển.
//
// Báo lỗi rõ thay vì rơi về một con số mặc định: đoán phí vận chuyển là
// đoán tiền khách phải trả.
var ErrShippingEstimateNotWired = errors.New("checkout: chưa nối ước tính phí vận chuyển")

// SetShippingMethod chọn phương thức vận chuyển và ÁP phí tương ứng.
//
// # Phí đến từ fulfillment, KHÔNG từ client và KHÔNG từ bảng cứng ở đây
//
// Nhận phí từ request nghĩa là khách tự đặt phí ship 0đ cho mình — cùng
// loại lỗ hổng với việc nhận giá sản phẩm từ client (xem
// cart.AddItemRequest). Điều đó không đổi.
//
// Cái ĐÃ đổi (P3-8, 06/09): trước đây phí là một map hằng số ngay trong
// file này, thu MỘT lần cho cả đơn bất kể hàng đến từ mấy nguồn. Nay nó
// đến từ `fulfillment.EstimateShipping` theo đúng
// docs/04-modules/checkout.md mục 7, và tính THEO TỪNG NGUỒN.
//
// Hệ quả nhìn thấy được: đơn trộn hàng của ba nhà bán nay thu ba lần phí,
// vì nó đi thành ba kiện. Bảng cũ để nền tảng bù phần chênh trên mọi đơn
// nhiều nguồn — tức là bù nhiều nhất đúng ở loại đơn mà cái chợ tồn tại
// để tạo ra.
func (s *Service) SetShippingMethod(
	ctx context.Context, id ids.ID, method ShippingMethod,
) (*domain.Checkout, error) {
	// Kiểm phương thức TRƯỚC, ở đây, dù fulfillment cũng kiểm.
	//
	// KHÔNG phải chép đôi quy tắc: hai bên kiểm hai thứ khác nhau.
	// `ShippingMethod` là enum của CHECKOUT — tập giá trị mà API này nhận
	// từ khách — nên chuỗi lạ phải thành 400 ngay tại cửa, trước cả một
	// lượt gọi liên module. Fulfillment kiểm tập giá trị nó có BIỂU PHÍ,
	// một câu hỏi khác.
	//
	// Bỏ chốt này thì chuỗi lạ đi xuống tận fulfillment rồi quay lên
	// thành 500 — đúng lỗi bài `TestTheShippingMethodMustBeValid` bắt được.
	switch method {
	case ShippingStandard, ShippingExpress:
	default:
		return nil, ErrUnknownShippingMethod
	}

	if s.shipping == nil {
		// KHÔNG rơi về một con số mặc định: đoán phí vận chuyển là đoán
		// tiền khách phải trả. Thà hỏng ồn ào còn hơn thu sai im lặng.
		return nil, ErrShippingEstimateNotWired
	}

	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		if len(c.SellerIDs()) == 0 {
			return ErrEmptyCart
		}

		// Ghi phương thức TRƯỚC, rồi để `applyMoney` tính cả phí lẫn
		// thuế: nó đọc phương thức từ chính phiên, nên hai đường (chọn
		// cách giao, đổi mã giảm giá) đi qua đúng một phép tính.
		if err := c.SetShipping(string(method), money.Money{}, now); err != nil {
			return err
		}
		return s.applyMoney(ctx, c, now)
	})
}

// ApplyDiscount áp một khoản giảm giá.
func (s *Service) ApplyDiscount(
	ctx context.Context, id ids.ID, code string, amount money.Money,
) (*domain.Checkout, error) {
	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		// Giảm giá đặt tay (không qua mã) thì nền tảng chịu: không có
		// chương trình nào để tra bên chịu, và đoán sang nhà bán là lấy
		// tiền của người ngoài công ty.
		return c.ApplyDiscount(code, amount, domain.BearerPlatform, nil, false, now)
	})
}

// ApplyCouponCode kiểm tra mã rồi áp số tiền giảm vào phiên.
//
// Số tiền giảm do module promotion TÍNH, không do bên gọi truyền vào —
// khác với ApplyDiscount ở dưới, vốn là đường nội bộ cho những nơi đã có
// sẵn con số đã tính.
//
// Trả ErrPromotionUnavailable khi chưa nối module promotion: thà báo rõ
// còn hơn im lặng áp giảm giá 0đ và để khách tưởng mã không hợp lệ.
func (s *Service) ApplyCouponCode(
	ctx context.Context, id ids.ID, code, customerID string,
) (*domain.Checkout, error) {
	if s.promotions == nil {
		return nil, ErrPromotionUnavailable
	}

	c, err := s.checkouts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Tính trên tổng tiền HÀNG HÓA, không gồm phí ship: mã giảm giá hàng
	// và mã miễn phí ship là hai thứ khác nhau (xem DiscountResult).
	// Gian hàng của phiên — CHỈ khi phiên có đúng một nguồn hàng.
	//
	// Giỏ trộn nhiều gian hàng thì không có "gian hàng của đơn": một mã do
	// nhà bán A tự chịu mà áp lên cả hàng của B nghĩa là A trả tiền giảm
	// giá cho hàng của người khác. Để rỗng và module promotion tự từ chối
	// những mã cần biết gian hàng.
	var sellerID ids.ID
	if ds := c.SellerIDs(); len(ds) == 1 {
		sellerID = ds[0]
	}

	res, err := s.promotions.ValidateCoupon(
		ctx, code, customerID, sellerID, c.Subtotal())
	if err != nil {
		return nil, err
	}
	discount := res.Discount

	// Bảng phân bổ phải cộng ĐÚNG số tiền giảm.
	//
	// Chặn tại đây chứ không để đi tiếp: lệch một đồng là một khoản KHÔNG
	// AI CHỊU, nó xuất hiện ở mọi đơn dùng mã và chỉ lộ ra ở kỳ đối soát —
	// lúc đó không còn truy được đơn nào sinh ra nó.
	if len(res.Allocations) > 0 {
		total, err := domain.TotalAllocated(res.Allocations, discount.Currency())
		if err != nil {
			return nil, err
		}
		if !total.Equal(discount) {
			return nil, fmt.Errorf(
				"checkout: bảng phân bổ chi phí cộng ra %s, khác số tiền giảm %s",
				total, discount)
		}
	}

	// Áp giảm giá VÀ tính lại phí/thuế trong CÙNG một lần ghi.
	//
	// Giảm giá đổi thì tiền hàng đổi, và tiền hàng quyết định cả ngưỡng
	// miễn phí ship lẫn số thuế. Ghi giảm giá rồi mới tính lại ở lần ghi
	// thứ hai để lại một khoảng thời gian mà ba con số không khớp nhau —
	// và nếu lần ghi thứ hai hỏng, khoảng đó là vĩnh viễn.
	//
	// `res.FreeShipping` là miễn phí do MÃ cấp, khác với miễn phí do đạt
	// ngưỡng. Cùng kết quả, hai lý do; hóa đơn cần phân biệt được.
	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		if err := c.ApplyDiscount(
			code, discount, domain.DiscountBearer(res.Bearer),
			res.Allocations, res.FreeShipping, now); err != nil {
			return err
		}
		return s.applyMoney(ctx, c, now)
	})
}

// CouponRejectedError là mã KHÔNG dùng được cho phiên này.
//
// Kiểu riêng chứ không để lỗi của promotion trôi lên: đây là câu trả lời bình
// thường cho một mã gõ sai hay hết hạn, và khách phải đọc được vì sao. Trước
// P3-104 mọi trường hợp đều thành 500 "Đã có lỗi xảy ra".
type CouponRejectedError struct {
	// Message hiện thẳng cho khách.
	Message string
	Cause   error
}

func (e *CouponRejectedError) Error() string {
	return "checkout: mã giảm giá bị từ chối: " + e.Cause.Error()
}

func (e *CouponRejectedError) Unwrap() error { return e.Cause }

// ErrPromotionUnavailable khi chưa nối module promotion.
var ErrPromotionUnavailable = errors.New("checkout: chưa nối module khuyến mãi")

// RemoveDiscount gỡ mã giảm giá.
func (s *Service) RemoveDiscount(ctx context.Context, id ids.ID) (*domain.Checkout, error) {
	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		if err := c.RemoveDiscount(now); err != nil {
			return err
		}
		// Gỡ mã làm tiền hàng TĂNG lại — đơn có thể vừa vượt qua ngưỡng
		// miễn phí ship, và thuế chắc chắn đổi. Không tính lại là để lại
		// số thuế của một đơn không còn tồn tại.
		return s.applyMoney(ctx, c, now)
	})
}

// MarkPendingPayment chuyển phiên sang chờ thanh toán.
func (s *Service) MarkPendingPayment(ctx context.Context, id ids.ID) (*domain.Checkout, error) {
	return s.mutate(ctx, id, func(c *domain.Checkout, now time.Time) error {
		return c.MarkPendingPayment(now)
	})
}

// Extend gia hạn phiên VÀ gia hạn mọi reservation của nó.
//
// Hai việc phải đi cùng nhau: phiên sống lâu hơn reservation thì tới lúc
// đặt hàng mới phát hiện hàng đã bị nhả và bán cho người khác — đúng lúc
// khách vừa chuyển khoản xong.
func (s *Service) Extend(ctx context.Context, id ids.ID) (*domain.Checkout, error) {
	c, err := s.checkouts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	now := s.clock.Now()
	if err := c.Extend(domain.ExtendDuration, now); err != nil {
		return nil, err
	}

	for _, reservationID := range c.ReservationIDs() {
		if err := s.inventory.Extend(ctx, reservationID, domain.ExtendDuration); err != nil {
			return nil, fmt.Errorf("checkout: gia hạn giữ hàng: %w", err)
		}
	}

	if err := s.checkouts.Save(ctx, c); err != nil {
		return nil, err
	}
	// Gia hạn cũng trả phiên ra ngoài, nên cũng phải kèm bảng kê.
	s.attachShippingGroups(ctx, c)
	return c, nil
}

// Cancel hủy phiên và NHẢ HÀNG.
func (s *Service) Cancel(ctx context.Context, id ids.ID) error {
	c, err := s.checkouts.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if err := c.Cancel(s.clock.Now()); err != nil {
		return err
	}

	// Nhả hàng TRƯỚC khi ghi: nếu ghi thành công mà nhả thất bại, phiên
	// mang trạng thái CANCELLED nhưng hàng vẫn khóa, và không tiến trình
	// nào đi tìm nó nữa vì phiên đã kết thúc.
	s.releaseAll(ctx, c.ReservationIDs())

	return s.checkouts.Save(ctx, c)
}

func (s *Service) mutate(
	ctx context.Context, id ids.ID,
	apply func(*domain.Checkout, time.Time) error,
) (*domain.Checkout, error) {
	c, err := s.checkouts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := apply(c, s.clock.Now()); err != nil {
		return nil, err
	}
	if err := s.checkouts.Save(ctx, c); err != nil {
		return nil, err
	}

	// Bảng kê theo nhóm dựng SAU khi lưu: mọi đường ghi đều đi qua đây,
	// nên không đường nào trả về phiên thiếu nó.
	s.attachShippingGroups(ctx, c)
	return c, nil
}

// ---------------------------------------------------------------- Hoàn tất

// CompleteResult là kết quả hoàn tất phiên thanh toán.
type CompleteResult struct {
	Checkout    *domain.Checkout
	OrderID     ids.ID
	OrderNumber string

	// PaymentMethod là phương thức đã ghi vào đơn. Xem PlacedOrder.
	PaymentMethod string

	// Replayed = true nghĩa là phiên này ĐÃ hoàn tất từ trước.
	Replayed bool
}

// CompleteCheckout tạo đơn hàng từ phiên thanh toán.
//
// QUY TẮC 5: IDEMPOTENT. Khách bấm "Thanh toán" hai lần, hoặc client thử
// lại sau timeout — không được tạo hai đơn.
//
// Hai lớp bảo vệ, vì một lớp không đủ:
//
//  1. Phiên đã COMPLETED  → trả đơn cũ ngay
//  2. order.PlaceOrder    → cũng idempotent theo cùng khóa
//
// Lớp 2 là lớp bắt được trường hợp khó: hai request song song cùng qua
// được lớp 1, rồi ràng buộc UNIQUE ở database của module order chặn cái
// thứ hai.
//
// LƯU Ý về thứ tự (mục 10 của đặc tả): KHÔNG hủy phiên khi thanh toán thất
// bại. Cho khách thử lại phương thức khác trong thời gian TTL còn lại —
// hủy ngay là trải nghiệm tệ và làm mất đơn hàng.
// visitID là mã LƯỢT TRUY CẬP đã bấm nút đặt hàng — xem ADR-0020.
//
// Chuỗi rỗng là hợp lệ: client cũ không gửi, và đường nội bộ (test, công
// cụ) không có trình duyệt nào để hỏi. Máy chủ KHÔNG bịa mã thay.
func (s *Service) CompleteCheckout(
	ctx context.Context, id ids.ID, idempotencyKey, paymentMethod, visitID string,
) (_ *CompleteResult, result error) {
	// Bọc để mọi đường THOÁT SỚM đều được đếm. Rải lời gọi ở từng nhánh
	// `return` là cách chắc chắn để bỏ sót một nhánh, và nhánh bị sót
	// thường là nhánh hiếm — tức là nhánh đáng quan tâm nhất.
	defer func() {
		if result != nil {
			metrics.RecordFailure(metrics.StageCheckout, failureReason(result))
		}
	}()
	if idempotencyKey == "" {
		return nil, domain.ErrMissingIdemKey
	}

	c, err := s.checkouts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Lớp 1: phiên đã hoàn tất rồi.
	//
	// ĐỌC LẠI ĐƠN chứ không trả về mỗi mã. Nhánh này không đi qua
	// `PlaceOrder` nên nó không tự biết mã hiển thị hay phương thức thanh
	// toán, và bản trước để cả hai RỖNG.
	//
	// Đó không phải chi tiết nhỏ: `order_number` là mã khách đọc qua điện
	// thoại và dùng để tra đơn vãng lai. Nhánh này chạy đúng vào lúc client
	// thử lại sau sự cố mạng — tức là khách gặp mạng chập chờn thì mất mã
	// đơn của mình, trong khi đơn đã tạo thành công.
	if c.Status() == domain.StatusCompleted {
		res := &CompleteResult{
			Checkout: c,
			OrderID:  c.OrderID(),
			Replayed: true,
		}
		// Đọc hỏng thì TRẢ LỖI, không trả về bản thiếu trường.
		//
		// Phiên nói nó đã tạo đơn mà đơn đó đọc không ra là một mâu thuẫn
		// dữ liệu thật sự, và nuốt nó đi sẽ dựng lại đúng lỗi vừa sửa: một
		// phản hồi 201 nói "thành công" kèm mã đơn rỗng. Lỗi ở đây được
		// `metrics.RecordFailure` ở đầu hàm đếm, nên nó không im lặng.
		//
		// Thử lại an toàn: nhánh này idempotent, lần gọi sau vào đúng đây.
		ord, err := s.orders.GetOrder(ctx, c.OrderID())
		if err != nil {
			return nil, fmt.Errorf("đọc lại đơn đã tạo: %w", err)
		}
		res.OrderNumber = ord.OrderNumber
		res.PaymentMethod = ord.PaymentMethod
		return res, nil
	}

	now := s.clock.Now()

	// Hết hạn thì KHÔNG cho tạo đơn: hàng có thể đã bị nhả và bán cho
	// người khác. Kiểm tra theo ĐỒNG HỒ chứ không chỉ theo trạng thái —
	// tiến trình nền chạy theo chu kỳ nên luôn có khoảng trống.
	if c.IsExpired(now) {
		return nil, domain.ErrExpired
	}
	if c.Status().IsFinal() {
		return nil, domain.ErrInvalidStatus
	}
	if c.ShippingAddress().IsEmpty() {
		return nil, domain.ErrNoAddress
	}

	// Hàng bị nền tảng gỡ sau lúc mở phiên. Hỏi ở đây chứ không chỉ lúc mở: phiên
	// sống nhiều phút, và đó là đủ để bán thêm hàng vừa bị gỡ vì hàng giả.
	removed, err := s.firstTakenDownLine(ctx, c)
	if err != nil {
		return nil, err
	}
	if removed != nil {
		return nil, fmt.Errorf("%w: %s", ErrProductTakenDown, removed.ProductName())
	}

	// GIÀNH QUYỀN trước khi làm bất cứ việc gì không hoàn tác được.
	//
	// Mọi kiểm tra ở trên chạy trên bản phiên ĐÃ ĐỌC TRƯỚC ĐÓ. Job dọn hạn
	// chen vào giữa sẽ nhả toàn bộ hàng, và những kiểm tra ấy vẫn nói
	// "còn hiệu lực" vì chúng nhìn vào bộ nhớ (PH-32).
	//
	// Câu lệnh nguyên tử này là chỗ DUY NHẤT trạng thái thật được hỏi tới.
	// Thua thì dừng ở đây — chưa có đơn hàng nào được tạo.
	if err := s.checkouts.ClaimForCompletion(ctx, id, now, completionGrace); err != nil {
		return nil, err
	}

	// PHÂN BỔ giảm giá xuống từng dòng, ĐÓNG BĂNG vào đơn.
	//
	// Không làm bước này thì đơn chỉ có tổng giảm ở cấp đơn, và lúc khách
	// trả một món không ai tính được họ đã thực trả bao nhiêu cho món đó.
	// Hoàn theo giá niêm yết khi ấy là trả nhiều hơn đã thu.
	discountPerLine, err := s.allocateDiscount(ctx, c)
	if err != nil {
		return nil, err
	}

	lines := make([]PlaceOrderLine, 0, len(c.Lines()))
	for _, l := range c.Lines() {
		// Quy tắc 1: không giữ được hàng thì không vào đơn.
		if !l.HasStock() {
			return nil, fmt.Errorf("%w: %s", ErrOutOfStock, l.ProductName())
		}
		lines = append(lines, PlaceOrderLine{
			OfferID:  l.OfferID(),
			SKUID:    l.SKUID(),
			SellerID: l.SellerID(),

			// Truyền THẲNG con số đã đóng băng. Tính lại ở đây sẽ phá vỡ
			// toàn bộ ý nghĩa của việc đóng băng ở bước StartCheckout.
			ProductName:        l.ProductName(),
			VariantDescription: l.VariantDescription(),
			UnitPrice:          l.UnitPrice(),
			Quantity:           l.Quantity(),
			CommissionRate:     l.CommissionRate(),

			AttributedCreatorID: l.SourceCreatorID(),
			AttributedContentID: l.SourceContentID(),

			Discount:       discountPerLine[l.ID()],
			DiscountBearer: string(c.DiscountBearer()),
		})
	}

	// Lớp 2: order.PlaceOrder idempotent theo cùng khóa.
	placed, err := s.orders.PlaceOrder(ctx, PlaceOrderInput{
		CustomerID:       c.CustomerID(),
		GuestEmail:       c.GuestEmail(),
		GuestPhone:       c.GuestPhone(),
		ShippingAddress:  c.ShippingAddress(),
		Currency:         c.Currency(),
		ShippingFee:      c.ShippingFee(),
		DiscountAmount:   c.DiscountAmount(),
		TaxAmount:        c.TaxAmount(),
		Lines:            lines,
		IdempotencyKey:   idempotencyKey,
		SourceCheckoutID: c.ID(),
		PaymentMethod:    paymentMethod,
	})
	if err != nil {
		// Tạo đơn thất bại: KHÔNG hủy phiên, KHÔNG nhả hàng. Khách thử
		// lại được trong thời gian TTL còn lại.
		return nil, err
	}

	// GHI MÃ ĐƠN LÊN PHIÊN NGAY, trước khi làm bất cứ việc gì khác.
	//
	// Từ dòng trên, đơn hàng ĐÃ TỒN TẠI trong database. Nhưng phiên vẫn
	// mang trạng thái `STARTED`, tức vẫn nằm trong tầm quét của job dọn
	// hạn — và ân hạn 30 giây mà `ClaimForCompletion` cấp sẽ hết.
	//
	// Nếu tiến trình chết ở đây, hoặc `SaveWithEvents` bên dưới hỏng, và
	// khách không thử lại: job dọn nhặt phiên này lên và NHẢ TOÀN BỘ hàng
	// của một đơn có thật. Hàng đó bán tiếp cho người khác, còn đơn cũ
	// thành đơn không có hàng — chính thứ mà chú thích ở
	// `inventory.CommitOnCheckoutCompleted` gọi là "không thể để làm sau".
	//
	// Dựng lại được một cách xác định: xem TestPH8_* ở internal/app.
	//
	// Lỗi ở đây thì DỪNG: chưa ghi được dấu thì đi tiếp nghĩa là bước vào
	// đúng khoảng trống vừa mô tả. Khách thử lại được — `PlaceOrder`
	// idempotent theo cùng khóa nên không sinh đơn thứ hai.
	if err := s.checkouts.MarkOrderPlaced(ctx, c.ID(), placed.OrderID); err != nil {
		return nil, err
	}

	// Ý ĐỊNH THANH TOÁN — số tiền hệ thống chờ thu (ADR-0017).
	//
	// Tạo ĐỒNG BỘ ở đây chứ không qua event: webhook của cổng thanh toán
	// có thể tới trước khi worker vét outbox, và khi ấy nó không tìm thấy
	// intent nào để đối chiếu — tiền về mà hệ thống trả 404.
	//
	// Lỗi thì DỪNG, cùng lý do với dòng trên: một đơn trả trước KHÔNG có
	// intent thì không bao giờ thu được tiền, và không có gì đi dọn nó.
	// Khách thử lại được — cả `PlaceOrder` lẫn `NewIntent` đều idempotent
	// theo đơn nên không sinh bản ghi thứ hai.
	if s.payments != nil {
		err := s.payments.NewIntent(ctx, placed.OrderID, c.Total(), paymentMethod)
		// COD (và đơn qua `placeOrder`, không có phương thức) KHÔNG có
		// intent — đó là câu trả lời đúng, không phải hỏng. Xem ADR-0017.
		if err != nil && !s.payments.IsIntentNotNeeded(err) {
			return nil, fmt.Errorf("tạo ý định thanh toán: %w", err)
		}
	}

	if err := c.Complete(placed.OrderID, idempotencyKey, now); err != nil {
		return nil, err
	}

	// Ghi trạng thái phiên VÀ phát event trong CÙNG một giao dịch.
	//
	// Đây là chỗ Transactional Outbox phát huy tác dụng: nếu phiên chuyển
	// COMPLETED mà event không được ghi, tồn kho sẽ mãi nằm ở Reserved cho
	// một đơn đã bán xong — và không tiến trình nào đi tìm nó, vì phiên đã
	// kết thúc nên job dọn không quét tới.
	if err := s.checkouts.SaveWithEvents(ctx, c, func(txCtx context.Context) error {
		if s.events == nil {
			return nil
		}
		ev, err := s.completedEvent(c, placed, paymentMethod, visitID)
		if err != nil {
			return err
		}
		return s.events.PublishCheckoutCompleted(txCtx, ev)
	}); err != nil {
		return nil, err
	}

	// Đánh dấu giỏ đã chuyển đổi. Lỗi ở đây KHÔNG làm hỏng đơn: đơn đã
	// tạo xong và khách đã trả tiền. Giỏ còn ACTIVE chỉ gây phiền là khách
	// thấy hàng cũ trong giỏ — khó chịu, nhưng không mất tiền của ai.
	if err := s.carts.MarkConverted(ctx, c.CartID()); err != nil {
		_ = err
	}

	return &CompleteResult{
		Checkout:      c,
		OrderID:       placed.OrderID,
		OrderNumber:   placed.OrderNumber,
		PaymentMethod: placed.PaymentMethod,
		Replayed:      placed.Replayed,
	}, nil
}

// firstTakenDownLine trả dòng đầu tiên thuộc sản phẩm bị gỡ, nil nếu không có.
func (s *Service) firstTakenDownLine(
	ctx context.Context, c *domain.Checkout,
) (*domain.Line, error) {
	if s.products == nil {
		return nil, nil
	}
	skuIDs := make([]ids.ID, 0, len(c.Lines()))
	for _, l := range c.Lines() {
		skuIDs = append(skuIDs, l.SKUID())
	}
	takenDown, err := s.products.TakenDownSKUs(ctx, skuIDs)
	if err != nil {
		return nil, fmt.Errorf("tra sản phẩm bị gỡ: %w", err)
	}
	for _, l := range c.Lines() {
		if takenDown[l.SKUID()] {
			return l, nil
		}
	}
	return nil, nil
}

// allocateDiscount chia số tiền giảm của phiên xuống từng dòng hàng.
//
// Trả bản đồ RỖNG khi phiên không có giảm giá — đường đi phổ biến nhất,
// và nó không được trả lỗi chỉ vì module promotion chưa nối.
func (s *Service) allocateDiscount(
	ctx context.Context, c *domain.Checkout,
) (map[ids.ID]money.Money, error) {
	discount := c.DiscountAmount()
	if !discount.IsPositive() {
		return nil, nil
	}
	if s.promotions == nil {
		// Có giảm giá mà không phân bổ được là tình huống KHÔNG được đi
		// tiếp: đơn tạo ra sẽ không trả hàng tự động được.
		return nil, ErrPromotionUnavailable
	}

	placedLines := make([]AllocationLine, 0, len(c.Lines()))
	for _, l := range c.Lines() {
		placedLines = append(placedLines, AllocationLine{LineID: l.ID(), Total: l.LineTotal()})
	}
	return s.promotions.AllocateDiscount(ctx, discount, placedLines)
}

// completedEvent dựng dữ liệu event từ phiên đã hoàn tất.
func (s *Service) completedEvent(
	c *domain.Checkout, placed PlacedOrder, paymentMethod, visitID string,
) (CheckoutCompleted, error) {
	// Mã dòng của ĐƠN, tra theo offer.
	//
	// Trước bản sửa này chỗ đây gán thẳng `l.ID()` — mã dòng của PHIÊN —
	// vào một trường mà chú thích của `ReservedLine.LineID` nói rõ là
	// "dòng hàng trong ĐƠN HÀNG, không phải trong phiên". Hệ quả: mọi
	// `fulfillment_order_line.order_line_id` trong hệ thống đều mang
	// `cln_…`, nên phép ghép mà trường ấy tồn tại để phục vụ — trang đơn
	// hàng nối kiện với dòng hàng — KHÔNG khớp một dòng nào.
	orderLineByOffer := make(map[ids.ID]ids.ID, len(placed.Lines))
	for _, l := range placed.Lines {
		orderLineByOffer[l.OfferID] = l.LineID
	}

	lines := c.Lines()
	reservations := make([]ReservedLine, 0, len(lines))
	for _, l := range lines {
		if !l.HasStock() {
			continue
		}

		// Thiếu mã dòng đơn thì DỪNG, đừng phát event với mã sai.
		//
		// Bên nhận không có cách nào biết mã họ nhận thuộc không gian
		// nào; phát bừa nghĩa là ghi sai vào database của họ và im lặng.
		// Giao dịch chưa commit ở đây nên dừng lại là an toàn.
		orderLineID, found := orderLineByOffer[l.OfferID()]
		if !found {
			return CheckoutCompleted{}, fmt.Errorf(
				"checkout: đơn %s không có dòng cho offer %s",
				placed.OrderID, l.OfferID())
		}

		// Hoa hồng tính từ con số ĐÃ ĐÓNG BĂNG trong phiên — cùng cách
		// module order tính, nên hai bên ra cùng kết quả.
		lineTotal := l.LineTotal()
		commission := lineTotal.ApplyRate(l.CommissionRate(), money.RoundHalfUp)

		reservations = append(reservations, ReservedLine{
			ReservationID:      l.ReservationID(),
			InventoryItemID:    l.InventoryItemID(),
			LineID:             orderLineID,
			SKUID:              l.SKUID(),
			SellerID:           l.SellerID(),
			Quantity:           l.Quantity(),
			ProductName:        l.ProductName(),
			VariantDescription: l.VariantDescription(),
			UnitPrice:          l.UnitPrice(),
			LineTotal:          lineTotal,
			CommissionAmount:   commission,
		})
	}

	return CheckoutCompleted{
		CheckoutID:     c.ID(),
		OrderID:        placed.OrderID,
		OrderNumber:    placed.OrderNumber,
		CartID:         c.CartID(),
		CustomerID:     c.CustomerID(),
		GuestEmail:     c.GuestEmail(),
		GuestPhone:     c.GuestPhone(),
		PaymentMethod:  paymentMethod,
		VisitID:        visitID,
		ShippingFee:    c.ShippingFee(),
		DiscountAmount: c.DiscountAmount(),
		CouponCode:     c.CouponCode(),
		ShippingMethod: c.ShippingMethod(),

		DiscountAllocations: c.DiscountAllocations(),
		ShippingAddress:     c.ShippingAddress(),
		Currency:            c.Currency(),
		Reservations:        reservations,
	}, nil
}

// ---------------------------------------------------------------- Dọn dẹp

// ExpireStale đánh dấu các phiên quá hạn và NHẢ HÀNG.
//
// Chạy bởi tiến trình nền. Đây là hàm giữ cho lời hứa "giữ hàng có thời
// hạn" thành sự thật — không có nó thì mọi phiên bỏ dở đều khóa hàng cho
// tới khi ai đó phát hiện thủ công.
//
// Trả về số phiên đã dọn.
func (s *Service) ExpireStale(ctx context.Context, limit int) (int, error) {
	now := s.clock.Now()

	stale, err := s.checkouts.FindExpired(ctx, now, limit)
	if err != nil {
		return 0, err
	}

	var done int
	for _, c := range stale {
		// GIÀNH QUYỀN trước khi nhả hàng.
		//
		// Danh sách trên đọc xong là cũ ngay. Một phiên trong đó có thể
		// đang được khách hoàn tất ngay lúc này; nhả hàng của nó nghĩa là
		// đơn hàng vừa tạo mất chỗ dựa (PH-32).
		//
		// Câu lệnh nguyên tử này và ClaimForCompletion cùng sửa một dòng, nên
		// chúng loại trừ nhau: chỉ một bên thắng.
		claimed, err := s.checkouts.ClaimForExpiry(ctx, c.ID(), now)
		if err != nil {
			return done, err
		}
		if !claimed {
			// Bên khác vừa giành — đang hoàn tất, hoặc đã kết thúc.
			continue
		}

		if err := c.MarkExpired(now); err != nil {
			continue
		}

		// Nhả hàng trước khi ghi — cùng lý do như ở Cancel: phiên đánh dấu
		// EXPIRED mà hàng còn khóa thì không tiến trình nào tìm nó nữa.
		s.releaseAll(ctx, c.ReservationIDs())

		if err := s.checkouts.SaveWithEvents(ctx, c, func(txCtx context.Context) error {
			if s.events == nil {
				return nil
			}
			return s.events.PublishCheckoutExpired(txCtx, CheckoutExpired{
				CheckoutID: c.ID(),
				CartID:     c.CartID(),
				CustomerID: c.CustomerID(),
				LineCount:  len(c.Lines()),
				Subtotal:   c.Subtotal(),
			})
		}); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// CountStuckCompletions đếm phiên ĐÃ TẠO ĐƠN nhưng chuỗi hoàn tất chưa xong.
//
// Chỉ báo giám sát, và là mặt trái của việc loại những phiên này khỏi job
// dọn: hàng của chúng nằm giữ vô thời hạn. Đánh đổi "thà hàng chết còn hơn
// hàng ma" chỉ chấp nhận được khi hàng chết ĐẾM ĐƯỢC — nếu không, nó chỉ
// là cách nói khác của việc giấu vấn đề đi.
//
// Bình thường phải là 0.
func (s *Service) CountStuckCompletions(ctx context.Context) (int, error) {
	return s.checkouts.CountStuckCompletions(ctx, s.clock.Now())
}

// CountExpiredPending đếm số phiên quá hạn chưa dọn.
//
// Chỉ báo giám sát: con số tăng dần nghĩa là tiến trình dọn đã ngừng chạy.
func (s *Service) CountExpiredPending(ctx context.Context) (int, error) {
	return s.checkouts.CountExpiredPending(ctx, s.clock.Now())
}

// failureReason phân loại lỗi thành một nhãn có tập giá trị ĐÓNG.
//
// Không truyền thông điệp lỗi thô vào nhãn: nó chứa tên sản phẩm và số
// lượng, nên mỗi lần lỗi là một chuỗi thời gian mới.
func failureReason(err error) string {
	switch {
	// Kiểm TRANH CHẤP trước: lỗi giữ hàng gói cả hai, và thứ tự ở đây
	// quyết định nhãn nào được ghi. Để ErrOutOfStock trước thì mọi tranh
	// chấp lại chui vào nhãn "hết hàng" — đúng chỗ đã sai trước đây.
	case errors.Is(err, ErrStockConflict):
		return "version_conflict"
	case errors.Is(err, ErrOutOfStock):
		return "out_of_stock"
	case errors.Is(err, ErrEmptyCart):
		return "empty_cart"
	case errors.Is(err, domain.ErrNotFound):
		return "not_found"
	default:
		return "internal"
	}
}
