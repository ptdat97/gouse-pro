// Package app là GỐC LẮP GHÉP: nơi duy nhất biết tất cả các module và
// nối chúng lại với nhau.
//
// # Vì sao KHÔNG nằm trong internal/platform
//
// Backlog P0-7 từng ghi đích đến là `internal/platform/bootstrap`. Không
// dùng được: quy tắc R3 của archcheck cấm mọi thứ dưới `platform/` import
// module nghiệp vụ, và một gốc lắp ghép thì buộc phải import tất cả.
//
// Đó là ràng buộc ĐÚNG chứ không phải chỗ cần lách. Platform là tầng nền
// dùng chung; nó biết tới `order` hay `seller` là nó thôi trung lập và trở
// thành điểm phụ thuộc của cả hệ thống. Gốc lắp ghép thuộc về tầng TRÊN
// module, không phải tầng dưới.
//
// `internal/app` không phải platform, không phải module — archcheck không
// áp ràng buộc nào lên nó, đúng như một gốc lắp ghép cần.
//
// # Vì sao tách khỏi cmd/api
//
// Để TEST được. Trước khi tách, bộ route nằm trong `package main` nên
// không có cách nào dựng lại nó trong test — mọi test đầu-cuối phải gọi
// thẳng service Go, bỏ qua toàn bộ tầng HTTP: middleware xác thực, phân
// quyền, kiểm tra khóa idempotency, hình dạng JSON, mã trạng thái.
//
// Đó là khoảng trống có hậu quả thật: bốn lỗi lệch giữa đặc tả và cài đặt
// tìm được trong tháng 8 đều nằm ở đúng ranh giới HTTP này.
//
// P0-7 ghi rõ "chỉ làm nếu vướng thật, và phải quyết có ý thức". Việc
// dựng test tích hợp API (PH-3) là chỗ vướng thật đó.
//
// # Ba ràng buộc giữ nguyên từ P0-7
//
//	✗ KHÔNG dùng DI framework
//	✗ KHÔNG tạo trừu tượng hóa không cần thiết
//	✓ Dependency injection tường minh, giữ mẫu New(Config)
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/affiliate"
	"github.com/fashion-commerce/platform/internal/modules/analytics"
	analyticshttp "github.com/fashion-commerce/platform/internal/modules/analytics/interfaces/http"
	"github.com/fashion-commerce/platform/internal/modules/cart"
	"github.com/fashion-commerce/platform/internal/modules/catalog"
	"github.com/fashion-commerce/platform/internal/modules/checkout"
	"github.com/fashion-commerce/platform/internal/modules/customer"
	"github.com/fashion-commerce/platform/internal/modules/fulfillment"
	"github.com/fashion-commerce/platform/internal/modules/identity"
	"github.com/fashion-commerce/platform/internal/modules/inventory"
	inventoryhttp "github.com/fashion-commerce/platform/internal/modules/inventory/interfaces/http"
	"github.com/fashion-commerce/platform/internal/modules/marketplace"
	markethttp "github.com/fashion-commerce/platform/internal/modules/marketplace/interfaces/http"
	"github.com/fashion-commerce/platform/internal/modules/notification"
	"github.com/fashion-commerce/platform/internal/modules/order"
	"github.com/fashion-commerce/platform/internal/modules/payment"
	"github.com/fashion-commerce/platform/internal/modules/pricing"
	"github.com/fashion-commerce/platform/internal/modules/product"
	producthttp "github.com/fashion-commerce/platform/internal/modules/product/interfaces/http"
	"github.com/fashion-commerce/platform/internal/modules/promotion"
	"github.com/fashion-commerce/platform/internal/modules/recommendation"
	"github.com/fashion-commerce/platform/internal/modules/returns"
	"github.com/fashion-commerce/platform/internal/modules/seller"
	"github.com/fashion-commerce/platform/internal/modules/supplychain"
	"github.com/fashion-commerce/platform/internal/platform/apierror"
	"github.com/fashion-commerce/platform/internal/platform/audit"
	"github.com/fashion-commerce/platform/internal/platform/config"
	"github.com/fashion-commerce/platform/internal/platform/database"
	"github.com/fashion-commerce/platform/internal/platform/eventbus"
	"github.com/fashion-commerce/platform/internal/platform/httpserver"
	"github.com/fashion-commerce/platform/internal/platform/logger"
	"github.com/fashion-commerce/platform/internal/platform/metrics"
	"github.com/fashion-commerce/platform/internal/platform/opsconfig"
	"github.com/fashion-commerce/platform/internal/platform/privacy"
	"github.com/fashion-commerce/platform/internal/platform/token"
	"github.com/fashion-commerce/platform/internal/platform/webhook"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Build khởi tạo mọi module nghiệp vụ và nối phụ thuộc giữa chúng.
