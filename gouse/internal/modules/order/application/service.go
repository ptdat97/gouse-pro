// Package application chứa các use case của module order.
//
// Use case quan trọng nhất là PlaceOrder: nó biến giỏ hàng thành HỢP ĐỒNG
// với khách, đóng băng mọi con số, và TÁCH thành các đơn vị công việc theo
// nguồn hàng — ba việc phải cùng thành công hoặc cùng không.
package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/kernel/types"
	"github.com/fashion-commerce/platform/internal/modules/order/domain"
)

// Clock cho phép test kiểm soát thời gian.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return types.Now() }

var SystemClock Clock = systemClock{}

// ErrForbidden khi seller thao tác trên đơn thực hiện không phải của mình.
var ErrForbidden = errors.New("order: đơn thực hiện không thuộc về nhà bán này")

// AuditRecorder ghi vết kiểm toán cho thao tác nhạy cảm và cho việc ĐỌC dữ
// liệu cá nhân khách hàng.
//
// Là PORT do tầng application định nghĩa nên nó không biết database.
type AuditRecorder interface {
	// RecordOrderView ghi việc nhân viên XEM chi tiết đơn.
	//
	// docs/06-api/admin-api.md mục 6: mọi truy cập dữ liệu cá nhân khách
	// hàng đều ghi audit. Chi tiết đơn chứa tên người nhận, số điện thoại
	// và địa chỉ — đủ để một nhân viên tò mò tra cứu người quen.
	//
	// Ghi vết việc ĐỌC là bất thường so với phần còn lại của hệ thống, và
	// đó là chủ ý: đọc trộm dữ liệu khách không để lại dấu vết nào khác.
	RecordOrderView(ctx context.Context, in OrderViewRecord) error

	// RecordOrderCancellation ghi việc hủy đơn.
	RecordOrderCancellation(ctx context.Context, in OrderCancelRecord) error
}

// OrderViewRecord là dữ liệu ghi khi nhân viên xem chi tiết đơn.
type OrderViewRecord struct {
	OrderID ids.ID
	ActorID string

	// Reason là lý do truy cập. BẮT BUỘC — "đang xử lý khiếu nại đơn X"
	// phân biệt việc tra cứu chính đáng với việc tò mò.
	Reason    string
	RequestID string
}

// OrderCancelRecord là dữ liệu ghi khi hủy đơn.
type OrderCancelRecord struct {
	OrderID     ids.ID
	OrderNumber string
	ActorID     string
	Reason      string
	RequestID   string
}

// Service là tầng application của module order.
// EventPublisher phát domain event của module order.
//
// # Vì sao module này trước nay KHÔNG phát event nào
//
// `order` là HỢP ĐỒNG với khách (ADR-0007); các module khác vốn chỉ đọc nó
// qua API. Nhưng có đúng một thời điểm mà bên ngoài PHẢI biết ngay:
// tiền về. Nó đổi việc được phép làm ở hai module khác — fulfillment được
// phép giao hàng, payment được ghi nhận tiền mặt (ADR-0018).
//
// Hỏi ngược thì cả hai phải hỏi định kỳ "đơn này trả tiền chưa" cho hàng
// nghìn đơn. Event trả lời đúng một lần, đúng lúc.
type EventPublisher interface {
	// PublishOrderPaid phát `order.paid` BẰNG giao dịch của kho lưu trữ.
	PublishOrderPaid(ctx context.Context, in OrderPaid) error

	// PublishOrderCancelled phát `order.cancelled`.
	//
	// Mốc này mở đường RA của kho. Đường VÀO đã có từ lâu (Reserved →
	// Committed khi đặt hàng) và đường ra chỉ có cho đơn THỰC HIỆN bị hủy
	// — nên hủy cả ĐƠN để lại hàng ở trạng thái cam kết vĩnh viễn: có
	// thật trên kệ nhưng hệ thống mãi coi là đã hứa cho một đơn không còn
	// tồn tại. Đúng lỗi mà `inventory.ReleaseOnFulfillmentCancelled` mô
	// tả, chỉ khác điểm vào.
	PublishOrderCancelled(ctx context.Context, in OrderCancelled) error

	// PublishLinesCancelled phát `order.line_cancelled` cho phần hàng của MỘT
	// nhà bán không được giao, dù vì họ hủy gói hay cả đơn bị hủy. Payment nghe để đảo doanh thu và mở yêu cầu hoàn tiền.
	PublishLinesCancelled(ctx context.Context, in LinesCancelled) error
}

