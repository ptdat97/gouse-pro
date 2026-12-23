// Package application chứa các use case của module inventory.
//
// Tầng này điều phối: gọi domain để áp dụng quy tắc, gọi repository để
// đọc/ghi, và XỬ LÝ THỬ LẠI khi có tranh chấp đồng thời.
package application

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/types"
	"github.com/fashion-commerce/platform/internal/modules/inventory/domain"
)

// Clock cho phép test kiểm soát thời gian.
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time { return types.Now() }

// SystemClock là đồng hồ thật, dùng ở production.
var SystemClock Clock = systemClock{}

// maxRetries là số lần thử lại khi XUNG ĐỘT PHIÊN BẢN (mục 5.4 của đặc tả).
//
// Chỉ thử lại xung đột phiên bản — lần sau có thể thắng. KHÔNG thử lại khi
// hết hàng: hàng không tự xuất hiện, thử lại chỉ lãng phí tài nguyên và
// làm khách chờ lâu hơn trước khi nhận câu trả lời "hết hàng".
//
// # Con số 8 đến từ ĐO, không phải từ cảm giác
//
// Bản đầu là 3 và chưa từng được đo. Phép đo tải 04/09 cho thấy nó quá
// thấp cho một dòng tồn kho nóng — xem docs/09-operations/load-testing.md mục 2:
//
//	maxRetries=3   455/500 đơn thành công, 45 lượt bị TỪ CHỐI
//	maxRetries=8   500/500 đơn thành công, 0 lượt bị từ chối
//
// Trong khi kho còn hơn 49.000 đơn vị. Nghĩa là 9% khách bị từ chối vì
// tranh chấp khóa, không phải vì hết hàng.
//
// Giá phải trả nhỏ và đúng chỗ: thông lượng gần như không đổi (749 → 760
// đơn/giây), p50 gần như không đổi, p99 tăng ~48ms. Những lượt phải thử
// lại CHỜ lâu hơn thay vì THẤT BẠI — đổi đúng thứ cần đổi.
//
// Đây không phải "dùng thử lại để giấu cuộc đua": tính đúng đắn do khóa
// lạc quan bảo đảm, và thử lại là cơ chế mà ADR-0013 quy tắc 2 đã chọn
// cho tranh chấp thưa. Chỉ có con số là chưa được hiệu chỉnh.
const maxRetries = 8

// Service là tầng application của module inventory.
type Service struct {
	uow     domain.UnitOfWork
	repos   domain.Repos
	clock   Clock
	capPort CapPort
	events  EventPublisher
}

// EventPublisher là cổng ra của module tới hàng đợi event.
//
// Nằm ở tầng này chứ không phải infrastructure: tầng application chỉ biết
// interface do chính nó định nghĩa, nên nó kiểm chứng được bằng bản giả.
type EventPublisher interface {
	// PublishDepleted báo một SKU vừa hết sạch hàng khả dụng.
	PublishDepleted(ctx context.Context, e Depleted) error
}

// Depleted là sự thật "SKU này vừa chuyển từ CÒN sang HẾT".
//
// Nó KHÁC "đang hết hàng": trạng thái đọc được bất cứ lúc nào từ số lượng,
// còn đây là THỜI ĐIỂM chuyển. Mỗi thời điểm như vậy là một lần nhu cầu có
// thật bị bỏ lỡ, và nó không xuất hiện trong bất kỳ báo cáo doanh số nào.
type Depleted struct {
	InventoryItemID ids.ID
	SKUID           ids.ID
	LocationID      ids.ID
	OwnerID         ids.ID
	OccurredAt      time.Time
}

// Deps gom các phụ thuộc.
type Deps struct {
	// UnitOfWork để chạy thao tác GHI trong giao dịch.
	UnitOfWork domain.UnitOfWork

	// Repos dùng cho thao tác CHỈ ĐỌC, không cần giao dịch.
	Repos domain.Repos

	// Events có thể nil: khi đó module vẫn chạy nhưng KHÔNG phát tín hiệu
	// hết hàng, và supply-chain mất một trong ba tín hiệu quý nhất.
	Events EventPublisher

	// Tran cấp trần số lượng nghiệp vụ. Nil thì dùng mặc định của domain.
	Cap CapPort

	Clock Clock
}

func NewService(d Deps) *Service {
	clock := d.Clock
	if clock == nil {
		clock = SystemClock
	}
	return &Service{
		uow:     d.UnitOfWork,
		repos:   d.Repos,
		clock:   clock,
		capPort: d.Cap,
		events:  d.Events,
	}
}

func (s *Service) Now() time.Time { return s.clock.Now() }

// ---------------------------------------------------------------- Truy vấn

// Availability là số lượng khả dụng của một SKU.
type Availability struct {
	SKUID     ids.ID
	Available int

	// InStock là câu trả lời rút gọn cho giao diện.
	InStock bool
}

