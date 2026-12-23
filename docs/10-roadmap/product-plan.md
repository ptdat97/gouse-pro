# Lộ trình sản phẩm ba giai đoạn: P0, P1, P2

**Trạng thái:** đề xuất, 23/12/2026 · **Hiện trạng đo tại:** commit `c225b48`

Tài liệu này trả lời ba câu: hệ thống đang ở đâu, làm gì trước, và khi nào được
sang giai đoạn sau. Chi tiết từng việc ghi vào [backlog.md](backlog.md) khi bắt đầu
làm.

> **Nhãn dễ nhầm.** P0, P1, P2 ở đây là **giai đoạn sản phẩm**. Các mã `P0-6`,
> `P1.5`, `P3-105` trong backlog là đánh số cũ, giữ nguyên vì mã nguồn tham chiếu
> tới. Việc của lộ trình này mang mã `CORE-n`, `MKT-n`, `FSH-n`.

---

## 1. Kết luận

1. **Phần lõi mạnh hơn phần vận hành.** Sổ cái, tồn kho, tách đơn theo nhà bán và
   đối soát đã chạy, có test. Phần còn thiếu chủ yếu là chỗ nối ra ngoài (cổng thanh
   toán, hãng vận chuyển, email, lưu ảnh) và màn hình cho người vận hành.
2. **Chưa nên mở bán rộng.** Có thể bán thử COD với ít nhà bán quen, khi đội vận hành
   chấp nhận làm tay các bước ở mục 3.
3. **Giữ thứ tự P0 → P1 → P2 đã đề xuất, với năm điều chỉnh** ở mục 4. Quan trọng
   nhất: kéo ô tìm kiếm, phân trang cửa hàng và gỡ sản phẩm vi phạm lên P0.
4. **Việc nên khởi động ngay là chọn cổng thanh toán**, vì phải chờ ký hợp đồng với
   bên ngoài. Bảy quyết định cần chủ dự án chốt nằm ở mục 8.

---

## 2. Hiện trạng

| Số đo | Giá trị |
|---|---|
| Module | 20, trong đó 14 có đường HTTP |
| Thao tác API trong đặc tả | 110: 95 đã chạy, 15 hoãn sang giai đoạn sau |
| Migration | 73 |
| Hàm test Go | 1.304 |
| Bài test trình duyệt | 23 |
| Trang web | Cửa hàng 9 · Nhà bán 6 · Quản trị 8 |

Ký hiệu: ✅ dùng được · 🟡 có một phần · ❌ chưa có.

### P0: Commerce Core

| Hạng mục | | Đã có | Còn thiếu |
|---|---|---|---|
| Thanh toán trả trước | 🟡 | Khoản chờ thu, webhook có chữ ký và đối chiếu số tiền | Chưa nối cổng nào; cửa hàng chỉ gửi COD |
| COD | 🟡 | Đặt đơn, ghi thu, tính hoa hồng | Nhà bán tự bấm "đã giao"; chưa đối chiếu với tiền hãng vận chuyển nộp về |
| Hoàn tiền | 🟡 | Hủy đơn và trả hàng đều sinh yêu cầu; tài chính duyệt rồi ký đã chuyển | Không lưu tài khoản nhận của khách, không lưu mã giao dịch chuyển khoản |
| Đối soát nội bộ | ✅ | Sổ kép cân bằng, kiểm tính toàn vẹn, đối chiếu tiền với trạng thái đơn | |
| Mở gian hàng | 🟡 | Duyệt, xác minh ngân hàng, kích hoạt (P3-105) | Trang nộp hồ sơ; từ chối hồ sơ; gỡ đình chỉ |
| Chi trả nhà bán | 🟡 | Tự tạo đợt, xác nhận, ký đã trả | Không lưu mã giao dịch; trang quản trị không xem được số tài khoản sau khi gian hàng đã mở |
| Quản trị danh mục | ❌ | Hàm tạo thương hiệu, danh mục, bảng size có trong mã | Không API, không màn hình; database mới phải nạp bằng SQL |
| Ảnh sản phẩm | ❌ | Nhà bán dán URL | Tải lên, lưu trữ, kiểm loại và cỡ file |
| SKU | 🟡 | Tạo sản phẩm, biến thể, SKU, sửa, gửi duyệt | Ngừng bán sản phẩm; nhập hàng loạt |
| Email | ❌ | Soạn thư, chống gửi trùng, xét đồng ý nhận tin | Bộ gửi thật; hiện chỉ ghi log. Thư xác nhận đơn ghi thiếu phí giao |
| Bảo mật tài khoản | 🟡 | Khóa sau 5 lần sai, xoay phiên, thu hồi phiên khi đổi mật khẩu | Quên mật khẩu; màn hình đổi mật khẩu; 2FA; tạo quản trị viên đầu tiên |
| Đơn hàng | 🟡 | Tách theo nhà bán, hủy đơn, giao, theo dõi | Giao thất bại không có bước xử lý tiếp qua API; chưa nối hãng vận chuyển |
| Đổi trả | 🟡 | Yêu cầu, duyệt, nhận, kiểm định, nhập kho, hoàn tiền | Ảnh hàng lỗi; đổi size (khách phải trả rồi mua lại) |

