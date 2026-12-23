// Command worker xử lý tác vụ nền: job định kỳ, và sau này là phát event
// từ outbox.
//
// Dùng CHUNG codebase, phiên bản và database với cmd/api — chỉ khác điểm
// khởi chạy. Đây KHÔNG phải microservices.
//
// Tách tiến trình vì:
//   - Tác vụ nền nặng không được làm chậm request của khách
//   - Outbox publisher cần chạy liên tục, độc lập với lưu lượng HTTP
//   - Mở rộng quy mô độc lập với API
//
// Xem docs/09-operations/deployment.md mục 3.
package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/fashion-commerce/platform/internal/modules/affiliate"
	"github.com/fashion-commerce/platform/internal/modules/analytics"
	"github.com/fashion-commerce/platform/internal/modules/cart"
	"github.com/fashion-commerce/platform/internal/modules/catalog"
	"github.com/fashion-commerce/platform/internal/modules/checkout"
	"github.com/fashion-commerce/platform/internal/modules/customer"
	"github.com/fashion-commerce/platform/internal/modules/fulfillment"
	"github.com/fashion-commerce/platform/internal/modules/inventory"
	"github.com/fashion-commerce/platform/internal/modules/marketplace"
	"github.com/fashion-commerce/platform/internal/modules/notification"
	"github.com/fashion-commerce/platform/internal/modules/order"
	"github.com/fashion-commerce/platform/internal/modules/payment"
	"github.com/fashion-commerce/platform/internal/modules/pricing"
	"github.com/fashion-commerce/platform/internal/modules/product"
	"github.com/fashion-commerce/platform/internal/modules/promotion"
	"github.com/fashion-commerce/platform/internal/modules/recommendation"
	"github.com/fashion-commerce/platform/internal/modules/returns"
	"github.com/fashion-commerce/platform/internal/modules/seller"
	"github.com/fashion-commerce/platform/internal/modules/supplychain"
	"github.com/fashion-commerce/platform/internal/platform/config"
	"github.com/fashion-commerce/platform/internal/platform/database"
	"github.com/fashion-commerce/platform/internal/platform/eventbus"
	"github.com/fashion-commerce/platform/internal/platform/logger"
	"github.com/fashion-commerce/platform/internal/platform/metrics"
	"github.com/fashion-commerce/platform/internal/platform/opsconfig"
)

var version = "dev"

