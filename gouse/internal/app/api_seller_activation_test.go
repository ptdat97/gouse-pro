package app

import (
	"context"
	"net/http"
	"strings"
	"testing"

	idsPkg "github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/modules/identity"
	"github.com/fashion-commerce/platform/internal/modules/seller"
)

// Đường từ hồ sơ nhà bán tới lúc bán được hàng — P3-105.
//
// Trước đây đường này dừng ở APPROVED: xác minh ngân hàng và kích hoạt có đủ ở
// domain mà không endpoint nào gọi, và không gì cấp quyền cho chủ gian hàng.

const (
	verifyReason    = "Chuyển thử 1.000đ ngày 23/12, tên người nhận khớp"
	revealReason    = "Lấy số tài khoản để chuyển khoản thử xác minh"
	shopBankFull    = "1903888777666"
	shopPassword    = "MatKhauDuDai@2026"
	adminSellers    = "/api/v1/admin/sellers/"
	sellerOffers    = "/api/v1/seller/offers"
	blockActivation = "test_block_seller_activate"
)

// shopApplicant là người nộp hồ sơ, và gian hàng họ vừa nộp.
type shopApplicant struct{ email, userID, token, sellerID string }

func (a *apiTest) applicant(t *testing.T) shopApplicant {
	t.Helper()
	email := newEmail("chushop")
	u, err := a.mods.identity.Register(context.Background(),
		identity.RegisterRequest{Email: email, Password: shopPassword})
	if err != nil {
		t.Fatalf("tạo tài khoản: %v", err)
	}
	p := shopApplicant{email: email, userID: u.ID}
	p.token = a.logIn(t, email)
	p.sellerID = a.applyShop(t, p.token)
	return p
}

func (a *apiTest) logIn(t *testing.T, email string) string {
	t.Helper()
	res := a.call(http.MethodPost, "/api/v1/auth/login",
		map[string]any{"email": email, "password": shopPassword}, nil)
	tok, _ := res.body["access_token"].(string)
	if tok == "" {
		t.Fatalf("đăng nhập: %s", res.raw)
	}
	return tok
}

func (a *apiTest) applyShop(t *testing.T, token string) string {
	t.Helper()
	res := a.call(http.MethodPost, "/api/v1/sellers", map[string]any{
		"seller_type": "BUSINESS", "business_name": "Xưởng May Kích Hoạt",
		// Email liên hệ của NGƯỜI KHÁC: quyền không được đi theo nó.
		"contact_email": "nguoikhac@example.com", "contact_phone": "0900112233",
		"bank_account": map[string]any{
			"bank_code": "VCB", "account_number": shopBankFull,
			"account_holder": "XUONG MAY KICH HOAT",
		},
	}, merge(bearer(token), idemKey()))
	s, _ := res.body["seller"].(map[string]any)
	id, _ := s["id"].(string)
	if id == "" {
		t.Fatalf("nộp hồ sơ: HTTP %d %s", res.code, res.raw)
	}
	return id
}

// step gọi một thao tác quản trị và khẳng định mã HTTP.
func (a *apiTest) step(
	t *testing.T, token, sellerID, action string, body map[string]any, want int,
) string {
	t.Helper()
	res := a.call(http.MethodPost, adminSellers+sellerID+"/"+action, body,
		merge(bearer(token), idemKey()))
	if res.code != want {
		t.Fatalf("%s: HTTP %d, cần %d — %s", action, res.code, want, res.raw)
	}
	return res.raw
}

func (a *apiTest) approveShop(t *testing.T, admin, sellerID string) {
	t.Helper()
	a.step(t, admin, sellerID, "submit-review", nil, http.StatusOK)
	a.step(t, admin, sellerID, "approve",
		map[string]any{"commission_rate_bp": 1000}, http.StatusOK)
}

func (a *apiTest) sellerStatus(t *testing.T, sellerID string) string {
	t.Helper()
	v, err := a.mods.seller.GetSeller(context.Background(), sellerID)
	if err != nil {
		t.Fatalf("đọc nhà bán: %v", err)
	}
	return v.Status
}

func (a *apiTest) countBySQL(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := a.db.Pool().QueryRow(context.Background(), query, args...).
		Scan(&n); err != nil {
		t.Fatalf("đếm: %v", err)
	}
	return n
}

func (a *apiTest) auditCount(t *testing.T, action, sellerID string) int {
	t.Helper()
	return a.countBySQL(t, `SELECT count(*) FROM audit_log
		WHERE action = $1 AND resource_id = $2`, action, sellerID)
}

func (a *apiTest) ownsShop(t *testing.T, p shopApplicant) bool {
	t.Helper()
	return a.countBySQL(t, `SELECT count(*) FROM user_role WHERE user_id = $1
		AND role = 'SELLER_OWNER' AND scope_id = $2`, p.userID, p.sellerID) == 1
}