//
// db có thể nil khi chạy với kho lưu trữ in-memory. Module nào bắt buộc
// cần database sẽ tự từ chối khởi tạo — điều đó tốt hơn là khởi động rồi
// đổ vỡ ở request đầu tiên của khách.
func Build(
	ctx context.Context, cfg *config.Config, log *slog.Logger, db *database.DB,
) (Modules, error) {
	var err error
	_ = err
	// Khởi tạo các module nghiệp vụ. Mỗi module tự quản lý phụ thuộc bên
	// trong; main chỉ biết điểm vào công khai của nó.
	catalogModule, err := catalog.New(catalog.Config{
		Storage: cfg.Modules.Storage,
		DB:      db,
	})
	if err != nil {
		return Modules{}, err
	}

	// Module product PHỤ THUỘC catalog: nó gọi catalog để kiểm tra thương
	// hiệu và quyền bán (hàng rào chống hàng giả). Thứ tự khởi tạo phản ánh
	// đúng đồ thị phụ thuộc ở docs/10-roadmap/deliverables.md mục 4.
	//
	// product nhận catalogModule qua interface công khai catalog.API — nó
	// KHÔNG cầm được *application.Service của catalog.
	// Outbox cấp cho product để phát tín hiệu "tìm không ra kết quả".
	//
	// Chỉ có với PostgreSQL: outbox là một bảng. Với kho in-memory, tìm
	// kiếm vẫn chạy nhưng không ghi tín hiệu — chấp nhận được vì kho
	// in-memory chỉ dùng khi phát triển.
	var searchOutbox *eventbus.Outbox
	if db != nil {
		searchOutbox = eventbus.NewOutbox(db.Pool())
	}
	var productAudit *audit.Recorder
	if db != nil {
		productAudit = audit.NewRecorder(db.Pool())
	}

	productModule, err := product.New(product.Config{
		Storage: cfg.Modules.Storage,
		Catalog: catalogModule,
		DB:      db,
		Events:  searchOutbox,
		Audit:   productAudit,
	})
	if err != nil {
		return Modules{}, err
	}

	// Module pricing KHÔNG phụ thuộc module nào khác: nó chỉ giữ giá theo
	// sku_id và không cần biết sản phẩm là gì. Đây là lý do nó nằm cùng
	// tầng "dữ liệu chính" với catalog và product trong đồ thị phụ thuộc.
	pricingModule, err := pricing.New(pricing.Config{
		Storage: cfg.Modules.Storage,
		DB:      db,
	})
	if err != nil {
		return Modules{}, err
	}

	// Module inventory CHỈ chạy với PostgreSQL: cơ chế cốt lõi của nó là
	// khóa lạc quan, thứ không kiểm chứng được bằng bộ nhớ. Với kho
	// in-memory, module này đơn giản là KHÔNG được khởi tạo — thà thiếu
	// tính năng còn hơn có một bản giả tạo cảm giác an toàn sai.
	var (
		inventoryModule      *inventory.Module
		marketplaceModule    *marketplace.Module
		paymentModule        *payment.Module
		orderModule          *order.Module
		customerModule       *customer.Module
		notificationModule   *notification.Module
		cartModule           *cart.Module
		checkoutModule       *checkout.Module
		fulfillmentModule    *fulfillment.Module
		returnsModule        *returns.Module
		promotionModule      *promotion.Module
		analyticsModule      *analytics.Module
		recommendationModule *recommendation.Module
		identityModule       *identity.Module

		// ownBrandSellerID cần ở bước nạp dữ liệu mẫu bên dưới: offer phải
		// đứng tên một nhà bán CÓ THẬT.
		ownBrandSellerID string
		sellerModule     *seller.Module
		auditRecorder    *audit.Recorder
		opsConfigStore   *opsconfig.Store
	)
	if cfg.Modules.Storage == "postgres" {
		// Audit log là năng lực platform (ADR-0011), không phải module —
		// nên nó được khởi tạo ở đây và trao cho những nơi cần ghi vết.
		auditRecorder = audit.NewRecorder(db.Pool())

		// Tham số vận hành sửa được lúc chạy.
		//
		// Tạo TRƯỚC các module dùng nó: module nhận store lúc khởi tạo,
		// và nil nghĩa là dùng ngưỡng mặc định đã biên dịch.
		//
		// Nạp lỗi KHÔNG chặn khởi động — mọi tham số rơi về mặc định, đúng
		// bằng hành vi của hệ thống trước khi có tính năng này.
		opsConfigStore = opsconfig.NewStore(ctx, db.Pool())

		// Bộ phát hành access token. Khóa được kiểm tra độ dài ở CẢ config
		// lẫn token — config chặn sớm với thông báo hướng dẫn được, token
		// chặn lần cuối cho mọi đường khởi tạo khác.
		issuer, err := token.NewIssuer(token.Config{Secret: cfg.Auth.JWTSecret})
		if err != nil {
			return Modules{}, err
		}

		// identity CHỈ chạy với PostgreSQL: email duy nhất và token duy
		// nhất dựa vào chỉ mục UNIQUE. Kiểm tra trước khi ghi vẫn lọt khi
		// hai request đăng ký cùng lúc, và hai tài khoản cùng email là bế
		// tắc chỉ quản trị viên gỡ được.
		identityModule, err = identity.New(identity.Config{
			Storage:      "postgres",
			DB:           db,
			Log:          log,
			Issuer:       issuer,
			SecureCookie: cfg.Auth.SecureCookie,
		})
		if err != nil {
			return Modules{}, err
		}
		if !cfg.Auth.SecureCookie {
			log.Warn("cookie refresh token KHÔNG bật cờ Secure — " +
				"chỉ chấp nhận được khi phát triển trên http://localhost")
		}

		inventoryModule, err = inventory.New(inventory.Config{
			// Trần số lượng nghiệp vụ sửa được từ giao diện quản trị.
			OpsConfig: opsConfigStore,
			Storage:   "postgres",
			DB:        db,

			// Outbox để phát tín hiệu HẾT HÀNG cho supply-chain.
			Events: eventbus.NewOutbox(db.Pool()),
		})
		if err != nil {
			return Modules{}, err
		}
		// Chỉ báo giám sát: reservation quá hạn chưa dọn.
		//
		// Con số này tăng dần nghĩa là tiến trình dọn đã ngừng chạy, và
		// hàng đang bị khóa mà không ai biết — cuối cùng không bán được gì
		// (docs/04-modules/inventory.md mục 6.3 và 13).
		pending, err := inventoryModule.Service().CountExpiredPending(ctx)
		if err != nil {
			return Modules{}, fmt.Errorf("kiểm tra giữ hàng quá hạn: %w", err)
		}
		log.Info("module inventory đã sẵn sàng (khóa lạc quan)",
			"reservation_qua_han_chua_don", pending)

		// seller và marketplace cũng cần PostgreSQL. Thứ tự khởi tạo phản
		// ánh đồ thị phụ thuộc: marketplace gọi cả bốn module kia.
		// Audit truyền vào để thao tác nhạy cảm (đình chỉ nhà bán) ghi vết
		// trong CÙNG giao dịch với việc đổi trạng thái.
		// Khóa mã hóa có thể rỗng khi phát triển: module vẫn khởi tạo,
		// nhưng mọi hồ sơ đăng ký kèm tài khoản ngân hàng sẽ bị TỪ CHỐI.
		// Thà không nhận còn hơn lưu số tài khoản ở dạng rõ.
		var cipher *privacy.Cipher
		if cfg.Auth.EncryptionKey != "" {
			cipher, err = privacy.NewCipher(cfg.Auth.EncryptionKey)
			if err != nil {
				return Modules{}, fmt.Errorf("app: khóa mã hóa: %w", err)
			}
		}

		sellerModule, err = seller.New(seller.Config{
			Storage:   "postgres",
			DB:        db,
			Audit:     auditRecorder,
			Encrypted: cipher,
			OpsConfig: opsConfigStore,
			Owners:    &shopOwnerGranter{identity: identityModule},
		})
		if err != nil {
			return Modules{}, err
		}

		// Own brand là một seller INTERNAL, không phải đường đi riêng —
		// nhờ vậy đơn lẫn own brand và hàng seller đi CHUNG một luồng.
		ownBrand, err := sellerModule.Service().EnsureInternalSeller(
			ctx, "Lumière", seller.InternalSellerSlug)
		if err != nil {
			return Modules{}, fmt.Errorf("tạo seller nội bộ: %w", err)
		}

		marketplaceModule, err = marketplace.New(marketplace.Config{
			Storage:   "postgres",
			DB:        db,
			Catalog:   catalogModule,
			Product:   productModule,
			Seller:    sellerModule,
			Inventory: inventoryModule,
			OpsConfig: opsConfigStore,

			// Khung giá: chặn giá ngoài khung TRƯỚC khi offer được lưu
			// (ADR-0023). `pricing` dựng ở trên, nên thứ tự đã đúng.
			Pricing: pricingModule,
		})
		if err != nil {
			return Modules{}, err
		}
		ownBrandSellerID = ownBrand.ID().String()
		log.Info("module seller và marketplace đã sẵn sàng",
			"own_brand_seller_id", ownBrandSellerID)

		// payment và order cũng CHỈ chạy với PostgreSQL, vì cùng một lý do
		// nhưng ở hai chỗ khác nhau: sổ cái cần trigger chặn UPDATE/DELETE,
		// còn đơn hàng cần ràng buộc UNIQUE trên khóa idempotency. Cả hai
		// đều là thứ chỉ database cưỡng chế được dưới tải song song.
		// Audit truyền vào để điều chỉnh sổ cái ghi vết trong CÙNG giao
		// dịch với bút toán — thao tác nhạy cảm nhất hệ thống.
		paymentModule, err = payment.New(payment.Config{
			Storage: "postgres",
			DB:      db,
			Audit:   auditRecorder,
		})
		if err != nil {
			return Modules{}, err
		}

		// Rà soát sổ sách ngay lúc khởi động: Σ DEBIT phải bằng Σ CREDIT.
		// Lệch nghĩa là có bút toán không cân bằng đã lọt vào database —
		// sự cố nghiêm trọng, cần biết ngay chứ không đợi job hàng ngày.
		integrity, err := paymentModule.CheckIntegrity(ctx)
		if err != nil {
			return Modules{}, fmt.Errorf("rà soát toàn vẹn sổ sách: %w", err)
		}
		if !integrity.IsHealthy {
			log.Error("SỔ SÁCH KHÔNG CÂN BẰNG",
				"tong_ghi_no", integrity.TotalDebit,
				"tong_ghi_co", integrity.TotalCredit,
				"chenh_lech", integrity.Difference,
				"but_toan_lech", integrity.UnbalancedEntryIDs)
		}

		// Audit truyền vào để endpoint quản trị ghi vết: xem chi tiết đơn
		// (dữ liệu cá nhân khách) và hủy đơn.
		orderModule, err = order.New(order.Config{
			Storage: "postgres",
			DB:      db,
			Audit:   auditRecorder,
			Events:  eventbus.NewOutbox(db.Pool()),
			// Hạn đổi trả để NÓI CHO KHÁCH còn bao lâu. Cùng tham số mà
			// fulfillment dùng để chuyển tiền và returns dùng để từ chối.
			OpsConfig: opsConfigStore,
		})
		if err != nil {
			return Modules{}, err
		}
		log.Info("module payment và order đã sẵn sàng",
			"but_toan_da_ra_soat", integrity.CheckedEntries,
			"so_sach_can_bang", integrity.IsHealthy)

		// customer giữ HỒ SƠ KHÁCH HÀNG — khác với tài khoản đăng nhập của
		// identity. Ở đây nó có một việc: đổi user_id lấy customer_id để
		// giỏ hàng của người đã đăng nhập gắn đúng hồ sơ.
		// Notification dựng ở API để gửi thư XÁC MINH EMAIL trực tiếp.
		//
		// Đa số thông báo đi qua event và do worker gửi. Thư xác minh thì
		// KHÔNG: nó phải tới ngay sau khi khách bấm đăng ký, và
		// `notification.API` khai rõ đường gửi trực tiếp dành cho đúng
		// loại này ("ví dụ mã OTP").
		//
		// Cùng database, cùng bảng chống gửi trùng — hai tiến trình cùng
		// ghi vào một nhật ký gửi là chuyện bình thường và đã có chỉ mục
		// UNIQUE lo.
		notificationModule, err = notification.New(notification.Config{
			Storage: "postgres", DB: db, Log: log,

			// Nối TRỄ: `customerModule` được dựng ở dưới (nó cần
			// notification để gửi thư xác minh email). Closure đọc biến
			// lúc GỌI, và mọi lời gọi đều xảy ra sau khi dựng xong.
			Customer: notification.CustomerPortFunc{
				Email: func(ctx context.Context, customerID string) (string, error) {
					if customerModule == nil {
						return "", nil
					}
					v, err := customerModule.GetCustomer(ctx, customerID)
					if err != nil {
						return "", err
					}
					return v.Email, nil
				},
				Consent: func(ctx context.Context, customerID, kind string) (bool, error) {
					if customerModule == nil {
						return false, nil
					}
					return customerModule.HasConsent(ctx, customerID, kind)
				},
			},
		})
		if err != nil {
			return Modules{}, err
		}

		customerModule, err = customer.New(customer.Config{
			Storage: "postgres",
			DB:      db,

			// Identity để khách ĐĂNG KÝ được: một lần đăng ký sinh ra tài
			// khoản đăng nhập (identity) VÀ hồ sơ mua hàng (customer).
			Identity: identityModule,

			// Notifier để gửi thư XÁC MINH EMAIL (P3-15) — bước mở đường
			// gộp lịch sử đơn vãng lai.
			Notifier: &sendEmailVerification{api: notificationModule},

			// Orders để CHUYỂN CHỦ các đơn vãng lai sau khi xác minh.
			// Đây mới là chỗ giữ lịch sử mua hàng của khách vãng lai.
			Orders: orderModule,

			// Audit để endpoint quản trị ghi vết mọi lần nhân viên MỞ hồ sơ
			// khách — tên, email, số điện thoại.
			Audit:  auditRecorder,
			Events: eventbus.NewOutbox(db.Pool()),
		})
		if err != nil {
			return Modules{}, err
		}

		// cart cần bốn module để đồng bộ giá và tình trạng hàng.
		//
		// LƯU Ý khi đọc đoạn này: KHÔNG có inventory.Reserve ở đây. Giỏ
		// hàng chỉ ĐỌC tồn kho để hiển thị, không giữ chỗ — giữ chỗ ở giỏ
		// nghĩa là khách bỏ quên hai tuần thì hàng khóa hai tuần.
		cartModule, err = cart.New(cart.Config{
			Storage:     "postgres",
			DB:          db,
			Marketplace: marketplaceModule,
			Product:     productModule,
			Seller:      sellerModule,
			Inventory:   inventoryModule,
			Events:      eventbus.NewOutbox(db.Pool()),
		})
		if err != nil {
			return Modules{}, err
		}
		log.Info("module cart đã sẵn sàng (giỏ KHÔNG giữ tồn kho)")

		// checkout là module ĐIỀU PHỐI: nó gọi bốn module trên và là nơi
		// DUY NHẤT trong hệ thống khóa tồn kho cho khách.
		// API GHI event vào outbox; WORKER phát chúng đi.
		//
		// Tách hai việc là chủ ý: request của khách không phải chờ chín
		// bên nhận xử lý xong, và một bên nhận lỗi không làm hỏng việc
		// đặt hàng.
		// returns đảo ngược cả ba: đơn hàng, tồn kho, sổ cái. Thiếu bất kỳ
		// module nào thì returns.New từ chối khởi tạo.
		// promotion phục vụ checkout qua Go, không có tầng HTTP riêng.
		//
		// Nối nó vào là điều kiện để mã giảm giá hoạt động: thiếu, route
		// coupon trả "chưa sẵn sàng", và CompleteCheckout không phân bổ
		// được phần giảm xuống dòng hàng.
		promotionModule, err = promotion.New(promotion.Config{
			Storage: "postgres",
			DB:      db,
		})
		if err != nil {
			return Modules{}, err
		}

		// analytics: CHỈ để nhận dữ liệu hành vi từ storefront.
		//
		// Việc tính chỉ số vẫn do worker chạy — API không tính gì, nên hai
		// tiến trình không tranh nhau ghi cùng bảng chỉ số.
		analyticsModule, err = analytics.New(analytics.Config{
			Storage: "postgres",
			DB:      db,
			Log:     log,
		})
		if err != nil {
			return Modules{}, err
		}

		// recommendation dựng SAU product: nó tra SKU về thương hiệu và
		// size qua API công khai của product.
		recommendationModule, err = recommendation.New(recommendation.Config{
			Storage: "postgres",
			DB:      db,
			Product: recommendation.NewProductPort(productModule),
		})
		if err != nil {
			return Modules{}, err
		}

		returnsModule, err = returns.New(returns.Config{
			Storage:   "postgres",
			DB:        db,
			Order:     orderModule,
			Payment:   paymentModule,
			Inventory: inventoryModule,
			Owner:     &sellerOwner{sellers: sellerModule},
			// Hạn đổi trả: cùng tham số mà fulfillment dùng để biết khi
			// nào chuyển tiền cho nhà bán. Thiếu nó thì hạn không được
			// cưỡng chế và khách trả hàng sau bao lâu cũng được.
			OpsConfig: opsConfigStore,
			Events:    eventbus.NewOutbox(db.Pool()),
		})
		if err != nil {
			return Modules{}, err
		}

		// Fulfillment dựng TRƯỚC checkout: checkout gọi
		// `EstimateShipping` để tính phí vận chuyển (checkout.md mục 7).
		//
		// Không tạo phụ thuộc vòng — fulfillment không biết gì về checkout,
		// nó chỉ nghe event `checkout.completed` qua outbox.
		fulfillmentModule, err = fulfillment.New(fulfillment.Config{
			Storage: "postgres",
			DB:      db,
			Events:  eventbus.NewOutbox(db.Pool()),

			// Ngưỡng chấm hiệu suất nhà bán sửa được từ giao diện quản trị.
			OpsConfig: opsConfigStore,
		})
		if err != nil {
			return Modules{}, err
		}

		checkoutModule, err = checkout.New(checkout.Config{
			Storage:     "postgres",
			DB:          db,
			Cart:        cartModule,
			Product:     productModule,
			Inventory:   inventoryModule,
			Marketplace: marketplaceModule,
			Order:       orderModule,
			Seller:      sellerModule,
			Promotion:   promotionModule,
			Payment:     paymentModule,
			Fulfillment: fulfillmentModule,

			// Thuế suất và ngưỡng miễn phí ship sửa được từ giao diện
			// quản trị — hai con số KINH DOANH, đúng loại mà ADR-0015 cho
			// vào sổ đăng ký.
			OpsConfig: opsConfigStore,

			Events: eventbus.NewOutbox(db.Pool()),
		})
		if err != nil {
			return Modules{}, err
		}

		// Chỉ báo giám sát: phiên quá hạn chưa dọn.
		//
		// Con số này tăng dần nghĩa là tiến trình dọn đã ngừng chạy, và
		// hàng đang bị khóa cho những phiên đã chết — cuối cùng không bán
		// được gì dù kho vẫn đầy.
		stalePending, err := checkoutModule.CountExpiredPending(ctx)
		if err != nil {
			return Modules{}, fmt.Errorf("kiểm tra phiên thanh toán quá hạn: %w", err)
		}

		// Chỉ báo giám sát: phiên ĐÃ TẠO ĐƠN mà chuỗi hoàn tất chưa xong.
		//
		// Những phiên này CỐ Ý nằm ngoài tầm job dọn — nhả hàng của chúng
		// là nhả hàng của một đơn có thật. Cái giá là hàng nằm giữ vô thời
		// hạn, và đánh đổi "thà hàng chết còn hơn hàng ma" chỉ đứng vững
		// nếu hàng chết ĐẾM ĐƯỢC.
		//
		// Khác 0 nghĩa là có đơn hàng với phiên chưa đóng: cần đối soát,
		// không phải chờ nó tự khỏi.
		stuck, err := checkoutModule.CountStuckCompletions(ctx)
		if err != nil {
			return Modules{}, fmt.Errorf("kiểm tra phiên kẹt sau khi tạo đơn: %w", err)
		}
		if stuck > 0 {
			log.Error("CÓ PHIÊN ĐÃ TẠO ĐƠN NHƯNG CHƯA HOÀN TẤT",
				"số_lượng", stuck,
				"hệ_quả", "hàng của các đơn này đang bị giữ và không tự nhả")
		}
		// Chỉ báo giám sát: event chưa phát và event đã bỏ cuộc.
		//
		// Dead letter khác 0 nghĩa là có sự thật nghiệp vụ không tới được
		// bên nhận — đơn đã đặt mà tồn kho chưa cập nhật.
		outboxStats, err := eventbus.NewOutbox(db.Pool()).Stats(ctx)
		if err != nil {
			return Modules{}, fmt.Errorf("kiểm tra outbox: %w", err)
		}
		if outboxStats.DeadLettered > 0 {
			log.Error("CÓ EVENT KHÔNG PHÁT ĐƯỢC",
				"số_lượng", outboxStats.DeadLettered,
				"gợi_ý", "xem cột last_error trong bảng event_outbox")
		}

		// fulfillment là góc nhìn vận hành: seller làm việc với module này,
		// KHÔNG với order — Order chứa dòng hàng của mọi seller trong đơn.
		log.Info("module checkout đã sẵn sàng (giữ hàng + đóng băng giá)",
			"phien_qua_han_chua_don", stalePending,
			"event_cho_phat", outboxStats.Pending,
			"event_bo_cuoc", outboxStats.DeadLettered)
	} else {
		log.Warn("bỏ qua inventory, seller, marketplace, payment, order, " +
			"cart, checkout: cần MODULES_STORAGE=postgres")
	}
	_, _, _, _ = paymentModule, cartModule, checkoutModule, fulfillmentModule

	// Nạp dữ liệu mẫu ở môi trường phát triển.
	//
	// Với in-memory: bắt buộc, vì kho rỗng lúc khởi động và không nạp thì
	// mọi endpoint trả 404.
	//
	// Với postgres: chỉ nạp LẦN ĐẦU. SeedDemo tự kiểm tra và bỏ qua nếu đã
	// có dữ liệu — nạp lại sẽ vi phạm UNIQUE và làm tiến trình chết.
	if cfg.Env == config.EnvDevelopment {
		// Thương hiệu own-brand phải CHỈ ĐỊNH nhà bán, nếu không hàng rào
		// chống hàng giả chặn mọi offer cho nó — kể cả của nền tảng.
		seeded, err := catalog.SeedDemo(ctx, catalogModule, catalog.SeedInput{
			OwnBrandSellerID: ids.ID(ownBrandSellerID),
		})
		if err != nil {
			return Modules{}, fmt.Errorf("nạp dữ liệu mẫu catalog: %w", err)
		}
		if seeded.AlreadySeeded {
			log.Info("database đã có dữ liệu, bỏ qua nạp dữ liệu mẫu")
		} else {

			// Sản phẩm mẫu phải trỏ tới thương hiệu và danh mục vừa tạo ở
			// trên — nếu bịa định danh, hàng rào kiểm tra thương hiệu sẽ
			// chặn ngay.
			seededProducts, err := product.SeedDemo(ctx, productModule, product.SeedInput{
				BrandID:      seeded.OwnBrandID,
				CollectionID: seeded.LaunchedColID,
				CategoryID:   seeded.MenTopsCategoryID,
			})
			if err != nil {
				return Modules{}, fmt.Errorf("nạp dữ liệu mẫu product: %w", err)
			}

			// Giá gắn với SKU CÓ THẬT vừa tạo ở trên.
			seededPrices, err := pricing.SeedDemo(ctx, pricingModule, pricing.SeedInput{
				SKUIDs: seededProducts.SKUIDs,
			})
			if err != nil {
				return Modules{}, fmt.Errorf("nạp dữ liệu mẫu pricing: %w", err)
			}

			// Offer và tồn kho — HAI MẮT XÍCH cuối để dữ liệu mẫu MUA ĐƯỢC.
			//
			// Thiếu chúng thì catalog đầy sản phẩm mà giỏ hàng vĩnh viễn
			// rỗng: khách mua OFFER chứ không mua SKU, và `startCheckout`
			// luôn thất bại "không đủ hàng" nếu không có tồn kho.
			//
			// Thứ tự bắt buộc: offer trước, tồn kho sau — cả hai đều trỏ
			// tới SKU vừa tạo, và offer còn cần seller có thật.
			seededOffers, err := marketplace.SeedDemo(ctx, marketplaceModule,
				marketplace.SeedInput{
					SellerID:    ownBrandSellerID,
					SKUIDs:      seededProducts.SKUIDs,
					PriceAmount: 490000,
				})
			if err != nil {
				return Modules{}, fmt.Errorf("nạp dữ liệu mẫu marketplace: %w", err)
			}

			seededStock, err := inventory.SeedDemo(ctx, inventoryModule,
				inventory.SeedInput{
					SKUIDs:   seededProducts.SKUIDs,
					Quantity: 100,
				})
			if err != nil {
				return Modules{}, fmt.Errorf("nạp dữ liệu mẫu inventory: %w", err)
			}

			// Ghi ID ra log: ULID sinh mới mỗi lần nạp nên không gọi thử
			// được nếu không biết chúng.
			log.Warn("đã nạp dữ liệu mẫu — chỉ dành cho môi trường phát triển",
				"storage", cfg.Modules.Storage,
				"brand_id", seeded.OwnBrandID,
				"third_party_brand_id", seeded.ThirdPartyID,
				"collection_id", seeded.LaunchedColID,
				"unlaunched_collection_id", seeded.UnlaunchedColID,
				"category_id", seeded.MenTopsCategoryID,
				"product_id", seededProducts.ActiveProductID,
				"draft_product_id", seededProducts.DraftProductID,
				"sku_code", seededProducts.SKUCode,
				"priced_sku_id", seededPrices.PricedSKUID,
				"clearance_sku_id", seededPrices.ClearanceSKUID,
				"seller_id", ownBrandSellerID,
				"offer_ids", seededOffers.OfferIDs,
				"stock_location_id", seededStock.LocationID,
				"so_sku_co_hang", len(seededStock.StockedSKUIDs),
			)
		}
	}

	// supplychain là EXTENSION: tháo ra thì mất tín hiệu nhu cầu cho sản
	// xuất, khách vẫn mua được hàng.
	//
	// # Vì sao nó được dựng ở lớp API
	//
	// Việc ghi tín hiệu CHẠY ở worker. Nó nằm đây để BÀI TEST TÍCH HỢP đi
	// qua được đường ấy — cùng lý do `notification`, `analytics` và
	// `affiliate` nằm đây.
	//
	// Tới 01/10/2026 nó KHÔNG có trong `Modules`, nên bộ bên nhận của test
	// thiếu `supplychain.NewSignalHandler` và bánh đà dữ liệu hành vi →
	// sản xuất không có bài test nào đi qua. Chú thích cũ của
	// `registerReceivers` đã ghi khoảng trống ấy, nhưng "đã ghi" không phải
	// "đã gác" — xem P3-90.
	//
	// Nó KHÔNG đăng ký route nào: màn hình lập kế hoạch sản xuất là Phase 3.
	var supplyModule *supplychain.Module
	if db != nil {
		supplyModule, err = supplychain.New(supplychain.Config{
			Storage: "postgres",
			DB:      db,
		})
		if err != nil {
			return Modules{}, err
		}
	}

	// affiliate là EXTENSION (ADR-0021): bỏ nó ra thì khách vẫn mua được
	// hàng, tiền vẫn vào sổ, hàng vẫn rời kho — chỉ mất phần ghi công cho
	// creator.
	//
	// # Vì sao nó được dựng ở lớp API, không chỉ ở worker
	//
	// Việc quy công CHẠY ở worker: cả ba bên nhận event của nó đăng ký ở
	// `cmd/worker`. Nó nằm đây để BÀI TEST TÍCH HỢP đi qua được đường ấy —
	// cùng lý do `notification` nằm đây. Không có nó thì chuỗi
	// giỏ→phiên→đơn→hoa hồng chỉ chạy ở worker và không bài test nào ở lớp
	// này chứng minh được tiền về đúng creator.
	//
	// Nó KHÔNG đăng ký route nào: màn hình cho creator cần module `creator`,
	// và đó là Phase 2.
	//
	// KHÔNG module nào nhận nó vào — chiều phụ thuộc chỉ đi affiliate →
	// order. Đó chính là điều ADR-0021 đem module này ra để đo.
	var affiliateModule *affiliate.Module
	if db != nil {
		affiliateModule, err = affiliate.New(affiliate.Config{
			Storage: "postgres",
			DB:      db,
			Order:   orderModule,
			Log:     log,
		})
		if err != nil {
			return Modules{}, err
		}
	}

	return Modules{
		catalog:        catalogModule,
		product:        productModule,
		identity:       identityModule,
		marketplace:    marketplaceModule,
		seller:         sellerModule,
		payment:        paymentModule,
		order:          orderModule,
		customer:       customerModule,
		cart:           cartModule,
		checkout:       checkoutModule,
		fulfillment:    fulfillmentModule,
		returns:        returnsModule,
		promotion:      promotionModule,
		analytics:      analyticsModule,
		notification:   notificationModule,
		recommendation: recommendationModule,
		inventory:      inventoryModule,
		affiliate:      affiliateModule,
		pricing:        pricingModule,
		supplychain:    supplyModule,
		audit:          auditRecorder,
		opsConfig:      opsConfigStore,
	}, nil
}

