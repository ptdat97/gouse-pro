// Package domain chứa mô hình nghiệp vụ của module order.
//
// RANH GIỚI QUAN TRỌNG NHẤT (ADR-0007):
//
//	Order            = HỢP ĐỒNG VỚI KHÁCH HÀNG
//	FulfillmentOrder = ĐƠN VỊ CÔNG VIỆC VẬN HÀNH
//
// Order giữ "khách mua gì, giá nào". FulfillmentOrder giữ "ai giao, đến
// đâu". Hai thứ có chủ sở hữu khác nhau, vòng đời khác nhau, và quan trọng
// nhất: RANH GIỚI BẢO MẬT khác nhau.
package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
)

var (
	ErrNoLines         = errors.New("order: đơn hàng phải có ít nhất một dòng")
	ErrNoCustomer      = errors.New("order: đơn phải thuộc khách đã đăng ký hoặc có email khách vãng lai")
	ErrInvalidStatus   = errors.New("order: chuyển trạng thái không hợp lệ")
	ErrNotCancellable  = errors.New("order: đơn không còn hủy được")
	ErrMissingIdempKey = errors.New("order: thiếu khóa idempotency")
	ErrNotFound        = errors.New("order: không tìm thấy")
	ErrDuplicateOrder  = errors.New("order: đơn với khóa idempotency này đã tồn tại")

	// ErrCheckoutAlreadyOrdered: phiên thanh toán này đã sinh ra một đơn.
	//
	// KHÁC ErrDuplicateOrder: đó là "cùng một lần bấm gửi lặp", còn đây là
	// "hai lần bấm thật trên cùng một giỏ". Bên gọi xử lý giống nhau — đọc
	// lại đơn cũ — nhưng phân biệt để log nói đúng chuyện đã xảy ra.
	ErrCheckoutAlreadyOrdered = errors.New("order: phiên thanh toán này đã có đơn")

	// ErrVersionConflict: đơn đã bị bên khác sửa giữa lúc ta đọc và ghi.
	//
	// Bên gọi NÊN đọc lại rồi quyết định — thao tác vừa rồi dựa trên một
	// bản đơn đã cũ.
	ErrVersionConflict = errors.New("order: đơn hàng vừa bị thay đổi, hãy đọc lại")

	// ErrInvalidPaymentMethod: phương thức thanh toán không thuộc tập ĐÓNG.
	//
	// Rỗng KHÔNG rơi vào đây — xem PaymentMethod.IsValid.
	ErrInvalidPaymentMethod = errors.New("order: phương thức thanh toán không hợp lệ")
)

// Status là trạng thái tổng hợp của đơn hàng.
//
// LƯU Ý QUAN TRỌNG (quy tắc 7): trạng thái này được SUY RA từ trạng thái
// các FulfillmentOrder, KHÔNG tự đặt tùy tiện. Xem RecalculateStatus.
type Status string

const (
	StatusPendingPayment     Status = "PENDING_PAYMENT"
	StatusPaid               Status = "PAID"
	StatusProcessing         Status = "PROCESSING"
	StatusPartiallyShipped   Status = "PARTIALLY_SHIPPED"
	StatusShipped            Status = "SHIPPED"
	StatusPartiallyDelivered Status = "PARTIALLY_DELIVERED"
	StatusDelivered          Status = "DELIVERED"
	StatusPartiallyCancelled Status = "PARTIALLY_CANCELLED"
	StatusCancelled          Status = "CANCELLED"
	StatusCompleted          Status = "COMPLETED"
)

// PaymentMethod là cách khách trả tiền cho đơn, ĐÓNG BĂNG lúc đặt.
//
// # Vì sao nó thuộc về ĐƠN chứ không phải sổ cái
//
// Sổ cái (ADR-0008) ghi tiền ĐÃ chuyển. Với COD thì lúc đặt đơn chưa có
// đồng nào chuyển, nên không có bút toán nào để gắn lựa chọn này vào —
// mà kho vẫn phải biết đơn này thu tiền lúc giao. Nó là điều khoản của
// thỏa thuận mua bán, không phải một sự kiện tài chính.
//
// # Vì sao đóng băng
//
// Cùng lý do với giá và địa chỉ: đây là thứ khách đã đồng ý tại thời điểm
// đặt. Đổi phương thức thanh toán của một đơn đã đặt là một nghiệp vụ
// khác, không phải sửa một trường.
type PaymentMethod string

const (
	PaymentMethodCard         PaymentMethod = "CARD"
	PaymentMethodBankTransfer PaymentMethod = "BANK_TRANSFER"
	PaymentMethodEWallet      PaymentMethod = "E_WALLET"
	PaymentMethodCOD          PaymentMethod = "COD"
)

// IsValid cho biết chuỗi này có phải một phương thức thanh toán hay không.
//
// Tập ĐÓNG và khớp `enum` trong đặc tả. RỖNG cũng hợp lệ: đường
// `POST /api/v1/orders` (placeOrder) không nhận phương thức nào — đặc tả
// của nó chỉ có `checkout_id` — nên đơn tạo bằng đường đó thật sự CHƯA có
// lựa chọn. Ghi rỗng là nói đúng điều đó; bịa một giá trị mặc định thì kho
// sẽ đi thu tiền của một đơn đã trả trước, hoặc ngược lại.
func (p PaymentMethod) IsValid() bool {
	switch p {
	case "", PaymentMethodCard, PaymentMethodBankTransfer,
		PaymentMethodEWallet, PaymentMethodCOD:
		return true
	default:
		return false
	}
}

// CollectOnDelivery cho biết đơn này phải THU TIỀN lúc giao hàng.
//
// Đây là câu hỏi mà kho và đơn vị vận chuyển thực sự cần trả lời, và nó
// KHÔNG suy được từ trạng thái đơn: đơn COD và đơn chờ chuyển khoản đều ở
// `PENDING_PAYMENT`, nhưng chỉ một trong hai thu tiền ở cửa nhà khách.
func (p PaymentMethod) CollectOnDelivery() bool { return p == PaymentMethodCOD }