// TestAnApprovedShopCanBeOpenedAndItsApplicantGetsIn đi đúng đường thật: mỗi
// bước do đúng vai trò của nó làm, rồi chủ gian hàng tự đăng nhập.
func TestAnApprovedShopCanBeOpenedAndItsApplicantGetsIn(t *testing.T) {
	a := newAPITest(t)
	merch := a.createAccountWithRole(t, identity.RoleOpsMerchandising)
	finance := a.createAccountWithRole(t, identity.RoleOpsFinance)
	p := a.applicant(t)

	a.approveShop(t, merch, p.sellerID)
	a.step(t, finance, p.sellerID, "verify-bank-account",
		map[string]any{"reason": verifyReason}, http.StatusOK)

	// Xác minh lần hai, khi hồ sơ VẪN APPROVED: từ chối, vết đầu còn nguyên.
	a.step(t, finance, p.sellerID, "verify-bank-account",
		map[string]any{"reason": verifyReason}, http.StatusConflict)

	if got := a.call(http.MethodGet, sellerOffers, nil,
		bearer(p.token)).code; got != http.StatusForbidden {
		t.Errorf("trước kích hoạt đã vào được trung tâm người bán: HTTP %d", got)
	}

	a.step(t, merch, p.sellerID, "activate", nil, http.StatusOK)

	if got := a.sellerStatus(t, p.sellerID); got != "ACTIVE" {
		t.Errorf("trạng thái = %s, cần ACTIVE", got)
	}
	res := a.call(http.MethodGet, sellerOffers, nil, bearer(a.logIn(t, p.email)))
	if res.code != http.StatusOK {
		t.Errorf("chủ gian hàng đăng nhập lại vẫn không vào được: HTTP %d %s",
			res.code, res.raw)
	}
	if !a.ownsShop(t, p) {
		t.Error("quyền chủ không gắn đúng gian hàng vừa kích hoạt")
	}
	for _, action := range []string{"seller.verify_bank_account", "seller.activate"} {
		if n := a.auditCount(t, action, p.sellerID); n != 1 {
			t.Errorf("%s có %d vết, cần 1", action, n)
		}
	}

	// Bấm lại khi đã mở.
	a.step(t, merch, p.sellerID, "activate", nil, http.StatusConflict)
}

func TestAnUnverifiedShopCannotBeActivated(t *testing.T) {
	a := newAPITest(t)
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	p := a.applicant(t)

	// Chưa duyệt thì chưa xác minh được: Save ghi cả dòng nên xác minh lúc này
	// có thể ghi đè một lượt duyệt đang chạy.
	a.step(t, admin, p.sellerID, "verify-bank-account",
		map[string]any{"reason": verifyReason}, http.StatusConflict)

	a.approveShop(t, admin, p.sellerID)
	a.step(t, admin, p.sellerID, "activate", nil, http.StatusConflict)

	// Lý do quá ngắn: không xác minh.
	a.step(t, admin, p.sellerID, "verify-bank-account",
		map[string]any{"reason": "ok"}, http.StatusBadRequest)
	a.step(t, admin, p.sellerID, "activate", nil, http.StatusConflict)

	if a.ownsShop(t, p) {
		t.Error("kích hoạt bị từ chối mà quyền vẫn được cấp")
	}
}

// TestActivationResumesAfterFailingHalfway: quyền đã cấp mà lưu trạng thái hỏng.
func TestActivationResumesAfterFailingHalfway(t *testing.T) {
	a := newAPITest(t)
	ctx := context.Background()
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	p := a.applicant(t)
	a.approveShop(t, admin, p.sellerID)
	a.step(t, admin, p.sellerID, "verify-bank-account",
		map[string]any{"reason": verifyReason}, http.StatusOK)

	// Database từ chối THẬT ở lượt ghi vết, tức là sau khi đã cấp quyền.
	drop := func() {
		_, _ = a.db.Pool().Exec(ctx,
			`ALTER TABLE audit_log DROP CONSTRAINT IF EXISTS `+blockActivation)
	}
	t.Cleanup(drop)
	if _, err := a.db.Pool().Exec(ctx, `ALTER TABLE audit_log ADD CONSTRAINT `+
		blockActivation+` CHECK (action <> 'seller.activate') NOT VALID`); err != nil {
		t.Fatalf("dựng lỗi: %v", err)
	}
	a.step(t, admin, p.sellerID, "activate", nil, http.StatusInternalServerError)
	if got := a.sellerStatus(t, p.sellerID); got != "APPROVED" {
		t.Fatalf("ghi vết hỏng mà trạng thái = %s, cần APPROVED", got)
	}

	drop()
	a.step(t, admin, p.sellerID, "activate", nil, http.StatusOK)
	if !a.ownsShop(t, p) || a.sellerStatus(t, p.sellerID) != "ACTIVE" {
		t.Error("bấm lại không hoàn tất được")
	}
}