type Modules struct {
	catalog     *catalog.Module
	product     *product.Module
	identity    *identity.Module
	marketplace *marketplace.Module
	seller      *seller.Module
	payment     *payment.Module
	order       *order.Module
	customer    *customer.Module
	cart        *cart.Module
	checkout    *checkout.Module
	fulfillment *fulfillment.Module
	returns     *returns.Module
	promotion   *promotion.Module
	inventory   *inventory.Module

	// recommendation giữ read model gợi ý size, dựng từ event.
	//
	// Chiều phụ thuộc chỉ có MỘT: recommendation → product. `product` khai
	// một cổng hẹp ở tầng interfaces và được nối ở đây, nên không có vòng
	// (ADR-0019).
	recommendation *recommendation.Module

	// affiliate quy công đơn cho creator. Nil khi chạy với kho in-memory:
	// chống quy công trùng dựa vào ràng buộc UNIQUE ở tầng database.
	affiliate *affiliate.Module

	// supplychain ghi TÍN HIỆU NHU CẦU từ hành vi khách.
	//
	// Nil khi chạy với kho in-memory: toàn bộ giá trị của module nằm ở chỗ
	// dữ liệu SỐNG SÓT, nên một bản in-memory mất đúng thứ nó tồn tại để
	// giữ.
	supplychain *supplychain.Module

	// pricing giữ KHUNG GIÁ ràng buộc nhà bán (ADR-0023).
	//
	// Nằm ở đây để bài test tích hợp dựng được khung giá rồi khẳng định
	// `marketplace` chặn thật. Trước 01/10/2026 nó không có trong `Modules`,
	// và hệ quả là không bài nào ở lớp này đi qua đường khung giá — cùng
	// khoảng trống đã làm `inventory.NewReleaseHandler` lọt nhiều tháng
	// (P3-86).
	pricing *pricing.Module

	// analytics nằm ở đây CHỈ để phơi bày đường thu dữ liệu hành vi.
	//
	// Việc tính chỉ số vẫn do worker chạy; API không tính gì. Nhưng nửa
	// ĐẦU phễu — xem sản phẩm, tìm kiếm — chỉ tồn tại ở trình duyệt, nên
	// nếu API không nhận thì dữ liệu ấy không bao giờ tồn tại.
	analytics *analytics.Module

	// notification dựng ở API để gửi thư xác minh email trực tiếp; nó
	// được giữ lại ở đây để TEST TÍCH HỢP đăng ký được bên nhận
	// `NewOrderNotifier`.
	//
	// Không có nó thì đường thư giao dịch — thư báo đặt hàng, thư báo đã
	// giao — chỉ chạy ở worker và không bài test nào ở lớp này đi qua.
	notification *notification.Module

	// audit là năng lực platform (ADR-0011), không phải module — nhưng nó
	// cũng cần nối route nên đi cùng chỗ này.
	audit *audit.Recorder

	// opsConfig giữ tham số vận hành sửa được lúc chạy.
	opsConfig *opsconfig.Store
}

