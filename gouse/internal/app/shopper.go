package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/fashion-commerce/platform/internal/modules/customer"
	"github.com/fashion-commerce/platform/internal/modules/notification"
	"github.com/fashion-commerce/platform/internal/platform/httpserver"
)

// customerResolver đổi định danh TÀI KHOẢN lấy định danh KHÁCH HÀNG.
//
// # Vì sao cầu nối này phải nằm ở đây
//
// httpserver.CustomerResolver do platform khai báo, module customer cài
// đặt — nhưng platform KHÔNG được import module nghiệp vụ nào (quy tắc R3
// của archcheck), nên hai đầu không tự gặp nhau được.
//
// cmd/api là điểm nối duy nhất biết cả hai. Cùng mẫu với TokenVerifier.
type customerResolver struct{ api customer.API }

var _ httpserver.CustomerResolver = (*customerResolver)(nil)

// customerFrom dựng resolver, hoặc nil khi chưa có module customer.
//
// nil là chấp nhận được ở mọi nơi dùng nó: khi đó khách đăng nhập bị coi
// như vãng lai — mất tính liên tục giữa các thiết bị, nhưng không ai bị
// chặn khỏi việc mua hàng.
func customerFrom(api customer.API) httpserver.CustomerResolver {
	if api == nil {
		return nil
	}
	return &customerResolver{api: api}
}

