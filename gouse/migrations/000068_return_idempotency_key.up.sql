-- Khóa idempotency của yêu cầu trả hàng.
--
-- Khách gửi yêu cầu, máy chủ ghi xong, rồi mạng đứt trước khi phản hồi về tới
-- nơi. Khách bấm lại với CÙNG khóa. Module này từng nhận khóa rồi bỏ qua, nên
-- lần bấm lại thành yêu cầu thứ hai — và lần hoàn tiền thứ hai.
--
-- Rỗng với các dòng có từ trước: không ai biết khóa của chúng là gì.
ALTER TABLE return_request
    ADD COLUMN idempotency_key TEXT NOT NULL DEFAULT '';

-- Duy nhất trong phạm vi MỘT ĐƠN. Khóa do client sinh, và quyền xem đã kiểm
-- theo đơn: duy nhất toàn bảng sẽ để một khóa trùng ở đơn của người khác chặn
-- yêu cầu của khách này.
CREATE UNIQUE INDEX return_request_idempotency_idx
    ON return_request (order_id, idempotency_key)
    WHERE idempotency_key <> '';

-- Chú thích ở 000033 nói UNIQUE (return_request_id, order_line_id) chặn việc
-- xin trả một món hai lần. Nó chỉ chặn trùng TRONG một yêu cầu; giữa các yêu
-- cầu thì `Store.Create` kiểm tổng số lượng sau khi khóa theo đơn.