// Nhịp chạy các job định kỳ.
const (
	// expireReservationsInterval là nhịp dọn giữ hàng quá hạn.
	//
	// 30 giây theo khuyến nghị ở docs/04-modules/inventory.md mục 6.3.
	// Nhanh hơn thì tốn truy vấn vô ích; chậm hơn thì hàng nằm khóa lâu
	// sau khi khách đã bỏ checkout, và khách khác không mua được.
	expireReservationsInterval = 30 * time.Second

	// expireReservationsBatch giới hạn số bản ghi xử lý mỗi lượt.
	//
	// Xử lý theo lô để một đợt tồn đọng lớn không tạo ra giao dịch khổng
	// lồ giữ khóa lâu — lượt sau sẽ dọn tiếp phần còn lại.
	expireReservationsBatch = 200

	// expiredPendingAlert là ngưỡng cảnh báo (mục 13 của đặc tả).
	//
	// Con số vượt ngưỡng nghĩa là tốc độ dọn không theo kịp tốc độ hết
	// hạn, hoặc có bản ghi bị kẹt — cả hai đều dẫn tới hàng bị khóa dần.
	expiredPendingAlert = 100

	// expireCheckoutsInterval là nhịp dọn phiên thanh toán quá hạn.
	//
	// Chạy DÀY HƠN việc dọn reservation (30 giây) một chút không cần
	// thiết: hai job dọn hai đầu của cùng một sợi dây. Phiên hết hạn thì
	// reservation của nó cũng hết hạn, nên dù job này chậm thì job kia
	// vẫn nhả hàng đúng giờ.
	//
	// Việc dọn phiên chủ yếu để trạng thái phiên phản ánh đúng thực tế —
	// khách quay lại phải thấy "đã hết hạn", không phải "đang chờ thanh
	// toán" cho một phiên mà hàng đã bị nhả.
	expireCheckoutsInterval = 60 * time.Second

	expireCheckoutsBatch = 200

	// completeDeliveredInterval là nhịp chuyển đơn đã giao sang COMPLETED.
	//
	// THƯA (10 phút) vì nó chỉ chạy trên đơn đã giao QUÁ 7 NGÀY — không có
	// gì gấp. Chạy dày chỉ tạo truy vấn vô ích.
	completeDeliveredInterval = 10 * time.Minute

	completeDeliveredBatch = 200

	// createSettlementsInterval là nhịp tạo đợt đối soát.
	//
	// Một giờ chứ không phải một tuần: tài liệu nêu chu kỳ hàng tuần như
	// VÍ DỤ về nhịp chi trả, còn việc GOM có thể chạy dày hơn — đợt tạo
	// sớm thì nhà bán thấy sớm, và việc chi trả vẫn do người duyệt.
	//
	// Chạy dày cũng an toàn: mỗi bút toán chỉ vào được một đợt, cưỡng chế
	// bằng UNIQUE ở settlement_line.
	createSettlementsInterval = time.Hour

	// settlementPeriod là độ dài kỳ ghi trên đợt — chỉ để hiển thị.
	settlementPeriod = 7 * 24 * time.Hour

	reconcileBatch = 1000

	// reconcilePaymentsInterval là nhịp đối soát tiền đã thu với trạng thái
	// đơn.
	//
	// Năm phút: bất nhất ở đây nghĩa là khách đã trả tiền mà vẫn thấy đơn
	// chờ thanh toán, nên phát hiện muộn là để khách hoang mang lâu. Nhưng
	// nó không cần dày như outbox — đây là lưới AN TOÀN cho một đường đã
	// có xử lý đồng bộ, không phải đường chính.
	reconcilePaymentsInterval = 5 * time.Minute

	// reconcilePaymentsWindow là bề rộng cửa sổ soi lại.
	//
	// Một giờ, và có giới hạn CÓ CHỦ Ý: job quét lại toàn bộ lịch sử mỗi
	// lượt sẽ nặng dần theo tuổi hệ thống cho tới lúc tự thành sự cố. Một
	// giờ rộng gấp nhiều lần thời gian một bất nhất nên tồn tại — nếu nó
	// sống lâu hơn thế thì đã có người phải xử lý rồi.
	reconcilePaymentsWindow = time.Hour

	reconcilePaymentsBatch = 500

	// reconcileDeliveriesInterval là nhịp tìm gói hàng mất tin vận chuyển.
	//
	// Một giờ, thưa hơn hẳn đối soát thanh toán, vì đại lượng đo được tính
	// bằng NGÀY: ngưỡng mặc định là 168 giờ im lặng. Chạy dày hơn chỉ in
	// lại cùng một danh sách nhanh hơn — và một cảnh báo lặp lại mỗi năm
	// phút là cách chắc chắn nhất để người trực học cách bỏ qua nó.
	reconcileDeliveriesInterval = time.Hour

	// reconcileDeliveriesBatch chặn số dòng một lượt chạy in ra.
	//
	// Nhỏ hơn hẳn các batch khác, có chủ ý: mỗi dòng ở đây là một việc
	// cần NGƯỜI đi hỏi đơn vị vận chuyển, không phải một bản ghi được xử
	// lý tự động. Một sự cố kéo dài mà đổ ra hàng nghìn dòng thì không ai
	// xử lý nổi, và chỉ số gauge vẫn cho biết quy mô thật.
	reconcileDeliveriesBatch = 100

	// overduePendingIntents là mốc coi một ý định thanh toán là "quá hạn".
	//
	// 30 phút: rộng hơn hẳn mọi phiên thanh toán thật (TTL giữ hàng ngắn
	// hơn nhiều), nên thứ còn lại sau mốc này gần như chắc chắn sẽ không
	// bao giờ được trả.
	overduePendingIntents = 30 * time.Minute

	// finishStuckReturnsInterval là nhịp hoàn tất yêu cầu trả hàng hỏng giữa
	// chừng lúc nhà bán nhận hàng. Khách đang chờ tiền, nên không để lâu.
	finishStuckReturnsInterval = 5 * time.Minute

	// finishStuckReturnsAge chừa chỗ cho lượt ĐANG chạy ở API.
	finishStuckReturnsAge = 2 * time.Minute

	finishStuckReturnsBatch = 100

	// dispatchEventsInterval là nhịp phát domain event từ outbox.
	//
	// DÀY NHẤT trong các job: mỗi event chờ ở đây là một việc chưa xảy ra
	// mà lẽ ra đã phải xảy ra — tồn kho chưa chuyển sang Committed, email
	// xác nhận chưa gửi.
	//
	// 5 giây là điểm cân bằng: đủ nhanh để khách không thấy độ trễ, đủ thưa
	// để không tạo truy vấn vô ích khi hệ thống rảnh.
	dispatchEventsInterval = 5 * time.Second

	// heartbeatInterval là nhịp đập của bộ điều phối.
	//
	// KHÔNG liên quan tới nhịp của job nào: nó chỉ chứng minh vòng lặp
	// điều phối còn sống.
	heartbeatInterval = 5 * time.Second

	dispatchEventsBatch = 100

	// dispatchEventsMaxBatches là số lô tối đa VÉT trong một lượt job.
	//
	// # Vì sao cần vét, không chỉ chạy một lô rồi ngủ
	//
	// Chạy đúng một lô mỗi nhịp khóa tốc độ rút ở `lô / nhịp` — 100/5s =
	// 20 event/giây — BẤT KỂ hệ thống rảnh đến đâu. Đo 04/09 cho ra đúng
	// 20,0 event/giây, phẳng tuyệt đối, trong khi một lô chỉ tốn 182ms.
	// Tức là bộ phát chạy ở khoảng 3,6% năng lực của chính nó.
	//
	// Hệ quả không nằm ở con số mà ở thời gian phục hồi: một đợt bán dồn
	// 12.000 event cần ~10 phút mới phát hết. Suốt mười phút đó, hàng của
	// những đơn ĐÃ ĐẶT vẫn nằm ở Reserved — đúng thứ mà cảnh báo độ trễ
	// của chính job này gọi là "hàng đã bán có thể vẫn ở trạng thái đang
	// giữ".
	//
	// # Vì sao có TRẦN, không vét tới sạch
	//
	// Job này chạy trong goroutine riêng và không chồng lấn chính nó, nên
	// vét lâu không chặn job khác. Nhưng một lượt kéo dài vô hạn thì tín
	// hiệu dừng không tới được, và triển khai lại sẽ phải chờ.
	//
	// 50 lô = 5000 event mỗi lượt: đủ để một đợt dồn lớn rút hết trong vài
	// nhịp, vẫn kết thúc trong khoảng vài giây.
	dispatchEventsMaxBatches = 50

	// outboxLagAlert là ngưỡng cảnh báo độ trễ.
	//
	// Vượt ngưỡng nghĩa là bộ phát đã chết hoặc không theo kịp — và hệ quả
	// nghiêm trọng nhất là hàng đã bán vẫn nằm ở Reserved, nơi tiến trình
	// dọn có thể nhả nó và bán cho khách khác.
	outboxLagAlert = 60 * time.Second

	// computeMetricsInterval là nhịp tính lại chỉ số phân tích.
	//
	// THƯA NHẤT (5 phút) có chủ ý. Chỉ số là BẢN SAO ĐỌC, không phải nguồn
	// sự thật: "GMV hôm nay" trễ vài phút không ảnh hưởng tới ai, còn tính
	// lại mỗi giây là quét bảng sự kiện liên tục cho một con số hiển thị.
	//
	// Xem docs/04-modules/analytics.md mục 4.
	computeMetricsInterval = 5 * time.Minute

	// computeMonthlyMetricsInterval là nhịp tính lại chỉ số THEO THÁNG.
	//
	// Thưa gấp 12 lần nhịp giờ/ngày vì phép gom nặng gấp 30 lần: một
	// khoảng tháng quét tới 31 ngày event, một khoảng ngày quét một ngày.
	//
	// Con số tháng cũng đổi chậm: thêm một đơn vào tổng của 30 ngày không
	// làm ai đổi quyết định trong vòng một giờ.
	computeMonthlyMetricsInterval = time.Hour

	// rollUpViewsInterval là nhịp gom lượt xem thành tín hiệu nhu cầu.
	//
	// Nửa giờ, không phải mỗi phút: đây là dữ liệu LẬP KẾ HOẠCH, và kế
	// hoạch sản xuất không đổi theo từng phút. Chạy dày chỉ tốn truy vấn
	// gom trên bảng ghi nhiều nhất hệ thống.
	//
	// Nhịp này là quyết định KỸ THUẬT, không phải chính sách kinh doanh,
	// nên nó ở lại trong mã (ADR-0015).
	rollUpViewsInterval = 30 * time.Minute
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "worker: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	log := logger.New(cfg.Log.Level, cfg.Log.Format).With(
		"service", "worker",
		"version", version,
		"env", string(cfg.Env),
	)
	log.Info("đang khởi động")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Worker CHỈ chạy được với PostgreSQL: nó thao tác trên dữ liệu dùng
	// chung với cmd/api. Với kho in-memory, hai tiến trình có hai bản dữ
	// liệu riêng và worker sẽ dọn một kho rỗng.
	if cfg.Modules.Storage != "postgres" {
		return errors.New("worker: cần MODULES_STORAGE=postgres — " +
			"tiến trình nền phải dùng chung dữ liệu với API")
	}

	tracer := database.NewQueryTracer("worker")
	if err := metrics.Registry.Register(tracer); err != nil {
		return fmt.Errorf("đăng ký chỉ số truy vấn database: %w", err)
	}
	db, err := database.Open(ctx, database.Config{
		DSN:    cfg.Database.DSN,
		Tracer: tracer,
	})
	if err != nil {
		return err
	}
	defer db.Close()
	log.Info("đã kết nối database")

	// Phơi trạng thái pool cho Prometheus. Xem ghi chú ở cmd/api/main.go
	// về việc vì sao đăng ký ở gốc tiến trình.
	if err := metrics.Registry.Register(
		database.NewPoolCollector(db, "worker")); err != nil {
		return fmt.Errorf("đăng ký chỉ số pool database: %w", err)
	}

	inventoryModule, err := inventory.New(inventory.Config{
		Storage: "postgres", DB: db,
		// Outbox để phát tín hiệu HẾT HÀNG cho supply-chain. Worker tự
		// chuyển tồn kho khi dọn giữ hàng quá hạn, nên nó cũng phát.
		Events: eventbus.NewOutbox(db.Pool()),
	})
	if err != nil {
		return err
	}

	// Tham số vận hành cho worker.
	//
	// DỰNG TRƯỚC MỌI MODULE DÙNG NÓ: module nhận store lúc khởi tạo, nên
	// thứ tự ở đây quyết định module nào thấy tham số và module nào chạy
	// bằng mặc định. Đặt ngay trước nhóm module đầu tiên cần nó.
	//
	// API đã có store riêng (internal/app); đây là tiến trình KHÁC nên nó
	// cần store của mình. Hai bộ đệm đọc cùng một bảng, nên đổi tham số
	// qua API có tác dụng ở worker sau lần làm mới bộ đệm kế tiếp.
	//
	// Không có nó thì job đối chiếu giao hàng báo lỗi "chưa nối cấu hình
	// vận hành" mỗi lượt — và nó BÁO thay vì lặng lẽ trả rỗng, đúng như
	// `fulfillment.ErrConfigNotWired` mô tả.
	opsConfigStore := opsconfig.NewStore(ctx, db.Pool())

	// checkout cần bốn module để khởi tạo. Worker dựng chúng chỉ để có
	// checkoutModule — nó không tự chạy job nào.
	sellerModule, err := seller.New(seller.Config{
		Storage: "postgres", DB: db, OpsConfig: opsConfigStore})
	if err != nil {
		return err
	}
	catalogModule, err := catalog.New(catalog.Config{Storage: "postgres", DB: db})
	if err != nil {
		return err
	}
	productModule, err := product.New(product.Config{
		Storage: "postgres",
		Catalog: catalogModule,
		DB:      db,
	})
	if err != nil {
		return err
	}
	// recommendation dựng SAU product: nó tra SKU về thương hiệu và size
	// qua API công khai của product (ADR-0019).
	recommendationModule, err := recommendation.New(recommendation.Config{
		Storage: "postgres",
		DB:      db,
		Product: recommendation.NewProductPort(productModule),
	})
	if err != nil {
		return err
	}

	// pricing: khung giá ràng buộc nhà bán (ADR-0023).
	//
	// Dựng ở worker dù worker KHÔNG tạo offer, vì để nil ở đây tạo ra một
	// khác biệt IM LẶNG giữa hai gốc ghép nối — đúng dạng lỗi `eventcheck`
	// R4 vừa được dựng để gác ở tầng bên nhận event (P3-86).
	pricingModule, err := pricing.New(pricing.Config{
		Storage: "postgres",
		DB:      db,
	})
	if err != nil {
		return err
	}

	marketplaceModule, err := marketplace.New(marketplace.Config{
		Storage:   "postgres",
		DB:        db,
		Catalog:   catalogModule,
		Product:   productModule,
		Seller:    sellerModule,
		Inventory: inventoryModule,
		OpsConfig: opsConfigStore,
		Pricing:   pricingModule,
	})
	if err != nil {
		return err
	}
	orderModule, err := order.New(order.Config{
		Storage: "postgres", DB: db, Events: eventbus.NewOutbox(db.Pool()),
	})
	if err != nil {
		return err
	}
	cartModule, err := cart.New(cart.Config{
		Storage:     "postgres",
		DB:          db,
		Marketplace: marketplaceModule,
		Product:     productModule,
		Seller:      sellerModule,
		Inventory:   inventoryModule,
		Events:      eventbus.NewOutbox(db.Pool()),
	})
	if err != nil {
		return err
	}

	// fulfillment là GÓC NHÌN VẬN HÀNH của đơn hàng: nó tách đơn theo nguồn
	// hàng và theo dõi tiến trình giao.
	fulfillmentModule, err := fulfillment.New(fulfillment.Config{
		Storage:   "postgres",
		DB:        db,
		Events:    eventbus.NewOutbox(db.Pool()),
		OpsConfig: opsConfigStore,
	})
	if err != nil {
		return err
	}

	// notification gửi email giao dịch.
	//
	// Chưa cấu hình Senders nên nó dùng bộ GHI-LOG: nội dung được ghi ra
	// nhật ký thay vì gửi đi. Nhờ vậy luồng chạy được đầu-cuối trước khi
	// nền tảng ký hợp đồng với nhà cung cấp dịch vụ email.
	// customer CHỈ để tra email người nhận.
	//
	// Worker là tiến trình THẬT SỰ gửi thư giao dịch, nên nếu chỗ này
	// thiếu thì bản sửa "khách đã đăng ký cũng nhận được thư" chỉ đúng
	// trong test. Không truyền Identity/Notifier/Orders: đường ghi của
	// module customer không chạy ở đây, và `New` chỉ bắt buộc DB.
	customerModule, err := customer.New(customer.Config{
		Storage: "postgres",
		DB:      db,
	})
	if err != nil {
		return err
	}

	notificationModule, err := notification.New(notification.Config{
		Storage: "postgres",
		DB:      db,
		Log:     log,

		// Khách ĐÃ ĐĂNG KÝ không gõ email vào ô thanh toán, nên payload
		// event không mang địa chỉ của họ — xem `notification.KhachPort`.
		Customer: notification.CustomerPortFunc{
			Email: func(ctx context.Context, customerID string) (string, error) {
				v, err := customerModule.GetCustomer(ctx, customerID)
				if err != nil {
					return "", err
				}
				return v.Email, nil
			},

			// Đồng ý hỏi LÚC GỬI, không tin payload event: khách rút đồng
			// ý sau khi event được phát thì thư vẫn phải dừng lại.
			Consent: func(ctx context.Context, customerID, kind string) (bool, error) {
				return customerModule.HasConsent(ctx, customerID, kind)
			},
		},
	})
	if err != nil {
		return err
	}

	// supply-chain ở MVP CHỈ ghi tín hiệu nhu cầu — chưa dự báo, chưa lập
	// kế hoạch. Nhưng phải có từ MVP vì dữ liệu lịch sử không tạo ngược được.
	supplyModule, err := supplychain.New(supplychain.Config{
		Storage: "postgres",
		DB:      db,
	})
	if err != nil {
		return err
	}

	// analytics ghi số liệu và tính chỉ số.
	//
	// KHÔNG PHẢI NGUỒN SỰ THẬT: "seller A được trả bao nhiêu" vẫn do
	// `payment` trả lời. Module này chỉ trả lời "GMV tháng này bao nhiêu",
	// và chấp nhận trễ vài phút.
	analyticsModule, err := analytics.New(analytics.Config{
		Storage: "postgres",
		DB:      db,
		Log:     log,
	})
	if err != nil {
		return err
	}
	// payment ghi sổ doanh thu khi phiên hoàn tất. Không có nó thì hàng
	// rời kho mà không có bản ghi kế toán nào — xem PH-33.
	paymentModule, err := payment.New(payment.Config{
		Storage: "postgres",
		DB:      db,
	})
	if err != nil {
		return err
	}

	// returns: worker chỉ hoàn tất các yêu cầu kẹt giữa chừng.
	returnsModule, err := returns.New(returns.Config{
		Storage:   "postgres",
		DB:        db,
		Order:     orderModule,
		Payment:   paymentModule,
		Inventory: inventoryModule,
		Owner:     &sellerOwner{sellers: sellerModule},
		OpsConfig: opsConfigStore,
		Events:    eventbus.NewOutbox(db.Pool()),
	})
	if err != nil {
		return err
	}

	// promotion: worker dọn phiên quá hạn, và phiên có mã giảm giá phải
	// phân bổ được phần giảm nếu nó được hoàn tất ở đây.
	promotionModule, err := promotion.New(promotion.Config{
		Storage: "postgres",
		DB:      db,
	})
	if err != nil {
		return err
	}

	checkoutModule, err := checkout.New(checkout.Config{
		Storage:     "postgres",
		DB:          db,
		Cart:        cartModule,
		Product:     productModule,
		Inventory:   inventoryModule,
		Marketplace: marketplaceModule,
		Order:       orderModule,
		Seller:      sellerModule,
		Promotion:   promotionModule,
		Events:      eventbus.NewOutbox(db.Pool()),
	})
	if err != nil {
		return err
	}

	// affiliate quy công đơn cho creator khi tiền về.
	//
	// Nó là EXTENSION (ADR-0021): thiếu nó thì khách vẫn mua được hàng, chỉ
	// mất phần ghi công cho creator. Nên nó được dựng SAU cùng và không
	// module nào nhận nó vào — chiều phụ thuộc chỉ đi affiliate → order.
	affiliateModule, err := affiliate.New(affiliate.Config{
		Storage: "postgres",
		DB:      db,
		Order:   orderModule,
		Log:     log,
	})
	if err != nil {
		return err
	}

	// Bus event: bộ phát đọc outbox và đưa event tới các bên nhận.
	//
	// Đăng ký bên nhận Ở ĐÂY, tại điểm khởi chạy — không phải bên trong
	// module. Nhờ vậy module phát event không biết ai nghe, và thêm bên
	// nghe mới chỉ sửa file này.
	bus := eventbus.NewDispatcher(db.Pool(), log)
	bus.Subscribe(inventory.NewCommitHandler(inventoryModule, log))
	bus.Subscribe(inventory.NewReleaseHandler(
		inventoryModule, &sellerOwner{sellers: sellerModule}, log))
	bus.Subscribe(supplychain.NewSignalHandler(supplyModule))
	bus.Subscribe(fulfillment.NewSplitHandler(fulfillmentModule, log))

	// Mở khóa giao hàng khi tiền về (ADR-0018 phần A2).
	//
	// Không có bên nhận này thì mọi đơn TRẢ TRƯỚC bị khóa vĩnh viễn —
	// `SplitOnCheckoutCompleted` khóa chúng và không gì mở ra.
	bus.Subscribe(fulfillment.NewUnlockHandler(fulfillmentModule, log))

	// Hủy đơn → hủy đơn thực hiện → NHẢ KHO.
	//
	// Mắt xích cuối của đường ra kho. Thiếu nó thì hủy cả đơn để lại hàng
	// ở trạng thái cam kết vĩnh viễn — đường nhả chỉ mở khi đơn THỰC HIỆN
	// bị hủy, và trước đây không gì hủy chúng theo đơn hàng.
	bus.Subscribe(fulfillment.NewCancelByOrderHandler(fulfillmentModule, log))

	// Thu được tiền: khoản phải thu chuyển thành tiền mặt (ADR-0018 B1).
	bus.Subscribe(payment.NewPaymentHandler(paymentModule, log))

	// Chi phí trả hãng vận chuyển, ghi lúc BÀN GIAO.
	//
	// Giá đọc từ cấu hình vận hành MỖI lần, không chụp lúc khởi động: đổi
	// giá thỏa thuận với hãng phải có tác dụng ở kiện hàng kế tiếp.
	bus.Subscribe(payment.NewCarrierCostHandler(
		paymentModule, carrierPriceFrom(opsConfigStore), log))
	bus.Subscribe(order.NewProgressHandler(orderModule, log))
	bus.Subscribe(notification.NewOrderNotifier(notificationModule, log))
	bus.Subscribe(analytics.NewEventRecorder(analyticsModule))
	bus.Subscribe(payment.NewRevenueHandler(
		paymentModule, payment.NewSellerKind(sellerModule), log))
	bus.Subscribe(payment.NewSellerReleaseHandler(paymentModule, log))
	bus.Subscribe(payment.NewLineCancellationHandler(paymentModule))

	// Ghi LƯỢT DÙNG mã giảm giá, và trả lại lượt khi đơn bị hủy.
	//
	// Thiếu hai bên nhận này thì mọi giới hạn của mã đều vô hiệu: bộ đếm
	// không tăng nên `max_uses` không bao giờ chạm, ngân sách không bao
	// giờ cạn, và "mỗi khách một lượt" thành vô hạn lượt.
	// Read model GỢI Ý SIZE, dựng từ hành vi mua và trả hàng.
	//
	// Nó tra SKU về thương hiệu và size lúc XỬ LÝ EVENT, nên trang chi
	// tiết sản phẩm chỉ đọc read model và không bao giờ chờ module khác.
	bus.Subscribe(recommendation.NewSizeObservationHandler(recommendationModule, log))

	bus.Subscribe(promotion.NewRecordUseHandler(promotionModule, log))
	bus.Subscribe(promotion.NewReleaseUseHandler(promotionModule, log))

	// Quy công đơn cho creator, và ba đầu kia của vòng đời khoản hoa hồng.
	//
	// BỐN bên nhận, và mỗi cái đóng một lỗ khác nhau:
	//
	//	quy công       lúc tiền về
	//	đảo cả đơn     khi khách hủy toàn bộ
	//	đảo theo dòng  khi MỘT nhà bán không giao nữa (P3-85)
	//	mở khóa        khi hết hạn đổi trả
	//
	// Thiếu bên ĐẢO CẢ ĐƠN thì nền tảng trả hoa hồng cho đơn đã hủy. Thiếu
	// bên ĐẢO THEO DÒNG thì hoa hồng của dòng bị hủy đứng ở CHỜ ĐẾN HẠN
	// mãi mãi — không ai thấy. Thiếu bên MỞ KHÓA thì creator không bao giờ
	// được chi.
	bus.Subscribe(affiliate.NewAttributeHandler(affiliateModule, log))
	bus.Subscribe(affiliate.NewReverseHandler(affiliateModule, log))
	bus.Subscribe(affiliate.NewReverseOnFulfillmentHandler(affiliateModule, log))
	bus.Subscribe(affiliate.NewUnlockHandler(affiliateModule, log))

	jobs := []job{
		{
			name:     "phát domain event",
			interval: dispatchEventsInterval,
			run:      dispatchEvents(bus, log),
		},
		{
			name:     "dọn giữ hàng quá hạn",
			interval: expireReservationsInterval,
			run:      expireReservations(inventoryModule, log),
		},
		{
			name:     "dọn phiên thanh toán quá hạn",
			interval: expireCheckoutsInterval,
			run:      expireCheckouts(checkoutModule, log),
		},
		{
			name:     "hoàn tất đơn đã giao quá hạn đổi trả",
			interval: completeDeliveredInterval,
			run:      completeDelivered(fulfillmentModule, log),
		},
		{
			name:     "tạo đợt đối soát cho nhà bán",
			interval: createSettlementsInterval,
			run:      createSettlements(paymentModule, log),

			// Nhịp này là CHÍNH SÁCH: nó quyết định nhà bán thấy khoản
			// của mình sớm hay muộn — câu họ hỏi nhiều nhất. Việc CHI TRẢ
			// vẫn do người duyệt, nên nới nhịp không nới một kiểm soát
			// tiền nào.
			intervalFrom: func() time.Duration {
				return opsConfigStore.ReadDuration(opsconfig.KeySettlementBatchInterval)
			},
		},
		{
			name:     "tính chỉ số phân tích theo giờ và ngày",
			interval: computeMetricsInterval,
			run:      computeMetrics(analyticsModule, log),
		},
		{
			name:     "tính chỉ số phân tích theo tháng",
			interval: computeMonthlyMetricsInterval,
			run:      computeMonthlyMetrics(analyticsModule, log),
		},
		{
			name:     "gom lượt xem thành tín hiệu nhu cầu",
			interval: rollUpViewsInterval,
			run:      rollUpViews(analyticsModule, supplyModule, log),
		},
		{
			name:     "đối soát tiền đã thu với trạng thái đơn",
			interval: reconcilePaymentsInterval,
			run:      reconcilePayments(paymentModule, orderModule, log),
		},
		{
			name:     "tìm gói hàng mất tin vận chuyển",
			interval: reconcileDeliveriesInterval,
			run:      reconcileDeliveries(fulfillmentModule, log),
		},
		{
			name:     "hoàn tất trả hàng hỏng giữa chừng",
			interval: finishStuckReturnsInterval,
			run:      finishStuckReturns(returnsModule, log),
		},
	}

	// Worker phơi /metrics của RIÊNG nó.
	//
	// # Vì sao không dùng chung endpoint với API
	//
	// Đây là hai TIẾN TRÌNH khác nhau, và chỉ số là của tiến trình. Các
	// gauge về outbox được ĐẶT ở đây — API không biết chúng. Gộp vào một
	// endpoint nghĩa là hoặc mất số liệu, hoặc phải đẩy qua lại giữa hai
	// tiến trình, và cả hai đều tệ hơn việc thu thập từ hai đích.
	//
	// Cổng riêng, và ở production phải chặn khỏi internet.
	go serveMetrics(ctx, metricsPort(), log)

	return runJobs(ctx, log, jobs)
}

