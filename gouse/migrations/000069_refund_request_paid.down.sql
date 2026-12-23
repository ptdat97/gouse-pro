-- Yêu cầu PAID lùi về APPROVED: lược đồ cũ không có chỗ cho nó. Bút toán đã
-- chuyển tiền vẫn nằm trong sổ cái và khóa của nó chặn việc ghi lần hai.
ALTER TABLE refund_request DROP CONSTRAINT refund_request_paid_needs_signer;
UPDATE refund_request SET status = 'APPROVED' WHERE status = 'PAID';

ALTER TABLE refund_request
    DROP CONSTRAINT refund_request_status_check,
    ADD CONSTRAINT refund_request_status_check
        CHECK (status IN ('PENDING', 'APPROVED')),
    DROP CONSTRAINT refund_request_approval_needs_signer,
    ADD CONSTRAINT refund_request_approval_needs_signer CHECK (
        status <> 'APPROVED'
        OR (approved_at IS NOT NULL AND length(trim(approved_by)) > 0)
    ),
    DROP COLUMN paid_at,
    DROP COLUMN paid_by;