// IsPrepaid cho biết khách trả tiền qua cổng TRƯỚC khi hàng đi.
//
// Rỗng KHÔNG phải trả trước: đơn ấy chưa có phương thức nào, và không cổng
// nào đang chờ thu tiền của nó.
func (p PaymentMethod) IsPrepaid() bool {
	return p == PaymentMethodCard || p == PaymentMethodBankTransfer ||
		p == PaymentMethodEWallet
}

// IsValid cho biết chuỗi này có phải một trạng thái đơn hàng hay không.
//
// Tập ĐÓNG, và cần nó vì bộ lọc `?status=` nhận chuỗi từ người gọi. Đẩy
// thẳng chuỗi lạ xuống truy vấn thì nó trả về 0 dòng — trông giống "khách
// chưa có đơn nào" chứ không giống "bạn gõ sai trạng thái".
func (s Status) IsValid() bool {
	switch s {
	case StatusPendingPayment, StatusPaid, StatusProcessing,
		StatusPartiallyShipped, StatusShipped, StatusPartiallyDelivered,
		StatusDelivered, StatusPartiallyCancelled, StatusCancelled,
		StatusCompleted:
		return true
	default:
		return false
	}
}

// AllStatuses liệt kê mọi trạng thái, dùng cho thông báo lỗi và test.
func AllStatuses() []Status {
	return []Status{
		StatusPendingPayment, StatusPaid, StatusProcessing,
		StatusPartiallyShipped, StatusShipped, StatusPartiallyDelivered,
		StatusDelivered, StatusPartiallyCancelled, StatusCancelled,
		StatusCompleted,
	}
}

// IsFinal cho biết đơn đã kết thúc, không đổi trạng thái nữa.
func (s Status) IsFinal() bool {
	return s == StatusCompleted || s == StatusCancelled
}

// CanCancelWholeOrder cho biết còn hủy TOÀN PHẦN được không.
//
// Điều kiện thật (mục 6.1): chưa có FulfillmentOrder nào ở trạng thái
// PACKED trở đi. Hàm này chỉ chặn theo trạng thái tổng hợp; kiểm tra chi
// tiết do tầng application làm khi có danh sách FO.
func (s Status) CanCancelWholeOrder() bool {
	return s == StatusPendingPayment || s == StatusPaid || s == StatusProcessing
}

// LineStatus là trạng thái một dòng hàng.
type LineStatus string

const (
	LineActive    LineStatus = "ACTIVE"
	LineCancelled LineStatus = "CANCELLED"
	LineReturned  LineStatus = "RETURNED"
)

// Order là aggregate root — HỢP ĐỒNG với khách hàng.
//
// Gần như BẤT BIẾN sau khi đặt: quy tắc 2 nói tổng tiền không đổi, trừ khi
// hủy từng phần. Mọi thông tin giao dịch đã ĐÓNG BĂNG.
type Order struct {
	id          ids.ID
	orderNumber string

	// Khách đã đăng ký HOẶC khách vãng lai — quy tắc 6 cho phép khách
	// vãng lai đặt hàng để giảm rào cản chuyển đổi.
	customerID ids.ID
	guestEmail string
	guestPhone string

	// Địa chỉ ĐÓNG BĂNG: khách sửa sổ địa chỉ sau này không được làm thay
	// đổi nơi đơn cũ đã giao tới.
	shippingAddress Address
	billingAddress  Address

	currency money.Currency

	// Các khoản tiền ở mức đơn hàng.
	shippingFee    money.Money
	discountAmount money.Money
	taxAmount      money.Money

	status Status
	lines  []*Line

	// idempotencyKey chống tạo đơn trùng (quy tắc 5).
	//
	// Khách bấm "Đặt hàng" hai lần, hoặc client thử lại sau timeout —
	// không được tạo hai đơn.
	idempotencyKey string

	// sourceCheckoutID là phiên thanh toán sinh ra đơn. Rỗng với đơn tạo
	// bằng đường quản trị.
	sourceCheckoutID ids.ID

	// paymentMethod là cách khách chọn để trả tiền, ĐÓNG BĂNG lúc đặt.
	//
	// Rỗng với đơn tạo qua `placeOrder` — đường đó không nhận phương thức
	// nào. Xem chú thích của kiểu PaymentMethod.
	paymentMethod PaymentMethod

	// version là khóa lạc quan. Xem migrations/000030.
	version int64

	// cancellationReason là lý do khách chọn khi tự hủy đơn.
	//
	// Rỗng với đơn chưa hủy, và cũng rỗng với đơn bị quản trị viên hủy —
	// lý do của quản trị viên nằm ở audit_log vì đó là thao tác của nhân
	// viên, không phải dữ liệu nghiệp vụ của đơn.
	cancellationReason string

	placedAt    time.Time
	completedAt time.Time

	// paidAt là mốc THU ĐƯỢC TIỀN — trục khác với `status`.
	//
	// `status` mang tiến độ GIAO HÀNG. Với đơn trả trước, tiền về ở đầu
	// chuỗi nên một cột diễn đạt được cả hai. Với COD thì tiền về lúc
	// GIAO, tức là khi đơn đã ở DELIVERED — đặt `status = PAID` lúc đó sẽ
	// đẩy đơn LÙI và xóa mất sự thật "đã giao xong".
	//
	// Zero nghĩa là chưa thu được tiền.
	paidAt time.Time

	// deliveredAt là lúc MỌI gói đã tới tay khách.
	//
	// Mốc tính HẠN ĐỔI TRẢ. Ghi một lần khi trạng thái tổng hợp chuyển
	// sang DELIVERED và KHÔNG đổi nữa: một gói giao lại sau khiếu nại
	// không được kéo dài hạn đổi trả của cả đơn.
	deliveredAt time.Time
	createdAt   time.Time
	updatedAt   time.Time
}