// GetAvailability tra số lượng khả dụng của NHIỀU SKU trong một lần gọi.
//
// locationID rỗng = cộng gộp mọi địa điểm và mọi chủ sở hữu. Đây là con số
// khách nhìn thấy: họ không quan tâm hàng nằm ở kho nào.
// EnsureLocation tạo kho, hoặc trả kho đã có cùng mã.
//
// Không có đường nào khác để tạo kho ở MVP: giao diện quản lý kho thuộc
// giai đoạn sau. Hàm này tồn tại để nạp dữ liệu mẫu và để việc dựng môi
// trường không phải chạy SQL tay.
func (s *Service) EnsureLocation(
	ctx context.Context, name, code string, kind domain.LocationKind,
) (*domain.StockLocation, error) {
	l, err := domain.NewStockLocation(name, code, kind, s.clock.Now())
	if err != nil {
		return nil, err
	}
	return s.repos.Locations.EnsureByCode(ctx, l)
}

func (s *Service) GetAvailability(
	ctx context.Context, skuIDs []ids.ID, locationID ids.ID,
) (map[ids.ID]Availability, error) {
	found, err := s.repos.Items.FindBySKUs(ctx, skuIDs, locationID)
	if err != nil {
		return nil, err
	}

	out := make(map[ids.ID]Availability, len(skuIDs))
	for _, skuID := range skuIDs {
		total := 0
		for _, item := range found[skuID] {
			total += item.Available()
		}
		out[skuID] = Availability{SKUID: skuID, Available: total, InStock: total > 0}
	}
	return out, nil
}

// GetItemsBySKUs trả các bản ghi tồn kho của nhiều SKU.
//
// Checkout cần hàm này: nó biết SKU khách mua, nhưng Reserve làm việc trên
// InventoryItem (một SKU có thể nằm ở nhiều kho). Không có hàm này thì
// checkout không giữ được hàng.
func (s *Service) GetItemsBySKUs(
	ctx context.Context, skuIDs []ids.ID, locationID ids.ID,
) (map[ids.ID][]*domain.InventoryItem, error) {
	return s.repos.Items.FindBySKUs(ctx, skuIDs, locationID)
}

func (s *Service) GetItem(ctx context.Context, id ids.ID) (*domain.InventoryItem, error) {
	return s.repos.Items.FindByID(ctx, id)
}

func (s *Service) GetItemByKey(ctx context.Context, key domain.ItemKey) (*domain.InventoryItem, error) {
	return s.repos.Items.FindByKey(ctx, key)
}

func (s *Service) ListByOwner(
	ctx context.Context, ownerID ids.ID, limit, offset int,
) ([]*domain.InventoryItem, error) {
	if ownerID.IsZero() {
		// BẢO MẬT: thiếu chủ sở hữu phải là LỖI, không được âm thầm trả về
		// tồn kho của mọi seller.
		return nil, errors.New("inventory: bắt buộc phải có định danh chủ sở hữu")
	}
	return s.repos.Items.FindByOwner(ctx, ownerID, limit, offset)
}

func (s *Service) GetMovements(
	ctx context.Context, itemID ids.ID, limit int,
) ([]*domain.InventoryMovement, error) {
	return s.repos.Movements.FindByItem(ctx, itemID, limit)
}

// ---------------------------------------------------------------- Nhập kho

// ReceiveInput là dữ liệu nhập hàng vào kho.
type ReceiveInput struct {
	Key         domain.ItemKey
	Quantity    int
	ReferenceID ids.ID
	PerformedBy ids.ID
	BatchID     ids.ID
}

// Receive nhập hàng vào kho, tạo bản ghi tồn kho nếu chưa có.
func (s *Service) Receive(ctx context.Context, in ReceiveInput) (*domain.InventoryItem, error) {
	var out *domain.InventoryItem

	err := s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		item, err := r.Items.FindByKey(ctx, in.Key)
		if errors.Is(err, domain.ErrNotFound) {
			// Chưa có bản ghi: tạo mới với số lượng RỖNG rồi mới nhập, để
			// lần nhập này có mặt trong nhật ký (quy tắc 4).
			item, err = domain.NewInventoryItem(domain.NewItemParams{
				SKUID:             in.Key.SKUID,
				LocationID:        in.Key.LocationID,
				OwnerID:           in.Key.OwnerID,
				ProductionBatchID: in.BatchID,
				Now:               s.clock.Now(),
			})
			if err != nil {
				return err
			}
			if err := r.Items.Create(ctx, item); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		return s.mutate(ctx, r, item, mutation{
			apply:       func(i *domain.InventoryItem, now time.Time) error { return i.Receive(in.Quantity, now) },
			movement:    domain.MovementReceive,
			quantity:    in.Quantity,
			referenceID: in.ReferenceID,
			performedBy: in.PerformedBy,
			result:      &out,
		})
	})
	return out, err
}

// ---------------------------------------------------------------- Giữ hàng

// ReserveInput là dữ liệu giữ hàng cho checkout.
type ReserveInput struct {
	ItemID     ids.ID
	CheckoutID ids.ID
	Quantity   int
	TTL        time.Duration
}

