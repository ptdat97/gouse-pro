-- Phiên nhớ rằng mã đã áp cấp MIỄN PHÍ VẬN CHUYỂN (P3-104).
--
-- Trước đây quyền ấy chỉ có tác dụng ngay lúc nhập mã. Khách chọn (hoặc đổi)
-- hình thức giao SAU đó thì phí được tính lại từ đầu và mã mất tác dụng, trong
-- khi phiên vẫn ghi đang dùng mã.
ALTER TABLE checkout
    ADD COLUMN coupon_free_shipping BOOLEAN NOT NULL DEFAULT false;
