// Package returns là module trả hàng.
//
// Tài liệu kiến trúc gọi module này là `return`; ở mã nguồn nó là
// `returns` vì `return` là từ khóa của Go.
package returns

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/inventory"
	"github.com/fashion-commerce/platform/internal/modules/order"
	"github.com/fashion-commerce/platform/internal/modules/payment"
	"github.com/fashion-commerce/platform/internal/modules/returns/application"
	"github.com/fashion-commerce/platform/internal/modules/returns/domain"
	returnspg "github.com/fashion-commerce/platform/internal/modules/returns/infrastructure/postgres"
	returnshttp "github.com/fashion-commerce/platform/internal/modules/returns/interfaces/http"
	"github.com/fashion-commerce/platform/internal/platform/database"
	"github.com/fashion-commerce/platform/internal/platform/eventbus"
	"github.com/fashion-commerce/platform/internal/platform/opsconfig"
)

// Module là cài đặt của API công khai.
type Module struct{ svc *application.Service }

// Config gom phụ thuộc.
type Config struct {
	// Storage: module này CHỈ hỗ trợ "postgres" — yêu cầu trả hàng là
	// chứng từ tài chính, không giữ trong bộ nhớ được.
	Storage string

	DB *database.DB

	Order     order.API
	Payment   payment.API
	Inventory inventory.API

	// Owner đổi mã nhà bán thành chủ sở hữu tồn kho. Nil thì coi hai thứ
	// là một, đúng với mọi nhà bán trừ own brand.
	Owner OwnerResolver

	// OpsConfig cấp HẠN ĐỔI TRẢ (`returns.window_hours`).
	//
	// Nil thì hạn KHÔNG được cưỡng chế và khách trả hàng sau bao lâu cũng
	// được — kể cả sau khi `fulfillment` đã chuyển tiền cho nhà bán. Đó là
	// trạng thái trước migration 000049, giữ lại cho test không quan tâm
	// tới hạn; ở production thì bắt buộc phải nối.
	OpsConfig *opsconfig.Store

	Clock application.Clock

	// Events là outbox để phát tín hiệu TRẢ HÀNG kèm lý do.
	//
	// Có thể nil: module vẫn chạy, nhưng lý do hoàn không vào được dữ liệu
	// chất lượng — và với thời trang đó là mất đầu vào để sửa bảng size.
	Events *eventbus.Outbox
}

// returnWindowAdapter đọc hạn đổi trả từ cấu hình vận hành.
//
// Đọc MỖI lần chứ không chụp lúc khởi động: đổi tham số phải có tác dụng ở
// yêu cầu kế tiếp, không phải sau lần khởi động lại kế tiếp.
type returnWindowAdapter struct{ cfg *opsconfig.Store }

var _ application.ReturnWindowPort = (*returnWindowAdapter)(nil)

func (a *returnWindowAdapter) ReturnWindow() time.Duration {
	return a.cfg.ReadDuration(opsconfig.KeyReturnWindow)
}

func New(cfg Config) (*Module, error) {
	if cfg.Storage != "" && cfg.Storage != "postgres" {
		return nil, errors.New("returns: chỉ hỗ trợ kho lưu trữ postgres")
	}
	if cfg.DB == nil {
		return nil, errors.New("returns: bắt buộc phải có kết nối database")
	}
	if cfg.Order == nil || cfg.Payment == nil || cfg.Inventory == nil {
		return nil, errors.New(
			"returns: bắt buộc phải có order, payment và inventory — " +
				"trả hàng là đảo ngược cả ba")
	}

	deps := application.Deps{
		Repo:      returnspg.NewStore(cfg.DB.Pool()),
		Orders:    &orderAdapter{api: cfg.Order},
		Inventory: &inventoryAdapter{api: cfg.Inventory, owner: cfg.Owner},
		Payment:   &paymentAdapter{api: cfg.Payment},
		Clock:     cfg.Clock,
	}
	if cfg.OpsConfig != nil {
		deps.Window = &returnWindowAdapter{cfg: cfg.OpsConfig}
	}
	if cfg.Events != nil {
		deps.Events = NewEventPublisher(cfg.Events)
	}

	return &Module{svc: application.NewService(deps)}, nil
}

// Service trả tầng application. CHỈ dùng trong test tích hợp.
func (m *Module) Service() *application.Service { return m.svc }

// RegisterCustomerRoutes gắn endpoint xin trả hàng của KHÁCH.
//
// Bên gọi PHẢI bọc ResolveShopper: handler lấy định danh khách từ context
// để chỉ cho trả hàng của chính họ.
func (m *Module) RegisterCustomerRoutes(
	mux *http.ServeMux, access returnshttp.OrderAccessPort, log *slog.Logger,
) {
	returnshttp.NewCustomerHandler(m.svc, access, log).Register(mux)
}

// RegisterSellerRoutes gắn endpoint duyệt trả hàng của NHÀ BÁN.
func (m *Module) RegisterSellerRoutes(mux *http.ServeMux, log *slog.Logger) {
	returnshttp.NewSellerHandler(m.svc, log).Register(mux)
}

// ---------------------------------------------------------------- Lỗi công khai

var (
	ErrNotFound      = errors.New("returns: không tìm thấy yêu cầu trả hàng")
	ErrInvalidID     = errors.New("returns: định danh không hợp lệ")
	ErrInvalidStatus = errors.New("returns: không thực hiện được với trạng thái hiện tại")
)

// Approve là lối vào cho test tích hợp và công cụ vận hành.
func (m *Module) Approve(ctx context.Context, returnID, sellerID string) error {
	id, err := ids.Parse(returnID, ids.PrefixReturnRequest)
	if err != nil {
		return ErrInvalidID
	}
	_, err = m.svc.Approve(ctx, id, ids.ID(sellerID))
	return translateErr(err)
}

// FinishStuckReceipts hoàn tất các yêu cầu hỏng giữa chừng lúc nhận hàng.
//
// `age` chừa chỗ cho lượt đang chạy ở API; chạy chồng cũng không ghi trùng.
func (m *Module) FinishStuckReceipts(
	ctx context.Context, age time.Duration, limit int,
) (int, error) {
	return m.svc.FinishStuckReceipts(ctx, time.Now().UTC().Add(-age), limit)
}

// FinishStuckInspections chuyển kho cho các lượt kiểm định hỏng giữa chừng.
func (m *Module) FinishStuckInspections(
	ctx context.Context, age time.Duration, limit int,
) (int, error) {
	return m.svc.FinishStuckInspections(ctx, time.Now().UTC().Add(-age), limit)
}

// ReceiveAndRefund là lối vào cho test tích hợp và công cụ vận hành.
func (m *Module) ReceiveAndRefund(ctx context.Context, returnID, sellerID string) error {
	id, err := ids.Parse(returnID, ids.PrefixReturnRequest)
	if err != nil {
		return ErrInvalidID
	}
	_, err = m.svc.ReceiveAndRefund(ctx, id, ids.ID(sellerID))
	return translateErr(err)
}

func translateErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, domain.ErrInvalidStatus):
		return ErrInvalidStatus
	}
	return err
}