// LinesCancelled là dữ liệu của event `order.line_cancelled`.
type LinesCancelled struct {
	OrderID     ids.ID
	OrderNumber string

	domain.LineCancellation
}

// OrderCancelled là dữ liệu của event `order.cancelled`.
type OrderCancelled struct {
	OrderID     ids.ID
	OrderNumber string
	Reason      string
	CancelledAt time.Time
}

// OrderPaid là dữ liệu của event `order.paid`.
//
// Mang sẵn `PaymentMethod` vì bên nhận cần phân biệt COD với trả trước mà
// KHÔNG phải gọi ngược module order — cùng lý do payload của
// `checkout.completed` mang sẵn dòng hàng.
type OrderPaid struct {
	OrderID       ids.ID
	OrderNumber   string
	CustomerID    ids.ID
	PaymentMethod string
	Total         money.Money
	Currency      string
	PaidAt        time.Time

	// Refunds là phần khách trả thừa vì có hàng bị hủy trước khi tiền về.
	Refunds []domain.SellerRefund
}

// ReturnWindowPort cấp thời hạn đổi trả từ cấu hình vận hành.
//
// Module thứ BA đọc cùng tham số `returns.window_hours`: `fulfillment`
// dùng nó để biết khi nào chuyển tiền cho nhà bán, `returns` để từ chối
// yêu cầu quá hạn, và ở đây để NÓI CHO KHÁCH biết còn bao lâu.
//
// Ba nơi, một nguồn. Mỗi nơi tự giữ một hằng số nghĩa là màn hình nói một
// đằng và hệ thống xử một nẻo.
type ReturnWindowPort interface {
	ReturnWindow() time.Duration
}

type Service struct {
	orders       domain.Repository
	numbers      domain.NumberGenerator
	audit        AuditRecorder
	events       EventPublisher
	returnWindow ReturnWindowPort
	clock        Clock
}

// ReturnWindow trả hạn đang áp dụng; 0 khi chưa nối cấu hình.
//
// Trả 0 chứ không đoán một con số: tầng trình bày dùng nó để quyết định
// CÓ hiện hạn đổi trả hay không, và hiện một con số bịa còn tệ hơn không
// hiện gì.
func (s *Service) ReturnWindow() time.Duration {
	if s.returnWindow == nil {
		return 0
	}
	return s.returnWindow.ReturnWindow()
}

type Deps struct {
	Orders  domain.Repository
	Numbers domain.NumberGenerator
	Clock   Clock

	// Audit có thể nil: luồng đặt hàng của khách không cần. Chỉ các use
	// case quản trị bắt buộc có nó.
	Audit AuditRecorder

	// Events có thể nil ở test không quan tâm tới event. Ở production thì
	// KHÔNG được nil: thiếu nó thì `order.paid` không bao giờ phát, và
	// hàng của đơn trả trước không bao giờ được mở khóa.
	Events EventPublisher

	// Han cấp hạn đổi trả để hiển thị cho khách. Nil thì hai trường
	// `can_return`/`return_deadline` vắng mặt.
	ReturnWindow ReturnWindowPort
}

func NewService(d Deps) *Service {
	clock := d.Clock
	if clock == nil {
		clock = SystemClock
	}
	return &Service{
		orders:       d.Orders,
		numbers:      d.Numbers,
		audit:        d.Audit,
		events:       d.Events,
		returnWindow: d.ReturnWindow,
		clock:        clock,
	}
}

func (s *Service) Now() time.Time { return s.clock.Now() }

