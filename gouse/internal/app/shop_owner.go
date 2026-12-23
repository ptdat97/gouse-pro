package app

import (
	"context"

	"github.com/fashion-commerce/platform/internal/modules/identity"
	"github.com/fashion-commerce/platform/internal/modules/seller"
)

// shopOwnerGranter nối cổng cấp quyền của `seller` với module identity.
type shopOwnerGranter struct{ identity *identity.Module }

var _ seller.OwnerGranter = (*shopOwnerGranter)(nil)

// GrantOwner cấp SELLER_OWNER kèm phạm vi là gian hàng.
//
// Từ chối người đã gắn với gian hàng khác: mọi màn hình nhà bán dùng gian hàng
// ĐẦU TIÊN trong token, nên gian hàng thứ hai sẽ không bao giờ mở được.
func (g *shopOwnerGranter) GrantOwner(
	ctx context.Context, userID, sellerID string,
) error {
	u, err := g.identity.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, r := range u.Roles {
		isShopRole := r.Role == identity.RoleSellerOwner ||
			r.Role == identity.RoleSellerStaff
		if isShopRole && r.ScopeID != sellerID {
			return seller.ErrApplicantHasShop
		}
	}
	return g.identity.GrantRole(ctx, userID, identity.RoleSellerOwner, sellerID)
}
