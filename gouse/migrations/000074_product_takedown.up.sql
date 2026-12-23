-- Gỡ sản phẩm vi phạm mà không đình chỉ cả nhà bán (CORE-7).
--
-- Vì sao cần cột riêng thay vì chỉ đổi status sang INACTIVE: nhà bán tự tạm
-- ngừng cũng là INACTIVE và được tự bật lại. Không phân biệt hai chuyện thì
-- nhà bán bật lại ngay thứ nền tảng vừa gỡ.
ALTER TABLE product
    ADD COLUMN takedown_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN taken_down_at   TIMESTAMPTZ,

    -- Trạng thái ngay trước khi gỡ. Khôi phục phải trả về ĐÚNG chỗ cũ: hàng nhà
    -- bán đang tự tạm ngừng không được bật bán chỉ vì nền tảng gỡ nhầm.
    ADD COLUMN taken_down_from TEXT NOT NULL DEFAULT '',

    -- Khóa lạc quan. Lưu sản phẩm là ghi đè CẢ bản ghi: không có cột này, nhà bán
    -- thêm biến thể đúng lúc nền tảng gỡ hàng sẽ ghi lại status = ACTIVE và xóa
    -- mất lệnh gỡ mà không ai thấy.
    ADD COLUMN version INTEGER NOT NULL DEFAULT 1;

ALTER TABLE product
    ADD CONSTRAINT product_takedown_complete CHECK (
        (taken_down_at IS NULL AND takedown_reason = '' AND taken_down_from = '')
        OR (taken_down_at IS NOT NULL
            AND length(trim(takedown_reason)) > 0
            AND taken_down_from IN ('ACTIVE', 'INACTIVE'))
    ),
    -- Hàng bị gỡ thì không thể đang bán.
    ADD CONSTRAINT product_taken_down_not_active CHECK (
        taken_down_at IS NULL OR status <> 'ACTIVE'
    );