// ---------------------------------------------------------------- Đặt hàng

// PlaceOrderLine là một dòng hàng khách muốn mua.
//
// Mọi con số ở đây do bên gọi (checkout) TRUYỀN XUỐNG, không phải module
// này đi tra: giá và tỷ lệ hoa hồng phải là giá trị khách đã NHÌN THẤY và
// đồng ý, không phải giá trị tại thời điểm ghi database.
type PlaceOrderLine struct {
	OfferID  ids.ID
	SKUID    ids.ID
	SellerID ids.ID

	ProductName        string
	VariantDescription string
	UnitPrice          money.Money
	Quantity           int

	CommissionRate types.BasisPoints

	AttributedCreatorID ids.ID
	AttributedContentID ids.ID

	// Adjustments đã được PHÂN BỔ về từng dòng ở tầng trên.
	//
	// Phân bổ tại đây chứ không giữ một khoản giảm ở mức đơn: khách trả
	// một món thì hoàn tiền đọc trực tiếp phần giảm của món đó, không phải
	// tính lại tỷ lệ.
	Adjustments []domain.Adjustment
}

// PlaceOrderInput là dữ liệu đặt một đơn hàng.
type PlaceOrderInput struct {
	CustomerID ids.ID
	GuestEmail string
	GuestPhone string

	ShippingAddress domain.Address
	BillingAddress  domain.Address

	Currency       money.Currency
	ShippingFee    money.Money
	DiscountAmount money.Money
	TaxAmount      money.Money

	Lines []PlaceOrderLine

	// IdempotencyKey là BẮT BUỘC (quy tắc 5).
	IdempotencyKey string

	// SourceCheckoutID là phiên thanh toán sinh ra đơn.
	//
	// Rỗng với đơn KHÔNG đến từ phiên nào — đơn tạo bằng đường quản trị.
	// Khi có giá trị, nó cưỡng chế bất biến "một phiên sinh tối đa một
	// đơn" qua chỉ mục UNIQUE — xem migrations/000029.
	SourceCheckoutID ids.ID

	// PaymentMethod là cách khách chọn để trả tiền, đóng băng vào đơn.
	PaymentMethod domain.PaymentMethod
}

// PlaceOrderResult là kết quả đặt hàng.
type PlaceOrderResult struct {
	Order *domain.Order

	// Replayed cho biết đây là kết quả của một lần gọi TRƯỚC ĐÓ.
	//
	// Bên gọi cần biết để không gửi email xác nhận lần thứ hai — idempotent
	// nghĩa là không tạo đơn mới, nhưng tác dụng phụ thì vẫn lặp nếu không
	// kiểm tra cờ này.
	Replayed bool
}

