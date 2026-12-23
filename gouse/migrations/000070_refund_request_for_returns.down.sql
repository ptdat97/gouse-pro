-- Lược đồ cũ không chứa được yêu cầu của hàng trả lại. Khoản phải trả vẫn nằm
-- trong sổ cái, và migration lên lại dựng lại danh sách từ đó — nhưng mốc và
-- người đã chuyển tiền thì MẤT.
DELETE FROM refund_request WHERE source = 'RETURN';

DROP INDEX refund_request_once_per_return;
DROP INDEX refund_request_once_per_package;

ALTER TABLE refund_request
    DROP CONSTRAINT refund_request_approval_needs_signer,
    ADD CONSTRAINT refund_request_approval_needs_signer CHECK (
        status = 'PENDING'
        OR (approved_at IS NOT NULL AND length(trim(approved_by)) > 0)
    ),
    DROP CONSTRAINT refund_request_return_has_id,
    DROP COLUMN source,
    DROP COLUMN return_request_id,
    ADD CONSTRAINT refund_request_once_per_package UNIQUE (order_id, seller_id);