// Reserve giữ hàng tạm thời cho một checkout.
//
// Đây là use case NÓNG NHẤT của module — mọi lượt checkout đều đi qua đây,
// và trong live commerce hàng nghìn lượt đổ vào cùng một SKU.
//
// Giữ hàng và ghi nhật ký nằm trong MỘT giao dịch: số lượng đổi mà không
// có vết thì sai lệch sau này không truy được nguyên nhân.
func (s *Service) Reserve(ctx context.Context, in ReserveInput) (*domain.Reservation, error) {
	var res *domain.Reservation

	err := s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		item, err := r.Items.FindByID(ctx, in.ItemID)
		if err != nil {
			return err
		}

		now := s.clock.Now()
		reservation, err := domain.NewReservation(domain.NewReservationParams{
			InventoryItemID: item.ID(),
			CheckoutID:      in.CheckoutID,
			Quantity:        in.Quantity,
			TTL:             in.TTL,
			Now:             now,
		})
		if err != nil {
			return err
		}

		var saved *domain.InventoryItem
		if err := s.mutate(ctx, r, item, mutation{
			apply:       func(i *domain.InventoryItem, t time.Time) error { return i.Reserve(in.Quantity, t) },
			movement:    domain.MovementReserve,
			quantity:    in.Quantity,
			referenceID: reservation.ID(),
			result:      &saved,
		}); err != nil {
			return err
		}

		if err := r.Reservations.Save(ctx, reservation); err != nil {
			return err
		}
		res = reservation
		return nil
	})
	return res, err
}

// Commit chuyển hàng đang giữ thành cam kết cho đơn đã xác nhận.
func (s *Service) Commit(ctx context.Context, reservationID ids.ID) error {
	return s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		return s.commitWith(ctx, r, reservationID)
	})
}

// CommitInRepos chuyển Reserved → Committed bằng GIAO DỊCH CỦA BÊN GỌI.
//
// Dành cho bên nhận domain event: dispatcher đã mở giao dịch để đánh dấu
// event đã xử lý, và thay đổi tồn kho phải nằm trong CÙNG giao dịch đó.
// Nếu tách rời, commit tồn kho có thể thành công trong khi đánh dấu thất
// bại — lần thử lại sẽ commit lần thứ hai.
//
// KHÁC BIỆT VỚI Commit: hàm này KHÔNG có cơ chế thử lại khi xung đột phiên
// bản, vì việc thử lại phải do bên gọi làm (dispatcher thử lại cả event).
// Thử lại bên trong một giao dịch đã hỏng là vô nghĩa: PostgreSQL từ chối
// mọi lệnh sau lỗi đầu tiên.
func (s *Service) CommitInRepos(
	ctx context.Context, r domain.Repos, reservationID ids.ID,
) error {
	return s.commitWith(ctx, r, reservationID)
}

// commitWith là phần logic dùng chung của hai hàm trên.
func (s *Service) commitWith(
	ctx context.Context, r domain.Repos, reservationID ids.ID,
) error {
	reservation, err := r.Reservations.FindByID(ctx, reservationID)
	if err != nil {
		return err
	}

	now := s.clock.Now()
	if err := reservation.Convert(now); err != nil {
		return err
	}

	item, err := r.Items.FindByID(ctx, reservation.InventoryItemID())
	if err != nil {
		return err
	}

	var saved *domain.InventoryItem
	if err := s.mutate(ctx, r, item, mutation{
		apply:       func(i *domain.InventoryItem, t time.Time) error { return i.Commit(reservation.Quantity(), t) },
		movement:    domain.MovementCommit,
		quantity:    reservation.Quantity(),
		referenceID: reservation.ID(),
		result:      &saved,
	}); err != nil {
		return err
	}

	return r.Reservations.Save(ctx, reservation)
}

// Release giải phóng hàng đang giữ khi khách hủy checkout.
func (s *Service) Release(ctx context.Context, reservationID ids.ID) error {
	return s.releaseWith(ctx, reservationID, func(r *domain.Reservation, now time.Time) error {
		return r.Release(now)
	})
}

// ExpireReservations dọn các reservation quá hạn — do tiến trình nền gọi.
//
// Cơ chế này phải ĐÁNG TIN CẬY: nếu ngừng chạy, hàng bị khóa dần và cuối
// cùng không bán được gì (mục 6.3).
//
// Trả về số lượng đã dọn để tiến trình nền ghi log và giám sát.
func (s *Service) ExpireReservations(ctx context.Context, limit int) (int, error) {
	now := s.clock.Now()

	expired, err := s.repos.Reservations.FindExpired(ctx, now, limit)
	if err != nil {
		return 0, err
	}

	cleaned := 0
	for _, r := range expired {
		// Dọn TỪNG CÁI trong giao dịch riêng: một reservation lỗi không
		// được chặn việc dọn những cái còn lại — nếu không, một bản ghi
		// hỏng sẽ làm kẹt toàn bộ cơ chế.
		if err := s.releaseWith(ctx, r.ID(), func(res *domain.Reservation, t time.Time) error {
			return res.Expire(t)
		}); err != nil {
			// Đã bị xử lý bởi lượt khác — bình thường khi có nhiều worker.
			if errors.Is(err, domain.ErrReservationNotActive) {
				continue
			}
			return cleaned, err
		}
		cleaned++
	}
	return cleaned, nil
}

// CountExpiredPending đếm reservation quá hạn chưa dọn — chỉ báo giám sát.
//
// Cảnh báo khi > 100 (mục 13): con số tăng dần nghĩa là tiến trình dọn đã
// ngừng chạy và hàng đang bị khóa mà không ai biết.
func (s *Service) CountExpiredPending(ctx context.Context) (int, error) {
	return s.repos.Reservations.CountExpiredPending(ctx, s.clock.Now())
}