### P1: Marketplace

| Hạng mục | | Đã có | Còn thiếu |
|---|---|---|---|
| Hoa hồng và đối soát | 🟡 | Hoa hồng theo nhà bán, đợt đối soát, trang tiền của nhà bán | Hoa hồng theo ngành hàng, giữ tiền bảo đảm, xuất bảng kê |
| Kiểm duyệt sản phẩm | 🟡 | Duyệt và từ chối trước khi bán; sửa hàng đang bán phải duyệt lại | Gỡ hàng đang bán; hàng đợi giá bất thường (P3-88) |
| Vi phạm nhà bán | 🟡 | Đình chỉ có lý do và nhật ký; chỉ số hiệu suất | Sổ vi phạm, cảnh cáo theo bậc, khiếu nại lại quyết định |
| Tìm kiếm, lọc, sắp xếp | 🟡 | API tìm theo tên; lọc danh mục, thương hiệu, size, màu, giới tính | Cửa hàng chỉ hiện 24 sản phẩm, không ô tìm kiếm, không sang trang; chưa có sắp xếp, lọc giá, lọc còn hàng, tìm không dấu |
| Phân loại thời trang | 🟡 | Cây danh mục, nhóm màu, bảng size, chất liệu | Thuộc tính theo loại hàng: dáng, dịp mặc, phong cách, mùa |
| Đánh giá | ❌ | Có thiết kế trong module `content` | Toàn bộ |
| Khiếu nại | ❌ | | Toàn bộ; tài liệu mới chỉ nhắc tới, chưa có thiết kế |
| Dashboard | 🟡 | Worker đã tính GMV, số đơn, giá trị đơn trung bình, tỷ lệ chuyển đổi | Không API hay màn hình nào đọc; chưa tính tỷ lệ hoàn |

### P2: Fashion Commerce

| Hạng mục | | Đã có | Còn thiếu |
|---|---|---|---|
| Xu hướng, khám phá | ❌ | Dữ liệu xem, tìm, giỏ, mua, yêu thích đang được ghi | Phép xếp hạng và trang hiển thị |
| Creator, affiliate, social | 🟡 | Quy công đơn, hoa hồng, đảo khi hoàn hàng, chạy theo event | Module `creator`, `content`; link giới thiệu; chi trả |
| Gợi ý | 🟡 | Gợi ý size | Sản phẩm tương tự, phối đồ, cá nhân hóa |
| Tín hiệu và dự báo nhu cầu | 🟡 | Đang **ghi** tín hiệu, gồm tìm không ra, hết hàng, lý do trả | Chưa chỗ nào **đọc**; chưa có dự báo |
| Chuỗi cung ứng | ❌ | Thiết kế ở [future-phases.md](future-phases.md) mục 3 | Toàn bộ |

---

## 3. Những điểm phải biết trước khi mở bán

Xếp theo mức thiệt hại nếu bỏ qua.