// PlaceOrder tạo đơn hàng từ giỏ đã chốt.
//
// BA VIỆC trong một thao tác:
//
//  1. ĐÓNG BĂNG mọi con số vào dòng hàng (nguyên tắc P9)
//  2. TÁCH thành đơn vị công việc theo nguồn hàng (ADR-0007)
//  3. Ghi cả hai trong MỘT giao dịch
//
// IDEMPOTENT theo IdempotencyKey (quy tắc 5): khách bấm "Đặt hàng" hai
// lần, hoặc client thử lại sau timeout, đều nhận CÙNG một đơn. Hai đơn cho
// một lần mua nghĩa là khách bị trừ tiền hai lần và phải khiếu nại.
//
// Kiểm tra khóa TRƯỚC khi tạo chỉ bắt được phần lớn trường hợp — hai
// request song song vẫn có thể cùng qua cửa. Ràng buộc UNIQUE ở database
// bắt nốt phần còn lại, và nhánh ErrDuplicateOrder bên dưới xử lý nó.
func (s *Service) PlaceOrder(ctx context.Context, in PlaceOrderInput) (*PlaceOrderResult, error) {
	if in.IdempotencyKey == "" {
		return nil, domain.ErrMissingIdempKey
	}

	if existing, err := s.orders.FindByIdempotencyKey(ctx, in.IdempotencyKey); err == nil {
		return s.replay(ctx, existing)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	// Phiên thanh toán này đã sinh đơn rồi thì trả lại chính đơn đó, dù
	// khóa idempotency lần này khác. Cửa kiểm SỚM cho đường tuần tự; cuộc
	// đua thật sự do chỉ mục UNIQUE bên dưới chặn.
	if !in.SourceCheckoutID.IsZero() {
		existing, err := s.orders.FindBySourceCheckout(ctx, in.SourceCheckoutID)
		if err == nil {
			return s.replay(ctx, existing)
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}

	now := s.clock.Now()

	lines := make([]*domain.Line, 0, len(in.Lines))
	for i, src := range in.Lines {
		l, err := domain.NewLine(domain.NewLineParams{
			OfferID:             src.OfferID,
			SKUID:               src.SKUID,
			SellerID:            src.SellerID,
			ProductName:         src.ProductName,
			VariantDescription:  src.VariantDescription,
			UnitPrice:           src.UnitPrice,
			Quantity:            src.Quantity,
			CommissionRate:      src.CommissionRate,
			AttributedCreatorID: src.AttributedCreatorID,
			AttributedContentID: src.AttributedContentID,
			Now:                 now,
		})
		if err != nil {
			return nil, fmt.Errorf("order: dòng hàng %d: %w", i+1, err)
		}
		for _, a := range src.Adjustments {
			if err := l.AddAdjustment(a, now); err != nil {
				return nil, fmt.Errorf("order: dòng hàng %d: %w", i+1, err)
			}
		}
		lines = append(lines, l)
	}

	number, err := s.numbers.NextOrderNumber(ctx)
	if err != nil {
		return nil, err
	}

	o, err := domain.NewOrder(domain.NewOrderParams{
		OrderNumber:      number,
		CustomerID:       in.CustomerID,
		GuestEmail:       in.GuestEmail,
		GuestPhone:       in.GuestPhone,
		ShippingAddress:  in.ShippingAddress,
		BillingAddress:   in.BillingAddress,
		Currency:         in.Currency,
		ShippingFee:      in.ShippingFee,
		DiscountAmount:   in.DiscountAmount,
		TaxAmount:        in.TaxAmount,
		Lines:            lines,
		IdempotencyKey:   in.IdempotencyKey,
		SourceCheckoutID: in.SourceCheckoutID,
		PaymentMethod:    in.PaymentMethod,
		Now:              now,
	})
	if err != nil {
		return nil, err
	}

	// KHÔNG tách đơn ở đây: đơn thực hiện thuộc module fulfillment, được
	// tạo khi module đó nghe event `checkout.completed`.
	//
	// Đặt việc tách ở đây sẽ buộc order phụ thuộc fulfillment, và tạo
	// phụ thuộc vòng vì fulfillment đã trỏ tới order qua order_id.
	if err := s.orders.Save(ctx, o); err != nil {
		// Hai request song song cùng qua được cửa kiểm tra ở trên; ràng
		// buộc UNIQUE chặn cái thứ hai. Đây KHÔNG phải lỗi để báo cho
		// khách — khách đã đặt hàng thành công.
		if errors.Is(err, domain.ErrDuplicateOrder) {
			existing, findErr := s.orders.FindByIdempotencyKey(ctx, in.IdempotencyKey)
			if findErr != nil {
				return nil, err
			}
			return s.replay(ctx, existing)
		}

		// Thua cuộc đua "một phiên một đơn". Khách KHÔNG được thấy lỗi:
		// đơn đã tồn tại và đó chính là đơn của họ.
		if errors.Is(err, domain.ErrCheckoutAlreadyOrdered) {
			existing, findErr := s.orders.FindBySourceCheckout(ctx, in.SourceCheckoutID)
			if findErr != nil {
				return nil, err
			}
			return s.replay(ctx, existing)
		}
		return nil, err
	}

	return &PlaceOrderResult{Order: o}, nil
}

// replay trả kết quả của lần đặt hàng trước đó.
func (s *Service) replay(_ context.Context, o *domain.Order) (*PlaceOrderResult, error) {
	return &PlaceOrderResult{Order: o, Replayed: true}, nil
}

// ---------------------------------------------------------------- Đọc

func (s *Service) GetOrder(ctx context.Context, id ids.ID) (*domain.Order, error) {
	return s.orders.FindByID(ctx, id)
}

func (s *Service) GetOrderByNumber(ctx context.Context, number string) (*domain.Order, error) {
	return s.orders.FindByOrderNumber(ctx, number)
}

// ListCustomerOrders trả lịch sử đơn của một khách.
//
// `moc` nil nghĩa là đọc từ đầu; khác nil là đọc tiếp sau bản ghi đó.
//
// `status` rỗng nghĩa là mọi trạng thái. Chuỗi không hợp lệ trả
// ErrInvalidStatusFilter — KHÔNG lặng lẽ trả danh sách rỗng, vì rỗng trông
// giống "khách chưa có đơn nào" chứ không giống "bạn gõ sai".
func (s *Service) ListCustomerOrders(
	ctx context.Context, customerID ids.ID, status domain.Status,
	limit int, cursor *domain.Cursor,
) ([]*domain.Order, error) {
	if status != "" && !status.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidStatusFilter, status)
	}
	return s.orders.ListByCustomer(ctx, customerID, status, limit, cursor)
}