// ExtendReservation gia hạn thời gian giữ hàng.
func (s *Service) ExtendReservation(ctx context.Context, reservationID ids.ID, d time.Duration) error {
	return s.uow.Do(ctx, func(ctx context.Context, r domain.Repos) error {
		reservation, err := r.Reservations.FindByID(ctx, reservationID)
		if err != nil {
			return err
		}
		if err := reservation.Extend(d, s.clock.Now()); err != nil {
			return err
		}
		return r.Reservations.Save(ctx, reservation)
	})
}

// releaseWith giải phóng hàng đang giữ theo một cách kết thúc cụ thể.
func (s *Service) releaseWith(
	ctx context.Context, reservationID ids.ID,
	finish func(*domain.Reservation, time.Time) error,
) error {
	return s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		reservation, err := r.Reservations.FindByID(ctx, reservationID)
		if err != nil {
			return err
		}

		now := s.clock.Now()
		if err := finish(reservation, now); err != nil {
			return err
		}

		item, err := r.Items.FindByID(ctx, reservation.InventoryItemID())
		if err != nil {
			return err
		}

		var saved *domain.InventoryItem
		if err := s.mutate(ctx, r, item, mutation{
			apply:       func(i *domain.InventoryItem, t time.Time) error { return i.Release(reservation.Quantity(), t) },
			movement:    domain.MovementRelease,
			quantity:    reservation.Quantity(),
			referenceID: reservation.ID(),
			result:      &saved,
		}); err != nil {
			return err
		}

		return r.Reservations.Save(ctx, reservation)
	})
}

// ---------------------------------------------------------------- Xuất kho

// Ship xuất hàng đã cam kết ra khỏi kho.
func (s *Service) Ship(ctx context.Context, itemID ids.ID, qty int, orderID ids.ID) error {
	return s.simpleChange(ctx, itemID, qty, domain.MovementShip, orderID, "", "",
		func(i *domain.InventoryItem, t time.Time) error { return i.Ship(qty, t) })
}

// ReceiveReturn nhận hàng khách trả về.
//
// Hàng vào trạng thái Returned, KHÔNG vào Available (quy tắc 3).
//
// IDEMPOTENT theo (SKU, returnID) — xem changeOnce.
func (s *Service) ReceiveReturn(ctx context.Context, itemID ids.ID, qty int, returnID ids.ID) error {
	return s.changeOnce(ctx, itemID, qty, domain.MovementReturn, returnID, "", "",
		func(i *domain.InventoryItem, t time.Time) error { return i.ReceiveReturn(qty, t) })
}

// InspectReturn xử lý kết quả kiểm định hàng hoàn.
//
// passed = true  → Returned → Available (bán lại được)
// passed = false → Returned → Damaged (không bán được)
//
// IDEMPOTENT theo (SKU, refID) — xem changeOnce.
func (s *Service) InspectReturn(
	ctx context.Context, itemID ids.ID, qty int, passed bool, refID ids.ID, reason string, by ids.ID,
) error {
	if passed {
		return s.changeOnce(ctx, itemID, qty, domain.MovementInspectPass, refID, reason, by,
			func(i *domain.InventoryItem, t time.Time) error { return i.InspectionPassed(qty, t) })
	}
	return s.changeOnce(ctx, itemID, qty, domain.MovementInspectFail, refID, reason, by,
		func(i *domain.InventoryItem, t time.Time) error { return i.InspectionFailed(qty, t) })
}

// AdjustInput là dữ liệu điều chỉnh thủ công (kiểm kê).
type AdjustInput struct {
	ItemID      ids.ID
	Delta       int
	Reason      string
	PerformedBy ids.ID
}

// Adjust điều chỉnh số lượng thủ công sau kiểm kê.
//
// Quy tắc 7 (mục 12): PHẢI có lý do và người thực hiện.
//
// Cưỡng chế ở đây chứ không chỉ ở database: báo lỗi sớm với thông báo rõ
// ràng tốt hơn để câu INSERT thất bại với lỗi ràng buộc khó hiểu.
func (s *Service) Adjust(ctx context.Context, in AdjustInput) error {
	if in.Reason == "" {
		return errors.New("inventory: điều chỉnh thủ công bắt buộc phải nêu lý do")
	}
	if in.PerformedBy.IsZero() {
		return errors.New("inventory: điều chỉnh thủ công bắt buộc phải ghi người thực hiện")
	}

	// Nhật ký lưu số lượng LUÔN DƯƠNG; hướng nằm ở loại biến động.
	qty := in.Delta
	if qty < 0 {
		qty = -qty
	}

	return s.simpleChange(ctx, in.ItemID, qty, domain.MovementAdjust, "", in.Reason, in.PerformedBy,
		func(i *domain.InventoryItem, t time.Time) error {
			return i.AdjustAvailable(in.Delta, s.quantityCap(), t)
		})
}