| Điểm | Hệ quả |
|---|---|
| Email chỉ ghi log | Khách không nhận xác nhận đơn; địa chỉ email nằm trong log |
| Quên mật khẩu là mất đường vào | Áp dụng cho cả tài khoản tài chính |
| `ADMIN`, `OPS_FINANCE` chỉ có một lớp mật khẩu | Lộ một mật khẩu là lộ quyền chi tiền |
| Một người ký được cả hai bước chi trả | Lựa chọn có chủ ý khi chưa có đội tài chính (P3-89); phải xét lại khi có từ hai người |
| Hoàn tiền không ghi trả vào đâu, theo giao dịch nào | Không chứng minh được khi khách nói chưa nhận |
| Giao thất bại không có bước tiếp theo | Đơn treo, hàng quay về không vào lại tồn kho |
| Cửa hàng chỉ hiện 24 sản phẩm | Từ sản phẩm thứ 25, khách chỉ tới được bằng link trực tiếp hoặc lọc màu |
| Không gỡ được sản phẩm đang bán | Gặp hàng giả phải đình chỉ cả nhà bán |

---

## 4. Năm điều chỉnh so với đề xuất ban đầu

| # | Điều chỉnh | Lý do |
|---|---|---|
| 1 | Kéo **ô tìm kiếm, phân trang** từ P1 lên P0 | API đã có. Thiếu nó thì phần lớn hàng đăng lên khách không thấy |
| 2 | Kéo **gỡ sản phẩm, gỡ đình chỉ, từ chối hồ sơ** từ P1 lên P0 | Là van an toàn khi có người ngoài bán hàng. Sổ vi phạm và khiếu nại vẫn ở P1 |
| 3 | P0 chia hai mốc: **P0a bán COD**, **P0b trả trước** | Hợp đồng cổng thanh toán do bên ngoài quyết định; không để nó chặn cả giai đoạn |
| 4 | Hoa hồng và đối soát ở P1 chỉ còn phần **mở rộng** | Phần cơ bản đã chạy. Phần chứng từ chi trả thuộc P0 |
| 5 | P2 mở theo **điều kiện dữ liệu**, từng hạng mục một | Xu hướng làm được sớm; dự báo mùa vụ cần khoảng 12 tháng dữ liệu thật |

---

## 5. P0: Hoàn thiện Commerce Core

**Mục tiêu:** một nhà bán lạ tự mở gian hàng, một khách lạ mua, nhận, trả hàng và
nhận lại tiền, không ai phải chạy SQL.

### P0a: bán COD an toàn

| Mã | Việc | Xong khi |
|---|---|---|
| CORE-1 | Gửi email thật; sửa tổng tiền trong thư; thêm thư cho hoàn tiền, trả hàng, kích hoạt gian hàng | Thư tới hộp thư thật; tổng tiền khớp đơn; gửi lỗi thì thử lại và có cảnh báo |
| CORE-2 | Quên mật khẩu; màn hình đổi mật khẩu; lệnh tạo quản trị viên đầu tiên | Link dùng một lần, có hạn; đổi xong mọi phiên cũ bị thu hồi |
| CORE-3 | 2FA bằng ứng dụng mã, bắt buộc với `ADMIN` và `OPS_FINANCE`, kèm mã khôi phục | Không có mã thì không vào được trang quản trị, kể cả gọi API trực tiếp |
| CORE-4 | Quản trị thương hiệu, danh mục, bảng size, ủy quyền thương hiệu | Database trống đăng được sản phẩm đầu tiên chỉ bằng trang quản trị |
| CORE-5 | Tải ảnh lên cho sản phẩm và ảnh hàng trả | Chặn sai loại và quá cỡ; ảnh hàng trả chỉ người liên quan xem được |
| CORE-6 | Trang nộp hồ sơ nhà bán; từ chối hồ sơ; gỡ đình chỉ | Đi từ đăng ký tới mở bán chỉ bằng trang web |
| CORE-7 | Gỡ và ngừng bán sản phẩm; nhập SKU hàng loạt | Gỡ xong khách không mua được, kể cả hàng đã nằm trong giỏ |
| CORE-8 | Cửa hàng: ô tìm kiếm, phân trang, lọc danh mục và size | Tới được mọi sản phẩm đang bán bằng thao tác trên trang |
| CORE-9 | Chứng từ tiền ra: tài khoản nhận của khách, mã giao dịch, cho cả hoàn tiền và chi trả; tài chính xem được số tài khoản khi trả đợt | Mỗi khoản đã trả tra ngược được về một giao dịch ngân hàng |
| CORE-10 | Giao thất bại: giao lại, hoặc hàng quay về rồi nhập kho và đóng đơn | Không gói nào treo; tồn kho và sổ cái đúng ở cả hai nhánh |
| CORE-11 | Đối soát COD và phí với hãng vận chuyển | Chênh lệch hiện thành danh sách có người xử lý |