// ErrInvalidStatusFilter khi bộ lọc `status` nằm ngoài tập đã khai.
var ErrInvalidStatusFilter = errors.New("order: trạng thái lọc không hợp lệ")

// ---------------------------------------------------------------- Khách hàng

// MarkPaid ghi nhận đơn đã thanh toán.
func (s *Service) MarkPaid(ctx context.Context, orderID ids.ID) error {
	o, err := s.orders.FindByID(ctx, orderID)
	if err != nil {
		return err
	}
	now := s.clock.Now()
	if err := o.MarkPaid(now); err != nil {
		return err
	}

	// Trạng thái và event vào CÙNG một giao dịch.
	//
	// Đây là chỗ ADR-0018 dựa vào. `order.paid` là mốc DUY NHẤT nói "tiền
	// đã về", và hai việc treo trên nó đều là việc không được phép chạy
	// sớm: mở khóa cho nhà bán giao hàng, và chuyển khoản phải thu thành
	// tiền mặt trong sổ cái.
	//
	// Ghi rời sẽ để lại đúng khoảng trống nguy hiểm: đơn PAID mà không ai
	// biết, nên hàng không đi và tiền mặt không được ghi nhận — và không
	// tiến trình nào đi tìm, vì nhìn từ ngoài đơn trông đã xong.
	if s.events == nil {
		return s.orders.Update(ctx, o)
	}
	return s.orders.UpdateWithAudit(ctx, o, func(txCtx context.Context) error {
		return s.events.PublishOrderPaid(txCtx, OrderPaid{
			OrderID:       o.ID(),
			OrderNumber:   o.OrderNumber(),
			CustomerID:    o.CustomerID(),
			PaymentMethod: string(o.PaymentMethod()),
			// Số tiền THẬT SỰ về, không phải tổng còn lại sau khi hủy một phần:
			// ý định thanh toán đóng băng con số lúc đặt.
			Total:    o.PlacedTotal(),
			Currency: string(o.Currency()),
			PaidAt:   now,
			Refunds:  o.RefundsOwedAtPayment(),
		})
	})
}

// CancelOrder hủy toàn bộ đơn theo yêu cầu của khách.
//
// Chặn nếu ĐÃ CÓ đơn thực hiện đóng gói xong (mục 6.1): từ đó trở đi việc
// hủy có chi phí thật và cần quy trình riêng.
// CancelOrder hủy toàn bộ đơn theo yêu cầu của khách.
//
// KHÔNG kiểm tra trạng thái đơn thực hiện ở đây: module này không đọc dữ
// liệu của fulfillment. Điều kiện "chưa gói nào đóng xong" (mục 6.1) do
// tầng điều phối kiểm tra trước khi gọi — nó là bên duy nhất thấy cả hai.
// ---------------------------------------------------------------- Quản trị