// FindOwnedItem tìm bản ghi tồn kho CỦA MỘT CHỦ SỞ HỮU cụ thể.
//
// # Vì sao phải lọc theo chủ sở hữu
//
// Cùng một SKU có thể có nhiều bản ghi tồn kho: hàng của nền tảng, hàng của
// seller A gửi ở kho nền tảng, hàng của seller B ở kho riêng. Không lọc
// nghĩa là seller sửa được số lượng hàng của người khác.
//
// `locationID` rỗng = kho nào cũng được; dùng khi seller chỉ có một kho,
// tức là phần lớn trường hợp.
func (s *Service) FindOwnedItem(
	ctx context.Context, skuID, ownerID, locationID ids.ID,
) (*domain.InventoryItem, error) {
	if !locationID.IsZero() {
		return s.repos.Items.FindByKey(ctx, domain.ItemKey{
			SKUID: skuID, LocationID: locationID, OwnerID: ownerID,
		})
	}

	found, err := s.repos.Items.FindBySKUs(ctx, []ids.ID{skuID}, "")
	if err != nil {
		return nil, err
	}
	for _, item := range found[skuID] {
		if item.OwnerID() == ownerID {
			return item, nil
		}
	}
	return nil, domain.ErrNotFound
}

// SetAvailableInput là yêu cầu đặt số lượng khả dụng về một con số ĐÃ ĐẾM.
type SetAvailableInput struct {
	ItemID ids.ID

	// Target là số lượng khả dụng SAU khi điều chỉnh — con số TUYỆT ĐỐI,
	// không phải chênh lệch.
	Target int

	Reason      string
	PerformedBy ids.ID
}

// SetAvailable đưa số lượng khả dụng về đúng con số seller đã kiểm kê.
//
// # Vì sao không tính chênh lệch ở tầng gọi rồi dùng Adjust
//
// Tính `delta = target - current` bằng một lần ĐỌC RIÊNG rồi mới ghi là
// đọc-rồi-ghi ngoài vòng thử lại. Giữa hai bước đó, một khách đặt hàng làm
// số khả dụng đổi, và chênh lệch cũ áp lên số mới cho ra con số SAI — không
// phải con số seller đã đếm.
//
// Ở đây phép trừ nằm BÊN TRONG vòng thử lại: xung đột khóa lạc quan làm
// đọc lại và tính lại, nên kết quả luôn là con số đã đếm.
//
// Cùng loại lỗi với bộ đếm khuyến mãi (P3 backlog), chỉ khác chỗ xảy ra.
func (s *Service) SetAvailable(ctx context.Context, in SetAvailableInput) error {
	if in.Target < 0 {
		return errors.New("inventory: số lượng kiểm kê không được âm")
	}
	if in.Reason == "" {
		return errors.New("inventory: điều chỉnh thủ công bắt buộc phải nêu lý do")
	}
	if in.PerformedBy.IsZero() {
		return errors.New("inventory: điều chỉnh thủ công bắt buộc phải ghi người thực hiện")
	}

	return s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		item, err := r.Items.FindByID(ctx, in.ItemID)
		if err != nil {
			return err
		}

		delta := in.Target - item.Available()
		if delta == 0 {
			// Không có gì đổi thì KHÔNG ghi nhật ký: một dòng "điều chỉnh
			// 0 đơn vị" làm loãng nhật ký mà không nói lên điều gì.
			return nil
		}

		qty := delta
		if qty < 0 {
			qty = -qty
		}

		var saved *domain.InventoryItem
		return s.mutate(ctx, r, item, mutation{
			apply: func(i *domain.InventoryItem, t time.Time) error {
				return i.AdjustAvailable(delta, s.quantityCap(), t)
			},
			movement:    domain.MovementAdjust,
			quantity:    qty,
			reason:      in.Reason,
			performedBy: in.PerformedBy,
			result:      &saved,
		})
	})
}

// ErrAmbiguousItem — một SKU ở một kho có tồn kho của NHIỀU chủ sở hữu.
//
// Không phải lỗi dữ liệu: hàng seller gửi ở kho nền tảng vẫn THUỘC seller,
// nên cùng SKU cùng kho có bản ghi riêng cho từng chủ. Nghĩa là cặp
// (sku, kho) KHÔNG đủ định danh một bản ghi tồn kho.
//
// Đoán bừa một trong số đó là kiểu hỏng tệ nhất ở đây: sửa nhầm tồn kho
// của người khác, và cả hai bên đều không biết cho tới khi bán hụt.
var ErrAmbiguousItem = errors.New(
	"inventory: một SKU ở một kho có tồn kho của nhiều chủ sở hữu — " +
		"phải nêu rõ inventory_owner_id")

// FindItemForCount tìm bản ghi tồn kho để kiểm kê.
//
// ownerID rỗng được chấp nhận KHI VÀ CHỈ KHI chỉ có đúng một chủ sở hữu —
// trường hợp thường gặp, và bắt người vận hành gõ thêm một mã dài khi không
// có gì để nhầm chỉ khiến họ chép dán sai.
func (s *Service) FindItemForCount(
	ctx context.Context, skuID, locationID, ownerID ids.ID,
) (*domain.InventoryItem, error) {
	if !ownerID.IsZero() {
		return s.repos.Items.FindByKey(ctx, domain.ItemKey{
			SKUID: skuID, LocationID: locationID, OwnerID: ownerID,
		})
	}

	bySKU, err := s.repos.Items.FindBySKUs(ctx, []ids.ID{skuID}, locationID)
	if err != nil {
		return nil, err
	}
	matches := bySKU[skuID]
	switch len(matches) {
	case 0:
		return nil, domain.ErrNotFound
	case 1:
		return matches[0], nil
	default:
		return nil, ErrAmbiguousItem
	}
}