// metricsPort đọc cổng chỉ số của worker.
//
// Đọc thẳng biến môi trường thay vì thêm trường vào `config.Config`: đây
// là núm vặn VẬN HÀNH của riêng tiến trình này, không phải cấu hình dùng
// chung. Nhét vào Config sẽ bắt cả API mang theo một trường nó không dùng.
func metricsPort() int {
	if raw := os.Getenv("WORKER_METRICS_PORT"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return 9091
}

// serveMetrics chạy máy chủ chỉ số của worker.
//
// Lỗi ở đây KHÔNG làm dừng worker: mất bảng theo dõi là chuyện đáng lo,
// còn dừng tiến trình xử lý event vì không mở được cổng theo dõi thì biến
// một sự cố nhỏ thành sự cố lớn.
func serveMetrics(ctx context.Context, port int, log *slog.Logger) {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(
		metrics.Registry, promhttp.HandlerOpts{
			ErrorHandling: promhttp.ContinueOnError,
		}))

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Info("máy chủ chỉ số của worker đang chạy", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("máy chủ chỉ số dừng", "error", err)
	}
}

// dispatchEvents phát domain event từ outbox tới các bên nhận.
//
// Đây là thứ biến Transactional Outbox thành sự thật: không có job này,
// event nằm mãi trong bảng và không việc gì xảy ra sau khi đặt hàng.
func dispatchEvents(bus *eventbus.Dispatcher, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		published, err := drainOutbox(ctx, dispatchEventsBatch, dispatchEventsMaxBatches,
			bus.DispatchBatch)
		if err != nil {
			return fmt.Errorf("phát domain event: %w", err)
		}
		if published > 0 {
			log.Info("đã phát domain event", "số_lượng", published)
		}

		stats, err := bus.Outbox().Stats(ctx)
		if err != nil {
			return fmt.Errorf("đọc chỉ số outbox: %w", err)
		}

		// Đưa lên bảng theo dõi, không chỉ vào log.
		//
		// Log nói được "lúc 3h07 có 42 event tồn đọng"; nó KHÔNG nói được
		// "tồn đọng đã tăng đều suốt 40 phút". Cảnh báo hữu ích nằm ở ĐỘ
		// TĂNG, và độ tăng chỉ đọc được từ chuỗi thời gian.
		metrics.OutboxPending.Set(float64(stats.Pending))
		metrics.OutboxDeadLettered.Set(float64(stats.DeadLettered))
		metrics.OutboxOldestAgeSeconds.Set(stats.OldestPendingAge.Seconds())

		// Dead letter là sự cố NGHIÊM TRỌNG: có sự thật nghiệp vụ không
		// tới được bên nhận. Đơn đã đặt mà tồn kho chưa cập nhật, hoặc
		// khách không nhận được email xác nhận.
		if stats.DeadLettered > 0 {
			log.Error("CÓ EVENT KHÔNG PHÁT ĐƯỢC — cần người xem",
				"số_lượng", stats.DeadLettered,
				"gợi_ý", "xem cột last_error trong bảng event_outbox")
		}

		if stats.OldestPendingAge > outboxLagAlert {
			log.Warn("độ trễ phát event vượt ngưỡng",
				"độ_trễ", stats.OldestPendingAge.String(),
				"ngưỡng", outboxLagAlert.String(),
				"còn_chờ", stats.Pending,
				"hệ_quả", "hàng đã bán có thể vẫn ở trạng thái đang giữ")
		}
		return nil
	}
}