// Address là địa chỉ ĐÓNG BĂNG tại thời điểm đặt hàng.
type Address struct {
	RecipientName string
	Phone         string
	StreetAddress string
	Ward          string
	District      string
	Province      string
	CountryCode   string
}

func (a Address) IsEmpty() bool {
	return a.RecipientName == "" && a.StreetAddress == ""
}

type NewOrderParams struct {
	OrderNumber string
	CustomerID  ids.ID
	GuestEmail  string
	GuestPhone  string

	ShippingAddress Address
	BillingAddress  Address

	Currency       money.Currency
	ShippingFee    money.Money
	DiscountAmount money.Money
	TaxAmount      money.Money

	Lines          []*Line
	IdempotencyKey string

	// SourceCheckoutID là phiên thanh toán sinh ra đơn này.
	//
	// Rỗng với đơn KHÔNG đến từ phiên nào — đơn tạo bằng đường quản trị.
	// Khi có giá trị, chỉ mục UNIQUE có điều kiện `order_one_per_checkout`
	// bảo đảm một phiên chỉ sinh được một đơn.
	SourceCheckoutID ids.ID

	// PaymentMethod là cách khách chọn để trả tiền.
	//
	// RỖNG được chấp nhận: `placeOrder` không nhận trường này. Giá trị lạ
	// thì KHÔNG — nó sẽ thành một chuỗi trong database mà domain không có
	// tên tương ứng.
	PaymentMethod PaymentMethod

	Now time.Time
}

// NewOrder tạo đơn hàng ở trạng thái PENDING_PAYMENT.
func NewOrder(p NewOrderParams) (*Order, error) {
	if len(p.Lines) == 0 {
		return nil, ErrNoLines
	}

	// Quy tắc 6: khách vãng lai được đặt hàng, nhưng phải có cách liên hệ.
	// Đơn không biết thuộc về ai và không liên hệ được là đơn không giao được.
	if p.CustomerID.IsZero() && strings.TrimSpace(p.GuestEmail) == "" {
		return nil, ErrNoCustomer
	}

	if strings.TrimSpace(p.IdempotencyKey) == "" {
		return nil, ErrMissingIdempKey
	}

	if !p.PaymentMethod.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidPaymentMethod, p.PaymentMethod)
	}

	currency := p.Currency
	if currency == "" {
		currency = p.Lines[0].UnitPrice().Currency()
	}

	// Mọi dòng phải cùng đơn vị tiền tệ với đơn: cộng tiền khác đơn vị ra
	// một con số vô nghĩa.
	for i, l := range p.Lines {
		if l.UnitPrice().Currency() != currency {
			return nil, fmt.Errorf("order: dòng %d dùng %s, đơn dùng %s",
				i+1, l.UnitPrice().Currency(), currency)
		}
	}

	id, err := ids.New(ids.PrefixOrder)
	if err != nil {
		return nil, err
	}

	now := p.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	o := &Order{
		id:               id,
		orderNumber:      strings.TrimSpace(p.OrderNumber),
		customerID:       p.CustomerID,
		guestEmail:       strings.TrimSpace(p.GuestEmail),
		guestPhone:       strings.TrimSpace(p.GuestPhone),
		shippingAddress:  p.ShippingAddress,
		billingAddress:   p.BillingAddress,
		currency:         currency,
		shippingFee:      zeroIfEmpty(p.ShippingFee, currency),
		discountAmount:   zeroIfEmpty(p.DiscountAmount, currency),
		taxAmount:        zeroIfEmpty(p.TaxAmount, currency),
		status:           StatusPendingPayment,
		lines:            append([]*Line(nil), p.Lines...),
		idempotencyKey:   strings.TrimSpace(p.IdempotencyKey),
		sourceCheckoutID: p.SourceCheckoutID,
		paymentMethod:    p.PaymentMethod,
		placedAt:         now,
		createdAt:        now,
		updatedAt:        now,
	}
	return o, nil
}

func zeroIfEmpty(m money.Money, c money.Currency) money.Money {
	if m.Currency() == "" {
		return money.Zero(c)
	}
	return m
}

