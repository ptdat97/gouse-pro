-- Tiền hoàn cho hàng KHÁCH TRẢ LẠI vào cùng danh sách chờ chuyển (P3-101).
--
-- Trước đây nhà bán nhận hàng xong thì sổ cái ghi khoản phải trả khách rồi
-- dừng: không danh sách nào nói còn nợ ai, không bước nào ghi nhận đã chuyển.

ALTER TABLE refund_request
    ADD COLUMN source TEXT NOT NULL DEFAULT 'CANCELLATION'
        CONSTRAINT refund_request_source_check
        CHECK (source IN ('CANCELLATION', 'RETURN')),

    -- Tham chiếu VƯỢT MODULE — không có REFERENCES.
    ADD COLUMN return_request_id TEXT NOT NULL DEFAULT '',

    ADD CONSTRAINT refund_request_return_has_id
        CHECK ((source = 'RETURN') = (return_request_id <> '')),

    -- Hủy gói thì mỗi nhà bán một yêu cầu mỗi đơn; trả hàng thì khách trả
    -- được nhiều lần trong một đơn, nên khóa theo mã yêu cầu trả hàng.
    DROP CONSTRAINT refund_request_once_per_package,

    -- Hàng trả lại không có quản trị viên duyệt: nghĩa vụ phát sinh khi nhà
    -- bán nhận hàng. Bước CHUYỂN TIỀN thì vẫn luôn cần người ký.
    DROP CONSTRAINT refund_request_approval_needs_signer,
    ADD CONSTRAINT refund_request_approval_needs_signer CHECK (
        status = 'PENDING'
        OR (approved_at IS NOT NULL
            AND (source = 'RETURN' OR length(trim(approved_by)) > 0))
    );

ALTER TABLE refund_request ALTER COLUMN source DROP DEFAULT;

CREATE UNIQUE INDEX refund_request_once_per_package
    ON refund_request (order_id, seller_id) WHERE source = 'CANCELLATION';
CREATE UNIQUE INDEX refund_request_once_per_return
    ON refund_request (return_request_id) WHERE source = 'RETURN';

-- Khoản đã ghi sổ từ trước cũng đang nợ khách. Mã lấy lại 26 ký tự của mã yêu
-- cầu trả hàng: vẫn duy nhất, và chạy lại cho cùng kết quả.
INSERT INTO refund_request (
    id, order_id, order_number, seller_id, amount, currency, status,
    approved_at, created_at, updated_at, source, return_request_id)
SELECT 'rfr_' || substr(r.id, 5), r.order_id, o.order_number, r.seller_id,
       l.amount, l.currency, 'APPROVED',
       e.created_at, e.created_at, e.created_at, 'RETURN', r.id
  FROM ledger_entry e
  JOIN ledger_line l ON l.entry_id = e.id
                    AND l.account_type = 'CUSTOMER_REFUND_PAYABLE'
                    AND l.direction = 'CREDIT'
  JOIN return_request r ON r.id = e.reference_id
  JOIN "order" o ON o.id = r.order_id
 WHERE e.entry_type = 'REFUND';