// completeDelivered chuyển đơn đã giao quá hạn đổi trả sang COMPLETED.
//
// ĐÂY LÀ RANH GIỚI TÀI CHÍNH, không phải bước vận hành:
//
//	DELIVERED  → số dư seller vẫn Pending
//	COMPLETED  → số dư chuyển Available, seller được chi trả
//
// Job này KHÔNG chạy nghĩa là tiền của seller bị giữ lại vô thời hạn —
// hàng đã giao, khách đã hài lòng, nhưng seller không được trả.
// computeMetrics tính lại chỉ số phân tích theo GIỜ và theo NGÀY.
//
// # Vì sao tính CẢ khoảng liền trước
//
// Event đến muộn là chuyện bình thường: outbox phát mỗi 5 giây, và một
// đơn đặt lúc 23:59:58 có thể được ghi vào nhật ký sau nửa đêm. Nếu chỉ
// tính hôm nay, con số của hôm qua đóng băng ở thời điểm lần chạy cuối
// cùng trước nửa đêm — thiếu đúng những đơn cuối ngày.
//
// Tính lại là AN TOÀN vì Upsert GHI ĐÈ: hai lần tính cùng một ngày cho
// cùng một kết quả, không cộng dồn.
//
// # Vì sao có CẢ khoảng giờ
//
// `Granularity` nhận HOUR, DAY và MONTH; CHECK ở migration 000019 cho
// phép cả ba; `Truncate` và `Next` cắt đúng cả ba. Nhưng tới 30/10/2026
// thì 100% hàng của `metric_snapshot` mang DAY, vì job này — bên gọi DUY
// NHẤT — chỉ truyền DAY.
//
// Đó là mục 8 của backlog ở dạng khó thấy nhất: đường đi có đủ MỌI mảnh
// trừ bên gọi, nên không gì đỏ và không ai thấy thiếu. `cmd/deadcol` tìm
// ra nó bằng cách đếm số giá trị KHÁC NHAU trong cột.
//
// Chỉ số giờ trả lời "sự cố lúc 14h đã ăn vào đơn chưa" — câu mà chỉ số
// ngày KHÔNG trả lời được, vì một ngày có hai giờ chết trông giống một
// ngày thường hơi kém.
//
// # Vì sao tháng KHÔNG ở đây
//
// Một khoảng tháng quét tới 31 ngày event. Chạy phép quét đó mỗi 5 phút
// là tốn gấp 30 lần phép quét ngày, cho một con số đổi rất chậm. Tháng
// có job riêng với nhịp riêng — xem `computeMonthlyMetrics`.
//
// # Vì sao KHÔNG tính cho từng seller ở đây
//
// Sàn có 10.000 gian hàng nghĩa là 20.000 lượt tính mỗi 5 phút. Chỉ số
// toàn sàn là thứ dashboard vận hành cần ngay; chỉ số theo gian hàng sẽ
// tính theo yêu cầu hoặc bằng một job thưa hơn khi có dashboard seller
// (Phase 2). Xem docs/04-modules/analytics.md mục 14.
// metricWindow là một khoảng cần tính lại.
type metricWindow struct {
	granularity string
	at          time.Time
}