### P0b: thanh toán trả trước

| Mã | Việc | Xong khi |
|---|---|---|
| CORE-12 | Nối một cổng thanh toán | Trả thành công, thất bại, bỏ dở, trả trễ và webhook trùng đều đúng trên môi trường thử của cổng |
| CORE-13 | Hoàn tiền qua cổng; quản trị viên vẫn duyệt | Sổ cái chỉ ghi đã trả khi cổng xác nhận |
| CORE-14 | Đối soát ngày với sao kê của cổng | Lệch một đồng cũng hiện ra |

**Thứ tự:** CORE-1 trước CORE-2 (quên mật khẩu cần email). CORE-9 trước CORE-11 và
CORE-13. Chọn cổng thanh toán song song với P0a.

### Cổng ra P0

- [ ] Đi trọn hai luồng nghiệm thu trên máy chủ thật, không SQL: mở gian hàng → bán →
      đối soát → chi trả; và mua → trả hàng → nhận lại tiền.
- [ ] 30 ngày chạy thật, tổng tiền trong sổ cái khớp ngân hàng.
- [ ] Đã diễn tập khôi phục từ bản sao lưu; cảnh báo tới được người trực.
- [ ] Mục 0 của [sổ tay production](../09-operations/production-runbook.md) không còn
      dòng nào chặn việc bán hàng.

---

## 6. P1: Vận hành Marketplace

**Mục tiêu:** đội vận hành quản được nhiều nhà bán mà không phải thêm người theo tỷ lệ.

| Mã | Việc | Xong khi |
|---|---|---|
| MKT-1 | Dashboard GMV, đơn, chuyển đổi, tỷ lệ hoàn; theo toàn sàn và từng nhà bán | Số trên màn hình khớp phép đếm trực tiếp từ đơn và sổ cái |
| MKT-2 | Bảng đọc phục vụ tìm kiếm: lọc giá, còn hàng, sắp xếp, tìm không dấu | Lọc và sang trang không sót, không trùng; có phép đối chiếu khi bảng lệch |
| MKT-3 | Thuộc tính thời trang theo loại hàng | Nhà bán nhập từ danh sách có sẵn; khách lọc được theo đúng thuộc tính đó |
| MKT-4 | Đánh giá, chỉ từ người đã nhận hàng, có kiểm duyệt | Một dòng hàng một đánh giá; điểm hiện ở sản phẩm và hiệu suất nhà bán |
| MKT-5 | Khiếu nại: khách, nhà bán, sàn phân xử | Có hạn xử lý, bằng chứng, kết luận; khoản tiền liên quan bị giữ tới khi xong |
| MKT-6 | Sổ vi phạm và chế tài theo bậc; hàng đợi giá bất thường | Mỗi chế tài gắn với vi phạm cụ thể; nhà bán xem và phản hồi được |
| MKT-7 | Hoa hồng theo ngành hàng, giữ tiền bảo đảm, xuất bảng kê | Đơn cũ giữ nguyên tỷ lệ lúc đặt |
| MKT-8 | Màn hình tạo mã giảm giá, mã do nhà bán chịu | Bên chịu chi phí ghi đúng vào sổ cái |

**Thứ tự:** MKT-1 trước tiên, vì chỉ số đã được tính sẵn và mọi quyết định sau cần số.
MKT-3 đi cùng MKT-2 để không dựng bảng đọc hai lần. MKT-5 cần CORE-5 và CORE-9.

**Cổng ra P1:** tranh chấp có người chịu trách nhiệm và thời hạn; dashboard được dùng
trong họp vận hành hằng tuần; tìm kiếm đạt ngưỡng thời gian đã chốt ở mục 8.

---

## 7. P2: Lợi thế Fashion Commerce

