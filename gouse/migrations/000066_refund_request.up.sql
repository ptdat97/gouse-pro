-- refund_request: khách ĐÃ TRẢ TIỀN cho phần hàng mà nhà bán hủy, chờ quản
-- trị viên duyệt hoàn.
--
-- Quyết ngày 23/12/2026: KHÔNG hoàn tự động (P3-96). Doanh thu của phần bị hủy
-- đảo ngay vì đó là sự thật đã xảy ra; còn nghĩa vụ chuyển tiền cho khách chỉ
-- vào sổ cái khi có người ký.

CREATE TABLE refund_request (
    id TEXT PRIMARY KEY CHECK (id LIKE 'rfr\_%' AND length(id) = 30),

    -- Tham chiếu VƯỢT MODULE — không có REFERENCES.
    order_id     TEXT NOT NULL,
    order_number TEXT NOT NULL,
    seller_id    TEXT NOT NULL,

    amount   BIGINT NOT NULL CHECK (amount > 0),
    currency TEXT NOT NULL,

    status TEXT NOT NULL CHECK (status IN ('PENDING', 'APPROVED')),

    approved_at TIMESTAMPTZ,
    approved_by TEXT NOT NULL DEFAULT '',

    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    version    BIGINT NOT NULL DEFAULT 0,

    -- Mỗi nhà bán có đúng một gói trong một đơn, và một gói chỉ hủy một lần.
    -- Hai yêu cầu cho cùng một gói là hoàn tiền hai lần.
    CONSTRAINT refund_request_once_per_package UNIQUE (order_id, seller_id),

    CONSTRAINT refund_request_approval_needs_signer CHECK (
        status <> 'APPROVED'
        OR (approved_at IS NOT NULL AND length(trim(approved_by)) > 0)
    )
);

CREATE INDEX refund_request_status_idx ON refund_request (status, created_at DESC);