// metricWindows trả các khoảng mà `computeMetrics` tính mỗi nhịp.
//
// Hàm này tách khỏi job để KIỂM ĐƯỢC danh sách khoảng mà không cần
// database: thứ hỏng ở ca mục 8 không phải phép tính, mà là một mức
// granularity VẮNG MẶT trong danh sách này.
func metricWindows(now time.Time) []metricWindow {
	return []metricWindow{
		{analytics.GranularityHour, now},
		{analytics.GranularityHour, now.Add(-time.Hour)},
		{analytics.GranularityDay, now},
		{analytics.GranularityDay, now.AddDate(0, 0, -1)},
	}
}

func computeMetrics(m *analytics.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		now := time.Now().UTC()

		for _, w := range metricWindows(now) {
			if err := m.ComputeMetrics(ctx, analytics.ComputeRequest{
				PeriodStart: w.at,
				Granularity: w.granularity,
			}); err != nil {
				return fmt.Errorf("tính chỉ số %s tại %s: %w",
					w.granularity, w.at.Format(time.RFC3339), err)
			}
		}

		// Ghi lại GMV hôm nay để nhật ký vận hành có một con số theo dõi
		// được mà không cần mở dashboard.
		gmv, err := m.GetMetric(ctx, analytics.MetricRequest{
			Name:        analytics.MetricGMV,
			PeriodStart: now,
			Granularity: analytics.GranularityDay,
		})
		if err != nil {
			return fmt.Errorf("đọc chỉ số GMV: %w", err)
		}
		log.Info("đã tính chỉ số phân tích",
			"gmv_hôm_nay", gmv.Value,
			"số_đơn", gmv.SampleSize,
			"lưu_ý", "số liệu phân tích KHÔNG dùng cho quyết định tài chính")

		return nil
	}
}

// computeMonthlyMetrics tính lại chỉ số của THÁNG NÀY và THÁNG TRƯỚC.
//
// # Vì sao tách khỏi `computeMetrics`
//
// Phép gom một khoảng tháng quét tới 31 ngày event. Gộp nó vào nhịp 5
// phút nghĩa là mỗi giờ quét 12 lần qua cả tháng để thấy một con số
// nhúc nhích vài nghìn đồng.
//
// # Vì sao vẫn tính lại tháng TRƯỚC mãi mãi
//
// Cùng lý do event đến muộn, cộng một lý do nặng hơn: tháng trước là con
// số người ta ĐỐI CHIẾU, và nó phải khớp sau khi mọi đơn cuối tháng đã
// về. Chi phí của phép tính lại là CỐ ĐỊNH — luôn đúng hai khoảng, bất
// kể hệ thống chạy được bao lâu.
// monthWindows trả hai khoảng tháng cần tính lại: tháng đang mở trước,
// rồi tháng liền trước nó.
//
// Mang theo cả `granularity` dù chỉ có một giá trị: nhờ vậy bài test
// đối chiếu được danh sách granularity CÓ BÊN GỌI với CHECK của lược đồ
// mà không phải đoán job này truyền gì.
//
// CẮT TRÒN trước rồi mới lùi tháng, KHÔNG lùi từ `now`: `now.AddDate(0,
// -1, 0)` vào ngày 31/3 cho ra 3/3 — Go chuẩn hóa "31/2" thành ngày đó —
// và cắt tròn lại về 1/3, tức ĐÚNG tháng đang mở.
//
// Hệ quả nếu làm ngược: tháng 2 không bao giờ được tính lại trong ba
// ngày cuối tháng 3, job vẫn xanh, và không có lỗi nào để lần ra.
func monthWindows(now time.Time) []metricWindow {
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return []metricWindow{
		{analytics.GranularityMonth, thisMonth},
		{analytics.GranularityMonth, thisMonth.AddDate(0, -1, 0)},
	}
}

func computeMonthlyMetrics(m *analytics.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		windows := monthWindows(time.Now().UTC())

		for _, w := range windows {
			if err := m.ComputeMetrics(ctx, analytics.ComputeRequest{
				PeriodStart: w.at,
				Granularity: w.granularity,
			}); err != nil {
				return fmt.Errorf("tính chỉ số tháng %s: %w",
					w.at.Format("2006-01"), err)
			}
		}

		gmv, err := m.GetMetric(ctx, analytics.MetricRequest{
			Name:        analytics.MetricGMV,
			PeriodStart: windows[0].at,
			Granularity: analytics.GranularityMonth,
		})
		if err != nil {
			return fmt.Errorf("đọc chỉ số GMV tháng: %w", err)
		}
		log.Info("đã tính chỉ số theo tháng",
			"gmv_tháng_này", gmv.Value,
			"số_đơn", gmv.SampleSize,
			"lưu_ý", "số liệu phân tích KHÔNG dùng cho quyết định tài chính")

		return nil
	}
}