// ListOrders trả đơn theo bộ lọc, cho giao diện quản trị.
//
// KHÔNG giới hạn theo khách: nhân viên hỗ trợ tra đơn của bất kỳ ai. Việc
// chặn ai được gọi nằm ở tầng route, không có giới hạn tự nhiên ở đây.
func (s *Service) ListOrders(
	ctx context.Context, f domain.Filter,
) ([]*domain.Order, error) {
	return s.orders.List(ctx, f)
}

// ViewOrderInput là yêu cầu xem chi tiết đơn từ giao diện quản trị.
type ViewOrderInput struct {
	OrderID   ids.ID
	ActorID   string
	Reason    string
	RequestID string
}

// ViewOrderAsAdmin đọc chi tiết đơn VÀ ghi vết việc đọc.
//
// Đây là use case hiếm hoi ghi vết cho một thao tác CHỈ ĐỌC. Lý do ở
// admin-api.md mục 6: đọc trộm dữ liệu khách không để lại dấu vết nào khác,
// và cảnh báo "nhân viên xem nhiều hồ sơ trong thời gian ngắn" chỉ dựng
// được nếu mỗi lần đọc đều có bản ghi.
//
// Ghi vết TRƯỚC khi trả dữ liệu: nếu ghi sau và tiến trình chết giữa chừng,
// nhân viên đã thấy dữ liệu mà không có vết.
func (s *Service) ViewOrderAsAdmin(
	ctx context.Context, in ViewOrderInput,
) (*domain.Order, error) {
	if s.audit == nil {
		return nil, errors.New(
			"order: thiếu AuditRecorder — không được đọc dữ liệu khách khi " +
				"chưa có đường ghi vết")
	}
	if strings.TrimSpace(in.ActorID) == "" {
		return nil, errors.New("order: thiếu định danh người truy cập")
	}

	o, err := s.orders.FindByID(ctx, in.OrderID)
	if err != nil {
		return nil, err
	}

	// Ghi vết KHÔNG nằm trong giao dịch nào: đây là thao tác đọc, không có
	// thay đổi nghiệp vụ để gắn vào. Nếu ghi vết hỏng thì KHÔNG trả dữ
	// liệu — thà nhân viên phải thử lại còn hơn có một lần đọc không dấu.
	if err := s.audit.RecordOrderView(ctx, OrderViewRecord{
		OrderID:   in.OrderID,
		ActorID:   in.ActorID,
		Reason:    in.Reason,
		RequestID: in.RequestID,
	}); err != nil {
		return nil, err
	}

	return o, nil
}

// CancelOrderInput là yêu cầu hủy đơn từ giao diện quản trị.
type CancelOrderInput struct {
	OrderID   ids.ID
	ActorID   string
	Reason    string
	RequestID string
}

// CancelOrderAsAdmin hủy đơn VÀ ghi vết kiểm toán trong CÙNG giao dịch.
//
// Khác CancelOrder ở chỗ lý do được GHI LẠI. CancelOrder nhận `reason`
// nhưng bỏ qua nó — chấp nhận được với hủy tự động (hết hạn giữ hàng), vì
// khi đó lý do luôn là một; không chấp nhận được khi người thật hủy đơn của
// khách đã trả tiền.
func (s *Service) CancelOrderAsAdmin(
	ctx context.Context, in CancelOrderInput,
) (*domain.Order, error) {
	if s.audit == nil {
		return nil, errors.New(
			"order: thiếu AuditRecorder — hủy đơn là thao tác nhạy cảm")
	}
	if strings.TrimSpace(in.ActorID) == "" {
		return nil, errors.New("order: thiếu định danh người thực hiện")
	}

	o, err := s.orders.FindByID(ctx, in.OrderID)
	if err != nil {
		return nil, err
	}
	cancellations, err := o.CancelAllLines("", s.clock.Now())
	if err != nil {
		return nil, err
	}

	err = s.orders.UpdateWithAudit(ctx, o, func(txCtx context.Context) error {
		if err := s.audit.RecordOrderCancellation(txCtx, OrderCancelRecord{
			OrderID:     in.OrderID,
			OrderNumber: o.OrderNumber(),
			ActorID:     in.ActorID,
			Reason:      in.Reason,
			RequestID:   in.RequestID,
		}); err != nil {
			return err
		}
		return s.publishOrderCancelled(txCtx, o, in.Reason, cancellations)
	})
	if err != nil {
		return nil, err
	}

	return o, nil
}

