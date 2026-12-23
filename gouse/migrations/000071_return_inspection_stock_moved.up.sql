-- Mốc hàng đã RỜI trạng thái Returned sau kiểm định (P3-103).
--
-- Kết quả kiểm định ở module returns, số lượng ở inventory: hai giao dịch.
-- Không có mốc này thì dòng "đã kiểm mà hàng chưa chuyển" trông giống hệt dòng
-- đã xong, và không gì tự tìm ra nó.
ALTER TABLE return_line ADD COLUMN stock_moved_at TIMESTAMPTZ;

-- Dòng kiểm từ TRƯỚC coi như đã chuyển. Nhật ký kho cũ không ghi nó thuộc yêu
-- cầu nào, nên chuyển lại "cho chắc" là nhân đôi hàng ở mọi dòng đã đúng.
UPDATE return_line SET stock_moved_at = COALESCE(inspected_at, now())
 WHERE inspection <> 'PENDING';

ALTER TABLE return_line
    ADD CONSTRAINT return_line_moved_needs_inspection CHECK (
        stock_moved_at IS NULL OR inspection <> 'PENDING'
    );

-- Tập này gần như luôn rỗng: worker quét nó vài phút một lần.
CREATE INDEX return_line_awaiting_stock_move
    ON return_line (inspected_at)
 WHERE inspection <> 'PENDING' AND stock_moved_at IS NULL;
