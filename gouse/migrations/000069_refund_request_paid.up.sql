-- Bước cuối của hoàn tiền: ghi nhận đã chuyển tiền cho khách (P3-100).
--
-- Migration 000066 dừng ở APPROVED, nên khoản phải trả khách nằm mãi trên sổ
-- và không ai biết khoản nào đã chuyển, khoản nào còn nợ.

ALTER TABLE refund_request
    ADD COLUMN paid_at TIMESTAMPTZ,
    ADD COLUMN paid_by TEXT NOT NULL DEFAULT '';

ALTER TABLE refund_request
    DROP CONSTRAINT refund_request_status_check,
    ADD CONSTRAINT refund_request_status_check
        CHECK (status IN ('PENDING', 'APPROVED', 'PAID')),

    -- PAID cũng phải có người DUYỆT: không có đường nào nhảy qua bước duyệt.
    DROP CONSTRAINT refund_request_approval_needs_signer,
    ADD CONSTRAINT refund_request_approval_needs_signer CHECK (
        status = 'PENDING'
        OR (approved_at IS NOT NULL AND length(trim(approved_by)) > 0)
    ),
    ADD CONSTRAINT refund_request_paid_needs_signer CHECK (
        status <> 'PAID'
        OR (paid_at IS NOT NULL AND length(trim(paid_by)) > 0)
    );
