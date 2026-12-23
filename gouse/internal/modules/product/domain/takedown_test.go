package domain_test

import (
	"errors"
	"testing"

	"github.com/fashion-commerce/platform/internal/modules/product/domain"
)

func newActiveProduct(t *testing.T) *domain.Product {
	t.Helper()
	p := newReadyProduct(t)
	if err := errors.Join(p.SubmitForReview(testNow), p.Approve(testNow)); err != nil {
		t.Fatalf("đưa lên kệ: %v", err)
	}
	return p
}

func TestSellerCannotResumeAProductThePlatformTookDown(t *testing.T) {
	p := newActiveProduct(t)
	if err := p.TakeDown("Nghi hàng giả", testNow); err != nil {
		t.Fatal(err)
	}
	if p.IsVisibleToCustomer() {
		t.Error("hàng bị gỡ vẫn hiện cho khách")
	}
	if err := p.Reactivate(testNow); !errors.Is(err, domain.ErrTakenDown) {
		t.Errorf("bật lại hàng bị gỡ: %v, cần ErrTakenDown", err)
	}
}

// Khôi phục trả về đúng chỗ cũ: hàng nhà bán đang tự ngừng không được tự bật bán.
func TestRestoreReturnsToTheStatusBeforeTakedown(t *testing.T) {
	for _, paused := range []bool{false, true} {
		p := newActiveProduct(t)
		if paused {
			if err := p.Deactivate(testNow); err != nil {
				t.Fatal(err)
			}
		}
		before := p.Status()
		if err := errors.Join(p.TakeDown("Nghi hàng giả", testNow), p.Restore(testNow)); err != nil {
			t.Fatalf("gỡ rồi khôi phục từ %s: %v", before, err)
		}
		if p.Status() != before || p.IsTakenDown() {
			t.Errorf("từ %s: sau khôi phục = %s, còn lệnh gỡ = %v", before, p.Status(), p.IsTakenDown())
		}
	}
}

func TestTakedownPreconditions(t *testing.T) {
	draft := newReadyProduct(t)
	if err := draft.TakeDown("Nghi hàng giả", testNow); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("gỡ hàng nháp: %v", err)
	}
	p := newActiveProduct(t)
	if err := p.TakeDown("  ", testNow); !errors.Is(err, domain.ErrEmptyTakedownReason) {
		t.Errorf("gỡ không lý do: %v", err)
	}
	if err := p.Restore(testNow); !errors.Is(err, domain.ErrNotTakenDown) {
		t.Errorf("khôi phục hàng không bị gỡ: %v", err)
	}
	if err := p.TakeDown("Nghi hàng giả", testNow); err != nil {
		t.Fatal(err)
	}
	if err := p.TakeDown("Lý do khác", testNow); !errors.Is(err, domain.ErrTakenDown) {
		t.Errorf("gỡ lần hai: %v — ghi đè lý do cũ thì mất dấu lần gỡ đầu", err)
	}
}

// Đường khắc phục: sửa → chờ duyệt, lệnh gỡ còn đó để người duyệt thấy → duyệt.
func TestTakenDownProductIsFixedThroughReview(t *testing.T) {
	p := newActiveProduct(t)
	if err := p.TakeDown("Ảnh không đúng hàng", testNow); err != nil {
		t.Fatal(err)
	}
	name := "Tên đã sửa"
	if err := p.Edit(domain.EditParams{Name: &name}, testNow); err != nil {
		t.Fatalf("sửa hàng bị gỡ: %v", err)
	}
	if p.Status() != domain.StatusPendingReview || p.Takedown() == nil {
		t.Fatalf("sau khi sửa: %s, lệnh gỡ = %v", p.Status(), p.Takedown())
	}
	if err := p.Restore(testNow); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("khôi phục thẳng hàng đã đổi nội dung: %v", err)
	}
	if err := p.Approve(testNow); err != nil {
		t.Fatal(err)
	}
	if p.IsTakenDown() {
		t.Error("duyệt xong mà lệnh gỡ vẫn còn")
	}
}

// Hàng tự tạm ngừng bật lại không qua duyệt, nên không được sửa lúc đang ngừng.
func TestPausedProductStaysUneditable(t *testing.T) {
	p := newActiveProduct(t)
	if err := p.Deactivate(testNow); err != nil {
		t.Fatal(err)
	}
	name := "Tráo tên"
	if err := p.Edit(domain.EditParams{Name: &name}, testNow); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("sửa hàng tạm ngừng: %v", err)
	}
	v := newTestVariant(t, map[string]string{"color": "Hồng"})
	if err := p.AddVariantsFromSeller([]*domain.Variant{v}, testNow); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("thêm biến thể vào hàng tạm ngừng: %v", err)
	}
	if err := p.SubmitForReview(testNow); !errors.Is(err, domain.ErrInvalidStatus) {
		t.Errorf("gửi duyệt hàng tạm ngừng: %v", err)
	}
}

func TestSellerVariantsOnALiveProductNeedReview(t *testing.T) {
	p := newActiveProduct(t)
	before := len(p.Variants())
	good := newTestVariant(t, map[string]string{"color": "Hồng"})
	repeated := newTestVariant(t, map[string]string{"color": "Hồng"})
	if err := p.AddVariantsFromSeller([]*domain.Variant{good, repeated}, testNow); !errors.Is(err, domain.ErrDuplicateVariant) {
		t.Fatalf("lô có biến thể trùng: %v", err)
	}
	if len(p.Variants()) != before || p.Status() != domain.StatusActive {
		t.Fatalf("lô hỏng mà sản phẩm đã đổi: %d biến thể, %s", len(p.Variants()), p.Status())
	}
	if err := p.AddVariantsFromSeller([]*domain.Variant{good}, testNow); err != nil {
		t.Fatal(err)
	}
	if p.Status() != domain.StatusPendingReview {
		t.Errorf("thêm biến thể vào hàng đang bán: %s, cần PENDING_REVIEW", p.Status())
	}
}