func (s *Service) CancelOrder(ctx context.Context, orderID ids.ID, reason string) error {
	_, err := s.CancelOwnOrder(ctx, orderID, reason)
	return err
}

// CancelOwnOrder hủy đơn theo yêu cầu của CHÍNH KHÁCH HÀNG.
//
// Khác CancelOrderAsAdmin ở hai điểm:
//
//   - KHÔNG ghi audit log. Nhật ký thao tác dành cho hành động của nhân
//     viên (ADR-0011); khách hủy đơn của mình không phải thứ cần giám sát.
//   - Lý do được LƯU VÀO ĐƠN thay vì vào nhật ký, vì đây là dữ liệu nghiệp
//     vụ: "giao quá chậm" và "tìm được giá tốt hơn" dẫn tới hai hành động
//     khác nhau của nền tảng.
//
// Bên gọi PHẢI kiểm tra quyền sở hữu TRƯỚC. Hàm này không biết ai đang gọi
// — truyền vào một mã đơn bất kỳ là hủy được đơn đó.
func (s *Service) CancelOwnOrder(
	ctx context.Context, orderID ids.ID, reason string,
) (*domain.Order, error) {
	o, err := s.orders.FindByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	cancellations, err := o.CancelAllLines(reason, s.clock.Now())
	if err != nil {
		return nil, err
	}

	// Trạng thái và event vào CÙNG một giao dịch.
	//
	// Ghi rời sẽ để lại đơn CANCELLED mà hàng không bao giờ được nhả —
	// đúng lỗ hổng mà event này sinh ra để bịt, chỉ khác là nó lặng lẽ
	// hơn vì đơn nhìn từ ngoài trông đã hủy xong.
	if s.events == nil {
		if err := s.orders.Update(ctx, o); err != nil {
			return nil, err
		}
		return o, nil
	}
	if err := s.orders.UpdateWithAudit(ctx, o, func(txCtx context.Context) error {
		return s.publishOrderCancelled(txCtx, o, reason, cancellations)
	}); err != nil {
		return nil, err
	}
	return o, nil
}

// publishOrderCancelled phát `order.cancelled` bằng giao dịch của kho lưu trữ.
//
// Bên gọi PHẢI đang ở trong giao dịch đó. Không có bộ phát (test không
// quan tâm tới event) thì bỏ qua — nhưng ở production thiếu nó nghĩa là
// hàng không bao giờ được nhả.
func (s *Service) publishOrderCancelled(
	ctx context.Context, o *domain.Order, reason string,
	cancellations []domain.LineCancellation,
) error {
	if s.events == nil {
		return nil
	}
	if err := s.events.PublishOrderCancelled(ctx, OrderCancelled{
		OrderID:     o.ID(),
		OrderNumber: o.OrderNumber(),
		Reason:      reason,
		CancelledAt: s.clock.Now(),
	}); err != nil {
		return err
	}

	// Phần TIỀN đi bằng `order.line_cancelled`, cùng event với khi nhà bán hủy
	// gói: payment chỉ có MỘT đường đảo doanh thu và mở yêu cầu hoàn tiền.
	//
	// Đơn không đến từ phiên thanh toán nào thì không có bút toán doanh thu
	// để đảo — `checkout.completed` là thứ ghi nó.
	if o.SourceCheckoutID().IsZero() {
		return nil
	}
	return s.publishLinesCancelled(ctx, o, cancellations)
}

