# Không phá hủy dữ liệu: Soft Delete, vòng đời theo trạng thái, vết kiểm toán

Cách quản lý sản phẩm, nội dung, offer, đơn, nhà bán và mọi dữ liệu nghiệp vụ khác.
Đây là phần áp dụng chi tiết của nguyên tắc P18 trong
[principles.md](../00-overview/principles.md).

## 1. Nguyên tắc

```text
NON-DESTRUCTIVE BY DEFAULT

- Không dùng hard delete đối với dữ liệu nghiệp vụ đã phát sinh quan hệ
  hoặc giao dịch.
- Ưu tiên state transition thay cho destructive mutation.
- Mọi thao tác quản trị có ảnh hưởng nghiệp vụ phải có audit trail.
- Không xóa dữ liệu gốc khi cần điều chỉnh; sử dụng reversal, refund
  hoặc correction record.
- Hard delete chỉ được phép khi dữ liệu chưa phát sinh ràng buộc nghiệp vụ
  hoặc có quy trình xóa được phê duyệt, bao gồm yêu cầu xóa dữ liệu cá nhân
  hợp pháp.
```

Ba phần bổ sung cho nhau, thiếu một phần là hỏng:

| Phần | Trả lời câu hỏi | Thiếu nó thì |
|---|---|---|
| **Soft delete** | Bản ghi cũ còn tra được không? | Đơn cũ trỏ vào khoảng trống |
| **Vòng đời theo trạng thái** | Bây giờ được làm gì với nó? | Cờ `deleted` không phân biệt được "tạm ngừng", "bị gỡ" và "ngừng hẳn" |
| **Vết kiểm toán** | Ai đổi, lúc nào, vì sao? | Không trả lời được khi nhà bán khiếu nại |

---

## 2. Cần bỏ một thứ đi thì làm gì

```text
Đã sai số tiền hoặc số lượng?
    → KHÔNG sửa bản ghi cũ. Ghi thêm bản ghi đảo hoặc điều chỉnh.

Có bản ghi khác trỏ tới, hoặc đã từng hiện ra cho khách?
    → chuyển trạng thái.

Là dữ liệu cá nhân và có yêu cầu xóa hợp lệ?
    → ẩn danh hóa theo audit.md mục 7, giữ lại giao dịch.

Là dữ liệu tạm, hoặc bản nháp chưa ai trỏ tới?
    → được xóa cứng.
```

Không chắc thuộc nhóm nào thì chuyển trạng thái: đường đó còn quay lại được.

---

## 3. Vòng đời của từng loại dữ liệu

Cột "Bỏ bằng cách" mô tả trạng thái có trong mã, trừ dòng ghi rõ là thiết kế.

| Dữ liệu | Trạng thái | Bỏ bằng cách | Quay lại được? |
|---|---|---|---|
| Sản phẩm | `DRAFT` `PENDING_REVIEW` `ACTIVE` `INACTIVE` `ARCHIVED` | Nhà bán ngừng bán, nền tảng gỡ, hoặc lưu trữ | Có, trừ `ARCHIVED` |
| Offer | `DRAFT` `ACTIVE` `SUSPENDED` `ARCHIVED` | Tạm dừng hoặc lưu trữ | Có, trừ `ARCHIVED` |
| Bộ sưu tập | `PLANNING` `ACTIVE` `ENDING` `ARCHIVED` | Lưu trữ | Không |
| Nội dung (thiết kế, Phase 2) | `DRAFT` `PENDING_REVIEW` `REJECTED` `PUBLISHED` `TAKEN_DOWN` `ARCHIVED` | Gỡ hoặc lưu trữ | Theo cách làm của sản phẩm, mục 4 |
| Nhà bán | Xem [seller.md](../04-modules/seller.md) | Đình chỉ | Chưa có đường gỡ đình chỉ (CORE-6) |
| Đơn hàng | Xem [order.md](../04-modules/order.md) | Hủy đơn; hàng đã giao thì trả hàng | Không |
| Bút toán | Bất biến | Ghi bút toán đảo hoặc điều chỉnh | Không áp dụng |
| Tồn kho | Bất biến ở `inventory_movement` | Ghi thêm một biến động kèm lý do | Không áp dụng |
| Lịch sử giá | Bất biến | Ghi thêm một dòng | Không áp dụng |
| Địa chỉ khách | `deleted_at` | Xóa mềm | |
| Hồ sơ khách | Có `ANONYMIZED` | Ẩn danh hóa | Không |
| Giỏ hàng, món trong giỏ, yêu thích | Dữ liệu tạm hoặc sở thích riêng | Xóa cứng | |