**Mục tiêu:** khách tìm thấy đồ hợp mình, và nền tảng biết nên bán gì tiếp.

| Mã | Việc | Điều kiện mở |
|---|---|---|
| FSH-1 | Sản phẩm xu hướng, trang khám phá, sản phẩm tương tự (bằng quy tắc) | MKT-2 xong; đủ lượt mua và xem để xếp hạng không do vài đơn quyết định |
| FSH-2 | Báo cáo tín hiệu nhu cầu: tìm không ra, hết hàng, size bị trả | Không cần chờ; dữ liệu đang được ghi |
| FSH-3 | Hồ sơ creator, nội dung gắn sản phẩm, link giới thiệu | P0 và P1 đã qua cổng; có creator thật muốn tham gia |
| FSH-4 | Chi trả creator, chống gian lận | FSH-3 và điều kiện bảo mật bên dưới |
| FSH-5 | Phối đồ, cá nhân hóa | FSH-3 cho dữ liệu phối đồ; có phép đo trước và sau |
| FSH-6 | Dự báo nhu cầu, đề xuất nhập hàng theo size | Khoảng 12 tháng dữ liệu bán thật |
| FSH-7 | Nhà cung cấp, đơn sản xuất, kiểm định | Có hoạt động tự sản xuất thật |

**Điều kiện bảo mật cho FSH-4.** Hiện `POST /cart/items` nhận `creator_id` do trình
duyệt gửi và chỉ kiểm định dạng mã. Chưa trả tiền creator thì vô hại; trả tiền rồi thì
ai cũng tự gán đơn cho mình được. Mã creator phải suy ra từ lượt bấm link do máy chủ
ghi, trước khi chi đồng đầu tiên.

**Không làm trong P2:** live commerce, học máy, microservices. Dự báo bắt đầu bằng quy
tắc và trung bình có trọng số.

**Cổng ra P2:** mỗi tính năng gợi ý phải cho thấy tác động lên chuyển đổi hoặc tỷ lệ
hoàn so với không có nó; không đo được thì gỡ.

---

## 8. Quyết định cần chủ dự án chốt

| # | Quyết định | Đề xuất | Chặn việc |
|---|---|---|---|
| 1 | Cổng thanh toán nào | Chọn một cổng; gỡ quyết định hoãn ngày 11/09 trong backlog | CORE-12 → 14 |
| 2 | Hãng vận chuyển nào, có thu hộ COD không | Một hãng cho P0 | CORE-10, CORE-11 |
| 3 | Dịch vụ email và nơi lưu ảnh | Dịch vụ thuê ngoài, có môi trường thử | CORE-1, CORE-5 |
| 4 | Tách người duyệt và người ký chi | Bật khi có từ hai người làm tài chính | CORE-9 |
| 5 | Đánh giá đặt ở đâu | Dựng module `content`, trước mắt chỉ phần đánh giá, đúng thiết kế sẵn có | MKT-4 |
| 6 | Ngưỡng dịch vụ: thời gian tìm kiếm, hạn xử lý khiếu nại, độ trễ của bộ lọc giá | Chốt bằng số khi có tải thật | MKT-2, MKT-5 |
| 7 | Mở khóa module mới | Bỏ khóa `content` khi qua cổng P0, `creator` khi qua cổng P1 | MKT-4, FSH-3 |

Khiếu nại (MKT-5) và bảng đọc tìm kiếm (MKT-2) chưa có thiết kế được duyệt, nên phải
viết ADR trước khi viết mã.

---

## 9. Cách dùng tài liệu này

- Bắt đầu một mã việc thì mở mục tương ứng trong [backlog.md](backlog.md), ghi phạm vi
  và bằng chứng ở đó. Ở đây chỉ đổi ký hiệu ở mục 2.
- "Xong" theo định nghĩa ở [backlog.md](backlog.md) mục 1.
- Chưa qua cổng ra thì không mở giai đoạn sau. Ngoại lệ duy nhất là FSH-2.
- Thiết kế chi tiết của creator và chuỗi cung ứng vẫn ở
  [future-phases.md](future-phases.md). Hai tài liệu lệch nhau về **thứ tự** thì theo
  tài liệu này.