func (s *Service) publishLinesCancelled(
	ctx context.Context, o *domain.Order, cancellations []domain.LineCancellation,
) error {
	for _, c := range cancellations {
		if err := s.events.PublishLinesCancelled(ctx, LinesCancelled{
			OrderID: o.ID(), OrderNumber: o.OrderNumber(), LineCancellation: c,
		}); err != nil {
			return err
		}
	}
	return nil
}

// ApplyFulfillmentProgress tính lại trạng thái tổng hợp từ tiến độ các
// nguồn hàng.
//
// QUY TẮC 7: trạng thái đơn được SUY RA từ đơn thực hiện, không tự đặt.
// Gọi bởi bên nhận event từ module fulfillment — module này KHÔNG hỏi
// ngược, vì hỏi ngược tạo phụ thuộc vòng (ADR-0007).
func (s *Service) ApplyFulfillmentProgress(
	ctx context.Context, orderID ids.ID, progress []domain.FulfillmentProgress,
) error {
	o, err := s.orders.FindByID(ctx, orderID)
	if err != nil {
		return err
	}
	now := s.clock.Now()

	// Hủy DÒNG trước, tính trạng thái và thu COD sau: cả hai việc sau đọc
	// tổng tiền và số dòng còn hiệu lực.
	var cancellations []domain.LineCancellation
	for _, p := range progress {
		if !p.Cancelled {
			continue
		}
		if c, ok := o.CancelUnfulfilledLines(p.LineIDs, now); ok {
			cancellations = append(cancellations, c)
		}
	}

	changed := o.RecalculateStatus(progress, now)

	// COD: TIỀN VỀ LÚC GIAO.
	//
	// ADR-0018 nói rõ điều này nhưng không chỉ định ai ghi nhận, và không
	// đường nào ở production làm việc đó: `MarkOrderPaid` chỉ được gọi từ
	// webhook của cổng thanh toán, thứ COD không có. Hệ quả đo được trên
	// sổ cái: 0 bút toán THU TIỀN trong toàn bộ hệ thống, nên khoản phải
	// thu của mọi đơn COD sẽ tồn vĩnh viễn và nhà bán không được quyết
	// toán.
	//
	// Ghi Ở ĐÂY vì đây là chỗ DUY NHẤT biết đơn vừa giao xong: module này
	// nghe `fulfillment.progress_changed` và tự tính trạng thái tổng hợp.
	// Hỏi ngược fulfillment sẽ tạo phụ thuộc vòng (ADR-0007).
	collected := false
	if o.PaymentMethod().CollectOnDelivery() {
		ok, err := o.RecordCODPayment(now)
		switch {
		case errors.Is(err, domain.ErrNotYetDelivered):
			// Chưa giao trọn đơn — bình thường, không phải lỗi.
		case err != nil:
			return err
		default:
			collected = ok
		}
	}

	if !changed && !collected && len(cancellations) == 0 {
		return nil
	}

	// Không có gì để phát thì ghi thẳng.
	if s.events == nil || (!collected && len(cancellations) == 0) {
		return s.orders.Update(ctx, o)
	}

	// Dòng hủy, mốc thu tiền và event vào CÙNG một giao dịch — cùng lý do
	// như `MarkPaid`: ghi rời sẽ để lại đơn đã đổi mà sổ cái không biết, và
	// không tiến trình nào đi tìm.
	return s.orders.UpdateWithAudit(ctx, o, func(txCtx context.Context) error {
		if err := s.publishLinesCancelled(txCtx, o, cancellations); err != nil {
			return err
		}
		if !collected {
			return nil
		}
		return s.events.PublishOrderPaid(txCtx, OrderPaid{
			OrderID:       o.ID(),
			OrderNumber:   o.OrderNumber(),
			CustomerID:    o.CustomerID(),
			PaymentMethod: string(o.PaymentMethod()),
			Total:         o.Total(),
			Currency:      string(o.Currency()),
			PaidAt:        now,
		})
	})
}