**`deleted_at` hay `status`?** Dùng `status` khi thứ đó có vòng đời nghiệp vụ. Dùng
`deleted_at` khi chỉ có hai khả năng còn và không còn, như địa chỉ. Không dùng cả hai
trên một bảng, vì sẽ có lúc chúng nói ngược nhau.

---

## 4. Mẫu áp dụng: gỡ sản phẩm

Module mới có thao tác gỡ, gồm `content`, làm theo mẫu này.

```text
Nhà bán ngừng bán    ACTIVE → INACTIVE             nhà bán tự bật lại được
Nền tảng gỡ          ACTIVE → INACTIVE + lệnh gỡ   nhà bán KHÔNG tự bật lại được
Lưu trữ              → ARCHIVED                    không quay lại
```

1. **Hai quyết định khác nhau thì lưu khác nhau.** Lệnh gỡ có lý do, thời điểm và
   trạng thái trước khi gỡ, tách khỏi trạng thái và tách khỏi lý do từ chối duyệt.
2. **Khôi phục trả về đúng trạng thái trước đó.** Hàng nhà bán đang tạm ngừng mà bị gỡ
   thì khôi phục xong vẫn tạm ngừng, không tự lên bán.
3. **Trạng thái và vết kiểm toán ghi trong cùng một giao dịch.** Không ghi được vết thì
   thao tác cũng không xảy ra.
4. **Khóa lạc quan bằng `version`.** Nếu không, nhà bán lưu một bản cũ sẽ ghi đè và xóa
   mất lệnh gỡ mà không ai biết.
5. **Mọi nơi bán hàng đều phải hỏi trạng thái.** Ẩn khỏi danh sách chưa phải là gỡ: giỏ
   hàng, buy box và phiên thanh toán đang mở cũng phải từ chối.
6. **Giao dịch đã xong thì giữ nguyên.** Đơn đặt trước khi gỡ vẫn được giao, vẫn hiện
   đúng tên và giá.

---

## 5. Vết kiểm toán

Mỗi thao tác quản trị ghi: ai, việc gì, lên đối tượng nào, trước và sau, lý do, lúc
nào. Danh sách thao tác bắt buộc và cấu trúc bảng ở [audit.md](audit.md).

- Thao tác lấy đi quyền lợi của người khác, hoặc động tới tiền, phải kèm lý do từ 20
  ký tự.
- `audit_log` không sửa, không xóa được: trigger ở database báo lỗi với cả `UPDATE` lẫn
  `DELETE`.
- Trạng thái hiện tại KHÔNG phải vết kiểm toán. Cột `rejection_reason` chỉ giữ lần từ
  chối gần nhất; lần trước đó đã bị ghi đè.
- Kiểm kê tồn kho dùng `inventory_movement` làm vết, không ghi thêm vào `audit_log`.
  Bảng đó cũng bất biến và có người làm, lý do, số lượng sau.

---

## 6. Khi nào được xóa cứng

