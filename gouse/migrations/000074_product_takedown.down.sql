-- Quay lui LÀM MẤT dấu "nền tảng gỡ": hàng bị gỡ thành INACTIVE thường và nhà bán
-- bật lại được. Lý do gỡ vẫn còn trong audit_log.
ALTER TABLE product
    DROP CONSTRAINT IF EXISTS product_taken_down_not_active,
    DROP CONSTRAINT IF EXISTS product_takedown_complete,
    DROP COLUMN IF EXISTS version,
    DROP COLUMN IF EXISTS taken_down_from,
    DROP COLUMN IF EXISTS taken_down_at,
    DROP COLUMN IF EXISTS takedown_reason;