// createSettlements gom các khoản rút được thành đợt đối soát.
//
// # Vì sao chạy theo chu kỳ chứ không theo event
//
// Đối soát là gom NHIỀU khoản thành một đợt. Tạo một đợt cho mỗi lần tiền
// chuyển sang rút được nghĩa là mỗi đơn hàng một đợt chi trả — và mỗi lần
// chuyển tiền qua ngân hàng đều tốn phí.
func createSettlements(m *payment.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		until := time.Now().UTC()
		from := until.Add(-settlementPeriod)

		n, err := m.NewSettlementForPeriod(ctx, from, until, reconcileBatch)
		if err != nil {
			return fmt.Errorf("tạo đợt đối soát: %w", err)
		}
		if n > 0 {
			log.Info("đã tạo đợt đối soát", "số_đợt", n)
		}
		return nil
	}
}

func completeDelivered(m *fulfillment.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		completed, err := m.CompleteDelivered(ctx, completeDeliveredBatch)
		if err != nil {
			return fmt.Errorf("hoàn tất đơn đã giao: %w", err)
		}
		if completed > 0 {
			log.Info("đã hoàn tất đơn quá hạn đổi trả — số dư seller chuyển Available",
				"số_lượng", completed)
		}
		return nil
	}
}

// finishStuckReturns hoàn tất yêu cầu trả hàng kẹt lúc nhận hoặc lúc kiểm định.
//
// Lỗi trả ra ngoài để job được tính là THẤT BẠI: luật cảnh báo sẵn có về job
// không tiến triển sẽ kêu, thay vì khách phải tự gọi hỏi tiền.
func finishStuckReturns(m *returns.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		received, receiptErr := m.FinishStuckReceipts(ctx, finishStuckReturnsAge, finishStuckReturnsBatch)
		// Chạy cả khi bước trên lỗi: hai loại kẹt không liên quan nhau.
		inspected, inspectErr := m.FinishStuckInspections(ctx, finishStuckReturnsAge, finishStuckReturnsBatch)
		if received > 0 || inspected > 0 {
			log.Warn("đã hoàn tất yêu cầu trả hàng kẹt giữa chừng",
				"nhận_hàng", received, "kiểm_định", inspected)
		}
		if err := errors.Join(receiptErr, inspectErr); err != nil {
			return fmt.Errorf("hoàn tất trả hàng kẹt: %w", err)
		}
		return nil
	}
}

// expireCheckouts dọn phiên thanh toán quá hạn và NHẢ HÀNG.
//
// Đây là hàm biến lời hứa "giữ hàng có thời hạn" thành sự thật. Không có
// nó thì mọi phiên khách bỏ dở đều khóa hàng cho tới khi có người phát
// hiện thủ công — và không ai đi tìm cho tới lúc hết hàng bán dù kho đầy.
func expireCheckouts(m *checkout.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		cleaned, err := m.ExpireStale(ctx, expireCheckoutsBatch)
		if err != nil {
			return fmt.Errorf("dọn phiên thanh toán quá hạn: %w", err)
		}
		if cleaned > 0 {
			log.Info("đã dọn phiên thanh toán quá hạn và nhả hàng",
				"số_lượng", cleaned)
		}

		remaining, err := m.CountExpiredPending(ctx)
		if err != nil {
			return fmt.Errorf("đếm phiên thanh toán quá hạn: %w", err)
		}
		if remaining > expiredPendingAlert {
			log.Warn("tồn đọng phiên thanh toán quá hạn vượt ngưỡng",
				"còn_lại", remaining,
				"ngưỡng", expiredPendingAlert,
				"gợi_ý", "khách quay lại sẽ thấy phiên còn sống dù hàng đã bị nhả")
		}
		return nil
	}
}

// job là một tác vụ chạy lặp theo nhịp.
type job struct {
	name     string
	interval time.Duration
	run      func(context.Context) error

	// intervalFrom đọc nhịp LÚC CHẠY, ghi đè `interval` nếu khác nil.
	//
	// Chỉ những job có nhịp là CHÍNH SÁCH KINH DOANH mới cần nó. Nhịp của
	// job dọn dẹp là quyết định kỹ thuật và ở lại trong mã.
	intervalFrom func() time.Duration
}

// effectiveInterval trả nhịp đang hiệu lực của job.
//
// Giá trị ngoài biên bị BỎ QUA thay vì làm job chết: một tham số hỏng
// không được phép dừng một vòng lặp nền, và `interval` biên dịch sẵn luôn
// là con số an toàn.
func (j job) effectiveInterval() time.Duration {
	if j.intervalFrom == nil {
		return j.interval
	}
	if d := j.intervalFrom(); d > 0 {
		return d
	}
	return j.interval
}

// runJobs chạy mọi job theo nhịp riêng cho tới khi nhận tín hiệu dừng.
//
// Mỗi job chạy TUẦN TỰ trong vòng lặp của nó: một lượt chưa xong thì lượt
// sau chờ. Chạy chồng lấn sẽ khiến hai lượt cùng dọn một bản ghi và tạo
// xung đột không cần thiết.
func runJobs(ctx context.Context, log *slog.Logger, jobs []job) error {
	done := make(chan struct{})
	var running int

	for _, j := range jobs {
		running++
		go func(j job) {
			defer func() { done <- struct{}{} }()

			interval := j.effectiveInterval()
			ticker := time.NewTicker(interval)
			defer ticker.Stop()

			jobLog := log.With("job", j.name)
			jobLog.Info("job đã khởi động", "nhịp", interval.String())

			// Công bố nhịp để luật cảnh báo tự điều chỉnh ngưỡng theo
			// từng job. Xem metrics.WorkerJobInterval: một ngưỡng cố định
			// cho mọi job làm job chạy thưa bị báo là treo.
			metrics.WorkerJobInterval.WithLabelValues(j.name).
				Set(interval.Seconds())

			// Chạy NGAY một lượt lúc khởi động, không chờ hết nhịp đầu:
			// nếu worker vừa khởi động lại sau sự cố, có thể đang có tồn
			// đọng cần dọn ngay.
			runOnce(ctx, jobLog, j)

			for {
				select {
				case <-ctx.Done():
					jobLog.Info("job đã dừng")
					return
				case <-ticker.C:
					runOnce(ctx, jobLog, j)

					// Đọc lại nhịp SAU mỗi lượt.
					//
					// Cùng lúc công bố lại chỉ số: luật cảnh báo "job
					// treo" so thời gian im lặng với CHÍNH chỉ số này,
					// nên nới nhịp mà không công bố lại sẽ tạo một cảnh
					// báo luôn kêu — đúng thứ đã phải đi sửa một lần rồi.
					if effective := j.effectiveInterval(); effective != interval {
						interval = effective
						ticker.Reset(interval)
						metrics.WorkerJobInterval.WithLabelValues(j.name).
							Set(interval.Seconds())
						jobLog.Info("nhịp job đã đổi", "nhịp", interval.String())
					}
				}
			}
		}(j)
	}

	// NHỊP TIM của bộ điều phối, độc lập với mọi job.
	//
	// Đặt ở đây chứ không trong `runOnce` là điểm khác biệt then chốt so
	// với bản đầu: nhịp tim gắn với lần hoàn tất job sẽ được làm mới bởi
	// BẤT KỲ job nào, nên job quan trọng nhất có thể treo hoàn toàn mà
	// bảng theo dõi vẫn báo khỏe. Xem chú thích ở metrics.WorkerHeartbeat.
	//
	// Nhịp 5 giây: đủ dày để cảnh báo 60 giây không kêu oan, đủ thưa để
	// không tốn gì đáng kể.
	go func() {
		metrics.WorkerHeartbeat.SetToCurrentTime()
		t := time.NewTicker(heartbeatInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				metrics.WorkerHeartbeat.SetToCurrentTime()
			}
		}
	}()

	log.Info("worker sẵn sàng", "số_job", running)

	<-ctx.Done()
	log.Info("nhận tín hiệu dừng, đang hoàn tất công việc dở")

	// Chờ mọi job hoàn tất lượt đang chạy.
	//
	// Bỏ qua bước này sẽ cắt ngang một giao dịch đang mở và để lại
	// reservation ở trạng thái nửa vời.
	for i := 0; i < running; i++ {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			log.Warn("hết thời gian chờ job hoàn tất, dừng cưỡng bức")
			return nil
		}
	}

	log.Info("worker đã dừng")
	return nil
}