| Trường hợp | Điều kiện |
|---|---|
| Bản nháp | Chưa từng gửi duyệt, chưa bản ghi nào trỏ tới |
| Dữ liệu tạm | Giỏ hàng, phiên hết hạn |
| Dữ liệu khối lượng lớn | Theo thời hạn ở [audit.md](audit.md) mục 6 |
| Dữ liệu cá nhân | Có yêu cầu hợp lệ, theo quy trình ở [audit.md](audit.md) mục 7, và việc xóa cũng phải có vết |

Không chạy `DELETE` bằng tay trên production để sửa dữ liệu nghiệp vụ.

**Quy ước trong mã:** `DELETE` rồi `INSERT` lại các dòng con trong một giao dịch được
chấp nhận khi dòng con giữ nguyên mã và không có vòng đời riêng. Hai điều kiện đó hết
đúng thì phải chuyển sang cập nhật từng dòng.

---

## 7. Đối chiếu với mã, ngày 23/12/2026

**Đã đúng:** sổ cái, biến động tồn kho, hai bảng lịch sử giá và `audit_log` đều có
trigger chặn sửa, chặn xóa. Không API nào xóa cứng sản phẩm, offer, đơn hay nhà bán. Ba
thao tác `DELETE` trong đặc tả chỉ chạm giỏ hàng, mã giảm giá của phiên thanh toán và
danh sách yêu thích.

**Chưa đúng:**

| Mã | Chỗ lệch | Hệ quả |
|---|---|---|
| NDD-1 | Duyệt và từ chối sản phẩm không ghi `audit_log`. Chỉ gỡ, khôi phục và duyệt lại hàng từng bị gỡ là có | Không biết ai đã duyệt một món hàng giả, và mất lý do của các lần từ chối trước |
| NDD-2 | Chuyển hồ sơ nhà bán sang chờ duyệt không ghi `audit_log` | Thiếu bước đầu trong lịch sử hồ sơ |
| NDD-3 | Cấp và thu hồi vai trò không tự ghi vết. Hiện chỉ có kích hoạt gian hàng gọi tới, và bước đó có vết riêng | Có trang quản lý nhân viên mà quên việc này thì cấp quyền không để lại dấu |
| NDD-4 | Lưu sản phẩm là xóa hết `variant` và `sku` rồi ghi lại | Mã được giữ nguyên nên chưa mất gì. Nhưng các module khác trỏ tới SKU mà không có khóa ngoại, nên một lỗi làm thiếu dòng sẽ mất SKU mà database không báo |
| NDD-5 | Hàm ẩn danh hóa khách đã có, chưa đường nào gọi theo yêu cầu của khách; địa chỉ trong đơn cũ chưa được ẩn danh | Chưa đáp ứng được yêu cầu xóa dữ liệu cá nhân |
| NDD-6 | Có lưu trữ sản phẩm ở tầng nghiệp vụ, chưa có API và nút | Hàng bỏ hẳn chỉ dừng được ở tạm ngừng |

Việc sửa nằm ở mục NDD trong [backlog](../10-roadmap/backlog.md).

---

## 8. Câu hỏi khi duyệt mã

```text
1. Có DELETE hay ON DELETE CASCADE mới không? Bảng đó thuộc mục nào ở phần 6?
2. Có UPDATE ghi đè một con số hay lý do mà sau này cần tra lại không?
3. Thao tác quản trị mới đã ghi vết trong CÙNG giao dịch chưa?
4. Trạng thái mới: ai vào được, ai ra được, và những nơi đọc nó đã hỏi tới chưa?
```

---

## 9. Tài liệu liên quan

- [audit.md](audit.md): vết kiểm toán, thời hạn lưu, dữ liệu cá nhân
- [data-model.md](data-model.md): quy ước cột và bảng
- [../04-modules/product.md](../04-modules/product.md): vòng đời sản phẩm
- [../04-modules/content.md](../04-modules/content.md): vòng đời nội dung
- [../adr/0008-financial-ledger.md](../adr/0008-financial-ledger.md): sổ cái bất biến
