package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/modules/payment/domain"
)

// RefundRequestStore lưu yêu cầu hoàn tiền.
//
// pool rỗng nghĩa là kho BÁM VÀO giao dịch của bên gọi — cùng khuôn LedgerStore.
type RefundRequestStore struct {
	pool *pgxpool.Pool
	q    querier
}

func NewRefundRequestStore(pool *pgxpool.Pool) *RefundRequestStore {
	return &RefundRequestStore{pool: pool, q: pool}
}

// RefundRequestsForTx trả kho ghi bằng giao dịch của dispatcher.
func RefundRequestsForTx(tx pgx.Tx) *RefundRequestStore {
	return &RefundRequestStore{q: tx}
}

const refundRequestCols = `
	id, order_id, order_number, seller_id, amount, currency, status,
	approved_at, approved_by, paid_at, paid_by, created_at, updated_at, version,
	source, return_request_id`

// Create ghi yêu cầu mới. Trùng (đơn, nhà bán) khi hủy gói là LỖI, không bỏ qua im lặng:
// dispatcher đã chặn event phát lại, nên trùng ở đây nghĩa là một gói bị tính
// hai lần.
func (s *RefundRequestStore) Create(ctx context.Context, r *domain.RefundRequest) error {
	_, err := s.q.Exec(ctx, `
		INSERT INTO refund_request (`+refundRequestCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		r.ID.String(), r.OrderID.String(), r.OrderNumber, r.SellerID.String(),
		r.Amount.Amount(), string(r.Amount.Currency()), string(r.Status),
		nullTime(r.ApprovedAt), r.ApprovedBy.String(),
		nullTime(r.PaidAt), r.PaidBy.String(),
		r.CreatedAt, r.UpdatedAt, r.Version,
		string(r.Source), r.ReturnID.String())
	if err != nil {
		return fmt.Errorf("payment: ghi yêu cầu hoàn tiền: %w", err)
	}
	return nil
}

// CreateWithEntry ghi yêu cầu và bút toán phải trả khách trong CÙNG giao dịch.
//
// Tách ra là có khoản nợ khách trên sổ mà không ai được giao đi chuyển.
// Bút toán ghi TRƯỚC: hai lượt chạy đua thì lượt sau nhận ErrDuplicateEntry.
func (s *RefundRequestStore) CreateWithEntry(
	ctx context.Context, r *domain.RefundRequest, entry *domain.LedgerEntry,
) error {
	if s.pool == nil {
		return errors.New("payment: mở yêu cầu hoàn trả hàng phải tự mở giao dịch")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("payment: mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := LedgerForTx(tx).Append(ctx, entry); err != nil {
		return err
	}
	if err := RefundRequestsForTx(tx).Create(ctx, r); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("payment: chốt giao dịch: %w", err)
	}
	return nil
}

// PaidAtByReturn trả mốc đã chuyển tiền, theo mã yêu cầu trả hàng. Yêu cầu
// chưa chuyển thì vắng mặt.
func (s *RefundRequestStore) PaidAtByReturn(
	ctx context.Context, returnIDs []string,
) (map[string]time.Time, error) {
	rows, err := s.q.Query(ctx, `
		SELECT return_request_id, paid_at FROM refund_request
		 WHERE source = 'RETURN' AND status = 'PAID'
		   AND return_request_id = ANY($1)`, returnIDs)
	if err != nil {
		return nil, fmt.Errorf("payment: đọc mốc chuyển tiền: %w", err)
	}
	defer rows.Close()

	out := map[string]time.Time{}
	for rows.Next() {
		var id string
		var paidAt time.Time
		if err := rows.Scan(&id, &paidAt); err != nil {
			return nil, fmt.Errorf("payment: đọc mốc chuyển tiền: %w", err)
		}
		out[id] = paidAt
	}
	return out, rows.Err()
}

func (s *RefundRequestStore) FindByID(
	ctx context.Context, id ids.ID,
) (*domain.RefundRequest, error) {
	r, err := scanRefundRequest(s.q.QueryRow(ctx,
		`SELECT`+refundRequestCols+` FROM refund_request WHERE id = $1`, id.String()))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrRefundRequestNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("payment: đọc yêu cầu hoàn tiền: %w", err)
	}
	return r, nil
}

func (s *RefundRequestStore) ListByStatus(
	ctx context.Context, status string, limit int,
) ([]*domain.RefundRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.q.Query(ctx, `
		SELECT`+refundRequestCols+` FROM refund_request
		 WHERE ($1 = '' OR status = $1)
		 ORDER BY created_at DESC, id DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, fmt.Errorf("payment: liệt kê yêu cầu hoàn tiền: %w", err)
	}
	defer rows.Close()

	var out []*domain.RefundRequest
	for rows.Next() {
		r, err := scanRefundRequest(rows)
		if err != nil {
			return nil, fmt.Errorf("payment: đọc yêu cầu hoàn tiền: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveWithEntry ghi trạng thái, bút toán và vết kiểm toán cùng lúc.
//
// `version` là chốt chặn thật cho hai người bấm cùng lúc: lượt sau không khớp
// dòng nào, nhận ErrVersionConflict và không ghi gì.
func (s *RefundRequestStore) SaveWithEntry(
	ctx context.Context, r *domain.RefundRequest,
	entry *domain.LedgerEntry, fn domain.TxFunc,
) error {
	if s.pool == nil {
		return errors.New("payment: ký hoàn tiền phải tự mở giao dịch")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("payment: mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE refund_request
		   SET status = $2, approved_at = $3, approved_by = $4,
		       paid_at = $5, paid_by = $6,
		       updated_at = $7, version = version + 1
		 WHERE id = $1 AND version = $8`,
		r.ID.String(), string(r.Status),
		nullTime(r.ApprovedAt), r.ApprovedBy.String(),
		nullTime(r.PaidAt), r.PaidBy.String(),
		r.UpdatedAt, r.Version)
	if err != nil {
		return fmt.Errorf("payment: ghi trạng thái yêu cầu hoàn tiền: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrVersionConflict
	}
	if err := LedgerForTx(tx).AppendWithAudit(ctx, entry, fn); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("payment: chốt giao dịch: %w", err)
	}
	return nil
}

func scanRefundRequest(row pgx.Row) (*domain.RefundRequest, error) {
	var (
		r                     domain.RefundRequest
		id, orderID, sellerID string
		currency, status      string
		approver, payer       string
		source, returnID      string
		amount                int64
		approvedAt, paidAt    *time.Time
	)
	if err := row.Scan(&id, &orderID, &r.OrderNumber, &sellerID, &amount,
		&currency, &status, &approvedAt, &approver, &paidAt, &payer,
		&r.CreatedAt, &r.UpdatedAt, &r.Version,
		&source, &returnID); err != nil {
		return nil, err
	}
	m, err := money.New(amount, money.Currency(currency))
	if err != nil {
		return nil, err
	}
	r.ID, r.OrderID, r.SellerID = ids.ID(id), ids.ID(orderID), ids.ID(sellerID)
	r.Amount, r.Status = m, domain.RefundRequestStatus(status)
	r.ApprovedAt, r.ApprovedBy = deref(approvedAt), ids.ID(approver)
	r.PaidAt, r.PaidBy = deref(paidAt), ids.ID(payer)
	r.Source, r.ReturnID = domain.RefundSource(source), ids.ID(returnID)
	return &r, nil
}