// CapPort đọc trần số lượng NGHIỆP VỤ đang áp dụng.
//
// Cổng do BÊN GỌI khai: module inventory nói nó cần một con số, không nói
// con số đến từ đâu. Nil thì dùng mặc định — module vẫn chạy đúng khi
// chưa nối dây phần cấu hình.
type CapPort interface {
	QuantityCap() int
}

// quantityCap trả trần đang áp dụng, hoặc 0 để domain tự dùng mặc định.
func (s *Service) quantityCap() int {
	if s.capPort == nil {
		return 0
	}
	return s.capPort.QuantityCap()
}

// CountInput là một lần kiểm kê thủ công của quản trị viên.
//
// Available/Damaged là con số TUYỆT ĐỐI đếm được; nil = không khai.
type CountInput struct {
	ItemID      ids.ID
	Available   *int
	Damaged     *int
	Reason      string
	PerformedBy ids.ID
}

// CountResult là ảnh chụp trước và sau, để người kiểm kê đối chiếu.
type CountResult struct {
	Before domain.Quantities
	After  domain.Quantities
}

// Count đặt số khả dụng và số hỏng theo kết quả đếm thực tế.
//
// # Vì sao con số TUYỆT ĐỐI, và vì sao phép trừ nằm TRONG vòng thử lại
//
// Người kiểm kê đếm ra một con số, không đếm ra một chênh lệch. Nhưng tính
// chênh lệch ở tầng trên rồi gửi xuống là đọc-rồi-ghi ngoài vòng khóa lạc
// quan: giữa hai bước có khách đặt hàng, và chênh lệch cũ áp lên số mới cho
// ra con số KHÔNG PHẢI cái đã đếm. `withRetry` đọc lại và áp lại con số
// tuyệt đối, nên kết quả luôn là cái người đếm khẳng định.
//
// Đây là cùng một lập luận với `SetAvailable` ở phía seller; khác biệt là
// bản này đặt được CẢ số hỏng, và đặt cả hai trong MỘT lần ghi.
//
// # Vì sao lý do dài hơn
//
// Quản trị viên sửa được tồn kho của BẤT KỲ ai, kể cả hàng thuộc sở hữu
// seller. Quyền rộng hơn thì đòi hỏi giải trình chặt hơn — tầng interfaces
// cưỡng chế độ dài, ở đây chỉ đòi không rỗng.
func (s *Service) Count(ctx context.Context, in CountInput) (*CountResult, error) {
	if in.Reason == "" {
		return nil, errors.New("inventory: kiểm kê bắt buộc phải nêu lý do")
	}
	if in.PerformedBy.IsZero() {
		return nil, errors.New("inventory: kiểm kê bắt buộc phải ghi người thực hiện")
	}

	var counted CountResult
	err := s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		item, err := r.Items.FindByID(ctx, in.ItemID)
		if err != nil {
			return err
		}
		before := item.Quantities()

		var saved *domain.InventoryItem
		err = s.mutate(ctx, r, item, mutation{
			apply: func(i *domain.InventoryItem, t time.Time) error {
				return i.Count(in.Available, in.Damaged, s.quantityCap(), t)
			},
			movement:    domain.MovementAdjust,
			quantity:    countDelta(before, in),
			reason:      in.Reason,
			performedBy: in.PerformedBy,
			result:      &saved,
		})

		// Đếm ra đúng con số đang có là kết quả TỐT, không phải lỗi: thoát
		// êm và KHÔNG ghi dòng biến động nào. Một dòng "thay đổi 0 đơn vị"
		// chỉ làm loãng sổ kho.
		if errors.Is(err, domain.ErrCountUnchanged) {
			counted = CountResult{Before: before, After: before}
			return nil
		}
		if err != nil {
			return err
		}

		counted = CountResult{Before: before, After: saved.Quantities()}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &counted, nil
}

// countDelta là độ lớn thay đổi, dùng cho cột số lượng của dòng biến động.
//
// Cộng trị tuyệt đối của cả hai phần: một lần kiểm kê chuyển 5 đơn vị từ
// lành sang hỏng là 10 đơn vị bị động tới, và ghi 0 sẽ khiến dòng nhật ký
// trông như không có gì xảy ra.
func countDelta(before domain.Quantities, in CountInput) int {
	total := 0
	if in.Available != nil {
		total += absInt(*in.Available - before.Available())
	}
	if in.Damaged != nil {
		total += absInt(*in.Damaged - before.Damaged())
	}
	return total
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// simpleChange áp dụng một thay đổi số lượng kèm ghi nhật ký.
func (s *Service) simpleChange(
	ctx context.Context, itemID ids.ID, qty int,
	mType domain.MovementType, refID ids.ID, reason string, by ids.ID,
	apply func(*domain.InventoryItem, time.Time) error,
) error {
	return s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		item, err := r.Items.FindByID(ctx, itemID)
		if err != nil {
			return err
		}
		var saved *domain.InventoryItem
		return s.mutate(ctx, r, item, mutation{
			apply:       apply,
			movement:    mType,
			quantity:    qty,
			referenceID: refID,
			reason:      reason,
			performedBy: by,
			result:      &saved,
		})
	})
}

