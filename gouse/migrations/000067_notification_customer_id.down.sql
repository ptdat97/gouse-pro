-- Đảo tên. KHÔNG đảo được phần quy đổi dữ liệu: sau 000067 mọi dòng đều mang
-- mã khách, và không còn gì cho biết dòng nào từng mang mã tài khoản. Mã cũ
-- vẫn đọc được các dòng ấy — nó vốn đã ghi mã khách cho thư đơn hàng.
COMMENT ON COLUMN notification_log.customer_id IS NULL;

ALTER INDEX notification_log_customer_idx RENAME TO notification_log_user_idx;
ALTER TABLE notification_log
    RENAME CONSTRAINT notification_log_customer_id_not_null
                   TO notification_log_user_id_not_null;
ALTER TABLE notification_log RENAME COLUMN customer_id TO user_id;