// CustomerIDForUser trả hồ sơ khách hàng của một tài khoản.
//
// KHÔNG có hồ sơ là trạng thái HỢP LỆ, không phải lỗi: nhân viên vận hành
// có tài khoản nhưng chưa bao giờ mua gì. Trả chuỗi rỗng thì họ được coi
// như khách vãng lai và vẫn mua hàng được.
//
// Biến lỗi này thành lỗi thật nghĩa là mọi nhân viên đăng nhập đều không
// thêm được món nào vào giỏ.
func (r *customerResolver) CustomerIDForUser(
	ctx context.Context, userID string,
) (string, error) {
	view, err := r.api.GetCustomerByUserID(ctx, userID)
	if errors.Is(err, customer.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return view.ID, nil
}

// Hạn mức đăng ký: 5 lần mỗi 10 phút cho mỗi IP.
//
// Đủ rộng cho người thật gõ sai vài lần, đủ hẹp để dò danh sách email trở
// nên vô nghĩa: 5 lần/10 phút là 720 email một ngày từ một máy.
const (
	registerLimit  = 5
	registerWindow = 10 * time.Minute

	// loginLimit là số lần đăng nhập HỎNG cho phép trên MỘT địa chỉ IP.
	//
	// Hạn mức này KHÔNG phải để chặn dò mật khẩu một tài khoản — việc đó
	// `identity.MaxFailedAttempts` (5 lượt, khóa 15 phút) đã làm, và làm
	// đúng chỗ hơn vì nó theo tài khoản chứ không theo đường mạng.
	//
	// Nó bịt lỗ mà khóa tài khoản KHÔNG thấy: RẢI MẬT KHẨU. Kẻ tấn công lấy
	// một mật khẩu phổ biến rồi thử lên hàng nghìn email khác nhau — mỗi
	// tài khoản chỉ sai ĐÚNG MỘT LẦN nên không tài khoản nào bị khóa, trong
	// khi vẫn mở được mọi tài khoản đặt mật khẩu yếu.
	//
	// Vì thế hạn mức đặt ở mức cao hơn hẳn sinh hoạt bình thường chứ không
	// sát nút: một văn phòng sau NAT dùng chung có thể gõ sai vài chục lượt
	// một buổi sáng mà không có gì bất thường, còn kẻ rải mật khẩu cần
	// hàng nghìn lượt mới có kết quả.
	loginLimit  = 30
	loginWindow = 10 * time.Minute
)

// registerShoppingRoutes nối giỏ hàng và phiên thanh toán.
//
// # Vì sao hai module này dùng chung một chuỗi middleware
//
// Cả hai trả lời cùng một câu hỏi trước mọi việc khác: "ai đang mua?".
// Chuỗi ở đây trả lời câu đó một lần:
//
//	OptionalAuth   → nhận diện nếu có token, KHÔNG chặn nếu không
//	ResolveShopper → đổi user_id lấy customer_id, cấp phiên cho khách vãng lai
//
// OptionalAuth chứ không phải Auth là điểm quyết định: khách VÃNG LAI phải
// mua được (mvp.md mục 4). Dùng Auth ở đây là chặn mọi khách chưa đăng ký
// khỏi việc thêm hàng vào giỏ.
func registerShoppingRoutes(mux *http.ServeMux, log *slog.Logger, m Modules) {
	if m.cart == nil && m.checkout == nil && m.order == nil && m.customer == nil {
		return
	}

	// resolver nil là chấp nhận được: khi đó khách đăng nhập bị coi như
	// vãng lai và giỏ gắn với cookie phiên. Mất tính liên tục giữa các
	// thiết bị, nhưng không ai bị chặn khỏi việc mua hàng.
	resolver := customerFrom(m.customer)

	shopper := func(inner *http.ServeMux, extra ...httpserver.Middleware) http.Handler {
		chain := []httpserver.Middleware{httpserver.ResolveShopper(resolver)}
		if m.identity != nil {
			// OptionalAuth phải đứng TRƯỚC ResolveShopper: ResolveShopper
			// đọc AuthContext do nó đặt vào. Đảo thứ tự thì mọi khách đăng
			// nhập lặng lẽ bị coi là vãng lai — hỏng mà không báo lỗi.
			chain = append([]httpserver.Middleware{
				httpserver.OptionalAuth(m.identity),
			}, chain...)
		}
		return httpserver.Chain(inner, append(chain, extra...)...)
	}

	if m.cart != nil {
		cartMux := http.NewServeMux()
		m.cart.RegisterRoutes(cartMux, log)

		// GET không cần Idempotency-Key và middleware cũng chỉ áp cho
		// POST/PATCH, nên một chuỗi phục vụ được cả bốn đường.
		h := shopper(cartMux, httpserver.RequireIdempotencyKey())
		mux.Handle("GET /api/v1/cart", h)
		mux.Handle("POST /api/v1/cart/items", h)
		mux.Handle("PATCH /api/v1/cart/items/{cart_item_id}", h)
		mux.Handle("DELETE /api/v1/cart/items/{cart_item_id}", h)

		// Gộp giỏ vãng lai vào giỏ tài khoản, gọi NGAY SAU khi đăng nhập.
		mux.Handle("POST /api/v1/cart/merge", h)
	}

	if m.checkout != nil {
		checkoutMux := http.NewServeMux()
		m.checkout.RegisterRoutes(checkoutMux, log)

		// Idempotency-Key BẮT BUỘC cho mọi đường ghi ở đây. Đường quan
		// trọng nhất là `complete`: bấm hai lần không được tạo hai đơn.
		h := shopper(checkoutMux, httpserver.RequireIdempotencyKey())
		mux.Handle("POST /api/v1/checkout", h)
		mux.Handle("GET /api/v1/checkout/{checkout_id}", h)
		mux.Handle("PATCH /api/v1/checkout/{checkout_id}/shipping-address", h)
		mux.Handle("PATCH /api/v1/checkout/{checkout_id}/shipping-method", h)
		mux.Handle("POST /api/v1/checkout/{checkout_id}/coupon", h)
		mux.Handle("DELETE /api/v1/checkout/{checkout_id}/coupon", h)
		mux.Handle("POST /api/v1/checkout/{checkout_id}/complete", h)

		// `POST /api/v1/orders` do module CHECKOUT phục vụ, không phải
		// module order: nó phải đọc phiên thanh toán, mà order không được
		// gọi checkout (ADR-0007). Xem chú thích ở checkout Register.
		mux.Handle("POST /api/v1/orders", h)
	}

	if m.customer != nil {
		// Đăng ký là endpoint CÔNG KHAI: người đăng ký chưa có tài khoản,
		// nên không thể yêu cầu đăng nhập.
		//
		// GIỚI HẠN TẦN SUẤT là bắt buộc, không phải tùy chọn. Endpoint này
		// CỐ Ý trả "email đã được dùng" (người dùng thật cần biết vì sao
		// không đăng ký được), nên nó trả lời được câu "email này có tài
		// khoản chưa" — không giới hạn thì nó là công cụ dò danh sách email.
		// identity/public.go ghi rõ ràng buộc này.
		publicMux := http.NewServeMux()
		m.customer.RegisterPublicRoutes(publicMux, log)
		mux.Handle("POST /api/v1/auth/register", httpserver.Chain(
			publicMux,
			httpserver.RateLimit(registerLimit, registerWindow),
			httpserver.RequireIdempotencyKey(),
		))

		// Xác minh email (P3-15) — CÙNG mux, KHÁC chuỗi middleware.
		//
		// Có giới hạn tần suất: endpoint nhận token từ bên ngoài, và không
		// giới hạn thì nó là chỗ dò token bằng vét cạn.
		//
		// KHÔNG có `RequireIdempotencyKey`: người bấm liên kết trong hộp
		// thư đang ở trình duyệt, không phải một client tự sinh khóa. Bắt
		// có khóa ở đây là chặn đúng người mà bước này tồn tại để giúp.
		// Token vốn đã DÙNG MỘT LẦN, nên gửi trùng không tạo tác dụng phụ.
		mux.Handle("POST /api/v1/auth/verify-email", httpserver.Chain(
			publicMux,
			httpserver.RateLimit(registerLimit, registerWindow),
		))

		// GỬI LẠI liên kết — CẦN đăng nhập.
		//
		// Khác `verify-email` ở đúng một điểm: đường kia nhận TOKEN, thứ
		// bản thân nó đã là bằng chứng. Đường này nếu nhận EMAIL thì trở
		// thành công cụ dò danh sách email — phản hồi khác nhau đã đủ nói
		// "địa chỉ này có tài khoản chưa". Lấy danh tính từ token đăng
		// nhập thì không có gì để dò.
		//
		// Vẫn giữ giới hạn tần suất: một tài khoản bấm liên tục là gửi thư
		// rác vào hộp thư của chính chủ.
		mux.Handle("POST /api/v1/auth/verify-email/resend", httpserver.Chain(
			publicMux,
			httpserver.RateLimit(registerLimit, registerWindow),
			httpserver.Auth(m.identity),
		))

		accountMux := http.NewServeMux()
		m.customer.RegisterRoutes(accountMux, log)

		h := shopper(accountMux, httpserver.RequireIdempotencyKey())
		mux.Handle("GET /api/v1/me", h)
		mux.Handle("PATCH /api/v1/me", h)
		mux.Handle("GET /api/v1/me/addresses", h)
		mux.Handle("POST /api/v1/me/addresses", h)
		mux.Handle("GET /api/v1/me/wishlist", h)
		mux.Handle("POST /api/v1/me/wishlist", h)
		mux.Handle("DELETE /api/v1/me/wishlist/{product_id}", h)
	}

	if m.order != nil {
		orderMux := http.NewServeMux()
		m.order.RegisterCustomerRoutes(orderMux, log)

		// GET không cần khóa; middleware chỉ áp cho POST/PATCH nên một
		// chuỗi phục vụ được cả ba đường.
		h := shopper(orderMux, httpserver.RequireIdempotencyKey())
		mux.Handle("GET /api/v1/orders", h)
		mux.Handle("GET /api/v1/orders/{order_id}", h)
		mux.Handle("POST /api/v1/orders/{order_id}/cancel", h)
	}

	// Lô giao do module FULFILLMENT phục vụ, dù đường dẫn thuộc khái niệm
	// "đơn hàng": order không được gọi fulfillment (fulfillment đã phụ
	// thuộc order — ADR-0007). Route đi theo NĂNG LỰC.
	//
	// Cần cả order để hỏi quyền xem: quy tắc đó thuộc module order, và
	// fulfillment hỏi thay vì cài lại.
	if m.fulfillment != nil && m.order != nil {
		shipMux := http.NewServeMux()
		m.fulfillment.RegisterCustomerRoutes(shipMux, m.order, log)
		mux.Handle("GET /api/v1/orders/{order_id}/shipments", shopper(shipMux))
	}

	// Trả hàng, cùng lý lẽ với lô giao: đường dẫn thuộc khái niệm "đơn
	// hàng" nhưng năng lực thuộc module returns, và nó hỏi order về quyền
	// xem thay vì cài lại quy tắc ấy.
	if m.returns != nil && m.order != nil {
		retMux := http.NewServeMux()
		m.returns.RegisterCustomerRoutes(retMux, m.order, log)

		h := shopper(retMux, httpserver.RequireIdempotencyKey())
		mux.Handle("GET /api/v1/orders/{order_id}/returns", h)
		mux.Handle("POST /api/v1/orders/{order_id}/returns", h)
	}
}

// isBadLogin cho biết một phản hồi đăng nhập có tính là lượt hỏng không.
//
// 401 là sai email hoặc sai mật khẩu — đúng thứ cần đếm.
//
// 400 (thân request sai định dạng) KHÔNG tính: nó là lỗi của client chứ
// không phải một lượt đoán, và tính nó vào thì một giao diện lỗi tự khóa
// người dùng của chính nó.
func isBadLogin(status int) bool {
	return status == http.StatusUnauthorized
}

// sendEmailVerification nối customer tới module notification.
//
// Adapter nằm ở đây vì module customer KHÔNG import notification: nó chỉ
// khai một cổng hẹp với đúng một hàm. Chiều phụ thuộc giữ nguyên, và bản
// giả trong test không phải cài cả `notification.API`.
type sendEmailVerification struct{ api notification.API }

var _ customer.NotifierPort = (*sendEmailVerification)(nil)

func (g *sendEmailVerification) SendEmailVerification(
	ctx context.Context, v customer.EmailVerification,
) error {
	if g.api == nil {
		return customer.ErrNotificationNotWired
	}

	// TRANSACTIONAL, không phải MARKETING: khách KHÔNG tắt được thư này,
	// vì không nhận được nó nghĩa là không gộp được lịch sử mua hàng của
	// chính mình. Nhầm hai loại là vi phạm pháp luật ở nhiều thị trường.
	return g.api.Send(ctx, notification.SendRequest{
		Channel:    "EMAIL",
		Category:   "TRANSACTIONAL",
		Template:   notification.TemplateVerifyEmail,
		Recipient:  v.Email,
		CustomerID: v.CustomerID,
		Subject:    "Xác minh địa chỉ email của bạn",

		// Token đi vào THÂN thư và không đi đâu khác. Nó KHÔNG được ghi
		// log: database chỉ giữ bản băm, nên một dòng log lộ ra là mất
		// toàn bộ giá trị của việc băm.
		Body: "Nhấn vào liên kết để xác minh email và xem lại lịch sử đơn " +
			"hàng của bạn:\n\n" + v.Token + "\n\nLiên kết có hiệu lực 24 giờ.",

		ReferenceType: "user",
		ReferenceID:   v.UserID,
	})
}