// ---------------------------------------------------------------- Nội bộ

// mutation mô tả một thay đổi số lượng kèm dòng nhật ký tương ứng.
type mutation struct {
	apply       func(*domain.InventoryItem, time.Time) error
	movement    domain.MovementType
	quantity    int
	referenceID ids.ID
	reason      string
	performedBy ids.ID
	result      **domain.InventoryItem
}

// mutate áp dụng thay đổi, ghi bằng khóa lạc quan, và ghi nhật ký.
//
// Ba việc này phải cùng thành công hoặc cùng thất bại — chúng chạy trong
// giao dịch do withRetry mở. Quy tắc 4: mọi biến động phải có vết.
func (s *Service) mutate(
	ctx context.Context, r domain.Repos, item *domain.InventoryItem, m mutation,
) error {
	// Giữ version ĐÃ ĐỌC trước khi sửa: đó là cái database dùng để phát
	// hiện có tiến trình khác chen vào.
	expectedVersion := item.Version()
	now := s.clock.Now()

	if err := m.apply(item, now); err != nil {
		return err
	}

	if err := r.Items.ApplyChange(ctx, item, expectedVersion); err != nil {
		return err
	}

	movement, err := domain.NewMovement(domain.NewMovementParams{
		InventoryItemID: item.ID(),
		SKUID:           item.SKUID(),
		Type:            m.movement,
		Quantity:        m.quantity,
		QuantityAfter:   item.Available(),
		Reason:          m.reason,
		PerformedBy:     m.performedBy,
		ReferenceID:     m.referenceID,
		Now:             now,
	})
	if err != nil {
		return err
	}
	if err := r.Movements.Append(ctx, movement); err != nil {
		return err
	}

	// HẾT HÀNG: phát tín hiệu nhu cầu bị bỏ lỡ.
	//
	// Phát Ở ĐÂY, trong giao dịch của `withRetry`, nên tồn về 0 và tín
	// hiệu cùng thành công hoặc cùng thất bại. Ghi rời thì tồn về 0 mà
	// tín hiệu không tồn tại — và đó là dữ liệu KHÔNG tạo ngược được:
	// module supply-chain tồn tại từ MVP chính vì lý do đó.
	//
	// Lỗi phát event KHÔNG làm hỏng thao tác tồn kho: giữ hàng cho khách
	// quan trọng hơn ghi một tín hiệu thống kê. Nhưng nó phải ồn — im
	// lặng ở đây là mất dữ liệu mà không ai biết.
	if item.JustDepleted() && s.events != nil {
		if err := s.events.PublishDepleted(ctx, Depleted{
			InventoryItemID: item.ID(),
			SKUID:           item.SKUID(),
			LocationID:      item.LocationID(),
			OwnerID:         item.OwnerID(),
			OccurredAt:      now,
		}); err != nil {
			return fmt.Errorf("inventory: phát tín hiệu hết hàng: %w", err)
		}
	}

	if m.result != nil {
		*m.result = item
	}
	return nil
}

