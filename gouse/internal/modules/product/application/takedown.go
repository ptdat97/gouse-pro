package application

import (
	"context"
	"errors"
	"strings"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/product/domain"
)

// Hành động ghi vào nhật ký kiểm toán.
const (
	ActionTakeDown = "product.take_down"
	ActionRestore  = "product.restore"
)

// errAuditNotConfigured: gỡ hàng mà không để lại vết là việc không được xảy ra.
var errAuditNotConfigured = errors.New("product: chưa nối nhật ký kiểm toán")

// StaffAction là một thao tác của nhân viên lên MỘT sản phẩm.
type StaffAction struct {
	ProductID ids.ID
	ActorID   string
	Reason    string
	RequestID string
}

// AuditRecord là vết của một thao tác lên sản phẩm.
type AuditRecord struct {
	StaffAction
	Action   string
	SellerID ids.ID
	Metadata map[string]any
}

// AuditRecorder ghi vết BẰNG giao dịch của kho lưu trữ.
type AuditRecorder interface {
	RecordProductAction(ctx context.Context, rec AuditRecord) error
}

// TakeDown gỡ một sản phẩm vi phạm khỏi cửa hàng.
//
// Chỉ đụng đúng sản phẩm này: các sản phẩm khác của nhà bán vẫn bán, và đơn đã
// đặt vẫn được giao.
func (s *Service) TakeDown(ctx context.Context, in StaffAction) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, in.ProductID)
	if err != nil {
		return nil, err
	}
	previousStatus := string(p.Status())
	if err := p.TakeDown(in.Reason, s.clock.Now()); err != nil {
		return nil, err
	}
	return s.saveWithAudit(ctx, p, ActionTakeDown, in,
		map[string]any{"previous_status": previousStatus})
}

// Restore gỡ lệnh gỡ: gỡ nhầm, hoặc nhà bán đã chứng minh được.
//
// Trả về ĐANG BÁN thì hỏi lại quyền bán thương hiệu, như lúc duyệt.
func (s *Service) Restore(ctx context.Context, in StaffAction) (*domain.Product, error) {
	p, err := s.products.FindByID(ctx, in.ProductID)
	if err != nil {
		return nil, err
	}
	if err := p.Restore(s.clock.Now()); err != nil {
		return nil, err
	}
	if p.IsVisibleToCustomer() {
		if err := s.checkBrandPermission(ctx, p); err != nil {
			return nil, err
		}
	}
	return s.saveWithAudit(ctx, p, ActionRestore, in,
		map[string]any{"restored_status": string(p.Status())})
}

func (s *Service) saveWithAudit(
	ctx context.Context, p *domain.Product, action string, in StaffAction, metadata map[string]any,
) (*domain.Product, error) {
	if s.audit == nil {
		return nil, errAuditNotConfigured
	}
	err := s.products.SaveWithAudit(ctx, p, func(ctx context.Context) error {
		return s.audit.RecordProductAction(ctx, AuditRecord{
			StaffAction: in, Action: action,
			SellerID: p.CreatedBySellerID(), Metadata: metadata,
		})
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// PauseForSeller: nhà bán tự ngừng bán sản phẩm của mình.
func (s *Service) PauseForSeller(
	ctx context.Context, sellerID, productID ids.ID,
) (*domain.Product, error) {
	return s.changeOwned(ctx, sellerID, productID, func(p *domain.Product) error {
		return p.Deactivate(s.clock.Now())
	})
}

// ResumeForSeller: nhà bán bán lại hàng MÌNH đã ngừng.
//
// Hỏi lại quyền bán thương hiệu: ngừng bán có thể đã nhiều tháng, giấy ủy quyền
// có thể đã bị thu hồi trong lúc đó.
func (s *Service) ResumeForSeller(
	ctx context.Context, sellerID, productID ids.ID,
) (*domain.Product, error) {
	return s.changeOwned(ctx, sellerID, productID, func(p *domain.Product) error {
		if err := p.Reactivate(s.clock.Now()); err != nil {
			return err
		}
		return s.checkBrandPermission(ctx, p)
	})
}

func (s *Service) changeOwned(
	ctx context.Context, sellerID, productID ids.ID, apply func(*domain.Product) error,
) (*domain.Product, error) {
	if sellerID.IsZero() {
		return nil, ErrSellerRequired
	}
	p, err := s.products.FindByID(ctx, productID)
	if err != nil {
		return nil, err
	}
	if err := checkOwnership(p, sellerID); err != nil {
		return nil, err
	}
	if err := apply(p); err != nil {
		return nil, err
	}
	if err := s.products.Save(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// FindForStaff tìm sản phẩm cho nhân viên, MỌI trạng thái và mọi gian hàng.
//
// Khiếu nại thường tới dưới dạng một ĐƯỜNG LIÊN KẾT, nên từ khóa được thử như mã
// sản phẩm và như slug trước khi tìm theo tên.
func (s *Service) FindForStaff(ctx context.Context, f domain.Filter) ([]*domain.Product, error) {
	if ref := lastPathSegment(f.Query); ref != "" && f.AfterID.IsZero() {
		p, err := s.findByReference(ctx, ref)
		if err == nil && matchesStaffFilter(p, f) {
			return []*domain.Product{p}, nil
		}
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	return s.products.List(ctx, f)
}

func (s *Service) findByReference(ctx context.Context, ref string) (*domain.Product, error) {
	if id, err := ids.Parse(ref, ids.PrefixProduct); err == nil {
		return s.products.FindByID(ctx, id)
	}
	return s.products.FindBySlug(ctx, ref)
}

func matchesStaffFilter(p *domain.Product, f domain.Filter) bool {
	return (f.Status == "" || p.Status() == f.Status) &&
		(f.SellerID.IsZero() || p.CreatedBySellerID() == f.SellerID)
}

// lastPathSegment lấy phần cuối của một liên kết sản phẩm; chuỗi thường thì trả
// nguyên.
func lastPathSegment(q string) string {
	q, _, _ = strings.Cut(strings.TrimSpace(q), "?")
	q, _, _ = strings.Cut(q, "#")
	q = strings.TrimRight(q, "/")
	return q[strings.LastIndex(q, "/")+1:]
}
