package notification

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/fashion-commerce/platform/internal/modules/notification/domain"
	"github.com/fashion-commerce/platform/internal/platform/eventbus"
)

// NotifyOnOrderEvents gửi email giao dịch khi đơn hàng có thay đổi.
//
// # Đây là bên nhận thuần túy
//
// Nó KHÔNG gọi module nghiệp vụ nào — mọi dữ liệu để soạn email đến từ
// payload event. Đó là ràng buộc quan trọng nhất của module notification:
// phụ thuộc toàn hệ thống thì một module lỗi sẽ làm hỏng việc gửi mọi loại
// thông báo, kể cả mã OTP.
//
// # Hai event, bốn loại email
//
//	checkout.completed            → xác nhận đơn hàng
//	fulfillment.progress_changed  → đã gửi / đã giao / đã hủy
//
// KHÔNG có event `order.placed` để nghe: đơn hàng chỉ ra đời từ một phiên
// thanh toán hoàn tất, nên `checkout.completed` CHÍNH LÀ nó — và nó mang
// đủ email lẫn tên sản phẩm, thứ một event riêng cho đơn sẽ phải gọi ngược
// lại mới có. Hằng số `TypeOrderPlaced` từng tồn tại mà không ai phát; xóa
// 25/09/2026, xem P3-76.
type NotifyOnOrderEvents struct {
	module *Module
	log    *slog.Logger
}

// NewOrderNotifier tạo bên nhận gửi email về đơn hàng.
func NewOrderNotifier(m *Module, log *slog.Logger) *NotifyOnOrderEvents {
	if log == nil {
		log = slog.Default()
	}
	return &NotifyOnOrderEvents{module: m, log: log}
}

var _ eventbus.Handler = (*NotifyOnOrderEvents)(nil)

func (h *NotifyOnOrderEvents) Name() string {
	return "notification.notify_on_order_events"
}

// MaxEventVersion khai bên nhận này THEO KỊP phiên bản mới nhất của
// `checkout.completed` — con số nằm ngay dưới, không nhắc lại ở đây.
//
// Bên nhận này không đọc trường nào mà các phiên bản sau thêm vào. Nó vẫn
// phải khai vì ADR-0016 bắt MỌI bên nhận của một event nói rõ mình hiểu
// tới đâu: thiếu một khai báo là dispatcher HOÃN event cho TẤT CẢ. Đó là
// cái giá đã chấp nhận khi chọn cơ chế hoãn thay vì thả cho bên nhận đọc
// thiếu trường — nên mỗi lần nâng phiên bản, con số dưới đây phải đổi,
// còn đoạn văn này thì không.
func (h *NotifyOnOrderEvents) MaxEventVersion(eventType string) int {
	if eventType == eventbus.TypeCheckoutCompleted {
		return 9
	}
	if eventType == eventbus.TypeFulfillmentProgress {
		// v2 thêm `shipping_method`, v3 thêm `order_line_ids`; bên nhận này
		// không dùng, nhưng ADR-0016 bắt mọi bên nhận khai rõ hiểu tới đâu.
		return 3
	}
	return eventbus.DefaultMaxEventVersion
}

func (h *NotifyOnOrderEvents) EventTypes() []string {
	return []string{
		eventbus.TypeCheckoutCompleted,
		eventbus.TypeFulfillmentProgress,
	}
}

// orderPlacedPayload là phần dữ liệu cần từ event đặt hàng.
type orderPlacedPayload struct {
	OrderID     string `json:"order_id"`
	OrderNumber string `json:"order_number"`
	CustomerID  string `json:"customer_id"`
	GuestEmail  string `json:"guest_email"`
	Currency    string `json:"currency"`

	Reservations []struct {
		ProductName string `json:"product_name"`
		Quantity    int    `json:"quantity"`
		LineTotal   int64  `json:"line_total"`
	} `json:"reservations"`
}

// progressPayload là phần dữ liệu cần từ event tiến độ giao hàng.
type progressPayload struct {
	OrderID        string `json:"order_id"`
	FONumber       string `json:"fo_number"`
	NewStatus      string `json:"new_status"`
	TrackingNumber string `json:"tracking_number"`
	CustomerID     string `json:"customer_id"`
	Email          string `json:"email"`
}