// withRetry chạy fn trong giao dịch, THỬ LẠI khi xung đột phiên bản.
//
// PHÂN BIỆT HAI LOẠI LỖI (mục 5.4 của đặc tả):
//
//	Xung đột phiên bản → thử lại tối đa 3 lần, chờ ngẫu nhiên ngắn
//	Không đủ hàng      → KHÔNG thử lại, trả lỗi ngay
//
// Phân biệt này quan trọng: hàng không tự xuất hiện, nên thử lại khi hết
// hàng chỉ lãng phí tài nguyên và làm khách chờ lâu hơn trước khi nhận
// câu trả lời "hết hàng".
func (s *Service) withRetry(
	ctx context.Context, fn func(context.Context, domain.Repos) error,
) error {
	var lastErr error

	for round := 0; round < maxRetries; round++ {
		err := s.uow.Do(ctx, fn)
		if err == nil {
			return nil
		}
		if !errors.Is(err, domain.ErrVersionConflict) {
			// Mọi lỗi khác — kể cả hết hàng — trả về NGAY.
			return err
		}

		lastErr = err

		// Chờ ngẫu nhiên tăng dần trước khi thử lại.
		//
		// Ngẫu nhiên là cần thiết: nếu mọi request xung đột cùng chờ đúng
		// một khoảng rồi cùng thử lại, chúng lại xung đột tiếp.
		if round < maxRetries-1 {
			// Dùng bộ sinh TOÀN CỤC của math/rand/v2, an toàn khi nhiều
			// goroutine gọi cùng lúc.
			//
			// Một *rand.Rand dùng chung KHÔNG an toàn: nó giữ trạng thái
			// nội bộ và nhiều request tranh nhau ghi vào đó. Đây đúng là
			// hàm bị gọi song song nhiều nhất trong hệ thống — mỗi lần
			// tranh chấp tồn kho đều đi qua đây.
			delay := time.Duration(rand.IntN(10*(round+1))+1) * time.Millisecond
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
	}

	return fmt.Errorf("%w: đã thử lại %d lần", lastErr, maxRetries)
}

// UncommitInput là yêu cầu trả hàng ĐÃ CAM KẾT về khả dụng.
type UncommitInput struct {
	SKUID   ids.ID
	OwnerID ids.ID

	// LocationID rỗng = kho ĐẦU TIÊN của chủ sở hữu này có SKU đó.
	//
	// Chấp nhận được vì đơn thực hiện chỉ giữ hàng ở một kho, và bên gọi
	// biết kho nào thì nên nói ra.
	LocationID ids.ID

	Quantity    int
	Reason      string
	ReferenceID ids.ID
	PerformedBy ids.ID
}

// UncommitInRepos trả hàng đã cam kết về khả dụng, bằng GIAO DỊCH CỦA BÊN
// GỌI.
//
// # Vì sao dùng giao dịch của bên gọi
//
// Cùng lý do với CommitInRepos: dispatcher đã mở giao dịch để đánh dấu
// event đã xử lý, và thay đổi tồn kho phải nằm trong CÙNG giao dịch. Tách
// rời thì nhả hàng có thể thành công trong khi đánh dấu thất bại — lần
// thử lại sẽ nhả LẦN THỨ HAI, và lần này là hàng không có thật.
//
// Không có cơ chế thử lại bên trong: việc đó do dispatcher làm, và thử
// lại trong một giao dịch đã hỏng là vô nghĩa.
//
// # Vì sao Committed → Available chứ không phải → Reserved
//
// Phiên thanh toán đã kết thúc từ lâu, không còn ai giữ chỗ. Trả về
// Reserved là tạo ra một lượng hàng bị khóa mà không reservation nào đứng
// sau — tiến trình dọn sẽ không bao giờ tìm thấy nó.
func (s *Service) UncommitInRepos(
	ctx context.Context, r domain.Repos, in UncommitInput,
) error {
	if in.Quantity <= 0 {
		return nil
	}

	item, err := s.findOwnedItemIn(ctx, r, in.SKUID, in.OwnerID, in.LocationID)
	if err != nil {
		return err
	}

	// Nhả nhiều hơn số đang cam kết là dấu hiệu event bị xử lý hai lần
	// hoặc dữ liệu lệch. Cắt xuống thay vì để domain trả lỗi: bên nhận
	// event mà lỗi thì bị thử lại mãi, và lần nào cũng lỗi như nhau.
	//
	// Cắt xuống KHÔNG che giấu vấn đề — nó được ghi vào nhật ký biến động
	// với số lượng thật đã nhả, nên đối soát vẫn thấy.
	qty := in.Quantity
	if committed := item.Quantities().Committed(); qty > committed {
		qty = committed
	}
	if qty == 0 {
		return nil
	}

	var saved *domain.InventoryItem
	return s.mutate(ctx, r, item, mutation{
		apply: func(i *domain.InventoryItem, t time.Time) error {
			return i.Uncommit(qty, t)
		},
		movement:    domain.MovementUncommit,
		quantity:    qty,
		reason:      in.Reason,
		referenceID: in.ReferenceID,
		performedBy: in.PerformedBy,
		result:      &saved,
	})
}

// findOwnedItemIn giống FindOwnedItem nhưng dùng repo của bên gọi.
func (s *Service) findOwnedItemIn(
	ctx context.Context, r domain.Repos, skuID, ownerID, locationID ids.ID,
) (*domain.InventoryItem, error) {
	if !locationID.IsZero() {
		return r.Items.FindByKey(ctx, domain.ItemKey{
			SKUID: skuID, LocationID: locationID, OwnerID: ownerID,
		})
	}
	found, err := r.Items.FindBySKUs(ctx, []ids.ID{skuID}, "")
	if err != nil {
		return nil, err
	}
	for _, item := range found[skuID] {
		if item.OwnerID() == ownerID {
			return item, nil
		}
	}
	return nil, domain.ErrNotFound
}

// changeOnce như simpleChange, nhưng gọi lại với cùng chứng từ thì KHÔNG làm gì.
//
// Bên gọi làm lại bước này khi lượt trước hỏng giữa chừng, và ghi hai lần là
// hàng ma. Chứng từ rỗng thì không chống trùng được.
//
// Phép tra nằm TRONG giao dịch ghi: hai lượt cùng lúc đều thấy "chưa ghi" thì
// lượt sau vướng khóa lạc quan, thử lại, và lần này thấy dòng nhật ký.
func (s *Service) changeOnce(
	ctx context.Context, itemID ids.ID, qty int,
	mType domain.MovementType, refID ids.ID, reason string, by ids.ID,
	apply func(*domain.InventoryItem, time.Time) error,
) error {
	return s.withRetry(ctx, func(ctx context.Context, r domain.Repos) error {
		item, err := r.Items.FindByID(ctx, itemID)
		if err != nil {
			return err
		}
		if !refID.IsZero() {
			done, err := r.Movements.Exists(ctx, item.SKUID(), mType, refID)
			if err != nil {
				return err
			}
			if done {
				return nil
			}
		}
		var saved *domain.InventoryItem
		return s.mutate(ctx, r, item, mutation{
			apply:       apply,
			movement:    mType,
			quantity:    qty,
			referenceID: refID,
			reason:      reason,
			performedBy: by,
			result:      &saved,
		})
	})
}
