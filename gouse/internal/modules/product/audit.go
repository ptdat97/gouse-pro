package product

import (
	"context"
	"errors"

	"github.com/fashion-commerce/platform/internal/modules/product/application"
	productpg "github.com/fashion-commerce/platform/internal/modules/product/infrastructure/postgres"
	"github.com/fashion-commerce/platform/internal/platform/audit"
)

// auditRecorder nối cổng ra của tầng application với nhật ký thao tác.
type auditRecorder struct{ rec *audit.Recorder }

var _ application.AuditRecorder = (*auditRecorder)(nil)

// RecordProductAction ghi vết BẰNG giao dịch của kho lưu trữ. Thiếu giao dịch thì
// trả lỗi: ghi rời nghĩa là có thể gỡ hàng mà không còn vết.
func (a *auditRecorder) RecordProductAction(
	ctx context.Context, in application.AuditRecord,
) error {
	tx, ok := productpg.TxFrom(ctx)
	if !ok {
		return errors.New("product: ghi vết kiểm toán ngoài giao dịch của kho lưu trữ")
	}

	metadata := map[string]any{"seller_id": in.SellerID.String()}
	for k, v := range in.Metadata {
		metadata[k] = v
	}
	return a.rec.WriteSensitive(ctx, tx, audit.Entry{
		ActorType:    audit.ActorUser,
		ActorID:      in.ActorID,
		Action:       in.Action,
		ResourceType: audit.ResourceProduct,
		ResourceID:   in.ProductID.String(),
		Reason:       in.Reason,
		RequestID:    in.RequestID,
		Metadata:     metadata,
	})
}