// runOnce chạy một lượt của job.
//
// Lỗi được GHI LOG chứ không làm dừng worker: một lượt thất bại (mất kết
// nối database chẳng hạn) không được làm chết tiến trình nền — lượt sau có
// thể thành công.
func runOnce(ctx context.Context, log *slog.Logger, j job) {
	// ĐANG CHẠY: bật trước, tắt sau, kể cả khi job panic hay lỗi.
	//
	// Cảnh báo dùng cờ này để phân biệt job TREO với job đang chạy LÂU —
	// hai thứ trông giống hệt nhau nếu chỉ nhìn "lần cuối thành công".
	metrics.WorkerJobRunning.WithLabelValues(j.name).Set(1)
	defer metrics.WorkerJobRunning.WithLabelValues(j.name).Set(0)

	start := time.Now()
	err := j.run(ctx)
	metrics.WorkerJobDuration.WithLabelValues(j.name).
		Observe(time.Since(start).Seconds())

	if err != nil {
		// Ngữ cảnh bị hủy là chuyện bình thường khi đang tắt.
		if errors.Is(err, context.Canceled) {
			return
		}
		metrics.WorkerJobFailures.WithLabelValues(j.name).Inc()
		log.Error("job thất bại", "error", err, "thời_gian", time.Since(start).String())
		return
	}

	// LẦN CUỐI THÀNH CÔNG — chỉ đặt khi thật sự thành công.
	//
	// Khác nhịp tim ở chỗ này, và khác có chủ ý: nhịp tim trả lời "bộ điều
	// phối còn sống", còn con số này trả lời "job này còn TIẾN TRIỂN". Một
	// job lỗi liên tục vẫn có nhịp tim tươi, nhưng con số này đứng yên —
	// và đó chính là thứ cần thấy.
	metrics.WorkerJobLastSuccess.WithLabelValues(j.name).SetToCurrentTime()
	log.Debug("job hoàn tất", "thời_gian", time.Since(start).String())
}

// expireReservations dọn các reservation quá hạn.
//
// VÌ SAO JOB NÀY QUAN TRỌNG (docs/04-modules/inventory.md mục 6.3):
//
// Khách vào checkout thì hàng bị giữ. Nếu họ bỏ ngang và không có gì giải
// phóng, hàng nằm khóa vĩnh viễn. Tích lũy dần, cuối cùng không bán được
// gì — mà tồn kho trên báo cáo vẫn đầy.
//
// Đây là loại sự cố không có thông báo lỗi nào cả: hệ thống vẫn chạy, chỉ
// là doanh số tụt dần. Đó là lý do phải có cảnh báo giám sát.
func expireReservations(m *inventory.Module, log *slog.Logger) func(context.Context) error {
	return func(ctx context.Context) error {
		svc := m.Service()

		cleaned, err := svc.ExpireReservations(ctx, expireReservationsBatch)
		if err != nil {
			return fmt.Errorf("dọn giữ hàng quá hạn: %w", err)
		}
		if cleaned > 0 {
			log.Info("đã giải phóng hàng giữ quá hạn", "số_lượng", cleaned)
		}

		// Kiểm tra tồn đọng SAU khi dọn: nếu vẫn còn nhiều, nghĩa là tốc
		// độ dọn không theo kịp hoặc có bản ghi bị kẹt.
		remaining, err := svc.CountExpiredPending(ctx)
		if err != nil {
			return fmt.Errorf("đếm giữ hàng quá hạn: %w", err)
		}
		if remaining > expiredPendingAlert {
			log.Warn("tồn đọng giữ hàng quá hạn vượt ngưỡng — hàng đang bị khóa dần",
				"còn_lại", remaining,
				"ngưỡng", expiredPendingAlert,
				"gợi_ý", "kiểm tra tốc độ dọn và bản ghi bị kẹt")
		}
		return nil
	}
}

// sellerOwner đổi định danh nhà bán lấy chủ sở hữu tồn kho.
//
// Cùng quy tắc và cùng nguồn sự thật với cmd/api: `inventory.OwnerForSeller`
// (ADR-0012). Hai tiến trình phải nhất trí — nếu không, đường ghi của API
// tạo ra bản ghi mà bên nhận event của worker không tìm thấy.
type sellerOwner struct{ sellers seller.API }

var _ inventory.OwnerResolver = (*sellerOwner)(nil)

func (s *sellerOwner) InventoryOwnerID(
	ctx context.Context, sellerID string,
) (string, error) {
	v, err := s.sellers.GetSeller(ctx, sellerID)
	if err != nil {
		return "", err
	}
	return inventory.OwnerForSeller(v.ID, v.IsInternal), nil
}