// TestOneAccountCannotOwnTwoShops: trung tâm người bán chỉ mở gian hàng đầu
// tiên trong token, nên gian hàng thứ hai sẽ ACTIVE mà không ai vào được.
func TestOneAccountCannotOwnTwoShops(t *testing.T) {
	a := newAPITest(t)
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	p := a.applicant(t)
	second := a.applyShop(t, p.token)

	for _, id := range []string{p.sellerID, second} {
		a.approveShop(t, admin, id)
		a.step(t, admin, id, "verify-bank-account",
			map[string]any{"reason": verifyReason}, http.StatusOK)
	}
	a.step(t, admin, p.sellerID, "activate", nil, http.StatusOK)
	raw := a.step(t, admin, second, "activate", nil, http.StatusConflict)
	if !strings.Contains(raw, "gian hàng khác") {
		t.Errorf("thông báo không nói vì sao: %s", raw)
	}
	if got := a.sellerStatus(t, second); got != "APPROVED" {
		t.Errorf("gian hàng thứ hai = %s, cần APPROVED", got)
	}
}

// TestActivationDoesNotLiftASuspension: domain cho SUSPENDED → ACTIVE.
func TestActivationDoesNotLiftASuspension(t *testing.T) {
	a := newAPITest(t)
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	p := a.applicant(t)
	a.approveShop(t, admin, p.sellerID)
	a.step(t, admin, p.sellerID, "verify-bank-account",
		map[string]any{"reason": verifyReason}, http.StatusOK)
	a.step(t, admin, p.sellerID, "activate", nil, http.StatusOK)
	a.step(t, admin, p.sellerID, "suspend", map[string]any{
		"reason": "Tỷ lệ hủy đơn vượt ngưỡng 30 ngày", "reason_code": "FRAUD",
	}, http.StatusOK)

	a.step(t, admin, p.sellerID, "activate", nil, http.StatusConflict)
	if got := a.sellerStatus(t, p.sellerID); got != "SUSPENDED" {
		t.Errorf("trạng thái = %s, cần SUSPENDED", got)
	}
}

// TestAnApplicationWithoutAnApplicantIsNotGuessed: hồ sơ nộp trước migration 73.
func TestAnApplicationWithoutAnApplicantIsNotGuessed(t *testing.T) {
	a := newAPITest(t)
	admin := a.createAccountWithRole(t, identity.RoleAdmin)
	v, err := a.mods.seller.ApplyAsSeller(context.Background(),
		seller.ApplicationRequest{
			Name: "Hồ Sơ Cũ", SellerType: "BUSINESS", Email: "cu@example.com",
			Slug: "ho-so-cu-" + strings.ToLower(
				idsPkg.MustNew(idsPkg.PrefixSeller).String()[20:]),
			BankAccount: seller.BankAccountInput{BankCode: "VCB",
				AccountNumber: shopBankFull, AccountHolder: "HO SO CU"},
		})
	if err != nil {
		t.Fatalf("nộp hồ sơ: %v", err)
	}
	a.approveShop(t, admin, v.ID)
	a.step(t, admin, v.ID, "verify-bank-account",
		map[string]any{"reason": verifyReason}, http.StatusOK)
	a.step(t, admin, v.ID, "activate", nil, http.StatusConflict)
	if got := a.sellerStatus(t, v.ID); got != "APPROVED" {
		t.Errorf("trạng thái = %s, cần APPROVED", got)
	}
}

func TestSeeingTheFullAccountNumberLeavesATrace(t *testing.T) {
	a := newAPITest(t)
	finance := a.createAccountWithRole(t, identity.RoleOpsFinance)
	p := a.applicant(t)

	// Trang hồ sơ chỉ có bốn số cuối.
	detail := a.call(http.MethodGet, adminSellers+p.sellerID, nil, bearer(finance))
	if strings.Contains(detail.raw, shopBankFull) ||
		detail.body["bank_account_last4"] != "7666" {
		t.Errorf("trang hồ sơ: %s", detail.raw)
	}

	raw := a.step(t, finance, p.sellerID, "reveal-bank-account",
		map[string]any{"reason": "xem"}, http.StatusBadRequest)
	if strings.Contains(raw, shopBankFull) {
		t.Error("thiếu lý do mà vẫn thấy số")
	}

	raw = a.step(t, finance, p.sellerID, "reveal-bank-account",
		map[string]any{"reason": revealReason}, http.StatusOK)
	if !strings.Contains(raw, shopBankFull) {
		t.Errorf("không trả số đầy đủ: %s", raw)
	}
	if n := a.auditCount(t, "seller.view_bank_account", p.sellerID); n != 1 {
		t.Errorf("có %d vết xem số tài khoản, cần 1", n)
	}
}
