// Package postgres cài đặt kho lưu trữ yêu cầu trả hàng.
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
	"github.com/fashion-commerce/platform/internal/modules/returns/domain"
	"github.com/fashion-commerce/platform/internal/platform/eventbus"
)

// Store lưu yêu cầu trả hàng.
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

const cols = `
	id, order_id, seller_id, customer_id, status, reason_code,
	customer_note, reject_reason, refund_amount, refund_currency,
	requested_at, decided_at, received_at, refunded_at,
	version, created_at, updated_at`

// Save ghi yêu cầu VÀ các dòng của nó trong MỘT giao dịch.
//
// Yêu cầu có dòng mà dòng không ghi được là một yêu cầu hoàn 0 đồng — vừa
// vô nghĩa vừa làm khách tưởng đã gửi thành công.
//
// Khóa lạc quan theo `version`: nhà bán duyệt trong lúc khách hủy là ca có
// thật, và ai ghi sau sẽ xóa quyết định của người kia nếu không có ràng buộc.
func (s *Store) Save(ctx context.Context, y *domain.ReturnRequest) error {
	return s.SaveWithEvent(ctx, y, nil)
}

// SaveWithEvent ghi yêu cầu VÀ chạy fn trong CÙNG một giao dịch.
//
// Cần cho Transactional Outbox: yêu cầu trả hàng và tín hiệu nhu cầu sinh
// ra từ nó phải cùng thành công hoặc cùng thất bại. Ghi rời nghĩa là có
// yêu cầu trả hàng mà lý do hoàn không vào được dữ liệu chất lượng — và
// dữ liệu ấy không tạo ngược được.
func (s *Store) SaveWithEvent(
	ctx context.Context, y *domain.ReturnRequest, fn domain.TxFunc,
) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("returns: mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := write(ctx, tx, y); err != nil {
		return err
	}

	if fn != nil {
		if err := fn(eventbus.WithTx(ctx, tx)); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("returns: xác nhận giao dịch: %w", err)
	}
	return nil
}