// RestoreOrderParams dựng lại từ kho lưu trữ.
type RestoreOrderParams struct {
	ID               ids.ID
	OrderNumber      string
	CustomerID       ids.ID
	GuestEmail       string
	GuestPhone       string
	ShippingAddress  Address
	BillingAddress   Address
	Currency         money.Currency
	ShippingFee      money.Money
	DiscountAmount   money.Money
	TaxAmount        money.Money
	Status           Status
	Lines            []*Line
	IdempotencyKey   string
	SourceCheckoutID ids.ID
	PaymentMethod    PaymentMethod
	Version          int64

	// CancellationReason rỗng với đơn chưa hủy.
	CancellationReason string

	PlacedAt    time.Time
	CompletedAt time.Time
	PaidAt      time.Time
	DeliveredAt time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// RestoreOrder dựng lại mà không kiểm tra. CHỈ dùng ở infrastructure.
func RestoreOrder(p RestoreOrderParams) *Order {
	return &Order{
		id:                 p.ID,
		orderNumber:        p.OrderNumber,
		customerID:         p.CustomerID,
		guestEmail:         p.GuestEmail,
		guestPhone:         p.GuestPhone,
		shippingAddress:    p.ShippingAddress,
		billingAddress:     p.BillingAddress,
		currency:           p.Currency,
		shippingFee:        p.ShippingFee,
		discountAmount:     p.DiscountAmount,
		taxAmount:          p.TaxAmount,
		status:             p.Status,
		lines:              p.Lines,
		idempotencyKey:     p.IdempotencyKey,
		sourceCheckoutID:   p.SourceCheckoutID,
		paymentMethod:      p.PaymentMethod,
		version:            p.Version,
		cancellationReason: p.CancellationReason,
		placedAt:           p.PlacedAt,
		completedAt:        p.CompletedAt,
		paidAt:             p.PaidAt,
		deliveredAt:        p.DeliveredAt,
		createdAt:          p.CreatedAt,
		updatedAt:          p.UpdatedAt,
	}
}

func (o *Order) ID() ids.ID                  { return o.id }
func (o *Order) OrderNumber() string         { return o.orderNumber }
func (o *Order) CustomerID() ids.ID          { return o.customerID }
func (o *Order) GuestEmail() string          { return o.guestEmail }
func (o *Order) GuestPhone() string          { return o.guestPhone }
func (o *Order) ShippingAddress() Address    { return o.shippingAddress }
func (o *Order) BillingAddress() Address     { return o.billingAddress }
func (o *Order) Currency() money.Currency    { return o.currency }
func (o *Order) ShippingFee() money.Money    { return o.shippingFee }
func (o *Order) DiscountAmount() money.Money { return o.discountAmount }
func (o *Order) TaxAmount() money.Money      { return o.taxAmount }
func (o *Order) Status() Status              { return o.status }
func (o *Order) IdempotencyKey() string      { return o.idempotencyKey }
func (o *Order) SourceCheckoutID() ids.ID    { return o.sourceCheckoutID }

// PaymentMethod là cách khách chọn để trả tiền. Rỗng nghĩa là đơn được tạo
// qua `placeOrder`, đường không nhận phương thức nào.
func (o *Order) PaymentMethod() PaymentMethod { return o.paymentMethod }
func (o *Order) Version() int64               { return o.version }

// CancellationReason là lý do khách chọn khi tự hủy. Rỗng nếu đơn chưa
// hủy, hoặc nếu quản trị viên hủy (lý do đó nằm ở nhật ký thao tác).
func (o *Order) CancellationReason() string { return o.cancellationReason }

// ViewableBy cho biết một người mua có được xem đơn này không.
//
// # Quy tắc quyền xem đơn nằm ở ĐÂY, một chỗ duy nhất
//
// Nó được hỏi từ nhiều nơi: trang chi tiết đơn, trang hủy đơn, và endpoint
// lô giao của module fulfillment. Mỗi nơi tự cài lại nghĩa là sớm muộn có
// một nơi cài lỏng hơn — và một nơi lỏng là đủ để lộ lịch sử mua hàng.
//
// Hai đường, không hơn:
//
//	Đã đăng nhập  → định danh khách hàng phải TRÙNG
//	Vãng lai      → số điện thoại phải TRÙNG số trên đơn
//
// Chuỗi rỗng KHÔNG khớp với gì cả. Nếu không, một đơn thiếu số điện thoại
// sẽ mở cho bất kỳ ai không gửi gì.
func (o *Order) ViewableBy(customerID, guestPhone string) bool {
	// Đơn ĐÃ CÓ CHỦ thì CHỈ chủ mở được.
	//
	// Số điện thoại KHÔNG còn là chìa khóa ở đây, dù nó vẫn nằm trên đơn.
	// Nếu không: ai biết số điện thoại của một khách đã đăng ký đều đọc
	// được đơn của họ — và số điện thoại thì khách cho đi khắp nơi (giao
	// hàng, hóa đơn, nhóm chat), khác hẳn mật khẩu.
	if !o.customerID.IsZero() {
		return customerID != "" && o.customerID.String() == customerID
	}

	// Đơn vãng lai: số điện thoại là thứ DUY NHẤT chứng minh quyền sở hữu.
	guestPhone = strings.TrimSpace(guestPhone)
	if guestPhone == "" || o.guestPhone == "" {
		return false
	}
	return o.guestPhone == guestPhone
}
func (o *Order) PlacedAt() time.Time    { return o.placedAt }
func (o *Order) CompletedAt() time.Time { return o.completedAt }
func (o *Order) PaidAt() time.Time      { return o.paidAt }

// IsPaid cho biết tiền của đơn đã về hay chưa.
//
// Đọc từ `paidAt` chứ KHÔNG từ `status`: đơn COD đã giao và đã thu tiền
// mang status DELIVERED, không phải PAID.
func (o *Order) IsPaid() bool { return !o.paidAt.IsZero() }

// DeliveredAt là mốc tính hạn đổi trả. Rỗng khi đơn chưa giao xong.
func (o *Order) DeliveredAt() time.Time { return o.deliveredAt }
func (o *Order) CreatedAt() time.Time   { return o.createdAt }
func (o *Order) UpdatedAt() time.Time   { return o.updatedAt }

// IsGuestOrder cho biết đây có phải đơn của khách vãng lai không.
func (o *Order) IsGuestOrder() bool { return o.customerID.IsZero() }

// Lines trả về bản sao lát cắt.
func (o *Order) Lines() []*Line {
	return append([]*Line(nil), o.lines...)
}

// ActiveLines trả các dòng CÒN HIỆU LỰC (chưa hủy, chưa trả).
//
// Dùng để tính tổng tiền thực nhận sau khi hủy từng phần.
func (o *Order) ActiveLines() []*Line {
	var out []*Line
	for _, l := range o.lines {
		if l.Status() == LineActive {
			out = append(out, l)
		}
	}
	return out
}

// LineByID tìm dòng theo định danh.
func (o *Order) LineByID(id ids.ID) (*Line, bool) {
	for _, l := range o.lines {
		if l.ID() == id {
			return l, true
		}
	}
	return nil, false
}

// Subtotal là tổng tiền hàng của các dòng CÒN HIỆU LỰC.
func (o *Order) Subtotal() money.Money {
	sum := money.Zero(o.currency)
	for _, l := range o.ActiveLines() {
		sum, _ = sum.Add(l.LineTotal())
	}
	return sum
}

// Total là tổng tiền khách phải trả.
//
//	subtotal + phí ship + thuế − giảm giá
//
// Tính từ các dòng CÒN HIỆU LỰC, nên hủy từng phần tự động làm giảm tổng.
//
// LƯU Ý về phí ship khi hủy một phần (mục 6.3): KHÔNG thu lại phí ship dù
// đơn không còn đạt ngưỡng miễn phí. Chi phí xử lý tranh chấp và tổn hại
// trải nghiệm lớn hơn số tiền thu về, và khách bị phạt vì lỗi của seller.
// Total là số tiền khách THỰC TRẢ.
//
// KHÔNG cộng `taxAmount`: giá niêm yết đã gồm VAT, nên thuế nằm sẵn trong
// `Subtotal()` và trong phí vận chuyển. `taxAmount` là phần TÁCH RA để ghi
// hóa đơn — cộng nó vào là thu thuế hai lần.
//
// Phải khớp `Checkout.Total()`: hai công thức khác nhau nghĩa là con số ở
// màn hình thanh toán khác con số vào đơn, đúng thứ việc đóng băng giá
// sinh ra để chặn.
func (o *Order) Total() money.Money {
	total := o.Subtotal()
	total, _ = total.Add(o.EffectiveShippingFee())
	total, _ = total.Sub(o.EffectiveDiscount())
	return total
}

// EffectiveDiscount là khoản giảm của các dòng CÒN HIỆU LỰC.
//
// `DiscountAmount` là con số ĐÓNG BĂNG lúc đặt hàng, gồm cả phần đã phân bổ
// cho dòng về sau bị hủy. Trừ trọn con số ấy sau khi hủy một phần nghĩa là
// khoản giảm của món KHÔNG giao dồn sang món còn lại: thu thiếu với COD, và
// lệch với `returns.ComputeRefund` — nơi hoàn theo giá thực trả từng dòng.
func (o *Order) EffectiveDiscount() money.Money {
	left := o.discountAmount
	for _, l := range o.lines {
		if l.Status() != LineCancelled {
			continue
		}
		left, _ = left.Sub(l.discount())
	}
	if left.IsNegative() {
		return money.Zero(o.currency)
	}
	return left
}

// EffectiveShippingFee là phí vận chuyển của các gói CÒN ĐƯỢC GIAO.
//
// Phí thu theo TỪNG nhà bán với cùng một mức (`fulfillment.EstimateShippingFees`),
// nên phần của một gói là tổng chia đều theo số nhà bán. Gói không đi thì
// khách không trả phí của nó (docs/01-business/fulfillment.md, order.md 6.2).
//
// Đơn được MIỄN phí thì vẫn bằng 0 dù hủy xong không còn đạt ngưỡng: không
// phạt khách vì lỗi của nhà bán (order.md 6.3).
func (o *Order) EffectiveShippingFee() money.Money {
	return o.shippingFeeFor(o.activeSellerCount())
}

// shippingFeeFor là phí vận chuyển khi chỉ `sellers` nhà bán còn giao.
func (o *Order) shippingFeeFor(sellers int) money.Money {
	all := map[ids.ID]bool{}
	for _, l := range o.lines {
		all[l.SellerID()] = true
	}
	if sellers == len(all) {
		return o.shippingFee
	}
	fee, _ := money.New(
		o.shippingFee.Amount()*int64(sellers)/int64(len(all)), o.currency)
	return fee
}

// PlacedTotal là tổng tiền ĐÓNG BĂNG lúc đặt, kể cả dòng về sau bị hủy.
//
// Đây là số mà ý định thanh toán của đơn trả trước chờ thu, nên cũng là số
// tiền mặt thật sự về khi khách trả.
func (o *Order) PlacedTotal() money.Money {
	total, _ := o.shippingFee.Sub(o.discountAmount)
	for _, l := range o.lines {
		total, _ = total.Add(l.LineTotal())
	}
	return total
}

// SellerRefund là số khách trả thừa cho phần hàng của MỘT nhà bán.
type SellerRefund struct {
	SellerID ids.ID
	Amount   money.Money
}

// RefundsOwedAtPayment là khoản khách trả THỪA vì có phần hàng bị hủy TRƯỚC
// khi tiền về.
//
// Chỉ gọi ngay sau `MarkPaid`: phần hàng bị hủy SAU đó đã có số phải hoàn của
// riêng nó (`LineCancellation.RefundDue`), gọi lại là hoàn hai lần.
//
// Tổng luôn bằng đúng `PlacedTotal` trừ phần còn được giao. Khoản giảm chưa
// phân bổ xuống dòng nào thì trừ vào nhà bán cuối cùng: cộng thẳng giá từng
// dòng sẽ hoàn nhiều hơn số khách đã trả.
func (o *Order) RefundsOwedAtPayment() []SellerRefund {
	var sellers []ids.ID
	goods := map[ids.ID]money.Money{}
	for _, l := range o.lines {
		if l.Status() != LineCancelled {
			continue
		}
		id := l.SellerID()
		if _, seen := goods[id]; !seen {
			goods[id] = money.Zero(o.currency)
			sellers = append(sellers, id)
		}
		paid, _ := l.LineTotal().Sub(l.discount())
		goods[id], _ = goods[id].Add(paid)
	}
	if len(sellers) == 0 {
		return nil
	}

	left, _ := o.PlacedTotal().Sub(o.amountOwed())
	delivering := o.activeSellerCount() + len(sellers)
	var out []SellerRefund
	for i, id := range sellers {
		amount := goods[id]
		fee, _ := o.shippingFeeFor(delivering - i).Sub(o.shippingFeeFor(delivering - i - 1))
		amount, _ = amount.Add(fee)
		if i == len(sellers)-1 {
			amount = left
		}
		left, _ = left.Sub(amount)
		if amount.IsPositive() {
			out = append(out, SellerRefund{SellerID: id, Amount: amount})
		}
	}
	return out
}

// SellerIDs trả danh sách seller có hàng trong đơn, không trùng lặp.
//
// Đây là đầu vào để TÁCH ĐƠN: mỗi seller thành một FulfillmentOrder.
func (o *Order) SellerIDs() []ids.ID {
	seen := map[ids.ID]bool{}
	var out []ids.ID
	for _, l := range o.ActiveLines() {
		if seen[l.SellerID()] {
			continue
		}
		seen[l.SellerID()] = true
		out = append(out, l.SellerID())
	}
	return out
}

// ---------------------------------------------------------------- Hành vi

// MarkPaid chuyển sang PAID khi thanh toán thành công.
//
// Đường của đơn TRẢ TRƯỚC: tiền về TRƯỚC khi hàng đi, nên trạng thái và
// mốc thu tiền cùng tiến một lúc. Đường COD dùng `RecordCODPayment`.
//
// # Tiền về SAU khi đơn đã hủy
//
// Khách đang ở trang của cổng thanh toán thì đơn bị hủy — tiền vẫn về, và đó
// là sự thật đã xảy ra. Từ chối ở đây nghĩa là giữ tiền của khách mà không
// chỗ nào ghi lại (P3-97). Nên mốc thu tiền VẪN được ghi, đơn giữ `CANCELLED`,
// và `RefundsOwedAtPayment` trả ra khoản phải hoàn.
func (o *Order) MarkPaid(now time.Time) error {
	late := o.status == StatusCancelled && o.paymentMethod.IsPrepaid() && !o.IsPaid()
	if late {
		o.paidAt = now
		o.touch(now)
		return nil
	}
	if o.status != StatusPendingPayment {
		return ErrInvalidStatus
	}
	o.status = StatusPaid
	o.paidAt = now
	o.touch(now)
	return nil
}

// ErrNotYetDelivered: chưa giao xong thì chưa thu được tiền COD.
var ErrNotYetDelivered = errors.New(
	"order: đơn COD chưa giao xong nên chưa thu được tiền")

// ErrNotCOD: chỉ đơn COD mới thu tiền lúc giao.
var ErrNotCOD = errors.New(
	"order: chỉ đơn COD mới ghi nhận thu tiền lúc giao")

// RecordCODPayment ghi mốc thu tiền cho đơn COD, KHÔNG đổi trạng thái.
//
// # Vì sao chỉ khi đã giao TRỌN đơn
//
// Một đơn tách cho hai nhà bán đi thành hai kiện, và khách trả tiền cho
// từng người giao. Ghi nhận ở kiện đầu tiên là khẳng định đã thu đủ tiền
// cả đơn trong khi kiện thứ hai còn trên đường — sổ cái sẽ ghi tiền mặt
// chưa cầm, đúng thứ ADR-0018 vừa dọn.
//
// Chờ giao trọn là ghi TRỄ chứ không ghi SAI. Đó là hướng hỏng chấp nhận
// được: khoản phải thu tồn lâu hơn thực tế thì có người đi đòi, còn tiền
// mặt ghi khống thì không ai đi tìm.
//
// # IDEMPOTENT
//
// Đã ghi rồi thì trả về false, không lỗi: `fulfillment.progress_changed`
// được phát lại là chuyện bình thường của mô hình at-least-once, và báo
// lỗi sẽ khiến event kẹt trong hàng đợi mãi.
func (o *Order) RecordCODPayment(now time.Time) (bool, error) {
	// Dùng `CollectOnDelivery` chứ không so thẳng với COD: quy tắc "phương
	// thức nào thu tiền lúc giao" nằm ở MỘT chỗ, và thêm một phương thức
	// trả sau sau này chỉ phải sửa chỗ đó.
	if !o.paymentMethod.CollectOnDelivery() {
		return false, ErrNotCOD
	}
	if o.status != StatusDelivered && o.status != StatusCompleted {
		return false, ErrNotYetDelivered
	}
	if o.IsPaid() {
		return false, nil
	}
	o.paidAt = now
	o.touch(now)
	return true, nil
}

// MarkProcessing chuyển sang PROCESSING khi đã tạo FulfillmentOrder.
func (o *Order) MarkProcessing(now time.Time) error {
	if o.status != StatusPaid {
		return ErrInvalidStatus
	}
	o.status = StatusProcessing
	o.touch(now)
	return nil
}

// Cancel hủy TOÀN BỘ đơn.
//
// Điều kiện: chưa có FulfillmentOrder nào đóng gói xong (mục 6.1). Kiểm
// tra chi tiết do tầng application làm; ở đây chỉ chặn theo trạng thái.
func (o *Order) Cancel(now time.Time) error {
	return o.CancelWithReason("", now)
}

// CancelWithReason hủy toàn bộ đơn và GHI LẠI lý do.
//
// Lý do được lưu vì năm lý do trong đặc tả dẫn tới năm hành động khác nhau
// của nền tảng: "giao quá chậm" là vấn đề vận hành, "tìm được giá tốt hơn"
// là vấn đề giá. Không lưu thì cả hai trông giống nhau: "đơn bị hủy".
//
// Chuỗi rỗng là hợp lệ — đó là đường của quản trị viên, nơi lý do đã nằm ở
// nhật ký thao tác.
func (o *Order) CancelWithReason(reason string, now time.Time) error {
	_, err := o.CancelAllLines(reason, now)
	return err
}

// CancelAllLines hủy toàn bộ đơn và trả phần tiền của TỪNG nhà bán.
//
// Tách theo nhà bán vì sổ cái ghi doanh thu theo nhà bán: đảo cả đơn bằng một
// con số là không biết trừ của ai (P3-97).
func (o *Order) CancelAllLines(
	reason string, now time.Time,
) ([]LineCancellation, error) {
	if !o.status.CanCancelWholeOrder() {
		return nil, ErrNotCancellable
	}
	o.cancellationReason = strings.TrimSpace(reason)

	var out []LineCancellation
	for _, sellerID := range o.SellerIDs() {
		var lineIDs []ids.ID
		for _, l := range o.ActiveLines() {
			if l.SellerID() == sellerID {
				lineIDs = append(lineIDs, l.ID())
			}
		}
		if c, ok := o.CancelUnfulfilledLines(lineIDs, now); ok {
			out = append(out, c)
		}
	}
	o.status = StatusCancelled
	o.touch(now)
	return out, nil
}

// CancelLine hủy MỘT dòng hàng (hủy từng phần).
//
// Tình huống phổ biến: seller B hết hàng, hai seller còn lại vẫn giao được.
//
// Tổng tiền tự động giảm vì Total() tính từ ActiveLines. Phí ship KHÔNG
// thu lại (mục 6.3).
func (o *Order) CancelLine(lineID ids.ID, now time.Time) error {
	if o.status.IsFinal() {
		return ErrNotCancellable
	}

	line, ok := o.LineByID(lineID)
	if !ok {
		return ErrNotFound
	}
	if line.Status() != LineActive {
		return ErrNotCancellable
	}

	line.cancel(now)

	// Hủy dòng cuối cùng nghĩa là hủy cả đơn.
	if len(o.ActiveLines()) == 0 {
		o.status = StatusCancelled
	} else {
		o.status = StatusPartiallyCancelled
	}
	o.touch(now)
	return nil
}

// LineCancellation là phần tiền của MỘT nhà bán không giao nữa.
type LineCancellation struct {
	SellerID ids.ID
	LineIDs  []ids.ID

	// Gross là tiền hàng theo giá gốc; Discount là khoản giảm đi cùng nó.
	Gross    money.Money
	Discount money.Money

	// RefundDue là số khách ĐÃ TRẢ cho phần không nhận được. Bằng 0 khi đơn
	// chưa thu tiền: chưa thu thì không có gì để hoàn.
	RefundDue money.Money

	// ShippingFee là phí vận chuyển của gói không được giao.
	ShippingFee money.Money
}

// CancelUnfulfilledLines hủy các dòng của một gói mà nhà bán không giao nữa.
//
// IDEMPOTENT: dòng không còn `ACTIVE` được bỏ qua, và không dòng nào đổi thì
// trả false. Tiến độ được phát lại ở MỖI bước của mọi nhà bán, nên gọi lại
// với cùng danh sách là đường đi thường ngày chứ không phải ngoại lệ.
//
// KHÔNG đổi trạng thái đơn: `RecalculateStatus` làm việc đó, từ tiến độ của
// mọi gói.
func (o *Order) CancelUnfulfilledLines(
	lineIDs []ids.ID, now time.Time,
) (LineCancellation, bool) {
	if o.status == StatusCompleted {
		return LineCancellation{}, false
	}

	owedBefore := o.amountOwed()
	discountBefore, feeBefore := o.EffectiveDiscount(), o.EffectiveShippingFee()
	out := LineCancellation{
		Gross: money.Zero(o.currency), RefundDue: money.Zero(o.currency),
	}
	for _, id := range lineIDs {
		l, ok := o.LineByID(id)
		if !ok || l.Status() != LineActive {
			continue
		}
		l.cancel(now)
		out.SellerID = l.SellerID()
		out.LineIDs = append(out.LineIDs, id)
		out.Gross, _ = out.Gross.Add(l.LineTotal())
	}
	if len(out.LineIDs) == 0 {
		return LineCancellation{}, false
	}

	out.ShippingFee, _ = feeBefore.Sub(o.EffectiveShippingFee())
	// Dòng cuối cùng mang theo mọi khoản giảm còn lại.
	out.Discount = discountBefore
	if len(o.ActiveLines()) > 0 {
		out.Discount, _ = discountBefore.Sub(o.EffectiveDiscount())
	}
	if o.IsPaid() {
		out.RefundDue, _ = owedBefore.Sub(o.amountOwed())
	}
	o.touch(now)
	return out, true
}

// amountOwed là số khách phải trả cho phần còn được giao, không bao giờ âm.
func (o *Order) amountOwed() money.Money {
	if len(o.ActiveLines()) == 0 {
		return money.Zero(o.currency)
	}
	if t := o.Total(); !t.IsNegative() {
		return t
	}
	return money.Zero(o.currency)
}

// Complete chốt đơn khi hết hạn đổi trả.
//
// PHÂN BIỆT DELIVERED và COMPLETED (mục 5.3) — đây là phân biệt có ý nghĩa
// TÀI CHÍNH:
//
//	DELIVERED  → hàng đã đến tay khách, số dư seller vẫn PENDING
//	COMPLETED  → hết hạn đổi trả, số dư chuyển sang AVAILABLE, được payout
//
// Phân biệt này bảo vệ nền tảng: trả tiền seller ngay khi giao hàng thì
// khi khách hoàn hàng phải đòi lại tiền — rất khó thu hồi.
func (o *Order) Complete(now time.Time) error {
	if o.status != StatusDelivered && o.status != StatusPartiallyDelivered {
		return ErrInvalidStatus
	}
	o.status = StatusCompleted
	o.completedAt = now
	o.touch(now)
	return nil
}

// RecalculateStatus tính lại trạng thái tổng hợp TỪ các FulfillmentOrder.
//
// QUY TẮC 7 (mục 12): trạng thái tổng hợp SUY RA từ FO, không tự đặt.
//
// Module order LẮNG NGHE event từ fulfillment và gọi hàm này. Nó KHÔNG hỏi
// ngược fulfillment — hỏi ngược tạo phụ thuộc vòng giữa hai module.
//
// Quy tắc tính (mục 5.2):
//
//	Tất cả FO đã hủy      → CANCELLED
//	Một số FO đã hủy      → PARTIALLY_CANCELLED
//	Tất cả FO đã giao     → DELIVERED
//	Phần còn lại đã giao  → DELIVERED (gói kia hủy, dòng của nó ĐÃ hủy)
//	Một số FO đã giao     → PARTIALLY_DELIVERED
//	Tất cả FO đã xuất     → SHIPPED
//	Một số FO đã xuất     → PARTIALLY_SHIPPED
//
// Trả về true nếu trạng thái ĐÃ ĐỔI. Bên gọi dùng nó để bỏ qua lần ghi
// database không cần thiết: mỗi bước của một seller kích hoạt hàm này, mà
// phần lớn các bước không làm đổi trạng thái tổng hợp.
// FulfillmentProgress là tiến độ của MỘT nguồn hàng.
//
// Dữ liệu THUẦN chứ không phải *fulfillment.FulfillmentOrder: module order
// KHÔNG được phụ thuộc module fulfillment — đó là phụ thuộc ngược, và nó
// tạo vòng vì fulfillment đã trỏ tới order qua order_id.
//
// Module order LẮNG NGHE event từ fulfillment và tự tính, không hỏi ngược
// (ADR-0007). Tầng application dịch từ event sang cấu trúc này.
type FulfillmentProgress struct {
	// Cancelled và Delivered là hai trạng thái CUỐI có ý nghĩa với khách.
	Cancelled bool
	Delivered bool

	// Shipped đúng khi hàng đã rời kho — bao gồm cả trường hợp đã giao.
	Shipped bool

	// LineIDs là dòng ĐƠN HÀNG đi trong gói này. Rỗng với event cũ.
	LineIDs []ids.ID
}

func (o *Order) RecalculateStatus(progress []FulfillmentProgress, now time.Time) bool {
	if len(progress) == 0 {
		return false
	}
	// Đơn đã chốt thì không tính lại: COMPLETED là trạng thái cuối.
	if o.status == StatusCompleted {
		return false
	}

	var total, cancelled, delivered, shipped int
	for _, p := range progress {
		total++
		switch {
		case p.Cancelled:
			cancelled++
		case p.Delivered:
			delivered++
			// Đã giao thì cũng đã xuất — tính vào cả hai để quy tắc
			// "tất cả đã xuất" không bị sai khi một phần đã giao xong.
			shipped++
		case p.Shipped:
			shipped++
		}
	}

	// THỨ TỰ XÉT QUAN TRỌNG: tiến độ xa hơn được ưu tiên.
	//
	// Đã giao thì cũng đã xuất, nên `shipped` bao gồm cả FO đã giao. Nếu
	// xét "tất cả đã xuất" TRƯỚC "một số đã giao", một đơn có 2 FO — một
	// đã giao, một mới xuất — sẽ báo SHIPPED thay vì PARTIALLY_DELIVERED,
	// tức là hiển thị lùi so với thực tế.
	next := o.status
	switch {
	case cancelled == total:
		next = StatusCancelled
	case delivered == total:
		next = StatusDelivered
	case delivered > 0 && delivered+cancelled == total &&
		o.activeSellerCount() == delivered:
		// Không còn gói nào đang chờ: phần khách nhận được đã tới nơi, nên
		// hạn đổi trả bắt đầu và COD đã thu đủ.
		//
		// Vế thứ ba đòi dòng của gói hủy phải ĐÃ hủy. Thiếu nó thì một event
		// cũ không mang mã dòng sẽ cho đơn thành DELIVERED khi món không
		// giao vẫn `ACTIVE` — COD ghi thu cả món ấy, và khách xin hoàn được
		// tiền món chưa từng nhận (P3-96).
		next = StatusDelivered
	case delivered > 0:
		next = StatusPartiallyDelivered
	case shipped == total:
		next = StatusShipped
	case shipped > 0:
		next = StatusPartiallyShipped
	case cancelled > 0 && len(o.ActiveLines()) == 0:
		// Đơn đã hủy cả, các gói đang được hủy lần lượt: đừng kéo trạng thái
		// lùi về "hủy một phần" trong lúc chờ gói cuối.
		next = StatusCancelled
	case cancelled > 0 && o.status == StatusPendingPayment && o.paymentMethod.IsPrepaid():
		// Khách CHƯA trả tiền và vẫn còn món được giao: đơn vẫn đang chờ
		// thanh toán. Đổi sang PARTIALLY_CANCELLED là đóng đường trả tiền,
		// và các gói còn lại bị khóa vĩnh viễn (P3-97).
	case cancelled > 0:
		next = StatusPartiallyCancelled
	}

	// Ghi MỐC GIAO lần đầu tiên đơn chuyển sang DELIVERED.
	//
	// Chỉ ghi một lần: `deliveredAt.IsZero()` chặn việc một lần tính lại
	// sau này dời mốc tới trước, và dời mốc nghĩa là kéo dài hạn đổi trả
	// của một đơn đã giao xong từ lâu.
	if next == StatusDelivered && o.deliveredAt.IsZero() {
		o.deliveredAt = now
	}

	if next == o.status {
		return false
	}
	o.status = next
	o.touch(now)
	return true
}

// activeSellerCount đếm nhà bán còn dòng hiệu lực.
//
// Mỗi nhà bán có đúng MỘT đơn thực hiện (`SplitIntoFulfillmentOrders` gom
// theo nhà bán), nên con số này so được thẳng với số gói.
func (o *Order) activeSellerCount() int {
	seen := map[ids.ID]bool{}
	for _, l := range o.ActiveLines() {
		seen[l.SellerID()] = true
	}
	return len(seen)
}

func (o *Order) touch(now time.Time) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	o.updatedAt = now
}