// OpsConfig trả bộ tham số vận hành cho GỐC TIẾN TRÌNH.
//
// Cần phơi ra vì vòng nạp lại định kỳ phải chạy ở cmd/, không phải trong
// Build: Build chạy lại ở mỗi bài test tích hợp, và mỗi lần sẽ thả thêm
// một goroutine không ai dừng.
func (m Modules) OpsConfig() *opsconfig.Store { return m.opsConfig }

// registerRoutes gắn các route vào mux.
//
// Khi có module nghiệp vụ, mỗi module tự đăng ký route của mình ở đây —
// đó là điểm nối duy nhất giữa main và các module.
func RegisterRoutes(
	mux *http.ServeMux,
	cfg *config.Config,
	log *slog.Logger,
	db *database.DB,
	m Modules,

	// version chỉ dùng cho endpoint /version. Truyền vào thay vì đọc biến
	// toàn cục: biến đó do linker đặt lúc build và chỉ có ở cmd/, nên gói
	// này không được phụ thuộc vào nó.
	version string,
) {
	catalogModule := m.catalog
	productModule := m.product
	identityModule := m.identity
	marketplaceModule := m.marketplace
	sellerModule := m.seller
	paymentModule := m.payment
	orderModule := m.order
	auditRecorder := m.audit

	// Mỗi module tự đăng ký route của mình. main không biết đường dẫn hay
	// hình dạng response của module nào — nó chỉ trao mux.
	catalogModule.RegisterRoutes(mux, log)

	// Trang chi tiết sản phẩm kèm GỢI Ý SIZE.
	//
	// Cổng nil thì trang vẫn chạy, chỉ không có gợi ý — gợi ý là tính năng
	// tăng cường, hỏng nó không được làm hỏng việc bán hàng.
	//
	// CHUỖI MIDDLEWARE là bắt buộc, không phải trang trí: gợi ý cần biết
	// khách là ai, và `ShopperFrom` chỉ có dữ liệu khi request đi qua
	// `OptionalAuth` + `ResolveShopper…`. Thiếu nó thì `CustomerID` rỗng
	// với MỌI người gọi và trường `size_recommendation` không bao giờ
	// xuất hiện — đúng tình trạng đo được trên môi trường thật 16/09.
	//
	// Bản CHỈ ĐỌC: trang xem hàng không được đặt cookie phiên vãng lai
	// vào trình duyệt của người mới lướt.
	productMux := http.NewServeMux()
	productModule.RegisterRoutesWithSizeSuggestion(
		productMux, sizeSuggestionFrom(m.recommendation), log)
	{
		chain := []httpserver.Middleware{
			httpserver.ResolveShopperReadOnly(customerFrom(m.customer)),
		}
		if identityModule != nil {
			chain = append([]httpserver.Middleware{
				httpserver.OptionalAuth(identityModule),
			}, chain...)
		}
		h := httpserver.Chain(productMux, chain...)

		// Liệt kê đường dẫn ở đây, cùng cách `registerShoppingRoutes` làm:
		// mux con phải được gắn theo từng tuyến, không gắn được cả khối.
		mux.Handle("GET /api/v1/products", h)
		mux.Handle("GET /api/v1/products/sizes", h)
		mux.Handle("GET /api/v1/products/{product_id}", h)
		mux.Handle("GET /api/v1/search", h)
	}

	// Offer của sản phẩm — công khai, khách vãng lai xem được.
	if marketplaceModule != nil {
		marketplaceModule.RegisterRoutes(mux, log)
	}

	// THU DỮ LIỆU HÀNH VI — công khai, không xác thực.
	//
	// Không xác thực vì phần lớn lưu lượng cần đo là khách CHƯA đăng nhập:
	// bắt đăng nhập mới ghi được thì phễu chỉ còn khúc đã chuyển đổi, tức
	// là đúng khúc ta đã đo được rồi.
	//
	// Bù lại bằng ba hàng rào ở tầng module: danh sách tên sự kiện ĐÓNG,
	// trần 50 sự kiện mỗi lô, và giới hạn theo phiên với ngưỡng đọc từ cấu
	// hình vận hành.
	if m.analytics != nil {
		analyticshttp.NewHandler(m.analytics,
			analyticshttp.NewSessionLimit(func() int {
				if m.opsConfig == nil {
					return 0
				}
				return m.opsConfig.ReadInt(opsconfig.KeyMaxEventsPerSession)
			}, time.Minute),
			log).Register(mux)
	}

	// Hồ sơ nhà bán — công khai, và đi CÙNG CẶP với offer ở trên.
	//
	// Endpoint offer chỉ trả `seller_id`; trang tự tra tên theo lô qua
	// đường này. Thiếu nó thì trang "Chọn nhà bán" liệt kê được giá nhưng
	// không nói được đang mua của ai.
	if sellerModule != nil {
		sellerModule.RegisterPublicRoutes(mux, log)

		// Đăng ký làm nhà bán: CẦN đăng nhập, KHÔNG cần vai trò nào.
		//
		// Bọc RequireRole("SELLER_OWNER") ở đây sẽ khiến chỉ nhà bán mới
		// đăng ký được làm nhà bán, và không ai vào được vòng.
		if identityModule != nil {
			applyMux := http.NewServeMux()
			sellerModule.RegisterApplyRoute(applyMux, log)
			mux.Handle("POST /api/v1/sellers", httpserver.Chain(
				applyMux,
				httpserver.Auth(identityModule),
				httpserver.RequireIdempotencyKey(),
			))
		}
	}

	registerShoppingRoutes(mux, log, m)

	if identityModule != nil {
		// Endpoint công khai: login, refresh, logout.
		//
		// ĐĂNG NHẬP đi qua giới hạn tần suất riêng, chỉ đếm lượt THẤT BẠI.
		//
		// Đây là lớp THỨ HAI. Lớp thứ nhất là khóa theo tài khoản trong
		// identity (5 lượt sai → khóa 15 phút), và nó đã chặn việc dò mật
		// khẩu của MỘT tài khoản.
		//
		// Lớp này bịt kiểu tấn công mà lớp kia không thấy: rải một mật khẩu
		// phổ biến lên hàng nghìn email khác nhau. Mỗi tài khoản chỉ sai
		// một lần nên không tài khoản nào bị khóa — chỉ nhìn từ phía ĐƯỜNG
		// MẠNG mới thấy bất thường.
		//
		// Vì sao chỉ đếm lượt thất bại: xem `httpserver.RateLimitFailures`.
		//
		// REFRESH và LOGOUT không giới hạn: cả hai đòi một token đã cấp,
		// nên chúng không trả lời được câu hỏi nào cho người chưa có gì
		// trong tay.
		authMux := http.NewServeMux()
		identityModule.RegisterRoutes(authMux, log)

		mux.Handle("POST /api/v1/auth/login", httpserver.Chain(
			authMux,
			httpserver.RateLimitFailures(loginLimit, loginWindow, isBadLogin),
		))
		mux.Handle("POST /api/v1/auth/refresh", authMux)
		mux.Handle("POST /api/v1/auth/logout", authMux)

		// Endpoint cần xác thực đi qua một mux RIÊNG đã bọc middleware
		// Auth, rồi mới gắn vào mux gốc.
		//
		// Vì sao không dùng chung mux: middleware bọc quanh mux gốc sẽ áp
		// cho MỌI route, kể cả login — và khi đó không ai đăng nhập được
		// vì muốn đăng nhập phải có token, mà muốn có token phải đăng nhập.
		protected := http.NewServeMux()
		identityModule.RegisterProtectedRoutes(protected, log)

		authed := httpserver.Chain(protected, httpserver.Auth(identityModule))
		mux.Handle("GET /api/v1/admin/me", authed)

		// Quản trị nhà bán: ADMIN và OPS_MERCHANDISING (admin.md mục 2).
		//
		// Đình chỉ nhà bán cần Idempotency-Key: bấm nút hai lần không được
		// tạo hai vết kiểm toán cho cùng một quyết định.
		if sellerModule != nil {
			sellerMux := http.NewServeMux()
			sellerModule.RegisterAdminRoutes(sellerMux, log)

			authed := httpserver.Chain(
				sellerMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_MERCHANDISING"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("POST /api/v1/admin/sellers/{seller_id}/activate", authed)

			// Tài chính ĐỌC được hồ sơ, vì họ là người xác minh tài khoản
			// nhận tiền, nhưng không duyệt hay đình chỉ được ai.
			sellerRead := httpserver.Chain(
				sellerMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_MERCHANDISING", "OPS_FINANCE"),
			)
			mux.Handle("GET /api/v1/admin/sellers", sellerRead)
			mux.Handle("GET /api/v1/admin/sellers/{seller_id}", sellerRead)

			// Tài khoản nhận tiền: cùng nhóm với đường tiền ra. Người duyệt
			// hồ sơ không tự xác nhận được nơi tiền sẽ đi tới.
			sellerBank := httpserver.Chain(
				sellerMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_FINANCE"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("POST /api/v1/admin/sellers/{seller_id}/reveal-bank-account", sellerBank)
			mux.Handle("POST /api/v1/admin/sellers/{seller_id}/verify-bank-account", sellerBank)
			mux.Handle("POST /api/v1/admin/sellers/{seller_id}/submit-review", authed)
			mux.Handle("POST /api/v1/admin/sellers/{seller_id}/approve", authed)
			mux.Handle("POST /api/v1/admin/sellers/{seller_id}/suspend", authed)
		}

		// Tài chính: ADMIN và OPS_FINANCE (admin-api.md mục 1).
		//
		// admin-api.md mục 1 còn yêu cầu XÁC THỰC HAI LỚP cho hai vai trò
		// này. Luồng 2FA chưa triển khai (P3-5) — đây là lý do Admin UI
		// chưa được phát hành, không phải lý do để nới lỏng ở đây.
		if paymentModule != nil {
			payMux := http.NewServeMux()
			paymentModule.RegisterAdminRoutes(payMux, log)

			authedFinance := httpserver.Chain(
				payMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_FINANCE"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("POST /api/v1/admin/ledger/adjustments", authedFinance)

			// Hai bước KÝ đợt đối soát — mắt xích cuối của đường tiền ra
			// (P3-89).
			//
			// CÙNG chuỗi middleware với điều chỉnh sổ cái, vì cùng mức rủi
			// ro: `RequireIdempotencyKey` chặn thử lại vì mạng chập chờn
			// ghi vết kiểm toán thứ hai cho cùng một lần ký.
			//
			// Vai trò: ADMIN và OPS_FINANCE — hai vai trò mà
			// `Role.RequiresTwoFactor()` đã trả true. OPS_SUPPORT và
			// OPS_MERCHANDISING KHÔNG tới được đây, và đó là nghĩa thực
			// tế của "quyền ký chi tách khỏi quyền admin thường" trong
			// một hệ phân quyền theo VAI TRÒ.
			// GET KHÔNG cần Idempotency-Key: middleware chỉ áp cho
			// POST/PATCH, nhưng chuỗi này có `RequireIdempotencyKey` nên
			// phải tách ra một chuỗi riêng — nếu không mọi lần đọc danh
			// sách cũng đòi một khóa.
			mux.Handle("GET /api/v1/admin/settlements", httpserver.Chain(
				payMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_FINANCE"),
			))

			mux.Handle(
				"POST /api/v1/admin/settlements/{settlement_id}/confirm",
				authedFinance)
			mux.Handle(
				"POST /api/v1/admin/settlements/{settlement_id}/mark-paid",
				authedFinance)

			// Duyệt hoàn tiền khi nhà bán không giao — cùng mức rủi ro, cùng
			// chuỗi middleware với ký đợt đối soát (P3-96).
			mux.Handle("GET /api/v1/admin/refund-requests", httpserver.Chain(
				payMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_FINANCE"),
			))
			mux.Handle(
				"POST /api/v1/admin/refund-requests/{refund_request_id}/approve",
				authedFinance)
			mux.Handle(
				"POST /api/v1/admin/refund-requests/{refund_request_id}/mark-paid",
				authedFinance)
		}

		// Đơn hàng: ADMIN và OPS_SUPPORT (admin.md mục 2 — hỗ trợ khách).
		//
		// Hủy đơn cần Idempotency-Key; xem chi tiết thì không (GET không
		// đổi trạng thái, và middleware chỉ áp cho POST/PATCH).
		if orderModule != nil {
			orderMux := http.NewServeMux()
			orderModule.RegisterAdminRoutes(orderMux, log)

			authed := httpserver.Chain(
				orderMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_SUPPORT"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("GET /api/v1/admin/orders", authed)
			mux.Handle("GET /api/v1/admin/orders/{order_id}", authed)
			mux.Handle("POST /api/v1/admin/orders/{order_id}/cancel", authed)
		}

		// Nhà bán: CHỈ vai trò SELLER_OWNER và SELLER_STAFF.
		//
		// Ranh giới bảo mật quan trọng nhất của nhóm này nằm ở TRUY VẤN —
		// mọi câu SQL lọc theo seller_id lấy từ token. Vai trò ở đây chỉ
		// chặn người không phải nhà bán; nó KHÔNG chặn nhà bán A đọc dữ
		// liệu nhà bán B, và không được nhầm hai việc đó với nhau.
		// Mặt GHI của product: nhà bán tạo hàng, vận hành duyệt (P3-25).
		//
		// Hai mux riêng vì ranh giới bảo mật ngược nhau: nhà bán chỉ thấy
		// hàng CỦA MÌNH, người duyệt phải thấy của MỌI gian hàng.
		if m.product != nil {
			sellerProductMux := http.NewServeMux()
			m.product.RegisterSellerRoutes(sellerProductMux, log)

			sellerProduct := httpserver.Chain(
				sellerProductMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("SELLER_OWNER", "SELLER_STAFF"),
				httpserver.RequireIdempotencyKey(),
			)
			// Thương hiệu nhà bán được phép đăng bán. Cùng nhóm bảo mật
			// với sản phẩm nhà bán, nhưng KHÔNG đòi Idempotency-Key: đây
			// là một lượt ĐỌC.
			sellerBrandMux := http.NewServeMux()
			catalogModule.RegisterSellerRoutes(sellerBrandMux, log)
			mux.Handle("GET /api/v1/seller/brands", httpserver.Chain(
				sellerBrandMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("SELLER_OWNER", "SELLER_STAFF"),
			))

			mux.Handle("GET /api/v1/seller/products", sellerProduct)
			mux.Handle("POST /api/v1/seller/products", sellerProduct)
			mux.Handle("POST /api/v1/seller/products/{product_id}/variants", sellerProduct)
			mux.Handle("PATCH /api/v1/seller/products/{product_id}", sellerProduct)
			mux.Handle("POST /api/v1/seller/products/{product_id}/submit", sellerProduct)
			mux.Handle("POST /api/v1/seller/products/{product_id}/variants/import", sellerProduct)
			mux.Handle("POST /api/v1/seller/products/{product_id}/pause", sellerProduct)
			mux.Handle("POST /api/v1/seller/products/{product_id}/resume", sellerProduct)

			adminProductMux := http.NewServeMux()
			m.product.RegisterAdminRoutes(adminProductMux, log)

			adminProduct := httpserver.Chain(
				adminProductMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN", "OPS_MERCHANDISING"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("GET /api/v1/admin/products/pending", adminProduct)
			mux.Handle("POST /api/v1/admin/products/{product_id}/approve", adminProduct)
			mux.Handle("POST /api/v1/admin/products/{product_id}/reject", adminProduct)
			mux.Handle("GET /api/v1/admin/products", adminProduct)
			mux.Handle("POST /api/v1/admin/products/{product_id}/take-down", adminProduct)
			mux.Handle("POST /api/v1/admin/products/{product_id}/restore", adminProduct)
		}

		if m.fulfillment != nil {
			sellerFOMux := http.NewServeMux()
			m.fulfillment.RegisterSellerRoutes(sellerFOMux, log)

			authed := httpserver.Chain(
				sellerFOMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("SELLER_OWNER", "SELLER_STAFF"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("GET /api/v1/seller/fulfillment-orders", authed)
			mux.Handle("GET /api/v1/seller/fulfillment-orders/{fulfillment_order_id}", authed)
			mux.Handle("POST /api/v1/seller/fulfillment-orders/{fulfillment_order_id}/ship", authed)
			mux.Handle("POST /api/v1/seller/fulfillment-orders/{fulfillment_order_id}/deliver", authed)
			mux.Handle("GET /api/v1/seller/performance", authed)
		}

		// Trả hàng phía nhà bán: cùng ranh giới bảo mật với đơn thực hiện.
		if m.returns != nil {
			retMux := http.NewServeMux()
			m.returns.RegisterSellerRoutes(retMux, log)

			authed := httpserver.Chain(
				retMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("SELLER_OWNER", "SELLER_STAFF"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("GET /api/v1/seller/returns", authed)
			mux.Handle("POST /api/v1/seller/returns/{return_id}/approve", authed)
			mux.Handle("POST /api/v1/seller/returns/{return_id}/reject", authed)
			mux.Handle("POST /api/v1/seller/returns/{return_id}/receive", authed)
			mux.Handle("POST /api/v1/seller/returns/{return_id}/inspect", authed)
		}

		// Số dư nhà bán — cùng ranh giới bảo mật.
		if m.payment != nil {
			balMux := http.NewServeMux()
			m.payment.RegisterSellerRoutes(balMux, log)

			authed := httpserver.Chain(
				balMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("SELLER_OWNER", "SELLER_STAFF"),
			)
			mux.Handle("GET /api/v1/seller/balance", authed)
			mux.Handle("GET /api/v1/seller/settlements", authed)
			mux.Handle("GET /api/v1/seller/settlements/{settlement_id}", authed)
		}

		// Webhook vận chuyển: KHÔNG có Auth, KHÔNG có Idempotency-Key.
		//
		// Bên gọi là hệ thống của hãng vận chuyển. Họ xác thực bằng CHỮ KÝ
		// HMAC trên thân request, và idempotency dựa vào `event_id` của
		// chính họ — hai thứ middleware của ta không biết cách kiểm.
		if m.fulfillment != nil {
			m.fulfillment.RegisterWebhookRoutes(mux,
				&webhookLog{r: webhook.NewRecorder(db.Pool())},
				webhookSecrets(cfg.Auth.WebhookSecrets), log)
		}

		// Webhook THANH TOÁN — cùng ba lý do "không Auth, không
		// Idempotency-Key" như webhook vận chuyển.
		//
		// Chỉ mở khi CÓ module order: lớp bảo vệ thứ ba đối chiếu số tiền
		// với `payment_intent`, và việc đánh dấu đơn đã trả cần order.
		// Thiếu order thì endpoint sẽ nhận tiền mà không cập nhật được gì
		// — thà không mở còn hơn (ADR-0017).
		if m.payment != nil && m.order != nil {
			placedOrder := m.order
			m.payment.RegisterWebhookRoutes(mux,
				&paymentWebhookLog{r: webhook.NewRecorder(db.Pool())},
				paymentWebhookSecret(cfg.Auth.WebhookSecrets),
				func(ctx context.Context, orderID string) error {
					return placedOrder.MarkOrderPaid(ctx, orderID)
				},
				log)
		}

		// Offer và tồn kho của nhà bán — nửa còn lại của luồng 2.
		//
		// Cùng chuỗi middleware với đơn thực hiện: vai trò chặn người
		// không phải nhà bán, còn ranh giới giữa các nhà bán nằm ở truy
		// vấn và ở kiểm tra quyền sở hữu trong handler.
		if m.marketplace != nil || m.inventory != nil {
			sellerMux := http.NewServeMux()
			if m.marketplace != nil {
				// Cần CẢ HAI: inventory để nhập kho, seller để biết
				// hàng đó thuộc về ai. Thiếu seller thì thà không nhận
				// `initial_inventory` còn hơn nhập vào nhầm chủ — bản ghi
				// sai chủ không bán được và cũng không ai thấy nó sai.
				var stock markethttp.StockPort
				if m.inventory != nil && m.seller != nil {
					stock = &sellerStock{inv: m.inventory, sellers: m.seller}
				}
				m.marketplace.RegisterSellerRoutes(sellerMux, stock, log)
			}
			if m.inventory != nil {
				var owner inventoryhttp.OwnerResolver
				if m.seller != nil {
					owner = &sellerOwner{sellers: m.seller}
				}
				m.inventory.RegisterSellerRoutes(sellerMux, owner, log)
			}

			authed := httpserver.Chain(
				sellerMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("SELLER_OWNER", "SELLER_STAFF"),
				httpserver.RequireIdempotencyKey(),
			)
			mux.Handle("GET /api/v1/seller/offers", authed)
			mux.Handle("POST /api/v1/seller/offers", authed)
			mux.Handle("PATCH /api/v1/seller/offers/{offer_id}", authed)
			mux.Handle("PUT /api/v1/seller/inventory/{sku_id}", authed)
		}

		// Nhật ký thao tác: CHỈ vai trò ADMIN (admin-api.md mục 7).
		//
		// Chuỗi middleware theo thứ tự Auth → RequireRole. Đảo lại thì
		// RequireRole chạy khi context chưa có AuthContext và mọi request
		// bị từ chối — hỏng theo hướng an toàn, nhưng vẫn là lỗi nối dây.
		if auditRecorder != nil {
			auditMux := http.NewServeMux()
			audit.NewHandler(auditRecorder, log).Register(auditMux)

			mux.Handle("GET /api/v1/admin/audit-log", httpserver.Chain(
				auditMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN"),
			))
		}

		// Tra cứu hồ sơ khách: ADMIN và OPS_SUPPORT.
		//
		// Cùng vai trò với nhóm đơn hàng, và cùng một lý do: người trả lời
		// khiếu nại cần biết khách là ai. OPS_FINANCE và OPS_MERCHANDISING
		// KHÔNG có việc gì với tên và số điện thoại của khách.
		//
		// KHÔNG bọc RequireIdempotencyKey: đây là GET, không đổi trạng thái
		// nghiệp vụ. Nó có ghi một dòng nhật ký truy cập, nhưng đó là vết
		// của việc đọc — gộp hai lần đọc thành một là làm mất một lần đọc
		// đã thực sự xảy ra.
		if m.customer != nil {
			custAdminMux := http.NewServeMux()
			m.customer.RegisterAdminRoutes(custAdminMux, log)

			mux.Handle("GET /api/v1/admin/customers/{customer_id}",
				httpserver.Chain(
					custAdminMux,
					httpserver.Auth(identityModule),
					httpserver.RequireRole("ADMIN", "OPS_SUPPORT"),
				))
		}

		// Cấu hình vận hành: CHỈ vai trò ADMIN.
		//
		// Hẹp hơn mọi nhóm khác, và có lý do: những tham số này quyết định
		// cách hệ thống chấm điểm nhà bán. Người vận hành hàng hóa không
		// cần đổi chúng, còn người muốn lách một ngưỡng thì lại rất cần —
		// nên quyền đổi để ở nhóm nhỏ nhất.
		if m.opsConfig != nil && auditRecorder != nil {
			cfgMux := http.NewServeMux()
			(&opsConfigHandler{
				cfg: m.opsConfig, audit: auditRecorder, log: log,
			}).Register(cfgMux)

			authedCfg := httpserver.Chain(
				cfgMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN"),
			)
			mux.Handle("GET /api/v1/admin/config", authedCfg)
			mux.Handle("PUT /api/v1/admin/config/{key}", httpserver.Chain(
				cfgMux,
				httpserver.Auth(identityModule),
				httpserver.RequireRole("ADMIN"),
				httpserver.RequireIdempotencyKey(),
			))
		}

		// Điều chỉnh tồn kho thủ công: ADMIN và OPS_WAREHOUSE.
		//
		// Đây là đường đầu tiên OPS_WAREHOUSE dùng tới, và đúng vai của nó:
		// kiểm kê là việc của người ĐỨNG TRONG KHO, không phải của người
		// duyệt hồ sơ hay người đối soát sổ sách.
		//
		// Idempotency-Key bắt buộc: gửi lại vì mất mạng mà endpoint không
		// chống lặp thì lần hai áp con số lên trạng thái đã sửa. Ở đây con
		// số là TUYỆT ĐỐI nên lặp vô hại về giá trị, nhưng nó đẻ thêm một
		// dòng biến động giả trong sổ kho — và sổ kho là thứ dùng để điều
		// tra mất mát.
		if m.inventory != nil {
			invAdminMux := http.NewServeMux()
			m.inventory.RegisterAdminRoutes(invAdminMux, log)

			mux.Handle("POST /api/v1/admin/inventory/adjustments",
				httpserver.Chain(
					invAdminMux,
					httpserver.Auth(identityModule),
					httpserver.RequireRole("ADMIN", "OPS_WAREHOUSE"),
					httpserver.RequireIdempotencyKey(),
				))
		}
	} else {
		log.Warn("bỏ qua endpoint xác thực: cần MODULES_STORAGE=postgres")
	}

	// Danh sách kiểm tra sức khỏe cho endpoint `ready`.
	//
	// Database CHỈ nằm ở `ready`, KHÔNG ở `live`: nếu `live` cũng kiểm tra
	// database thì một sự cố database ngắn sẽ khiến bộ điều phối khởi động
	// lại toàn bộ tiến trình — làm sự cố nặng thêm thay vì nhẹ đi.
	checks := map[string]httpserver.HealthChecker{}
	if db != nil {
		checks["database"] = db.Ping
	}

	live, ready := httpserver.Health(checks)
	mux.Handle("GET /health/live", live)
	mux.Handle("GET /health/ready", ready)

	// Chỉ số cho Prometheus.
	//
	// KHÔNG nằm dưới /api/v1: đây không phải API của sản phẩm mà là cửa
	// vận hành. Ở production nó phải được chặn khỏi internet — chỉ số phơi
	// ra số đơn, số lỗi, và hình dạng lưu lượng của cả hệ thống.
	mux.Handle("GET /metrics", promhttp.HandlerFor(
		metrics.Registry, promhttp.HandlerOpts{
			// Lỗi khi thu thập thì GHI LOG rồi trả phần còn lại, không
			// trả 500: mất một chỉ số không đáng để mất toàn bộ bảng theo
			// dõi, nhất là lúc đang có sự cố.
			ErrorHandling: promhttp.ContinueOnError,
		}))

	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		_ = apierror.WriteJSON(w, http.StatusOK, map[string]string{
			"version": version,
			"env":     string(cfg.Env),
		})
	})

	// Mọi đường dẫn khác trả lỗi đúng định dạng đặc tả, không phải trang
	// 404 mặc định của Go.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		requestID := logger.RequestIDFromContext(r.Context())
		apierror.Write(w, r,
			apierror.Newf(apierror.CodeNotFound, "Không tìm thấy %s %s", r.Method, r.URL.Path),
			requestID, log)
	})
}

// sizeSuggestionFrom dịch API của module gợi ý sang cổng hẹp mà `product`
// khai.
//
// Đây là chỗ hai chiều gặp nhau mà không tạo vòng: `product` chỉ biết một
// interface do chính nó định nghĩa, còn `recommendation` không biết ai gọi
// mình. Tầng composition nối hai đầu.
func sizeSuggestionFrom(m *recommendation.Module) producthttp.SizeSuggestionPort {
	if m == nil {
		return nil
	}
	return sizeSuggestionAdapter{m: m}
}

type sizeSuggestionAdapter struct{ m *recommendation.Module }

// SuggestSize cài cổng `producthttp.SizeSuggestionPort`.
func (a sizeSuggestionAdapter) SuggestSize(
	ctx context.Context, customerID, brandID string, sizeScale []string,
) (string, string, error) {
	v, err := a.m.RecommendSize(ctx, recommendation.RecommendSizeRequest{
		CustomerID: customerID, BrandID: brandID, SizeScale: sizeScale,
	})
	if err != nil || v == nil {
		return "", "", err
	}
	return v.SuggestedSize, v.Reason, nil
}