// drainOutbox rút outbox cho tới khi hết việc, chạm trần, hoặc GẶP LỖI.
//
// # Vì sao vét, thay vì một lô mỗi nhịp
//
// Một lô mỗi nhịp khóa tốc độ rút ở `lô / nhịp`, bất kể hệ thống rảnh đến
// đâu. Đo 04/09: đúng 20,0 event/giây, phẳng tuyệt đối, trong khi một lô
// chỉ tốn 182ms — bộ phát chạy ở ~3,6% năng lực của chính nó.
//
// # Vì sao dừng khi lô KHÔNG đầy, kể cả chỉ thiếu một
//
// `phat` trả về số event phát THÀNH CÔNG. Lô không đầy nghĩa là hoặc hết
// việc, hoặc có event hỏng — và cả hai đều là lý do để dừng.
//
// Trường hợp thứ hai mới là điều quan trọng, và nó suýt bị làm sai:
// `maxAttempts` = 5, tính theo LƯỢT THỬ chứ không theo thời gian. Nếu vòng
// này vét tiếp khi có lỗi, một sự cố thoáng qua một giây sẽ đốt hết năm
// lượt trong vài trăm mili giây và ĐẨY CẢ HÀNG ĐỢI vào dead letter — trong
// khi chỉ cần chờ vài giây là bên nhận sống lại.
//
// Dừng ở lô đầu tiên có lỗi giữ nguyên khoảng cách 5 giây giữa các lượt
// thử. Đổi lại, một lô có 99 thành công và 1 hỏng cũng dừng vét — chậm
// hơn một nhịp, và đó là cái giá đúng để trả.
func drainOutbox(
	ctx context.Context, batches, maxBatches int,
	emit func(context.Context, int) (int, error),
) (int, error) {
	var total int
	for b := 0; b < maxBatches; b++ {
		n, err := emit(ctx, batches)
		if err != nil {
			return total, err
		}
		total += n
		if n < batches {
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	return total, nil
}

// reconcilePayments đối soát TIỀN ĐÃ THU với TRẠNG THÁI ĐƠN.
//
// # Đây là NỬA làm được của yêu cầu 5, không phải cả yêu cầu
//
// `api/paths/webhooks.yaml` yêu cầu 5: "KHÔNG TIN TUYỆT ĐỐI — phải có đối
// chiếu định kỳ, vì webhook có thể mất". Bản đầy đủ là đi HỎI nhà cung cấp
// danh sách giao dịch rồi so với sổ của mình; việc đó cần adapter PSP
// thật, thứ chưa có (ADR-0017).
//
// Cái làm được ngay là đối soát hai nguồn NỘI BỘ, và nó không phải giải
// pháp tạm cho vui: nó nhắm đúng một lỗ hổng ĐÃ BIẾT. Handler webhook, khi
// thu tiền xong mà `MarkOrderPaid` hỏng, cố ý KHÔNG quay ngược intent —
// tiền về là sự thật đã xảy ra — nên nó ghi log rồi đi tiếp và để lại đúng
// trạng thái này. Trước job này, thứ duy nhất bắt được là người đọc log.
//
// # Vì sao chỉ CẢNH BÁO chứ không tự sửa
//
// Tự gọi `MarkOrderPaid` ở đây nghe hấp dẫn và sai. Job nền tự sửa dữ liệu
// tiền bạc là thứ chạy lúc 3 giờ sáng không ai nhìn; nếu giả định của nó
// sai thì nó sửa hàng loạt theo hướng sai, im lặng. Bất nhất tiền bạc cần
// người quyết định.
func reconcilePayments(
	pay *payment.Module, ord *order.Module, log *slog.Logger,
) func(context.Context) error {
	return func(ctx context.Context) error {
		if pay == nil || ord == nil {
			return nil
		}

		drift, err := pay.ReconcileCaptured(ctx,
			time.Now().Add(-reconcilePaymentsWindow), reconcilePaymentsBatch,
			func(ctx context.Context, orderID string) (string, bool, error) {
				v, err := ord.GetOrder(ctx, orderID)
				if err != nil {
					return "", false, err
				}
				return v.Status, v.Paid, nil
			})
		if err != nil {
			return fmt.Errorf("đối soát tiền đã thu: %w", err)
		}

		metrics.PaymentReconcileDrift.Set(float64(len(drift)))

		// Mức ERROR: không có ca hợp lệ nào cho "đã thu tiền mà đơn vẫn
		// chờ thanh toán". Chỉ số này không bao giờ kêu oan.
		for _, l := range drift {
			log.Error("ĐÃ THU TIỀN nhưng đơn chưa cập nhật — cần người xử lý",
				"intent_id", l.IntentID, "order_id", l.OrderID,
				"so_tien", l.Amount, "don_vi", l.Currency,
				"thu_luc", l.CapturedAt, "trang_thai_don", l.OrderStatus,
				"goi_y", "kiểm tra vì sao MarkOrderPaid không chạy, rồi cập nhật tay")
		}

		// Tồn đọng chờ thu: chỉ số THEO DÕI, KHÔNG cảnh báo.
		//
		// Phần lớn là khách bỏ giữa chừng — bình thường và nhiều. Cảnh báo
		// ở đây sẽ luôn kêu, và một cảnh báo luôn kêu thì không ai đọc.
		// Giá trị của nó là XU HƯỚNG: tăng vọt nghĩa là webhook thôi tới.
		overdue, err := pay.CountOverduePendingIntents(ctx,
			time.Now().Add(-overduePendingIntents))
		if err != nil {
			return fmt.Errorf("đếm ý định thanh toán quá hạn: %w", err)
		}
		metrics.PaymentIntentOverdue.Set(float64(overdue))

		return nil
	}
}

// reconcileDeliveries tìm gói hàng đã bàn giao mà lâu rồi không có tin.
//
// Yêu cầu 5 của `api/paths/webhooks.yaml`, nửa nội bộ — xem
// `fulfillment.API.DoiSoatGiaoHang`. Nửa còn lại (đi HỎI hãng vận chuyển)
// cần adapter thật, chưa có.
//
// Job này KHÔNG sửa gì. Nó chỉ làm cho một webhook mất thôi không còn vô
// hình: trước nó, thứ duy nhất phát hiện được là có người tình cờ mở đơn
// ra xem.
func reconcileDeliveries(
	ful *fulfillment.Module, log *slog.Logger,
) func(context.Context) error {
	return func(ctx context.Context) error {
		if ful == nil {
			return nil
		}

		parcel, err := ful.ReconcileDeliveries(ctx, reconcileDeliveriesBatch)
		if err != nil {
			return fmt.Errorf("đối soát giao hàng: %w", err)
		}

		metrics.DeliverySilence.Set(float64(len(parcel)))
		if len(parcel) == 0 {
			return nil
		}

		// Mức WARN, không phải ERROR: khác đối soát thanh toán, ở đây CÓ
		// ca hợp lệ — một gói đi tuyến xa im lặng lâu hơn thường lệ. Dùng
		// ERROR cho một thứ đôi khi kêu oan là cách làm hỏng ý nghĩa của
		// ERROR ở mọi chỗ khác.
		for _, g := range parcel {
			log.Warn("gói hàng MẤT TIN vận chuyển — cần đi hỏi đơn vị vận chuyển",
				"fulfillment_id", g.FulfillmentID, "fo_number", g.FONumber,
				"order_id", g.OrderID, "seller_id", g.SellerID,
				"nha_van_chuyen", g.Carrier, "ma_van_don", g.TrackingNumber,
				"trang_thai", g.Status,
				"ban_giao_luc", g.ShippedAt.Format(time.RFC3339),
				"im_lang_gio", int(g.Silent.Hours()),
				"goi_y", "tra mã vận đơn trên hệ thống hãng vận chuyển rồi "+
					"cập nhật tay; KHÔNG tự đánh dấu đã giao")
		}

		// Tiền đang bị giữ lại vì những gói này — nói ra bằng số, vì đó là
		// thứ khiến việc được ưu tiên.
		log.Warn("số gói mất tin vận chuyển",
			"so_luong", len(parcel),
			"het_batch", len(parcel) == reconcileDeliveriesBatch,
			"anh_huong", "mỗi gói là một khoản phải trả nhà bán chưa chuyển "+
				"sang khả dụng")
		return nil
	}
}

// giaHangVanChuyen đọc giá nền tảng trả hãng từ cấu hình vận hành.
//
// Trả 0 khi CHƯA KHAI, và bên gọi không ghi bút toán nào — xem
// `payment.RecordCarrierCostOnHandover`. Đặt một con số mặc định sẽ làm lãi
// vận chuyển trông như một sự thật đã đo, trong khi không ai đo cả.
type carrierPrice struct{ cfg *opsconfig.Store }

func carrierPriceFrom(cfg *opsconfig.Store) payment.CarrierPricePort {
	return &carrierPrice{cfg: cfg}
}

func (g *carrierPrice) PricePerParcel(shipMethod string) int64 {
	if g.cfg == nil {
		return 0
	}
	switch shipMethod {
	case "EXPRESS":
		return int64(g.cfg.ReadInt(opsconfig.KeyCarrierCostExpress))
	case "STANDARD":
		return int64(g.cfg.ReadInt(opsconfig.KeyCarrierCostStandard))
	default:
		// Phương thức lạ: không đoán. Ghi một con số sai còn tệ hơn thiếu,
		// vì thiếu thì `cmd/doisoatso` báo, còn sai thì không ai biết.
		return 0
	}
}

// rollUpViews biến lượt xem sản phẩm thành tín hiệu nhu cầu loại VIEW.
//
// # Mắt xích mà tầm nhìn gọi tên
//
// docs/00-overview/vision.md nói rõ: không được để đứt ở khâu
// `Behavior Data → Demand Signal`, và gọi đó là chỗ đa số nền tảng thương
// mại điện tử đứt — dữ liệu hành vi nằm trong công cụ analytics của bên
// thứ ba, không quay ngược được vào quy trình lập kế hoạch sản phẩm.
//
// Đường thu hành vi (12/09) lấp nửa đầu: lượt xem nay được ghi lại. Hàm
// này là nửa sau.
//
// # Vì sao NỐI Ở ĐÂY chứ không trong module
//
// `analytics` không biết `supplychain` tồn tại, và ngược lại. Worker là
// tầng composition — nơi duy nhất được biết cả hai. Để module này gọi
// module kia sẽ tạo một phụ thuộc mà không quy tắc nghiệp vụ nào đòi hỏi.
//
// # Vì sao GOM chứ không ghi từng lượt
//
// Lượt xem có khối lượng lớn hơn mọi tín hiệu khác hai bậc. Ghi 1:1 làm
// bảng tín hiệu phình theo lưu lượng ĐỌC chứ không theo nhu cầu, và mọi
// phép tổng hợp về sau vẫn phải gom lại.
//
// Gom theo NGÀY × SẢN PHẨM, và `RecordCoalescedSignals` CẬP NHẬT dòng của cùng ngày
// thay vì thêm mới — nên chạy lại giữa ngày là an toàn và cho con số ĐÚNG,
// không phải con số cộng dồn. Đó là lý do job này không cần con trỏ.
func rollUpViews(
	a *analytics.Module, sc *supplychain.Module, log *slog.Logger,
) func(context.Context) error {
	return func(ctx context.Context) error {
		now := time.Now().UTC()

		// HÔM NAY và HÔM QUA.
		//
		// Hôm qua vẫn phải gom lại vì lượt xem sát nửa đêm có thể tới sau
		// lần chạy cuối của ngày đó — client gom lô rồi mới gửi.
		for _, day := range []time.Time{now, now.AddDate(0, 0, -1)} {
			first := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
			end := first.AddDate(0, 0, 1)

			byProduct, err := a.RollUpViews(ctx, first, end)
			if err != nil {
				return fmt.Errorf("gom lượt xem ngày %s: %w",
					first.Format("2006-01-02"), err)
			}
			if len(byProduct) == 0 {
				continue
			}

			reqs := make([]supplychain.SignalRequest, 0, len(byProduct))
			for productID, checkoutCount := range byProduct {
				reqs = append(reqs, supplychain.SignalRequest{
					Type:      supplychain.SignalView,
					ProductID: productID,
					Quantity:  checkoutCount,

					// Mốc là ĐẦU NGÀY, không phải lúc chạy job: tín hiệu
					// nói về nhu cầu của NGÀY ĐÓ, và đặt mốc theo lúc chạy
					// sẽ dồn cả hai ngày vào thời điểm hiện tại.
					OccurredAt: first.Format(time.RFC3339),

					// SourceID là NGÀY — cũng chính là khóa chống trùng.
					SourceType: "view_rollup",
					SourceID:   first.Format("2006-01-02"),
				})
			}

			if err := sc.RecordCoalescedSignals(ctx, reqs); err != nil {
				return fmt.Errorf("ghi tín hiệu lượt xem ngày %s: %w",
					first.Format("2006-01-02"), err)
			}
			log.InfoContext(ctx, "đã gom lượt xem thành tín hiệu nhu cầu",
				"ngày", first.Format("2006-01-02"), "số_sản_phẩm", len(reqs))
		}
		return nil
	}
}
