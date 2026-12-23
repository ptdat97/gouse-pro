package domain

import (
	"strings"
	"time"
)

// Takedown là lệnh GỠ sản phẩm do nền tảng đặt.
//
// Tách khỏi `rejectionReason`: từ chối là "chưa cho lên kệ", gỡ là "đã lên kệ
// và bị lấy xuống". Nhà bán tự bật lại được hàng mình tạm ngừng, không tự bật
// lại được hàng bị gỡ.
type Takedown struct {
	Reason string
	At     time.Time

	// From là trạng thái ngay trước khi gỡ — khôi phục trả về đúng chỗ đó.
	From Status
}

func (t *Takedown) clone() *Takedown {
	if t == nil {
		return nil
	}
	c := *t
	return &c
}

// Takedown trả về bản sao, nil nếu sản phẩm không bị gỡ.
func (p *Product) Takedown() *Takedown { return p.takedown.clone() }

// IsTakenDown cho biết lệnh gỡ còn hiệu lực không — kể cả khi nhà bán đã sửa
// và sản phẩm đang chờ duyệt lại.
func (p *Product) IsTakenDown() bool { return p.takedown != nil }

// Version là phiên bản đã đọc từ kho, dùng cho khóa lạc quan.
func (p *Product) Version() int { return p.version }

// MarkSaved ghi nhận phiên bản vừa lưu. CHỈ tầng infrastructure được gọi.
func (p *Product) MarkSaved(version int) { p.version = version }

// TakeDown gỡ sản phẩm khỏi cửa hàng theo quyết định của nền tảng.
//
// Nhận cả hàng INACTIVE: nhà bán tự tạm ngừng để né rồi bật lại sau là đường
// tránh hiển nhiên nhất. Hàng chờ duyệt thì từ chối (`Reject`), không gỡ.
func (p *Product) TakeDown(reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrEmptyTakedownReason
	}
	if p.IsTakenDown() {
		return ErrTakenDown
	}
	from := p.status
	switch from {
	case StatusActive:
		if err := p.transition(StatusInactive, now); err != nil {
			return err
		}
	case StatusInactive:
		p.touch(now)
	default:
		return ErrInvalidStatus
	}
	p.takedown = &Takedown{Reason: reason, At: now, From: from}
	return nil
}

// Restore gỡ lệnh gỡ, trả sản phẩm về trạng thái TRƯỚC khi bị gỡ.
//
// Hàng nhà bán đã sửa và gửi duyệt lại thì đi qua `Approve`, không qua đây:
// nội dung đã đổi nên phải có người xem.
func (p *Product) Restore(now time.Time) error {
	if !p.IsTakenDown() {
		return ErrNotTakenDown
	}
	if p.status != StatusInactive {
		return ErrInvalidStatus
	}
	if p.takedown.From == StatusActive {
		if err := p.transition(StatusActive, now); err != nil {
			return err
		}
	} else {
		p.touch(now)
	}
	p.takedown = nil
	return nil
}

// IsEditable cho biết nhà bán sửa được nội dung không: nháp, hàng đang bán, và
// hàng bị nền tảng gỡ. Hàng tự tạm ngừng thì không — bật lại nó không qua duyệt.
func (p *Product) IsEditable() bool {
	switch p.status {
	case StatusDraft, StatusActive:
		return true
	case StatusInactive:
		return p.IsTakenDown()
	}
	return false
}

// AddVariantsFromSeller thêm biến thể theo yêu cầu của NHÀ BÁN.
//
// Biến thể mới mang màu, size và ảnh mới — là nội dung khách thấy. Nên hàng đã
// qua duyệt phải duyệt lại, đúng quy tắc của `Edit`.
//
// Tất cả hoặc không gì: hỏng ở biến thể nào thì sản phẩm giữ nguyên.
func (p *Product) AddVariantsFromSeller(list []*Variant, now time.Time) error {
	if !p.IsEditable() {
		return ErrInvalidStatus
	}
	before := p.variants
	p.variants = append([]*Variant(nil), before...)
	for _, v := range list {
		if err := p.AddVariant(v, now); err != nil {
			p.variants = before
			return err
		}
	}
	if p.status == StatusDraft {
		return nil
	}
	return p.transition(StatusPendingReview, now)
}

// IsKnown cho biết chuỗi này có phải một trạng thái thật không.
func (s Status) IsKnown() bool {
	switch s {
	case StatusDraft, StatusPendingReview, StatusActive, StatusInactive, StatusArchived:
		return true
	}
	return false
}
