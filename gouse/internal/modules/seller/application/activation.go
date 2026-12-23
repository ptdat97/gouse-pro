package application

import (
	"context"
	"errors"
	"strings"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/seller/domain"
)

// Từ APPROVED tới bán được hàng: xem số tài khoản → xác minh → kích hoạt.

var (
	// ErrBankAlreadyVerified: xác minh lại sẽ ghi đè người chịu trách nhiệm.
	ErrBankAlreadyVerified = errors.New("seller: tài khoản đã được xác minh")

	// ErrNoApplicant: hồ sơ nộp trước khi hệ thống ghi lại người nộp.
	ErrNoApplicant = errors.New("seller: hồ sơ không ghi người nộp")

	// ErrApplicantHasShop: người nộp đã làm chủ gian hàng khác.
	ErrApplicantHasShop = errors.New("seller: người nộp hồ sơ đã có gian hàng khác")
)

// OwnerGranter cấp quyền chủ gian hàng cho một tài khoản.
//
// Là PORT: tài khoản và vai trò thuộc module identity.
type OwnerGranter interface {
	// GrantOwner phải IDEMPOTENT: kích hoạt hỏng giữa chừng sẽ gọi lại.
	//
	// Trả ErrApplicantHasShop nếu tài khoản đã gắn với gian hàng KHÁC.
	GrantOwner(ctx context.Context, userID, sellerID string) error
}

// BankVerificationRecord là dữ liệu ghi vết khi xác minh tài khoản.
type BankVerificationRecord struct {
	SellerID  ids.ID
	ActorID   string
	Reason    string
	BankCode  string
	Last4     string
	RequestID string
}

// ActivationRecord là dữ liệu ghi vết khi kích hoạt gian hàng.
type ActivationRecord struct {
	SellerID    ids.ID
	ActorID     string
	OwnerUserID ids.ID
	RequestID   string
}

// BankAccountViewRecord là dữ liệu ghi vết khi xem số tài khoản.
type BankAccountViewRecord struct {
	SellerID  ids.ID
	ActorID   string
	Reason    string
	RequestID string
}

// BankAccountInput là đầu vào chung của hai thao tác trên tài khoản nhận tiền.
type BankAccountInput struct {
	SellerID  ids.ID
	ActorID   string
	Reason    string
	RequestID string
}

func (s *Service) requireActor(actorID string) error {
	if s.audit == nil {
		return errors.New("seller: thiếu AuditRecorder — thao tác nhạy cảm " +
			"không được chạy khi chưa có đường ghi vết kiểm toán")
	}
	if strings.TrimSpace(actorID) == "" {
		return errors.New("seller: thiếu định danh người thực hiện")
	}
	return nil
}

// RevealBankAccount trả hồ sơ kèm số tài khoản ĐẦY ĐỦ, sau khi đã ghi vết.
//
// Ghi vết TRƯỚC, đọc SAU: ghi hỏng thì không ai thấy số.
func (s *Service) RevealBankAccount(
	ctx context.Context, in BankAccountInput,
) (*domain.Seller, string, error) {
	if err := s.requireActor(in.ActorID); err != nil {
		return nil, "", err
	}
	sel, err := s.sellers.FindByID(ctx, in.SellerID)
	if err != nil {
		return nil, "", err
	}
	if err := s.audit.RecordBankAccountView(ctx, BankAccountViewRecord(in)); err != nil {
		return nil, "", err
	}
	number, err := s.sellers.GetBankAccount(ctx, in.SellerID)
	if err != nil {
		return nil, "", err
	}
	return sel, number, nil
}

// VerifyBankAccountWithAudit xác nhận tài khoản nhận tiền là đúng của nhà bán.
//
// Chỉ nhận hồ sơ ĐÃ DUYỆT. Save ghi cả dòng, nên xác minh trong lúc người khác
// đang duyệt sẽ ghi đè trạng thái vừa duyệt về cũ.
func (s *Service) VerifyBankAccountWithAudit(
	ctx context.Context, in BankAccountInput,
) (*domain.Seller, error) {
	if err := s.requireActor(in.ActorID); err != nil {
		return nil, err
	}
	sel, err := s.sellers.FindByID(ctx, in.SellerID)
	if err != nil {
		return nil, err
	}
	if sel.Status() != domain.StatusApproved {
		return nil, domain.ErrInvalidStatus
	}
	if sel.BankAccountVerified() {
		return nil, ErrBankAlreadyVerified
	}
	if err := sel.VerifyBankAccount(s.clock.Now()); err != nil {
		return nil, err
	}

	err = s.sellers.SaveWithAudit(ctx, sel, func(txCtx context.Context) error {
		return s.audit.RecordBankVerification(txCtx, BankVerificationRecord{
			SellerID:  in.SellerID,
			ActorID:   in.ActorID,
			Reason:    in.Reason,
			BankCode:  sel.BankAccount().BankCode,
			Last4:     sel.BankAccount().Last4,
			RequestID: in.RequestID,
		})
	})
	if err != nil {
		return nil, err
	}
	return sel, nil
}

// ActivateInput là yêu cầu kích hoạt gian hàng từ giao diện quản trị.
type ActivateInput struct {
	SellerID  ids.ID
	ActorID   string
	RequestID string
}

// ActivateWithAudit mở gian hàng VÀ trao quyền chủ cho người đã nộp hồ sơ.
//
// # Vì sao cấp quyền TRƯỚC khi lưu trạng thái
//
// Hai việc ở hai module, không chung giao dịch. Hỏng sau khi cấp quyền thì hồ
// sơ vẫn APPROVED: bấm lại là xong, và quyền cấp sớm chưa bán được gì. Làm
// ngược lại thì gian hàng ACTIVE mà chủ không vào được, và bấm lại bị từ chối.
func (s *Service) ActivateWithAudit(
	ctx context.Context, in ActivateInput,
) (*domain.Seller, error) {
	if err := s.requireActor(in.ActorID); err != nil {
		return nil, err
	}
	if s.owners == nil {
		return nil, errors.New("seller: thiếu OwnerGranter — kích hoạt mà " +
			"không cấp quyền thì chủ gian hàng không vào được")
	}

	sel, err := s.sellers.FindByID(ctx, in.SellerID)
	if err != nil {
		return nil, err
	}
	// Domain cho SUSPENDED → ACTIVE, nhưng gỡ đình chỉ là quyết định khác, cần
	// lý do riêng. Không cho nó đi nhờ đường này.
	if sel.Status() != domain.StatusApproved {
		return nil, domain.ErrInvalidStatus
	}
	if err := sel.Activate(s.clock.Now()); err != nil {
		return nil, err
	}
	owner := sel.ApplicantUserID()
	if owner.IsZero() {
		return nil, ErrNoApplicant
	}

	if err := s.owners.GrantOwner(ctx, owner.String(), sel.ID().String()); err != nil {
		return nil, err
	}

	err = s.sellers.SaveWithAudit(ctx, sel, func(txCtx context.Context) error {
		return s.audit.RecordActivation(txCtx, ActivationRecord{
			SellerID:    in.SellerID,
			ActorID:     in.ActorID,
			OwnerUserID: owner,
			RequestID:   in.RequestID,
		})
	})
	if err != nil {
		return nil, err
	}
	return sel, nil
}
