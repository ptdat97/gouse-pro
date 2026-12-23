-- `notification_log.user_id` chứa HAI không gian mã, và tên cột là nguyên nhân.
--
-- Thư đơn hàng ghi mã KHÁCH (`cus_`), thư xác minh email ghi mã TÀI KHOẢN
-- (`usr_`). Tra lịch sử thư của một người theo mã nào cũng thiếu một nửa.
--
-- Cột giữ mã KHÁCH, vì bước kiểm đồng ý marketing dùng chính giá trị này để
-- tra hồ sơ khách: đưa `usr_` vào đó thì không bao giờ tìm thấy đồng ý nào.
-- Đổi luôn tên cột: `user_id` mời người viết sau ghi `usr_` thêm lần nữa.

ALTER TABLE notification_log RENAME COLUMN user_id TO customer_id;
ALTER TABLE notification_log
    RENAME CONSTRAINT notification_log_user_id_not_null
                   TO notification_log_customer_id_not_null;
ALTER INDEX notification_log_user_idx RENAME TO notification_log_customer_idx;

-- Quy dòng cũ về đúng khách của tài khoản ấy.
UPDATE notification_log n
   SET customer_id = c.id
  FROM customer c
 WHERE n.customer_id LIKE 'usr\_%'
   AND c.user_id = n.customer_id;

-- Tài khoản không có hồ sơ khách: để RỖNG, đúng nghĩa "không gắn với khách
-- nào". Địa chỉ nhận vẫn còn ở `recipient`, nên dấu vết gửi thư không mất.
UPDATE notification_log
   SET customer_id = ''
 WHERE customer_id LIKE 'usr\_%';

COMMENT ON COLUMN notification_log.customer_id IS
    'Mã KHÁCH (cus_), không phải mã tài khoản. Rỗng khi không gắn với hồ sơ khách nào.';