// Create ghi yêu cầu mới — xem hợp đồng ở `application.Repository`.
//
// Khóa theo ĐƠN: mọi yêu cầu của một đơn xếp hàng, nên yêu cầu sau luôn thấy
// số lượng của yêu cầu trước. `pg_advisory_xact_lock` tự nhả khi giao dịch
// kết thúc.
func (s *Store) Create(
	ctx context.Context, y *domain.ReturnRequest, key string,
	purchased map[ids.ID]int, fn domain.TxFunc,
) (*domain.ReturnRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("returns: mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`,
		"return:"+y.OrderID().String()); err != nil {
		return nil, fmt.Errorf("returns: khóa đơn: %w", err)
	}

	// Lần gửi trước có thể vừa ghi xong trong lúc ta chờ khóa.
	if key != "" {
		var id string
		err := tx.QueryRow(ctx, `
			SELECT id FROM return_request
			 WHERE order_id = $1 AND idempotency_key = $2`,
			y.OrderID().String(), key).Scan(&id)
		if err == nil {
			// Trả kết nối TRƯỚC khi đọc bằng kết nối khác của cùng pool.
			_ = tx.Rollback(ctx)
			return s.FindByID(ctx, ids.ID(id))
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("returns: tra khóa idempotency: %w", err)
		}
	}

	requested, err := requestedQuantities(ctx, tx, y.OrderID())
	if err != nil {
		return nil, err
	}
	for _, l := range y.Lines() {
		if requested[l.OrderLineID]+l.Quantity > purchased[l.OrderLineID] {
			return nil, domain.ErrDuplicateLine
		}
	}

	if err := write(ctx, tx, y); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE return_request SET idempotency_key = $2 WHERE id = $1`,
		y.ID().String(), key); err != nil {
		return nil, fmt.Errorf("returns: ghi khóa idempotency: %w", err)
	}
	if fn != nil {
		if err := fn(eventbus.WithTx(ctx, tx)); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("returns: xác nhận giao dịch: %w", err)
	}
	return y, nil
}

// write ghi yêu cầu và các dòng của nó trong giao dịch của bên gọi.
func write(ctx context.Context, tx pgx.Tx, y *domain.ReturnRequest) error {
	tag, err := tx.Exec(ctx, `
		INSERT INTO return_request (`+cols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		ON CONFLICT (id) DO UPDATE SET
			status        = EXCLUDED.status,
			reject_reason = EXCLUDED.reject_reason,
			decided_at    = EXCLUDED.decided_at,
			received_at   = EXCLUDED.received_at,
			refunded_at   = EXCLUDED.refunded_at,
			updated_at    = EXCLUDED.updated_at,
			version       = return_request.version + 1
		WHERE return_request.version = $15`,
		y.ID().String(), y.OrderID().String(), y.SellerID().String(),
		y.CustomerID().String(), string(y.Status()), string(y.ReasonCode()),
		y.Note(), y.RejectReason(),
		y.RefundAmount().Amount(), string(y.RefundAmount().Currency()),
		y.RequestedAt(), nullTime(y.DecidedAt()), nullTime(y.ReceivedAt()),
		nullTime(y.RefundedAt()),
		y.Version(), y.CreatedAt(), y.UpdatedAt())
	if err != nil {
		return fmt.Errorf("returns: ghi yêu cầu: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrVersionConflict
	}

	// Dòng hàng chỉ ghi một lần, lúc tạo: chúng KHÔNG đổi sau đó.
	for _, d := range y.Lines() {
		if _, err := tx.Exec(ctx, `
			INSERT INTO return_line (
				id, return_request_id, order_line_id, sku_id,
				quantity, line_refund, line_currency,
				reason_code, reason_detail,
				inspection, inspection_note, inspected_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (id) DO UPDATE SET
				inspection      = EXCLUDED.inspection,
				inspection_note = EXCLUDED.inspection_note,
				inspected_at    = EXCLUDED.inspected_at`,
			d.ID.String(), y.ID().String(), d.OrderLineID.String(),
			d.SKUID.String(), d.Quantity,
			d.RefundAmount.Amount(), string(d.RefundAmount.Currency()),
			string(d.ReasonCode), d.Detail,
			inspectionOrDefault(d.Inspection), d.InspectionNote,
			nullTime(d.InspectedAt)); err != nil {
			return fmt.Errorf("returns: ghi dòng trả hàng: %w", err)
		}
	}
	return nil
}

func (s *Store) FindByID(ctx context.Context, id ids.ID) (*domain.ReturnRequest, error) {
	y, err := s.read(ctx, `WHERE id = $1`, id.String())
	if err != nil {
		return nil, err
	}
	if len(y) == 0 {
		return nil, domain.ErrNotFound
	}
	return y[0], nil
}

// FindByKey tra yêu cầu theo khóa idempotency, trong phạm vi MỘT đơn.
func (s *Store) FindByKey(
	ctx context.Context, orderID ids.ID, key string,
) (*domain.ReturnRequest, error) {
	found, err := s.read(ctx, `WHERE order_id = $1 AND idempotency_key = $2`,
		orderID.String(), key)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return found[0], nil
}

func (s *Store) FindByOrder(ctx context.Context, orderID ids.ID) ([]*domain.ReturnRequest, error) {
	return s.read(ctx, `WHERE order_id = $1 ORDER BY requested_at DESC`, orderID.String())
}

func (s *Store) FindBySeller(
	ctx context.Context, sellerID ids.ID, status string, limit int,
) ([]*domain.ReturnRequest, error) {
	if status == "" {
		return s.read(ctx,
			`WHERE seller_id = $1 ORDER BY requested_at DESC LIMIT $2`,
			sellerID.String(), limit)
	}
	return s.read(ctx,
		`WHERE seller_id = $1 AND status = $2 ORDER BY requested_at DESC LIMIT $3`,
		sellerID.String(), status, limit)
}

// FindStuckReceived trả yêu cầu còn dở — xem `application.Repository`.
func (s *Store) FindStuckReceived(
	ctx context.Context, before time.Time, limit int,
) ([]*domain.ReturnRequest, error) {
	return s.read(ctx,
		`WHERE status = 'RECEIVED' AND received_at < $1 ORDER BY received_at LIMIT $2`,
		before, limit)
}

// FindStuckInspections trả yêu cầu kiểm định dở — xem `application.Repository`.
func (s *Store) FindStuckInspections(
	ctx context.Context, before time.Time, limit int,
) ([]*domain.ReturnRequest, error) {
	return s.read(ctx, `
		JOIN (SELECT return_request_id, min(inspected_at) AS oldest_inspection
		        FROM return_line
		       WHERE inspection <> 'PENDING' AND stock_moved_at IS NULL
		         AND inspected_at < $1
		       GROUP BY return_request_id) stuck
		  ON stuck.return_request_id = return_request.id
		ORDER BY oldest_inspection LIMIT $2`, before, limit)
}

// MarkStockMoved ghi mốc riêng, KHÔNG qua Save: nó không phải quyết định của
// ai, nên không được làm lượt ghi khác trên yêu cầu ấy vướng khóa lạc quan.
func (s *Store) MarkStockMoved(ctx context.Context, returnLineID ids.ID, at time.Time) error {
	if _, err := s.pool.Exec(ctx, `
		UPDATE return_line SET stock_moved_at = $2
		 WHERE id = $1 AND stock_moved_at IS NULL`,
		returnLineID.String(), at); err != nil {
		return fmt.Errorf("returns: đánh dấu hàng đã chuyển: %w", err)
	}
	return nil
}

// requestedQuantities đếm số lượng đã xin trả theo từng dòng hàng của đơn.
//
// CHỈ tính các yêu cầu còn hiệu lực: bị từ chối hoặc đã hủy thì không giữ
// chỗ nữa, và khách phải xin lại được.
func requestedQuantities(
	ctx context.Context, tx pgx.Tx, orderID ids.ID,
) (map[ids.ID]int, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.order_line_id, sum(l.quantity)
		  FROM return_line l
		  JOIN return_request r ON r.id = l.return_request_id
		 WHERE r.order_id = $1
		   AND r.status NOT IN ('REJECTED', 'CANCELLED')
		 GROUP BY l.order_line_id`, orderID.String())
	if err != nil {
		return nil, fmt.Errorf("returns: đếm dòng đã xin trả: %w", err)
	}
	defer rows.Close()

	out := map[ids.ID]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[ids.ID(id)] = n
	}
	return out, rows.Err()
}

func (s *Store) read(
	ctx context.Context, where string, args ...any,
) ([]*domain.ReturnRequest, error) {
	rows, err := s.pool.Query(ctx, `SELECT`+cols+` FROM return_request `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("returns: đọc yêu cầu: %w", err)
	}
	defer rows.Close()

	var out []*domain.ReturnRequest
	var reqIDs []string
	byID := map[ids.ID]*domain.RestoreParams{}

	for rows.Next() {
		var p domain.RestoreParams
		var id, orderID, sellerID, customerID, status, reason, currency string
		var amountRaw int64
		var decided, received, refunded *time.Time

		if err := rows.Scan(&id, &orderID, &sellerID, &customerID, &status,
			&reason, &p.Note, &p.RejectReason, &amountRaw, &currency,
			&p.RequestedAt, &decided, &received, &refunded,
			&p.Version, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}

		amount, err := money.New(amountRaw, money.Currency(currency))
		if err != nil {
			return nil, fmt.Errorf("returns: số tiền hỏng ở bản ghi %s: %w", id, err)
		}

		p.ID = ids.ID(id)
		p.OrderID = ids.ID(orderID)
		p.SellerID = ids.ID(sellerID)
		p.CustomerID = ids.ID(customerID)
		p.Status = domain.Status(status)
		p.ReasonCode = domain.ReasonCode(reason)
		p.RefundAmount = amount
		p.DecidedAt = deref(decided)
		p.ReceivedAt = deref(received)
		p.RefundedAt = deref(refunded)

		byID[p.ID] = &p
		reqIDs = append(reqIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(reqIDs) == 0 {
		return nil, nil
	}

	// Nạp dòng hàng theo LÔ, không phải từng cái: danh sách yêu cầu của
	// một gian hàng bận có hàng chục bản ghi.
	lrows, err := s.pool.Query(ctx, `
		SELECT return_request_id, id, order_line_id, sku_id,
		       quantity, line_refund, line_currency, reason_code, reason_detail,
		       inspection, inspection_note, inspected_at, stock_moved_at
		  FROM return_line WHERE return_request_id = ANY($1)
		 ORDER BY created_at, id`, reqIDs)
	if err != nil {
		return nil, fmt.Errorf("returns: đọc dòng trả hàng: %w", err)
	}
	defer lrows.Close()

	for lrows.Next() {
		var reqID, id, lineID, skuID, currency, reason, detail string
		var inspection, inspectNote string
		var inspectedAt, stockMovedAt *time.Time
		var qty int
		var amountRaw int64
		if err := lrows.Scan(&reqID, &id, &lineID, &skuID, &qty, &amountRaw,
			&currency, &reason, &detail, &inspection, &inspectNote, &inspectedAt,
			&stockMovedAt); err != nil {
			return nil, err
		}
		amount, err := money.New(amountRaw, money.Currency(currency))
		if err != nil {
			return nil, err
		}
		if p := byID[ids.ID(reqID)]; p != nil {
			p.Lines = append(p.Lines, domain.Lines{
				ID: ids.ID(id), OrderLineID: ids.ID(lineID),
				SKUID: ids.ID(skuID), Quantity: qty, RefundAmount: amount,
				ReasonCode: domain.ReasonCode(reason), Detail: detail,
				Inspection:     domain.InspectionOutcome(inspection),
				InspectionNote: inspectNote,
				InspectedAt:    deref(inspectedAt),
				StockMovedAt:   deref(stockMovedAt),
			})
		}
	}
	if err := lrows.Err(); err != nil {
		return nil, err
	}

	for _, id := range reqIDs {
		out = append(out, domain.Restore(*byID[ids.ID(id)]))
	}
	return out, nil
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func deref(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

// inspectionOrDefault đảm bảo không ghi chuỗi rỗng vào cột có ràng buộc.
//
// Dòng vừa tạo chưa có kết quả kiểm định, và giá trị zero của kiểu là
// chuỗi rỗng — thứ mà CHECK ở database từ chối.
func inspectionOrDefault(k domain.InspectionOutcome) string {
	if k == "" {
		return string(domain.InspectionPending)
	}
	return string(k)
}