func (h *NotifyOnOrderEvents) Handle(ctx context.Context, e eventbus.Event) error {
	switch e.Type {
	case eventbus.TypeCheckoutCompleted:
		return h.notifyOrderPlaced(ctx, e)
	case eventbus.TypeFulfillmentProgress:
		return h.notifyProgress(ctx, e)
	}
	return nil
}

// notifyOrderPlaced gửi email xác nhận đơn hàng.
//
// Đây là email QUAN TRỌNG NHẤT của hệ thống: nó là bằng chứng đầu tiên
// khách có rằng tiền của họ đã đổi lấy một cam kết.
func (h *NotifyOnOrderEvents) notifyOrderPlaced(
	ctx context.Context, e eventbus.Event,
) error {
	var p orderPlacedPayload
	if err := e.Unmarshal(&p); err != nil {
		return fmt.Errorf("đọc dữ liệu event đặt hàng: %w", err)
	}

	items := make([]domain.OrderItem, 0, len(p.Reservations))
	var total int64
	for _, r := range p.Reservations {
		items = append(items, domain.OrderItem{
			ProductName: r.ProductName,
			Quantity:    r.Quantity,
		})
		total += r.LineTotal
	}

	msg := domain.ComposeOrderConfirmed(domain.OrderInfo{
		OrderNumber: p.OrderNumber,
		Items:       items,
		Total:       total,
		Currency:    p.Currency,
	})

	return h.module.Send(ctx, SendRequest{
		EventID:  e.ID.String(),
		Channel:  ChannelEmail,
		Category: CategoryTransactional,
		Template: TemplateOrderConfirmed,

		// Khách vãng lai: email họ gõ ở ô thanh toán. Khách đã đăng ký
		// KHÔNG gõ ô đó, nên phải tra hồ sơ — xem `CustomerPort`.
		Recipient:  h.module.recipientEmail(ctx, p.GuestEmail, p.CustomerID),
		CustomerID: p.CustomerID,

		Subject:       msg.Subject,
		Body:          msg.Body,
		ReferenceType: "order",
		ReferenceID:   p.OrderID,
	})
}

// notifyProgress gửi email theo tiến độ giao hàng.
//
// CHỈ ba trạng thái sinh email. Gửi email cho MỌI bước (đã xác nhận, đang
// lấy hàng, đã đóng gói) là làm phiền khách — họ chỉ quan tâm ba mốc: hàng
// đã đi, hàng đã tới, hoặc hàng bị hủy.
func (h *NotifyOnOrderEvents) notifyProgress(
	ctx context.Context, e eventbus.Event,
) error {
	var p progressPayload
	if err := e.Unmarshal(&p); err != nil {
		return fmt.Errorf("đọc dữ liệu event tiến độ: %w", err)
	}

	var (
		template string
		msg      domain.Message
		info     = domain.OrderInfo{
			OrderNumber:    p.FONumber,
			FONumber:       p.FONumber,
			TrackingNumber: p.TrackingNumber,
		}
	)

	switch p.NewStatus {
	case "HANDED_OVER":
		template = TemplateOrderShipped
		msg = domain.ComposeOrderShipped(info)

	case "DELIVERED":
		template = TemplateOrderDelivered
		msg = domain.ComposeOrderDelivered(info)

	case "CANCELLED":
		template = TemplateOrderCancelled
		msg = domain.ComposeOrderCancelled(info, "")

	default:
		// Các bước còn lại là việc nội bộ của seller, khách không cần biết.
		return nil
	}

	return h.module.Send(ctx, SendRequest{
		EventID:  e.ID.String(),
		Channel:  ChannelEmail,
		Category: CategoryTransactional,
		Template: template,
		// Cùng lý do với thư xác nhận đơn: `p.Email` là email vãng lai
		// mà fulfillment chép lại từ `checkout.completed`, nên nó rỗng
		// với mọi khách đã đăng ký.
		Recipient:     h.module.recipientEmail(ctx, p.Email, p.CustomerID),
		CustomerID:    p.CustomerID,
		Subject:       msg.Subject,
		Body:          msg.Body,
		ReferenceType: "order",
		ReferenceID:   p.OrderID,
	})
}
