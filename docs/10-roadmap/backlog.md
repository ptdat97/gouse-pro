# Implementation Backlog

**Đây là backlog DUY NHẤT của dự án.** Mọi việc còn phải làm đều nằm ở đây.

**Cập nhật:** 15/08/2026 · **Giai đoạn:** Implementation Completion

| Tài liệu | Vai trò |
|---|---|
| **backlog.md** (file này) | Việc CÒN PHẢI LÀM — nguồn sự thật duy nhất |
| [todo.md](todo.md) | Việc ĐÃ LÀM + bằng chứng kiểm chứng (hồi cứu) |
| [admin-ui-plan.md](admin-ui-plan.md) | Ghi chép quyết định thiết kế lát cắt admin/frontend |

Đừng thêm backlog thứ hai. Việc mới ghi vào đây.

> **Thứ tự làm việc từ 23/12/2026:** [product-plan.md](product-plan.md) chia việc còn
> lại thành ba giai đoạn sản phẩm (mã `CORE-n`, `MKT-n`, `FSH-n`) kèm điều kiện sang
> giai đoạn sau. Bắt đầu mã nào thì mở mục của nó ở đây. Các nhãn P0–P3 bên dưới là
> đánh số cũ, không phải ba giai đoạn ấy.

---

## 0. Tình hình hiện tại — con số thật

Đếm từ code ngày **17/09/2026**, không phải ước lượng. Số đo mới hơn (23/12/2026) ở
[product-plan.md](product-plan.md) mục 2.

```text
Module                           19      (17 MVP + recommendation + returns)
Module có tầng HTTP              14/19   (thiếu: notification · pricing ·
                                         promotion · recommendation ·
                                         supplychain — cả năm phục vụ module
                                         khác qua Go, không cần đường HTTP
                                         riêng. Đó là thiết kế.)
Thao tác trong OpenAPI           100
Thao tác đã có route             85      (85%)
Thao tác chưa cài                15      (tất cả Phase 2/3, khai từng dòng
                                         kèm lý do trong `cmd/apicheck`)

Tuyến đã đăng ký                 89      (85 khớp đặc tả + 4 endpoint vận
                                         hành cố ý nằm ngoài hợp đồng:
                                         /health/live · /health/ready ·
                                         /metrics · /version)

Migration                        56
Test Go                          1.145
Test trình duyệt (Playwright)    12
Test đơn vị TypeScript           64
```

**Tầng HTTP KHÔNG còn là chỗ nghẽn.** Đó là tình hình của tháng 8 đầu; giờ
mọi module thương mại đều có đường ra ngoài, ba giao diện đều gọi được, và
bảy luồng nghiệm thu MVP đều chạy.

**Con số "thao tác chưa cài" nay do MÁY giữ.** Bản trước ghi "24 thao tác
chưa cài, 20 thuộc Phase 2/3" — đúng vào ngày viết, và không có gì giữ cho
nó đúng: một thao tác mới thêm vào đặc tả mà quên cài sẽ lẫn vào con số ấy
và không ai thấy. Từ P3-56, mỗi thao tác hoãn phải có một dòng lý do trong
`cmd/apicheck`, và CI đỏ khi danh sách lệch khỏi thực tế theo cả hai
hướng.

### Đổi phase: từ "dựng commerce core" sang PRODUCTION HARDENING

Commerce core đã dựng xong và có test. Việc còn lại **không phải thêm tính
năng** mà là chứng minh những gì đã có chịu được điều kiện thật: đồng thời,
lỗi, thử lại, và kẻ tấn công.

Ưu tiên trong phase này, theo đúng thứ tự:

```text
Correctness > Consistency > Security > Reliability > Performance > Feature velocity
```

Danh sách việc ở **mục 2 (P0 — Production Hardening)**. Đánh số P1/P2/P3
của các mục sau là LỊCH SỬ, giữ nguyên vì mã P3-18, P3-19… được chú thích
trong code tham chiếu tới; đừng đánh số lại.

**Không mở rộng miền trong phase này.** Danh sách cấm ở mục 6.

---

## 1. Định nghĩa "xong"

Một tính năng CHỈ được đánh dấu xong khi có đủ:

```text
Domain
  ↓
Application
  ↓
Infrastructure
  ↓
API (HTTP handler)
  ↓
OpenAPI (đặc tả khớp cài đặt)
  ↓
Integration test
  ↓
Architecture check (archcheck xanh)
```

Có frontend thì thêm:

```text
API  →  Next.js UI  →  E2E flow
```

**Viết xong domain + application KHÔNG phải là xong.** Đó là lý do 17/17
module "có logic" nhưng chỉ 48% API dùng được.

---

## 2. P0 — Production Hardening `[PHASE HIỆN TẠI]`

Việc mà không có nó thì không được đưa lên production.

**Điều kiện kết thúc phase** — chỉ chuyển phase khi chuỗi dưới đây chạy E2E
ổn định trên PostgreSQL thật, với **cả sáu kịch bản**:

```text
Product → SKU → Offer → Seller/Own Brand → Inventory → Cart → Checkout
        → Order → Payment → Fulfillment → Shipment → Event/Outbox
        → Demand Signal

kịch bản:  own brand · 1 seller · nhiều seller · đơn trộn
           · thực hiện từng phần · lỗi + thử lại · thanh toán đồng thời
```

và mọi bất biến về **ownership, authorization, inventory, transaction,
idempotency** đều có test hồi quy tự động.

---

### PH-34 — Hủy đơn ghi đè tiến độ giao hàng `[XONG 27/08]`

Tìm ra khi quét CÓ HỆ THỐNG hình dạng `FindByID` + `Update` trên đường
ghi — cùng hình dạng đã gây PH-31 và PH-32.

Bảng `order` không có cột `version`, mà HAI tiến trình cùng sửa nó:

```text
khách bấm Hủy       → API     → CancelOrder
nhà bán bàn giao    → worker  → ApplyFulfillmentProgress
```

Đọc-sửa-ghi ở hai giao dịch rời. Ai ghi sau thắng.

Tái hiện xác định (`internal/app/api_order_race_test.go`), dùng cổng tiêm
đồng hồ của module order: dừng lượt hủy đúng giữa lúc đọc và lúc ghi, cho
lượt bàn giao chạy trọn, rồi thả. Đơn **đã SHIPPED bị ghi thành
CANCELLED**, và lệnh hủy báo THÀNH CÔNG. Hàng đã rời kho mà hệ thống tin
là đã hủy — tiền hoàn cho một lô hàng khách vẫn nhận được.

Sửa: `order.version` + ràng buộc phiên bản ở `Update` (migration 000030),
`ErrVersionConflict` → HTTP 409. Khóa LẠC QUAN vì xung đột hiếm, đúng quy
tắc 2 của [ADR-0013](../adr/0013-write-transaction-boundary.md).

**Kéo theo — một bẫy đã sập HAI lần:** `withLines` dựng lại Order từ đầu
sau khi nạp dòng hàng, và danh sách trường phải chép tay. Quên `Version`
làm mọi lần chuyển trạng thái TIẾP THEO thất bại; quên `SourceCheckoutID`
làm bất biến "một phiên một đơn" mất chỗ dựa. Trình biên dịch không nhắc,
vì thiếu trường chỉ là giá trị rỗng hợp lệ.

Đã thêm `internal/modules/order/read_write_cycle_test.go` so từng trường bằng
phản chiếu, nên danh sách tự dài ra khi domain thêm trường. Ghi rõ giới
hạn của nó ngay trong bài: phép so bằng phản chiếu KHÔNG bắt được trường
có giá trị rỗng — `Version` của đơn mới bằng 0 — nên có thêm một khẳng
định riêng sau một lần cập nhật.

---

### PH-39 — Lọc danh mục theo giá và còn hàng `[CHẶN: cần read model]`

Đặc tả `listProducts` khai sáu bộ lọc. Bốn cái đã cài (27/08): `size`,
`color` (nhóm màu), `gender_target`, `product_type` — tất cả đều là dữ
liệu của module `product`, nên lọc được bằng một truy vấn.

> **Đính chính 24/09/2026:** "đã cài" chỉ đúng với kho PostgreSQL. Kho
> in-memory — thứ mặc định khi `APP_ENV=development` — bỏ qua hẳn `size`
> và `color` suốt một tháng, nên ở máy lập trình viên hai bộ lọc ấy trả về
> toàn bộ danh mục. Sửa và gác ở P3-72.

Hai cái còn lại KHÔNG cài được như vậy:

```text
price_min / price_max   giá nằm ở module marketplace (offer)
in_stock                tồn kho nằm ở module inventory
```

Lọc theo chúng cần JOIN xuyên module — thứ kiến trúc cấm, và cấm có lý do:
module nào sở hữu bảng nào là ranh giới giữ cho chúng thay đổi độc lập.

**Vì sao không lách bằng cách lọc ở tầng ứng dụng**

Trang lấy 50 sản phẩm rồi tự loại những cái hết hàng sẽ trả về ít hơn 50,
và trang 2 bỏ sót. Phân trang chỉ đúng khi việc lọc nằm TRONG truy vấn.

**Hướng đề xuất: read model cho danh mục.**

Một bảng chiếu `product_search` do event cập nhật, mang sẵn giá thấp nhất
và cờ còn hàng:

```text
offer.price_changed        → cập nhật min_price
inventory.stock_changed    → cập nhật in_stock
product.published/archived → thêm/xóa dòng
```

Đây là thay đổi kiến trúc thật (thêm một nguồn dữ liệu phải giữ đồng bộ),
nên dừng ở mức đề xuất theo đúng quy tắc. Cần quyết trước: chấp nhận độ
trễ bao lâu giữa lúc giá đổi và lúc bộ lọc thấy, và ai đối chiếu khi bảng
chiếu lệch.

---

### PH-38 — Số dư nhà bán: Đang chờ → Rút được `[XONG 27/08]`

Nhà bán kiếm được tiền nhưng không có cách nào NHÌN THẤY, và không có ranh
giới nào giữa "tiền đã ghi nhận" với "tiền rút được".

Chi trả từ khoản còn trong hạn đổi trả là cách mất tiền chắc chắn nhất:
khách trả hàng sau khi nhà bán đã rút thì đòi bằng gì.

**Hai tài khoản thay vì một cột trạng thái**

```text
SELLER_PAYABLE    đơn đã giao, CÒN trong hạn đổi trả
SELLER_AVAILABLE  hết hạn đổi trả, sẵn sàng chi trả
```

Số dư là KẾT QUẢ TÍNH từ sổ cái ([ADR-0008](../adr/0008-financial-ledger.md)
quyết định 3), nên "chuyển trạng thái tiền" phải là một BÚT TOÁN — tổng nợ
phải trả không đổi, tiền chỉ đổi chỗ, và mọi lần đổi chỗ đều để lại dấu vết.

Sự kiện `fulfillment_order.completed` (mới) mang sẵn số tiền phải trả, nên
payment không phải gọi ngược fulfillment.

`GET /api/v1/seller/balance` trả năm trường theo đặc tả, nhưng chỉ
`pending` và `available` có thật. Ba trường còn lại — `processing`,
`on_hold`, `reserve_held` — trả 0, và 0 là con số ĐÚNG: chưa có luồng chi
trả, chưa có cơ chế giữ tiền khi tranh chấp, chưa có chính sách reserve.

**Còn lại của đường tiền:**

| Việc | Ghi chú |
|---|---|
| ~~Bảng `settlement` + job tổng hợp theo kỳ~~ | **XONG 27/08** — job chạy mỗi giờ, mỗi bút toán chỉ vào được một đợt |
| ~~`GET /api/v1/seller/settlements/{id}`~~ | **XONG 27/08** — kèm danh sách đợt |
| ~~Số dư âm~~ | **XONG 27/08** — phần âm của tài khoản đang chờ bị trừ khỏi số thực chi; đợt không có số dương thì không xác nhận được |
| **`POST /api/v1/admin/payouts`** | Thao tác NGUY HIỂM NHẤT: chuyển tiền thật ra ngoài. Cần 2FA và tích hợp ngân hàng — CHƯA có cái nào |
| Chặn chuyển sang rút được khi đang có yêu cầu trả hàng | Hiện xử lý bằng cách trừ phần âm ở đối soát, đúng nhưng gián tiếp. Chặn từ đầu thì sạch hơn — cần fulfillment hỏi returns |

---

### PH-37 — Trả hàng `[XONG phần lõi 27/08]`

Module `returns` (thư mục `returns` vì `return` là từ khóa Go). Xin trả →
nhà bán duyệt/từ chối → nhận hàng → hoàn tiền, tất cả qua HTTP.

**Phát hiện quan trọng khi làm:** nguy cơ HOÀN THỪA đã sẵn sàng nổ.

```text
POST /checkout/{id}/coupon   route có, module promotion CHƯA nối
                             → trả "chưa sẵn sàng"        (ĐÃ NỐI 27/08)
promotion.AllocateDiscount   tồn tại, KHÔNG ai gọi        (ĐÃ SỬA 27/08)
```

**Trạng thái 27/08:** cả hai đã xong, và xong ĐÚNG THỨ TỰ — phân bổ trước,
nối promotion sau. Nối trước thì mọi đơn có mã giảm giá tạo ra trong
khoảng giữa sẽ không trả hàng tự động được.

**Đính chính:** mô tả đầu tiên của mục này nói nguy cơ "đã sẵn sàng nổ".
Không đúng — module `promotion` chưa được nối vào ứng dụng, nên hôm nay
không tạo được đơn có giảm giá qua HTTP. Nguy cơ là TIỀM ẨN, và nó sẽ
thành thật đúng vào lúc ai đó nối promotion vào. Việc phân bổ đã làm xong
trước thời điểm đó.

Comment của chính `AllocateDiscount` cảnh báo: *"Không lưu lại thì nền
tảng hoàn nhiều hơn đã thu."* Nên một đơn có mã giảm giá sẽ có
`discount_amount > 0` mà mọi dòng đều không mang khoản điều chỉnh — hoàn
theo giá dòng là hoàn thừa đúng bằng phần giảm.

`ComputeRefund` vì thế TỪ CHỐI khi thấy giảm giá cấp đơn chưa phân bổ, và
trả 409 kèm thông điệp nói thẳng để người vận hành xử lý tay.

**Việc còn lại của luồng trả hàng:**

| Việc | Ghi chú |
|---|---|
| ~~Nối `AllocateDiscount` vào checkout~~ | **XONG 27/08** — phân bổ ở `CompleteCheckout`, đóng băng thành khoản điều chỉnh của dòng hàng |
| ~~Nối module `promotion` vào `internal/app`~~ | **XONG 27/08** — mã giảm giá chạy được từ đầu tới cuối, kể cả trả hàng |
| ~~Kiểm định chất lượng → Available~~ | **XONG 27/08** — `POST /seller/returns/{id}/inspect`, đạt vào Available, loại vào Damaged |
| **Đối chiếu dòng "đã kiểm" với tồn kho** | Kiểm định lưu trạng thái TRƯỚC rồi mới ghi tồn kho. Lượt ghi tồn kho hỏng để lại dòng đã kiểm mà hàng còn kẹt ở Returned — không có gì tự phát hiện. Cần một truy vấn đối chiếu định kỳ |
| Giải phóng lượt dùng mã giảm giá | `promotion.ReleaseUsage` đã có, chưa nối |
| Thu hồi điểm thưởng | Chưa có module loyalty |
| Đảo hoa hồng creator | Chưa có module creator |
| Phí vận chuyển chiều về | `LyDo.IsSellerFault()` đã phân loại được ai chịu; chưa dùng |

---

### PH-36 — Webhook thanh toán `[XONG 06/09]`

Webhook **vận chuyển** đã cài xong (27/08). Webhook **thanh toán** thì
không, và lý do đáng ghi lại.

`api/paths/webhooks.yaml` quy định ba lớp bảo vệ cho webhook thanh toán:

```text
1. Xác minh chữ ký HMAC          → cài được, đã có httpserver.VerifyHMAC
2. Idempotency theo event_id     → cài được, đã có bảng webhook_event
3. ĐỐI CHIẾU SỐ TIỀN với         → KHÔNG cài được
   payment_intent trong hệ thống
```

Không có bảng `payment_intent`, và không có `PaymentIntent` nào trong mã
nguồn — đã kiểm cả schema lẫn code. Module `payment` là một SỔ CÁI, không
phải phần tích hợp cổng thanh toán.

**Vì sao không cài hai lớp trước rồi bổ sung lớp ba sau:** như thế là dựng
đúng nửa nguy hiểm. Một endpoint nhận "payment.succeeded" mà không đối
chiếu số tiền sẽ ghi nhận doanh thu theo con số bên ngoài gửi vào. Chữ ký
đúng chỉ chứng minh thông điệp đến từ nhà cung cấp, không chứng minh nội
dung khớp với thứ khách đã trả — lỗi tích hợp phía họ, hoặc một khóa bị
lộ, đều thành tiền ghi sai.

**Cần trước:** mô hình `payment_intent` — tạo khi khách chọn phương thức
trả trước, giữ số tiền đã đóng băng, và là thứ webhook đối chiếu vào. Đó
là việc lớn hơn bản thân webhook.

---

**ĐÃ LÀM 06/09 — quyết định ở [ADR-0017](../adr/0017-payment-intent.md).**

`payment_intent` giữ số tiền hệ thống CHỜ THU, tạo đồng bộ ngay sau
`PlaceOrder` cho đơn TRẢ TRƯỚC. Đồng bộ chứ không qua event: webhook có
thể tới trước khi worker vét outbox, và khi ấy nó không tìm thấy gì để đối
chiếu — tiền về mà hệ thống trả 404.

**COD KHÔNG có intent**, có chủ ý. Không có cuộc trao đổi nào với cổng
thanh toán nên không có gì để đối chiếu, và hàng nghìn intent không bao
giờ được thu sẽ làm mọi cảnh báo dựa trên tồn đọng thành vô dụng. Quy tắc
này chỉ viết được nhờ P3-9 (06/09) — trước đó hệ thống không biết đơn nào
là COD.

**`Order.MarkPaid` hết là mã chết.** Nó tồn tại đủ ba tầng từ lâu mà không
ai gọi; webhook chính là bên gọi nó được viết cho.

**Kiểm chứng bằng cách phá, hai lần, hai tầng:**

- Tầng application nuốt lỗi lệch số tiền → bài API đỏ đúng chỗ nguy hiểm
  nhất: `HTTP 200` và đơn thành `PAID` từ một webhook báo SAI số tiền.
- Bỏ hẳn việc tạo intent (tức "cài hai lớp trước, bổ sung lớp ba sau" —
  đúng thứ mục này cảnh báo) → mọi webhook trả 404. Đáng chú ý: hỏng theo
  hướng ĐÓNG, không bao giờ tin con số bên ngoài.

**Kiểm trên hệ thống THẬT** (API + PostgreSQL có dữ liệu), đơn 420.000đ
trả bằng CARD:

```text
chữ ký SAI              → 401 · đơn PENDING_PAYMENT
chữ ký ĐÚNG, tiền SAI   → 422 · đơn PENDING_PAYMENT  ← lớp 3 chặn được
chữ ký ĐÚNG, tiền ĐÚNG  → 200 · đơn PAID
gửi TRÙNG               → 200 · already_processed: true
```

Log máy chủ ghi ERROR kèm số tiền BÊN NGOÀI BÁO, và cố ý KHÔNG nêu số
tiền hệ thống chờ thu ở phản hồi — nói ra là đưa cho kẻ dò đúng con số cần
gửi lần sau. Ràng buộc database cũng đã kiểm trên bản thật: `CAPTURED` mà
bỏ mốc thu tiền bị từ chối, và hai intent cho một đơn bị từ chối.

**Đối soát định kỳ (yêu cầu 5) — nửa làm được, làm 06/09.**

Bản đầy đủ là đi HỎI nhà cung cấp danh sách giao dịch rồi so với sổ của
mình; việc đó cần adapter PSP thật, thứ chưa có.

Cái làm được ngay là đối soát hai nguồn NỘI BỘ, và nó nhắm đúng một lỗ
hổng ĐÃ BIẾT chứ không phải giả định: handler webhook, khi thu tiền xong
mà `MarkOrderPaid` hỏng, cố ý KHÔNG quay ngược intent — tiền về là sự thật
đã xảy ra — nên nó ghi log rồi đi tiếp và để lại đúng trạng thái đó. Trước
job này, thứ duy nhất bắt được là người đọc log.

Job `đối soát tiền đã thu với trạng thái đơn` chạy 5 phút một lượt, soi
cửa sổ 1 giờ. Cửa sổ có giới hạn CÓ CHỦ Ý: quét lại toàn bộ lịch sử mỗi
lượt sẽ nặng dần theo tuổi hệ thống cho tới lúc tự thành sự cố.

**Hai chỉ số, hai mức độ khác nhau — và sự phân biệt đó là phần thiết kế
đáng kể nhất ở đây:**

```text
gouse_payment_reconcile_mismatch      ERROR   không có ca hợp lệ nào
gouse_payment_intent_pending_stale    theo dõi, KHÔNG cảnh báo
```

"Đã thu tiền mà đơn vẫn chờ thanh toán" không có ca hợp lệ nào, nên nó
không bao giờ kêu oan. "Intent chờ thu quá hạn" thì ngược lại: phần lớn là
khách bỏ giữa chừng, bình thường và nhiều. Cảnh báo ở đó sẽ luôn kêu, và
một cảnh báo luôn kêu thì không ai đọc — khi đó nó còn tệ hơn không có.
Giá trị của nó là XU HƯỚNG: tăng vọt nghĩa là webhook thôi tới.

**CHỈ cảnh báo, KHÔNG tự sửa.** Tự gọi `MarkOrderPaid` ở đây nghe hấp dẫn
và sai: job nền tự sửa dữ liệu tiền bạc là thứ chạy lúc 3 giờ sáng không
ai nhìn, và nếu giả định của nó sai thì nó sửa hàng loạt theo hướng sai,
im lặng.

**Kiểm trên hệ thống THẬT:** dựng đúng ca bất nhất trên database phát
triển (đưa một đơn đã PAID về PENDING_PAYMENT, giữ intent CAPTURED) →
worker thật ghi ERROR kèm mã intent, mã đơn, số tiền, thời điểm thu và
hành động cần làm; `gouse_payment_reconcile_mismatch` lên 1. Sửa dữ liệu
lại → lượt chạy sau về 0, không còn dòng ERROR nào.

**Vẫn còn nợ:** đối chiếu với PSP (cần adapter), và webhook VẬN CHUYỂN
chưa có gì tương đương.

**Sửa kèm ba chỗ lệch trong đặc tả webhook:** ví dụ dùng
`metadata.checkout_id` trong khi máy chủ đọc `order_id`; ví dụ lỗi 422
khai mã `VALIDATION_FAILED`, mã ánh xạ sang 400 chứ không phải 422; và
thiếu hẳn phản hồi 404 cho đơn không chờ thu tiền.

**CÒN NỢ, ghi rõ chứ không giấu:**

- **Doanh thu vẫn ghi sổ lúc `checkout.completed`, TRƯỚC khi tiền về.** Một
  đơn trả trước bị bỏ dở vẫn để lại bút toán doanh thu cho khoản tiền chưa
  bao giờ tới. Sửa đúng phải chuyển ghi nhận sang lúc thu tiền, mà điều đó
  động tới cả COD (tiền về lúc giao hàng) — việc lớn hơn hẳn và là quyết
  định của chủ dự án.
- **Job đối soát: NỬA nội bộ đã làm 06/09, nửa hỏi PSP thì chưa.** Xem
  ghi chú "Đối soát định kỳ" ngay dưới.
- **Chưa có adapter PSP thật**, nên `provider_intent_id` để trống và
  webhook tra intent bằng mã đơn. Cột đã có sẵn nên ngày nối PSP là thay
  đổi cộng thêm.

---

### PH-33 — Đường tiền chưa nối `[XONG 27/08]`

**Không một bút toán nào tồn tại.** 76 đơn hàng, 20 đã bàn giao cho vận
chuyển, `ledger_entry` có **0 dòng**.

`docs/07-workflows/customer-purchase.md` vẽ rõ: sau `order.placed`, event
bus gọi payment "ghi bút toán doanh thu, hoa hồng". Module payment đã dựng
xong — `RecordOrderRevenue`, `RecordRefund`, `RecordPayout`, sổ kép, kiểm
cân đối lúc khởi động — và đã được nối vào `internal/app`.

Nhưng nó **không nghe event nào**: thư mục payment không có `handlers.go`.
Các module đăng ký nghe `checkout.completed` là analytics, inventory,
notification, order, supplychain. Payment không có mặt.

Đếm bên gọi NGOÀI module, bằng grep trên toàn repo:

```text
RecordOrderRevenue   0
RecordRefund         0
RecordPayout         0
MarkOrderPaid        0      ← đơn không bao giờ rời PENDING_PAYMENT
MarkDelivered        0      ← fulfillment dừng vĩnh viễn ở HANDED_OVER
```

Đây KHÔNG phải lỗi logic — từng mảnh đều đúng và có test. Đây là một sợi
dây chưa nối, nằm đúng chỗ quan trọng nhất.

**Việc cần làm, theo thứ tự:**

1. `handlers.go` cho payment, nghe `checkout.completed`, ghi bút toán
   trong CÙNG giao dịch dispatcher đã mở — đúng khuôn `CommitInEventTx`
   của inventory.
2. Route cho `MarkDelivered`; với COD thì doanh thu ghi nhận lúc giao
   thành công, nên hai việc này là một chuỗi.
3. Sau đó mới tới quyết toán: bảng `settlement` chưa tồn tại.

**Kéo theo:** khẳng định "tối đa 1 bút toán sổ cái" trong
`internal/app/api_idempotency_test.go` hiện luôn đúng với 0 và CHƯA BAO
GIỜ có tác dụng. Nó chỉ thành kiểm tra thật sau khi mục 1 xong — lúc đó
phải kiểm chứng lại bằng cách phá.

---

### PH-35 — Nhà bán chưa tự đăng ký được `[XONG 27/08]`

`applyAsSeller` có trong đặc tả và `Module.ApplyAsSeller` chạy được, nhưng
KHÔNG có route. Cách duy nhất tạo nhà bán hiện nay là công cụ dòng lệnh
`cmd/taonhaban`.

**Chặn ở đâu:** đặc tả bắt buộc `bank_account` (bank_code, account_number,
account_holder) trong thân request. Domain hiện chỉ có cờ
`bankAccountVerified`; KHÔNG có chỗ nào lưu số tài khoản — đã kiểm cả
schema `seller` lẫn toàn bộ bảng.

Không thể trả tiền cho nhà bán mà không biết tài khoản, nên đây là mảnh
còn thiếu thật, không phải chi tiết bỏ qua được. Nhưng số tài khoản ngân
hàng là dữ liệu tài chính nhạy cảm, và `internal/platform/privacy` hiện
chỉ có băm địa chỉ IP — chưa có mã hóa trường.

**Đã giải quyết** — xem [ADR-0014](../adr/0014-sensitive-field-encryption.md):
AES-256-GCM, khóa từ `ENCRYPTION_KEY`, số đầy đủ KHÔNG nằm trong entity,
bốn số cuối lưu riêng ở dạng rõ để hiển thị.

Kèm theo, ràng buộc `seller_verified_needs_account` khiến
`bank_account_verified` từ nay có nghĩa: nó nói về một tài khoản cụ thể.
Trước đó dữ liệu thật có một nhà bán ACTIVE mang cờ đã-xác-minh mà không
tài khoản nào — họ bán được hàng nhưng không nhận được tiền.

**Còn phải làm:** xoay khóa, KMS, và ghi audit khi đọc số tài khoản. Ba
việc này liệt kê trong ADR mục "CHƯA làm"; việc thứ ba PHẢI xong trước khi
đường chi trả chạy.

---

### PH-32 — Phiên thanh toán hết hạn TRONG LÚC đang hoàn tất `[XONG 27/08]`

**Trạng thái:** đã xác định, CHƯA sửa. Ghi nhận theo quy tắc "phát hiện
ngoài phạm vi thì ghi lại, không tự ý triển khai".

**Cùng lớp lỗi với PH-31**, tìm ra khi quét những chỗ có chung hình dạng
sau khi PH-31 được giải thích xong.

Hình dạng: đọc thực thể A → kiểm bất biến TRONG BỘ NHỚ → đọc thực thể B →
ghi cả hai. PostgreSQL chạy READ COMMITTED, nên mỗi câu lệnh lấy một ảnh
chụp mới và hai lần đọc có thể thấy hai thời điểm khác nhau. Kiểm tra ở
tầng ứng dụng không thay được ràng buộc ở tầng dữ liệu.

`CompleteCheckout` mang đúng hình dạng đó:

```text
đọc checkout          → chưa hết hạn, chưa kết thúc
   ExpireStale chen vào: đánh dấu EXPIRED + nhả toàn bộ reservation
kiểm IsExpired() trên bản TRONG BỘ NHỚ   → vẫn "chưa hết hạn" → đi tiếp
tạo đơn hàng
```

Kết quả: đơn hàng tồn tại cho số hàng vừa được trả lại kho. Bên xử lý
`checkout.completed` sau đó chốt hàng thất bại, thử lại, rồi rơi vào hàng
đợi chết — trong khi khách đã nhận xác nhận đặt hàng.

Bảng `checkout` KHÔNG có cột `version`, và `CheckoutStore.Save` là upsert
không điều kiện — đúng tình trạng của `reservation` trước migration
000028.

**Hướng sửa đề xuất** (theo [ADR-0013](../adr/0013-write-transaction-boundary.md)
mục 2): thêm `checkout.version` và ràng buộc phiên bản vào `Save`. Xung
đột ở đây HIẾM (chỉ khi job dọn hạn chen đúng vào lúc khách bấm nút), nên
khóa lạc quan đúng hơn khóa bi quan.

**Chưa làm vì:** cần một bài tái hiện xác định trước, theo đúng cách
`internal/modules/inventory/double_release_test.go` đã làm — chặn đúng khe
giữa hai lần đọc bằng đồng hồ tiêm vào, thay vì bắn nhiều lượt song song
và trông chờ may rủi. Module checkout chưa có cổng tiêm đồng hồ tương
đương; cần kiểm xem có sẵn không trước khi thêm.

### 2.1 PH — Commerce Core Hardening

| # | Việc | Trạng thái |
|---|---|---|
| PH-1 | **Mở rộng E2E PostgreSQL** — ma trận ở mục 2.5 | ✅ 12/12 kịch bản, 14 test |
| PH-2 | **Bất biến ownership**: Offer → Seller → Inventory Owner → Reservation → Fulfillment | ✅ xong 06/09 — phủ nốt HỦY TỪNG PHẦN với một kho hai chủ; xem ghi chú dưới bảng |
| PH-3 | Test tích hợp API qua HTTP thật | ✅ 6 test, xem 2.4b |
| PH-4 | **E2E giao diện** — ma trận ở mục 2.6 | ✅ 7/7 luồng · 21 test |

**PH-2 — phần `partial` còn thiếu, và một bài test tự nói dối `[06/09]`.**

`TestHuyMotPhanDonVanConHieuLuc` kiểm TRẠNG THÁI ĐƠN sau khi hủy một phần,
nhưng không nhìn tới tồn kho lần nào — nên một cài đặt trả hàng về SAI CHỦ
vẫn xanh. Đó là phần `partial` mà dòng cũ của PH-2 ghi là còn thiếu.

Hỏng thì hỏng thế này: hủy phần của nhà bán A mà hàng chạy về kho của B.
A vĩnh viễn thiếu, B tự nhiên thừa, không lỗi nào báo và không con số nào
âm — cả hai chỉ phát hiện ở lần kiểm kê thật.

**Bản đầu của bài test mới TỰ NÓI DỐI, và phép phá lộ ra điều đó.** Nó
dùng `stockFor`, thứ cấp cho MỖI CHỦ MỘT KHO RIÊNG. Truy vấn tìm dòng tồn
kho theo `(sku_id, stock_location_id, inventory_owner_id)`; hai kho khác
nhau thì hai cột đầu đã đủ, cột thứ ba không bao giờ phải làm việc. Bỏ hẳn
`inventory_owner_id` khỏi mệnh đề WHERE — đúng lỗi ADR-0012 sinh ra để
chặn — mà bài test VẪN XANH.

Sửa thành MỘT KHO DÙNG CHUNG cho hai chủ thì cùng phép phá đó đỏ ngay. Và
một kho hai chủ không phải ca dựng ra cho vui: hàng nhà bán gửi ở kho nền
tảng vẫn thuộc nhà bán, nên cùng SKU cùng kho có bản ghi riêng cho từng
chủ — chính là ca mà mục P1.6 đã ghi khi làm `adjustInventory`.

Bài học lặp lại: **một bài test xanh có thể xanh vì dữ liệu dễ chứ không
phải vì code đúng, và chỉ có phá mới phân biệt được hai thứ đó.**

### 2.2 PH — Reliability

| # | Việc | Trạng thái |
|---|---|---|
| PH-5 | **Chuẩn hóa idempotency** — bảng ở mục 2.7 | ✅ 5/5 có ràng buộc ở tầng dữ liệu |
| PH-6 | Chuẩn hóa retry / xử lý thất bại | ✅ ba tầng, có test cưỡng chế — xem 2.16 |
| PH-7 | **Event versioning** — quy tắc + test tự động | ✅ xong 06/09 — ADR-0016, bên nhận khai phiên bản, lệch thì HOÃN; xem 2.8 |
| PH-8 | Kiểm ranh giới giao dịch: Order · Inventory · Fulfillment · Payment · Outbox | ✅ tiêm lỗi ở tầng DB, tìm ra và bịt một khe hở thật — xem 2.15 |
| PH-40 | **Thuế luôn bằng 0** — `SetTax` không có bên gọi nào ở production | ✅ xong 06/09 — chủ dự án quyết: một tầng, mặc định 8%, sửa được lúc chạy; xem 2.2b |

### 2.2b PH-40 — thuế luôn bằng 0, và không có gì báo `[MỚI 06/09]`

Tìm ra khi rà chiều rộng sản phẩm (future-phases.md mục 6).

`TaxAmount` có mặt ở **mọi tầng** — `Checkout`, `Order`, `PlaceOrderInput`,
cột database, và nó được cộng vào `Total()` rồi ĐÓNG BĂNG vào đơn:

```text
checkout.SetTax()   tồn tại, CHỈ được gọi từ một bài test, với giá trị 0
production          KHÔNG có đường nào gọi tới nó
kết quả             mọi đơn có tax_amount = 0, vĩnh viễn
```

**Cùng hình dạng với `payment_method` trước P3-9:** một trường đi qua mọi
tầng mà không ai điền, và không tầng nào báo lỗi vì 0 là một con số hợp lệ.

**Khác biệt là hậu quả.** `payment_method` sai làm kho không biết thu tiền
lúc giao. Thuế bằng 0 thì hóa đơn sai, sổ cái ghi doanh thu chưa trừ thuế,
và đó là chuyện của cơ quan thuế chứ không phải của đội vận hành. Con số
sai lại nằm trong một cuốn sổ BẤT BIẾN (ADR-0008) — sửa phải ghi bút toán
đảo cho từng đơn.

**ĐÃ SỬA 06/09 — chủ dự án quyết: thuế MỘT TẦNG, mặc định 8%, sửa được
lúc chạy** (`checkout.tax_rate_bp`, phần vạn). Cùng đợt: miễn phí vận
chuyển áp trên TỔNG ĐƠN, ngưỡng mặc định 499.000đ
(`checkout.free_shipping_threshold`). Đặc tả ở
[checkout.md mục 7 và 7b](../04-modules/checkout.md).

**Giá niêm yết là giá ĐÃ GỒM VAT** (chủ dự án quyết 07/09). Khách trả đúng
con số đã thấy; thuế TÁCH NGƯỢC ra để ghi hóa đơn, không cộng thêm.

**Thứ tự tính, và vì sao nó phải nằm ở MỘT chỗ:**

```text
tiền hàng = subtotal − giảm giá          đã gồm VAT
phí ship  = 0 nếu tiền hàng ≥ ngưỡng, ngược lại = phí theo từng nguồn
tổng      = tiền hàng + phí ship         khách trả đúng con số này
thuế      = tổng × r / (10000 + r)       phần VAT nằm TRONG tổng
```

Ba con số PHỤ THUỘC NHAU theo đúng thứ tự đó. Giảm giá đổi thì ngưỡng miễn
phí ship phải xét lại, và phí ship đổi thì thuế phải tính lại. Nên chỉ có
MỘT hàm đặt cả hai (`Checkout.ApplyFeesAndTax`), và cả ba đường ghi tiền —
chọn cách giao, áp mã, gỡ mã — đều gọi lại nó. Để mỗi đường tự cập nhật
một mảnh là cách chắc chắn để ba con số lệch nhau.

**Áp mã giảm giá nay ghi MỘT LẦN thay vì hai.** Bản cũ ghi giảm giá rồi
mới đặt phí ở lần ghi thứ hai; nếu lần thứ hai hỏng, phiên nằm lại với ba
con số không khớp — vĩnh viễn.

**Bốn quyết định nhỏ, mỗi cái có phá để kiểm chứng:**

```text
TÁCH ngược, không cộng thêm    phá → "thuế 10400, mong 9630"
Total() KHÔNG cộng thuế         phá → "tổng 139630, mong 130000 — hai lần"
thuế tách từ CẢ phí ship        phá → "bỏ phí ra ngoài còn 7.407"
ngưỡng xét SAU giảm giá         phá → "phí 0, mong 30000"
làm tròn NỬA LÊN                phá → "thuế 7555, mong 7556"
```

Vận chuyển là dịch vụ chịu thuế, không phải khoản thu hộ. Ngưỡng xét trên
subtotal TRƯỚC giảm giá thì một mã giảm 200.000đ biến đơn 400.000đ thành
đơn được miễn phí ship. Và `RoundHalfUp` là quy tắc kernel đã ghi sẵn cho
thuế, khác `RoundDown` của hoa hồng — trộn hai quy tắc làm đối soát ra hai
kết quả cho cùng một đơn.

**Phá lại đúng lỗi gốc để chắc bài test có giá trị:** bỏ lời gọi đặt thuế
→ `"thuế trên ĐƠN = 0, mong 10400"`. Đó chính là trạng thái PH-40 mô tả.

**Bản đầu (06/09) cài NHẦM mô hình, và việc ghi giả định ra đã cứu nó.**
Docs không nói giá đã gồm VAT ở đâu và `Total()` cộng thuế vào, nên tôi cài
theo mô hình CỘNG THÊM rồi ghi rõ giả định đó vào checkout.md và commit
message. Chủ dự án đọc và sửa lại ngay hôm sau: giá niêm yết ĐÃ gồm VAT.

Sửa lại đụng ba chỗ, không chỉ một: thêm `money.ExtractRate`, bỏ
`Add(taxAmount)` khỏi `Total()` ở CẢ `Checkout` lẫn `Order`, và đổi mọi con
số trong test. Nếu giả định không được ghi ra, mô hình sai đã chạy tiếp và
mỗi đơn thu thừa 8%.

**CÒN THIẾU, do "một tầng":** thuế suất theo loại hàng, miễn thuế theo
nhóm khách, và câu hỏi marketplace "nền tảng hay nhà bán xuất hóa đơn".
Câu cuối quyết định thuế thuộc `order` hay `seller`; hôm nay nó nằm ở
`order` vì một tầng thì hai cách cho cùng kết quả.

### 2.3 PH — Security

| # | Việc | Trạng thái |
|---|---|---|
| PH-9 | **Audit authorization toàn bộ resource** | ✅ ma trận 175 cặp, xem 2.9 |
| PH-10 | Rà: xác thực · phân quyền · kiểm tra đầu vào · rate limit · CORS · lộ dữ liệu · nhật ký kiểm toán | 🟡 xem 2.9. Phần CORS rà **danh sách origin**, không rà **danh sách header** — và chính chỗ không rà là chỗ hỏng (P3-58) |

### 2.4 PH — API Contract

| # | Việc | Trạng thái |
|---|---|---|
| PH-11 | OpenAPI là nguồn sự thật DUY NHẤT | 🟢 `types:check` **và** `apicheck` chặn ở CI |
| PH-12 | Kiểm chuỗi: OpenAPI → TypeScript sinh ra → Go → giao diện | ✅ test hợp đồng gọi API thật, xem 2.10 |
| PH-13 | Giao diện KHÔNG tự cài lại quy tắc nghiệp vụ | 🟢 đã sửa `is_sellable` |
| PH-14 | Tránh N+1 khi cửa hàng cần dữ liệu seller/product/offer | 🟢 tra theo lô |
| PH-41 | Canh SỔ CÁI ĐÃ LƯU (nợ ≠ có), không chỉ canh lượt ghi bị từ chối | 🟢 giải bằng **hàng rào** chứ không bằng chỉ số: constraint trigger hoãn, migration 000056 — xem P3-59 |
| PH-42 | Header: đặc tả ⇄ danh sách CORS | 🟢 `apicheck` chặn ở CI từ 17/09 — xem P3-58 |

### 2.4b Test tích hợp API (PH-3) `[XONG 26/08]`

`internal/app` dựng TOÀN BỘ ứng dụng — module thật, route thật, middleware
thật, PostgreSQL thật — rồi gọi qua HTTP.

**Vì sao cần lớp này khi đã có test module và test đầu-cuối.** Cả hai lớp
kia đều BỎ QUA tầng HTTP: chúng gọi thẳng service Go. Bốn loại lỗi chỉ
sống ở ranh giới HTTP và không lớp nào khác nhìn thấy:

```text
quên bọc RequireRole            → ai cũng gọi được đường quản trị
quên bọc RequireIdempotencyKey  → mất chống trùng, không báo gì
handler đúng nhưng SAI mã trạng thái
tên/kiểu trường JSON lệch đặc tả
```

Ba loại đầu là lỗi NỐI DÂY: bản thân module đúng, chỉ chỗ ráp sai.

**Một test chống bỏ sót.** `TestMoiDuongCanQuyenDeuDuocKiem` quét mã nguồn
tìm mọi route dưới `/api/v1/admin/` và `/api/v1/seller/`, rồi đối chiếu với
danh sách được kiểm phân quyền. Thêm route mới mà quên khai là ĐỎ, kèm tên
đường. Nó biến "phải nhớ" thành "test sẽ báo".

Nó phá vỡ ranh giới thường thấy giữa test và cài đặt — đánh đổi có ý thức:
cái giá của việc quên bọc `RequireRole` là mở toang một đường quản trị.

**Kiểm chứng bằng cách phá:**

```text
bỏ RequireRole của admin/sellers → token CUSTOMER nhận HTTP 200 kèm
                                    danh sách nhà bán VÀ tỷ lệ hoa hồng
thêm route admin mới, quên khai  → "1 đường cần quyền KHÔNG có trong
                                    danh sách kiểm phân quyền"
```

**Một ngoại lệ được ghi thành test.** `/api/v1/admin/me` nằm dưới tiền tố
`admin` nhưng CỐ Ý chỉ cần đăng nhập: Trung tâm người bán dùng chính nó để
khôi phục phiên. Ngoại lệ không có test là ngoại lệ sẽ bị ai đó "sửa" cho
nhất quán.

**Và chuỗi middleware trong test đã từng lệch production** — bản đầu bỏ
quên `Logging` nên `logger.FromContext` rơi về logger mặc định. Đầu ra
nhiễu chỉ là triệu chứng; vấn đề thật là test đang kiểm một hệ thống khác.

### 2.5 Ma trận E2E PostgreSQL (PH-1)

`internal/e2e` nay có **24 bài trong 10 file** — câu cũ ở đây ("hiện có một
test, điểm yếu lớn nhất của phase") đã lạc hậu từ lâu và giữ nguyên thì
người đọc sẽ đi sửa một vấn đề không còn tồn tại.

Lý do bộ test này quan trọng thì KHÔNG đổi: loại lỗi nguy hiểm nhất nằm ở
KHOẢNG GIỮA các module, và test từng module không thấy được — P3-18 đã
chứng minh điều đó.

| Kịch bản | Trạng thái |
|---|---|
| Own Brand + Marketplace trong CÙNG một đơn | ✅ `TestDonNhieuNhaBanDiHetChuoi` |
| Nhiều seller trong cùng giỏ/đơn | ✅ cùng test trên |
| Cô lập chủ sở hữu tồn kho | ✅ cùng test trên |
| Không đủ hàng giữa chừng — và NHẢ lại hàng đã giữ | ✅ `TestMotMonHetHangThiNhaHetHangDaGiu` |
| Không mượn kho người khác khi hết hàng (toàn chuỗi) | ✅ `TestOwnBrandVaNhaBanKhongDungChungKhoKhiHetHang` |
| Thử lại / gửi trùng request | ✅ `TestHoanTatHaiLanCungKhoaChiRaMotDon` |
| **Thanh toán ĐỒNG THỜI — không oversell** | ✅ `TestMuoiKhachTranhBaMonKhongAiMuaQua` (tới `StartCheckout`) + `TestHoanTatDongThoiKhongSinhHangTuKhongKhi` (**toàn chuỗi**, 06/09) |
| Phát LẠI event không trừ kho hai lần | ✅ `TestVetOutboxHaiLanKhongTruKhoHaiLan` `[06/09]` |
| Một giỏ, nhiều tab — không giữ hàng nhiều lần | ✅ `TestHaiTabCungGioChiGiuHangMotLan` |
| Thực hiện TỪNG PHẦN (một seller giao, một seller chưa) | ✅ `TestGiaoDuTungPhanRoiDuHet` |
| Giao hàng TỪNG PHẦN (một nguồn đã xuất, nguồn kia chưa) | ✅ `TestGiaoTungPhan` · `TestHuyMotPhanDonVanConHieuLuc` |
| Hủy đơn (trước và sau khi lấy hàng) | ✅ 4 test — `TestHuyDonTraHangVeKho` và 3 test cùng nhóm |
| Giao dịch cuộn ngược khi bên nhận lỗi | ✅ `TestBenNhanHongThiCuonNguocPhanGhiCuaChinhNo` |

**Bất biến không-oversell được chứng minh ở TOÀN CHUỖI**, không chỉ ở tầng
inventory. Hai mức, và mức thứ hai mới thêm 06/09:

Mức 1 — giữ hàng: 10 khách tranh 3 món qua `StartCheckout` thật (đọc giỏ →
tra chủ sở hữu → chọn kho → giữ hàng → ghi phiên) cho đúng 3 người thắng,
`available` về 0 và không bao giờ âm. Bỏ khóa lạc quan → **cả 10 người đều
giữ được hàng**, đỏ 3/3 lần chạy.

Mức 2 — trọn đường tiền và hàng: 10 khách cùng HOÀN TẤT phiên, rồi vét
outbox để Reserved → Committed thật sự xảy ra. Khẳng định là BẢO TOÀN chứ
không chỉ "không âm": `available + reserved + committed == số hàng đã
nhập`. Kho âm là lỗi tự lộ ra; hàng bốc hơi hay sinh thêm mà ba con số vẫn
dương thì không có gì báo cho tới lần kiểm kê thật.

**Giao TỪNG PHẦN khóa cả hai phía.** Một nửa thì phải là "một phần", đủ
cả thì phải chuyển sang trạng thái cuối. Chỉ kiểm một phía thì một cài đặt
luôn trả `PARTIALLY_DELIVERED` vẫn xanh. Kèm ca dễ sai theo hướng tai hại:
một nhà bán hủy KHÔNG được làm cả đơn thành đã hủy — khách sẽ mất phần
hàng còn lại mà không ai báo.

**Cuộn ngược kiểm ở đúng chỗ nó quan trọng.** Dispatcher chạy mỗi bên nhận
trong một savepoint riêng bao cả phần ghi LẪN việc đánh dấu đã xử lý. Bên
nhận dùng trong test GHI DỮ LIỆU rồi mới lỗi — một bên nhận chỉ trả lỗi
mà không ghi gì thì không kiểm chứng được gì. Bỏ `sp.Rollback` → "còn 1
dòng của bên nhận đã lỗi, cần 0".

Ghép chung một giao dịch cho mọi bên nhận thì một bên phụ (gửi email) hỏng
sẽ cuộn ngược cả việc chuyển tồn kho Reserved → Committed — và khi đó tiến
trình dọn có thể nhả hàng của một đơn ĐÃ THANH TOÁN.

**Giới hạn đã biết của hai bài "phát lại":** chúng kiểm KẾT QUẢ (hàng không
quay về hai lần) chứ không tách được lớp nào tạo ra kết quả. Bỏ riêng
`ON CONFLICT DO NOTHING` ở dispatcher KHÔNG làm chúng đỏ, vì trạng thái
domain cũng chặn. Cơ chế "đúng một lần" của dispatcher có test riêng ở
`internal/platform/eventbus`. Ghi lại để không ai đọc nhầm mức bảo đảm.

**Một phát hiện đáng ghi:** bất biến "một giỏ một phiên" có phòng vệ BA
lớp — chốt ở tầng ứng dụng, chỉ mục UNIQUE có điều kiện ở database, và
đường nhả hàng khi `Save` thất bại. Bỏ RIÊNG lớp đầu thì test vẫn xanh.
Điều đó dễ dẫn tới kết luận sai theo cả hai chiều: tưởng test vô dụng,
hoặc tưởng một lớp là đủ nên gỡ lớp kia.

### 2.5b PH-28 — hủy đơn làm rò rỉ tồn kho `[ĐÃ SỬA 20/08]`

**Lỗi.** Kiểm chứng bằng đơn thật trước khi sửa:

```text
đặt 5 món  →  15 khả dụng / 5 cam kết
hủy đơn    →  15 khả dụng / 5 cam kết   ← không đổi
```

Năm món kẹt vĩnh viễn ở trạng thái cam kết. Đường vào kho có
(Reserved → Committed khi đặt hàng), đường ra không: `order.cancelled`
được định nghĩa nhưng chưa ai phát, `fulfillment.progress` chỉ mang cờ
boolean, và inventory chỉ có một handler duy nhất là Commit.

**Sửa: event MỚI `fulfillment.cancelled`**, không mở rộng payload đang có.

Đây là lựa chọn có chủ ý. Mở rộng `fulfillment.progress` sẽ bắt ba bên
nhận hiện có (order, notification, analytics) tải dữ liệu họ không dùng —
và quan trọng hơn, ĐỔI payload đang chạy đòi hỏi triển khai bên nhận
trước bên phát (PH-7, khi đó chưa có quy trình — nay đã có, xem ADR-0016).
Thêm event mới thì bên nhận cũ không bị ảnh hưởng gì, nên không phải chờ.

```text
fulfillment.cancelled  (MỚI)
  order_id · fulfillment_id · seller_id · stock_location_id
  release_stock · lines[{sku_id, quantity}]
        ↓
  inventory.ReleaseOnFulfillmentCancelled   (handler MỚI)
        ↓
  Committed → Available

fulfillment.progress  (KHÔNG ĐỔI)
```

**Hai điều kiện, không phải một:**

1. `release_stock` — hàng còn trong kho hay đang trên đường trả về. Quy
   tắc ở domain: `FOStatus.StockStillInWarehouse()`, đúng với
   PENDING/ALLOCATED/CONFIRMED. Hủy sau khi GIAO THẤT BẠI thì hàng đã rời
   kho, KHÔNG trả về — bán một món chưa cầm trong tay là để lỗi hiện ra ở
   khách THỨ HAI. Hàng đó nhập lại qua quy trình hàng trả có kiểm tra
   chất lượng.
2. Chủ sở hữu suy ra từ nhà bán qua `OwnerForSeller` (ADR-0012). Event
   mang `seller_id` chứ KHÔNG mang `inventory_owner_id`: tự tính ở bên
   phát là cài quy tắc lần thứ hai — đúng lỗi P3-18.

**Kiểm chứng bằng cách phá** — bốn bản phá, bốn lần đỏ:

```text
bỏ phát event hủy          → "còn 15 khả dụng, cần 20 — hàng KHÔNG quay về kho"
dùng thẳng seller_id       → "hàng nền tảng 26/4, cần 30/0"  (own brand)
bỏ điều kiện release_stock → "tồn kho ĐỔI khi hàng đang trên đường về: 15/5 → 20/0"
phát lại event 3 lần       → xanh (dispatcher đảm bảo xử lý đúng một lần)
```

Bản phá thứ ba ban đầu KHÔNG bị bắt: tôi cài quy tắc nhưng chưa có test
nào đi qua đường DELIVERY_FAILED → CANCELLED. Đó là lý do phải phá — quy
tắc không có test là quy tắc sẽ mất trong lần sửa sau.

**Còn lại:** quy trình nhập lại hàng trả về (ReceiveReturn →
InspectionPassed/Failed đã có ở domain inventory, chưa có đường nối).

### 2.6 Ma trận E2E giao diện (PH-4)

| Luồng | Trạng thái |
|---|---|
| Khách mua hàng (chọn màu → size → nhà bán → giỏ) | ✅ |
| Khách VÃNG LAI thanh toán | ✅ tới tận mã đơn |
| Khách ĐÃ ĐĂNG KÝ mua hàng | ✅ tới tận mã đơn |
| Đơn nhiều nhà bán | ✅ giỏ nhóm theo nhà bán → 2 gói giao |
| Nhà bán tạo offer | ✅ kèm tồn kho ban đầu |
| Nhà bán cập nhật tồn kho | ✅ |
| Nhà bán thực hiện đơn (bàn giao vận chuyển) | ✅ tự đặt đơn rồi bàn giao |

### 2.6b PH-29 — `GET /api/v1/cart` nay CHỈ ĐỌC `[XONG 26/08]`

Tìm được khi dựng E2E luồng khách đã đăng nhập. Đỏ khoảng MỘT NỬA số lần
chạy, luôn ở cùng một chỗ:

```text
đặt hàng xong → refreshCart() → GET /api/v1/cart → 500
error: "cart: không tìm thấy"
```

Đơn hàng KHÔNG bị ảnh hưởng — đơn đã tạo, trang chi tiết hiển thị đúng.
Nhưng mỗi lần mua hàng thành công đều kèm một lỗi 500.

**Chẩn đoán.** Ngay sau `completeCheckout`, giỏ đã chuyển thành đơn nên
`findActive` không thấy giỏ nào. `GetOrCreateCart` tạo giỏ mới; hai request
song song cùng làm vậy; database chặn cái thứ hai bằng ràng buộc chủ sở
hữu; nhánh xử lý đọc lại bằng `findActive` — và ở đúng khoảnh khắc đó nó
có thể lại không thấy gì, trả `ErrNotFound` lên tầng trên thành 500.

**Có hai vấn đề, không phải một:**

1. `GET /api/v1/cart` GHI dữ liệu (`Sync` kết thúc bằng `Save`). Hai lượt
   đọc song song vì thế tranh chấp nhau — điều không ai chờ đợi ở một
   endpoint đọc.
2. "Không có giỏ" bị đối xử như lỗi máy chủ. Khách vừa mua xong thì không
   có giỏ là trạng thái BÌNH THƯỜNG, đáng ra trả giỏ rỗng.

**Đã sửa: đường đọc không ghi gì nữa.**

```text
GetOrCreateCart + Sync(ghi)  →  FindActiveCart + SyncView(chỉ tính)
chưa có giỏ                  →  trả giỏ RỖNG, không tạo
```

Giỏ được tạo ở lần THÊM MÓN đầu tiên — một đường ghi, đúng chỗ của nó.

**Vì sao không ghi mà vẫn đúng:** giỏ KHÔNG hứa gì với khách. Giá và tình
trạng hàng ở giỏ là thông tin tham khảo; cam kết chỉ có ở checkout. Con số
đã đồng bộ chỉ cần đúng TẠI THỜI ĐIỂM hiển thị — lưu xuống không làm nó
đúng lâu hơn, vì lần đọc sau lại đồng bộ lại từ đầu.

Ghi ở đường đọc còn có hại: mỗi lần khách mở giỏ là một lần ghi database,
và ở trang nhiều tab thì thành nhiều lần ghi tranh nhau cho cùng dữ liệu.

**Hai test cũ phải đổi** vì chúng mã hóa hợp đồng cũ. Bài kiểm cách ly
phiên nay dựng giỏ bằng cách THÊM MÓN — đúng cách khách dựng ra nó — và
kiểm thẳng điều đáng lo: phiên này không được thấy hàng của phiên kia.

**Giới hạn đã biết:** bài test đồng thời KHÔNG tái hiện được lỗi gốc (phá
bản sửa thì nó vẫn xanh) — thời điểm gây lỗi quá hẹp. Bài chứng minh bản
sửa là `TestDocGioKhongTaoGio`, kiểm thẳng nguyên nhân thay vì triệu
chứng. Ghi ra để không ai đọc nhầm mức bảo đảm.

### 2.6b Dựng nhà bán thứ hai (`cmd/taonhaban`)

Luồng "đơn nhiều nhà bán" bị chặn bởi DỮ LIỆU, không phải bởi code: dữ
liệu mẫu chỉ có MỘT nhà bán — Lumière, loại INTERNAL. Với một nhà bán thì
không có gì để tách, nên phần lõi của kiến trúc chợ chưa bao giờ được thử
qua giao diện.

Công cụ đưa nhà bán qua ĐỦ vòng đời, không tắt bước nào:

```text
nộp hồ sơ → duyệt → xác minh ngân hàng → kích hoạt
```

Ghi thẳng `ACTIVE` vào database sẽ tạo ra một nhà bán không bao giờ tồn
tại được ngoài đời, và test dựa trên nó sẽ nói dối.

**Hai rào cản gặp phải, cả hai đều là quy tắc ĐÚNG:**

1. Thương hiệu Lumière ở mức `RESTRICTED` — chỉ chủ thương hiệu được bán.
   Nhà bán ngoài cần hàng của thương hiệu `OPEN`, nên công cụ tạo một sản
   phẩm mới dưới Basics Co.
2. Sản phẩm thời trang bắt buộc có BẢNG SIZE, và bảng phải thuộc chính
   thương hiệu đó — "M" của thương hiệu này không phải "M" của thương hiệu
   kia, đúng lý do bảng size tồn tại.

Vai trò `SELLER_OWNER` được gán kèm PHẠM VI là gian hàng. Phạm vi là thứ
quyết định: vai trò không phạm vi nghĩa là người này làm chủ MỌI gian
hàng — đúng lỗ hổng mà cách ly giữa các nhà bán tồn tại để chặn.

Kèm một sửa nhỏ cho nhất quán: `catalog` là module duy nhất thiếu
`Service()`, trong khi product, seller và marketplace đều có.

### 2.6c Hai bài học về test giao diện

**Test TIÊU THỤ dữ liệu của chính nó thì chỉ xanh một lần.** Bài bàn giao
vận chuyển lấy một đơn đang chờ rồi bàn giao — lần chạy sau không còn đơn
nào, và nó tự bỏ qua. Một bài test bị bỏ qua trông y hệt một bài đã chạy,
nên nó âm thầm ngừng bảo vệ.

Sửa: bài test TỰ ĐẶT một đơn qua API trước khi làm việc của mình. Và
KHÔNG dùng `test.skip` khi chưa thấy dữ liệu — chờ có thời hạn rồi
`expect` thất bại, để im lặng không bị nhầm với thành công.

**Đơn thực hiện xuất hiện BẤT ĐỒNG BỘ.** `checkout.completed` vào outbox,
worker đọc theo nhịp rồi mới tách đơn. Nhìn ngay sau khi đặt là nhìn quá
sớm — hành vi đúng của kiến trúc event, không phải chỗ cần sửa. Test chờ
bằng `expect.poll`.

Cũng chính lúc dựng bài này mới lộ ra worker đã CHẾT từ lúc Postgres tắt,
để lại **67 event tồn đọng** mà không ai biết. Đó đúng là thứ
`gouse_outbox_pending_events` sinh ra để báo — nhưng chỉ số do CHÍNH worker
đặt, nên worker chết thì con số đứng yên thay vì kêu. Ghi thành PH-30.

### 2.6d PH-30 — nhịp tim của worker `[XONG 26/08]`

`OutboxPending` do CHÍNH worker đặt, nên worker chết thì con số đứng yên ở
giá trị cuối — và "0 event tồn đọng" của một worker đã chết trông y hệt "0
event tồn đọng" của một worker khỏe.

Đã xảy ra thật (26/08): worker chết cùng lúc PostgreSQL tắt, để lại 67
event tồn đọng suốt nhiều giờ. Không đơn thực hiện nào được tạo, không
email nào được gửi, và không có gì kêu.

```text
gouse_worker_heartbeat_timestamp_seconds   dấu thời gian lần cuối chạy xong
gouse_worker_job_duration_seconds          độ trễ từng job
gouse_worker_job_failures_total            đếm lượt thất bại theo job
```

**Cảnh báo trên ĐỘ TƯƠI, không phải trên giá trị:**

```promql
time() - gouse_worker_heartbeat_timestamp_seconds > 60
```

Kết hợp `up{job="gouse-worker"} == 0` thì phủ được CẢ HAI kiểu chết:

| Kiểu chết | Bắt bằng |
|---|---|
| Tiến trình biến mất | `up == 0` — `/metrics` không trả lời |
| Tiến trình sống, vòng lặp treo | nhịp tim cũ dần |

Ba quyết định nhỏ:

- **Đơn vị là GIÂY UNIX tuyệt đối**, không phải "số giây kể từ lần cuối":
  dấu thời gian vẫn đúng khi Prometheus thu thập trễ, còn khoảng thời gian
  tự tính thì không.
- **Nhịp tim đập sau MỌI lượt chạy, kể cả lượt thất bại.** Nó trả lời
  "còn sống", không phải "còn khỏe". Chỉ đập khi thành công sẽ khiến một
  job liên tục lỗi trông y hệt một worker đã chết.
- **Độ trễ job** bổ sung: nhịp tim nói "còn sống", độ trễ nói "còn kịp".

Kiểm chứng: nhịp tim ĐẬP LẠI sau 10 giây (không phải đặt một lần lúc khởi
động), và khi giết worker thì `/metrics` ngừng trả lời đúng như mong đợi.

### 2.6e PH-31 — nhả giữ hàng HAI LẦN sinh ra hàng từ không khí `[XONG 27/08]`

> **Cập nhật 27/08:** cơ chế ĐÃ xác định và dựng lại được một cách xác
> định. Nguyên nhân là khe hở READ COMMITTED giữa hai câu SELECT trong
> cùng một giao dịch — không phải cuộc đua kinh điển như phần dưới đoán.
> Xem [ADR-0013](../adr/0013-write-transaction-boundary.md) phụ lục và
> `internal/modules/inventory/double_release_test.go`.
>
> Phần dưới giữ nguyên làm ghi chép quá trình điều tra.

Phát hiện nhờ chính chỉ số vừa thêm ở PH-30 — đúng loại sự cố mà nó sinh
ra để bắt.

**Triệu chứng.** Job "dọn giữ hàng quá hạn" thất bại MỌI lượt suốt nhiều
giờ: `inventory: không đủ hàng: reserved có 0, cần 1`. Nhịp tim toàn cục
vẫn tươi vì bốn job kia vẫn chạy, nên không gì nổi lên. Chỉ số
`job_last_success` theo từng job làm nó lộ ra ngay.

**Bằng chứng** từ nhật ký biến động, cùng `reference_id`:

```text
18:04:22.826  RESERVE  1  → còn 76   ref=rsv_...GGG
18:19:28.497  RELEASE  1  → còn 77   ref=rsv_...GGG
18:19:28.499  RELEASE  1  → còn 78   ref=rsv_...GGG
```

Cùng một reservation, hai lượt nhả cách nhau 1,5 mili giây. Số khả dụng
lên **78 — cao hơn 77 trước khi giữ**. Hàng sinh ra từ không khí: hệ thống
tin mình có nhiều hàng hơn thực tế và sẽ bán phần chênh cho ai đó.

Hệ quả kéo theo: một reservation khác kẹt ở `ACTIVE` với phần giữ chỗ đã
bị lượt nhả thừa ăn mất, nên job dọn hạn hỏng vĩnh viễn.

**Khoảng trống đã vá.** `ReservationStore.Save` là upsert KHÔNG ĐIỀU KIỆN
— bất biến "một reservation nhả đúng MỘT lần" chỉ được cưỡng chế bằng kiểm
tra trong bộ nhớ ở domain, và hai giao dịch cùng đi qua được. Khóa lạc
quan có ở `inventory_item`, không có ở `reservation`.

Đã thêm cột `version` + `WHERE reservation.version = $10` (migration
000028), cùng cơ chế với `inventory_item` và `fulfillment_order`.

**CHƯA GIẢI THÍCH ĐƯỢC — ghi ra thay vì đoán:**

- Chỉ có MỘT tiến trình worker chạy lúc đó (đã đối chiếu vòng đời hai file
  log). Giả thuyết "hai worker" của tôi SAI.
- `ExpireReservations` duyệt tuần tự, không xử lý một reservation hai lần
  trong một lượt, và có bỏ qua `ErrReservationNotActive`.
- Test tranh chấp 8 goroutine cùng nhả một reservation KHÔNG tái hiện
  được: khóa lạc quan của bản ghi tồn kho buộc thử lại, và lượt thử lại
  đọc thấy trạng thái đã đổi rồi từ chối đúng.

**Đã tìm ra ĐƯỜNG, chưa tìm ra CƠ CHẾ.** Hai job dọn hạn độc lập cùng
nhắm vào một reservation:

```text
inventory.ExpireReservations   mỗi 30 giây — nhả theo RESERVATION
checkout.ExpireStale           mỗi 60 giây — nhả theo PHIÊN (releaseAll)
```

Phiên hết hạn thì reservation của nó hết hạn CÙNG LÚC, nên hai job nhắm
đúng một bản ghi, ở hai goroutine trong cùng một worker. Đó giải thích
được hai lượt nhả cách 1,5ms trong một tiến trình.

Nhưng KHÔNG giải thích được vì sao cả hai THÀNH CÔNG. Đã loại trừ bằng
cách đọc code:

```text
✓ uow.Do cuộn ngược đúng khi fn trả lỗi
✓ mutate ghi item VÀ nhật ký qua CÙNG giao dịch, không qua pool
✓ Release và Expire đều từ chối khi trạng thái đã là cuối (IsFinal)
✓ ExpireReservations duyệt tuần tự, có bỏ qua ErrReservationNotActive
```

Và không tái hiện được: 8 lượt nhả song song, hai job dọn song song, mỗi
kịch bản chạy CÓ và KHÔNG có khóa lạc quan — tám lần đều xanh.

Nghĩa là cột `version` đóng khoảng trống ở tầng dữ liệu nhưng CHƯA chứng
minh được nó chặn đúng cơ chế đã xảy ra. **Bước tiếp theo:** ghi dấu vết ở
`releaseWith` (mã reservation, tiến trình, job gọi tới, số lần thử lại)
rồi chờ nó xảy ra lại, thay vì đoán thêm.

Bản ghi kẹt đã được đánh dấu `EXPIRED` bằng tay; sau đó cả 5 job đều thành
công và bộ đếm lỗi về 0.

### 2.7 Idempotency (PH-5) `[XONG 20/08]`

| Đường ghi | Khóa ở HTTP | Ràng buộc ở tầng dữ liệu |
|---|---|---|
| checkout complete | ✅ | ✅ `UNIQUE` khóa hoàn tất + `UNIQUE` một phiên mỗi giỏ |
| inventory reservation | ✅ | ✅ `UNIQUE (checkout_id, inventory_item_id) WHERE ACTIVE` |
| order place | ✅ | ✅ `UNIQUE (idempotency_key)` |
| payment | ✅ | ✅ `UNIQUE (idempotency_key)` |
| fulfillment / shipment | ✅ | ✅ khóa lạc quan `version` |

**Bắt buộc header KHÔNG phải là idempotent.** Middleware
`RequireIdempotencyKey` chỉ đảm bảo client GỬI khóa; nó không làm gì với
hai request mang cùng khóa chạy song song. Thứ duy nhất không có khe hở
giữa lúc kiểm và lúc ghi là ràng buộc ở database.

**Hai lỗi thật, tìm bằng test tranh chấp chứ không bằng đọc code:**

*Bàn giao vận chuyển hai lần.* 8 lệnh song song → 2–3 lệnh cùng thành
công. `fulfillment_order` không có khóa lạc quan, nên hai request cùng đọc
`PACKED`, cùng thấy hợp lệ, cùng ghi. Hậu quả không chỉ là một dòng thừa:
mỗi lần ghi phát một event tiến độ, nên khách nhận HAI email "đơn đã gửi",
analytics đếm hai lần, và mã vận đơn ghi sau đè lên mã ghi trước — hai
request mang hai mã khác nhau thì mã thật bị mất.

*Giữ hàng hai lần cho cùng một phiên.* Gọi `Reserve` lần thứ hai với cùng
`checkout_id` và cùng bản ghi tồn kho thì THÀNH CÔNG, khóa gấp đôi số hàng
khách cần. Số thừa treo tới khi hết hạn — với hàng bán chạy, đó là cách tự
tạo ra tình trạng hết hàng giả.

Chỉ mục UNIQUE của reservation CÓ ĐIỀU KIỆN trên `status = 'ACTIVE'`: phiên
hết hạn rồi mở lại, hoặc giữ hàng bị nhả rồi giữ lại, đều hợp lệ. Và loại
trừ `checkout_id` rỗng vì nhập kho, điều chỉnh thủ công không thuộc phiên
nào.

**Một bài học về `Restore`.** Thêm cột `version` xong thì mọi bước chuyển
trạng thái TUẦN TỰ đều báo xung đột. Nguyên nhân: `withLineIDs` dựng lại
thực thể từ đầu và tôi quên chép `Version` — nên phiên bản bị xóa trắng ở
mỗi lần đọc. Chú thích ngay trên hàm đó đã cảnh báo đúng điều này: "trường
nào quên là trường đó bị XÓA TRẮNG khi đọc, và lỗi chỉ lộ ra ở test đọc
lại sau khi ghi".

**Kiểm chứng bằng cách phá:**

```text
bỏ `AND version = $17`        → "2 lệnh bàn giao cùng thành công, cần 1"
                                 kèm "2 event fulfillment.progress, cần 1"
DROP INDEX reservation_active_uniq → "giữ hàng lần 2 THÀNH CÔNG"
```

### 2.8 Event versioning (PH-7) `[XONG 06/09]`

Trường đã có: `Event.Version` trong Go, cột `event_version` trong outbox,
mặc định 1. Cái CHƯA có là mọi thứ khác:

```text
✅ bên nhận ĐỌC Version              VersionedHandler + kiểm ở dispatcher
✅ quy tắc thay đổi payload           ADR-0016 mục "khi nào tăng phiên bản"
✅ chiến lược triển khai khi đổi      bên nhận lên TRƯỚC; vi phạm thì HOÃN
```

Đã có sự cố thật (19/08): thêm địa chỉ giao vào `checkout.completed`, một
tiến trình worker CŨ còn sống đã tiêu thụ event mới và **âm thầm bỏ qua**
trường mới. Không lỗi, không log — chỉ là đơn thực hiện thiếu địa chỉ.

**Quyết định nằm ở [ADR-0016](../adr/0016-event-versioning.md).** Viết ADR
trước là bắt buộc ở đây chứ không phải nghi thức: cách sửa hiển nhiên —
"bên nhận không hiểu thì trả lỗi" — đụng thẳng vào cơ chế thử lại, nơi mọi
lỗi tăng `attempts` và chạm 5 là `dead_lettered_at` VĨNH VIỄN. Tức là nó
biến một sự cố TỰ LÀNH (lệch phiên bản biến mất khi bản mới lên) thành mất
dữ liệu không hồi được. Không quyết chuyện đó trước thì viết code là chọn
bừa.

**Cơ chế:** bên nhận khai `MaxEventVersion(eventType)`; không khai thì được
coi là hiểu tới v1. Event mới hơn thì dispatcher **HOÃN** — giữ nguyên
trạng thái chờ, KHÔNG tăng `attempts`, ghi log WARN và tăng metric
`gouse_event_version_skew_total`. Event tự chảy tiếp khi bên nhận được nâng
cấp, không cần ai phát lại tay.

**Kiểm phiên bản cho TOÀN BỘ bên nhận trước khi chạy ai.** Nếu A hiểu v2
còn B chưa, chạy A rồi mới hoãn vì B sẽ để hệ thống ở trạng thái NỬA CHỪNG:
một nửa phản ứng của cùng một sự thật đã xảy ra, nửa kia thì chưa.

**Mặc định v1 là điểm mấu chốt**, và cũng là chỗ dễ làm sai nhất. "Chưa
khai thì hiểu mọi phiên bản" nghe an toàn hơn nhưng dựng lại đúng sự cố
19/08. Hôm nay mọi event đều v1 nên mặc định chặt không bắt bên nhận nào
phải sửa gì.

**Kiểm chứng bằng cách phá, hai lần:**

- Đổi mặc định thành "hiểu mọi phiên bản" → bài `TestHandlerKhongKhaiBao…`
  đỏ: handler thường nuốt event v2.
- Cho hoãn đi đường thất bại thường (gọi `markFailed`) → bài tái hiện sự cố
  đỏ đúng chỗ ADR cảnh báo: `dead letter = 1, mong 0`.

**CỐ Ý không nâng `checkout.completed` lên v2.** Ngưỡng tăng phiên bản là
"bên nhận BẮT BUỘC phải có trường mới", và `shipping_address` thì mọi bên
nhận đã có từ lâu. Nâng lại lúc này chỉ tạo ra một đợt lệch phiên bản tự
gây, trong khi không ai được lợi. Cơ chế dựng cho lần thay đổi TIẾP THEO.

**Còn nợ:** event bị hoãn được đọc lại mỗi nhịp worker nên tốn truy vấn vô
ích cho tới khi bên nhận được nâng cấp; và nếu bên nhận KHÔNG BAO GIỜ được
nâng cấp thì nó nằm mãi. `OldestPendingAge` bắt được, nhưng không có cơ chế
tự dọn — cố ý, vì tự dọn nghĩa là tự vứt dữ liệu.

### 2.8b ADR liên quan tới phase này

| ADR | Vì sao liên quan |
|---|---|
| [0006](../adr/0006-internal-events.md) | Outbox và ranh giới giao dịch của event — nền của PH-7, PH-8 |
| [0016](../adr/0016-event-versioning.md) | **Phiên bản event và thứ tự triển khai — chính là PH-7** |
| [0007](../adr/0007-marketplace-order-model.md) | Tách Order / FulfillmentOrder — nền của tách đơn nhiều nhà bán |
| [0008](../adr/0008-financial-ledger.md) | Sổ cái bất biến — nền của idempotency thanh toán |
| [0011](../adr/0011-audit-log.md) | Audit log cùng giao dịch với thao tác — PH-10 |
| [0012](../adr/0012-inventory-ownership.md) | **Bất biến chủ sở hữu tồn kho** — trung tâm của PH-2 |

### 2.15 PH-8 — tiêm lỗi ở ranh giới giao dịch `[XONG 03/09]`

Test theo CẶP không tìm ra được lỗi này, vì mỗi cặp đều đúng. Lỗi nằm ở
KHOẢNG TRỐNG giữa hai giao dịch liền nhau.

**Chuỗi hoàn tất phiên đi qua ba giao dịch, có chủ ý:**

```text
1. ClaimForCompletion       giành quyền, gia hạn expires_at   (giao dịch riêng)
2. orders.PlaceOrder  TẠO ĐƠN                            (giao dịch riêng)
3. SaveWithEvents     trạng thái phiên + event outbox    (một giao dịch)
```

Bước 3 gộp phiên và event — đúng. Nhưng giữa bước 2 và bước 3 có một
khoảng mà **đơn đã tồn tại còn phiên vẫn `STARTED`**, tức vẫn nằm trong
tầm quét của `FindExpired`. Ân hạn 30 giây của `ClaimForCompletion` rồi cũng hết.

Nếu bước 3 hỏng và khách không thử lại: job dọn nhặt phiên lên và **nhả
toàn bộ hàng của một đơn có thật**. Hàng bán tiếp cho người khác, đơn cũ
thành đơn không có hàng.

Chú thích ở `inventory.CommitOnCheckoutCompleted` đã gọi đúng tên mối nguy
này và nói nó "không thể để làm sau". `ClaimForCompletion` sinh ra để chặn nó —
nhưng chỉ chặn được cuộc ĐUA ĐỒNG THỜI, không chặn được hoàn tất HỎNG GIỮA
CHỪNG. Chú thích của chính cổng ấy ghi giả định sai: *"tiến trình chết
giữa chừng thì phiên hết hạn bình thường, không có trạng thái nào kẹt
lại"* — đúng nếu chết TRƯỚC khi tạo đơn, sai hẳn nếu chết SAU.

**Cách dựng lại** (`internal/app/api_outbox_boundary_test.go`): trigger
PostgreSQL từ chối ghi riêng event `checkout.completed`. Chặn theo LOẠI
chứ không chặn cả bảng là điểm mấu chốt — `PlaceOrder` cũng ghi outbox,
nên chặn cả bảng làm bước 2 hỏng trước và khe hở không bao giờ mở ra. Lần
chạy đầu đã hỏng đúng kiểu đó và suýt kết luận "không có khe hở".

**Bản sửa:** ghi mã đơn lên phiên NGAY sau bước 2 (`MarkOrderPlaced`), và
`FindExpired` loại phiên đã có mã đơn. Sự kiện "đơn đã tồn tại" trở thành
sự thật bền vững mà job dọn đọc được, thay vì một biến trong bộ nhớ của
tiến trình có thể chết bất cứ lúc nào.

**Cái giá, và vì sao chấp nhận:** phiên đã ghi mã đơn không bao giờ bị dọn
tự động nữa; chuỗi hoàn tất không chạy xong thì hàng nằm giữ tới khi có
người đối soát. Thà HÀNG CHẾT còn hơn HÀNG MA — cùng hướng với lựa chọn ở
kiểm định hàng hoàn. Hàng chết đếm được, tìm được, sửa được; hàng ma bán
hai lần cho hai người rồi mới lộ.

Đánh đổi đó chỉ đứng vững nếu hàng chết ĐẾM ĐƯỢC, nên kèm
`CountStuckCompletions` (chỉ báo riêng, log lỗi lúc khởi động) và sửa
`CountExpiredPending` dùng CÙNG điều kiện với `FindExpired` — lệch nhau thì
cảnh báo "job dọn đã chết" kêu sai mãi, và cảnh báo kêu sai vài lần là
cảnh báo không ai đọc nữa.


### 2.16 PH-6 — ba tầng xử lý xung đột `[XONG 03/09]`

Chín module dùng khóa lạc quan. Câu hỏi "chuẩn hóa" không phải "tất cả
phải retry" — mà là **mỗi tầng có đúng một cơ chế, và không tầng nào rơi
vào khoảng trống**.

| Tầng | Cơ chế | Ví dụ |
|---|---|---|
| Trong tiến trình, xung đột DÀY | `withRetry` + chờ ngẫu nhiên tăng dần | inventory, promotion |
| Đường HTTP, xung đột THƯA | trả **409**, người gọi tải lại rồi thử lại | order, customer, fulfillment, returns |
| Đường worker | outbox giao lại event | payment (ghi đợt đối soát) |

**Lỗ hổng tìm thấy:** `apierror.From` biến mọi lỗi chưa ánh xạ thành
`INTERNAL_ERROR` (500). Ba module — `customer`, `fulfillment`, `inventory`
— không ánh xạ `ErrVersionConflict` ở tầng HTTP, nên xung đột phiên bản ra
**500**. Sai theo hai hướng cùng lúc: người gọi tưởng hệ thống hỏng nên
không thử lại (trong khi thử lại mới là việc đúng), và giám sát kêu báo
động cho một tình huống bình thường dưới tải.

Đáng chú ý ở `fulfillment`: cột version của nó thêm vào **chính vì PH-34**
(hủy đè lên giao hàng), tức xung đột ở đó là chuyện đã biết chắc sẽ xảy ra
— và nhà bán thua cuộc đua lúc bấm "Đã giao" nhận 500.

`payment` được MIỄN TRỪ có ghi lý do: xung đột của nó chỉ đến từ đường
worker, thêm ánh xạ HTTP sẽ là mã chết.

**Cưỡng chế bằng test** (`internal/app/api_version_conflict_test.go`): quét
mã nguồn, mọi module vừa có khóa lạc quan vừa có route GHI thì phải ánh xạ
`ErrVersionConflict`; kèm một bài đo hành vi thật (8 request `PATCH
/api/v1/me` song song) khẳng định không bao giờ ra 5xx.

**Hai lần bài test tự nó xanh rỗng, và cách phát hiện:**

1. `strings.Contains(s, "ErrVersionConflict = errors.New")` — gofmt CĂN CỘT
   trong khối var nên chuỗi thật có nhiều dấu cách. Bộ lọc bỏ qua 4/5
   module, test xanh trong khi phủ gần như không có gì. Chỉ lộ ra khi phá
   `customer` mà test vẫn xanh.
2. Bài đo hành vi dùng helper song song sẵn có, nhưng helper đó không nhận
   header nên không mang token: cả 8 request trả **401**, không cái nào
   chạm tới handler.

Cả hai giờ có hàng rào: test IN RA số module đã kiểm và fail nếu < 3; bài
hành vi khẳng định có ít nhất một request qua được xác thực.


### 2.17 `AuthContext.SellerIDs[0]` — quyết định HOÃN `[04/09]`

Năm module lấy cứng phần tử đầu: `payment` · `marketplace` · `fulfillment`
· `inventory` · `returns`.

**Hệ quả:** một tài khoản được cấp quyền ở HAI gian hàng chỉ tác động được
lên gian hàng được cấp SỚM NHẤT (`ORDER BY granted_at`), và không có cách
nào chọn gian hàng còn lại. Không có lỗi nào báo — mọi request đều thành
công, chỉ là lên nhầm gian hàng.

**Đã quyết (04/09): GHI LẠI, CHƯA SỬA.** Dữ liệu hiện tại không có tài
khoản nào thuộc hai gian hàng; grant rác duy nhất đã dọn khi làm PH-17.

**Rủi ro đã chấp nhận:** lỗi vẫn nằm đó và sẽ nổ đúng lúc có người dùng
thật đầu tiên — tức lúc một nhà bán mở gian hàng thứ hai, và họ sẽ thấy
thao tác của mình rơi vào gian hàng cũ.

**Khi làm, hướng đã cân nhắc:** header `X-Seller-Id` nêu rõ gian hàng đang
thao tác; server kiểm nó nằm trong `SellerIDs`; thiếu header mà chỉ có một
gian hàng thì dùng luôn, có từ hai thì trả 400. Đó là thay đổi hợp đồng
API nên cần quyết có ý thức, không làm kèm.


### 2.18 Tràn số trong phép chia tiền `[XONG 04/09]`

`money.Allocate` nhân `amount * r` bằng int64. Chia **20 tỷ** theo tỷ lệ
19 tỷ : 1 tỷ cho tích 3,8e20 — vượt trần int64 (9,22e18).

**Kết quả: 9,78 tỷ / 10,22 tỷ thay vì 19 tỷ / 1 tỷ.** Gần 50/50 thay vì
95/5.

**Vì sao không ai thấy:** TỔNG vẫn đúng 20 tỷ, vì phần dư được rải bù. Bài
test hiển nhiên nhất cho phép chia tiền — "tổng các phần bằng tổng ban
đầu" — VẪN XANH trong khi tiền chia sai gần gấp đôi.

**Hậu quả thật:** `promotion.AllocateToLines` chia giảm giá xuống từng dòng
hàng, và con số đó là căn cứ hoàn tiền khi khách trả MỘT món. Chia sai
nghĩa là hoàn sai — đúng mối nguy mà module returns đã dựng hàng rào
`ErrDiscountNotAllocated` để tránh, nhưng hàng rào đó chỉ chặn trường hợp
KHÔNG phân bổ, không chặn phân bổ SAI.

**Ở tỷ lệ khác thì tệ hơn:** tràn làm `share` ÂM, `allocated` âm khổng lồ,
phần dư thành ~9e18, và vòng rải phần dư chạy tới chừng ấy lần — tiến
trình TREO. Một request treo giữ luôn kết nối database của nó, nên vài
request như vậy đủ cạn pool và kéo sập API.

**Sửa:** nhân 128 bit (`bits.Mul64` + `bits.Div64`) rồi mới chia. Thương
chắc chắn vừa 64 bit vì `r <= totalRatio`. Kèm kiểm tràn khi CỘNG tổng tỷ
lệ — mười dòng mỗi dòng 2 tỷ là đủ vượt trần, và sau khi tràn thì
`totalRatio` âm.

Tìm ra bằng cách rà từng lớp lỗi sau khi bộ test đã xanh — không bài test
nào của dự án chạm tới vùng số này.


### 2.19 Số lượng vượt sức chứa cột trả 500 `[XONG 04/09]`

Cột `quantity_*` là `INT` của PostgreSQL — 32 bit, trần 2.147.483.647. Go
dùng `int` 64 bit trên máy chủ thật, nên giá trị lớn hơn **đi qua hết mọi
kiểm tra ở tầng ứng dụng** rồi mới hỏng ở câu lệnh ghi.

Người kiểm kê gõ thừa vài số 0 nhận về "Đã có lỗi xảy ra" (500) thay vì
một lời nhắc sửa. Họ đi báo sự cố, còn giám sát đếm nó vào tỷ lệ lỗi máy
chủ — che mất lỗi thật.

Cùng lớp với lỗi `limit` không có trần ở mục trước: **ràng buộc tồn tại ở
tầng dữ liệu nhưng không được nói ra ở tầng nhận đầu vào.**

Hàng rào đặt ở DOMAIN (`Quantities`), không ở handler: mọi đường ghi —
quản trị viên kiểm kê, nhà bán kiểm kê, và đường thêm sau — đều đi qua đó.
Đặt ở handler thì đường thứ hai phải nhớ tự chặn.

**Cập nhật 04/09:** đã tách thành HAI trần theo quyết định của người dùng.

```text
MaxStorable       2.147.483.647   sự thật về cột INT, không sửa được
trần nghiệp vụ     10.000.000   mặc định, SỬA ĐƯỢC từ giao diện quản trị
```

Trần nghiệp vụ thấp hơn hẳn có chủ ý: 10 triệu đơn vị cho một SKU tại một
kho là con số không kho thời trang nào chạm tới, nên vượt nó gần như chắc
chắn là gõ thừa số 0 — bắt ngay lúc nhập rẻ hơn nhiều so với để một con số
vô lý nằm trong kho và làm sai mọi báo cáo tồn.

Nâng được khi có mặt hàng đếm bằng đơn vị nhỏ (chỉ, cúc, hạt cườm), nhưng
KHÔNG bao giờ vượt được trần lưu trữ — cưỡng chế ở hai nơi độc lập.


### 2.20 Mã tiền tệ chữ thường làm giá hiện SAI 100 LẦN `[XONG 04/09]`

Chuỗi lỗi đi thông suốt từ backend tới màn hình khách:

```text
money.Currency.valid()   chỉ kiểm len == 3  →  "vnd" hợp lệ
cột currency             CHAR(3), không CHECK chữ hoa  →  lưu được
giao diện                currency === "VND"  →  "vnd" KHÔNG khớp
                         →  chia số tiền cho 100
```

**250.000 ₫ hiện thành 2.500 ₫** — và vẫn kèm ký hiệu ₫ nên trông hoàn
toàn hợp lệ. Không có lỗi nào, không có cảnh báo nào.

Mã hỏng hơn (`""`, `"€$¥"`) làm `Intl.NumberFormat` NÉM RangeError, và một
lỗi ném lúc render làm TRẮNG cả trang thay vì hiện một ô sai.

**Sửa hai đầu, có chủ ý:**

- gốc: `money.New` chuẩn hóa chữ hoa (che cả đường ĐỌC LẠI, vì kho lưu trữ
  dựng Money bằng hàm này), và `valid()` đòi đúng ba chữ cái A–Z
- giao diện: so sánh sau khi chuẩn hóa, và bọc `try/catch` — giao diện
  không được hiện sai GIÁ dù nhận vào cái gì

Ba app có ba bản `money()` riêng; bài test chạy CẢ BA qua cùng bộ dữ liệu.
Sửa một bản mà quên hai bản kia là lỗi rất dễ mắc và không lộ ra ở đâu
khác — phá để kiểm xác nhận: phá storefront thì admin và seller vẫn xanh.

### 2.21 `npm test` chạy KHÔNG bài nào `[XONG 04/09]`

Script gốc là `npm run test --workspaces --if-present`, mà KHÔNG workspace
nào có script `test`. Lệnh chạy xong, thoát 0, không chạy bài nào.

Mười bài đơn vị có thật nhưng chỉ tới được bằng `npx playwright test
--project=unit`. Ai chạy lệnh chuẩn — người mới, hay CI sau này — nhận
xanh với 0 bài.

Sửa: nối thẳng `playwright test --project=unit` vào script `test`. Phần
e2e vẫn tách riêng vì nó cần storefront chạy ở cổng 3001.

Kiểm chứng bằng cách thêm một bài cố tình hỏng: `npm test` thoát 1.


### 2.22 Trang thanh toán tự mâu thuẫn về thời gian `[XONG 05/09]`

Hai chỗ cùng suy ra một sự thật, bằng hai phép tính riêng:

```text
trang    new Date(expires_at).getTime() - now  →  msLeft <= 0
format   countdown(expires_at)                 →  "00:00"
```

`expires_at` hỏng hoặc thiếu làm `msLeft` thành **NaN**, mà `NaN <= 0` là
**false** — nên trang coi phiên CHƯA hết hạn và mở hết nút, trong khi đồng
hồ hiện **"00:00"**.

Khách đọc "Hàng được giữ cho bạn trong 00:00" rồi vẫn bấm tiếp được, và
không biết tin cái nào.

**Sửa ở gốc, không vá triệu chứng:** thêm `msRemaining()` trả `number | null`
làm nguồn DUY NHẤT; cả đồng hồ, cờ hết hạn và lớp "sắp hết giờ" cùng đọc
nó. Hai chỗ tự tính riêng thì chúng bất đồng được — và đã bất đồng.

`null` KHÁC 0 có chủ ý: không biết thì bên gọi tự quyết, chứ không bị ép
coi là đã hết hạn. Trả 0 sẽ KHÓA hết nút vì một mốc thời gian không đọc
được, chứ không phải vì phiên thật sự hết.

### 2.23 Quy tắc đếm món trong giỏ chưa có gì ghim `[XONG 05/09]`

"Đếm DÒNG chứ không cộng số lượng" là quyết định sản phẩm — `3` nghĩa là
ba món KHÁC nhau, không phải ba cái cùng một áo.

Nó chỉ nằm trong một chú thích. Một lần "sửa cho đúng hơn" là đủ để nó
biến mất, và không gì báo.

Đã ghim bằng test, kèm hàng rào cho giỏ rỗng: badge nằm ở thanh điều hướng
nên hiện trên MỌI trang — một lỗi ném ở đó làm trắng toàn bộ ứng dụng, chứ
không riêng trang giỏ hàng.


### 2.24 Giỏ hàng: phản hồi cũ ghi đè phản hồi mới `[XONG 05/09]`

`ShopProvider.run()` gọi `setCart(await fn())` không có gì bảo đảm thứ tự.

Kịch bản rất thường: trang vừa tải nên `GET /cart` chạy chậm; khách bấm
"Thêm vào giỏ"; lời gọi thêm xong TRƯỚC; rồi `GET /cart` cũ về sau và ghi
đè bằng giỏ CHƯA có món vừa thêm.

Khách thấy món mình vừa thêm biến mất dù máy chủ đã ghi nhận. Họ bấm thêm
lần nữa — và giờ có **hai** món trong giỏ.

Đúng hình dạng lỗi "đọc-rồi-ghi" ở backend, chỉ khác là cuộc đua nằm giữa
hai phản hồi MẠNG chứ không phải hai giao dịch database.

**Sửa:** `RequestSequence` — chỉ nhận kết quả của lượt mới nhất. Tách khỏi
component có chủ ý: quy tắc là logic thuần, kiểm được không cần dựng cây
React.

#### Khoảng trống còn lại, và vì sao

Phá để kiểm cho thấy: gỡ quy tắc khỏi `run()` thì **không test đơn vị nào
đỏ** — đơn vị được kiểm, nhưng VIỆC DÙNG nó thì không.

Lấp đúng khoảng đó cần render `ShopProvider` bằng React. Đã thử: thêm
`@testing-library/react` + `jsdom` và dựng môi trường DOM, nhưng bộ chạy
Playwright BIẾN ĐỔI JSX trong `.tsx` sang định dạng component-testing của
nó, nên `ShopProvider` trả về một object `{__pw_type, …}` chứ không phải
React element. Hỏng ngay ở lời gọi `render` đầu tiên.

Đã gỡ ba phụ thuộc đó ra — giữ lại mà không dùng được thì chỉ là nợ.

Bù tạm bằng một bài QUÉT MÃ NGUỒN: `run()` phải có hai chỗ bỏ lượt cũ (một
cho đường thành công, một cho đường lỗi). Yếu hơn hẳn — nó thấy đoạn mã có
mặt, không thấy nó chạy đúng — nhưng bắt được kiểu hỏng thực tế nhất: ai
đó dọn `run()` và bỏ mất hai dòng kiểm.

**Cần quyết:** muốn kiểm HÀNH VI của component thì phải chọn một bộ chạy
render được React — `vitest + jsdom`, hoặc Playwright component testing.
Cả hai đều đi ngược ghi chú trong `playwright.config.ts` ("một bộ chạy ít
hơn là một cấu hình ít hơn để lệch nhau"), nên đó là quyết định có ý thức,
không phải việc làm kèm.


### 2.9 Audit authorization (PH-9, PH-10)

Đã có, kiểm ở tầng domain/application chứ không phải ở HTTP:

```text
✅ Order.ViewableBy        đơn ĐÃ CÓ CHỦ thì chỉ chủ mở được
✅ Address.BelongsTo       địa chỉ của khách khác không đọc được
✅ Wishlist.BelongsTo
✅ FulfillmentOrder.BelongsTo   + WHERE seller_id ở SQL (phòng vệ hai lớp)
✅ marketplace.OwnedOffer  trả ErrNotFound khi không sở hữu, không phải 403
✅ inventory.FindOwnedItem lọc theo chủ sở hữu
```

Còn phải rà:

```text
✅ một bảng liệt kê MỌI resource × MỌI vai trò `[XONG 30/08]`
   `internal/app/api_permission_matrix_test.go` — 175 cặp (đường × vai trò).
   Bài sẵn có chỉ thử MỘT vai trò sai (CUSTOMER) nên bắt được "quên bọc
   RequireRole" mà KHÔNG bắt được "bọc NHẦM vai trò" — lỗi nguy hiểm hơn:
   route sổ cái bọc `OPS_MERCHANDISING` vẫn chặn khách, vẫn xanh mọi test,
   trong khi nhân viên hàng hóa đọc được sổ cái. Kèm bài phủ bắt buộc mọi
   đường mới phải có nhóm trong ma trận.
✅ rate limit cho ĐĂNG NHẬP `[XONG 30/08]`
   `httpserver.RateLimitFailures` + `internal/app/api_login_limit_test.go`.
   Rà lại mới thấy mô hình đe dọa ban đầu ghi sai: khóa theo TÀI KHOẢN
   (`identity.MaxFailedAttempts` = 5, khóa 15 phút) ĐÃ chặn việc dò mật khẩu
   một tài khoản. Lỗ thật còn hở là RẢI MẬT KHẨU — một mật khẩu phổ biến thử
   lên hàng nghìn email, mỗi email sai đúng một lần nên không tài khoản nào
   bị khóa. Chỉ nhìn từ phía đường mạng mới thấy.
   Chỉ đếm lượt THẤT BẠI: đếm mọi lượt thì một văn phòng sau NAT dùng chung
   tự khóa chính mình, và hỏng kiểu đó không ai thấy — log sạch, kẻ tấn công
   vẫn bị chặn, chỉ khách thật lặng lẽ bỏ đi.
   Chưa làm: TRA ĐƠN VÃNG LAI — endpoint này chưa tồn tại (`GET
   /api/v1/orders/{id}` nằm sau xác thực). Khi nào có thì phải kèm giới hạn.
⬜ bộ đếm rate limit nằm trong bộ nhớ (P3-16) — N bản sao = N lần hạn mức
✅ test khẳng định response công khai KHÔNG chứa dữ liệu nội bộ `[XONG 30/08]`
   `internal/app/api_data_leak_test.go` — HAI lớp độc lập trên 8 đường công khai:
   danh sách ĐEN tên trường (duyệt đệ quy, bắt cả object lồng), và MỒI theo
   GIÁ TRỊ (nạp chuỗi độc nhất vào cột nội bộ rồi tìm trong phản hồi).
   Lớp hai kiếm được chỗ đứng: phá bằng cách trả `legal_name` dưới tên
   `display_ref` thì danh sách đen XANH, chỉ mồi bắt được.
```

Nguyên tắc đã áp và cần giữ: **không suy quyền từ id hay số điện thoại**.
`Order.ViewableBy` từng sai đúng chỗ này — đơn của khách đã đăng ký mở
được bằng số điện thoại.

### 2.10 Chuỗi hợp đồng API (PH-12)

`npm run types:check` sinh lại TypeScript rồi `git diff --exit-code`, nên
đặc tả và kiểu luôn khớp. Nhưng nó KHÔNG bắt được đặc tả lệch với Go —
lớp lỗi đã xảy ra bốn lần và mỗi lần một cách:

```text
availability   đặc tả khai, Go không trả  → nút mua khóa vĩnh viễn
seller/hex/size đặc tả khai object, Go trả chuỗi → chặn lúc biên dịch
updateInventory đặc tả PATCH, Go đăng ký PUT     → client sinh ra ăn 405
updated_at     đặc tả khai, Go không trả  → không ai phát hiện
```

Ba trong bốn lọt qua TypeScript vì trường không `required`.

**Đã có bước kiểm đặc tả ↔ response THẬT** (`api_contract_test.go`), và nó
tìm ra ngay lỗi thứ NĂM — lỗi nặng nhất trong nhóm:

```text
price_from   đặc tả khai BẮT BUỘC trên ProductSummary
             API chưa bao giờ trả
             → cửa hàng hiện dấu gạch thay cho giá, nhiều tuần
```

Lần này TypeScript không những không bắt được mà còn CHE ĐI: vì đặc tả khai
`required`, kiểu sinh ra là non-optional, nên `money(p.price_from)` biên
dịch sạch. Trang render `—` và không ai thấy gì bất thường.

**Cách sửa là một quyết định thiết kế, không phải thêm trường.** Giá thuộc
về OFFER, và `product` cùng tầng với `marketplace` nên không gọi được.
Nhồi giá vào danh mục sẽ bắt mọi lời gọi sản phẩm kéo theo truy vấn giá,
kể cả trang quản trị nơi không hiển thị giá bán.

Thêm `GET /api/v1/offers/buy-box?product_ids=` — tra theo LÔ, lấy từ BUY
BOX nên là giá khách THẬT SỰ mua được (offer hết hàng và nhà bán bị đình
chỉ đã bị loại). Sản phẩm không có offer bán được thì VẮNG MẶT, không trả
giá 0 vì 0 hiển thị ra là "miễn phí".

`price_from` và `compare_at_price` bị GỠ HẲN khỏi `ProductSummary` chứ
không chỉ bỏ `required`: để nguyên dưới dạng tùy chọn là giữ lại lời hứa
mà API không giữ, chỉ nhỏ hơn. Gỡ xong TypeScript báo đúng ba chỗ dùng.

### 2.12 PH — Hiệu năng và đồng thời (SAU khi E2E ổn định)

Xếp sau có chủ ý: đo hiệu năng của một hệ thống chưa chứng minh được tính
đúng là đo sai thứ. Chi tiết chiến lược ở [scale.md](scale.md).

| # | Việc | Trạng thái |
|---|---|---|
| PH-15 | Load test đường thanh toán | ✅ tìm ra lỗi thật: 9% lượt mua bị từ chối khi kho đầy — xem load-testing.md mục 2 |
| PH-16 | Giữ hàng đồng thời · đặt đơn đồng thời | ✅ 1000 đơn/200 luồng, 0 lỗi — load-testing.md mục 2 |
| PH-17 | Nhà bán cập nhật tồn kho đồng thời | ✅ nhà bán KHÔNG phải nguyên nhân; trần 1 dòng ~1000 lượt/giây — load-testing.md mục 4 |
| PH-18 | Tranh chấp database · connection pool | ✅ đo được: pool cạn liên tục nhưng 0 lượt bỏ cuộc — load-testing.md mục 3 |
| PH-19 | Thông lượng outbox · số worker chạy song song · bão thử lại | ✅ 20 → 2619 event/giây; phục hồi 7,5 phút → 8 giây — load-testing.md mục 5 |

**Bất biến phải chứng minh được, không phải mong đợi:** `[XONG 06/09]`

```text
available >= 0   luôn đúng
KHÔNG oversell   dưới thanh toán đồng thời
```

Nay có ĐỦ hai nửa:

| Bài | Chứng minh tới đâu |
|---|---|
| `TestTenBuyersRacingForFiveUnitsLeaveExactlyFiveHolders` | `Reserve` an toàn với hai giao dịch PostgreSQL song song |
| `TestMuoiKhachTranhBaMonKhongAiMuaQua` | `StartCheckout` an toàn — đúng 3/10 khách giữ được |
| **`TestHoanTatDongThoiKhongSinhHangTuKhongKhi`** | **cả chuỗi**: hoàn tất → đơn → outbox → Reserved→Committed |
| **`TestVetOutboxHaiLanKhongTruKhoHaiLan`** | phát lại event KHÔNG trừ kho lần hai |

**Bất biến kiểm ở hai bài mới là BẢO TOÀN, không chỉ "không âm":**

```text
available + reserved + committed  ==  số hàng đã nhập
```

Mạnh hơn hẳn `available >= 0`. Kho âm là lỗi tự lộ ra; hàng BỐC HƠI hay
SINH THÊM mà ba con số vẫn dương thì không có gì báo, và nó chỉ hiện ra ở
lần kiểm kê thật — nhiều tuần sau.

**Ba lần phá, và một lần bị NUỐT — đáng ghi:**

```text
commit HAI LẦN mỗi reservation   → VẪN XANH
bỏ hẳn bước commit               → đỏ: "đã cam kết 0, cần 3"
commit mà KHÔNG trừ reserved     → đỏ: "= 6, chỉ nhập 3 — SINH RA TỪ KHÔNG KHÍ"
```

Dòng đầu không phải lỗ hổng của bài test: lần commit thứ hai trả
`ErrReservationNotActive` và handler coi đó là kết quả MONG MUỐN của một
event phát lại — chỗ đó đã idempotent sẵn, nên phá nó không tạo ra hành vi
sai để mà bắt. Ghi lại vì nó dễ dẫn tới kết luận sai theo cả hai chiều.

Đây là kịch bản **"thanh toán đồng thời"** trong điều kiện kết thúc phase
(mục 2).

### 2.13 PH — Observability (SAU khi E2E ổn định)

Thiết kế đã có ở [observability.md](../09-operations/observability.md);
đây là phần TRIỂN KHAI.

| # | Việc | Trạng thái |
|---|---|---|
| PH-20 | Log có cấu trúc | ✅ `slog` + `platform/logger` |
| PH-21 | Request ID | ✅ có ở mọi request và mọi lỗi |
| PH-22 | **Correlation ID xuyên tiến trình** | ✅ mặc định ở outbox + kế thừa qua bên nhận |
| PH-23 | **Metrics** | ✅ Prometheus, `/metrics` ở cả API và worker |
| PH-24 | Độ trễ · tỷ lệ lỗi | ✅ histogram theo mẫu route và mã trạng thái |
| PH-25 | Metrics database (pool, thời gian truy vấn) | ✅ pool + thời gian truy vấn, 5 cảnh báo |
| PH-26 | Metrics outbox (tồn đọng, độ trễ, số lần thử lại) | ✅ 3 gauge + đếm thất bại theo bên nhận |
| PH-30 | **Worker chết thì chỉ số outbox đứng yên** | ✅ nhịp tim + độ trễ job + đếm lỗi job |
| PH-27 | Đếm thất bại nghiệp vụ | ✅ payment và fulfillment đã nối, có test đọc registry thật |

**PH-26 và PH-27 quan trọng hơn vẻ ngoài của chúng.** Outbox tồn đọng là
triệu chứng SỚM của gần như mọi sự cố ở kiến trúc này: worker chết, event
kẹt, tồn kho không chuyển Reserved → Committed, và tiến trình dọn có thể
nhả hàng của một đơn đã thanh toán. Hiện không có gì báo động chuyện đó.

### 2.14 P0 cũ — đã xong, giữ lại làm lịch sử

| # | Việc | Trạng thái |
|---|---|---|
| P0-1 | Middleware xác thực (`Auth`, `RequireRole`) | ✅ xong |
| P0-2 | Middleware `RequireIdempotencyKey` | ✅ xong |
| P0-3 | Phát hành access token (`platform/token`) | ✅ xong |
| P0-4 | Endpoint đăng nhập/làm mới/đăng xuất + `/admin/me` | ✅ xong |
| P0-5 | Audit log (`platform/audit`) + endpoint đọc | ✅ xong |
| P0-6 | **Ranh giới giao dịch cho thao tác ghi + audit** | ✅ xong |
| P0-7 | Tách wiring khỏi `cmd/api/main.go` | ✅ xong (26/08) — sang `internal/app`, KHÔNG phải `platform/bootstrap` |

### P0-6 — đã xong, và mô tả ban đầu đã SAI

Mô tả cũ giả định handler sẽ mở giao dịch. **Sai.** Khi triển khai mới thấy
codebase đã có mẫu riêng, dùng ở `cart` và `checkout`:

```text
domain           TxFunc func(ctx) error
                 SaveWithAudit(ctx, entity, fn TxFunc) error
                        ↓
infrastructure   mở tx → ghi entity → fn(ctx mang tx) → commit
                 defer Rollback bắt mọi đường thoát
                        ↓
application       định nghĩa PORT (AuditRecorder), không biết database
                        ↓
module root       adapter: TxFrom(ctx) → audit.WriteSensitive(ctx, tx, ...)
```

**Repository sở hữu giao dịch, không phải handler.** Handler chỉ gọi use
case. Đây là mẫu tốt hơn: tầng interfaces không cần biết database tồn tại.

Đã áp mẫu này cho `seller` và chứng minh bằng endpoint thật
(`POST /api/v1/admin/sellers/{id}/suspend`) thay vì dựng một trừu tượng hóa
chưa ai dùng.

**Kiểm chứng bằng cách phá code** — test fail đúng chỗ:

| Bất biến bị phá | Test bắt được |
|---|---|
| `SaveWithAudit` bỏ qua lỗi của `fn` | `TestDinhChiThatBaiKhongDeLaiTrangThaiNuaVoi` |
| Adapter cho phép ghi vết ngoài giao dịch | `TestGhiVetNgoaiGiaoDichBiTuChoi` |

**Kiểm chứng trên server thật:** lý do rác → 400, và seller **vẫn ACTIVE**,
audit **vẫn rỗng**. Không có trạng thái nửa vời.

### Việc còn lại của P0

Chỉ còn P0-7, và nó có điều kiện.

### P0-7 — tách wiring: ĐÃ LÀM (26/08), và đích đến KHÁC bản ghi ban đầu

Chỗ vướng thật đã xuất hiện: PH-3 cần test đi qua HTTP, mà bộ route nằm
trong `package main` nên không có cách nào dựng lại trong test.

**Đích đến ghi ban đầu là `internal/platform/bootstrap`. KHÔNG dùng được:**
quy tắc R3 của archcheck cấm mọi thứ dưới `platform/` import module nghiệp
vụ, và một gốc lắp ghép thì buộc phải import tất cả. Đó là ràng buộc đúng
chứ không phải chỗ cần lách — platform là tầng nền dùng chung; nó biết tới
`order` hay `seller` là thôi trung lập.

Gốc lắp ghép thuộc tầng TRÊN module, nên đích đúng là **`internal/app`**:
không phải platform, không phải module, archcheck không áp ràng buộc nào —
đúng như một gốc lắp ghép cần.

```text
cmd/api/main.go   760 → 87 dòng
internal/app      Build() dựng module · RegisterRoutes() nối route
                  + shopper.go, stock.go (adapter cầu nối) chuyển sang
```

main giờ chỉ còn: đọc cấu hình, mở log, mở database, bắt tín hiệu dừng,
chạy server. Ba ràng buộc của P0-7 giữ nguyên — không DI framework, không
trừu tượng hóa thừa, vẫn `New(Config)` tường minh.

Kiểm chứng trên server thật sau khi tách: mọi lớp đường dẫn hành xử y hệt
— công khai 200, admin có token 200, admin không token 401, thiếu
`Idempotency-Key` 400.

### Bản ghi gốc — giữ lại để đối chiếu

Số đo hiện tại (15/08/2026):

```text
cmd/api/main.go       479 dòng
func run()            340 dòng
module được wiring     14
```

P1 sẽ thêm khoảng 10 lần đăng ký route module nữa vào chính hàm này. Làm
việc tách **sau** P1 nghĩa là sửa wiring hai lần.

Nếu làm, giữ đúng ba ràng buộc:

```text
cmd/api/main.go  →  internal/platform/bootstrap  →  Modules

✗ KHÔNG dùng DI framework chỉ để giải quyết wiring
✗ KHÔNG tạo trừu tượng hóa không cần thiết
✓ Dependency injection tường minh, giữ mẫu New(Config)
```

Đây là **tái cấu trúc, không phải tính năng** — không tự làm nếu chưa thấy
vướng thật. Ghi ở đây để quyết định có ý thức, không phải để mặc định làm.

---

## 3. P1 — Core MVP (21 operation còn lại + 1 mới)

Thứ tự bám theo luồng thương mại, không theo module. Mỗi nhóm chỉ bắt đầu
khi nhóm trước chạy được end-to-end.

### P1.1 — Storefront đọc ✅ (2/2 xong)

| Operation | Module | Ghi chú |
|---|---|---|
| `listProductOffers` | marketplace | Buy box tính RIÊNG cho từng SKU |
| `search` | product | Ghi `search_no_result` qua event |

**Quy tắc hiển thị offer** (`domain.Status.IsVisibleToCustomer`): hết hàng
**vẫn hiện**, chỉ `is_sellable: false` — khách cần biết sản phẩm CÓ tổ hợp
màu/size đó để đăng ký nhận thông báo. Ẩn đi thì họ tưởng nền tảng không
bán, và nhu cầu đó không bao giờ được ghi nhận. DRAFT/SUSPENDED/ARCHIVED
thì ẩn.

**Tín hiệu nhu cầu đã chạy end-to-end:**

```text
search không ra kết quả  →  event search.no_result  →  outbox
                         →  worker  →  demand_signal (SEARCH_NO_RESULT)
```

Kiểm chứng trên hệ thống thật: tìm "ao-len-cashmere-co-lo-mua-dong-2027" →
`demand_signal` có đúng từ khóa đó. Đây là **P2-1 phần thứ nhất**.

Dùng event chứ không gọi đồng bộ: "khách tìm không ra kết quả" là sự việc
ĐÃ XẢY RA, và kết quả tìm kiếm không phụ thuộc việc ghi tín hiệu có thành
công hay không (ADR-0006 phần 3). Ghi hỏng KHÔNG làm hỏng tìm kiếm.

### P1.2 — Tài khoản khách (6 operation) — ✅ XONG

`getMyProfile` · `updateMyProfile` · `listMyAddresses` · `addMyAddress` ·
`getMyWishlist` · `addWishlistItem` — module `customer`.

**Mọi endpoint ở đây BẮT BUỘC đăng nhập** — khác hẳn cart và checkout, vốn
phải chạy được cho khách vãng lai. Hồ sơ và sổ địa chỉ không có nghĩa gì nếu
không có tài khoản, và cho khách vãng lai đi qua nghĩa là mọi request ẩn
danh cùng trỏ vào một hồ sơ "định danh rỗng".

**KHÔNG đổi được email qua `updateMyProfile`.** Đổi email là đổi DANH TÍNH,
cần xác minh quyền sở hữu địa chỉ mới — cho đi qua là mở đường chiếm tài
khoản người khác. `DisallowUnknownFields` biến việc này thành `400` thay vì
bỏ qua im lặng.

**Hai khoảng lệch với đặc tả, đã sửa đặc tả:**

1. **`preferences` chưa trả về.** Số đo cơ thể là dữ liệu nhạy cảm, và yêu
   cầu của chính lược đồ là "mã hóa khi lưu". Module chưa có chỗ lưu đã mã
   hóa; lưu dạng thô sẽ VI PHẠM đúng yêu cầu đó. Thiếu một trường tùy chọn
   thì giao diện chịu được, lưu sai cách thì không sửa ngược được. → **P3-14**.

2. **`getMyWishlist` trả `product_id`, không trả `ProductSummary`.** Tên,
   ảnh, giá thuộc module `product`, mà `customer` nằm CÙNG TẦNG với nó — mũi
   tên phụ thuộc chỉ đi từ trên xuống. Trang gọi `listProducts` MỘT lần cho
   cả danh sách; đó cũng là cách ít truy vấn hơn.

Thêm cột `wishlist_item.notify_when_available` (migration 000023): đặc tả
cho khách bật cờ này, nhận rồi vứt đi thì nút bấm là nút giả — và nền tảng
mất thước đo nhu cầu KHÔNG ĐƯỢC ĐÁP ỨNG.

### P1.3 — Giỏ hàng và thanh toán (10 operation) — ✅ XONG

`getCart` · `addCartItem` · `updateCartItem` · `removeCartItem` ·
`startCheckout` · `getCheckout` · `setCheckoutShippingAddress` ·
`setCheckoutShippingMethod` · `applyCheckoutCoupon` · `completeCheckout`

**Ràng buộc bắt buộc:** giữ tồn kho là **đồng bộ** (`inventory.Reserve()`),
không phải event — phải biết còn hàng mới cho đặt.

**Danh tính người mua** dùng `httpserver.Shopper` chứ không phải
`AuthContext`: khách VÃNG LAI phải mua được. Chuỗi middleware là
`OptionalAuth → ResolveShopper`, nối ở `cmd/api/shopper.go`.

**Ba khoảng trống đã biết, ghi ở đây thay vì giấu:**

1. **Phí vận chuyển** — ĐÃ SỬA phần số nguồn (P3-8, 06/09): phí nay đến từ
   `fulfillment.EstimateShipping()` và tính theo TỪNG nguồn hàng. Vẫn chưa
   theo khoảng cách hay khối lượng, vì cả hai thiếu DỮ LIỆU (kho không có
   địa chỉ, dòng checkout không mang gram) — xem P3-8.
2. **`payment_method` được kiểm tra rồi BỎ QUA** — ĐÃ SỬA (P3-9 + PH-36,
   06/09). Đơn lưu lựa chọn của khách, và đơn TRẢ TRƯỚC nay có
   `payment_intent` để webhook thanh toán đối chiếu vào; thu tiền thành
   công thì đơn chuyển `PAID`. Còn thiếu adapter PSP thật và job đối chiếu
   định kỳ — xem PH-36.
3. **`offerLookup` (cart/lookup.go) chưa có test.** Nó gọi bốn module thật
   nên cần cả bốn để kiểm chứng. Đây là tình trạng có từ trước, không phải
   mới. Xem P3-10.

### P1.4 — Đơn hàng (4 operation) — ✅ XONG

`listMyOrders` · `placeOrder` · `getOrder` · `cancelOrder`

`placeOrder` bắt buộc `Idempotency-Key` — đã có ràng buộc UNIQUE ở database.

**`placeOrder` do module `checkout` phục vụ, không phải `order`.** Request
nhận `checkout_id` nên phải đọc phiên thanh toán, và `order` không được gọi
`checkout` (checkout đã phụ thuộc order — ADR-0007). Đường dẫn thuộc khái
niệm "đơn hàng", nhưng NĂNG LỰC thuộc checkout; route đi theo năng lực.

**Quyền xem đơn** có hai đường, không hơn:

```text
Đã đăng nhập  → customer_id phải TRÙNG
Vãng lai      → X-Guest-Phone phải TRÙNG số trên đơn
```

"Không phải đơn của bạn" trả **404 chứ không phải 403**: mã hiển thị của đơn
tăng dần (`FC-2026-08-001234`), nên hai mã khác nhau cho "có thật" và "không
có" sẽ đếm được chính xác số đơn nền tảng bán mỗi tháng.

**Ba khoảng trống đã biết:**

1. **`shipments` KHÔNG có trong response chi tiết đơn.** Dữ liệu lô giao
   thuộc `fulfillment`, mà `order` không được gọi (R5). Đã sửa đặc tả: bỏ
   `shipments` khỏi danh sách bắt buộc và thêm `lines`. Endpoint lô giao cho
   khách CHƯA TỒN TẠI — xem P1.8.
2. **`refund` KHÔNG có trong response hủy đơn.** Số tiền hoàn thuộc
   `payment`. Đoán một con số tệ hơn không trả gì: khách đọc "hoàn trong 3
   ngày" rồi chờ, trong khi không gì cam kết con số đó.
3. **Lọc `status` và phân trang đều đã vào truy vấn** — xem P3-11, P3-12.

### P1.5 — Seller Center (11/11 xong) `[XONG 04/09]`

**Đã xong: `listMyOffers` · `createOffer` · `updateOffer` ·
`updateInventory` · `listMyFulfillmentOrders` · `getMyFulfillmentOrder` ·
`shipFulfillmentOrder`** — mở khóa **luồng 2 VÀ luồng 6**, hai trong bảy
tiêu chí nghiệm thu MVP. Trước đó seller không đăng bán được gì (mọi offer
đều do seed tạo) và đơn hàng nằm `PENDING` vĩnh viễn.

Luồng 2 kiểm chứng khép kín trên hệ thống thật:

```text
seller lưu trữ offer cũ → tạo offer mới 390.000đ kèm nhập kho 25
→ hàng vào KHO RIÊNG của seller, chủ sở hữu là seller (không phải nền tảng)
→ kiểm kê lại còn 40 → nhật ký ghi ADJUST 15 kèm lý do
→ khách thấy offer mới ở trang sản phẩm
```

#### Kiểm kê nhận con số TUYỆT ĐỐI, và phép trừ nằm TRONG vòng thử lại

Đặc tả nhận `quantity_available` tuyệt đối, còn `inventory.Adjust` nhận
chênh lệch. Tính chênh lệch ở tầng gọi rồi mới ghi là **đọc-rồi-ghi ngoài
vòng khóa lạc quan** — đúng lỗi vừa sửa ở bộ đếm khuyến mãi. Giữa hai bước,
một khách đặt hàng làm số khả dụng đổi, và chênh lệch cũ áp lên số mới cho
ra con số KHÔNG PHẢI cái seller đã đếm.

Đã thêm `inventory.SetAvailable`: phép trừ nằm bên trong vòng thử lại, nên
xung đột làm đọc lại và tính lại.

Kiểm kê ĐÚNG BẰNG số hiện tại thì **không ghi nhật ký** — một dòng "điều
chỉnh 0 đơn vị" làm loãng thứ người ta đọc khi đi tìm hàng thất lạc.

#### `initial_inventory` là bắt buộc, không phải tùy chọn

Seller tạo offer mà không nhập kho thì offer HẾT HÀNG từ giây đầu tiên, và
họ không có đường nào để nhập: `updateInventory` chỉ SỬA bản ghi đã có.

Cổng `InventoryPort` của marketplace CHỈ ĐỌC và giữ nguyên như vậy — module
này không giành lấy quyền tạo tồn kho. Thay vào đó tầng HTTP khai báo một
cổng ghi riêng, `cmd/api` nối với inventory (cùng mẫu với `TokenVerifier`).

Nhập kho thất bại KHÔNG hủy offer: offer đã tồn tại và hợp lệ, chỉ là chưa
có hàng. Hủy nó để "sạch sẽ" là vứt đi thứ seller vừa tạo thành công.

#### Quyền sở hữu offer: quy tắc chuyển xuống tầng application

Ban đầu tôi để nó ở handler. Sai — nó được hỏi từ MỌI đường ghi của seller
(đổi giá, đưa lên bán, lưu trữ), và mỗi nơi tự kiểm lại nghĩa là sớm muộn
một nơi quên. Một nơi quên là đủ để bất kỳ ai hạ giá offer đối thủ về 1đ,
mà định danh offer thì LỘ RA ở trang công khai.

Một sai lầm nữa đã sửa: tôi từng gộp `changedBy` (ai sửa — cho vết kiểm
toán) làm khóa phân quyền. Hai khái niệm khác nhau: quản trị viên cũng sửa
giá được. Test cũ đỏ ngay và chỉ ra điều đó.

---

**Ba operation đơn thực hiện** mở khóa **luồng 6**. Trước đó đơn hàng nằm `PENDING` vĩnh viễn vì không
ai thao tác được.

Kiểm chứng khép kín trên hệ thống thật:

```text
đặt đơn → tách thành FC-2026-08-000002-A
seller thấy: "Áo sơ mi linen Oxford · Trắng / M · SL 1 · 490.000đ"
seller bàn giao: VN987654321 / GHN
trạng thái đơn tự tính lại → SHIPPED
khách tra đơn → thấy đúng mã vận đơn
```

#### Seller phải biết NHẶT GÌ — và điều đó cần dữ liệu mới

Đơn thực hiện trước đây chỉ lưu MÃ dòng hàng. Seller mở ra thấy một danh
sách mã. Với thời trang, tên sản phẩm cũng KHÔNG đủ: cùng một chiếc áo có
năm size nằm ở năm ô kệ khác nhau.

Thiếu nó thì seller phải mở đơn hàng gốc — mà quy tắc bảo mật KHÔNG cho họ
xem đơn gốc (họ sẽ thấy hàng của seller khác, email khách, tổng tiền đơn).

Đã thêm ảnh chụp thông tin nhặt hàng vào `fulfillment_order_line`
(migration 000024), lấy từ payload event `checkout.completed` — event đã
mang sẵn `product_name`, chỉ chưa mang `variant_description` và `unit_price`.
Đã bổ sung cả hai.

Có CẢ `unit_price` lẫn `line_total` là chủ ý: chia `line_total` cho
`quantity` là phép chia số nguyên và nó làm tròn sai với giá không chia hết.

#### Một nút "bàn giao", nhưng máy trạng thái vẫn nguyên vẹn

Đặc tả cho nhà bán ĐÚNG MỘT hành động, còn domain đòi đi qua
`CONFIRMED → PACKED → HANDED_OVER`. `RecordHandOver` đi hết đường hợp lệ
ngắn nhất thay vì nhảy thẳng — nhảy thẳng sẽ phải nới đồ thị chuyển trạng
thái, và khi đó những bước bảo vệ khác (như "đã đóng gói thì không hủy
được") cũng lỏng theo.

`confirmed_at` và `packed_at` ghi bằng thời điểm bàn giao. Đó là thông tin
tốt nhất ta có, và bỏ trống thì chỉ số hiệu suất không tính được.

#### Ranh giới bảo mật nằm ở HAI lớp

Câu SQL (`WHERE seller_id = $1`) và kiểm tra ở tầng application
(`BelongsTo`). Khi viết test tôi phá riêng lớp application thì test VẪN
XANH — vì câu SQL còn giữ. Phải phá cả hai lớp test mới đỏ. Đó là phòng thủ
nhiều lớp hoạt động đúng như thiết kế.

### P1.10 — Địa chỉ giao trên đơn thực hiện — ✅ XONG

Seller biết **nhặt gì** nhưng không biết **gửi đi đâu**. Đã sửa theo đúng
cách của thông tin nhặt hàng: thêm vào payload event `checkout.completed`,
thêm cột (migration 000025), sao chép xuống TỪNG đơn thực hiện lúc tách.

Sao chép xuống từng đơn chứ không lưu một chỗ: một đơn có hàng từ hai nguồn
thì CẢ HAI seller cùng giao tới một nơi, và mỗi người cần phiếu giao riêng.

**KHÔNG kèm email khách.** Chỉ những trường cần để giao: người nhận, số điện
thoại (gọi trước khi giao) và địa chỉ. Email không giúp giao hàng, và mọi
trường thừa là dữ liệu cá nhân trao cho bên thứ ba không cần tới nó. Đơn
thực hiện vẫn lưu `notify_email` cho module notification, nhưng trường đó
KHÔNG ra tới API của seller — đã kiểm chứng trên response thật.

Phiếu giao hàng đầy đủ, chạy thật:

```text
PHIẾU GIAO HÀNG — FC-2026-08-000004-A
  Gửi tới: Khách FO · +84911222333
           9 Hai Bà Trưng, TP. Hồ Chí Minh
  Nhặt:    Áo sơ mi linen Oxford · Trắng / M · SL 1
  Phải trả seller: 490.000đ
```

**Một bài học vận hành khi kiểm chứng:** lần chạy đầu địa chỉ KHÔNG xuống
đơn thực hiện, dù payload event đã có. Nguyên nhân: một tiến trình worker
CŨ (chạy từ trước khi sửa) vẫn còn sống và xử lý event trước. Khi triển khai
thật, thay đổi payload event đòi hỏi worker phải được triển khai TRƯỚC hoặc
cùng lúc với bên phát — nếu không, event mới đi qua bên nhận cũ và dữ liệu
mới bị bỏ im lặng.

### P1.5 — Seller Center: XONG cả 11 operation `[04/09]`

Bảng cũ ghi "8 operation còn lại" nhưng đã lỗi thời: rà theo route thật
thì 10/11 đã có. Chỉ còn `getMyPerformance`, làm nốt 04/09.

**Ràng buộc bắt buộc:** mọi truy vấn giới hạn theo `AuthContext.SellerIDs`.
Seller không được thấy dữ liệu seller khác dù biết định danh.

#### `getMyPerformance` — đo được HAI trong năm chỉ số, và nói thẳng ra

Đặc tả khai năm chỉ số. Rà dữ liệu thật thì chỉ hai chỉ số tính được:

| Chỉ số | Trạng thái |
|---|---|
| `cancellation_rate` | ✅ từ `fulfillment_order.status` |
| `on_time_shipping_rate` | ✅ từ `shipped_at` vs `created_at` + SLA |
| `return_rate_description` | ❌ cần dữ liệu module returns (tầng khác) |
| `average_rating` | ❌ hệ thống KHÔNG có bảng đánh giá nào |
| `inventory_accuracy` | ❌ chưa thống nhất công thức tính lệch |
| `impact.buy_box_win_rate` | ❌ buy box tính tại chỗ, không lưu lịch sử |

Ba chỉ số thiếu KHÔNG bị bỏ im lặng: chúng nằm trong trường `not_measured`
của response, kèm lý do. Đặc tả nói rõ mục đích của endpoint là tránh "mô
hình chấm điểm hộp đen"; trả hai chỉ số rồi im lặng về ba chỉ số còn lại
tạo ra đúng thứ hộp đen đó, chỉ khác là ở phía người viết API.

`buy_box_win_rate` là chỗ quan trọng nhất phải cưỡng lại: đặc tả đặt nó ở
mục "tác động", nên một con số ước lượng ở đó sẽ dẫn tới quyết định kinh
doanh sai. Có test khẳng định nó KHÔNG xuất hiện trong `impact`.

Hai thứ thêm vào response mà đặc tả chưa có, vì thiếu chúng thì con số
không kiểm chứng được — tức vẫn là hộp đen:

  `sample_size`         tỷ lệ 5% là của bao nhiêu đơn?
  `shipping_sla_hours`  "đúng hạn" đo theo mốc nào?

Mẫu dưới 10 đơn thì KHÔNG chấm: gian hàng mới mở có 3 đơn, hủy 1, ra 33%
và bị chấm NGHIÊM TRỌNG — con số đó nói về cỡ mẫu, không nói về chất lượng.

**SLA 48 giờ giờ SỬA ĐƯỢC từ giao diện quản trị** `[04/09]` — không cần
build lại. Xem [ADR-0015](../adr/0015-operational-configuration.md). Con số mặc
định vẫn là 48 và vẫn chưa qua sản phẩm duyệt, nhưng nó không còn khóa
cứng trong mã.

### P1.6 — Admin (8/10 xong)

✅ **Trang duyệt hồ sơ seller**: `listSellers` · `getSellerDetail` ·
`approveSeller` · `suspendSeller`

✅ **Tài chính**: `createLedgerAdjustment` — endpoint nhạy cảm nhất hệ
thống, ba lớp bảo vệ nguyên tử với nhau (cân bằng · lý do · vết kiểm toán).

✅ **Đơn hàng (hỗ trợ khách)**: `listAdminOrders` · `getAdminOrderDetail` ·
`cancelAdminOrder` — xem chi tiết đơn **ghi vết việc ĐỌC**, vì response chứa
tên người nhận, số điện thoại và địa chỉ.

✅ `adjustInventory` `[XONG 30/08]` — `POST /api/v1/admin/inventory/adjustments`,
vai trò ADMIN + OPS_WAREHOUSE (đường đầu tiên OPS_WAREHOUSE dùng tới).

Ba điểm chốt lại trong lúc làm, đều là chỗ dễ hỏng âm thầm:

- **Chỉ đặt `available` và `damaged`.** `reserved`/`committed` là lời hứa
  đã đưa ra cho khách; ghi đè chúng là trả hàng đã bán về khả dụng rồi bán
  lần hai — đúng kiểu "sinh hàng từ không khí" của PH-31.
- **Trường không khai thì giữ nguyên** (con trỏ, không phải int). Dùng int
  thường thì mọi request không nhắc tới số hỏng sẽ lặng lẽ xóa nó về 0.
- **Cặp (sku, kho) KHÔNG đủ định danh** — hàng seller gửi ở kho nền tảng
  vẫn thuộc seller, nên cùng SKU cùng kho có bản ghi riêng cho từng chủ.
  Đặc tả ban đầu thiếu chỗ này. Thêm `inventory_owner_id` không bắt buộc,
  và trả 409 khi nhập nhằng thay vì đoán.

Vết kiểm toán dùng nhật ký BIẾN ĐỘNG (quy tắc 4) chứ không thêm cổng audit
mới cho inventory: movement gắn với chính bản ghi tồn kho và đối soát được
theo SKU, chặt hơn audit log cho việc này. Bản seller cũng dựa vào đúng nó.

✅ `getCustomerAsAdmin` `[XONG 30/08]` — `GET /api/v1/admin/customers/{id}`,
vai trò ADMIN + OPS_SUPPORT (cùng nhóm với đơn hàng: người trả lời khiếu
nại cần biết khách là ai; OPS_FINANCE và OPS_MERCHANDISING thì không).

Ghi vết TRƯỚC khi trả dữ liệu, và ghi vết hỏng thì KHÔNG trả — cùng thứ tự
với `order.GetOrderAsAdmin`. Kiểm bằng cách đổi tên bảng `audit_log` rồi
gọi endpoint: nếu vẫn trả hồ sơ thì câu "mọi lần gọi đều ghi audit log"
trong đặc tả là nói dối.

Lệch hợp đồng phát hiện trong lúc làm: đặc tả ghi `X-Access-Reason` tối
thiểu 10 ký tự, `audit.ValidateReason` cưỡng chế 20. API sẽ từ chối lý do
15 ký tự trong khi tài liệu hứa 10 là đủ — không làm hỏng test nào, chỉ lộ
ra khi người tích hợp gặp 400 không giải thích được. Sửa đặc tả theo giá
trị đang cưỡng chế (không nới lỏng kiểm soát sẵn có) và thêm bài đo ở ranh
giới 19/20 để hai bên không lệch lại.

Số đo cơ thể: đặc tả yêu cầu không trả nếu không có quyền đặc biệt. Module
customer CHƯA lưu số đo, nên yêu cầu này thoả mãn từ cấu trúc chứ không nhờ
câu lệnh lọc nào. Khi thêm số đo, đây là chỗ phải xem lại.

**Admin: 10/10 operation.** (`executePayouts` đã chuyển sang FUTURE.)

`executePayouts` đã chuyển sang **FUTURE** — xem mục 6.

**Ba trang của Admin UI giờ đã có đủ API thật:** sellers · audit log ·
orders. Đây là điều kiện để bắt đầu P2-3/P2-4.

Bảy thao tác nhạy cảm bắt buộc `reason` — dùng `audit.WriteSensitive` theo
mẫu đã có ở `seller`.

**Còn thiếu ở `seller.API`:**

```text
✅ ListSellers(ctx, filter)               — đã thêm
✅ SuspendSeller + audit trong giao dịch  — đã thêm
✅ ApproveSeller + hoa hồng + audit       — đã thêm
✅ GetSellerDetail                        — handler dùng thẳng application
```

### P1.7 — Webhook (2/2 operation) — ✅ XONG

`receiveShippingWebhook` `[XONG 27/08]` · `receivePaymentWebhook`
`[XONG 06/09]`

Xác minh chữ ký HMAC là bắt buộc — không có bước này thì bất kỳ ai cũng
gửi được "thanh toán thành công" giả.

Nhưng với webhook THANH TOÁN, chữ ký một mình vẫn chưa đủ: nó chứng minh
NGUỒN, không chứng minh NỘI DUNG. Lớp thứ ba — đối chiếu số tiền với
`payment_intent` — là thứ chặn một con số sai đi vào sổ cái bất biến. Xem
PH-36 và [ADR-0017](../adr/0017-payment-intent.md).

**Yêu cầu 5 của `webhooks.yaml` (đối chiếu định kỳ) CHƯA đạt ở CẢ HAI
webhook.** Không có nó thì một webhook mất để đơn treo vĩnh viễn.

### P1.9 — Đăng ký và đăng nhập cho khách (2 operation) — ✅ XONG

`registerCustomer` (`POST /api/v1/auth/register`) ·
`mergeCartOnLogin` (`POST /api/v1/cart/merge`)

**Vì sao đây không phải việc tự phát sinh:** đăng ký khách hàng có trong
docs từ đầu — `01-business/customer.md` mục 1 (vòng đời Guest → Registered)
và `04-modules/customer.md` mục 5 (gộp danh tính). `identity.Register` đã
tồn tại sẵn ở tầng application; đặc tả chỉ quên khai báo endpoint.

**Module `customer` phục vụ `/api/v1/auth/register`, không phải `identity`.**
Một lần đăng ký sinh ra HAI thứ ở hai module: tài khoản đăng nhập và hồ sơ
mua hàng. identity nằm DƯỚI customer trong đồ thị phụ thuộc nên không gọi
ngược lên được; customer gọi xuống thì hợp lệ.

**Đăng ký KHÔNG trả token** — client gọi `login` ngay sau đó. Phát hành
token là việc của identity; làm ở hai chỗ là nhân bản logic quản lý phiên.

#### Quyết định bảo mật: email đã dùng để đặt hàng vãng lai thì TỪ CHỐI

```text
hồ sơ CÓ user_id      → "đã có tài khoản, vui lòng đăng nhập"
hồ sơ KHÔNG có        → "email đã từng đặt hàng, tra đơn bằng mã + SĐT"
chưa có hồ sơ         → tạo tài khoản
```

Hồ sơ vãng lai chứa lịch sử mua hàng và địa chỉ nhà. Gắn nó vào tài khoản
vừa đăng ký nghĩa là bất kỳ ai biết email người khác đều đọc được những thứ
đó (customer.md mục 5). Gộp chỉ được phép SAU KHI xác minh quyền sở hữu
email — luồng đó chưa dựng, xem P3-15.

Hai thông báo phải PHÂN BIỆT vì chúng dẫn tới hai hành động khác hẳn: trả
chung một câu đẩy nhóm thứ hai đi bấm "quên mật khẩu" cho một tài khoản
không tồn tại.

**Thứ tự các bước có chủ ý:** kiểm tra hồ sơ TRƯỚC khi tạo tài khoản. Đảo
lại thì mỗi lần từ chối để lại một tài khoản mồ côi, và lần đăng ký sau báo
"email đã dùng" vì chính tài khoản đó.

#### Giới hạn tần suất là BẮT BUỘC, không phải tùy chọn

`identity/public.go` ghi rõ: endpoint đăng ký CỐ Ý phân biệt "email đã có
tài khoản" với "chưa dùng", nên nó trả lời được câu hỏi đó — không giới hạn
thì nó là công cụ dò danh sách email. Đã thêm
[`httpserver.RateLimit`](../../gouse/internal/platform/httpserver/ratelimit.go),
5 lần / 10 phút / IP.

**Một lỗi bắt được khi chạy thật:** bộ đếm dùng `RemoteAddr` nguyên văn, mà
chuỗi đó kèm CỔNG NGUỒN — đổi theo từng kết nối TCP. Mỗi request thành một
khóa khác và bộ đếm không bao giờ chạm hạn mức: 7 lần đăng ký liên tiếp đều
qua với hạn mức 5. Log sạch, test bằng khóa cố định vẫn xanh, tác dụng thật
bằng không. Đã cắt cổng và thêm test.

**Giới hạn đã biết:** bộ đếm nằm trong BỘ NHỚ, không chia sẻ giữa các tiến
trình — chạy ba bản sao thì kẻ tấn công được gấp ba lượt. Bộ đếm dùng chung
cần Redis; thêm một phụ thuộc hạ tầng cho MVP là cái giá lớn hơn lợi ích.

#### Gộp giỏ khi đăng nhập

`cart.MergeOnLogin` đã tồn tại nhưng CHƯA từng được nối. Không gộp thì khách
thêm hàng lúc chưa đăng nhập, đăng nhập xong thấy giỏ trống — và họ nghĩ hệ
thống mất dữ liệu của mình.

Endpoint KHÔNG nhận tham số: cả hai định danh đã có ở máy chủ (mã khách hàng
từ token, mã phiên từ cookie). Cho client truyền vào là để ai cũng gộp được
giỏ của phiên người khác vào tài khoản mình.

Kiểm chứng trên hệ thống thật: giỏ vãng lai 980.000đ → đăng ký → đăng nhập →
gộp → **cùng mã giỏ, cùng tổng tiền**. Đó là nhánh "đổi chủ", giữ nguyên mọi
nguồn giới thiệu.

### P1.8 — Lô giao cho khách (1 operation) — ✅ XONG

`listOrderShipments` — `GET /api/v1/orders/{order_id}/shipments`, module
`fulfillment` (đã có `GetOrderFulfillments`, chỉ thiếu tầng HTTP).

**Vì sao đây là việc mới chứ không phải phát sinh:** docs mô tả khách thấy
nhiều lô giao với thời gian giao riêng, và `fulfillment.API` đã có sẵn hàm
ghi rõ "dành cho KHÁCH và quản trị viên". Đặc tả chỉ quên khai báo endpoint.

**Quy tắc quyền xem đơn đã được nâng lên DOMAIN** (`Order.ViewableBy`). Nó
được hỏi từ BA nơi — chi tiết đơn, hủy đơn, lô giao — và mỗi nơi tự cài lại
nghĩa là sớm muộn một nơi cài lỏng hơn. Module `fulfillment` HỎI qua cổng
`OrderAccessPort` thay vì cài lại, nên nó vẫn không phụ thuộc module nào.

#### Lỗ hổng bảo mật CÓ SẴN TỪ TRƯỚC, phát hiện khi viết test

Quy tắc cũ kiểm tra theo thứ tự: có `customerID` thì so định danh, không thì
so số điện thoại. Hệ quả: **đơn đã gắn tài khoản vẫn mở được bằng số điện
thoại** — ai biết số của một khách đã đăng ký đều đọc được đơn của họ, kể cả
địa chỉ nhà. Mà số điện thoại thì khách cho đi khắp nơi (giao hàng, hóa đơn,
nhóm chat), khác hẳn mật khẩu.

Quy tắc đúng: **đơn đã có chủ thì CHỈ chủ mở được**; số điện thoại chỉ là
chìa khóa cho đơn vãng lai. Lỗi này tồn tại từ khi viết P1.4 và chỉ lộ ra
khi nâng quy tắc lên domain rồi viết bảng test cho từng tổ hợp.

#### Trả MÃ, không trả object

`seller_id` chứ không phải object nhà bán: tên và đánh giá thuộc module
`seller`, mà `fulfillment` không phụ thuộc module nào.

`order_line_ids` chứ không lặp lại tên và giá: trang chi tiết đơn ĐÃ CÓ dòng
hàng từ `getOrder`, nó chỉ cần biết dòng nào đi trong gói nào. Lặp lại dữ
liệu của module order ở đây nghĩa là hai bản, và chúng lệch nhau khi đơn bị
hủy một phần.

Endpoint nhận CẢ mã đơn lẫn mã hiển thị — khách vãng lai chỉ có mã hiển thị
trong email xác nhận. Cổng phân giải và kiểm quyền trong MỘT bước rồi trả về
mã chuẩn, thay vì bắt bên gọi phân giải lần nữa.

---

## 3b. Bảy luồng bắt buộc chạy được

Đây là **tiêu chí nghiệm thu** của MVP. Chi tiết nghiệp vụ từng luồng ở
[../07-workflows/](../07-workflows/); phần dưới chỉ nêu điều kiện "chạy
được".

| # | Luồng | Điều kiện bắt buộc |
|---|---|---|
| 1 | Admin → Product → Variant → SKU → Publish → Storefront | Sản phẩm chưa duyệt trả **404**, không phải 403 |
| 2 | Seller → Offer → Price → Inventory → Publish → khách thấy | Seller bị đình chỉ thì mọi offer ẩn |
| 3 | Khách → Product → Offer → thêm/sửa/xóa giỏ | Món hết hàng **đánh dấu**, không tự xóa khỏi giỏ |
| 4 | Giỏ → Checkout → tính giá → khuyến mãi → giữ tồn kho → Order | Giữ tồn kho **đồng bộ**; giá **đóng băng** tại thời điểm khách thấy |
| 5 | Order → Payment → Ledger | Idempotency · số nguyên · ranh giới giao dịch · xử lý thất bại |
| 6 | Order → FulfillmentOrder → Line → Shipment → Delivered → Settlement | Tách đơn theo seller; seller không thấy đơn seller khác |
| 7 | Hành vi khách → Domain event → Demand signal | Phát lại event **không** ghi hai lần |

Luồng 7 phải làm ngay từ MVP dù chưa có dự báo hay AI — dữ liệu nhu cầu
không tạo ngược được.

**Trạng thái 27/08/2026:** cả 7 luồng đã chạy được **qua HTTP**, có test
tích hợp trên chuỗi middleware thật và E2E trình duyệt chứng minh (xem mục
2.4b và 2.6). Luồng 7 chạy trên hệ thống thật, không chỉ trong test: 240
tín hiệu nhu cầu trong database sinh từ hoạt động HTTP qua outbox.

Câu trước ở đây — "chưa luồng nào chạy được qua HTTP" — đúng vào 15/08 và
đã sai. Việc còn lại KHÔNG phải là làm cho luồng chạy, mà là **nối đường
tiền**: xem PH-33 ở mục 2 (P0).

---

## 3c. Kết quả rà soát tính toàn vẹn (15/08/2026)

Rà soát trên code thật, không phải đọc tài liệu.

### Tài chính — ĐẠT

```text
Không có float32/float64 nào ở đường tiền
(money · pricing · ledger · commission · settlement · payout)
```

Kiểm chứng bằng cách quét toàn bộ `internal/`, loại trừ analytics và JSON.
Kết quả rỗng. Tiền dùng số nguyên theo đơn vị nhỏ nhất; phần trăm dùng basis
points.

Sổ cái bất biến ở tầng database (trigger, migration 000007). Analytics
**không** phải nguồn sự thật về tiền — nó chỉ nhận event.

### Tồn kho — ĐẠT

Sáu trạng thái trong `inventory/domain/quantities.go`:

```text
available → reserved → committed → in_transit
                    ↘ released (về available)
              damaged · returned
```

Rộng hơn vòng đời tối thiểu bốn trạng thái, vì thời trang có tỷ lệ hoàn
hàng cao. `inventory` là nơi DUY NHẤT sở hữu trạng thái tồn kho — `order`
không tự quản lý.

Khóa lạc quan đã kiểm chứng dưới tải song song: 20 khách mua 1 sản phẩm →
đúng 1 người thắng.

### Không cần sửa gì

Hai mục này **đã đạt yêu cầu**, ghi lại để lần rà soát sau không phải làm
lại từ đầu.

---

## 3d. Đặc tả hứa dữ liệu liên module — BA chỗ, cùng một nguyên nhân

Phát hiện khi triển khai. Không phải ba lỗi riêng lẻ mà là **một kiểu lỗi
lặp lại ba lần** khi viết đặc tả: mô tả những gì MÀN HÌNH cần, rồi khai báo
nguyên xi thành response của MỘT endpoint.

```text
suspendSeller.effects.offers_hidden       seller  →  marketplace   ✗ vòng
listAdminOrders.fulfillment_count         order   →  fulfillment   ✗ vòng
getAdminOrderDetail.fulfillment_orders[]  order   →  fulfillment   ✗ vòng
getAdminOrderDetail.customer{}            order   →  customer      ✗ chưa nối
```

Ba quan hệ đầu tạo **phụ thuộc vòng** — archcheck R5 chặn, và ADR-0007 đã
quyết định chiều phụ thuộc là `fulfillment → order`, không ngược lại.

**Nguyên tắc rút ra:**

> Việc ghép dữ liệu là của **TRANG**, không phải của **ENDPOINT**.
> Admin UI gọi nhiều endpoint rồi ghép lại.

Đó cũng là cách đúng về mặt dữ liệu: trạng thái lô giao và số offer bị ẩn
đều được cập nhật **bất đồng bộ qua event**, nên một con số trả về đồng bộ
tại thời điểm gọi sẽ sai ngay khi trả.

Đặc tả đã sửa cho khớp. Chi tiết trường hợp đầu:

Đặc tả `api/paths/admin.yaml#/seller_suspend` khai báo:

```yaml
effects:
  offers_hidden: 142
  pending_fulfillment_orders: 8
```

**Hai con số này không tồn tại tại thời điểm trả lời.**

```text
Đình chỉ seller  →  phát event  →  marketplace nghe  →  ẩn offer
                                        ▲
                              BẤT ĐỒNG BỘ, xảy ra SAU khi response đã trả
```

Và seller **không được phép** gọi marketplace để đếm: marketplace đã phụ
thuộc seller, chiều ngược lại tạo phụ thuộc vòng — archcheck R5 chặn.

Cài đặt hiện tại trả `effects.note` (quy tắc "đơn đang xử lý KHÔNG bị hủy"),
bỏ hai con số. **Không bịa dữ liệu chưa tồn tại.**

Ba phương án, chọn khi có nhu cầu thật từ giao diện:

```text
A. Bỏ hai trường khỏi đặc tả       — trung thực nhất, sửa 1 file
B. Đổi thành số ƯỚC TÍNH trước khi ẩn (đếm offer đang hiển thị)
   → vẫn cần điểm gộp gọi cả hai module
C. Giao diện gọi riêng marketplace sau khi đình chỉ
   → đúng bản chất bất đồng bộ, nhưng thêm một vòng gọi
```

Nghiêng về **A**. Chọn B hoặc C là quyết định kiến trúc → cần ADR.

---

## 4. P2 — Integration

| # | Việc | Phụ thuộc |
|---|---|---|
| P2-1 | Demand signal từ event (`add_to_cart`, `order_placed`, `search_no_result`) | ✅ xong — xem ghi chú dưới bảng |
| P2-2 | Analytics đọc event, **không phải nguồn sự thật về tiền** | P2-1 |
| P2-3 | Monorepo Next.js + `packages/types` sinh từ OpenAPI | ✅ xong |
| P2-4 | Admin UI — 3 nhóm trang (sellers · audit log · orders) | ✅ xong |
| P2-7 | **CORS** — giao diện ở origin khác gọi được API | ✅ xong |

**P2-1 — ✅ xong, kiểm chứng end-to-end trên hệ thống thật (19/08).**

```text
search_no_result  ✅ demand_signal ghi đúng từ khóa đã tìm
add_to_cart       ✅ ADD_TO_CART, đúng sku, quantity=2
order_placed      ✅ ORDER, đúng sku, quantity=2
```

Kiểm chứng bằng cách đi HẾT luồng mua hàng thật, không phải đọc code:

```text
thêm giỏ → mở phiên (giữ hàng) → địa chỉ → vận chuyển → đặt hàng
    ↓
đơn FC-2026-08-000001 · 1.010.000đ
tồn kho   100 → 98 khả dụng, 2 đã chốt
lô giao   FC-2026-08-000001-A · PENDING
outbox    cart.item_added ✅ · checkout.completed ✅ (đã phát hết)
```

Trước đó việc này bị chặn hai lớp: P3-2 (test xóa sạch database phát triển)
là NGUYÊN NHÂN, P3-13 (dữ liệu mẫu thiếu offer và tồn kho) là HẬU QUẢ. Sửa
cả hai mới chạy thử được.
| P2-5 | Storefront | ✅ luồng mua hàng xong — xem ghi chú dưới bảng |
| P2-6 | Seller Center | ✅ hai màn hình xong — xem ghi chú dưới bảng |

**P2-6 — Trung tâm người bán đã dựng xong (19/08).** `apps/seller` ở cổng
3002, hai màn hình đúng bằng hai câu hỏi nhà bán hỏi mỗi ngày:

```text
/         Việc cần làm    — đơn cần soạn, mỗi đơn một phiếu soạn hàng
/offers   Hàng đang bán   — đăng bán, đổi giá, kiểm kê, ngừng bán
```

**Phiếu soạn hàng gộp ba thứ vào một chỗ:** nhặt gì (kèm mô tả biến thể),
gửi đi đâu, nhận về bao nhiêu. Nhà bán đứng cạnh kệ hàng chứ không ngồi
trước hai màn hình. Thiếu địa chỉ giao thì nút bàn giao bị KHÓA kèm lời
nhắc đừng đoán — giao nhầm địa chỉ đoán ra tốn hơn nhiều so với chờ hỏi.

**Giá và tồn kho tách thành hai ô nhập.** Chúng ở hai module khác nhau dưới
backend, và lẫn lộn là nguồn sai sót phổ biến: đổi giá không làm hàng nhiều
lên, kiểm kê không làm hàng rẻ đi.

**Bốn chỗ đặc tả lệch với API thật**, cả bốn do TypeScript sinh từ đặc tả
bắt được — không chịu biên dịch với handler thật:

1. Ba endpoint offer khai trả `Offer` của trang công khai, thiếu `status`
   mà nhà bán bắt buộc phải thấy. Thêm schema `SellerOffer`.
2. `updateInventory` khai PATCH, handler đăng ký PUT — client sinh đúng
   theo đặc tả sẽ ăn 405. Handler đúng: thân yêu cầu mang toàn bộ trạng
   thái mong muốn.
3. `updated_at` được hứa nhưng không bao giờ trả. Không bắt được bằng kiểu
   vì trường không `required`; chỉ lộ ra khi gọi thật.
4. `http://localhost:3002` thiếu trong danh sách trắng CORS — lỗi thứ ba
   cùng loại, lần thứ ba chỉ hiện ở console trình duyệt.

**Một đính chính về ngữ nghĩa, kiểm chứng bằng đơn thật:** `updated_at` là
lúc con số THAY ĐỔI lần cuối, không phải lúc ĐẾM lần cuối — kiểm kê ra đúng
số đang có là việc không-làm-gì, cố ý, để một lần đếm xác nhận không đẻ ra
bản ghi biến động giả. 37→36 đổi mốc; đếm lại 36 giữ nguyên mốc; 36→37 đổi
mốc. Muốn có "đếm lần cuối" thì phải ghi riêng thời điểm kiểm kê kể cả khi
không lệch — khái niệm khác, chưa có.

Và một lỗi backend nghiêm trọng phát hiện ngay khi thử màn kiểm kê: **P3-18**
(giữ hàng chọn nhầm chủ sở hữu tồn kho).

**P2-5 — luồng mua hàng đã dựng xong (19/08).** `apps/storefront` ở cổng
3001, sáu trang:

```text
/                danh sách sản phẩm
/products/{id}   chọn NHÀ BÁN (offer) → thêm giỏ
/cart            sửa số lượng, xóa — nhóm theo nhà bán
/checkout        mở phiên (giữ hàng 15 phút) → địa chỉ → vận chuyển → đặt
/orders          tra cứu bằng mã đơn + số điện thoại
/orders/{key}    chi tiết đơn
```

**Khách VÃNG LAI là mặc định.** Không trang nào ở đường mua hàng cần đăng
nhập — danh tính đến từ cookie `shopper_session`.

**Hai lỗi CORS bắt được khi chạy thật**, cả hai đều thuộc loại chỉ hiện ở
console trình duyệt còn log máy chủ hoàn toàn sạch:

1. `http://localhost:3001` không nằm trong danh sách trắng mặc định của môi
   trường phát triển — mọi lời gọi của cửa hàng bị chặn.
2. `X-Guest-Phone` thiếu trong `Access-Control-Allow-Headers` — riêng trang
   tra cứu đơn không chạy.

Cả hai đã sửa kèm test.

**Chưa dựng, có lý do:**

- **Trang tài khoản** (hồ sơ, sổ địa chỉ, yêu thích): sáu endpoint đã xong ở
  P1.2, nhưng đặc tả CHƯA có endpoint ĐĂNG KÝ cho khách. `login` hiện phục
  vụ tài khoản nội bộ, nên khách không có đường nào để có tài khoản. Cần
  quyết định sản phẩm trước khi dựng giao diện.
- **Tiến độ giao hàng từng gói**: cần P1.8.
- Tìm kiếm, lọc danh mục/thương hiệu, đánh giá sản phẩm.

Chi tiết P2-3, P2-4: xem [admin-ui-plan.md](admin-ui-plan.md).

### Frontend nằm ở REPO RIÊNG

```text
gouse-pro/
├── gouse/       — Go backend, đặc tả OpenAPI, tài liệu
└── gouse-web/   — monorepo Next.js
```

Tách repo giữ ranh giới "Next.js không chạm database" thành ranh giới VẬT
LÝ chứ không chỉ là quy ước. Cái giá: `gouse-web` phụ thuộc đường dẫn
`../gouse/api/openapi.yaml` khi sinh kiểu — chấp nhận được vì đặc tả là
nguồn sự thật duy nhất, sao chép sang sẽ tạo bản thứ hai lệch nhau.

Dùng **npm workspaces**, không phải pnpm + Turborepo như kế hoạch ban đầu:
pnpm chưa cài trên máy, và npm 10 đã có workspaces sẵn. Với 1 app + 4
package, Turborepo chưa giải quyết vấn đề nào có thật.

### P2-7 — CORS, phát hiện khi nối hai đầu

Backend **chưa có CORS**, nên trình duyệt chặn mọi lời gọi từ `:3000` sang
`:8080`. Build xanh, typecheck xanh, nhưng chạy thật là chết — thứ chỉ lộ
ra khi thực sự nối hai tiến trình.

`docs/09-operations/security.md` đã quy định "CORS chặt — chỉ domain của
mình", nên đây là việc đã thiết kế, chưa cài.

Bất biến quan trọng nhất: **không bao giờ `*` kèm credentials**. Response
mang cookie phiên, nên cho phép mọi origin nghĩa là bất kỳ trang web nào
cũng gọi được API dưới danh nghĩa người đang đăng nhập. Danh sách rỗng =
chặn tất cả, và ở production không có giá trị mặc định.

---

## 5. P3 — Hardening

| # | Việc | Ghi chú |
|---|---|---|
| P3-1 | **Test HTTP cho auth và audit-log** | ✅ xong — dòng ghi chú cũ đã lạc hậu; xem ghi chú dưới bảng |
| P3-2 | **Sửa test suite chập chờn** | ✅ xong — xem ghi chú dưới bảng |
| P3-31 | **Không hạn đổi trả nào được cưỡng chế** | ✅ xong (11/09) — khách trả hàng sau bao lâu cũng được, kể cả khi nhà bán đã rút tiền |
| P3-30 | **Hủy cả ĐƠN không nhả kho** | ✅ xong (11/09) — đường ra kho chỉ mở cho đơn THỰC HIỆN. Xem ghi chú |
| P3-29 | **Chi phí trả hãng vận chuyển chưa có bút toán nào** | ✅ xong (08/09) — doanh thu phí ship đang bị thổi lên. Giá hãng phải KHAI, xem ghi chú |
| P3-3 | E2E: Product → Offer → Cart → Checkout → Order → Payment → Fulfillment | ✅ xong (07/09) — `api_full_chain_test.go`; và nó tìm ra một khoản tiền không nằm ở đâu trong sổ. Xem ghi chú |
| P3-4 | Rate limit (`429` + `X-RateLimit-*`) | ✅ xong — xem ghi chú dưới bảng |
| P3-5 | 2FA cho `ADMIN` và `OPS_FINANCE` | Tăng cường SAU phát hành — chủ dự án đã gỡ khỏi điều kiện chặn (15/08) |
| P3-6 | Observability: metrics, tracing | |
| P3-7 | Chính sách lưu trữ `audit_log` | Bảng chỉ tăng; chờ có số liệu thật |
| P3-8 | **Phí vận chuyển thật** thay bảng cứng trong checkout | ✅ xong (06/09) — phí theo TỪNG NGUỒN; khoảng cách và khối lượng vẫn thiếu dữ liệu. Xem ghi chú dưới bảng |
| P3-9 | **Nối `payment_method` vào đơn hàng** | ✅ xong (06/09) — đơn GHI lựa chọn, và PH-36 nối nốt đường thu tiền. Xem ghi chú dưới bảng |
| P3-10 | Test cho `cart/lookup.go` (`offerLookup`) | ✅ xong (06/09) — 9 bài, xem ghi chú dưới bảng |
| P3-11 | Lọc `status` của `listMyOrders` trong TRUY VẤN | ✅ xong — xem ghi chú dưới bảng |
| P3-12 | Phân trang theo KHÓA thay vì offset | ✅ xong — xem ghi chú dưới bảng |
| P3-13 | **Dữ liệu mẫu MUA ĐƯỢC**: seed cho offer + tồn kho | ✅ xong — xem ghi chú dưới bảng |
| P3-14 | **Tùy chọn khách hàng** (số đo cơ thể, size ưa thích) | Cần thiết kế lưu trữ MÃ HÓA trước; đặc tả tự yêu cầu điều đó |
| P3-15 | **Xác minh email** → mở đường gộp lịch sử đơn vãng lai | ✅ xong (07/09) — và lộ ra rằng "lịch sử" nằm ở ĐƠN chứ không ở hồ sơ. Xem ghi chú dưới bảng |
| P3-16 | Bộ đếm tần suất DÙNG CHUNG giữa các tiến trình | Bộ đếm hiện nằm trong bộ nhớ; N bản sao = N lần hạn mức |
| P3-17 | SLA cho đơn thực hiện | ✅ xong (07/09) — hạn TÍNH RA, không lưu; và bài test tìm ra một chênh lệch thật. Xem ghi chú dưới bảng |
| P3-18 | **Giữ hàng chọn nhầm CHỦ SỞ HỮU tồn kho** | ✅ xong (19/08) — xem ghi chú dưới bảng |
| P3-19 | **Endpoint công khai tra hồ sơ nhà bán** | ✅ xong (20/08) — `GET /api/v1/sellers?ids=` |
| P3-21 | **Trang sản phẩm chưa cho chọn màu/size** | ✅ xong (20/08) — xem ghi chú dưới bảng |
| P3-22 | `Color` và `Size` là CHUỖI, chưa có mã màu và hệ size | ✅ xong (11/09) — `system` (07/09) và `color_hex` (11/09) |
| P3-23 | Offer không bao giờ tự chuyển `OUT_OF_STOCK` | ✅ xong — bỏ hẳn trạng thái đó; xem ghi chú dưới bảng |
| P3-20 | `ProductDetail.buy_box_offer` trong đặc tả không bao giờ được trả | ✅ xong — xem ghi chú dưới bảng |
| P3-24 | **"Khách mua được không" có BA câu trả lời khác nhau** | ✅ xong (06/09) — xem ghi chú dưới bảng |
| P3-25 | **Toàn bộ phía GHI của product không có endpoint nào** | ✅ xong (11/09) — nhà bán tạo, vận hành duyệt. Lần thứ MƯỜI MỘT của dạng lỗi mục 8 |
| P3-26 | **Webhook vận chuyển MẤT thì không ai biết** (yêu cầu 5) | ✅ nửa nội bộ xong (07/09) — đo được 20 gói kẹt thật. Xem ghi chú |
| P3-27 | **Chỉ số đối soát tiền KHÔNG AI CANH; và một cảnh báo critical kêu oan vĩnh viễn** | ✅ xong (07/09) — promtool nay chạy trong CI. Xem ghi chú |
| P3-28 | **Giao hàng và ghi sổ đều chạy TRƯỚC khi tiền về** | ✅ xong (07/09) — A2 + B1 + đảo 3110 bút toán + ma trận E2E. [ADR-0018](../adr/0018-checkout-completed-is-not-paid.md) |

**P3-9 — phần GHI NHẬN đã xong (06/09); phần THU TIỀN vẫn chặn.**

Chia đôi vì hai nửa có điều kiện khác nhau. Ghi lại lựa chọn của khách
không cần cổng thanh toán nào; thu tiền thì cần `payment_intent`, tức là
PH-36, và PH-36 nói rõ đó là "việc lớn hơn bản thân webhook".

**Khiếm khuyết đã sửa:** `payment_method` được tầng HTTP kiểm hợp lệ rồi
VỨT ĐI — nó không có chỗ nào để đi tới, vì cả `order` lẫn `payment` đều
không có khái niệm này (`payment` là SỔ CÁI, ADR-0008). Hệ quả: khách chọn
COD và khách chọn BANK_TRANSFER sinh ra hai đơn GIỐNG HỆT nhau trong
database. Không ai trả lời được câu hỏi kho thật sự cần — **đơn này có
phải thu tiền lúc giao không?** — và câu đó KHÔNG suy được từ `status`: cả
hai đều nằm ở `PENDING_PAYMENT`.

**Đặt ở `order`, không phải sổ cái.** Sổ cái ghi tiền ĐÃ chuyển; với COD
thì lúc đặt đơn chưa có đồng nào chuyển, nên không có bút toán để gắn vào.
Đây là điều khoản của thỏa thuận mua bán, không phải một sự kiện tài
chính — và nó ĐÓNG BĂNG như giá và địa chỉ.

**Cột CHO PHÉP NULL, có chủ ý.** Hai đường tạo đơn không giống nhau:
`complete` bắt buộc `payment_method`, còn `placeOrder` (`POST
/api/v1/orders`) chỉ nhận `checkout_id` — đặc tả của nó vốn thế. Nên "chưa
chọn" là trạng thái CÓ THẬT. Đặt `DEFAULT 'COD'` cho gọn sẽ khiến kho đi
thu tiền của một đơn đã trả trước. 3176 đơn cũ cũng NULL, vì lựa chọn của
những khách ấy đã bị vứt đi và không có gì để khôi phục.

**Tìm ra một lỗi CÓ SẴN trong lúc làm, không liên quan tới phương thức
thanh toán.** Nhánh THỬ LẠI của `CompleteCheckout` (phiên đã `COMPLETED`)
trả về `CompleteResult` chỉ có `OrderID` — `OrderNumber` RỖNG. Mà
`order_number` là mã khách đọc qua điện thoại và dùng để tra đơn vãng lai.
Nhánh đó chạy đúng vào lúc client thử lại sau sự cố mạng: **khách gặp mạng
chập chờn thì mất mã đơn của mình, trong khi đơn đã tạo thành công.** Sửa
bằng cách đọc lại đơn (`OrderPort.LayDon`), và đọc hỏng thì TRẢ LỖI chứ
không trả bản thiếu trường — nuốt đi là dựng lại đúng lỗi vừa sửa.

**Phản hồi lấy từ ĐƠN, không dội lại thân request.** Hai cách viết giống
hệt nhau ở đường thường; chỉ đường thử lại phân biệt được. Gọi lại cùng
khóa idempotency với phương thức KHÁC phải nhận về phương thức của đơn ĐÃ
tạo — dội lại thân request sẽ báo "đã ghi nhận BANK_TRANSFER" trong khi
database ghi COD. Có bài test riêng khóa đúng ca này.

**Sửa kèm một ví dụ SAI trong đặc tả.** `completeCheckout` khai ví dụ
`status: PAID` — một trạng thái endpoint này KHÔNG BAO GIỜ trả về. Người
tích hợp đọc ví dụ rồi viết `if (status === 'PAID')` cho luồng thành công,
và nhánh đó không bao giờ chạy. Cùng họ với `price_from` và `buy_box_offer`:
đặc tả hứa thứ API không có.

**Kiểm chứng bằng cách phá:** bỏ dòng chép trường trong `withLines` — đúng
cái bẫy mà chú thích tại chỗ cảnh báo "ĐÃ XẢY RA HAI LẦN" — thì bài test
đỏ ở phần ĐỌC LẠI mà vẫn xanh ở phần phản hồi, tức là bắt đúng lớp lỗi
"ghi được nhưng đọc lên mất".

**Kiểm trên hệ thống THẬT:** ràng buộc CHECK từ chối `'BITCOIN'` ghi thẳng
vào database và nhận `'COD'`; đi trọn đường HTTP với COD và BANK_TRANSFER
cho hai đơn KHÁC nhau, đọc lại đúng giá trị; `BITCOIN` qua API trả 400.

**Nửa còn lại đã làm CÙNG NGÀY (PH-36).** Lúc viết ghi chú này, `CARD`,
`BANK_TRANSFER` và `E_WALLET` mới chỉ được GHI NHẬN. Nay đơn trả trước có
`payment_intent`, và webhook thanh toán đối chiếu số tiền rồi chuyển đơn
sang `PAID`. Chính trường `payment_method` của P3-9 là thứ cho phép quy
tắc "COD KHÔNG có intent" viết được.

**P3-8 — đã xong (06/09).** `fulfillment.EstimateShipping()` nay tồn tại,
và biểu phí đã rời khỏi checkout về đúng module biết về hãng vận chuyển.

**Lỗi thật sự được sửa không phải "bảng cứng" mà là THU MỘT LẦN CHO CẢ
ĐƠN.** Hàng của ba nhà bán nằm ở ba kho nên nó đi thành BA kiện và tốn ba
lần phí, trong khi biểu cũ thu một lần bất kể mấy nguồn. Nghĩa là nền tảng
bù phần chênh trên mọi đơn nhiều nguồn — và bù nhiều nhất đúng ở loại đơn
mà cái chợ tồn tại để tạo ra. Không lỗi nào báo, không con số nào âm; nó
chỉ hiện ra ở bảng lãi lỗ.

**Đây là thay đổi GIÁ mà khách nhìn thấy:** đơn trộn hai nhà bán đi từ
30.000đ lên 60.000đ. Con số nằm trong `fulfillment/domain` chứ không rải
rác; chuyển sang `opsconfig` (ADR-0015) để chỉnh lúc chạy là việc tiếp
theo, chưa làm.

**Nhiều MÓN của cùng một nhà bán vẫn là MỘT kiện** — phí nhân theo số
NGUỒN, không theo số món. `SellerIDs()` đã lọc trùng sẵn.

**Kiểm phương thức vận chuyển vẫn ở checkout, và đó KHÔNG phải chép đôi.**
Hai bên kiểm hai câu khác nhau: checkout kiểm tập giá trị API nhận từ
khách (chuỗi lạ → 400 ngay tại cửa), fulfillment kiểm tập giá trị nó có
biểu phí. Bỏ chốt ở checkout thì chuỗi lạ đi xuống tận fulfillment rồi
quay lên thành 500 — `TestTheShippingMethodMustBeValid` bắt được đúng lúc
tôi bỏ nó.

**Thiếu cổng ước tính thì `SetShippingMethod` TỪ CHỐI**, không rơi về số
mặc định: đoán phí vận chuyển là đoán tiền khách phải trả.

**Harness e2e tự làm mình dễ, lần thứ hai.** Bài mới đỏ với "phí đơn một
nhà bán = 0" dù domain đúng và phiên thanh toán đúng. Nguyên nhân:
`orderPort` trong `internal/e2e` bỏ qua `ShippingFee`, `DiscountAmount`,
`TaxAmount`, địa chỉ giao và `SourceCheckoutID` — nó chỉ chép dòng hàng.
Hệ quả rộng hơn bài này: **mọi khẳng định về tiền ở mức đơn trong
`internal/e2e` trước đây đều vô nghĩa**, vì các con số đó luôn 0 do adapter
không chép chứ không phải do hệ thống tính ra 0. Đã sửa adapter chép đủ.

Cùng bài học với `stockFor` ở PH-2: một harness dễ hơn thực tế thì bài test
xanh mà không chứng minh gì.

**CÒN THIẾU, và thiếu DỮ LIỆU chứ không thiếu phép tính:**

```text
khoảng cách   `stock_location` không có địa chỉ — không tỉnh, không tọa độ
khối lượng    dòng checkout mang sku_id và số lượng, KHÔNG mang gram
```

Cả hai cần thêm cột và thêm đường nạp dữ liệu, nên chúng nằm ngoài P3-8.
Cố ý KHÔNG nhận địa chỉ nhận vào `ShippingEstimateRequest` khi chưa dùng
được: đó đúng là thứ vừa bị bắt ở PH-40 — một trường đi qua mọi tầng mà
không ai đọc, và không ai biết nó không được đọc.

**Chính sách MIỄN PHÍ vận chuyển vẫn chưa có.** checkout.md mục 7 nêu câu
hỏi (áp trên tổng đơn hay trên từng nhà bán?) và khuyến nghị "tổng đơn",
nhưng khuyến nghị không phải quyết định — đây là quyết định kinh doanh của
chủ dự án.

**P3-17 — đã xong (07/09).** Đây là lần thứ TƯ của cùng một hình dạng —
một trường trong hợp đồng API mà không ai điền — sau `payment_method`
(P3-9), `TaxAmount` (PH-40) và `email_verified_at` (P3-15).

Khác ba lần trước ở một điểm đáng khen: **đặc tả nói thật**. Nó ghi rõ
"CHƯA được trả về — module `fulfillment` chưa có khái niệm SLA. Xem backlog
P3-17". Nhưng VÍ DỤ ngay phía trên lại in một giá trị `sla_deadline`, tức
tài liệu tự mâu thuẫn — cùng lớp với ví dụ `status: PAID` đã sửa ở PH-36.

**Hạn được TÍNH RA, không lưu thành cột**, và quyết định đó đã nằm sẵn
trong chú thích của `DeliverySLA`: đặc tả yêu cầu "chỉ số, ngưỡng, và tác
động đều công khai và tường minh", nên một thời hạn riêng cho từng đơn mà
không ai nhìn thấy chính là hộp đen. Hệ quả: đổi
`fulfillment.shipping_sla_hours` dời hạn của mọi đơn ĐANG CHẠY — cùng hành
vi mà điểm hiệu suất đã có, và đã ghi trong `HeQua` của tham số đó.

**Rủi ro thật của việc này là HAI CÀI ĐẶT cho một câu hỏi.** "Đơn có đúng
hạn không" nay có bản Go (màn hình nhà bán) và bản SQL (điểm hiệu suất).
Lệch nhau nghĩa là nhà bán thấy "còn 3 giờ" trong khi báo cáo ghi trễ —
tranh chấp không giải quyết được bằng dữ liệu, vì cả hai bên đều đọc đúng
thứ hệ thống nói với họ.

Nên bài test chính bắt CẢ HAI trả lời trên cùng dữ liệu và so kết quả. Nó
tìm ra một chênh lệch có thật ngay lần chạy đầu: **hạn hiển thị đi qua
RFC3339 nên mất phần dưới giây, còn SQL so ở micro-giây** — ca "bàn giao
đúng mốc hạn" cho hai kết luận ngược nhau, lệch 953 mili-giây.

Không sửa, có chủ ý: một hạn hiển thị cho người đọc thì tính bằng giây là
đúng, và cắt cả hai bên xuống giây sẽ làm phép chấm điểm bớt chính xác để
chiều một trường hợp cần bàn giao đúng vào giây thứ 172.800 mới chạm tới.
Ghi vào chú thích của `HandoverDeadline` thay vì im lặng.

**Cờ `sla_breached` chỉ bật cho đơn CHƯA bàn giao.** Đơn bàn giao muộn đã
bị trừ điểm rồi; hiện lại nhãn trễ trên một đơn đang đi đường làm nhà bán
tưởng còn việc phải làm. Đơn đã hủy cũng không.

**Phá để kiểm chứng:** dời hạn lệch một giờ → *"MÀN HÌNH nói đúng hạn=true,
ĐIỂM HIỆU SUẤT nói false"*; cho đơn đã bàn giao mang cờ trễ → *"nhà bán
tưởng còn việc phải làm"*.

**P3-15 — đã xong (07/09), và nó lộ ra một giả định SAI đã nằm trong
docs từ đầu.**

Ngõ cụt ban đầu: khách đặt hàng vãng lai bằng email X rồi KHÔNG đăng ký
được bằng chính email đó. Từ chối là ĐÚNG khi chưa có cách chứng minh
quyền sở hữu email — đơn hàng chứa địa chỉ nhà và số điện thoại người
nhận — nhưng nó không để lại đường nào đi tiếp.

**Cách sửa: TÁCH hai việc.** Tạo tài khoản làm ngay; gộp lịch sử chờ tới
khi khách bấm liên kết trong hộp thư. Bấm được liên kết là bằng chứng đọc
được hộp thư đó.

**`User.VerifyEmail` là mã chết THỨ BA tìm thấy theo cùng một cách** — sau
`Order.MarkPaid` (PH-36) và `Checkout.SetTax` (PH-40). Cả ba đều tồn tại
đủ mọi tầng và không ai gọi. Đáng ghi thành một hình dạng để nhận ra sớm:
**một phương thức domain không có bên gọi nào ngoài test là một tính năng
đã dựng một nửa rồi bỏ dở.**

**GIẢ ĐỊNH SAI mà việc cài đặt lộ ra.** Cả backlog lẫn `customer.md` đều
mô tả "hồ sơ vãng lai chứa lịch sử mua hàng", và bản đầu của tôi gộp đúng
thứ đó — gắn `customer.user_id`. Chạy trên database phát triển thì `đã gộp
hồ sơ = false` và khách vẫn không thấy đơn nào.

Đo lại mới thấy:

```text
hồ sơ khách vãng lai (user_id rỗng)          0
đơn vãng lai (customer_id rỗng, có email)  3150
```

`EnsureByEmail` — hàm tạo hồ sơ cho khách vãng lai — **không có bên gọi
nào** trong toàn hệ thống. Nghĩa là hồ sơ vãng lai chưa từng tồn tại, và
quyết định bảo mật "email đã đặt hàng thì TỪ CHỐI đăng ký" đang bảo vệ một
trạng thái không xảy ra.

Lịch sử thật nằm ở `order.guest_email`. Nên phần gộp phải chuyển chủ các
ĐƠN, và `RegisterShopper` phải hỏi `order` chứ không tra hồ sơ.

**Ba lớp bảo vệ, mỗi lớp có phá để kiểm chứng:**

```text
token băm SHA-256, không lưu nguyên văn
token DÙNG MỘT LẦN     hai lớp: domain + `used_at IS NULL` ở lệnh ghi
hết hạn 24 giờ
chỉ đụng đơn customer_id RỖNG
```

Phá `customer_id = ''` khỏi mệnh đề WHERE: bài API một-khách VẪN XANH.
Phải thêm bài có hai chủ mới đỏ — *"chuyển 2 đơn, mong đúng 1 — con số 2
nghĩa là đã CƯỚP đơn của khách cus_…"*. Lần thứ ba trong tuần một bài test
xanh vì DỮ LIỆU DỄ chứ không vì code đúng.

Phá riêng lớp domain của "dùng một lần" cũng xanh — lệnh ghi bắt được.
Phải bỏ CẢ HAI mới đỏ.

**Kiểm trên hệ thống THẬT:** hai đơn vãng lai → đăng ký bằng chính email
đó (`email_verification_required = true`, hai đơn VẪN vô chủ) → bấm liên
kết lấy từ thân thư đã gửi → `orders_merged = 2`, 0 đơn vô chủ.

**Gửi lại liên kết — làm ngay sau, cùng ngày.** Hết 24 giờ mà chưa bấm thì
không có đường tự phục hồi, tức cùng loại ngõ cụt P3-15 vừa xóa.

`POST /api/v1/auth/verify-email/resend` **cần đăng nhập**, khác
`verify-email`. Lý do nằm ở thứ mỗi đường nhận vào: đường kia nhận TOKEN,
bản thân nó đã là bằng chứng. Đường này nếu nhận EMAIL thì bất kỳ ai cũng
hỏi được "địa chỉ này có tài khoản chưa" qua việc phản hồi khác nhau — tức
là công cụ dò danh sách email, đúng thứ `identity/public.go` đã cảnh báo
cho đường đăng ký.

Yêu cầu đăng nhập KHÔNG chặn ai: tài khoản dùng được ngay từ lúc đăng ký,
kể cả khi email chưa xác minh. Thứ chưa có là lịch sử đơn cũ.

Token mới VÔ HIỆU token cũ — người ta bấm "gửi lại" chính vì nghi ngờ thư
cũ, nên để hai liên kết cùng sống là làm ngược điều họ vừa yêu cầu.

**Lại một lần phá bị nuốt, và lần này nó dạy tôi đọc sai chính bản sửa của
mình.** Bỏ `httpserver.Auth` khỏi route thì bài test đỏ — nhưng đỏ ở lời
gọi ĐÃ đăng nhập (middleware không parse token nữa nên handler thấy danh
tính rỗng), không phải ở lời gọi chưa đăng nhập. Bỏ riêng chốt trong
handler thì VẪN XANH — middleware bắt được. Phải bỏ CẢ HAI mới thấy lời
gọi không đăng nhập đi lọt, và khi đó là 500 chứ không phải "gửi lại được":
`ids.Parse` trên chuỗi rỗng vẫn chặn ở lớp thứ ba.

**P3-10 — đã xong (06/09).** Dòng cũ ghi "cần cả bốn module thật" và đó
chính là thứ đã giữ mục này mở suốt từ trước P1.3. Không cần: `offerLookup`
nhận bốn interface, nên bốn bản giả là đủ — và bản giả còn mô tả được tình
huống mà module thật khó dựng ("nhà bán tra KHÔNG RA").

Bản giả **nhúng interface thật** thay vì cài đủ mọi phương thức. Lý do
chính không phải để viết ngắn: phương thức không được ghi đè sẽ panic con
trỏ nil nếu bị gọi, nên một cài đặt lén gọi thêm hàm khác không thể im
lặng trượt qua.

**Thứ đáng khóa nhất ở đây là một quyết định BẤT ĐỐI XỨNG.** Cùng một lần
tra nhà bán hỏng, hai trường xử lý ngược nhau:

```text
SellerActive  tra không ra → coi như ĐÌNH CHỈ   (hỏng thì ĐÓNG)
SellerName    tra không ra → để rỗng, đi tiếp   (hỏng thì MỞ)
```

Cả hai đều đúng và vì hai lý do khác nhau: đặt hàng của nhà bán đã bị đình
chỉ thì phải hủy đơn, còn thiếu một nhãn hiển thị không đáng làm hỏng giỏ.
Nhưng đọc riêng một nửa thì rất dễ kết luận quy tắc là "luôn đóng" hoặc
"luôn mở", rồi sửa theo kết luận đó và phá nửa kia. Hai bài test đứng cạnh
nhau chính là để chặn điều đó.

**Khóa luôn hợp đồng hiệu năng (PH-14).** Chú thích của `offerLookup` tự
đặt ra: giỏ 10 món tốn ĐÚNG bốn lượt gọi, không phải 40. Hồi quy N+1 không
làm test nào đỏ và không làm giao diện sai — nó chỉ làm mọi thứ chậm dần,
và không ai truy được nguyên nhân về đúng commit đã gây ra. Nay có bài
đếm: phá bằng cách hỏi nhà bán trong vòng lặp → "gọi seller 11 lần cho giỏ
10 món".

**Phá để kiểm chứng, hai lần, cả hai đỏ đúng chỗ:** san phẳng bất đối xứng
(nhà bán tra không ra → coi như hoạt động), và tái lập N+1.

**P3-1 — đã xong (05/09).** Dòng "chỉ kiểm chứng bằng curl thủ công" đã
lạc hậu từ lâu: đường auth có `api_auth_test.go`,
`api_login_limit_test.go`, `api_failure_metrics_test.go`,
`api_permission_matrix_test.go`, `api_bad_seller_scope_test.go`; endpoint audit-log
đã được khóa về xác thực, vai trò và trần trang.

**Phần THẬT SỰ còn thiếu là bộ lọc theo NGÀY của endpoint** — và viết bài
cho nó lộ ra một lỗi.

**Lỗi: mốc ngày cắt theo UTC trong khi nghiệp vụ chạy ở UTC+7.**
`parseDate` dùng `time.Parse` không kèm múi giờ. Một thao tác lúc 03:00
sáng 20/08 giờ Việt Nam được lưu là 20:00 UTC ngày 19/08, nên bộ lọc ngày
20/08 KHÔNG trả nó — trong khi trang quản trị hiển thị chính bản ghi đó là
"20/08 03:00" (`Intl.DateTimeFormat` dùng giờ máy). Lọc và hiển thị nói hai
điều khác nhau trên cùng một màn hình.

Với nhật ký kiểm toán, thứ tồn tại để điều tra sự cố, mất bảy giờ đầu mỗi
ngày là khiếm khuyết thật: "cho tôi xem mọi việc đã xảy ra hôm đó" im lặng
bỏ sót ca đêm.

**Chủ dự án chọn hướng: mốc ngày tính theo giờ Việt Nam.** Không đổi hợp
đồng (`format: date` giữ nguyên), không đổi giao diện.

**Lỗi có ở HAI endpoint**, cùng một hàm `parseDate` chép đôi:
`GET /admin/audit-log` và `GET /admin/orders`. Gộp về
`types.ParseDay` + `types.EndOfDay` trong kernel.

**Dùng `FixedZone` chứ không `LoadLocation("Asia/Ho_Chi_Minh")`**, có lý
do: `LoadLocation` cần cơ sở dữ liệu múi giờ trên máy chủ, mà ảnh container
tối giản thường không có — xử lý cẩu thả là rơi về UTC, tức đúng lỗi này
quay lại nhưng CHỈ ở môi trường triển khai. Việt Nam giữ +07:00 từ 1975 và
không có giờ mùa hè, nên múi giờ cố định là mô tả đúng.

**Kiểm chứng bằng cách phá, và một lần phá SAI đã dạy được điều gì đó.**
Đưa handler đơn hàng về `time.Parse` làm một bài test đỏ — nhưng đọc kỹ thì
nó đỏ vì `time.Parse("")` báo lỗi với chuỗi rỗng (bộ lọc tùy chọn thành bắt
buộc), KHÔNG phải vì múi giờ. Tức là phần nối dây của endpoint đơn hàng vẫn
chưa được kiểm. Đã viết bài riêng cho nó, rồi phá lại bằng một hàm giữ
nguyên xử lý chuỗi rỗng và chỉ đổi múi giờ — lần này đỏ đúng lý do.

Bốn bài đơn vị cho `types.ParseDay`/`EndOfDay`, trong đó có bài khóa
giả định "múi giờ không đổi theo mùa" — đổi sang một múi giờ CÓ giờ mùa hè
thì mốc ngày lệch một tiếng trong nửa năm, kiểu lỗi chỉ lộ theo mùa.

**P3-23 — đã xong (05/09).** BỎ `OUT_OF_STOCK` khỏi `Offer.status`, chứ
không cài nốt event. Chủ dự án quyết hướng này.

**Vì sao không cài `inventory.depleted`.** Cửa hàng HÔM NAY đã đúng:
`ProductOffer.IsSellable = offer ACTIVE && còn hàng`, tính lúc đọc. Thêm
một trạng thái dẫn xuất vào offer là lưu một sự thật ở hai nơi — chính chú
thích của struct `Offer` đã viết "hai nơi cùng lưu một sự thật thì sớm
muộn chúng lệch nhau", rồi enum lại đi ngược.

**Và cài nó sẽ THÊM một kiểu hỏng chưa từng có.** Event chết sau 5 lần thử
là bị `dead_lettered_at` vĩnh viễn. Một `inventory.replenished` chết thì
offer kẹt `OUT_OF_STOCK`, mà `IsSellable = o.IsSellable() && inStock` nên
offer thành KHÔNG BÁN ĐƯỢC dù kho đầy hàng — nhà bán mất doanh thu, không
lỗi nào báo. Hôm nay điều đó không thể xảy ra.

**Yêu cầu sản phẩm không mất gì.** "Hết hàng vẫn hiển thị để khách đăng ký
nhận thông báo" (design-system.md 4.1) vẫn đúng: offer hết hàng ở trạng
thái `ACTIVE` nên vẫn hiện, chỉ `is_sellable` tắt.
`TestOutOfStockOfferIsNoLongerSellable` đã khóa đúng ba điều đó — hiện, không
mua được, không thắng buy box. Phá `IsVisibleToCustomer` → đỏ ngay.

**Migration 000040 SIẾT ràng buộc CHECK.** Sửa mỗi code là chưa đủ: ràng
buộc cũ vẫn cho ghi `'OUT_OF_STOCK'`, và một bản ghi như vậy lọt vào thì
domain không còn trạng thái tương ứng — offer vừa không bán được vừa không
hiển thị, âm thầm biến mất khỏi trang. Siết lại biến hỏng-âm-thầm-lúc-đọc
thành lỗi-ồn-ào-lúc-ghi. Kiểm trên database thật: INSERT
`status='OUT_OF_STOCK'` bị từ chối, `'ACTIVE'` qua. 0 bản ghi cần đổi, đúng
như dự đoán — giá trị này chưa bao giờ được ghi.

**Cùng bị xóa:** `Offer.MarkOutOfStock`, `Offer.MarkBackInStock`,
`Service.MarkOutOfStock`, `Service.MarkBackInStock` — toàn bộ là code chết.

**Phát hiện ngoài phạm vi — nay ĐÃ LÀM, xem P3-24 dưới đây.**
`SellerOffer.is_sellable` được đặt bằng `o.Status() == StatusActive`, tức
KHÔNG tính tồn kho — trong khi chú thích của chính trường đó dặn "đừng suy
lại từ status ở giao diện". Nghĩa là Seller Center chưa bao giờ có tín hiệu
"hết hàng", cả trước lẫn sau thay đổi này; bỏ nhãn `OUT_OF_STOCK` không lấy
mất gì đang chạy.

### P3-24 — "khách mua được không" có BA câu trả lời khác nhau `[XONG 06/09]`

Đi trả nốt món nợ P3-23 ghi lại ở trên, và hóa ra nó lớn hơn một dòng gán.

**Quy tắc có ba đầu vào thuộc ba module** — trạng thái offer
(`marketplace`), tồn kho (`inventory`), trạng thái nhà bán (`seller`) — nên
mỗi nơi cần trả lời đều tự ghép lấy phần mình có. Đếm ra ba bản:

```text
buy box          status + nhà bán + tồn kho   đúng
trang sản phẩm   status + tồn kho             THIẾU nhà bán
Seller Center    status                        THIẾU cả hai
```

**Dòng thứ hai là lỗi CHƯA ai ghi:** đình chỉ một nhà bán không đổi trạng
thái offer của họ (`seller.Suspend` chỉ sửa aggregate Seller), nên offer vẫn
`ACTIVE`, vẫn hiện, vẫn `is_sellable: true`. Đúng dấu hiệu mà chú thích của
`ProductOffer.IsSellable` đã mô tả cho trường hợp hết hàng — nhãn "Đề xuất"
biến mất trong khi nút "Thêm vào giỏ" vẫn sáng — chỉ là ở vế nhà bán thì
chưa ai đi kiểm. Đặc tả của `Offer.is_sellable` vốn đã khai đủ cả ba đầu
vào, nên đây là cài đặt lệch hợp đồng, không phải đặc tả thiếu.

Giỏ hàng KHÔNG bị ảnh hưởng: `cart` tra `SellerActive` riêng và đã chặn
đúng. Nên hậu quả dừng ở chỗ khách bấm mua rồi mới bị giỏ báo không mua
được, không có tiền nào chảy sai.

**Cách sửa: một hàm, ba nơi gọi.** `domain.CanCustomerBuy(offer, inStock,
sellerActive)`. `SelectBuyBox` nay nhận thêm `InStock` trên ứng viên thay vì
để tầng application lọc trước — để cả ba đi qua CÙNG một hàm thì không còn
gì để lệch. Thêm `application.ListSellerOffers` và `SellableNow` để tầng
HTTP của nhà bán KHÔNG phải tự ghép quy tắc (nó không có hai đầu vào kia, và
đó chính là lý do nó ghép sai).

**Tra nhà bán dùng chung một bộ nhớ đệm với buy box.** Bản đầu để mỗi bên tự
tra, tức hỏi database hai lần cùng một câu trong cùng một request — trên
đúng đường nóng nhất của cửa hàng. `buyBoxes` nay nhận cache từ bên gọi.

**Kiểm chứng bằng cách phá, bốn lần, mỗi lần một tầng:**

- Trả `toSellerOffer` về `status == ACTIVE` → bài API đỏ ở CẢ hai kịch bản
  hết hàng và đình chỉ.
- Trả `ListProductOffers` về `IsSellable() && inStock` → đỏ ở kịch bản đình
  chỉ, và đỏ từ phía NGƯỢC LẠI: lần này nhà bán nói `false` còn khách nói
  `true`. Bất biến bắt được lỗi từ cả hai đầu.
- Bỏ `is_sellable` khỏi huy hiệu Seller Center → bài đơn vị TS đỏ.
- Bỏ nốt ở giao diện rồi chạy trình duyệt → e2e đỏ đúng hình dạng lỗi cũ:
  offer hết sạch hàng vẫn đeo huy hiệu xanh "Đang bán".

**Kiểm trên hệ thống THẬT** (API + worker + hai giao diện, PostgreSQL có dữ
liệu): đưa tồn kho một SKU về 0 qua chính endpoint của nhà bán, rồi đọc cả
hai endpoint — `status=ACTIVE, is_sellable=false` ở cả hai, offer vẫn hiện.
12/12 bài e2e xanh.

**Việc còn nợ, CHƯA làm:** `AvailableForSKUs` trả tổng theo SKU chứ không
tách theo chủ sở hữu, nên nhà bán A hết hàng vẫn `is_sellable: true` khi nhà
bán B còn hàng cho cùng SKU. Giữ nguyên có chủ ý ở thay đổi này — tách ở góc
nhìn nhà bán mà không tách ở góc nhìn khách là dựng lại đúng chỗ lệch vừa
xóa. Sửa đúng phải đổi cả hai cùng lúc, và cần quyết định nghiệp vụ trước:
buy box hôm nay cũng chọn theo tồn kho mức SKU.

**P3-4 — đã xong (05/09).** `429` và `Retry-After` vốn đã có; phần thiếu
là bộ `X-RateLimit-Limit / -Remaining / -Reset`.

**CORS đã khai ba tiêu đề đó trong `Access-Control-Expose-Headers` từ
trước** — trình duyệt sẵn sàng đọc thứ chưa ai gửi.

**Gắn cho MỌI lượt, không riêng lượt bị chặn.** Đó mới là công dụng: client
thấy hạn mức cạn dần thì tự giãn nhịp, thay vì gõ tới khi ăn 429 rồi mới
biết. Phá thử bằng cách chỉ gắn ở nhánh 429 — bài test đỏ ngay từ lượt đầu.

**Đường ĐĂNG NHẬP cố ý KHÔNG có bộ tiêu đề này.** Bộ đếm ở đó đếm lượt
THẤT BẠI, và nói "còn 2 lượt nữa" là đưa cho kẻ rải mật khẩu đúng ngân
sách để đi chậm mà không bao giờ chạm ngưỡng. Không nói thì nó phải tự dò,
mà dò nghĩa là ăn 429 — tức là lộ diện. Người dùng thật không mất gì: đăng
nhập đúng thì không chạm hạn mức, và khi bị chặn vẫn có `Retry-After`.

**`Retry-After` sửa lại cho đúng cửa sổ TRƯỢT.** Trước đây luôn báo trọn
độ dài cửa sổ. Nhưng chỗ trống đầu tiên xuất hiện khi lượt CŨ NHẤT rơi ra,
nên bị chặn ở giây thứ 55 của cửa sổ 60 giây thì chỉ cần chờ 5 giây, không
phải 60. Báo dư là bắt người bị chặn oan ngồi đợi lâu hơn cần thiết.

**`X-RateLimit-Reset` là Unix timestamp** theo đúng đặc tả đã khai. Đặc tả
nay ghi thêm: client nên chờ theo `Retry-After` (số giây tương đối, miễn
nhiễm lệch đồng hồ) chứ đừng chờ theo mốc tuyệt đối đó.

**Vẫn còn giới hạn đã biết:** bộ đếm nằm trong bộ nhớ, N bản sao = N lần
hạn mức — xem P3-16, và nó cần Redis nên chưa làm.

**P3-20 — đã xong (05/09).** Bỏ `buy_box_offer` và `other_offers_count`
khỏi `ProductDetail` trong đặc tả, kèm lý do ngay tại chỗ.

**Dòng cũ trong bảng ghi sai chỗ:** hai trường nằm ở `ProductDetail`, không
phải `SKUSummary`. `SKUSummary` vốn sạch — nó đã có sẵn chú thích giải
thích vì sao KHÔNG có `available`.

**Và đây không phải "trường chưa cài".** Buy box quyết theo SKU:
`GetBuyBox(skuID)`. Một chiếc áo có SKU size S, M, L; mỗi size là một cuộc
cạnh tranh riêng giữa các nhà bán và người thắng có thể KHÁC nhau. Trường
buy box ở mức sản phẩm buộc máy chủ chọn bừa winner của một size rồi trình
bày nó như winner của cả sản phẩm — sai với khách đang xem size khác.
`other_offers_count` cũng vậy: đếm offer của size nào?

Nghĩa là cài trường này vào sẽ tạo ra một lỗi mới, chứ không phải trả nốt
món nợ cũ. Cùng nhóm quyết định với `price_from` (2.10): dữ liệu offer
không nhồi vào danh mục.

**Cửa hàng vốn đã làm đúng** — `products/[productId]/page.tsx` lọc offer
theo `sku_id` của size đang chọn rồi lấy `is_buy_box` trong đó. Không có
client nào mất gì khi bỏ hai trường: chúng chưa bao giờ được trả.

Ghim ở HAI tầng để không ai "cài nốt trường đặc tả còn thiếu": kiểm hợp
đồng ở `api_contract_test.go` và bài đơn vị ở `handler_test.go`. Phá thử
bằng cách trả `buy_box_offer` trong `productDetail` — cả hai đỏ.

Chú thích trong `dto.go` cũng sửa lại: nó ghi `buy_box_offer → module
inventory + marketplace (giai đoạn 3)`, đọc như một lời hứa sẽ làm sau.

**Còn lại trong nhóm này, CHƯA làm:** `size_recommendation` vẫn nằm trong
đặc tả và chưa bao giờ được trả. Khác hai trường trên ở chỗ nó là quyết
định sản phẩm, không phải ranh giới module — và "gợi ý size theo lịch sử
mua" nằm đúng vào nhóm tính năng chủ dự án đã gạch khỏi phạm vi. Cần chủ
dự án quyết: bỏ khỏi đặc tả, hay giữ như việc còn nợ.

**P3-12 — đã xong (05/09).** `listMyOrders` phân trang theo KHÓA
`(placed_at, id)`, không còn theo offset.

**Lỗi đã tái hiện trước khi sửa**, không phải suy luận. Đọc trang 1
(`limit=3`), đặt thêm một đơn, rồi đọc trang 2 bằng con trỏ trả về:

```text
trang 1: [...AATSEY0BAKYRPM71KS ...AKNFSJQZVJJBBP90XJ ...AV6J0RDFNWJP5KAYZ0]
trang 2: [...AV6J0RDFNWJP5KAYZ0 ...B3ASYJPJ6SQB1M5J2R ...B8WCPJH1WVM4FW9APP]
```

Đơn cuối trang 1 quay lại làm đơn đầu trang 2. Offset đếm theo VỊ TRÍ
trong danh sách sắp `placed_at DESC`, nên đơn mới chèn vào đầu đẩy mọi bản
ghi lùi một bậc. Chiều ngược lại tệ hơn vì im lặng: bản ghi rời khỏi tập
lọc thì một đơn bị NHẢY QUA và không bao giờ hiện ra.

**Mốc phải gồm CẢ `id`, không riêng `placed_at`.** Đơn tạo trong cùng một
transaction dùng chung `now()` của PostgreSQL, và nhập liệu hàng loạt thì
cả lô chung một mốc. So riêng `placed_at` thì trang sau hỏi "đơn nào cũ
hơn mốc" và loại sạch những đơn cùng mốc — kể cả đơn chưa ai đọc. Phá thử
đúng chỗ này: 7 đơn cùng mốc, đi hết các trang chỉ gặp 2.

`ORDER BY` cũng phải khớp ĐÚNG thứ tự phép so sánh. Bỏ `id DESC` khỏi
`ORDER BY` mà vẫn so theo cặp thì vừa lặp vừa sót.

**Không ký con trỏ, có cân nhắc.** Mốc chỉ chọn vị trí trong danh sách đơn
của CHÍNH người gọi — `customer_id` luôn lấy từ token, không từ request —
nên sửa mốc cùng lắm nhảy tới chỗ khác trong lịch sử của chính mình. Con
trỏ sai định dạng trả `400` chứ không đọc lại từ đầu: đọc lại từ đầu làm
client tưởng đang ở trang sau, nhận về trang đầu, rồi lặp vô hạn.

**Index `order_customer_idx (customer_id, placed_at DESC)` có sẵn** và
phục vụ thẳng dạng truy vấn này. Đây là chỗ khóa hơn hẳn offset kể cả khi
dữ liệu đứng yên: offset vẫn phải đọc rồi bỏ đi `offset` bản ghi đầu.

**Mặt public của module bỏ luôn tham số phân trang** (`ListCustomerOrders`
giờ chỉ nhận `limit`). Nó chưa có bên gọi nào; bày ra API phân trang chưa
ai dùng thì hoặc phải bịa hình dạng con trỏ, hoặc phải giữ offset — mà
offset chính là lỗi vừa sửa.

**Một chú thích đã bị SỬA LẠI vì không kiểm chứng được.** Bản đầu viết
rằng ghi mốc theo nano-giây sẽ làm bản ghi ở ranh giới trang lặp hoặc biến
mất. Phá thử: đổi sang nano-giây, không bài test nào đỏ — và đúng là
không thể đỏ, vì `placed_at` luôn đọc lên từ PostgreSQL nên đã tròn
micro-giây sẵn. Chú thích nay nói đúng lý do thật: micro-giây khớp độ phân
giải của `timestamptz`, thế thôi.

**Đặc tả đã mô tả đúng từ đầu** ("offset… gây lặp/nhảy bản ghi") — lại là
phần cài đặt lệch khỏi hợp đồng, giống hệt P3-11. Bổ sung vào đặc tả: con
trỏ là chuỗi ĐỤC, client không được tự dựng hay tự cộng.

**P3-11 — đã xong (05/09).** Lọc `status` của `listMyOrders` đi thẳng vào
truy vấn: `AND ($2 = '' OR status = $2)`, một câu lệnh cho cả hai trường
hợp thay vì dựng SQL động theo nhánh — nhánh ít dùng hơn là nhánh không ai
kiểm.

**Hậu quả thật tệ hơn dòng mô tả cũ trong bảng.** "Một trang trả ít hơn
`limit`" mới là trường hợp nhẹ. Khi CẢ trang bị loại thì `data` rỗng trong
lúc `has_more` vẫn `true`, và client thường coi trang rỗng là hết dữ liệu
rồi dừng phân trang — khách mất phần lịch sử còn lại mà không có lỗi nào
báo. Kiểm chứng bằng cách khôi phục lối lọc cũ: `{"data":[],"pagination":
{"next_cursor":"1","has_more":true}}`.

**Trạng thái gõ sai nay trả 400** kèm danh sách giá trị hợp lệ, chứ không
phải danh sách rỗng — rỗng trông giống "khách chưa có đơn nào" chứ không
giống "bạn gõ sai". Tập trạng thái đóng nằm ở domain (`Status.IsValid`),
không phải ở handler.

**Ba lỗi trong CHÍNH BỘ TEST, tìm ra nhờ phá code thật.** Bản test đầu vẫn
XANH khi lối lọc cũ được khôi phục — tức là nó không chứng minh gì:

1. SQL dựng dữ liệu huỷ 3 đơn MỚI NHẤT, tức một khối liền nhau, chứ không
   xen kẽ như chú thích nói. Trang đầu khi đó toàn `CANCELLED`, nên lọc
   trong truy vấn và lọc sau khi đọc cho ra CÙNG kết quả.
2. `UPDATE ... WHERE guest_email = lower($2)` không khớp bản ghi nào:
   `guest_email` lưu NGUYÊN VĂN chuỗi khách gửi, còn `customer.email` mới
   là cột lưu chữ thường. Không đơn nào được gắn vào khách, và bài test
   chạy trên danh sách rỗng.
3. `placed_at` của các đơn quá sát nhau, trong khi truy vấn sắp theo cột
   đó — thứ tự do PostgreSQL tuỳ chọn.

Nay dữ liệu xen kẽ một-một, `placed_at` cách nhau hẳn một phút, và có chốt
chặn: dựng xong mà không đủ 2 đơn mỗi trạng thái thì `t.Fatalf` ngay.

**P3-19 — đã xong (20/08).** `GET /api/v1/sellers?ids=` tra hồ sơ nhà bán
theo LÔ, công khai, không cần đăng nhập.

Tra theo lô chứ không phải `/sellers/{id}`: trang sản phẩm hiện N offer của
N nhà bán, và một endpoint đơn lẻ buộc trang gọi N lần. Endpoint offer vẫn
CHỈ trả `seller_id` — ghép dữ liệu là việc của TRANG.

**Handler tách hẳn khỏi bản quản trị, và đó là ranh giới bảo mật.** Hồ sơ
quản trị có tên pháp lý, mã số thuế, email, số điện thoại và tỷ lệ hoa
hồng; endpoint này không có Auth nên bất kỳ ai cũng gọi được. Dùng chung
một struct rồi lọc bằng `omitempty` là cách rò rỉ kinh điển: thêm một
trường vào hồ sơ quản trị, quên cập nhật bộ lọc, và nó ra ngoài mà không
ai biết. Ở đây trường công khai được LIỆT KÊ RA, nên thêm trường mới mặc
định là KHÔNG lộ.

Test kiểm danh sách TRẮNG (chỉ ba trường được phép) chứ không phải danh
sách đen, và quét cả thân response tìm giá trị nhạy cảm. Xác nhận đỏ khi
cố tình thêm `email` và `commission_rate_bp`.

**P3-21 — đã xong (20/08).**

Phát hiện khi xem kết quả render thật sau khi nối tên nhà bán. Trang liệt
kê offer của MỌI SKU thuộc sản phẩm, lẫn lộn, không nói offer nào ứng với
màu/size nào:

```text
469.000 ₫ · Đề xuất · Lumière · Chính hãng
490.000 ₫ · Đề xuất · Lumière · Chính hãng
390.000 ₫ · Đề xuất · Lumière · Chính hãng
```

Khách chọn theo giá mà không biết mình đang mua size nào. Với thời trang
thì đó không phải chi tiết phụ — màu và size LÀ thứ khách quyết định.

Cả ba đều hiện "Đề xuất" cũng vì lý do này: buy box tính theo TỪNG SKU nên
mỗi SKU có một offer thắng, và gộp ba SKU vào một danh sách thì cả ba cùng
thắng. Nhãn đúng ở tầng dữ liệu, vô nghĩa ở tầng hiển thị.

Cần: chọn màu → chọn size → mới lọc offer theo SKU đã chọn. Dữ liệu đã có
sẵn (`product.variants[].skus[]` và `offer.sku_id`); thiếu là ở giao diện.

**Đã dựng lại thành ba bước, đúng thứ tự khách nghĩ: màu → size → nhà bán.**
Màu và size xác định MÓN HÀNG (một SKU); nhà bán chỉ là mua món đó của ai.

Việc gom biến thể phẳng thành cây màu → size nằm ở `lib/variant-selection.ts` dưới
dạng hàm THUẦN, có test riêng chạy không cần trình duyệt (10 test). Giao
diện chỉ còn hiển thị và nối sự kiện.

Ba quyết định đáng ghi lại:

1. **Hết hàng thì HIỆN, không ẩn.** Ẩn size hết hàng làm khách kết luận
   thương hiệu không làm size của mình rồi rời đi, thay vì biết là tạm hết.
2. **Đổi màu thì GIỮ NGUYÊN size** nếu màu mới có size đó. Khách nghĩ "tôi
   mặc M, cho tôi xem M màu xanh". Đây cũng là chỗ dễ sinh lỗi im lặng
   nhất: giữ nguyên `sku_id` cũ thì khách tưởng đang xem màu xanh nhưng
   mua đúng chiếc áo trắng.
3. **Chọn sẵn tổ hợp MUA ĐƯỢC**, không phải cái đầu tiên. Mở trang ra mà
   mặc định đã hết hàng là bắt khách làm thêm một bước chỉ để về trạng
   thái dùng được.

**P3-22 — `Color` và `Size` mới là chuỗi (20/08).**

Đặc tả từng khai chúng là object — `Color {name, hex_code, color_family}`
và `Size {value, system, label}` — nhưng domain giữ thuộc tính biến thể
trong một map `{color, size, ...}` và không có chỗ cho những trường đó.
Đặc tả đã sửa về đúng sự thật; đây là việc còn thiếu, không phải lỗi.

Cái mất là thật, và lý do nằm ngay trong chính đặc tả cũ:

- `hex_code` — "khách chọn theo màu nhìn thấy, không theo tên". Bộ chọn
  màu hiện là chữ; ô màu thật dễ dùng hơn hẳn với hàng thời trang.
- `system` — "M của thương hiệu A khác M của thương hiệu B, và 38 giày
  khác 38 quần". Không có hệ size thì bảng quy đổi không dựng được, và
  đó là một nguyên nhân hoàn hàng.

Cần thêm trường ở domain + migration + chỗ nhập ở admin, nên không gộp
vào việc dựng lại luồng chọn hàng.

**Nửa `system` xong (07/09) — và nó KHÔNG cần trường mới nào.**

Đoạn trên đoán sai. Đọc mã thì hệ size đã có đủ từ trước:
`catalog.SizeChart` có `system` (ALPHA/NUMERIC/EU/US/UK/JP/FREE) cùng số
đo thực tế, `Product.SizeChartID` trỏ tới nó, và hai sản phẩm thật trong
DB đều gắn bảng size đúng. Không thiếu trường, thiếu ĐƯỜNG RA.

Thứ thực sự sai là một trường được khai ba nơi và không nơi nào điền:

```text
api/paths/storefront.yaml:142   hứa đích danh `size_chart`
api/components/schemas.yaml     ProductDetail.size_chart
dto.go:53                       SizeChart *sizeChart
                                → toProductDetail KHÔNG bao giờ gán
catalog.GetSizeChart            đủ ba tầng, KHÔNG ai gọi
```

Và không có endpoint bảng size nào khác, nên khách không có đường nào tới
số đo — trên chính thứ mà `docs/01-business/kpi.md` mục 3 gọi là nguyên
nhân hoàn hàng số một.

Lần thứ SÁU cùng một dạng lỗi: `payment_method` (P3-9), `TaxAmount`
(PH-40), `email_verified_at` (P3-15), `sla_deadline` (P3-17), rồi
`size_chart`. Bốn trong sáu lần kèm theo một hàm domain không ai gọi.
Xem "Trường không ai điền" ở cuối tài liệu này.

Đã nối: `CatalogPort.GetSizeChart` → `Service.SizeChartOf` → handler.
Chỉ ở CHI TIẾT sản phẩm, không ở danh sách (ở đó nó là N+1 và đặc tả cũng
không khai). Sản phẩm không cần bảng size (túi, phụ kiện) không gọi
catalog. Lỗi catalog KHÔNG chặn trang: thiếu số đo còn hơn không mua được.

Kiểm chứng trên hệ thống thật, cùng một sản phẩm, cùng một DB:

```text
mã trước:  "size_chart" không có trong response
mã sau:    system=ALPHA, entries=[S/M/L], nguc 86-90, eo 70-74 (cm)
```

**Còn lại của P3-22: `hex_code` — BỊ CHẶN, và không phải vì thiếu trường.**

Mã màu phải do người bán NHẬP: khác `color_family`, nó không suy ra được
từ tên (`color_family` đã có sẵn — migration 000038 suy ra từ tên và đánh
chỉ mục GIN, nên lọc theo nhóm màu đã chạy).

Về lưu trữ thì KHÔNG cần migration: `color_family` nằm trong map
`attributes` (JSONB), nên `color_hex` cũng vậy. Backlog đoán sai điểm này
lần thứ hai.

Cái chặn thật là **không có đường NHẬP nào cả** — xem P3-25. Thêm
`color_hex` vào hợp đồng API lúc này sẽ là **lần thứ bảy** của đúng dạng
lỗi mà mục 8 vừa liệt kê: một trường không ai điền được. Nên không thêm.

**Đã làm (11/09), ngay sau khi P3-25 mở được chỗ nhập liệu.**

```text
AttrColorHex       "color_hex" trong attributes, như color_family
NormalizeColorHex      kiểm ^#[0-9A-Fa-f]{6}$, chuẩn hóa CHỮ HOA
khóa định danh     LOẠI hex ra, cùng lý do với color_family
Variant.color_hex  trả ra cửa hàng, omitempty
```

Ba quyết định đáng ghi:

1. **TÙY CHỌN.** Bắt buộc sẽ chặn mọi sản phẩm hiện có và mọi nhà bán chưa
   kịp lấy mã màu. Thiếu hex thì giao diện hiện ô chữ như cũ.
2. **Từ chối dạng rút gọn `#FFF`** dù hợp lệ trong CSS: nó tạo hai cách
   viết cho cùng một màu, và phép so sánh chuỗi ở mọi nơi khác sẽ coi
   chúng là hai màu khác nhau. Cùng lý do với việc chuẩn hóa chữ hoa.
3. **KHÔNG vào khóa định danh biến thể.** Hai biến thể cùng màu "Đen" mà
   mã màu khác nhau không phải hai biến thể — đó là một lần nhập sai, và
   đưa hex vào khóa sẽ cho cả hai cùng tồn tại. Bài dễ bỏ sót nhất, nên
   có test riêng.

Bài chuỗi P3-25 nay đi luôn cả mã màu: nhà bán nhập `#1b2a49` chữ thường,
khách nhận `#1B2A49`.

**P3-31 — không hạn đổi trả nào được cưỡng chế (11/09).**

Tìm ra bằng lượt rà thứ hai: quét mọi THUỘC TÍNH khai trong đặc tả rồi đối
chiếu với thẻ `json` trong Go. 175 trường không ai điền — nhưng phần lớn
thuộc module chưa tồn tại (creator, content, supply-chain), tức Phase 2
chứ không phải chỗ hở. Lọc lấy cái thuộc luồng ĐANG chạy thì còn
`can_return` và `return_deadline`, và `return_deadline` kèm đúng lý do cần:
"Quan trọng với thời trang — khách cần biết còn bao lâu".

Đào tiếp thì lỗ hổng lớn hơn nhiều trường thiếu:

```text
returns.XinTra   chỉ kiểm `don.DaGiao` — KHÔNG kiểm hạn nào cả
DonHang          chỉ có `DaGiao bool`, không mang mốc giao
DaGiao           true cho CẢ đơn COMPLETED
```

`COMPLETED` nghĩa là đã hết hạn đổi trả và số dư nhà bán ĐÃ chuyển sang
khả dụng. Cho trả sau mốc đó là hoàn tiền cho khách trong khi nhà bán đã
rút được — đúng thứ mà chú thích của `Order.Complete` gọi là "rất khó thu
hồi". Nói cách khác: hạn đổi trả tồn tại để quyết định khi nào TRẢ TIỀN
nhà bán, nhưng không ai dùng nó để quyết định khi nào TỪ CHỐI khách.

**Một nguồn, BA nơi đọc.** `ReturnWindow` là hằng số trong
`fulfillment/application`, mà `returns` không import sâu được (R1). Đưa
vào cấu hình vận hành `returns.window_hours`:

```text
fulfillment   khi nào chuyển tiền cho nhà bán
returns       khi nào TỪ CHỐI yêu cầu quá hạn
order         nói cho KHÁCH còn bao lâu (can_return, return_deadline)
```

Ba hằng số riêng nghĩa là màn hình nói một đằng và hệ thống xử một nẻo.

Mốc giao nằm ở `fulfillment_order`, mà `order` không hỏi ngược
(ADR-0007). Nhưng order ĐÃ nghe `fulfillment.progress_changed` để tính
trạng thái tổng hợp, nên nó là nơi duy nhất biết "mọi gói đã giao lúc nào"
mà không phá ranh giới — thêm cột `order.delivered_at` (migration 000049),
ghi MỘT lần khi chuyển sang DELIVERED.

**Thiếu dữ liệu thì KHÔNG chặn.** Đơn cũ không có mốc giao, bản dựng chưa
nối cấu hình không có hạn — cả hai đều cho qua. Chặn oan một yêu cầu hợp
lệ vì thiếu dữ liệu lịch sử là từ chối quyền của khách do lỗi hệ thống;
còn cho lọt thì chỉ xảy ra với dữ liệu cũ.

---

**P3-30 — hủy cả ĐƠN không nhả kho (11/09).**

Tìm ra bằng một lượt rà có hệ thống: quét mọi hằng số event xem cái nào
khai mà không ai dùng. Bảy cái, nhưng phải phân biệt HỞ với THỪA — khai
một event không ai cần là rác, và quy tắc dự án cấm dựng theo lý do "sau
này có thể cần".

```text
order.placed         55 lần trong docs — nhưng đặc tả dùng nó cho đúng ba
                     việc mà checkout.completed đang làm. HAI TÊN cho một
                     mốc, không phải chỗ hở. Thêm vào sẽ là event thứ hai
                     cho cùng một thời điểm.
order.cancelled      17 lần — CHỖ HỞ THẬT
```

`CancelOrderAsAdmin` ghi audit, đổi trạng thái, rồi im lặng. Đường VÀO kho
có từ lâu (Reserved → Committed khi đặt hàng); đường RA chỉ mở khi đơn
THỰC HIỆN bị hủy — và không gì hủy chúng theo đơn hàng. Nên hàng nằm mãi
ở trạng thái cam kết: có thật trên kệ nhưng hệ thống coi là đã hứa cho một
đơn không còn tồn tại.

Chú thích của `inventory.ReleaseOnFulfillmentCancelled` đã mô tả CHÍNH XÁC
lỗi này cho đơn thực hiện, kèm lần kiểm chứng bằng đơn thật ngày 20/08:
"đặt 5 món rồi hủy, tồn kho đứng nguyên 15 khả dụng / 5 cam kết. Không
lỗi, không log."

Nối một mắt xích, tái dùng hai mắt đã kiểm chứng:

```text
order.cancelled  →  fulfillment hủy các FO  →  fulfillment.cancelled
                                            →  inventory nhả kho (đã có)
```

**KHÔNG nối thẳng order → inventory**, dù ngắn hơn: đó sẽ là đường nhả THỨ
HAI cho cùng một việc, và hai đường nhả nghĩa là sớm muộn nhả hai lần.

`CancelByOrder` bỏ qua đơn thực hiện không hủy được (đã bàn giao) thay vì trả
lỗi: máy trạng thái đã chặn đúng chỗ, và trả lỗi sẽ làm event kẹt trong
hàng đợi khiến những gói CÒN hủy được cũng không hủy.

Đo trên dữ liệu thật: 0 đơn CANCELLED, nên chưa mất hàng thật — lỗ hổng có
thật nhưng chưa ai chạm tới.

---

**P3-29 — vế CHI PHÍ của mảng vận chuyển (08/09).**

Từ ADR-0018, phí vận chuyển khách trả được ghi là doanh thu nền tảng. Vế
còn lại — khoản nền tảng TRẢ hãng — chưa có bút toán nào, nên:

```text
doanh thu nền tảng   bị THỔI LÊN đúng bằng chi phí chưa ghi
lãi/lỗ vận chuyển    không đọc được — con số duy nhất trả lời
                     "thu phí ship như vậy là lãi hay lỗ" không tồn tại
```

```text
SHIPPING_EXPENSE   chi phí đã phát sinh   (CHI PHÍ)
CARRIER_PAYABLE    nợ hãng chưa trả       (NỢ PHẢI TRẢ)
ghi lúc BÀN GIAO   nghĩa vụ phát sinh khi hàng rời kho
```

Tách khỏi `FEE_EXPENSE` (phí cổng thanh toán): gộp lại thì báo cáo không
tách được lãi/lỗ vận chuyển khỏi chi phí thanh toán, mà hai thứ đó do hai
quyết định kinh doanh khác nhau chi phối.

**Hệ thống KHÔNG biết giá thỏa thuận với hãng.** `feeSchedule` của fulfillment
là phí KHÁCH TRẢ, không phải giá nền tảng trả hãng — hai con số khác nhau,
và chênh lệch giữa chúng chính là thứ cần đo. Nên giá là **cấu hình vận
hành phải khai** (`fulfillment.carrier_cost_standard` / `_express`), mặc
định 0 = CHƯA KHAI, và chưa khai thì **không ghi bút toán nào**.

Đặt một con số mặc định sẽ làm lãi vận chuyển trông như một sự thật đã đo,
trong khi không ai đo cả. Có bài test riêng khóa điều này.

`fulfillment.progress_changed` lên **phiên bản 2** với `shipping_method`;
ba bên nhận sẵn có khai lại.

**Còn lại:** bút toán TRẢ TIỀN hãng (`DEBIT CARRIER_PAYABLE / CREDIT
PLATFORM_CASH`) chưa có, vì chưa có luồng chi trả cho hãng. Hệ quả phải
biết: `CARRIER_PAYABLE` sẽ chỉ TĂNG cho tới khi luồng đó tồn tại.

---

**P3-3 — chuỗi đầy đủ, và khoản tiền không nằm ở đâu (07/09).**

Bài này trước nay KHÔNG viết được: mắt xích PAYMENT không tồn tại.
`payment_intent` chỉ có từ PH-36 (06/09), và `order.paid` — thứ nối tiền về
với việc giao hàng — chỉ có từ ADR-0018 (07/09).

`internal/app/api_full_chain_test.go` đi hết chuỗi qua HTTP thật và
khẳng định TRẠNG THÁI TIỀN ở từng chặng, không chỉ mã HTTP:

```text
đặt đơn CARD   → đơn PENDING_PAYMENT, đơn thực hiện KHÓA,
                 sổ ghi KHÁCH NỢ, tiền mặt = 0
nhà bán giao   → BỊ CHẶN
webhook thu    → đơn PAID
phát event     → mở khóa, phải thu → tiền mặt
nhà bán giao   → được, rồi DELIVERED
kết            → Σ nợ = Σ có
```

**Và ngay lần chạy đầu nó tìm ra một lỗ thật:** số dư phải thu ra **âm
30.000 đ**. Bút toán doanh thu chỉ ghi tổng dòng HÀNG, nên **phí vận
chuyển khách trả không nằm ở đâu trong sổ cái cả** — nền tảng thu một
khoản tiền mà sổ sách không ghi.

Lỗ này có từ lâu và vô hình: trước ADR-0018, sổ ghi NỢ tiền mặt bằng tiền
hàng và không có gì đối chiếu lại. Chỉ khi bút toán thu tiền ghi CÓ khoản
phải thu đúng bằng số khách trả thì phần chênh mới lộ ra. Đây đúng là loại
lỗi mà một bài chuỗi đầy đủ sinh ra để bắt — không bài lẻ nào thấy được,
vì mỗi bên đều tự nhất quán.

Đã sửa: `checkout.completed` lên **phiên bản 3** với `shipping_fee`, và
`NewShippingRevenueEntry` ghi `DEBIT ACCOUNTS_RECEIVABLE / CREDIT
PLATFORM_REVENUE`. Bút toán RIÊNG của cả đơn, không gộp vào bút toán theo
từng nhà bán: chia phí cho từng bên là câu hỏi nghiệp vụ chưa có câu trả
lời. Ghi vào doanh thu nền tảng KHÔNG kết luận ai hưởng phần chênh — bút
toán chi phí trả hãng vận chuyển mới nói điều đó, và nó chưa tồn tại.

**Khoản GIẢM GIÁ: đúng như dự đoán, và lệch theo hướng NGƯỢC LẠI (08/09).**

`TestChuoiDayDuCoGiamGia` dựng đơn có mã giảm 10% rồi đi hết chuỗi. Kết
quả ngay lần chạy đầu:

```text
phải thu = 520.000  (hàng 490.000 + ship 30.000)
khách trả = 471.000  (đã trừ 49.000)
sau khi thu tiền: phải thu còn 49.000 — khách "nợ" vĩnh viễn một khoản
                                        không ai đòi
```

Phí vận chuyển làm phải thu THIẾU; giảm giá làm phải thu THỪA. Cùng một
gốc: bút toán doanh thu chỉ ghi tổng dòng HÀNG.

Đã sửa: `checkout.completed` lên **phiên bản 4** với `discount_amount`, và
`NewDiscountEntry` ghi `DEBIT PLATFORM_REVENUE / CREDIT ACCOUNTS_RECEIVABLE`.

**Và nó lộ ra lần thứ CHÍN của dạng lỗi mục 8.** `promotion` đã có sẵn quy
tắc chia khoản giảm — `AllocateCost` với ba bên chịu (nền tảng, nhà bán,
chia đôi) và bất biến "tổng luôn bằng đúng số tiền giảm". Kết quả được
tính rồi **không ai đọc**: `CostAllocations` không có bên tiêu thụ nào
ngoài chính module promotion, vì cổng giữa checkout và promotion vứt nó đi.

**Đã nối `CostAllocations` (08/09) — và nó tệ hơn "ghi nhầm bên".**

`TestKhuyenMaiDoNhaBanChiuPhaiGhiDungBenChiu` tạo chương trình
`CostBearer: SELLER` rồi áp mã. Kết quả: **HTTP 500**. `AllocateCost` với
bên chịu là nhà bán bắt buộc phải biết `sellerID`, mà cổng
checkout → promotion không truyền — nên mọi mã do nhà bán tự chịu chi phí
đều hỏng, không chỉ ghi sai sổ.

`ValidateRequest.SellerID` có sẵn từ đầu và **không ai điền** — lần thứ
MƯỜI của dạng lỗi mục 8.

Đã nối trọn đường:

```text
cổng ValidateCoupon   nhận sellerID, trả thêm BÊN CHỊU
checkout              đóng băng bên chịu (migration 000046)
khoanGiam             dùng giá trị thật thay cho "PLATFORM" gán cứng
checkout.completed    lên PHIÊN BẢN 5 với `discount_seller_id`
NewDiscountEntry      nhà bán chịu → DEBIT SELLER_PAYABLE(gian hàng)
                      nền tảng chịu → DEBIT PLATFORM_REVENUE
```

Giỏ trộn NHIỀU nhà bán không truyền `sellerID`: một mã do A tự chịu mà áp
lên hàng của B nghĩa là A trả tiền giảm giá cho người khác. Module
promotion tự từ chối những mã cần biết gian hàng.

**Và lần thứ HAI dính đúng một lỗi.** `withLines` bên checkout dựng lại
thực thể bằng cách liệt kê từng trường; tôi quên `DiscountBearer`, nên giá
trị ghi đúng xuống DB rồi bị XÓA TRẮNG ở lần đọc kế tiếp và ghi đè ngược.
Y hệt `withLineIDs` bên fulfillment quên `AwaitingPayment` hôm 07/09 — nhưng
bên đó có chú thích cảnh báo, bên này không.

Sửa tận gốc thay vì thêm một dòng: `Checkout.WithLines` **sao chép cả
struct** (`ban := *c`) nên không còn trường nào để quên. Chỉ làm được từ
trong package, vì các trường không xuất khẩu.

**Chương trình CHIA ĐÔI cũng đã xong (08/09).**

Bài `TestKhuyenMaiChiaDoiPhaiTruDungTyLe` dựng mã 50-50 và đo: nhà bán bị
trừ **0 đ**, nền tảng gánh trọn 49.000 đ. Sai theo hướng nhà bán không mất
tiền, nên không ai báo.

Một cột tên-bên-chịu không đủ: nó nói được "có chia" nhưng không nói mỗi
bên gánh bao nhiêu ĐỒNG. Phiên thanh toán nay đóng băng cả BẢNG PHÂN BỔ
(`discount_allocations` JSONB, migration 000047), event lên **phiên bản 6**
với `discount_allocations` thay cho `discount_seller_id` của v5, và sổ cái
ghi MỘT dòng NỢ cho mỗi phần.

Bất biến "tổng các phần bằng ĐÚNG số tiền giảm" được kiểm ở HAI chỗ —
checkout lúc áp mã, và `discountDebitLines` lúc dựng bút toán. Không thừa:
`NewLedgerEntry` chỉ kiểm Σ NỢ = Σ CÓ, nên một bảng phân bổ cộng thiếu vẫn
cân bằng, nó chỉ lặng lẽ đẩy phần chênh sang vế còn lại.

**Còn lại:** phân bổ theo TỪNG DÒNG hàng cho chương trình chia đôi. Hôm nay
`order_line_adjustment.cost_bearer` ghi "SHARED" cho cả dòng, trong khi sổ
cái đã chia đúng ở mức đơn. Hai nơi nói cùng một chuyện ở hai mức chi tiết
— đủ dùng cho đối soát mức đơn, chưa đủ nếu cần tách theo dòng.

---

Ghi vào `PLATFORM_REVENUE` khớp với thứ đang xảy ra với TIỀN hôm nay: bút
toán doanh thu trả nhà bán theo `SellerPayable` tính từ giá GỐC, nên phần
giảm thực tế do nền tảng gánh dù mã là của ai. Nó KHÔNG kết luận ai chịu —
nối `CostAllocations` vào là việc tiếp theo, và cần mở rộng cổng
checkout ↔ promotion.

**Đo trên dữ liệu thật:** 3192 đơn có phí ship (95.760.000 đ) chưa từng
vào sổ, nhưng phần lớn thuộc 3110 đơn đã bị đảo bút toán. Còn hiệu lực chỉ
**5 đơn / 150.000 đ**. `cmd/doisoatso` nay báo cả lớp này và CỐ Ý không tự
sửa: thêm một bút toán còn thiếu vào quá khứ là quyết định khác hẳn với
đảo một bút toán sai, và cần người quyết cho từng đơn.

---

**P3-28 — `checkout.completed` bị dùng như "đã trả tiền" (07/09).**

Đi tìm việc cho P3-3 (E2E đủ chuỗi) thì thấy chuỗi này đứt ở một chỗ khác
hẳn chỗ đang tìm. Chi tiết ở [ADR-0018](../adr/0018-checkout-completed-is-not-paid.md);
tóm tắt:

```text
payment.RevenueOnCheckoutCompleted    ghi doanh thu + PLATFORM_CASH
fulfillment.SplitOnCheckoutCompleted  tạo việc cho nhà bán
                                      ↑ cả hai treo trên MỘT event
                                        chỉ đúng nếu nó nghĩa là "tiền đã về"
```

Đo trên dữ liệu thật: **1.132.273.000 đ ghi NỢ `PLATFORM_CASH` cho 3110
đơn còn PENDING_PAYMENT**, trong khi đúng MỘT đơn thật sự đã trả tiền. Sổ
cái bất biến (ADR-0008) nên chỉ sửa được bằng bút toán đảo.

Và `docs/07-workflows/marketplace-order.md` mục 3 đã vẽ mốc đúng từ trước:
`Bus->>Ful: order.paid`. Event đó có trong sổ đăng ký với **0 nơi phát, 0
nơi nghe** — lần thứ bảy của dạng lỗi mục 8. `order.MarkPaid` đổi trạng
thái rồi im lặng.

Không có chỗ nào trong fulfillment kiểm tra thanh toán, nên nhà bán đưa
được đơn từ PENDING tới HANDED_OVER — hàng rời kho — cho một đơn CARD chưa
trả đồng nào. Với COD thì đây là hành vi ĐÚNG; phân biệt COD ↔ trả trước
chỉ diễn đạt được từ 06/09 khi P3-9 nối `payment_method`.

**Phần A2 đã triển khai (07/09).** Chủ dự án chọn A2 + B1 + dựng quy trình
đảo bút toán.

```text
order.MarkPaid          nay phát `order.paid` TRONG cùng giao dịch
checkout.completed      lên PHIÊN BẢN 2, thêm `payment_method`
fulfillment_order       thêm cột `awaiting_payment` (migration 000044, đổi tên ở 000063)
FulfillmentOrder.transition  chặn MỌI bước tiến khi đang khóa, trừ HỦY
fulfillment.UnlockByOrder    bên nhận `order.paid` mở khóa
```

Cửa chặn đặt ở `transition`, không rải ở từng use case: `Confirm`, `Pick`,
`Pack`, `HandOver`, `Deliver` đều đi qua đúng hàm đó. Rải ra năm chỗ là bảo
đảm chỗ thứ sáu — hàm thêm vào tháng sau — sẽ quên, và cái quên đó nghĩa là
hàng rời kho.

HỦY vẫn được phép: khách bỏ đơn chưa thanh toán là đường thoát phổ biến
nhất của chính những đơn đang bị khóa.

**Đây là lần đầu cơ chế phiên bản event của ADR-0016 được dùng thật.**
`WithVersion` chưa từng tồn tại — mọi event đều là phiên bản 1, nên cỗ máy
hoãn chưa bao giờ chạy. Nó chạy đúng như thiết kế và chi phí cũng đúng như
ADR-0016 đã ghi: SÁU bên nhận phải khai lại `MaxEventVersion`, kể cả năm
bên không dùng trường mới, kể cả bản giả trong test. Thiếu một khai báo là
dispatcher hoãn event cho tất cả.

**Migration mặc định FALSE, có chủ ý.** 3153 đơn cũ để trống
`payment_method` nên không suy ngược được đơn nào trả trước; đặt TRUE cho
tất cả sẽ khóa hàng nghìn đơn mà không ai mở nổi. Quy tắc mới chỉ áp cho
đơn tạo từ đây trở đi.

**Một lỗi tự gây ra, và chỗ nó bị bắt.** `withLineIDs` dựng lại thực thể từ
đầu và liệt kê từng trường; tôi quên `AwaitingPayment`, nên cờ ghi đúng xuống
database rồi bị XÓA TRẮNG lúc đọc lên. Chú thích ngay trên hàm đó đã cảnh
báo đúng tình huống này: "trường nào quên là trường đó bị xóa trắng khi
đọc — và lỗi chỉ lộ ra ở test đọc lại sau khi ghi". Bài e2e bắt được vì nó
đi qua ghi rồi đọc lại, không phải kiểm trong bộ nhớ.

**Phần B1 và dọn dữ liệu cũ đã xong (07/09).**

```text
ORDER_REVENUE      nay ghi NỢ ACCOUNTS_RECEIVABLE, không phải tiền mặt
PAYMENT_RECEIVED   bút toán mới: phải thu → tiền mặt, khi order.paid
REVERSAL           bút toán mới: đảo một bút toán đã ghi sai
cmd/doisoatso      công cụ đối chiếu + đảo hàng loạt, mặc định CHỈ BÁO CÁO
```

Chạy trên dữ liệu thật:

```text
trước:  PLATFORM_CASH  1.130.767.000 đ  (3110 đơn PENDING_PAYMENT)
sau:    PLATFORM_CASH      2.784.000 đ  (7 đơn đã thật sự đi tiếp)
Σ NỢ = Σ CÓ = 2.267.330.000            lệch 0
```

CỐ Ý chỉ đảo đơn PENDING_PAYMENT. Bảy đơn đã SHIPPED/PAID giữ nguyên: với
chúng "tiền đã về chưa" là câu hỏi mập mờ (COD thu lúc giao), và đảo một
bút toán mà không chắc nó sai là tạo ra đúng loại lỗi ngược lại.

**Ma trận E2E của luồng thanh toán** — sáu tình huống, bốn cái cuối là nơi
hệ thống phân phối hỏng theo kiểu không ai thấy:

```text
trả trước THÀNH CÔNG   TestThuTienXongThiMoKhoaGiaoHang · BB5
trả trước THẤT BẠI     TestMT_TraTruocThatBaiThiHangVanNamIm
COD                    TestDonCODGiaoDuocNgay · BB2
thu tiền ĐỒNG THỜI     TestMT_ThuTienDongThoiChiGhiMotLan (4 goroutine THẬT)
phát lại webhook       api_payment_webhook_test.go — đã có từ trước
phát lại order.paid    TestMT_PhatLaiOrderPaidKhongLamHaiLan · BB6
```

Sáu bất biến (BB1–BB6) viết thành test thay vì tài liệu — xem
`internal/e2e/payment_invariants_test.go`. Không module nào một mình kiểm
được chúng.

**Một trường GHI mà không ĐỌC, tự gây ra trong chính commit chống nó:**
`reverses_entry_id` viết xuống database mà hai đường đọc đều không nạp
lại. Lần thứ tám của dạng lỗi mục 8, và lần này nằm trong tay tôi.

**Vì sao ban đầu dừng ở ADR:** ADR-0017 đã ghi việc này "là
quyết định của chủ dự án", và nó động tới thời điểm ghi doanh thu — thứ
làm đổi nghĩa mọi báo cáo. Quy tắc nhận việc (mục 7) cũng nói rõ: cần đổi
kiến trúc thì viết ADR TRƯỚC.

Đề xuất trong ADR: **A2** (giữ mốc tách, nhưng đơn trả trước sinh ra ở
trạng thái chưa được phép hành động, `order.paid` mở khóa) và **B1** (ghi
KHOẢN PHẢI THU thay vì tiền mặt, chuyển thành tiền mặt khi thu được). Cả
hai đều bỏ đúng một câu nói sai mà không mở lại tranh luận lớn hơn.

---

**P3-27 — chỉ số có rồi mà không ai canh (07/09).**

Cùng dạng lỗi của mục 8, lùi ra một bước: không phải "trường không ai điền"
mà là **tín hiệu không ai nghe**. Ba job đối chiếu (P3-26 và bản thanh toán
06/09) sinh ra để biến hỏng hóc vô hình thành một con số — rồi con số đó
nằm trong gauge mà `deploy/prometheus/alerts.yml` không hề nhắc tới:

```text
gouse_payment_reconcile_mismatch      0 luật cảnh báo
gouse_payment_intent_pending_stale    0 luật
gouse_fulfillment_delivery_silent     0 luật
```

17 luật hiện có phủ kín HẠ TẦNG — tiến trình sống, outbox, pool, tỷ lệ 5xx
— và không luật nào nói về TIỀN. Công việc dừng đúng một bước trước khi có
tác dụng.

**Và tìm ra một lỗi lớn hơn trong lúc làm.** `WorkerJobStalled` (mức
critical) dùng ngưỡng CỐ ĐỊNH 300 giây cho mọi job, trong khi nhịp thật
trải từ 5 giây tới 1 giờ:

```text
5s · 30s · 60s     dưới ngưỡng, đúng
300s · 300s        chạm đúng ngưỡng
600s               VƯỢT — luôn kêu
3600s · 3600s      VƯỢT — luôn kêu
```

Ba job luôn vượt ngưỡng khi hoàn toàn khỏe mạnh, nên bảng cảnh báo có một
dòng critical đỏ vĩnh viễn — thứ làm người trực học cách bỏ qua CẢ BẢNG,
và làm mọi luật khác trong file trở nên vô nghĩa.

Chứng minh bằng promtool chứ không suy luận: job nhịp 10 phút làm luật kêu
ở phút thứ 9, kèm đúng chú thích "Đây là treo thật, không phải một lượt
chạy dài".

Sửa bằng cách công bố nhịp thành chỉ số (`gouse_worker_job_interval_seconds`)
rồi so tương đối `> 3 × nhịp`. Luật tự điều chỉnh: thêm job hay đổi nhịp
không phải sửa luật. Chú thích của `WorkerJobLastSuccess` vốn đã nói đúng
điều cần làm — "ngưỡng khác nhau [theo job]" — nhưng luật không có cách nào
BIẾT nhịp, nên nó không làm được.

**Bài kiểm cảnh báo trước nay không ai chạy.** `alerts_test.yml` tồn tại từ
lâu, viết kỹ, có cả bài ngược — và `promtool` không có trong Makefile lẫn
CI. Đã thêm target `make alerts` và một job CI cài promtool ghim phiên bản.
Không gộp vào `make check` vì nó cần công cụ ngoài, đúng theo tiền lệ của
`api-lint`.

Kiểm chứng bằng cách phá — ba lần, mỗi lần một bài đỏ:

```text
WorkerJobStalled quay lại ngưỡng cố định 300s  → bài job nhịp 10 phút
DeliverySilenceGrowing đổi thành `> 0`         → bài "đứng yên ở mức 20"
PaymentReconcileMismatch nới lên `> 5`         → bài lệch kéo dài
```

Một chỉ số CỐ Ý không có cảnh báo: `gouse_payment_intent_pending_stale`.
Phần lớn là khách bỏ giữa chừng. Lý do ghi thẳng trong `alerts.yml` để lần
sau không ai "hoàn thiện cho đủ bộ".

---

**P3-26 — webhook vận chuyển mất thì không ai biết (07/09).**

Yêu cầu 5 của `api/paths/webhooks.yaml` — "KHÔNG TIN TUYỆT ĐỐI — phải có
đối chiếu định kỳ, vì webhook có thể mất" — đã được trả một nửa cho webhook
THANH TOÁN hôm 06/09. Nửa vận chuyển thì chưa, dù đặc tả của chính endpoint
đó nói rõ hơn: hệ thống dùng "hai cơ chế song song: webhook (thời gian
thực) và hỏi định kỳ (phòng khi webhook mất)". Chỉ có cơ chế thứ nhất.

**Đo trên dữ liệu thật trước khi viết dòng nào** (mục 8, bước 3):

```text
fulfillment_order   PENDING      3171
                    HANDED_OVER    24   ← già nhất 18 ngày
                    DELIVERED       0
                    COMPLETED       0
webhook_event       cong-tt         2   ← KHÔNG có webhook vận chuyển nào
ledger_entry        ORDER_REVENUE 3106  ← chỉ một loại
SELLER_PAYABLE      353.503.920 đ       ← chưa đồng nào được giải phóng
settlement          0 dòng
```

Chuỗi hệ quả có thật, không phải suy đoán: `CompleteDelivered` chỉ nhận đơn
DELIVERED, và nó là chỗ số dư nhà bán chuyển từ Pending sang Available. Gói
kẹt ở HANDED_OVER ⇒ không bao giờ COMPLETED ⇒ tiền nhà bán nằm im vô thời
hạn. Không có gì phát hiện được điều đó ngoài việc có người tình cờ mở đơn
ra xem.

**Làm nửa NỘI BỘ, cùng lý do với đối soát thanh toán.** Nửa ĐI HỎI cần
adapter hãng vận chuyển thật (chưa có, như PSP ở ADR-0017). Nửa nội bộ là
hệ thống TỰ BIẾT gói nào im lặng quá lâu — không thay được nửa kia, nhưng
biến một webhook mất từ vô hình thành một dòng cảnh báo.

**KHÔNG tự đánh dấu đã giao.** Cám dỗ rất thật vì nó gỡ kẹt tiền ngay, và
đó chính là lý do phải viết ra: suy "chắc giao rồi" từ việc im lặng là bịa
ra một sự kiện chưa xảy ra, mà ở đây nó bịa ra tiền — DELIVERED mở đường
cho `CompleteDelivered` chi trả cho một lần giao hàng không ai xác nhận.
Cùng nguyên tắc ADR-0017 phần 4: ghi nhận nghĩa là đã tin.

Ngưỡng nằm ở `fulfillment.delivery_silence_hours` (mặc định 168 giờ), đọc
lại MỖI lượt chạy chứ không chụp lúc khởi động. Mức log là WARN chứ không
ERROR: khác đối soát thanh toán, ở đây CÓ ca hợp lệ (tuyến xa im lâu), và
dùng ERROR cho thứ đôi khi kêu oan là cách làm hỏng ý nghĩa của ERROR ở mọi
chỗ khác.

**Hai điều chỉ chạy thật mới thấy:**

1. Job đầu tiên báo `chưa nối cấu hình vận hành` — worker dựng module
   fulfillment KHÔNG truyền `OpsConfig`, chỉ API mới truyền. Nếu hàm đã trả
   danh sách rỗng cho êm thay vì báo lỗi thì job này sẽ báo "0 gói kẹt" mãi
   mãi, và đó đúng là dạng hỏng nó sinh ra để bắt — hỏng ngay bên trong
   chính nó. Đây là lý do `ErrConfigNotWired` tồn tại.
2. Một lần phá — thêm `Deliver()` vào vòng lặp — LỌT qua cả sáu bài test
   đang có. Quy tắc quan trọng nhất của tính năng lại là quy tắc không ai
   kiểm. Đã bổ sung `TestReconciliationMustNotMarkDeliveredByItself`, đọc thẳng
   `status` và `delivered_at` từ database.

Chạy trên dữ liệu thật: **20 gói mất tin** (24 gói HANDED_OVER trừ 4 gói
mới bàn giao dưới ngưỡng), im lặng lâu nhất 454 giờ, kèm mã vận đơn thật.
`gouse_fulfillment_delivery_silent` = 20.

Còn thiếu: nửa ĐI HỎI hãng vận chuyển. Nó là nửa duy nhất phân biệt được
"webhook mất" với "hàng thật sự chưa đi tới đâu".

---

**P3-25 — đã nối (11/09). Chủ dự án chọn: nhà bán tạo, nền tảng DUYỆT.**

Đo trước khi viết: gần như MỌI thứ đã có sẵn, chỉ thiếu cửa ra.

```text
domain        DRAFT → PENDING_REVIEW → ACTIVE, kèm SubmitForReview,
              Approve, Reject, và CheckReadyForReview kiểm năm điều kiện
application   CreateProduct, AddVariant, SubmitForReview, Approve,
              Reject, ListSellerProducts
module API    KHÔNG expose gì về ghi
HTTP          3 route, tất cả đều ĐỌC
```

`SubmitForReview`/`Approve`/`Reject` của product: **0 nơi gọi** (những chỗ
trùng tên là của seller và catalog). Lần thứ MƯỜI MỘT của dạng lỗi mục 8.

Đã thêm 7 endpoint đúng theo `docs/07-workflows/product-publishing.md`
mục 4, và một bài đi trọn vòng qua HTTP thật: nhà bán tạo → thêm biến thể
→ gửi duyệt → vận hành duyệt → khách thấy. Khẳng định KHẢ KIẾN ở từng
chặng: khách nhận 404 với hàng DRAFT và hàng PENDING_REVIEW, chỉ thấy khi
đã ACTIVE.

**Ranh giới bảo mật đặt ở tầng APPLICATION, không ở HTTP.** Tầng HTTP lấy
`seller_id` từ token, nhưng nếu phép so khớp chỉ nằm ở đó thì một đường
thêm sau này quên so là đủ để nhà bán A sửa hàng của B. Trả 404 chứ không
403: 403 xác nhận sản phẩm tồn tại, đủ để dò mã hàng chưa phát hành của
đối thủ.

**Hai cơ chế phòng vệ sẵn có của dự án đã bắt lỗi tôi**, và cả hai đều
đúng:

```text
TestMoiDuongCanQuyenDeuDuocKiem   7 đường mới chưa khai vào ma trận quyền
TestMoiChoDocLimitDeuCoTran       `limit` của trang duyệt thiếu cận TRÊN
```

Bài thứ hai đáng nói: nó đòi cận trên NHÌN THẤY ĐƯỢC ngay tại chỗ đọc.
Tôi đặt trần trong một helper ở file khác và nó vẫn báo thiếu — đúng, vì
người đọc `admin.go` không biết có trần. Sửa thành truyền `maxLimit` vào
ngay dòng gọi.

**Còn lại của đường B:** đối sánh TRÙNG LẶP lúc tạo (mục 4 của đặc tả),
tự động duyệt cho gian hàng uy tín với thương hiệu OPEN, và event
`product.published`. Ba thứ đó đều là cộng thêm, không phải đổi đường đi.

Và nửa còn lại của P3-22 (`hex_code`) nay HẾT BỊ CHẶN: đã có chỗ nhập liệu.

---

**P3-25 — toàn bộ phía GHI của product không có endpoint nào (07/09).**

Phát hiện khi tìm chỗ nhập `hex_code` cho P3-22. Module product đăng ký
đúng BA route, cả ba đều là đọc:

```text
GET /api/v1/products/{product_id}
GET /api/v1/products
GET /api/v1/search
```

Trong khi tầng application có tám use case GHI, đủ cả quy trình duyệt mà
`docs/04-modules/product.md` mục 1 khai là trách nhiệm của module:

```text
CreateProduct  AddVariant  AddSKU  SubmitForReview
Approve  Reject  Deactivate  Reactivate  Archive
```

Số nơi gọi chúng ngoài domain/seed/test: **0**. (`Approve` có ba kết quả
grep nhưng đều là `seller.Approve` và `catalog.Approve` — module khác.)

Domain có `StatusDraft`, `RejectionReason`, `CreatedBySellerID` — cả một
quy trình người bán tạo → sàn duyệt, cài xong xuôi, test xanh, và không
có cửa nào đi vào.

Hệ quả hôm nay: **hàng hóa chỉ vào hệ thống được qua `seed.go` hoặc ghi
thẳng vào DB.** Người bán tạo được OFFER (`POST /api/v1/seller/offers` —
một mức giá trên SKU có sẵn) nhưng không tạo được SKU để mà bán.

Đặc tả cũng chưa khai endpoint ghi nào cho product, nên đây không phải
"cài thiếu so với hợp đồng" mà là **một mặt của sản phẩm chưa được thiết
kế**. Theo quy tắc nhận việc (mục 7), việc này cần quyết định trước khi
code: ai được tạo sản phẩm — người bán tự tạo rồi sàn duyệt, hay sàn tạo
tập trung? Marketplace này định danh hàng hóa CHUNG (`SKUSummary`: "ba
seller đang bán cùng một món hàng"), nên để mỗi người bán tự tạo SKU sẽ
sinh trùng lặp và phá chính điều đó. Đây là câu hỏi ADR, không phải câu
hỏi triển khai.

Chặn: nửa `hex_code` của P3-22, và mọi việc cần dữ liệu sản phẩm thật.

---

**P3-23 — offer không bao giờ tự chuyển `OUT_OF_STOCK` (20/08).**

`Offer.MarkOutOfStock` tồn tại, có chú thích ghi rõ "do module inventory
phát event `inventory.depleted`". Nhưng event đó chưa từng được phát và
không ai đăng ký nghe — cả hai đầu dây đều chỉ có trong chú thích. Hàm là
code chết.

Hậu quả đã kiểm chứng bằng đơn thật TRƯỚC khi vá: đưa tồn kho về 0, cửa
hàng vẫn ghi "Còn hàng" và nút "Thêm vào giỏ" vẫn bấm được; khách chỉ phát
hiện ở bước thanh toán. Dấu hiệu nội tại rất rõ: nhãn "Đề xuất" BIẾN MẤT
trong khi nút mua vẫn sáng — buy box đã loại offer hết hàng còn
`is_sellable` thì không. Hai câu trả lời khác nhau cho cùng một câu hỏi,
trong cùng một response.

Đã vá ở tầng đọc: `ListProductOffers` nay tính `is_sellable` = offer đang
bán VÀ còn hàng, cùng nguồn dữ liệu buy box đang dùng. Nhưng đó là vá
TRIỆU CHỨNG — trạng thái offer trong database vẫn sai, nên mọi đường đọc
khác vẫn thấy `ACTIVE`. Sửa gốc là nối event, và đó là việc còn lại.


**P3-18 — giữ hàng chọn nhầm chủ sở hữu tồn kho (phát hiện và sửa 19/08).**

Mua qua offer của MỘT nhà bán có thể trừ hàng của NGƯỜI KHÁC.

Kiểm chứng bằng đơn thật, không phải đọc code. SKU
`sku_01M0C73VPF2F4S1J2BAWH8TWK7` có hai bản ghi tồn kho, cả hai đều được tạo
qua đường hợp lệ: nền tảng nhận 100 cái khi nạp dữ liệu mẫu, nhà bán khai 40
cái qua `initial_inventory` lúc tạo offer. Đặt mua 1 cái qua offer ĐANG BÁN
của nhà bán:

    trước:  own_platform 100 khả dụng · nhà bán 40 khả dụng
    sau:    own_platform  99 khả dụng, 1 GIỮ CHỖ · nhà bán 40 khả dụng

Hàng của nền tảng bị giữ cho một đơn của nhà bán. Số 40 của nhà bán không
động đậy.

Nguyên nhân nằm ở `pickStockItem` (checkout/application/service.go): nó lấy
bản ghi ĐẦU TIÊN còn đủ hàng. Cổng `InventoryPort.FindItemsForSKUs` thậm chí
không mang chủ sở hữu về, nên tầng chọn kho KHÔNG CÓ dữ liệu để chọn đúng —
đây là thiếu sót ở hợp đồng giữa hai module, không phải một dòng `if` bị
quên.

Vì sao nghiêm trọng ở đúng chỗ này: chợ tồn tại để NHIỀU nhà bán chào cùng
một SKU. Hai nhà bán cùng bán một mã hàng là trường hợp THƯỜNG, không phải
biên. Khi đó bán được cho B lại trừ kho của A: A hụt hàng vì những đơn họ
chưa bao giờ nhận, còn B giao hàng từ số tồn mà hệ thống tưởng vẫn còn
nguyên. Không bên nào thấy lỗi — hai sổ sách cùng sai và cùng im lặng.

**Câu trả lời nằm sẵn trong tài liệu.** own-brand.md mục 7 và seller.md mục
3 đã khai own brand là seller NỘI BỘ với `inventory_owner: PLATFORM`. Tức
là chủ sở hữu tồn kho là thuộc tính SUY RA TỪ nhà bán, không phải bằng nhà
bán. Quy tắc nay nằm ở một chỗ duy nhất, `inventory.OwnerForSeller`, ngay
cạnh hằng số nó trả về.

Hàng KÝ GỬI vẫn chạy đúng: hàng của nhà bán nằm trong kho nền tảng là hợp
lệ và mô hình đã tách `stock_location_id` khỏi `inventory_owner_id` cho
đúng việc đó. Lọc theo CHỦ SỞ HỮU, không theo KHO.

Câu hỏi "nhà bán hết hàng có được mượn kho nền tảng không" — trả lời
**không**. Chủ sở hữu là điều kiện loại trừ; đơn thất bại thay vì lặng lẽ
trừ hàng của người không bán món đó.

**Ba đường cùng lỗi, không phải một:** giữ hàng lúc thanh toán, nhập kho
lúc tạo offer (`initial_inventory`), và kiểm kê. Hai đường sau tạo hoặc
tìm bản ghi ở nhầm chủ, nên chúng im lặng theo kiểu khác: bản ghi tồn tại
mà không đường nào đọc tới.

Trung tâm người bán (P2-6) làm lỗi này lộ ra ngay: nhà bán nhìn số tồn của
mình và thấy nó đứng yên dù đơn vẫn về.

**Chốt lại bằng test đi hết chuỗi.** `internal/e2e` dựng đơn hai nhà bán
cùng bán một SKU, đi qua giữ hàng → đặt đơn → event → tách đơn thực hiện.
Đây là loại lỗi mà test từng module KHÔNG thể thấy: mỗi module dựng bản giả
cho hàng xóm, và bản giả cư xử theo giả định của người viết test.

**Lỗi phụ, cùng lượt kiểm chứng:** thiếu `guest_email` khi mở phiên thanh
toán trả về `500 INTERNAL_ERROR` kèm câu "Đã có lỗi xảy ra, vui lòng thử
lại". Đó là lỗi NHẬP LIỆU của người gọi, phải là `422` với thông điệp nói rõ
thiếu gì. Trả 500 vừa giấu nguyên nhân vừa bảo người dùng thử lại một việc
không bao giờ thành công.

**Lỗi MẤT CẬP NHẬT ở khuyến mãi — đã sửa (19/08).**

Phát hiện nhờ một test đồng thời chập chờn: `TestOptimisticLockPreventsLostCounter` đỏ
khi toàn bộ bộ test chạy song song, xanh khi chạy riêng. Không bỏ qua mà
điều tra — và nó là lỗi thật, tái hiện được dưới tải.

```text
12 lượt áp mã song song
→ bảng coupon_usage: 12 hàng
→ bộ đếm used_count:  11        ← MẤT MỘT
```

**Nguyên nhân:** hàng được ghi ở một giao dịch, bộ đếm cập nhật ở giao dịch
khác bằng ĐỌC-RỒI-GHI với khóa lạc quan, thử lại tối đa 10 lần. Dưới tải,
mười lần trượt liên tiếp là chuyện XẢY RA — và khi đó lượt đã nằm trong
bảng nhưng bộ đếm không tăng. Mã giới hạn 100 lượt sẽ được dùng vài trăm
lần, vì bộ đếm không bao giờ chạm giới hạn.

**Cách sửa:** khóa lạc quan tồn tại để chặn "ghi đè thay đổi của người
khác". Với một phép CỘNG thì không có gì bị ghi đè — hai lượt +1 đồng thời
phải thành +2, và cả hai đều đúng. Thay bằng một câu `UPDATE` cộng dồn tại
chỗ, kèm tính trạng thái CẠN ngay trong cùng câu lệnh.

Trước sửa: đỏ dưới tải. Sau sửa: 32 lượt chạy dưới tải đều xanh.

**Tra sản phẩm theo lô (`GET /api/v1/products?ids=…`) — thêm 19/08.**

Nhiều trang có danh sách MÃ sản phẩm mà không có tên hay ảnh; rõ nhất là
danh sách yêu thích — `customer` nằm cùng tầng với `product` nên chỉ trả
`product_id`. Không có đường này thì trang phải gọi `getProduct` cho từng
mã: danh sách 30 món thành 30 lượt đi-về, đúng vấn đề N+1 mà
`product.GetProductsByIDs` sinh ra để tránh (hàm đó đã có sẵn, chỉ thiếu
tầng HTTP).

Hai bất biến dễ sót, cả hai đều có test:

1. **Giữ đúng thứ tự mã được hỏi.** Bên gọi đã sắp xếp danh sách của họ;
   trả thứ tự khác buộc họ sắp lại, hoặc tệ hơn là họ không nhận ra.
2. **Hàng chưa duyệt không lọt ra**, kể cả khi hỏi đích danh mã. Bộ lọc
   `OnlyVisible` nằm ở truy vấn danh sách, còn đường này đi thẳng vào
   `FindByIDs` và bỏ qua nó.

Test thứ tự dùng SÁU sản phẩm chứ không phải hai: duyệt map trong Go trả
thứ tự ngẫu nhiên, nên với hai phần tử một cài đặt sai vẫn đúng 50% số lần
— test chập chờn thay vì bắt lỗi.

**P3-2 — đã xong (15/08).** Có HAI sự cố, không phải một:

```text
1. Test xóa sạch database phát triển
   `make test-db` cũ chạy `go test ./...` thẳng lên DATABASE_URL.
   Một lần chạy là mất hết dữ liệu mẫu — và im lặng, chỉ lộ ra khi
   mở giao diện thấy trống. Đây là thứ đã chặn việc kiểm chứng P2-1.

2. Test đỏ khi chạy song song
   `order`, `fulfillment`, `checkout` cùng TRUNCATE bảng "order".
   Tái hiện: chạy ba gói cùng lúc → hỏng 3/3 lần, không phải chập chờn.
```

Cách chữa cũ là cờ `-p 1` trong Makefile. Nó chỉ chữa sự cố thứ hai, chỉ khi
người chạy dùng `make test` — `go test ./...` hay `make test-race` vẫn hỏng.

Nay [internal/platform/testdb](../../gouse/internal/platform/testdb/testdb.go) cấp
cho **mỗi gói test một database riêng**, sao từ khuôn bằng
`CREATE DATABASE ... TEMPLATE` (nhanh hơn nhiều so với chạy lại 22 migration
cho mỗi gói). Kèm một **hàng rào**: test dừng hẳn nếu `TEST_DATABASE_URL` và
`DATABASE_URL` trỏ cùng một database.

Hệ quả: `-p 1` đã bỏ khỏi Makefile, bộ test chạy song song trở lại.

**P3-13 — đã xong (19/08).** Dữ liệu mẫu trước đây dừng ở SKU và giá, nên
catalog đầy sản phẩm mà giỏ hàng vĩnh viễn rỗng: khách mua OFFER chứ không
mua SKU, và `startCheckout` luôn thất bại "không đủ hàng" nếu không có tồn.

Đã thêm `marketplace.SeedDemo` và `inventory.SeedDemo`. Hai việc phát sinh
khi làm, cả hai đều là khoảng trống có thật chứ không phải chuyện của seed:

1. **Không có đường nào tạo kho hàng.** Test phải chèn `stock_location` bằng
   SQL tay. Đã thêm `domain.StockLocation` + `LocationRepository` +
   `EnsureLocation` (idempotent theo MÃ kho, không theo id).

2. **Thương hiệu own-brand không ai bán được — kể cả nền tảng.** Thương hiệu
   ở mức `RESTRICTED` chỉ cho phép `OwnerSellerID` tạo offer, mà seed để
   trống trường đó. Hàng rào chống hàng giả chặn đúng; thiếu sót nằm ở chỗ
   chưa CHỈ ĐỊNH nhà bán. `catalog.SeedDemo` nay nhận `OwnBrandSellerID`.

P3-1 là **nợ kỹ thuật đã biết**, không phải việc phát sinh — ghi ở đây để
không bị quên.

### P3-32 — lượt dùng mã giảm giá được ghi thật

**Đã xong (11/09).**

`promotion.RecordUsage` có đủ ba tầng và được viết cẩn thận — ghi hàng lượt
rồi cộng dồn nguyên tử, idempotent theo đơn. **Không ai gọi nó từ ngoài
module.** Đo trên dữ liệu thật trước khi sửa:

```text
lượt dùng mã đã ghi:  0
đơn CÓ mã giảm:       1
chương trình "Giảm 10% mừng ra mắt"  dùng=0  ngân sách đã tiêu=0 đ
```

Hệ quả: `CountByCustomer` luôn trả 0, `used_count` không tăng nên `max_uses`
không bao giờ chạm, `used_budget` không tăng nên `max_budget` không bao giờ
cạn. **Một mã phát ra dùng được vô hạn lần bởi vô hạn người.**

Đã nối:

```text
checkout.completed  thêm `coupon_code`, lên PHIÊN BẢN 7 (7 bên nhận khai lại)
promotion.record_use_on_checkout_completed   ghi lượt khi phiên hoàn tất
promotion.release_use_on_order_cancelled  trả lượt khi đơn bị hủy
cmd/doisoatluot                        dọn quá khứ, mặc định CHỈ BÁO CÁO
```

Dữ liệu cũ đã đối soát: 1 đơn, 46.900 đ, nay `dùng=1 ngân sách=46.900 đ`.
Chạy lần hai không đụng gì.

**Vì sao cần bên nhận giải phóng lượt.** Không có nó, khách dùng mã rồi hủy
đơn sẽ MẤT lượt — với mã giới hạn một lượt mỗi người thì họ mất luôn quyền
dùng, còn ngân sách khuyến mãi bị trừ cho một đơn không còn tồn tại.

**Bốn phép phá đã chạy**, mỗi phép đều làm test đỏ đúng chỗ:

| Phá | Bài bắt được |
|---|---|
| bỏ `CouponCode` khỏi `completedEvent` | cả ba bài — "ghi được 0 lượt" |
| hạ inventory về phiên bản 6 | bộ phát HOÃN event, không lượt nào được ghi |
| bỏ lá chắn `ErrAlreadyUsed` | bên nhận báo lỗi → event kẹt hàng đợi |
| bên nhận hủy đơn không làm gì | "sau khi hủy còn 1 lượt còn hiệu lực" |

Phép phá thứ ba lộ thêm một lỗi của chính bài test: nó báo "không event nào
được phát lại" trong khi sự thật là bên nhận CÓ chạy và ĐÃ báo lỗi. Bài test
nay đọc `last_error` của outbox trước khi kết luận — một thông điệp chỉ sai
chỗ tốn đúng bằng một bài test không chạy.

**Chú thích phiên bản thôi nhắc số.** Sáu bên nhận vẫn ghi "hiểu tới phiên
bản 2" trong khi code trả 6 rồi 7 — lệch từ những lần nâng trước. Đã viết
lại thành "theo kịp phiên bản mới nhất": con số sống ở code, đoạn văn không
còn đường lệch. Đây là cái giá của cơ chế hoãn (ADR-0016) mà dự án đã chọn
giữ; ít nhất phần chú thích không phải trả.

### P3-33 — gỡ mã giảm giá, và hàng rào cho danh sách tuyến

**Đã xong (11/09).**

`RemoveDiscount` có đủ ba tầng, và tầng ứng dụng làm đúng phần khó: gỡ mã
làm tiền hàng TĂNG lại nên phí ship và thuế phải tính lại. Thiếu đúng một
thứ — cửa vào. Khách gõ nhầm mã là mắc kẹt với nó tới khi phiên hết hạn.

Đã thêm `DELETE /api/v1/checkout/{id}/coupon`, khai vào đặc tả, sinh lại
kiểu TypeScript, thêm `removeCheckoutCoupon` vào api-client.

**Việc phát sinh, và nó đáng giá hơn tính năng.** Tuyến mới trả 404 dù đã
đăng ký đúng ở module: tuyến phải khai ở **HAI** chỗ.

```text
module/interfaces/http  Register()   gắn vào mux RIÊNG của module
internal/app/shopper.go              liệt kê LẠI để bọc middleware
```

Danh sách thứ hai có lý do chính đáng — mỗi nhóm tuyến cần chuỗi middleware
khác nhau, bọc cả mux con thì không phân biệt được. Cái giá là hai danh
sách phải khớp bằng tay, và **quên danh sách thứ hai không gây lỗi biên
dịch, không gây lỗi khởi động, và không test nào của module bắt được** —
test của module gọi thẳng mux của module, nơi tuyến CÓ mặt. Nó chỉ hiện ra
dưới dạng 404 với khách thật.

[route_exposure_test.go](../../gouse/internal/app/route_exposure_test.go)
nay canh cả hai chiều bằng cách đọc mã nguồn (`http.ServeMux` không cho
liệt kê lại mẫu đã đăng ký):

| Chiều | Bắt được |
|---|---|
| module đăng ký → app phải phơi bày | quên khai danh sách thứ hai |
| app ủy quyền → module phải đăng ký | đổi tên đường dẫn, để lại tuyến chết |

Kèm hai hàng rào cho chính bài kiểm: thư mục không có file `.go` nào, hoặc
biểu thức chính quy không khớp gì, đều làm bài DỪNG thay vì xanh — một bài
kiểm không kiểm gì tệ hơn không có bài kiểm.

Chiều ngược ban đầu báo nhầm 8 tuyến: app TỰ phục vụ `/metrics`, `/health`,
cấu hình vận hành — chúng không ủy quyền cho module nào. Đã thu hẹp về đúng
dạng `mux.Handle("…", h)`.

Cũng dọn một chú thích đã sai: handler checkout vẫn ghi "payment_method
CHƯA ĐƯỢC LƯU, handler kiểm tra rồi BỎ QUA" trong khi migration 000041 đã
lưu nó và ADR-0018 dùng nó để quyết luồng thanh toán.

### P3-34 — dọn bề mặt API chết

**Đã xong (11/09).**

Phép quét "phương thức công khai không ai gọi" ra 65 ứng viên; lọc bằng
"tên xuất hiện đúng HAI lần trong toàn bộ mã nguồn" (khai báo ở `public.go`
+ cài đặt ở `module.go`, không chỗ nào khác) còn bốn:

```text
cart.UpdateItemQuantity      HTTP đã đi thẳng svc.UpdateQuantity
marketplace.GetBuyBoxOffer   HTTP đã đi qua svc.GetPriceRanges
marketplace.GetBuyBoxOffers
product.GetVariantsByProduct catalog trả biến thể kèm ProductView
```

Đây KHÔNG phải khoảng hở — chức năng vẫn tới được khách qua tầng ứng dụng.
Nó là **cửa thứ hai vào cùng một phòng**, và hai cửa mời gọi phân kỳ: người
sau sửa một cửa rồi quên cửa kia, và hai đường cho hai kết quả khác nhau.

Xóa kéo theo cả một tầng chết: `BuyBoxView` và `toBuyBoxView` chỉ tồn tại
để phục vụ hai hàm buy box ở trên, không ai khác chạm tới. `VariantView`
thì KHÔNG chết — nó vẫn nằm trong `ProductView.Variants` và cart đọc nó.

**Còn một tầng nữa, chưa xóa.** `application.GetBuyBox` (số ít) nay chỉ còn
test gọi — `GetPriceRanges` dùng bản số NHIỀU, `ListProductOffers` dùng
`buyBoxes` nội bộ. Đây là API nội bộ của module chứ không phải bề mặt công
khai, nên để lại chờ quyết riêng.

### Quyết định: trả tiền hãng vận chuyển theo ĐỐI SOÁT CUỐI KỲ

**Đã chốt (11/09), chưa xây.**

`CARRIER_PAYABLE` hiện chỉ tăng. Bút toán trả (`DEBIT CARRIER_PAYABLE /
CREDIT PLATFORM_CASH`) sẽ ghi khi **hóa đơn hãng về và đã đối chiếu số
kiện**, không phải lúc bàn giao.

Lý do chọn: nghĩa vụ phát sinh lúc hàng rời kho, nhưng tiền rời tài khoản
lúc thanh toán hóa đơn. Ghi trả ngay lúc bàn giao sẽ làm `PLATFORM_CASH`
báo ít hơn số thật suốt cả tháng — đúng dạng lỗi mà ADR-0018 vừa dọn cho
khoản phải thu, chỉ ngược chiều.

Phần việc kèm theo: luồng nhập hóa đơn hãng, đối chiếu số kiện trên hóa đơn
với số kiện đã bàn giao, và xử lý CHÊNH LỆCH (hãng tính thừa/thiếu một
kiện là chuyện thường).

### Quyết định: giá trả hãng vận chuyển khai qua /admin/config

**Đã chốt (11/09).**

`fulfillment.carrier_cost_standard` và `_express` KHÔNG đặt giá trị mặc
định trong mã. Chừng nào chưa khai, bút toán chi phí vận chuyển không được
ghi — và đó là im lặng **có chủ ý**, không phải quên.

Lý do: giá hợp đồng với hãng là con số nghiệp vụ thật. Đặt một con số đoán
vào mã nghĩa là sổ cái ghi chi phí sai mà không ai biết nó sai, còn ngày
khai giá thật thì mọi bút toán cũ đều lệch.

### P3-35 — phễu chuyển đổi có đủ khúc giữa

**Đã xong (11/09).**

Phép quét "event khai mà không ai phát" ra **sáu** loại. Bốn trong số đó bị
kiến trúc thay thế có chủ ý và tài liệu đã ghi rõ lý do (`order.placed`,
`inventory.reserved/committed/reservation_released` — `checkout.completed`
mang đủ dữ liệu nên bên nhận không phải gọi ngược). Hai loại còn lại là
khoảng hở thật:

```text
checkout.started   đặc tả: analytics    thực tế: không ai phát
checkout.expired   đặc tả: analytics    thực tế: không ai phát
```

Và `EventCheckoutStart = "checkout_start"` đã khai sẵn trong analytics ở
CẢ `public.go` lẫn `domain/event.go`, không dòng mã nào ghi nó.

**Đo trước khi sửa** — phễu chỉ có hai đầu:

```text
add_to_cart    9.668
checkout_start     0   ← khúc giữa TRỐNG
order.placed   3.207
```

trong khi bảng `checkout` có 8.714 phiên, 5.522 bỏ dở, **1,44 tỷ đồng giá
trị phiên bỏ dở chưa từng được đo**.

Chú thích ngay trên hằng số đó tự nói: *"đo tổng thể chỉ cho biết CÓ vấn
đề, đo từng bước cho biết vấn đề Ở ĐÂU"*. Bước giữa trống nghĩa là vế thứ
hai không trả lời được.

**Sau khi nối và đối soát** (`cmd/doisoatpheu`, mặc định chỉ báo cáo):

```text
add_to_cart        9.668
checkout_start     8.714   90,1% giỏ đi tiếp tới thanh toán
checkout_expired   5.522   63,4% bỏ dở BÊN TRONG phiên
order.placed       3.207
```

Câu trả lời đổi hẳn hướng điều tra: khách **không** rơi giữa giỏ và thanh
toán — họ rơi **bên trong** phiên.

**`correlation_id` là mã GIỎ, không phải mã đơn.** Chưa có đơn ở bước này,
và với phiên bỏ dở thì sẽ KHÔNG BAO GIỜ có. Giỏ là gốc chuỗi của cả khúc
trước khi đơn ra đời; `checkout.completed` chuyển gốc sang mã đơn và hai
nửa nối được vì payload của nó mang cả `cart_id` lẫn `order_id`. Phát hiện
kèm: `cart.item_added` cũng thiếu `correlation_id` — cùng bất biến, chưa
bài test nào chạm tới. Đã sửa luôn.

**Vì sao lệnh đối soát ghi THẲNG vào analytics chứ không phát event.** Phát
`checkout.started` cho 8.714 phiên đã chết sẽ đánh thức MỌI bên nhận của
loại đó — hôm nay chỉ analytics, nhưng bên nhận thêm vào tháng sau sẽ nhận
một trận lũ event về những phiên không còn tồn tại. Event là mệnh lệnh cho
tương lai; dựng lại quá khứ thì ghi thẳng vào nơi cần dữ liệu.

**Bốn bài test cũ đỏ, và cả bốn đều đáng sửa chứ không đáng nới:**

| Bài | Vì sao đỏ | Sửa thành |
|---|---|---|
| `TestLuotDungMaDuocGhi…` | `phatEvent` chỉ phát MỘT mẻ 100; số event tăng gấp đôi nên event của bài nằm ngoài mẻ | phát TỚI CẠN |
| `TestBenNhanHongThiCuonNguoc…` | `drain()` tình cờ dừng sau vòng hỏng vì vòng đó không phát thành công event nào | phát ĐÚNG MỘT mẻ, nói rõ ý định |
| `TestPlacingTheOrderMovesStockToCommitted` | đếm TỔNG số event | đếm theo LOẠI |
| `TestAFailedOrderEmitsNoEvent` | cấm MỌI event khi tạo đơn hỏng | chỉ cấm `checkout.completed` |

Ba trong bốn là ràng buộc **quá rộng**: chúng đỏ khi hệ thống phát thêm một
event chẳng liên quan, và xanh nếu event phát ra là loại khác nhưng đúng số
lượng. Bài đầu là lỗi cô lập kinh điển — xanh khi chạy riêng, đỏ khi chạy
cả gói, và thông điệp chỉ vào nghiệp vụ chứ không vào hàng đợi.

### P3-36 — đơn thực hiện nhớ được phương thức giao

**Đã xong (11/09).**

Quét cột DB không bao giờ đổi giá trị. `fulfillment_order.shipping_method`
rỗng trên **cả 3.207 dòng**.

Trường này CÓ trong domain, CÓ cột, nằm trong câu `UPDATE`, được đọc lại
trong `SELECT` — chỉ câu `INSERT` là thiếu. Nhìn ở bất kỳ một chỗ nào cũng
thấy đúng.

**Nó là trường chịu lực.** `payment` tra giá trả hãng vận chuyển theo đúng
nó (ADR-0018). Nên bút toán chi phí hãng im lặng vì HAI lý do độc lập —
chưa khai giá, và không biết phương thức — mà chú thích chỉ nói một. Quyết
định "để tôi tự khai giá sau" sẽ KHÔNG chấm dứt sự im lặng ấy: khai xong
vẫn không có bút toán nào, và nhìn như cấu hình không ăn.

**Bản giả trong test đã che đúng chỗ hỏng.** `giaCoDinh` có chữ ký
`PricePerParcel(string) int64` — vứt bỏ tham số, luôn trả cùng một giá. Bài
test vì thế xanh bất kể phương thức rỗng hay không. Nay phương thức rỗng
trả 0.

Đã nối: `checkout.completed` mang thêm `shipping_method` (PHIÊN BẢN 8, 8
bên nhận khai lại) → `SplitInput` → đơn thực hiện → câu `INSERT`.

**Việc phát sinh: `estimated_delivery_date`.** Test khứ hồi mới viết tìm ra
ngay ca thứ hai — câu `UPDATE` không ghi cột này, và không đường nào gán
nó. Nó được trả cho KHÁCH ở trang theo dõi đơn dưới tên `estimated_arrival`,
nên khách luôn thấy trống.

Giá trị đúng có sẵn: `feeSchedule` đã mang `EstimatedDays` (chuẩn 3 ngày, nhanh
1 ngày) — chính con số đã báo cho khách lúc thanh toán. Nay tính TẠI lúc
bàn giao, vì đồng hồ của hãng bắt đầu chạy khi họ nhận hàng; thời gian nhà
bán chuẩn bị là phần của người khác.

**Múi giờ là cái bẫy ở đây.** Cột kiểu `DATE` chỉ mang ngày lịch. Cắt ngày
theo UTC thì gần một phần ba số giờ trong ngày cho ra ngày khác với lịch
của khách: 02:00 ngày 12/09 giờ Việt Nam là 19:00 ngày **11/09** theo UTC.
Đã thêm `types.StartOfDay` và một bài test ghim đúng vùng nguy hiểm đó.

#### Hàng rào cho cả LỚP lỗi này

[round_trip_test.go](../../gouse/internal/modules/fulfillment/infrastructure/postgres/round_trip_test.go)
lưu rồi đọc lại một thực thể có MỌI trường khác rỗng, và đối chiếu từng
trường. Hai thiết kế làm nó không tự mắc lại chính lỗi nó canh:

1. **Reflect bắt buộc mọi trường khác rỗng.** Thêm một trường mà quên điền
   thì bài DỪNG kèm tên trường — vì lưu 0 rồi đọc lại 0 luôn khớp, kể cả
   khi cột bị bỏ quên hoàn toàn.
2. **Danh sách `emptyAtCreate` liệt kê trường được phép rỗng lúc TẠO**, không
   liệt kê trường phải khứ hồi. Mặc định của một trường mới là "phải khứ
   hồi được" — quên xử lý thì test ĐỎ, không phải xanh.

Ba lần cùng lớp lỗi trước đó: `withLineIDs` quên `AwaitingPayment`, `withLines`
quên `DiscountBearer`, và lần này. Hai lần đầu chữa bằng cách sao chép
struct thay vì liệt kê trường; lần này không chữa được như thế vì SQL buộc
phải liệt kê — nên chữa bằng hàng rào.

`cmd/doisoatgiao` điền lại 3.207 đơn cũ từ phiên thanh toán. 24 đơn đã bàn
giao thì bút toán chi phí đã lỡ; 3.183 đơn chưa bàn giao thì còn kịp.
KHÔNG dựng lại `estimated_delivery_date` cho đơn cũ: ngày ấy tính từ lúc
bàn giao, và bịa một "ngày dự kiến" trong quá khứ là bịa một lời hứa chưa
từng được đưa ra.

### P3-37 — kiểm kê cấu hình nghiệp vụ

**Đã xong (11/09).**

ADR-0015 nói rõ CƠ CHẾ và QUY TẮC phân loại, nhưng không ai giữ **bản kiểm
kê**: con số nghiệp vụ nào còn nằm cứng trong mã.
[docs/09-operations/business-configuration.md](../09-operations/business-configuration.md)
là danh sách đó, xếp theo mức ảnh hưởng tới **tiền của người khác**:

```text
1. trọng số buy box 40/30/30    quyết định NHÀ BÁN NÀO có doanh thu
2. điểm hiệu suất mặc định 50   nhà bán MỚI có cửa thắng buy box không
3. biểu phí vận chuyển          giá hiện trên màn hình thanh toán,
   30.000/60.000 đ · 3/1 ngày   và lời hứa ngày giao cho khách
4. thời gian chuẩn bị 24 giờ    vào điểm buy box và ngày giao dự kiến
5. hoa hồng: mức đề xuất, SÀN   chưa có nhà
6. nhịp tạo đợt đối soát 1 giờ  nhà bán thấy khoản của mình sớm hay muộn
```

**Mục 1 là con số nặng nhất, và đường nối đã có sẵn nhưng bỏ trống.**
`application.Deps` có trường `Weights`; không ai truyền vào nên nó luôn rơi
về `DefaultWeights`. Tệ hơn: trọng số chốt LÚC KHỞI ĐỘNG chứ không đọc mỗi
lần tính, nên kể cả khi nối dây thì đổi vẫn cần khởi động lại. Chú thích
ngay tại chỗ khai báo đã tự nói ra nhu cầu: *"con số cụ thể nên hiệu chỉnh
lại khi có dữ liệu thật về hành vi khách hàng"* — mà hiệu chỉnh theo dữ
liệu là vòng lặp đo → đổi → đo lại, và vòng đó không đi qua một lần build
được.

Tài liệu cũng ghi **bài kiểm ba câu** để phân loại, và câu thứ ba là câu
hay bị bỏ sót: *"nó có phải đổi CÙNG một con số khác để đúng không?"*
`checkout.DefaultTTL` trông đúng hệt tham số nghiệp vụ nhưng gắn chặt với
TTL giữ hàng của inventory — nới một bên là khách đi tới bước trả tiền cho
hàng vừa bán cho người khác.

Một khẳng định đã phải sửa sau khi đo: "2/3 nhà bán ở 0% hoa hồng" đúng về
số nhưng sai về nghĩa — một là own-brand (0% đúng, có ràng buộc DB cưỡng
chế) và một chưa duyệt. Rủi ro hoa hồng 0% là DỰ PHÒNG, không phải sự cố
đang xảy ra.

### Quét cấu hình: KHÔNG có khoảng hở

Hướng "cấu hình khai mà không ai đọc" chạy xong và sạch — cả 11 khóa
`opsconfig` đều có nơi đọc thật. Đo thêm trên dữ liệu thật: chỉ **một** khóa
từng được đặt giá trị (`checkout.tax_rate_bp` = 800, đúng bằng mặc định).
Mười khóa còn lại chạy bằng mặc định, và chỉ hai khóa giá hãng vận chuyển
có mặc định 0 — đúng phần im lặng có chủ ý đã chốt.

Ghi lại kết quả ÂM này vì nó cũng là thông tin: `opsconfig` không mang lớp
lỗi đang săn, nên lần sau không cần quét lại hướng đó.

### P3-38 — tín hiệu HẾT HÀNG nay được ghi

**Đã xong (11/09).**

**Một đính chính về phạm vi trước đã.** Tôi đề xuất "đường ĐỌC của chuỗi
cung ứng" (gợi ý bổ sung hàng) như một khoảng hở. Đọc kỹ hơn thì module tự
khai phạm vi MVP là **CHỈ GHI TÍN HIỆU** — dự báo và lập kế hoạch là Phase
3. Đường đọc vắng mặt là **có chủ ý**, không phải hở.

Nhưng bên trong phạm vi MVP thì có một khoảng hở thật, và nó nghiêm trọng
hơn. Module khai BA loại tín hiệu là lý do nó tồn tại từ MVP:

```text
SEARCH_NO_RESULT   CÓ bên phát (product → supplychain)
STOCKOUT           KHÔNG ai phát
NOTIFY_REQUEST     KHÔNG ai phát
```

Hai loại sau được khai trong domain, có chú thích giải thích vì sao chúng
quý, và không dòng mã nào tạo ra chúng. Chú thích của chính module nói rõ
vì sao đó là việc gấp:

> DỮ LIỆU LỊCH SỬ KHÔNG TẠO NGƯỢC ĐƯỢC. Tới Phase 3 mà thiếu dữ liệu hành
> vi của 12 tháng trước thì không dự báo được gì.

Mỗi ngày không ghi là một ngày mất vĩnh viễn.

**Đã nối STOCKOUT:**

```text
inventory.depleted            loại event mới
InventoryItem.apply           bắt thời điểm khả dụng chuyển >0 → 0
inventory → outbox            phát TRONG giao dịch của thao tác tồn kho
supplychain                   nghe, ghi tín hiệu STOCKOUT
```

**Bắt ở `apply`, không bắt ở từng thao tác.** Giữ, cam kết, xuất, kiểm kê —
mọi đường đều đi qua một hàm, nên đặt phép so ở đó là không đường nào quên.
Đặt ở từng thao tác thì thêm một thao tác mới là quên một lần, và thứ bị
quên là dữ liệu không tạo ngược được.

**Cờ `justDepleted` KHÔNG lưu xuống database.** "Đang hết hàng" là trạng thái
đọc từ số lượng; đây là SỰ KIỆN chuyển từ còn sang hết. Lưu nó sẽ tạo một
trường thứ hai nói về cùng một sự thật, và hai nguồn sẽ lệch nhau.

**Việc phát sinh: `UnitOfWork.Do` không truyền `ctx` cho callback.** Nên
giao dịch gắn vào ngữ cảnh không tới được bộ phát, và test đỏ với "không có
giao dịch trong ngữ cảnh". Đã đổi chữ ký thành
`fn func(context.Context, Repos) error` — tám closure. Đáng đổi: nó làm quy
ước "lấy giao dịch qua `TxFrom`" đúng cho CẢ chiều ghi lẫn chiều nhận, thay
vì mỗi chiều một cách.

`eventbus.WithTx` nay xuất khẩu để module tự mở giao dịch cũng ghi được
event vào outbox trong cùng giao dịch đó.

**NOTIFY_REQUEST vẫn chưa có**, và đó là quyết định: nó cần một tính năng
hướng khách ("đăng ký báo khi có hàng") chưa tồn tại — xây bên phát cho một
tính năng chưa có là xây cái không ai gọi, đúng dạng lỗi mục 8 mô tả.

### P3-39 — khoảng cách đặc tả ↔ mã trở thành CÓ CHỦ Ý

**Đã xong (11/09).**

Đo được: **13 trong 79 đường dẫn** của đặc tả không có tuyến nào ở mã.

```text
Phase 2   10   creator/content commerce
Phase 2    1   POST /api/v1/admin/payouts — 2FA và tích hợp ngân hàng
               đều chưa có, nên hoãn là đúng
Phase 3    2   production-orders · replenishment-suggestions
```

Cả 13 đều hợp lý khi hoãn. Vấn đề không phải chúng tồn tại, mà là **không
có cách nào phân biệt** "hoãn có chủ ý" với "quên xây" — và con số đó chỉ
lớn dần.

Nay mỗi khối như thế mang nhãn `x-phase`, và một bài kiểm canh HAI chiều:
thiếu tuyến mà không có nhãn thì đỏ; có nhãn mà đã có tuyến cũng đỏ. Chiều
thứ hai quan trọng ngang chiều đầu — một nhãn sót lại sau khi tính năng
xong sẽ khiến người đọc bỏ qua một endpoint dùng được.

Phát hiện kèm: bảng "Trạng thái cài đặt từng operation" ở `api/README.md`
cập nhật lần cuối 15/08, duy trì bằng tay, và cột `DESIGNED` của nó đã sai.
Đã ghi rõ điều đó ngay trong bảng thay vì để người sau tin nhầm.

### Quyết định: KHÔNG xây adapter cổng thanh toán

**Đã chốt (11/09).** Xem lại ở CORE-12 của [product-plan.md](product-plan.md):
quyết định này hết hiệu lực khi chủ dự án chọn xong cổng.

`order.paid` tiếp tục chỉ tới từ webhook chung hoặc thao tác tay. Chưa chốt
dùng VNPay, MoMo hay ZaloPay, và dựng adapter cho một cổng chưa ký hợp đồng
là dựng thứ có thể phải bỏ đi.

**Hệ quả phải biết:** luồng TRẢ TRƯỚC chưa chạy được đầu-cuối. Cổng A2 của
ADR-0018 khóa đơn trả trước cho tới khi thu được tiền, và hôm nay không có
đường tự động nào mở khóa. Đo trên dữ liệu thật: 0 đơn thực hiện đang bị
khóa — vì gần như mọi đơn đều là COD hoặc dữ liệu cũ chưa có phương thức
thanh toán, chứ không phải vì đường mở khóa đã được kiểm chứng.

### P3-40 — COD thu được tiền, và hàng rào khứ hồi cho ĐƠN

**Đã xong (11/09).**

ADR-0018 khẳng định "COD tiền về lúc giao" nhưng không chỉ định ai ghi
nhận. Đo trên sổ cái thật: **0 bút toán THU TIỀN trong toàn hệ thống** —
`MarkOrderPaid` chỉ được gọi từ webhook cổng thanh toán, thứ COD không có.

Đã thêm cột `paid_at` (migration 000050) và ghi nhận ở
`ApplyFulfillmentProgress` khi đơn COD giao TRỌN. Chi tiết quyết định nằm ở
phần bổ sung của [ADR-0018](../adr/0018-checkout-completed-is-not-paid.md).

`PaymentMethod.CollectOnDelivery()` — hàm từng nằm trong danh sách "không ai
gọi" của mục 8 — nay có bên gọi thật.

### Lỗi lần thứ BA của cùng một hàm

`withLines` bỏ sót `DeliveredAt`. Hệ quả: `HetHanTra` trả `false` khi mốc
giao rỗng, nên **hạn đổi trả không bao giờ hết** và nền tảng hoàn tiền cho
đơn giao từ năm ngoái. Fails "mở" về phía khách, nên không ai phát hiện.

Dữ liệu thật chưa có đơn nào giao xong nên lỗi chưa cắn — nhưng nó sẽ cắn
ngay lần giao đầu tiên, và P3-31 (hạn đổi trả) coi như chưa từng tồn tại.

Chú thích ngay trên hàm đó đã cảnh báo đúng điều này, kèm hai ví dụ cũ
(`Version`, `SourceCheckoutID`). **Lần thứ ba vẫn xảy ra.** Đó là bằng
chứng đủ: chỗ này cần hàng rào, không cần thêm lời nhắc.

### Hàng rào, và một bài test xanh vì lý do sai

[round_trip_test.go](../../gouse/internal/modules/order/infrastructure/postgres/round_trip_test.go)
theo đúng khuôn đã dùng cho fulfillment: reflect bắt buộc mọi trường khác
rỗng, và danh sách liệt kê trường được phép rỗng lúc TẠO chứ không liệt kê
trường phải khứ hồi.

**Nhưng bài TẠO một mình thì mù.** Phá thử bằng cách gỡ `DeliveredAt` khỏi
`withLines` — bài vẫn XANH, vì `DeliveredAt` nằm trong danh sách bỏ qua
(đơn vừa tạo chưa thể có nó). Tức là hàng rào mù đúng chỗ nó sinh ra để
canh.

Đã thêm bài cho đường CẬP NHẬT: ghi, cập nhật với mọi trường đã điền, đọc
lại, so TẤT CẢ không bỏ qua gì. Phá lại thì đỏ đúng chỗ và gọi đúng tên
trường.

Ghi lại vì đây là bài học chung: **một danh sách bỏ qua là một lỗ hổng có
chủ ý, và phải có bài khác bịt nó.**

### P3-41 — nửa ĐẦU của phễu nay được thu

**Đã xong (12/09).** Rà soát core so với `docs/00-overview/vision.md`.

Ba cấu trúc tầm nhìn bắt buộc đều VỮNG: `Offer` tách khỏi `Product`,
`Order` tách khỏi `Fulfillment Order`, ledger bất biến. Chỗ hở nằm ở nửa
**CẦU** của bánh đà, không phải nửa **BÁN**.

**Đo được:**

```text
gmv            1.125.327.000 đ   tính đúng
order_count            3.093     tính đúng
aov                  612.500 đ   tính đúng
conversion_rate            0     cỡ mẫu 0
session_count              0     cỡ mẫu 0
sự kiện khám phá           0     xem sản phẩm · tìm kiếm · xem trang
```

Nền tảng trả lời được "bán bao nhiêu" và **mù** với "bao nhiêu người xem mà
không mua" — đúng câu hỏi cả tầm nhìn dựng lên để trả lời.

Nguyên nhân: xem một sản phẩm KHÔNG làm đổi trạng thái nghiệp vụ nào, nên
nó không phát domain event. Nó chỉ tồn tại ở trình duyệt. Analytics trước
đây chỉ nghe domain event, tức là chỉ thấy nửa cuối phễu — nửa đã quyết
định mua.

Đã thêm `POST /api/v1/events`, không xác thực (phần lớn lưu lượng cần đo là
khách chưa đăng nhập). Ba hàng rào thay cho xác thực:

| Hàng rào | Vì sao |
|---|---|
| danh sách tên ĐÓNG | endpoint công khai + danh sách mở = ai cũng ghi được `purchase` giả vào bảng mọi chỉ số đọc từ đó |
| trần 50 sự kiện mỗi lô | chặn lô khổng lồ làm nghẽn một giao dịch |
| giới hạn theo phiên | chặn client HỎNG gửi vòng lặp — thường gặp hơn kẻ cố tình phá, và hỏng dữ liệu y như vậy |

Ngưỡng là tham số vận hành `analytics.max_events_per_session_per_minute`
(mặc định 120 = hai sự kiện mỗi giây).

**KHÔNG thu IP và user-agent.** Phễu nhu cầu chỉ cần biết MÓN NÀO được xem
bao nhiêu lần trong bao nhiêu phiên, không cần biết AI.

Tôi đã suýt xóa hai cột `ip_hash`/`user_agent` khỏi `event_log` vì tưởng là
dây chết. **Sai:** analytics có sẵn `privacy.HashIP` ở biên module và một
bài test canh rằng IP không bao giờ lưu nguyên văn. Chúng rỗng vì bên nhận
domain event không có request HTTP, không phải vì không ai định dùng. Giữ
nguyên.

Thời gian do SERVER đặt: đồng hồ máy khách lệch, và mốc từ client là thứ bẻ
được để làm sai báo cáo.

### P3-42 — tín hiệu TRẢ HÀNG kèm lý do

**Đã xong (13/09).**

`SignalReturn` khai trong domain supply-chain từ đầu, kèm chú thích nói rõ
lý do hoàn là **dữ liệu chất lượng** của thời trang chứ không chỉ là chi
phí — và không bên phát nào tồn tại.

Với thời trang, lý do hoàn là đầu vào để sửa hàng hóa:

```text
"size nhỏ" lặp lại trên một mã   → bảng size của mã đó sai
"khác mô tả" lặp lại             → ảnh hoặc mô tả đang nói quá
```

Sửa bảng size rẻ hơn nhiều so với chịu tỷ lệ hoàn cao mãi. Con số ấy chỉ
gom được khi lý do được CHUẨN HÓA — "áo bé quá" viết tự do không cộng được
với "chật". Module `returns` đã có mã lý do chuẩn hóa từ trước; thiếu đúng
đường đưa nó sang supply-chain.

**MỘT tín hiệu MỖI DÒNG**, không phải mỗi yêu cầu: một yêu cầu có thể trả
ba món với ba lý do khác nhau, và gộp lại sẽ buộc phải chọn một lý do đại
diện — mất đúng phần đáng giữ nhất.

`returns.Luu` tự mở giao dịch, nên đã thêm `LuuKemEvent` theo đúng khuôn
`checkout.SaveWithEvents`: yêu cầu và tín hiệu cùng thành công hoặc cùng
thất bại.

**Kiểm ở HAI tầng, mỗi tầng một trách nhiệm.** Module `returns` chịu trách
nhiệm PHÁT event đúng (bài ở `internal/app` đọc outbox); module
`supplychain` chịu trách nhiệm GHI tín hiệu đúng (bài ở module đó đọc
`demand_signal`). Gộp một bài sẽ không nói được bên nào hỏng.

**Bao phủ tín hiệu: 4/10 → 5/10.**

### P3-43 — YÊU THÍCH sinh HAI tín hiệu, đủ cả ba tín hiệu quý nhất

**Đã xong (13/09).**

`AddToWishlist` đã có sẵn cờ `notifyWhenAvailable` từ trước, được lưu xuống
database, và chú thích trong `public.go` tự gọi nó là *"lời hứa 'có hàng là
tôi mua' — thước đo nhu cầu"*. Tôi đã tưởng `NOTIFY_REQUEST` cần một tính
năng mới; **nó đã tồn tại**, chỉ thiếu dây.

Một dây nối được HAI tín hiệu, và chúng cố ý KHÔNG gộp:

```text
WISHLIST        "tôi muốn món này"     — ý định mua, chưa đúng thời điểm
NOTIFY_REQUEST  "có hàng là tôi mua"   — CAM KẾT
```

Chênh lệch giữa hai mức cam kết ấy chính là thứ quyết định nên sản xuất bao
nhiêu. Gộp lại là mất đúng thông tin đó.

**Ghi theo SẢN PHẨM, không đoán SKU.** Khách thường thích cả sản phẩm rồi
mới chọn size, nên `variant_id` có thể rỗng; điền một SKU đoán vào sẽ làm
mọi phép tổng hợp theo size sai. Cột `product_id` của `demand_signal` — cột
mà phép quét cột-không-ai-ghi từng gọi tên — nay có dữ liệu đúng mục đích.

**Bao phủ tín hiệu: 5/10 → 7/10, và đủ CẢ BA tín hiệu quý nhất**
(`SEARCH_NO_RESULT`, `STOCKOUT`, `NOTIFY_REQUEST`) — ba loại đo nhu cầu
KHÔNG được đáp ứng, thứ không bao giờ xuất hiện trong dữ liệu bán hàng.

### Một hàng rào không có test, tìm ra bằng cách phá

`ON CONFLICT DO NOTHING` nghĩa là bấm tim lần hai không ghi gì. Bộ phát
event nằm NGOÀI câu lệnh đó, nên `AddItemWithEvent` kiểm cờ "đã thêm được"
trước khi chạy nó — không kiểm thì nhu cầu của một sản phẩm bằng **số lần
bấm**, không phải số người muốn.

Phá thử bằng cách bỏ điều kiện ấy: **không bài nào đỏ.** Hàng rào có, test
thì không. Đã thêm `TestBamTimLanHaiKhongPhatTinHieuMoi`; phá lại thì đỏ.

Cùng lớp với bài học ở P3-40: viết hàng rào mà không phá thử thì không biết
nó có canh gì.

### Vì sao CHƯA dựng module `recommendation`

Tầm nhìn yêu cầu định nghĩa interface từ sớm, và đặc tả đã có 195 dòng.
Nhưng rà soát cho thấy **không có bên gọi nào đang chờ**: đặc tả API không
khai `similar_products`, không có `/products/{id}/similar`, không có endpoint
xu hướng nào. Dựng module bây giờ là tạo ca thứ 13 của lớp lỗi ở mục 8 —
lần này ở mức MODULE.

`size_recommendation` thì KHÁC: nó là trường đã khai trong `ProductDetail`,
có bên gọi thật, và dữ liệu vừa đủ (lịch sử mua + lý do trả hàng chuẩn hóa,
xong ngày 13/09). Nhưng nó cần điều phối chéo module — ai sở hữu "lịch sử
size của khách" — và đó là câu hỏi ranh giới cần ADR trước, không phải thứ
lặng lẽ quyết trong một lần sửa mã.

### Quét lỗi domain khai mà không ai trả về — kết quả ÂM

**Đã xong (16/09).** 140 lỗi domain được khai; **5** không bao giờ được trả
về. Cả năm đều KHÔNG phải khoảng hở — ghi ra để lần sau không quét lại:

| Lỗi | Vì sao không bao giờ xảy ra |
|---|---|
| `ErrBrandNotAuthorized` | hàng rào chống hàng giả dùng **struct kết quả** `SellPermission{Allowed, Reason, RequiredAction}` chứ không dùng lỗi — thiết kế TỐT HƠN, vì nó nói được cả "phải làm gì tiếp" |
| `ErrAuthorizationExpired` | như trên (`Reason = AUTHORIZATION_EXPIRED`) |
| `ErrCategoryCycle` | `parentID` chỉ đặt LÚC TẠO và không có thao tác đổi cha, nên vòng không hình thành được |
| `ErrInvariantBroken` | mọi phép biến đổi CHUYỂN số lượng giữa các trạng thái nên tổng bảo toàn theo cấu trúc — và `TestTransitionsPreserveTotal` chứng minh điều đó |
| `ErrTotalMismatch` | `Order.Total()` TÍNH TỪ dòng hàng, không lưu riêng, nên không có hai con số để lệch |

Đã xóa cả năm. Một lỗi khai mà không ai trả về mời người sau viết nhánh xử
lý cho một tình huống không tồn tại — cùng lý do đã xóa bề mặt API chết ở
P3-34.

Đáng chú ý: bốn trong năm là **hàng rào được thay bằng thiết kế mạnh hơn**,
không phải hàng rào bị quên. Đó là kết quả tốt, và nó nói rằng lớp lỗi "khai
mà không ai điền" KHÔNG lan sang vùng lỗi domain.

### ADR-0019 — gợi ý size thuộc về đâu

**Đã viết (16/09), trạng thái Proposed.**

`size_recommendation` là trường đã khai trong `ProductDetail`, đặc tả gọi nó
là *"cơ chế giảm trực tiếp tỷ lệ hoàn hàng"*, và `dto.go` ghi lý do chưa
điền là *"cần lịch sử mua hàng (Phase 2)"*. **Từ 13/09 lý do đó không còn
đúng** — `RETURN_HISTORY` là nguồn mạnh nhất và nó vừa được nối ở P3-42.

Vấn đề thật không phải dữ liệu mà là **phụ thuộc vòng**: gợi ý size cần dữ
liệu của `order`, `returns`, `product`, và bên gọi lại chính là `product`.
Mọi cách đặt logic vào một module rồi để `product` gọi nó đều tạo vòng, vì
module đó cần `product` để dịch SKU sang size.

Đề xuất: **ghi `size` vào event lúc phát** (`checkout.completed`,
`returns.requested`), để module gợi ý chỉ đọc event và giữ read model riêng
— không gọi module nào lúc phục vụ request, nên cũng không làm chậm trang.

Read model lưu **quan sát** `(khách, thương hiệu, size, GIỮ|CHẬT|RỘNG)`,
không lưu kết luận đã tính sẵn — cùng lý do sổ cái lưu bút toán chứ không
lưu số dư.

Phạm vi đợt đầu: **đúng một phương thức**. Bốn phương thức còn lại của
interface khai nhưng trả rỗng theo cơ chế dự phòng bắt buộc, cho tới khi có
bên gọi thật — vì đặc tả API hiện KHÔNG khai `similar_products` hay endpoint
xu hướng nào.

### P3-44 — CI, và tám hàng rào nay tự chạy

**Đã xong (16/09).**

Dự án đã đầu tư nhiều vào hàng rào tự động — `archcheck` tám quy tắc ranh
giới, canh tuyến module ↔ app, canh ma trận phân quyền, canh đặc tả ↔ mã
bằng `x-phase`, hai bài khứ hồi trường, canh phễu, canh giới hạn sự kiện.
**Không cái nào tự chạy.** Makefile thậm chí đã có sẵn mục tiêu `check` kèm
chú thích *"Chạy toàn bộ kiểm tra như CI"* — CI được dự tính từ đầu và chưa
bao giờ tồn tại.

`.github/workflows/ci.yml` gọi CHÍNH các mục tiêu Makefile thay vì viết lại
lệnh: viết lại nghĩa là có hai định nghĩa của "kiểm tra", và chúng sẽ lệch
nhau — lỏng hơn máy thì CI vô dụng, chặt hơn thì người viết mã không tái
hiện được lỗi.

Ba job: **go** (định dạng, vet, ranh giới, test với Postgres thật, test có
race detector), **api** (lint đặc tả, kiểu TypeScript đã sinh lại chưa,
typecheck, lint, test đơn vị web), **alerts** (`promtool` kiểm và chạy test
luật cảnh báo).

Hai chi tiết đáng ghi:

- Phiên bản Go đọc TỪ `go.mod`, không ghi cứng. Ghi cứng nghĩa là nâng Go
  phải sửa hai chỗ, và chỗ bị quên sẽ là CI — chạy khác phiên bản với máy
  là một dạng lệch im lặng.
- Dịch vụ Postgres tự tạo `gouse_test` qua `POSTGRES_DB`, nên CI **không
  cần `psql`**. Bớt một phụ thuộc vào ảnh runner là bớt một thứ đổi được
  dưới chân mình.

**Đã kiểm từng lệnh tại máy trước khi commit** — `fmt-check`, `vet`, `arch`,
`test`, `test-race`, `types:check`, `typecheck`, `lint`, `playwright unit`:
tất cả đạt. Một tệp CI chưa từng chạy đúng là thứ mục 8 của tài liệu này
phê bình.

Chưa kiểm được tại máy: job `alerts`, vì `promtool` không có trên máy này.

### P3-45 — 17/17 luật cảnh báo có test, và một luật KHÔNG BAO GIỜ kêu được

**Đã xong (16/09).** Viết bài cho 9 luật còn thiếu. Bài đầu tiên chạy đã đỏ
— và nó đỏ vì **luật sai, không phải vì bài sai**:

```promql
gouse_db_pool_connections{state="acquired"}
  / gouse_db_pool_max_connections > 0.9        ← KHÔNG BAO GIỜ khớp
```

PromQL khớp phép chia theo TOÀN BỘ nhãn. Vế trái có `state="acquired"`, vế
phải **không có nhãn `state`** (xác nhận ở `internal/platform/database/metrics.go`:
`connect` khai `[]string{"state"}`, `toiDa` khai `nil`). Hai tập nhãn không
bao giờ khớp, biểu thức luôn rỗng, và `DatabasePoolNearLimit` **chưa từng
có khả năng kêu**.

Đây đúng là thứ phần mở đầu của chính tệp test đã cảnh báo: *"một biểu thức
đúng cú pháp nhưng lọc nhầm nhãn ... nó chạy, không bao giờ khớp dòng nào,
và không bao giờ kêu"*. Sửa bằng `ignoring(state)`.

**Mỗi luật có ít nhất một ca NGƯỢC**, vì không có ca ngược thì một luật
"kêu với mọi thứ" vẫn qua được mọi ca thuận. Ba ca ngược đáng kể:

| Ca ngược | Bắt được lỗi gì |
|---|---|
| tồn đọng CAO nhưng ĐỨNG YÊN | luật đo XU HƯỚNG bị đổi thành đo MỨC — 5.000 event ổn định là bình thường, 50 event tăng đều mới là hỏng |
| chỉ có dữ liệu GHI chậm | luật ĐỌC quên bộ lọc `operation="select"` sẽ kêu vì dữ liệu của phép ghi |
| pool dùng 80% | luật là một PHÉP CHIA; quên mẫu số sẽ đúng ở ca thuận và sai ở đây |

**Một bài của tôi xanh vì lý do sai.** Ca ngược của `OutboxOldestPendingTooOld`
đặt mốc vào phút mà giá trị ĐÃ vượt ngưỡng — nó xanh nhờ `for: 2m` chưa
trôi hết, không phải nhờ ngưỡng. Phá thử bằng cách đổi `> 300` thành
`>= 290` thì nó VẪN XANH. Đã sửa chuỗi để giữ 290 suốt bốn phút; phá lại
thì đỏ.

Bốn phép phá đã chạy trên luật: bỏ `ignoring(state)`, đổi `deriv` thành so
mức, bỏ bộ lọc `operation`, hạ ngưỡng. Cả bốn đỏ đúng chỗ.

`promtool` không có trên máy này nên tôi tải bản dùng riêng vào scratchpad
để chạy — CI thì tự cài ở job `alerts`.

```text
có test (8)     WorkerJobStalled và bảy luật khác
KHÔNG test (9)  DatabasePoolExhausted · DatabasePoolNearLimit
                DatabasePoolWaiting · DatabaseReadSlow · DatabaseWriteSlow
                OutboxBacklogGrowing · OutboxOldestPendingTooOld
                WorkerJobFailing · WorkerJobRunningTooLong
```

`promtool check rules` kiểm cú pháp CẢ 17, nhưng chỉ 8 luật có bài chứng
minh chúng kêu đúng lúc. Phiên 11/09 đã có một luật mức nghiêm trọng LUÔN
kêu vì ngưỡng cố định không khớp nhịp job — lỗi đó thuộc nhóm có test, và
vẫn lọt tới lúc có người đọc. Chín luật không test thì không có gì chặn.

### P3-46 — lượt xem thành tín hiệu nhu cầu (7/10 → 8/10)

**Đã xong (16/09).** Khép mắt xích `Behavior Data → Demand Signal` mà tầm
nhìn gọi tên: đường thu hành vi (12/09) lấp nửa đầu, job này là nửa sau.

**GOM theo NGÀY × SẢN PHẨM, không ghi 1:1.** Lượt xem có khối lượng lớn hơn
mọi tín hiệu khác hai bậc; ghi từng lượt làm bảng tín hiệu phình theo lưu
lượng ĐỌC chứ không theo nhu cầu, và mọi phép tổng hợp về sau vẫn phải gom
lại.

**Đếm PHIÊN, không đếm lượt.** Một người mở đi mở lại một trang mười lần là
MỘT người muốn món đó. Đếm lượt làm nhu cầu của những trang khách hay quay
lại — trang ảnh đẹp, trang nhiều biến thể — cao giả tạo. Cùng cách đếm mà
tỷ lệ chuyển đổi đang dùng.

**Chạy lại KHÔNG đếm hai lần, và không cần con trỏ.** Một chỉ mục duy nhất
MỘT PHẦN (`WHERE source_type = 'view_rollup'`) cho phép `ON CONFLICT DO
UPDATE`: đếm lại cùng một ngày ra cùng một dòng với số mới. Job chạy mỗi 30
phút vì thế an toàn, và chạy giữa ngày cho con số ĐÚNG chứ không phải con
số cộng dồn. Chỉ mục một phần nên nhật ký chỉ-thêm của mọi loại tín hiệu
khác không bị đụng tới — có bài test canh đúng điều đó.

**Nối ở tầng composition.** `analytics` không biết `supplychain` tồn tại và
ngược lại; worker là nơi duy nhất được biết cả hai.

`CLICK` vẫn chưa có bên phát: danh sách tên sự kiện client được gửi là danh
sách ĐÓNG (`page_view`, `product_view`, `search`), và thêm `click` vào đó
khi chưa client nào gửi sẽ lặp lại đúng lớp lỗi ở mục 8.

### P3-47 — CI bắt được lỗi đầu tiên: mốc thời gian NANO không lưu được

**Đã xong (16/09).** CI đỏ hai lượt liên tiếp ở bước `Test`. Sau mười giả
thuyết bị loại, Docker cho câu trả lời trong một lần chạy:

```text
CreatedAt(): ghi 2026-09-16 13:01:00.281165804, đọc lại ...281165
```

**`time.Time` của Go giữ tới NANO giây; `timestamptz` của PostgreSQL chỉ
lưu tới MICRO.** Ghi một mốc có phần nano khác 0 nghĩa là giá trị trong bộ
nhớ và giá trị đã lưu KHÁC NHAU — im lặng, và mãi mãi. Hệ quả thấy được:
một thực thể vừa tạo KHÔNG bằng chính nó sau khi đọc lại.

**Vì sao ẩn suốt trên macOS.** Đồng hồ macOS trả mốc có độ phân giải thô
hơn, nên phần nano thường đã bằng 0 và vòng đọc-ghi tình cờ khớp. Trên
Linux, `time.Now()` có độ phân giải nano thật.

Đây đúng là loại khác biệt mà CI tồn tại để bắt — và nó bắt được ở **lượt
chạy đầu tiên**. Bộ test đã xanh hàng tháng trên máy phát triển.

**Sửa ở GỐC, không nới test.** `types.Now()` trả "bây giờ" theo độ chính
xác hệ thống LƯU ĐƯỢC, và 17 bản `systemClock` cùng 42 chỗ trong test đều
dùng nó. Cùng nguyên tắc đã áp cho cột `DATE` ở P3-36: làm bộ nhớ khớp với
kho lưu trữ, thay vì che sai lệch bằng một phép so lỏng hơn.

Nới test sẽ để lại đúng thứ đã sửa: hai giá trị khác nhau mà không gì báo.

### Cách tìm ra — và chi phí của việc thiếu công cụ

Mười giả thuyết bị loại bằng suy luận và thử nghiệm tại máy trước khi có
Docker: dữ liệu mẫu, múi giờ, migration từ số 0, đúng commit đỏ, phân biệt
hoa/thường, tệp theo nền tảng, phiên bản Postgres 16 → 18, mức song song,
collation `C`, tệp bị `.gitignore`.

**Không cái nào đúng.** Một container Linux cho câu trả lời trong một lần
chạy đầu tiên.

Bài học ghi lại: khi lỗi CHỈ xảy ra ở một môi trường, tái hiện môi trường
đó rẻ hơn mọi phép suy luận cộng lại. Và `exit code 2` từng dẫn tôi đi
nhầm hướng suốt — đó là mã của GNU `make` khi một recipe hỏng, không phải
mã của `go test`; `go test` thoát 1, tức là CÓ BÀI ĐỎ chứ không phải lỗi
dựng.

### CI đỏ ở lần chạy đầu — đã loại sáu giả thuyết

Lần push đầu tiên: job `api` và `alerts` XANH, job `go` đỏ ở bước `Test`
với `exit code 2`. Chú thích của GitHub không kèm chi tiết, và API log cần
xác thực (403) nên không đọc được từ đây.

Đã loại bằng cách kiểm tại máy:

| Giả thuyết | Kết quả |
|---|---|
| khuôn ở máy có dữ liệu mẫu mà CI không có | cả hai đều RỖNG |
| múi giờ (máy ICT, CI UTC) | chạy `TZ=UTC` vẫn xanh |
| migration chỉ chạy được khi migrate dần | dựng từ số 0 rồi test: xanh |
| cây hiện tại đã vô tình sửa | chạy đúng commit `b3f87bc` qua worktree: xanh |
| phân biệt hoa/thường (macOS ↔ Linux) | không có tệp/import nào lệch |
| tệp theo nền tảng (`_linux.go`…) | không có |

Khác biệt còn lại là **phiên bản PostgreSQL**: máy chạy 18.4, CI chạy 16.
`docs/10-roadmap/todo.md` nêu rõ CI dự kiến dùng `postgres:18` — tôi đã
dùng nhầm 16. Đã sửa. CI chạy phiên bản khác máy phát triển là một nguồn
khác biệt không ai kiểm soát.

Cùng lúc bổ sung yêu cầu thứ hai của `todo.md` mà workflow đầu thiếu:
**kiểm migration ĐẢO ĐƯỢC** (`down -all` rồi `up` lại). Đã chạy thử tại
máy: sạch.

Nếu lần push này vẫn đỏ thì cần nội dung log — hoặc cài `gh` để tôi tự đọc.

### P3-48 — GỢI Ý SIZE: trường đã khai nay có dữ liệu thật

**Đã xong (16/09).** Thực thi ADR-0019.

`size_recommendation` khai trong `ProductDetail` từ lâu; đặc tả gọi nó là
*"cơ chế giảm trực tiếp tỷ lệ hoàn hàng"*, và `dto.go` ghi lý do chưa điền
là *"cần lịch sử mua hàng (Phase 2)"*. Từ 13/09 lý do đó hết đúng.

**Lưu QUAN SÁT, không lưu kết luận.** Bảng `size_observation` giữ
`(khách, thương hiệu, size, PURCHASED|TIGHT|LOOSE)`. Không có cột "size gợi ý
đã tính sẵn" — cùng lý do sổ cái lưu bút toán chứ không lưu số dư: quy tắc
gợi ý SẼ đổi, và đổi quy tắc không được làm mất dữ liệu đã quan sát.

**Trả hàng thắng lần mua.** Khách trả vì size là người CHỦ ĐỘNG nói ra size
đó sai và sai hướng nào; khách giữ hàng thì mơ hồ — có thể vừa, có thể ngại
trả. Quan sát trả hàng mới nhất thắng mọi lần mua.

**Không đoán.** Thang size lấy theo đúng thứ tự biến thể của sản phẩm đang
xem. Size ngoài thang, hoặc chật ở size lớn nhất, thì KHÔNG gợi ý — và
tuyệt đối không rơi xuống "size đã mua", vì khách vừa nói size ấy sai.

Bốn phép phá trên quy tắc đều đỏ đúng chỗ: đảo chiều dịch size, cho lần mua
thắng trả hàng, rơi xuống size đã mua khi hết thang, và sắp lại thang theo
bảng chữ cái.

**Phạm vi: ĐÚNG MỘT phương thức.** Bốn phương thức còn lại của đặc tả
(sản phẩm tương tự, xu hướng, hoàn thiện bộ, nội dung liên quan) không có
bên gọi nào — đặc tả API không khai `similar_products`, không có endpoint
xu hướng. Dựng chúng bây giờ là tạo thêm một ca "khai mà không ai gọi".

### Lệch khỏi ADR-0019, và vì sao

ADR chốt phương án B: ghi `size` vào payload event để module gợi ý không
phải hỏi `product`. Lúc thực thi mới thấy B đắt hơn cần thiết —
`CartItemSnapshot` không mang size lẫn `brand_id`, nên chúng phải luồn qua
cart → checkout → dòng đơn hàng → returns, cộng một lần nâng phiên bản
`checkout.completed` (tám bên nhận khai lại).

Cách đã làm cắt vòng ở ĐẦU KIA: `product` không import module gợi ý; tầng
interfaces của nó khai một cổng hẹp và `internal/app` nối vào. Chiều phụ
thuộc chỉ còn một: `recommendation → product`.

Tính chất mà B bảo vệ vẫn giữ: việc tra `product` xảy ra lúc dựng read
model từ event, còn lúc phục vụ request module chỉ đọc bảng của chính nó —
nên gợi ý không làm chậm trang sản phẩm.

Đã ghi cả phần này vào ADR, kèm ranh giới: nếu sau này `product` cần gợi ý
ở tầng application thì vòng quay lại và phương án B mới thực sự cần.

### P3-49 — 86/86 tuyến có test, và hai tuyến cuối là hai rủi ro khác nhau

**Đã xong (16/09).** Trục quét mới: **tuyến có thật mà không bài test nào
gọi tới**. Kết quả 84/86 — độ phủ tốt — và đúng hai tuyến còn lại, mỗi cái
một loại rủi ro.

**`POST /api/v1/auth/logout`.** Đăng xuất không thu hồi được phiên là lỗ
hổng NHÌN TỪ NGOÀI KHÔNG THẤY: giao diện báo đã đăng xuất, cookie biến mất,
nhưng ai giữ bản sao token — người mượn máy, một dòng log, một tiện ích
trình duyệt — vẫn đăng nhập lại được.

Bài kiểm vì thế KHÔNG chỉ xem cookie đã xóa. Nó GIỮ LẠI token rồi thử dùng
sau khi đăng xuất, đúng cách kẻ giữ token sẽ làm.

Bài thứ hai canh chiều ngược: đăng xuất trên điện thoại KHÔNG được đá người
dùng khỏi máy tính. Sai theo hướng này khó thấy hơn — người dùng chỉ thấy
mình bị đăng xuất "vô cớ".

Mã vốn đã đúng cả hai chiều; nay có bài canh. Hai phép phá đều đỏ đúng chỗ.

**`GET /api/v1/orders/{order_id}/shipments`.** Tuyến này phục vụ
`estimated_delivery_date` — trường mà đến 11/09 vẫn rỗng trên mọi đơn thực
hiện (P3-36). Đã sửa, nhưng chưa bài nào đi qua tuyến KHÁCH thật sự gọi.

> Một trường tính đúng ở domain mà không tới được response thì với khách nó
> vẫn không tồn tại.

Bài kiểm đi trọn: trước khi bàn giao KHÔNG được hứa ngày nào (đồng hồ của
hãng chưa chạy), sau khi bàn giao phải thấy cả ngày dự kiến lẫn mã vận đơn.
Kèm một bài hàng rào: số điện thoại khác không xem được lô hàng của đơn
này — mã vận đơn và trạng thái giao đủ để lần ra đơn người khác.

### Còn lại của nửa CẦU — chưa làm

```text
3/10 loại tín hiệu nhu cầu chưa có bên phát:
    VIEW · CLICK          dữ liệu đã có (đường thu hành vi), nhưng khối
                          lượng khác hai bậc so với tín hiệu — cần quyết
                          gom trước khi ghi hay ghi 1:1
    SEARCH                đã có SEARCH_NO_RESULT, chưa có lượt tìm thành công

module `recommendation`   KHÔNG tồn tại, dù tầm nhìn yêu cầu định nghĩa
                          interface TỪ SỚM và đã có đặc tả 195 dòng.
                          Hai trong bốn quy tắc MVP dùng được dữ liệu đang
                          có (sản phẩm tương tự, xu hướng 7 ngày).
```

Khâu `Behavior Data → Demand Signal` nay có dữ liệu ở đầu vào; việc nối
tiếp sang tín hiệu VIEW còn một câu hỏi về khối lượng (hàng triệu lượt xem
so với hàng nghìn tín hiệu) chưa quyết.

---

### P3-50 — một lượt chạy thật trên Docker, và sáu thứ chỉ ở đó mới lộ ra

Dựng cả stack bằng Docker (postgres 18 + api + worker, `APP_ENV=production`,
52 migration, dữ liệu mẫu qua `SeedDemo`) rồi đi hết chuỗi mà một khách
thật đi: đăng ký → đăng nhập → xem hàng → giỏ → thanh toán → đặt đơn →
nhà bán bàn giao → giao xong → thu tiền COD → xin trả hàng → gửi sự kiện
hành vi → đổi cấu hình nghiệp vụ.

Không bước nào trong số này được tìm ra bằng đọc mã. Cả sáu đều cần một
request thật và một response thật.

| Lỗi | Hình dạng | Đã sửa |
|---|---|---|
| Lỗi PHIÊN nói về mật khẩu | `/auth/refresh` trả "Email hoặc mật khẩu không đúng" cho request không mang email lẫn mật khẩu | `translatePhienErr` |
| Token hết hạn → 403 ở checkout | client KHÔNG thử lại sau 403, nên khách kẹt giữa bước thanh toán dù refresh token còn hạn | `httpserver.TokenRejected` |
| Token hết hạn → 404 ở ba đường đọc đơn | chủ đơn được trả lời "đơn của bạn không tồn tại" | `httpserver.ExpiredTokenError` |
| Kiện hàng mang mã dòng của PHIÊN | `order_line_ids` trả `cln_…` còn đơn trả `oln_…`; phép ghép khớp 0 dòng trên MỌI đơn | `PlacedOrder.Lines` + migration 000053 |
| `size_recommendation` không bao giờ xuất hiện | hai chỗ đứt độc lập: tham số truyền vào rồi không dùng, và tuyến thiếu middleware nhận diện khách | gán vào DTO + `ResolveShopperReadOnly` |
| `cmd/taonhaban` panic mọi lần chạy | thiếu khóa mã hóa; đăng nhập một tài khoản không ai tạo; thiếu biến môi trường thì panic GIỮA CHỪNG | tự tạo tài khoản, kiểm biến trước khi ghi |

**Cái được kiểm chứng là ĐÚNG** cũng đáng ghi, vì mỗi cái là một bản sửa
cũ nay có bằng chứng trên hệ thống chạy thật: ngưỡng miễn phí ship
(đơn 1.960.000đ miễn phí, đơn 259.000đ thu 30.000đ), thuế 8% tính gộp
trong giá, `shipping_method` vào đơn thực hiện, `estimated_delivery_date`
ghi lúc bàn giao, COD ghi `paid_at` và bút toán PAYMENT_RECEIVED khớp sổ
(phải thu về 0), lý do trả hàng thành quan sát size, và đổi
`checkout.free_shipping_threshold` qua `/admin/config` có tác dụng ở
LƯỢT THANH TOÁN KẾ TIẾP kèm bản ghi kiểm toán đủ người-lý-do-giá trị cũ.

#### Còn mở: `conversion_rate` bằng 0 vĩnh viễn — CẦN MỘT QUYẾT ĐỊNH

Đo trên hệ thống thật: `gmv`, `order_count`, `aov` tính đúng;
`conversion_rate` và `session_count` bằng 0 với dữ liệu có thật.

Hai nguyên nhân chồng lên nhau:

```text
1. `EventPurchase = "purchase"` được ĐỌC để tính tử số, và KHÔNG AI GHI.
   Sự kiện thật sự được ghi lúc đặt đơn tên là `order.placed`.
   → dạng lỗi mục 8, nhưng sửa tên KHÔNG làm kết quả khác 0, vì:

2. Cột `session_id` chứa BA không gian mã khác nhau:
       product_view / search   ses_…   phiên duyệt web (cookie)
       add_to_cart             crt_…   mã giỏ hàng
       checkout_start          crt_…   mã giỏ hàng
       order.placed            chk_…   mã phiên thanh toán
   Mẫu số đếm `ses_…`, tử số đếm `chk_…`. Hai tập KHÔNG BAO GIỜ giao nhau,
   nên tỷ lệ bằng 0 bất kể bán được bao nhiêu.
```

Mỗi lựa chọn đều có chú thích giải thích và đều hợp lý KHI XÉT RIÊNG —
"một giỏ là một lượt mua sắm", "checkout id nối các sự kiện của cùng một
lượt mua". Cộng lại thì phễu không nối được một bước nào.

Đây KHÔNG phải lỗi gõ nhầm mà là câu hỏi mô hình hoá: **một "phiên" là
gì** — lượt duyệt, lượt mua sắm, hay lượt thanh toán? Câu trả lời đổi ý
nghĩa của một chỉ số đã công bố, nên theo mục 7 nó cần ADR trước, không
sửa thẳng. Việc kèm theo: đưa mã phiên duyệt (`ses_…` từ cookie
`shopper_session`) vào payload của event giỏ/checkout — đường đã có sẵn,
chỉ là chưa ai truyền qua.

#### Còn mở: `shipping_groups` khai trong đặc tả, không có trong mã

`Checkout.shipping_groups` (thời gian giao và phí ship RIÊNG cho từng nhà
bán) không xuất hiện ở bất kỳ file `.go` nào. Dữ liệu thì ĐÃ CÓ:
`fulfillment.EstimateShipping` tính sẵn `PerSource` kèm `EstimatedDays`,
và adapter của checkout vứt đi tất cả trừ `Total`.

Chú thích ở `ShippingPort` nói phần còn lại để "trang hiển thị hỏi thẳng
fulfillment" — nhưng KHÔNG có endpoint nào như vậy, cả trong mã lẫn trong
đặc tả. Nên với đơn trộn hàng ba nhà bán, khách thấy một con số phí gấp
ba mà không có cách nào biết vì sao, và không biết kiện nào tới ngày nào.

#### Vặt: `BrandRef.name` là trường BẮT BUỘC mà API cố ý không trả

`dto.go` giải thích rõ và hợp lý (product không gọi catalog ở tầng trình
bày; `GET /api/v1/brands/{id}` là nguồn đúng và nó chạy tốt). Nhưng đặc
tả vẫn ghi `required: [id, name]`. Một trong hai phải đổi — sửa đặc tả là
đúng, vì quyết định của mã mới là quyết định đã cân nhắc.

---

### P3-51 — biến phép đối chiếu hai response thành hàng rào thường trực

P3-50 kết thúc bằng một kỹ thuật mới (đối chiếu HAI response với nhau) và
hai lỗi tìm được bằng nó. Mục này biến kỹ thuật ấy thành thứ chạy mỗi lần
`go test`, rồi dùng chính nó để quét.

#### Phép quét: không gian mã

`TestKhongGianMaKhongLanNhau` không mang bảng kỳ vọng viết tay. Nó đọc
luật ra từ dữ liệu:

```text
1. tiền tố trong cột `id` của bảng T ĐỊNH NGHĨA không gian mã của T
2. mọi cột tên `T_id` ở bất kỳ bảng nào phải nằm trong không gian đó
```

Nên bảng mới và cột mới tự động được phủ. Lỗi `order_line_id` chứa `cln_`
— thứ cần một lượt chạy Docker thật và một phép so bằng mắt mới tìm ra —
nay đỏ trong 0,3 giây.

Hai sổ đi kèm, khác nhau có chủ ý: `polymorphicExceptions` là THIẾT KẾ (cột đa
hình, phải chỉ ra cột phân loại đi kèm), `noDaBiet` là NỢ (đang sai, chờ
quyết định — ghi ra thay vì đỏ, vì chặn cả bộ test vì một việc chưa quyết
được thì người ta xóa phép kiểm chứ không đi quyết).

Chạy lần đầu nó tự tìm ra `event_log.session_id` — tức lỗi
`conversion_rate` bằng 0 của P3-50, từ một hướng hoàn toàn khác.

Chạy thêm phép quét ấy trên DB phát triển (3.207 đơn, 27.111 sự kiện) cho
đúng bốn ca ngoài hai ca đã biết, và cả bốn đều KHÔNG phải lỗi:
`audit_log.resource_id` / `demand_signal.source_id` /
`event_outbox.aggregate_id` đa hình có cột phân loại;
`inventory_item.inventory_owner_id` chứa hằng canh của nền tảng.

#### Lỗi tìm được: khách ĐÃ ĐĂNG KÝ chưa từng nhận thư xác nhận đơn

```text
khách VÃNG LAI    → order_confirmed | SENT
khách ĐÃ ĐĂNG KÝ  → order_confirmed | SKIPPED | "thiếu địa chỉ người nhận"
```

Ngược đúng chiều đáng lẽ phải có. `Recipient` lấy từ `guest_email` — ô mà
chỉ khách vãng lai gõ. Một gốc hỏng hai đường: thư báo giao hàng cũng
trống, vì fulfillment chép `notify_email` từ chính trường rỗng đó.

Sửa bằng một cổng hẹp tra email hồ sơ khi ô thanh toán trống, thay vì
nhồi email vào payload event — cùng phép tra vá được cả hai đường, và
không phải bắt tám bên nhận khai lại `MaxEventVersion` cho một trường một
bên dùng.

#### Khoảng hở phủ test đã đóng

Bộ bên nhận của lớp test tích hợp thiếu `analytics` và `notification`:
chú thích ở `dangKyBenNhan` tự ghi nhận điều đó, và đấy chính là lý do
lỗi trên sống sót. Hai đường ấy chỉ chạy ở worker, nơi không bài test
tích hợp nào đi qua. Nay đã đăng ký; `supplychain` vẫn còn thiếu vì module
đó chưa nằm trong `Modules` của internal/app.

---

### P3-52 — `shipping_groups`: "món nào đến trước" nay trả lời được

Mục còn mở của P3-50, nay đã xây. `Checkout.shipping_groups` có trong đặc
tả từ đầu và không có trong bất kỳ file `.go` nào.

Phần lớn dữ liệu ĐÃ được tính sẵn rồi bị vứt: `EstimateShipping` trả phí
và số ngày cho từng nguồn, adapter của checkout giữ mỗi `Total`. Chú thích
ở cổng ấy nói phần còn lại để "trang hiển thị hỏi thẳng fulfillment" —
nhưng không có endpoint nào như vậy, cả trong mã lẫn trong đặc tả.

**Thứ còn thiếu thật sự là thời gian chuẩn bị hàng.** Trong một phiên, mọi
nhóm dùng chung phương thức giao nên chung số ngày vận chuyển; thứ DUY
NHẤT làm các nhóm khác ngày nhau là thời gian chuẩn bị của từng nhà bán.
Thiếu nó thì bảng kê trả lời "món nào đến trước" bằng "tất cả cùng lúc" —
tức xây xong mà vô nghĩa.

Migration 000054 đưa `handling_time_hours` đi theo món: offer → giỏ →
phiên, đóng băng như giá và tỷ lệ hoa hồng. Qua giỏ chứ không tra thẳng
marketplace, vì `cart` là ranh giới đọc offer còn `checkout` đóng băng thứ
cart đưa sang.

Ba quyết định trong phép tính, mỗi cái có một bài test riêng:

```text
giờ chuẩn bị của nhóm   lấy LỚN NHẤT — kiện chỉ đi khi món chậm nhất xong
phí của nhóm            chia từ phí THỰC THU, không từ phí ƯỚC TÍNH
phần lẻ                 chia theo phần dư lớn nhất
```

Quyết định giữa là chỗ dễ vỡ nhất: miễn phí ship đưa tổng về 0 trong khi
ước tính từng nguồn vẫn dương, nên chia sai chỗ này cho ra bảng kê thu
tiền nằm dưới một dòng tổng ghi 0đ.

Bảng kê là trạng thái DẪN XUẤT, không lưu database: phí và dòng hàng đã ở
trên phiên, biểu phí đọc từ cấu hình vận hành trong bộ nhớ nên ước tính
không chạm database.

**Đã đóng luôn mục vặt của P3-50:** `BrandRef` và `CollectionRef` bỏ
`name` khỏi `required`. Quyết định của mã (không gọi catalog ở tầng trình
bày; `GET /api/v1/brands/{id}` là nguồn đúng) là quyết định đã cân nhắc,
nên đặc tả sửa theo mã chứ không ngược lại.

---

### P3-53 — ADR-0020 xong cả ba bước: phễu chuyển đổi nối được

`conversion_rate` bằng 0 vĩnh viễn vì tử số và mẫu số đếm hai không gian
mã khác nhau. ADR-0020 quyết "một phiên là MỘT LƯỢT TRUY CẬP", và ba bước
thực hiện xong trong ngày 17/09.

```text
1. conversion_rate báo "chưa đo được" thay vì 0
2. cart_conversion_rate — đo được ngay, cả hai đầu ở máy chủ
3. visit_id đi từ trình duyệt tới domain event
```

Bước 3 chạm cả hai phía: `X-Visit-Id` → giỏ → phiên thanh toán → domain
event → `event_log.session_id`, và cửa hàng sinh mã trong `sessionStorage`
rồi gắn vào mọi lời gọi. Hai event tăng phiên bản (`cart.item_added` v2,
`checkout.completed` v9), tám bên nhận khai lại `MaxEventVersion`.

#### Hai lỗi khác lộ ra dọc đường

**`order_count` đếm số DÒNG sự kiện.** `order.placed` phát một sự kiện cho
MỖI nhà bán, nên một đơn trộn hàng ba nhà bán được tính là ba đơn, và
`aov` chia cho con số ấy nên nhỏ đi ba lần. Sai ở đúng loại đơn mà cái chợ
tồn tại để tạo ra, và sai theo hướng số đơn trông ĐẸP hơn thực tế. Không
bài test nào bắt được vì mọi bài đều dựng đơn một nhà bán.

**Cửa hàng chưa từng gửi `product_view`.** Đường `POST /api/v1/events` có
đặc tả, có test, có giới hạn tần suất, và không có bên gọi — nên mẫu số
rỗng ở production kể cả khi backend đúng. Dạng lỗi mục 8, lần này ở phía
client, và chỉ lộ ra khi đi tìm bên gọi THẬT của một endpoint.

#### Ba bài test cũ khóa nhầm hành vi

Hai bài đòi `session_id` bằng mã giỏ — đúng thứ ADR overturn. Một bài của
`conversion_rate` tự ghi sự kiện tên `purchase` để làm tử số, nên nó xanh
suốt trong lúc chỉ số ấy bằng 0 trên hệ thống thật.

Bài thứ ba nay kiểm CƠ CHẾ, chạy trên chính nội dung sổ `ChuaDoDuoc`: sổ
có dòng nào thì dòng ấy phải trả lý do và lý do phải trỏ tới một ADR; sổ
rỗng thì không chỉ số nào được báo chưa đo được. Nhờ vậy nó không chết khi
nợ được trả, và tự phủ dòng nợ tiếp theo.

---

### P3-54 — thư MARKETING phải có đồng ý, và ai được cho đồng ý

`Category.RequiresConsent()` được viết cẩn thận, kèm chú thích giải thích
lý do pháp lý — và không dòng mã nào gọi nó. Cùng hình dạng với
`promotion.RecordUsage` ngày trước: quy tắc đúng nằm sau một hàm không ai
gọi.

docs/04-modules/notification.md mục 5 là **bắt buộc tuân thủ** và thuộc
MVP. Hôm nay hệ thống chưa gửi thư marketing nào nên rủi ro còn tiềm ẩn,
nhưng lá thư marketing ĐẦU TIÊN sẽ đi thẳng ra ngoài mà không ai chặn — và
một lần gửi không rút lại được.

Nay `Send` từ chối theo hướng ĐÓNG. Bốn tình huống, cùng một kết quả:

```text
khách chưa đồng ý          →  không gửi
tra đồng ý HỎNG            →  không gửi
chưa nối cổng tra          →  không gửi
không biết người nhận nào  →  không gửi
```

Chỉ "chắc chắn CÓ đồng ý" mới mở đường. Kiểm theo KÊNH chứ không chỉ theo
loại nội dung: tick ô nhận email khuyến mãi không phải giấy phép nhắn tin.

Hỏi LÚC GỬI, không tin payload — mục 5 gọi đây là "ngoại lệ có kiểm soát
duy nhất" của quy tắc không-gọi-ngược, vì đồng ý có thể bị rút SAU khi
event được phát.

#### Thế bất đối xứng phải biết trước

Hàng rào đã dựng. Nhưng KHÔNG CÓ đường nào để khách cho đồng ý:
`marketing_consent` nằm trong `CustomerPreferences`, và cả khối ấy đang bị
hoãn vì **số đo cơ thể** cần mã hóa khi lưu (P3-14) — chính đặc tả ghi
"CHƯA được trả về".

Hệ quả: tính năng marketing đầu tiên sẽ chạy đúng luật và gửi được KHÔNG
MỘT LÁ THƯ NÀO, cho tới khi có đường ghi đồng ý. Trạng thái ấy AN TOÀN, và
nó cũng dễ bị đọc nhầm thành "bộ gửi hỏng".

Việc nhỏ gỡ được nút này: tách `marketing_consent` ra khỏi khối
`CustomerPreferences`. Nó là hai cờ boolean, KHÔNG phải dữ liệu nhạy cảm,
nên nó không cần chờ phần mã hóa số đo cơ thể. Hai thứ nằm chung một khối
chỉ vì cùng là "tùy chọn của khách".

#### ĐÃ QUYẾT (17/09): bỏ `notification_preference`

Bảng ấy đã migrate và KHÔNG dòng mã nào chạm tới. Đặc tả mục 9 khai
`GetPreferences` / `UpdatePreference` trong interface công khai.

Nhưng `customer_consent` nay là điểm cưỡng chế, và hai bảng mô hình hóa
cùng một thứ: một cái là bản ghi PHÁP LÝ (có lịch sử, có mốc thời gian),
một cái là công tắc giao diện. Dựng cái thứ hai bây giờ sẽ là một bảng
điều khiển không điều khiển gì — đúng thứ mục 8 gọi là "bảng rỗng chỉ tạo
cảm giác tính năng đã có".

Tiền lệ: `buy_box_offer` bị BỎ khỏi đặc tả vì trường ở mức sản phẩm không
có nghĩa đúng. Câu hỏi này cùng dạng, và câu trả lời cũng vậy — migration
000055 xóa bảng, mục 8 và 9 của notification.md bỏ nó cùng hai phương thức
`GetPreferences`/`UpdatePreference`.

Cần độ mịn hơn (kênh PUSH, IN_APP, loại SOCIAL) thì MỞ RỘNG `ConsentType`,
không dựng lại bảng thứ hai.

#### ĐÃ LÀM (17/09): tách `marketing_consent` khỏi khối bị hoãn

`marketing_consent` nay nằm thẳng trong `customer` của
`GET/PATCH /api/v1/me`, không còn chờ phần mã hóa số đo cơ thể (P3-14).

Hai quyết định trong bản sửa:

```text
con trỏ, không bool     trường VẮNG MẶT trong PATCH là KHÔNG ĐỔI. Dùng
                        bool thì một lần đổi số điện thoại âm thầm RÚT
                        đồng ý — và bản ghi rút ấy có dấu thời gian, nguồn
                        "settings", trông y như khách tự bấm
ghi THÊM, không ghi đè  `customer_consent` phải trả lời được "LÚC gửi lá
                        thư đó khách có đồng ý không", không chỉ "bây giờ
                        có đồng ý không"
```

Không có cờ `push` trong response: `customer` chỉ quản lý hai loại
`MARKETING_EMAIL` và `MARKETING_SMS`, nên một cờ `push` luôn bằng false là
lời hứa không ai giữ.

---

### P3-55 — tín hiệu SEARCH có bên phát; CLICK thì KHÔNG nên có

`SignalSearch` ("tìm kiếm CÓ kết quả") được khai trong domain từ đầu và
không có bên phát nào — chỉ nửa "không ra kết quả" được ghi.

Thiếu vế này thì vế kia đọc sai. "Áo khoác dạ" 240 lượt tìm không ra kết
quả trông như một cơ hội lớn, cho tới khi biết "áo sơ mi" được tìm 24.000
lượt. Một con số không có mẫu số để so.

```text
search.no_result   nhu cầu nền tảng KHÔNG đáp ứng được
search.performed   nhu cầu nền tảng ĐANG đáp ứng, và mạnh cỡ nào
```

Hai quyết định trong bản dựng, mỗi cái một bài test:

**`Quantity` là 1, KHÔNG phải số kết quả.** Tín hiệu đếm NHU CẦU, và một
lượt tìm là một lần khách hỏi. Số kết quả đo độ phủ danh mục; nhân nó vào
số lượng sẽ khiến từ khóa nào danh mục đã phục vụ tốt nhất trông như nhu
cầu lớn nhất — đúng ngược thứ tín hiệu này tồn tại để tìm.

**Chỉ trang ĐẦU.** Khách lật sang trang hai không phải một nhu cầu mới, và
đếm mỗi trang một lượt lại thổi phồng đúng những từ khóa ra nhiều kết quả
nhất.

#### CLICK: không xây, và lý do đáng ghi

`SignalClick` cũng chưa có bên phát. Nhưng ở cửa hàng hiện tại, MỌI cú bấm
vào một sản phẩm đều dẫn tới trang chi tiết — tức thành một `product_view`
rồi thành tín hiệu VIEW. Thêm CLICK bây giờ là đếm HAI LẦN cùng một hành
động, và hai tín hiệu luôn bằng nhau thì không tín hiệu nào nói thêm gì.

CLICK chỉ có nghĩa riêng khi có bề mặt bấm mà KHÔNG dẫn tới trang sản phẩm
— banner, nội dung của creator, gợi ý trong kết quả tìm. Cả ba thuộc Phase
2 trở đi.

Nên đây KHÔNG phải một trường bị bỏ quên mà là một trường chưa tới lúc,
cùng dạng với `buy_box_offer`: câu hỏi đầu tiên luôn là "giá trị đúng của
nó là gì", không phải "sao nó còn trống".

Còn lại 1/10 loại tín hiệu chưa có bên phát, và nó có lý do.

---

### P3-56 — `apicheck`: hợp đồng API nay có người gác

PH-11 "OpenAPI là nguồn sự thật DUY NHẤT" đánh dấu 🟢 vì CI có
`types:check`. Nhưng `types:check` chỉ so ĐẶC TẢ với TypeScript sinh ra từ
chính nó — nó không biết gì về route đăng ký trong Go.

Rà soát ngày 17/09 tìm ra **sáu tuyến sống ngoài hợp đồng**, và chúng
không phải tuyến lặt vặt:

```text
GET  /api/v1/orders/{order_id}/returns        đặc tả chỉ khai POST
GET  /api/v1/seller/returns
POST /api/v1/seller/returns/{return_id}/approve
POST /api/v1/seller/returns/{return_id}/reject
POST /api/v1/seller/returns/{return_id}/receive
GET  /api/v1/seller/settlements               đặc tả chỉ khai /{id}
```

Cả luồng trả hàng phía nhà bán — duyệt, từ chối, nhận hàng — chạy được, có
test, và `openapi-typescript` không sinh kiểu cho nó. Giao diện nhà bán
không gọi được theo cách có kiểu, nên màn hình trả hàng chưa tồn tại một
phần vì lý do đó.

**Một dấu xanh cho một phép kiểm không kiểm thứ nó nói tệ hơn không có dấu
nào:** nó khiến người đọc thôi nhìn. Cùng hình dạng với `conversion_rate`
bằng 0 và `size_recommendation` không bao giờ hiện.

#### Công cụ, và hai hướng lệch KHÔNG đối xứng

```text
tuyến có, đặc tả không   LỖI, không ngoại lệ
đặc tả có, tuyến không   phải KHAI vào `notImplemented` kèm lý do
```

Hướng thứ hai biến câu "24 thao tác chưa cài, 20 thuộc Phase 2/3" — đúng
vào ngày viết và không có gì giữ cho nó đúng — thành một danh sách máy
giữ. Thêm thao tác vào đặc tả mà quên cài thì CI đỏ cho tới khi có người
viết ra LÝ DO; cài xong mà quên xóa dòng thì CI cũng đỏ.

Bốn endpoint vận hành (`/health/*`, `/metrics`, `/version`) nằm trong sổ
miễn trừ riêng: chúng phục vụ Kubernetes và Prometheus, không phục vụ
client nào, và hợp đồng của chúng do chính hạ tầng ấy định nghĩa.

#### Ba quyết định trong bản dựng

**Đọc bằng AST, không bằng grep.** Chuỗi `"POST /api/v1/events"` thật sự
xuất hiện trong MÔ TẢ của một tham số vận hành; grep đếm nó là tuyến rồi
báo vi phạm giả, và cảnh báo giả là thứ làm người ta tắt hẳn phép kiểm.

**Tự phân tích YAML, không thêm phụ thuộc.** Dự án có đúng bốn phụ thuộc
trực tiếp. Cái giá phải trả là bộ đọc KHÔNG được dễ dãi: gặp cách khai nó
không hiểu thì BÁO LỖI chứ không bỏ qua — có một bài test giữ đúng điều đó.

**Tám bài test cho chính công cụ.** Bảy bài dựng dự án GIẢ có đúng một
lỗi; bài thứ tám chạy công cụ lên chính repo. Thiếu bài cuối thì công cụ
có thể đúng mà không ai chạy nó lên thứ đáng chạy.

---

### P3-57 — màn hình trả hàng cho nhà bán, và lỗi thứ BA của hợp đồng API

Backend có đủ bốn bước trả hàng từ lâu và không ai bấm được: sáu tuyến của
luồng này sống ngoài đặc tả OpenAPI cho tới P3-56, nên
`openapi-typescript` không sinh kiểu và trang nhà bán không gọi được theo
cách có kiểu.

Ba chỗ giao diện phải nói đúng, mỗi chỗ một bài test:

```text
"Đã hoàn tiền"       KHÔNG phải "Hoàn tất". REFUNDED nói về TIỀN; món hàng
                     vẫn ở `Returned` và chưa bán lại được cho tới khi
                     kiểm định
từ chối cần lý do    ô nhập hiện TRƯỚC khi bấm được
kiểm định từng dòng  mặc định CHƯA CHỌN, không phải "đạt"
```

Giao diện chỉ hiện nút của bước HIỆN TẠI. Hiện cả bốn rồi để backend từ
chối là bắt nhà bán học quy trình bằng cách bấm sai.

#### Lỗi thứ ba, và apicheck KHÔNG bắt được nó

`apicheck` so ĐƯỜNG DẪN với METHOD. Schema `ReturnRequest` thì tồn tại —
nên apicheck xanh — nhưng nó mô tả một payload KHÁC với mã đang chạy:

```text
đặc tả `lines`                  mã trả `items`
đặc tả `lines[].refund_amount`  mã trả `refund`
đặc tả 4 trạng thái KHÔNG có trong domain
        (IN_TRANSIT · INSPECTING · INSPECTED · COMPLETED)
đặc tả THIẾU `CANCELLED` — trạng thái CÓ THẬT
```

Lệch cuối nguy hiểm nhất: client phân nhánh theo `status` không có nhánh
nào cho yêu cầu khách đã tự hủy.

Nên hợp đồng API có BA tầng lệch, và mỗi tầng cần một phép kiểm khác:

```text
1. tuyến ⇄ đặc tả      apicheck          ✓ có
2. đặc tả ⇄ TypeScript types:check       ✓ có
3. HÌNH DẠNG payload   chưa có phép kiểm nào
```

Tầng 3 lộ ra bằng cách duy nhất còn lại: viết một client có kiểu và để
trình biên dịch nói. TypeScript báo mười lỗi ngay lần `typecheck` đầu.

Cách kiểm rẻ nhất cho tầng này là **dùng thật**: mỗi endpoint có một bên
gọi có kiểu thì lệch hình dạng thành lỗi biên dịch. Sáu tuyến kia im lặng
được nhiều tuần chính vì không ai gọi chúng.

---

### P3-58 — cửa hàng trắng trang trên MỌI trình duyệt, và năm dấu xanh

**Ngày phát hiện:** 17/09/2026, trong lúc đi đo tiêu chí LCP của mvp.md
mục 7. Để đo được LCP thì phải có cửa hàng chạy được — và nó không chạy.

```text
Access to fetch at 'http://localhost:8080/api/v1/products?limit=24'
blocked by CORS policy: Request header field x-visit-id is not allowed
by Access-Control-Allow-Headers in preflight response.
```

Cửa hàng hiện đúng một dòng: "Không tải được danh sách sản phẩm".

#### Nguyên nhân: một dòng thiếu, ở chỗ đã có sẵn lời cảnh báo

`X-Visit-Id` được thêm vào `api-client` theo ADR-0020 và gửi kèm **mọi**
request. Nó không được thêm vào `Access-Control-Allow-Headers`. Trình duyệt
từ chối ở bước preflight, nên **request thật không bao giờ rời máy khách**.

Lời cảnh báo cho đúng tình huống này đã nằm sẵn ngay trên dòng code ấy từ
trước:

> Danh sách này phải khớp MỌI header giao diện gửi lên. Thiếu một cái thì
> trình duyệt chặn request, và lỗi chỉ hiện ở console trình duyệt — log máy
> chủ hoàn toàn sạch, nên rất dễ đi tìm nhầm chỗ.

Một bình luận không chặn được ai. Nó chỉ chặn được người đọc nó.

#### Vì sao KHÔNG phép kiểm nào bắt được

| Phép kiểm | Vì sao xanh |
|---|---|
| `go test` | `httptest` gọi handler trực tiếp — không có preflight |
| Playwright e2e | chạy CÙNG origin qua proxy Next.js — CORS không áp dụng |
| `apicheck` | so ĐƯỜNG DẪN và METHOD, không so header |
| `types:check` | đặc tả không khai header này nên không có gì để lệch |
| log máy chủ | **sạch trơn** — request bị chặn trước khi tới |

Năm dấu xanh cùng lúc cho một cửa hàng không dùng được. Đây là dạng nguy
hiểm nhất của mục 8: không phải "trường không ai điền" mà **"phép kiểm
không ai hướng vào chỗ đó"**.

#### Hai lệch nữa lộ ra khi dựng hàng rào

Viết phép kiểm xong, chạy lên repo thật, nó tìm thêm hai chỗ:

| Header | Lệch | Xử lý |
|---|---|---|
| `X-Session-ID` | đặc tả khai ở 3 thao tác giỏ/thanh toán. **Không đường nào đọc.** Giỏ khách vãng lai đi bằng cookie `shopper_session` (HttpOnly) — mà trình duyệt còn không đặt được cookie HttpOnly bằng header | bỏ khỏi đặc tả; thay bằng `VisitId` và ghi rõ cơ chế thật |
| `X-Signature` | đặc tả khai (webhook), CORS không cho — và **đúng là không nên cho** | khai vào sổ `headersNotViaBrowser` kèm lý do: cho header server-to-server vào CORS là nói với mọi trang web rằng nó gửi được từ trình duyệt |

#### Hàng rào

`cmd/apicheck` nay kiểm **tầng thứ ba** của hợp đồng — header — bằng cách
đối chiếu mọi khai báo `in: header` trong `api/` với `AllowedHeaders` đọc
bằng AST từ `cors.go`. Hai hướng, hai sổ lý do, và cả hai sổ bị bắt khi có
dòng chết. So không phân biệt hoa thường, vì `X-Request-ID` và
`X-Request-Id` là MỘT header và một cảnh báo giả sẽ làm người ta tắt hẳn
phép kiểm.

`cors_test.go` cũng đổi: nó từng liệt kê tay bốn header và xanh suốt trong
lúc cửa hàng hỏng. Nay nó đọc `AllowedHeaders`, tức kiểm rằng mọi thứ đã
khai đều tới được trình duyệt; còn việc danh sách ấy có ĐỦ hay không là
việc của `apicheck`.

**Kiểm chứng bằng cách phá:** bỏ lại `X-Visit-Id` khỏi `AllowedHeaders` →
`apicheck` đỏ kèm tên header và đường dẫn đặc tả, `cors_test` đỏ kèm câu
"cả cửa hàng trắng trang". Khôi phục → cả hai xanh.

#### Điều đáng nhớ

Cả ba lệch — và cả lỗi `ReturnRequest` của P3-57 — chung một hình dạng:
**hai bên cùng làm đúng phần của mình, không ai so hai phần với nhau.** Với
đường dẫn thì `apicheck` so; với header thì tới hôm nay mới có người so.
Phần chưa ai so còn lại là **hình dạng payload**, và cách rẻ nhất cho nó
vẫn là cách P3-57 nói: mỗi endpoint phải có một bên gọi CÓ KIỂU.

---

### P3-59 — bút toán lệch: CHẶN ở database, không phải ĐẾM sau khi ghi

**Bối cảnh.** mvp.md mục 7 ghi tiêu chí "Bút toán không cân bằng = 0". Đo
tay ngày 17/09/2026 ra **0/6.229** — đúng, mà không có gì giữ cho nó đúng.
Bộ đếm `gouse_business_failures_total{reason="unbalanced"}` đếm những lượt
ghi bị TỪ CHỐI, tức đường ghi đang làm đúng việc; nó không nói gì về dữ
liệu ĐÃ LƯU. Và không có cảnh báo nào trên nhãn ấy.

#### Vì sao KHÔNG chọn "thêm một chỉ số và một cảnh báo"

Đó là cách dễ thấy nhất, và nó sai theo hai hướng:

```text
phát hiện SAU khi ghi   sổ cái BẤT BIẾN (ADR-0008) — bút toán lệch không
                        xóa được, chỉ đảo được. Mọi báo cáo tài chính giữa
                        lúc ghi và lúc đảo đều sai, và không ai biết mình
                        đang đọc số sai.
cửa sổ quét hữu hạn     quét toàn bảng mỗi 10 phút là lãng phí; quét cửa
                        sổ thì bút toán lệch trôi ra ngoài cửa sổ sẽ làm
                        chỉ số tụt về 0 trong khi dữ liệu hỏng còn nguyên.
                        Một cảnh báo TỰ TẮT tệ hơn không có cảnh báo.
```

Tồn kho đã trả lời câu này từ migration 000004: `CHECK (… >= 0)` ở tầng
database, gọi thẳng trong chú thích là "LỚP BẢO VỆ CUỐI CÙNG". Nhờ nó mà
tiêu chí "tồn kho âm = 0" **không cần ai canh** — nó không xảy ra được.

#### Vì sao phải là CONSTRAINT TRIGGER HOÃN

| Công cụ | Vì sao không dùng được |
|---|---|
| `CHECK` | điều kiện trải trên NHIỀU DÒNG của `ledger_line`; CHECK chỉ nhìn được một dòng |
| trigger thường | bút toán được ghi TRƯỚC các dòng của nó trong cùng giao dịch, nên `AFTER INSERT` thường chạy lúc bảng dòng còn rỗng và từ chối **mọi** bút toán |
| `DEFERRABLE INITIALLY DEFERRED` | chạy ở thời điểm COMMIT — bút toán và mọi dòng đều đã có mặt |

#### Ba bất biến, ba thông điệp

Gộp thành một câu "bút toán không hợp lệ" là buộc người trực sự cố tài
chính phải tự đoán lúc 3 giờ sáng. Nên trigger tách ba:

```text
bút toán RỖNG       Σ của tập rỗng bằng 0 ở CẢ HAI vế, nên phép so cân
                    bằng sẽ CHO QUA. Nó không sai số học — nó chỉ không
                    nói gì, và nó chiếm mất một khóa idempotency, nên lần
                    ghi lại ĐÚNG sẽ bị từ chối là trùng.
lệch nợ-có          nêu rõ mã bút toán, đơn vị tiền, và cả hai vế
lẫn đơn vị tiền     bắt được MIỄN PHÍ nhờ gom theo `currency`: cộng tất
                    thì 100 JPY nợ đối 100 VND có sẽ "cân bằng"
```

Ranh giới cố ý giữ rộng: một bút toán **được phép** chạm hai đơn vị tiền
miễn là mỗi đơn vị tự cân. Có bài test riêng cho ranh giới ấy, để lần sau
không ai siết nhầm thành "một bút toán một đơn vị tiền" — đó là một quyết
định khác hẳn và phải quyết có chủ ý.

#### Test đi VÒNG QUA mã Go, có chủ ý

Miền đã từ chối bút toán lệch và đã có test cho việc đó. Sáu bài mới ghi
bằng **SQL thô** vì chúng kiểm thứ khác: chuyện gì xảy ra khi có người
không đi qua miền. Không phải giả thiết xa vời — dự án đã có bốn lệnh
`cmd/doisoat*` nối thẳng vào database và sẽ có thêm.

**Kiểm chứng bằng cách phá:** gỡ migration 000056 khỏi database test → ba
bài từ chối đỏ ("database CHO QUA một bút toán lệch nợ-có"), ba bài chấp
nhận vẫn xanh. Áp lại → 6/6 xanh. 63/63 gói xanh, gồm cả e2e — đường ghi
thật vẫn commit bình thường qua trigger hoãn.

#### Phần trigger KHÔNG che

`AFTER INSERT` chỉ chạy cho bút toán ghi TỪ NAY. 6.229 bút toán có trước
không đi qua nó; con số 0/6.229 là phép đếm tay ngày 17/09. Thứ giữ cho nó
đúng về sau là trigger **cộng với** tính bất biến của bảng — dữ liệu cũ đã
đúng thì không có đường nào làm nó sai đi.

#### Một lỗi nhỏ đáng ghi lại

Hai dòng PH thêm ở mục 2.3/2.4 ban đầu đánh số PH-15 và PH-16 — **đã có
người dùng**, ở mục 2.12, từ tháng 8. Sửa thành PH-41 và PH-42.

Mã PH và P3 được đánh bằng tay trên một tài liệu gần 6.000 dòng, nên đây là
đúng dạng lỗi mà mục 8 nói tới, chỉ ở thang nhỏ hơn: một danh sách không ai
giữ. Chưa đáng dựng công cụ; ghi lại để lần sau `grep` trước khi đặt số.

---

### P3-60 — màn hình TIỀN cho nhà bán, và bốn chỗ đặc tả nói sai về nó

Backend tính số dư và đối soát đúng từ lâu; nhà bán không nhìn thấy gì. Đặc
tả nói thẳng vì sao điều đó đắt: *"đối soát không minh bạch là nguyên nhân
tranh chấp lớn nhất giữa nền tảng và nhà bán"*.

`/tien` gộp hai câu hỏi vào một trang, vì tách ra là bắt nhà bán tự ghép
hai con số — đúng việc màn hình này tồn tại để làm thay họ:

```text
"Tôi có bao nhiêu?"       → số dư theo trạng thái
"Bao giờ tôi nhận được?"  → các đợt đối soát, mới nhất trước
```

#### Bốn chỗ đặc tả KHÔNG khớp mã — tầng thứ ba, lại lần nữa

Định viết màn hình theo đặc tả. Đặc tả mô tả một hệ thống khác:

| Chỗ | Đặc tả nói | Mã trả |
|---|---|---|
| `Settlement` | `period: {from,to}` và `summary` TÁM dòng (hoa hồng, phí thanh toán, phí vận hành, hoa hồng creator, hoàn hàng, điều chỉnh) | `period_start`/`period_end` phẳng và BA con số: `gross_amount`, `deficit_amount`, `net_amount` |
| `getMySettlement` | trả thẳng đối tượng | bọc trong `{"settlement": …}` |
| `listMySettlements` | `items: {type: object}` | mảng `Settlement` — đặc tả cũ sinh ra `Record<string, unknown>[]`, tức giao diện phải ép kiểu tay |
| `SellerBalance.next_settlement_date` | ngày chi trả kế tiếp | **không đường nào điền** |

Một giao diện viết theo schema cũ sẽ hiện TRỐNG toàn bộ mà không có lỗi nào
ở đâu — `types:check` xanh (đặc tả khớp TypeScript sinh từ chính nó),
`apicheck` xanh (đường dẫn và method đúng). Đây là đúng tầng thứ ba mà
P3-57 nói chưa có phép kiểm, lần này ở đường TIỀN.

Xử theo tiền lệ `ReturnRequest`: **đặc tả nói thứ mã TRẢ.**

`next_settlement_date` thì BỎ hẳn, không phải nối dây. Job `taoDoiSoat`
chạy mỗi giờ và gom mọi khoản đã rút được, nên câu trả lời đúng luôn là
"trong vòng một giờ nữa" — không đáng một trường. Cùng cách xử `buy_box_offer`
ở mục 8: câu hỏi đầu tiên không phải "ai điền" mà **"giá trị đúng của nó là
gì"**.

#### Chỗ thứ năm: enum `LedgerLine.account_type` thiếu BỐN giá trị

Đặc tả liệt kê chín tài khoản. Mã có mười ba — bốn cái thêm ở migration
000035, 000045, 000048 (`SELLER_AVAILABLE`, `ACCOUNTS_RECEIVABLE`,
`CARRIER_PAYABLE`, `SHIPPING_EXPENSE`), và `ACCOUNTS_RECEIVABLE` ĐÃ có mặt
trong sổ cái thật.

Enum thiếu giá trị tệ hơn chuỗi tự do: client sinh kiểu từ đặc tả sẽ thu
hẹp kiểu sai rồi vỡ khi gặp response thật.

Dạng lỗi này máy kiểm được — so enum trong đặc tả với khối hằng số Go, đúng
kỹ thuật `apicheck` đang dùng cho header. Chưa làm trong lượt này; ghi lại
để không quên rằng `account_type` là cái ĐÃ lệch, không phải cái có thể
lệch.

#### Bốn lớp CSS được dùng mà chưa bao giờ được định nghĩa

Màn hình trả hàng (P3-57) dùng `.panel`, `.muted`, `.lines`, `.line` —
chép tên từ cửa hàng, nơi chúng có thật. Trong ứng dụng nhà bán thì không.

Hệ quả im lặng: trang vẫn hiện, nhưng mọi dòng ghi chú `.muted` đậm ngang
nội dung chính và `.panel` không có viền. **Thứ tự ưu tiên mà mã nguồn mô
tả không tồn tại trên màn hình.**

Một tên lớp không tồn tại không gây lỗi ở đâu cả — không TypeScript, không
build, không console. Chỉ MẮT bắt được, cùng họ với P3-58 nơi phép kiểm
đúng nằm ở chỗ không ai chạy.

#### Kiểm chứng

Chạy thật, đăng nhập trình duyệt bằng `nhaban2@example.com`:

```text
Chờ đến hạn   455.840 ₫    khớp đúng sổ cái: 353.503.920 CREDIT
                           − 353.048.080 DEBIT trên SELLER_PAYABLE
Rút được            0 ₫    đúng — 0 đơn COMPLETED trong dữ liệu
Các đợt đối soát   trống   đúng — chưa khoản nào hết hạn đổi trả
```

Kiểm cả CSS bằng `getComputedStyle`, vì đó là thứ vừa hỏng: `.muted` ra
`rgb(95,95,104)` so với `rgb(26,26,26)` của nội dung chính, `.balance__card`
có viền 1px.

Bốn bài test đơn vị khoá các quyết định chữ nghĩa. Phá thử: đổi nhãn
`DRAFT` thành "Nháp" → 1 đỏ; khôi phục → 52 xanh.

#### Phần KHÔNG kiểm được trong lượt này

**Bảng đối soát chưa bao giờ hiện một dòng nào.** Dữ liệu phát triển có 0
đợt, và tạo ra một đợt cần một khoản hết thời hạn đổi trả — `returns.window_hours`
có `Min: 24`, nên không rút ngắn xuống dưới một ngày được.

Không bịa dữ liệu vào database để chụp một màn hình đẹp. Phần đã kiểm là
số dư và trạng thái trống; phần chưa kiểm là các dòng, và nó được ghi ở đây
chứ không im lặng.

#### Còn thiếu: tách đối soát theo LOẠI khoản

Ba con số trả lời "tôi được chuyển bao nhiêu, và vì sao không phải nhiều
hơn". Tám dòng của đặc tả cũ trả lời câu rộng hơn — *cấu thành* của số
tiền — và chúng chưa tính được: đợt đối soát gom theo khoản đã rút được,
không gom theo loại bút toán.

**Làm ở P3-69 (23/09/2026), và kết luận khác dự đoán ở đây:** trong một đợt
KHÔNG có loại nào để tách — mọi dòng đều là một khoản rút được. Thứ tách
được là TỪNG KHOẢN, và nó đã có sẵn trong `settlement_line`.

---

### P3-61 — enum lệch: hợp đồng nói `SELLER_OWNER` không tồn tại, nên kiểu bị TẮT ở chỗ kiểm quyền

P3-60 tìm ra `LedgerLine.account_type` thiếu bốn giá trị. Đi rà tiếp thì
chỗ thứ hai tệ hơn nhiều.

#### `/api/v1/admin/me` — enum `roles` thiếu bốn vai trò PHỔ BIẾN NHẤT

Đặc tả liệt kê sáu vai trò vận hành. `domain.Role` có chín:

```text
đặc tả THIẾU   CUSTOMER · SELLER_OWNER · SELLER_STAFF · CREATOR
đặc tả THỪA    OPS_CONTENT  (chỉ có trong đặc tả và hai trang tài liệu;
                             thuộc module `content` của Phase 2)
```

Bốn cái thiếu là bốn vai trò mà gần như mọi người dùng thật đang mang. Một
lần đăng nhập nhà bán trả về `roles: ["CUSTOMER", "SELLER_OWNER"]` — **cả
hai đều không có trong hợp đồng.**

#### Cái giá: một phép ép kiểu ở đúng chỗ không nên có

`openapi-typescript` sinh union sáu giá trị, nên
`me.roles.includes("SELLER_OWNER")` là lỗi biên dịch. Cách đi qua đã nằm
sẵn trong mã từ lâu, ở CẢ HAI ứng dụng:

```ts
return roles.some((r) => me.roles.includes(r as never));
```

`as never` là dấu vân tay của lệch hợp đồng: kiểu nói giá trị ấy "không thể
có", nên người viết tắt kiểu đi. Và chỗ bị tắt là **một phép kiểm phân
quyền** — nơi cần kiểu nhất.

Kèm theo đó, `hasRole(...roles: string[])` và `NavItem.roles: string[]`:
gõ sai một vai trò là lỗi IM LẶNG. Mục menu không hiện với ai cả, và không
gì nói cho người sửa biết.

#### Sửa

Đặc tả liệt kê đủ chín vai trò, bỏ `OPS_CONTENT`. `@fc/api-client` xuất
`AdminRole = AdminMe["roles"][number]` — SUY RA từ hợp đồng chứ không chép
lại, vì một bản sao thứ hai của danh sách chín chuỗi sẽ lệch. Hai ứng dụng
bỏ `as never` và nhận `AdminRole[]`.

**Kiểm chứng bằng cách phá:** gõ `OPS_MERCHANDISNG` (thiếu chữ I) vào NAV
của admin → `error TS2820 … Did you mean "OPS_MERCHANDISING"?`. Trước đó,
cùng lỗi ấy chỉ làm mục "Nhà bán" biến mất.

Chạy thật cả hai ứng dụng để chắc runtime không đổi:

```text
nhà bán   nhaban2@example.com     4 mục menu · số dư 455.840 ₫ · 0 lỗi console
admin     admin@gouse.test        4 mục — thấy tất cả
admin     vanhanh@gouse.test      1 mục — chỉ "Nhà bán", đúng: "Đơn hàng"
                                  cần OPS_SUPPORT, hai mục còn lại chỉ ADMIN
```

#### Vì sao chưa dựng hàng rào cho tầng này

Phép so enum đặc tả ⇄ hằng số Go rất đáng có — `apicheck` đã có sẵn bộ đọc
AST. Cái khó không nằm ở đọc mà ở **GHÉP CẶP**: ghép theo tên không chạy
được. Một lần rà tự động thử làm thế cho kết quả:

```text
`OrderStatus` ↔ Go `Status`   khớp 100%, "thiếu" 28 giá trị
                              — vì hàng chục module đều có kiểu tên `Status`
                              và chúng gộp thành một tập khổng lồ
`ReturnReasonCode` ↔ `LyDo`   "thiếu" PREVIOUS_PURCHASE, RETURN_HISTORY
                              — hai kiểu `LyDo` khác nhau: một của `returns`,
                              một của `recommendation`
```

Hai cảnh báo GIẢ trên ba kết quả. Cảnh báo giả là thứ làm người ta tắt hẳn
phép kiểm — bài học đã ghi ở `apicheck`.

Nên hàng rào đúng cần một sổ ghi cặp TƯỜNG MINH (`schemas.yaml#/OrderStatus`
↔ `order/domain.Status`), cùng kiểu sổ như `notImplemented` và `headersOutsideSpec`.
Chưa làm; ghi lại ở đây kèm hai bằng chứng rằng hai enum ĐÃ lệch thật, để
lần sau không phải đi tìm lại lý do.

---

### P3-62 — màn hình HIỆU SUẤT, và một chỉ số biến mất không một lời

Đặc tả nói vì sao endpoint này tồn tại: *"Seller cần hiểu vì sao mình
không thắng buy box và cần làm gì để cải thiện. Mô hình chấm điểm hộp đen
tạo tranh chấp không giải quyết được và cảm giác bất công."*

Backend đã làm đúng tinh thần ấy từ trước — có `sample_size`, có
`shipping_sla_hours`, có `not_measured` kèm lý do — và **không ai nhìn
thấy**, vì chưa có màn hình.

#### Lỗ hổng tìm ra khi đọc dữ liệu thật

Gọi API cho gian hàng có 1.564 đơn: `metrics` trả về ĐÚNG MỘT chỉ số.
`on_time_shipping_rate` không có, và cũng không nằm trong `not_measured`.

Lý do thì hợp lý — nó chỉ được chấm khi có ≥ 10 đơn ĐÃ BÀN GIAO, mà gian
hàng này chưa bàn giao cái nào. Nhưng nhà bán không có cách nào biết điều
đó. Một chỉ số vắng mặt vì hai chuyện khác hẳn nhau:

```text
thiếu NGUỒN DỮ LIỆU   vĩnh viễn cho tới khi có người xây
chưa đủ MẪU           đo được, chỉ là kỳ này ít đơn quá. TỰ HẾT.
```

Bản trước chỉ nói ra loại thứ nhất. Loại thứ hai biến mất im lặng — tức
đúng thứ hộp đen mà endpoint sinh ra để tránh, chỉ khác là ở phía người
viết API.

`UnmeasuredMetrics` nay nhận số liệu và ngưỡng, rồi thêm các chỉ số thiếu mẫu
kèm **con số cụ thể**: "cần ít nhất 10 đơn ĐÃ BÀN GIAO trong kỳ, hiện có
0". Biết còn thiếu bao nhiêu thì mới làm gì được.

#### Bất biến mới, và bài test giữ nó

Hai danh sách dùng hai điều kiện phải là **phủ định của nhau**. Lệch nhau
thì hoặc mâu thuẫn (một chỉ số nằm ở cả hai), hoặc tệ hơn: nó biến mất
khỏi CẢ HAI.

`TestNoMetricIsBothMeasuredAndUnmeasured` quét năm tổ hợp số liệu quanh ngưỡng.
Phá thử: đổi điều kiện của `on_time_shipping_rate` từ `DeliveredOrders` sang
`TotalOrders` → đỏ ngay tại `{TotalOrders:10, DeliveredOrders:9}` với câu *"biến mất khỏi
CẢ HAI danh sách"*. Đó đúng là tổ hợp mà mắt người bỏ qua.

#### Ba quyết định của màn hình

**Ngưỡng nằm NGAY CẠNH giá trị**, không ở trang chính sách. Đây là toàn bộ
khác biệt giữa "bạn bị chấm 3 sao" và "bạn ở 4%, ngưỡng là ≤ 3%".

**Hướng của ngưỡng phải hiện ra.** "Ngưỡng 3%" một mình không nói được gì —
3% là sàn hay trần? Tỷ lệ hủy càng thấp càng tốt, giao đúng hạn thì ngược
lại. Hiện sai hướng là nói với nhà bán rằng họ đang đạt trong khi họ đang
vi phạm. Nên bảng nhãn khai cả `huong`, và chỉ số LẠ hiện "ngưỡng X" chứ
KHÔNG đoán một dấu.

**Đơn vị khai trong bảng, không suy từ tên.** API trả `0.03` cho một thứ
nghĩa là 3%; hiện thẳng `0.03` là sai ở mức người đọc không nhận ra. Suy
đơn vị từ hậu tố `_rate` chạy được hôm nay và hỏng im lặng vào ngày có chỉ
số đầu tiên không phải tỷ lệ — bảng khai rõ thì chỉ số lạ rơi vào nhánh mặc
định và LỘ RA.

#### Kiểm chứng

Chạy thật, `nhaban2@example.com`, hai trạng thái:

```text
30 ngày   1.564 đơn · Tỷ lệ hủy đơn 0% · ngưỡng ≤ 3% · Đạt
          "Chưa chấm được" liệt kê 5 mục, trong đó Giao đúng hạn ghi rõ
          cần 10 đơn đã bàn giao, hiện có 0
 7 ngày   0 đơn · KHÔNG chấm chỉ số nào — đúng, vì chấm một gian hàng mới
          mở là bất công. Cả hai chỉ số đo được đều xuống "chưa chấm
          được" kèm con số, thay vì biến mất.
```

5 test đơn vị khoá quyết định chữ nghĩa; 57 xanh. 63/63 gói Go xanh.

---

### P3-63 — màn hình SẢN PHẨM: ba lỗi 500 trên đường đi, và một endpoint thiếu

Khu nhà bán còn thiếu luồng đăng sản phẩm. Bốn endpoint GHI đã có từ lâu
(`createMyProduct` · `addMyProductVariant` · `submitMyProduct` ·
`listMyProducts`) — nhưng luồng **không hoàn thành được**, và lý do không
phải ở chúng.

#### Thiếu một endpoint ĐỌC, không phải endpoint ghi

`createMyProduct` đòi `brand_id` và TỪ CHỐI mọi thương hiệu gian hàng không
được phép bán. Hàng rào chống hàng giả ấy đúng và cần. Nhưng không có đường
nào để BIẾT mình được phép bán thương hiệu nào: `getBrand` chỉ tra từng cái
một, theo id.

Biểu mẫu vì thế không điền được — nhà bán phải tự đâu đó có một ULID.

`GET /api/v1/seller/brands` lọc bằng **chính** `CanSellerSellBrand` mà
đường ghi dùng, không phải một bản sao: hai bản sao của một quy tắc chống
hàng giả sẽ lệch, và khi ấy biểu mẫu mời chọn một thương hiệu rồi đường ghi
từ chối nó. Đo trên dữ liệu thật:

```text
nhaban2   1 thương hiệu   Basics Co (OPEN)
nhaban    2 thương hiệu   Lumière (RESTRICTED — gian hàng này là chủ)
                          + Basics Co (OPEN)
```

`catalog.ListBrands` đã tồn tại và chưa từng có bên gọi HTTP nào — cùng
dạng "hàm không ai gọi" ở mục 8, chỉ khác là lần này thiếu nó chặn cả một
luồng.

#### Ba lỗi 500 trên đường đi, tìm ra bằng cách GỌI THẬT

| Gửi lên | Trước | Sau |
|---|---|---|
| thiếu `category_id` | **500** "vui lòng thử lại" | 400 "Sản phẩm phải thuộc một danh mục" |
| thiếu `images` | **500** | 201 DRAFT |
| trùng `slug` | **500** | 409 "chọn slug khác" |

Cả ba nói với người dùng rằng máy chủ hỏng và nên thử lại. Thử lại y hệt sẽ
hỏng y hệt.

**Thiếu danh mục** — miền ĐÒI `category_id`, tầng HTTP coi nó là tùy chọn.
Lệch ấy rơi xuống nhánh mặc định của `translateWriteError`.

**Thiếu ảnh** — cột `images TEXT[] NOT NULL DEFAULT '{}'`, nhưng DEFAULT
chỉ áp dụng khi cột VẮNG khỏi câu INSERT; một slice nil gửi NULL và bị từ
chối. Tạo nháp rồi bổ sung ảnh sau là cách làm bình thường, và miền cho
phép: điều kiện "phải có ảnh" chỉ bật lúc GỬI DUYỆT.

**Trùng slug** — bị che sau lỗi ảnh ở trên, và cũng thiếu nhánh dịch.

#### Không phải một lỗi, mà CHÍN

Rà cả bảng `translateWriteError`: **9 trong 20 lỗi miền** không có nhánh, tức chín
cách một nhà bán nhập sai và được báo rằng máy chủ hỏng. Trong đó có
`ErrSlugTaken` và `ErrSKUCodeTaken` — hai lỗi người dùng gặp hằng ngày.

Hàng rào: `TestEveryDomainErrorHasANon500Path` ĐỌC AST của `product/domain`,
tìm mọi `Err…`, rồi đòi mỗi cái có nhánh trong thân hàm `translateWriteError`. Cắt
đúng thân hàm chứ không đọc cả file — tên một lỗi nằm trong bình luận không
có nghĩa là nó được dịch. Một danh sách chép tay ở đây sẽ lệch đúng theo
cách `translateWriteError` đã lệch.

Phá thử: bỏ nhánh `ErrSlugTaken` → đỏ kèm tên lỗi và việc cần làm.

#### Kiểu bắt được một mô hình SAI trong đầu tôi

Viết màn hình xong, `tsc` từ chối:

```text
'"PENDING_REVIEW" | "ACTIVE" | "ARCHIVED" | "INACTIVE"' và '"REJECTED"'
không có phần giao nhau
```

Không có trạng thái `REJECTED`. `Reject` đưa sản phẩm **về lại `DRAFT`** rồi
ghi `rejection_reason` — hợp lý, vì bị từ chối nghĩa là quay lại bàn làm
việc, không phải một ngõ cụt riêng.

Nhưng với nhà bán, "nháp mới viết" và "nháp vừa bị trả về" là hai tình
huống khác hẳn nhau, nên nhãn và màu tính từ CẢ HAI trường thay vì chỉ
`status`.

#### Một bài test xanh khi xóa dòng nó sinh ra để giữ

`slugFrom` bỏ dấu tiếng Việt bằng `normalize("NFD")`, cộng hai phép thay tay
cho "đ"/"Đ" — hai chữ này KHÔNG phải "d" kèm dấu nên NFD không tách được.

Bài test đầu chỉ có "Đầm dự tiệc" (Đ hoa). Xóa hẳn phép thay chữ "đ"
THƯỜNG vẫn XANH: phép thay chữ hoa chạy trước `toLowerCase` nên nó gánh
mất. Thêm "Áo len màu đỏ" rồi phá lại → `ao-len-mau-o`, đỏ.

**Một bài test còn xanh khi xóa dòng nó sinh ra để giữ là một bài test
không làm việc.** Đây là lý do bước "phá thử" phải nhắm đúng dòng, không
phải nhắm đâu đó gần đó.

#### Kiểm chứng

Tạo một sản phẩm THẬT qua trình duyệt, `nhaban2@example.com`:

```text
slug tự sinh      "Áo len cổ lọ 863335" → ao-len-co-lo-863335
thương hiệu       chỉ "Basics Co" — đúng, gian hàng này không sở hữu Lumière
danh mục          cây thụt lề: Nữ › Áo · Váy · Nam …
sau khi tạo       hiện trong danh sách ở trạng thái Nháp
gửi duyệt         từ chối kèm "Sản phẩm chưa có biến thể nào" — đúng việc
                  cần làm tiếp, không phải một lời từ chối trống
```

4 test đơn vị (61 xanh) · 4 test tích hợp HTTP mới · 63/63 gói Go xanh.
`TestMoiDuongCanQuyenDeuDuocKiem` bắt đúng tuyến mới và đòi khai vào danh
sách kiểm phân quyền — hàng rào cũ vẫn làm việc.

---

### P3-64 — biến thể qua giao diện, và một sản phẩm KHÔNG BAO GIỜ sửa được

P3-63 dựng màn hình tạo sản phẩm. Đi thử tới cuối thì nó dừng ở đây:

```text
Gửi duyệt → "Sản phẩm chưa có biến thể nào"
```

Endpoint `addMyProductVariant` đã có từ lâu; không có màn hình.

#### Biến thể được nạp sẵn rồi bị vứt ở tầng DTO

`queryMany` gọi `loadVariants` cho MỌI truy vấn danh sách sản phẩm — dữ
liệu đã ở trong tay. `toSellerProduct` không trả nó.

Hệ quả: nhà bán thêm biến thể xong không có cách nào thấy mình đã thêm gì,
nên hoặc thêm trùng hoặc bỏ dở. Cùng hình dạng với `shipping_groups`
(P3-50): **dữ liệu đã tính sẵn rồi vứt ở adapter**, không tốn thêm một
truy vấn nào để sửa.

#### Khóa thuộc tính là CHUẨN CHUNG, nên biểu mẫu cho Ô CỐ ĐỊNH

`variant.go` nói rõ: *"Nếu mỗi seller tự đặt tên khóa ('color', 'colour',
'mau_sac'), bộ lọc theo màu sẽ vô dụng."*

Biểu mẫu vì thế cho hai ô **Màu** và **Size** thay vì để nhà bán tự nhập
cặp khóa–giá trị. Ràng buộc được cưỡng chế bằng HÌNH DẠNG giao diện, không
bằng một dòng hướng dẫn ai cũng bỏ qua.

Mã SKU gợi ý từ slug + thuộc tính (`DAM-LUA-DO-M`), sửa được. Bắt nhà bán
tự nghĩ ra quy ước đặt mã là cách chắc chắn để có `SP1`, `test123` trong
kho thật.

`color_family` — thuộc tính máy chủ SUY RA từ tên màu để bộ lọc dùng —
được giấu khỏi mô tả biến thể: hiện thô `color_family: RED` cạnh "Đỏ"
trông như lỗi lặp, và nó không phải thứ nhà bán sửa được.

#### Lỗi của tôi mà chỉ TRÌNH DUYỆT bắt được

Sau một lần thêm biến thể thành công, nút "Thêm" **tắt vĩnh viễn**: tôi đặt
lại `busy` ở nhánh lỗi mà quên nhánh thành công. Component không bị tháo —
danh sách chỉ render lại — nên `busy` đứng mãi ở `true`.

Nhà bán thêm được ĐÚNG MỘT biến thể mỗi lần tải trang.

TypeScript không thấy gì sai: một biến trạng thái không bao giờ trở về là
chuyện đúng kiểu. `typecheck` xanh, `lint` xanh, test đơn vị xanh — chỉ có
lần bấm thứ hai trong trình duyệt thật mới lộ. Cùng họ với P3-58, và là lý
do bước kiểm chứng phải gồm một lượt CHẠY THẬT, không chỉ một lượt build.

#### Phát hiện lớn hơn: KHÔNG có đường sửa sản phẩm

Đi hết vòng thì lộ ra chỗ này:

```text
POST   /api/v1/seller/products              tạo
POST   /api/v1/seller/products/{id}/variants thêm biến thể
POST   /api/v1/seller/products/{id}/submit   gửi duyệt
       (không có PATCH, không có PUT)
```

Không có `UpdateProduct` trong service, không có tuyến PATCH/PUT, và không
có endpoint tải ảnh ở đâu cả.

Nên một sản phẩm tạo ra thiếu ảnh **không bao giờ gửi duyệt được và không
bao giờ sửa được** — một bản ghi chết vĩnh viễn. Gõ sai tên hay mô tả cũng
vậy.

Điều này làm hẹp lại một câu tôi viết ở P3-63: miền CHO PHÉP tạo nháp thiếu
ảnh, nhưng hệ thống không có đường bổ sung sau. Phép sửa 500 → 201 vẫn
đúng; kết luận "bổ sung ảnh sau là chuyện bình thường" thì không, vì ở đây
không có "sau".

Xử tạm: biểu mẫu ĐÒI ít nhất một địa chỉ ảnh, để giao diện không mời nhà
bán đi vào ngõ cụt. Khi có đường sửa, bỏ ràng buộc ấy.

**Việc còn lại:** ~~`PATCH /api/v1/seller/products/{id}` cho sản phẩm ở
`DRAFT`~~ — **xong ở P3-65** (19/09/2026). Ràng buộc "ảnh bắt buộc lúc tạo"
đã bỏ theo đúng lời hẹn ở trên.

#### Kiểm chứng — trọn vòng, trên trình duyệt thật

```text
tạo       "Áo blazer dáng suông" → slug ao-blazer-dang-suong-…, 2 ảnh
biến thể  Đen/M rồi Be/L — HAI lần liên tiếp, đúng ca lỗi `busy`
mã SKU    AO-BLAZER-DANG-SUONG-…-DEN-M  (gợi ý, bỏ dấu, viết hoa)
trùng     Đen/M lần hai → "Sản phẩm đã có biến thể với đúng tổ hợp thuộc
          tính này" (409 — một trong chín lỗi vừa nối ở P3-63)
gửi duyệt → Chờ duyệt
```

Vòng đời sản phẩm của nhà bán nay đi được từ đầu tới `PENDING_REVIEW` mà
không cần chạm vào API bằng tay.

7 test đơn vị (64 xanh) · 63/63 gói Go xanh.

---

### P3-65 — sửa sản phẩm nháp, và hai lỗ hổng tìm ra trên đường đi

P3-64 để lại một ngõ cụt: không có đường sửa sản phẩm, nên tạo thiếu ảnh là
tạo một bản ghi chết, và bị kiểm duyệt trả về kèm lý do thì không sửa theo
lý do ấy được.

#### Quyết định: chỉ sửa ở DRAFT

Tài liệu (`product-publishing.md`) mô tả lúc tạo và điều kiện gửi duyệt,
**không nói gì** về sửa sau khi tạo. Chọn bản an toàn nhất:

```text
DRAFT           chỉ nhà bán thấy — sửa vô hại.        → cho sửa
PENDING_REVIEW  người duyệt đang xem.                  → 409
ACTIVE          khách đang thấy.                       → 409
```

Sửa hàng ĐANG BÁN là một chính sách riêng — **đã quyết ngày 23/09/2026**,
xem P3-66. Bản DRAFT-only không khóa đường nào; nó chỉ chưa làm phần khó.

"Bị trả về" cũng là DRAFT (`Reject` đưa về đó), nên sửa theo lý do rồi gửi
lại là đường đi tự nhiên — có bài test riêng cho đúng đường ấy.

#### Thương hiệu KHÔNG sửa được

Thương hiệu được kiểm quyền bán ĐÚNG MỘT LẦN, lúc tạo. Cho đổi qua PATCH là
đường vòng qua hàng rào chống hàng giả: tạo dưới thương hiệu OPEN, rồi đổi
sang thương hiệu được bảo hộ mà gian hàng không có quyền bán.

`SuaNhapParams` không có trường `BrandID` — bất khả về cấu trúc, không phải
một câu `if`. Thân request thì CÓ `brand_id`, nhưng chỉ để từ chối KÈM LÝ
DO: bỏ hẳn nó thì `DisallowUnknownFields` vẫn chặn, bằng một câu chung
chung không nói gì.

#### Tất cả hoặc không gì

Kiểm MỌI trường rồi mới đổi. Kiểm tới đâu đổi tới đó thì một trường hỏng ở
giữa để lại sản phẩm sửa dở — nửa ý cũ, nửa ý mới. Phá thử: cho đổi tên
ngay lúc kiểm → `"tên đã bị đổi thành … dù cả lần sửa bị từ chối"`.

#### Ảnh THAY THẾ, không nối thêm

`Product.AddImage` có sẵn từ lâu — và **không ai gọi**. Nó chỉ nối thêm, và
**không chặn trạng thái**: nối nó thẳng vào HTTP là cho thêm ảnh vào hàng
ĐANG BÁN mà không qua duyệt. PATCH thay cả danh sách: gỡ được ảnh sai, đổi
được thứ tự (ảnh đầu là ảnh bìa), thêm được — bằng cùng một phép, và chỉ ở
DRAFT.

#### Lỗ hổng 1 — hàng rào của chính tôi có điểm mù

Hàng rào "mọi lỗi miền có đường ra khác 500" dựng ở P3-63 quét biến `Err…`
CÓ TÊN. Nó xanh. Trong lúc đó:

```text
POST /seller/products {"product_type": "XYZ"}   → 500 "vui lòng thử lại"
POST /seller/products {"gender_target": "ALIENS"} → 500
```

Lỗi của hai ca này tạo TẠI CHỖ: `return errors.New("…" + x)`. Không tên, nên
bài quét không thấy và `errors.Is` không nhận ra. Rà cả thư mục: **tám chỗ**,
ít nhất năm đi tới được HTTP. Xác nhận bằng cách chạy bài test mới trên mã
ĐÃ COMMIT: cả hai ca nhận 500.

Một hàng rào có điểm mù đúng hình dạng lỗi nó canh là hàng rào tạo cảm giác
an toàn giả. `TestDomainCreatesNoAdHocErrors` nay đọc AST và cấm `errors.New`
trong thân hàm của domain, cùng `fmt.Errorf` không có `%w`.

#### Lỗ hổng 2 — danh mục rác ghi được, cả lúc TẠO

Viết PATCH, tôi định kiểm danh mục mới "cùng cách lúc tạo". Lúc tạo **không
kiểm gì cả**: một mã `cat_…` đúng định dạng mà không tồn tại vẫn lưu được,
và sản phẩm ấy không bao giờ hiện dưới danh mục nào ở cửa hàng. Không có
khóa ngoại để chặn, vì danh mục thuộc module khác (R2).

Nay `CatalogPort.CategoryExists`, gọi ở CẢ HAI đường.

#### Một lần phá thử SAI, bắt được vì đọc kỹ

Lần phá đầu (bỏ kiểm danh mục) in `FAIL` — tôi suýt coi là test bắt được.
Đọc kỹ: đó là **lỗi biên dịch** (`declared and not used`), không phải test
đỏ. Phá lại bằng `_ = coDM` để mã vẫn biên dịch → giờ mới thấy đúng: tạo trả
**201**, sửa trả **200** với mã rác, cả hai bài đỏ đúng lý do.

"Đỏ" chưa đủ; phải là đỏ ĐÚNG CHỖ.

#### Dữ liệu nạp rồi vứt, lần thứ ba

Biểu mẫu sửa cần giá trị hiện tại để điền sẵn. DTO nhà bán không trả mô tả,
chất liệu, ảnh… — dù `Product` đã nạp sẵn cả. Lần thứ ba trong khu này sau
`shipping_groups` (P3-50) và `variants` (P3-64).

Không điền sẵn thì mọi lần sửa bắt đầu từ ô trống — và nhà bán chỉ muốn
thêm một ảnh sẽ gửi ô mô tả rỗng lên, xóa mất nó.

#### Giao diện gửi CHỈ phần đã đổi

Điền sẵn để không phải gõ lại. Chỉ gửi phần đổi vì đó là nghĩa của PATCH:
gửi lại mọi ô thì đúng hôm nay, và sai vào ngày có hai người cùng sửa —
người sau ghi đè thứ người trước vừa đổi mà mình không hề chạm vào.

#### Kiểm chứng — đúng kịch bản bản ghi chết, trên trình duyệt thật

```text
1. tạo "Túi tote canvas" KHÔNG ảnh → gửi duyệt → "Sản phẩm chưa có ảnh nào"
2. "Sửa thông tin" → mô tả điền sẵn "Túi vải canvas dày"
3. thêm một ảnh, lưu → gửi duyệt → Chờ duyệt
```

Test HTTP: bản ghi thiếu ảnh cứu được → gửi duyệt được → đang chờ duyệt thì
409; gian hàng KHÁC sửa → 404 (không phải 403, để không lộ sự tồn tại);
đổi thương hiệu → 400 kèm lý do; danh mục rác → 400.

9 test miền · 7 test HTTP mới · `apicheck` 100/89 · 63/63 gói Go xanh.

---

### P3-66 — sửa hàng ĐANG BÁN: được, nhưng đi lại hàng chờ duyệt

Quyết định ngày 23/09/2026, trả lời câu P3-65 để ngỏ.

#### Ba lựa chọn, và vì sao chọn cái ở giữa

```text
cấm hẳn        một lỗi chính tả cũng buộc đăng lại sản phẩm mới — và nhà
               bán sẽ làm thế, để lại danh mục đầy bản trùng
sửa tự do      đăng một trang sạch, chờ duyệt xong, rồi tráo ảnh và tên
duyệt lại      ← CHỌN. Trả đúng giá của việc sửa: nội dung mới phải qua
               mắt người như nội dung cũ đã qua
```

Sửa sản phẩm `ACTIVE` đưa nó về `PENDING_REVIEW`, tức **tạm ẩn khỏi cửa
hàng** (chỉ `ACTIVE` mới hiện với khách). Giá phải trả đã biết và chấp
nhận: sửa một dấu phẩy cũng tốn một lượt duyệt, và hàng biến mất trong lúc
chờ.

`PENDING_REVIEW` và `INACTIVE` vẫn không sửa được. Cái thứ nhất vì người
duyệt đang xem; cái thứ hai vì bật lại được mà **không cần duyệt** — nội
dung không đổi — và cho sửa sẽ phá đúng giả định ấy.

#### Chốt: sửa xong vẫn phải ĐỦ điều kiện duyệt

Một sản phẩm `ACTIVE` đã từng đủ. Nhưng lượt sửa có thể gỡ hết ảnh, và khi
ấy nó rơi vào hàng chờ duyệt ở trạng thái **không bao giờ duyệt được** —
nhà bán mất hàng đang bán mà không hiểu vì sao. Cả lượt sửa bị từ chối.

#### Test của chính tôi bắt lỗi của chính tôi

Bản đầu kiểm điều kiện **sau** khi áp dụng, với lập luận "bên gọi không lưu
thì không sao". Bài `TestEditIsRejectedIfItBreaksPublishPreconditions` đỏ ở dòng
cuối: trạng thái giữ đúng `ACTIVE`, nhưng **ảnh đã bị gỡ trong bộ nhớ**.

Lập luận ấy đúng về database và sai về đối tượng: "tất cả hoặc không gì"
nói về con trỏ mà bên gọi đang cầm, không chỉ về hàng trong bảng.

Sửa bằng cách tách luật thành `checkPreconditions(reviewPreconditions)` — nhận GIÁ
TRỊ thay vì đọc `p` — để kiểm được trạng thái **sắp có** trước khi chạm vào
sản phẩm. `CheckReadyForReview` gọi cùng hàm ấy, nên luật vẫn ở một chỗ.

#### Lý do từ chối cũ phải xóa

Sửa xong tự nguyện gửi lại thì `rejection_reason` của lượt duyệt TRƯỚC
không còn nghĩa. Để lại thì màn hình nhà bán hiện "Bị trả về" cho một sản
phẩm họ vừa tự gửi đi.

#### Giao diện nói TRƯỚC hậu quả, ba chỗ

```text
cạnh nút        "Sửa hàng đang bán sẽ đưa nó về hàng chờ duyệt."
trong biểu mẫu  cảnh báo vàng, ngay trên các ô — người ta đọc trước khi
                gõ, không đọc trước khi bấm
nhãn nút        "Lưu và gửi duyệt lại", không phải "Lưu"
```

Một nhà bán sửa một dấu phẩy rồi thấy hàng biến mất mà không được báo
trước sẽ nghĩ hệ thống hỏng — và lần sau không dám sửa gì nữa.

#### Đổi tên

`SuaNhap` → `Sua`. Tên cũ nói "sửa nháp" và nay sai; một cái tên sai ở tầng
miền sẽ dẫn người đọc sau tới giả định sai về trạng thái nào chạm được.

#### Kiểm chứng

Phá thử hai bất biến: bỏ `transition(PENDING_REVIEW)` → *"khách VẪN thấy
nội dung chưa ai duyệt"*; kiểm sau khi đổi → *"ảnh đã bị gỡ dù lượt sửa bị
từ chối"*.

Trên trình duyệt thật: hàng "Đang bán" → sửa chất liệu → "Chờ duyệt".

5 test miền mới · 1 test HTTP mới · 63/63 gói Go xanh.

---

### P3-67 — điều kiện gửi duyệt: nới TÀI LIỆU theo mã, không siết mã theo tài liệu

`product-publishing.md` mục 5 xếp vào nhóm **bắt buộc**: ≥3 ảnh, hướng dẫn
bảo quản, xuất xứ. `CheckReadyForReview` chưa bao giờ cưỡng chế ba thứ đó —
nó đòi ≥1 ảnh và không nhắc tới hai trường kia.

Quyết định 23/09/2026: **nới tài liệu**, không siết mã.

Lý do: con số 3 chưa ai đo xem có đúng không. Siết mã theo một con số chưa
kiểm chứng là bắt mọi nhà bán trả giá cho một giả định — trong khi cái giá
của việc sai theo hướng ngược lại (một ảnh là đủ) đo được sau, từ tỷ lệ
hoàn hàng.

Và một tài liệu nói "bắt buộc" về thứ không ai cưỡng chế thì tệ hơn im
lặng: người đọc sau viết mã theo nó rồi phát hiện hệ thống nói khác.

Thêm một chỉ báo vào mục 8 để quyết định lần sau có bằng chứng: **tỷ lệ
hoàn hàng theo SỐ ẢNH của sản phẩm** — chưa đo.

Cũng sửa luôn hai chỗ tài liệu nói quá: bảng size chỉ bắt buộc với loại sản
phẩm CẦN bảng size (túi và phụ kiện thì không), và mô tả vốn là điều kiện
bắt buộc mà mục 5 không nhắc.

---

### P3-68 — màn hình DUYỆT sản phẩm: vòng đời cuối cùng cũng khép kín

Ba endpoint duyệt có từ lâu và **không màn hình nào gọi chúng**. Nhà bán
gửi duyệt xong thì sản phẩm nằm ở `PENDING_REVIEW` vĩnh viễn — cả luồng
đăng bán mà P3-63…P3-66 dựng lên kết thúc ở một ngõ cụt.

Từ P3-66, hàng chờ có **hai nguồn**, và người duyệt cần phân biệt:

```text
sản phẩm MỚI    chưa ai từng thấy
hàng ĐANG BÁN   vừa bị sửa nên phải duyệt lại — nó đang TẠM ẨN khỏi cửa
                hàng, nên để lâu là mất doanh số THẬT
```

#### Người duyệt cần thấy ĐỦ để quyết, ngay tại đây

Duyệt một trang sản phẩm là trả lời: ảnh có đúng hàng không, mô tả có nói
quá không, chất liệu có khai không, và quan trọng nhất — **gian hàng này có
tư cách bán thương hiệu đó không**.

Một danh sách chỉ có tên sản phẩm và hai cái nút sẽ biến việc duyệt thành
bấm cho xong, và khi ấy nó **tệ hơn không duyệt**: nó tạo ra một lớp bảo vệ
chỉ có trên giấy, để rồi cả hệ thống tin rằng đã có người nhìn.

Nên trang hiện ảnh THẬT (không phải "3 ảnh"), mô tả đầy đủ, biến thể, và
hai cái tên quyết định việc duyệt: **gian hàng** và **thương hiệu**.

#### Hai lượt gọi để đổi ULID thành tên người đọc được

```text
gian hàng    lookupSellers(ids=…) — MỘT lượt cho cả trang
thương hiệu  getBrand(id) — một lượt cho mỗi thương hiệu KHÁC NHAU
```

`created_by_seller_id` phải thêm vào DTO: nó thừa với chính nhà bán (họ chỉ
thấy hàng của mình) và cần cho người duyệt. `getBrand` thì đã có endpoint từ
lâu mà **chưa từng có bên gọi có kiểu nào** — nên `BrandRef` ở khắp nơi chỉ
mang `id`, và mọi màn hình hiện một ULID.

Thương hiệu tra không ra thì hiện mã thô chứ KHÔNG làm hỏng cả trang: người
duyệt vẫn phải xử lý được những sản phẩm còn lại.

#### Lý do từ chối lần TRƯỚC hiện ngay trên thẻ

Sản phẩm bị trả về rồi gửi lại mang theo `rejection_reason` cũ. Người duyệt
cần biết lần trước trả về vì gì, để kiểm đúng chỗ đó đã sửa chưa — thay vì
đọc lại từ đầu.

#### Hộp thoại từ chối: nút KHÔNG mờ đi, có chủ ý

`ReasonDialog` dùng chung đòi lý do ≥20 ký tự. Nó giữ nút BẬT rồi chặn lúc
gửi kèm lỗi cụ thể — chú thích trong mã nói rõ vì sao: *"nút mờ không giải
thích vì sao"*.

Tôi suýt ghi đây là lỗi. Kiểm đúng hành vi thay vì đúng trạng thái nút:
lý do "sai" → **0 lượt gọi mạng**, lỗi *"Cần tối thiểu 20 ký tự, hiện có
3"*, hộp thoại còn mở và giữ nguyên chữ đã gõ.

#### CSS: lần này định nghĩa TRƯỚC khi dùng

`.panel` và `.muted` chưa bao giờ tồn tại trong ứng dụng admin — đúng lỗi
đã mắc ở ứng dụng nhà bán (P3-60), nơi trang trả hàng dùng bốn lớp không có
thật và không gì báo. Lần này thêm vào `globals.css` trước.

#### Kiểm chứng — vòng đời khép kín, trên trình duyệt thật

```text
1. hàng chờ hiện 2 sản phẩm, kèm "Xưởng May Bảy" và "Basics Co"
2. trả về một cái, lý do 3 ký tự → 0 lượt gọi, hiện lỗi đếm ký tự
3. lý do đủ dài  → hàng chờ còn 1
4. duyệt cái còn lại → "Không có sản phẩm nào chờ duyệt"
5. phía NHÀ BÁN:  Áo blazer → DRAFT, kèm nguyên văn lý do
                  Túi tote  → ACTIVE
```

Đây là lần đầu một sản phẩm đi trọn vòng qua giao diện: tạo → biến thể →
gửi duyệt → duyệt → lên kệ, và nhánh trả về → sửa → gửi lại.

63/63 gói Go xanh · 64 test đơn vị xanh.

---

### P3-69 — "tách đối soát theo loại khoản": câu hỏi sai, và câu trả lời đúng hơn

P3-60 để lại việc này với giả định: sổ cái có `entry_type`, nên tách một
đợt đối soát theo loại khoản (doanh thu / hoa hồng / phí / hoàn hàng) là
làm được.

Đọc kỹ mô hình thì **giả định ấy sai**, và biết được vì sao còn có ích hơn
việc làm ra tám con số.

#### Trong một đợt KHÔNG có loại nào để tách

```text
ORDER_REVENUE    ghi lúc khách đặt → CREDIT vào SELLER_PAYABLE (đang chờ)
REVERSAL/REFUND  hoàn hàng          → DEBIT  SELLER_PAYABLE
SELLER_RELEASE   hết hạn đổi trả    → PAYABLE → AVAILABLE
settlement       gom các SELLER_RELEASE
```

Hoa hồng, phí, hoàn hàng đều đã bị trừ **trước** khi tiền chạm tới
`SELLER_PAYABLE`. Tới lúc vào đợt đối soát thì mọi dòng đều cùng một loại:
một khoản đã rút được. Tách "theo loại" ở tầng này là tách một tập chỉ có
một phần tử.

Câu hỏi "vì sao số tiền là thế này" có hai nghĩa, và chúng ở hai chỗ khác
nhau:

```text
"đợt này gồm những gì"      → từng khoản rút được    ← LÀM ở đây
"số dư của tôi hình thành
 thế nào"                   → sổ chi tiết tài khoản  ← việc riêng
```

#### Dữ liệu đã nạp rồi vứt — LẦN THỨ TƯ

`settlement_line` có từ migration 000041, và `doc()` nạp nó vào
`Settlement.Lines()` mỗi lần đọc một đợt. Tầng DTO vứt đi.

Cùng hình dạng với `shipping_groups` (P3-50), `variants` (P3-64) và các
trường sửa được của sản phẩm (P3-65) — bốn lần trong cùng một khu, đều
"dữ liệu đã có trong tay, mất ở bước cuối". Sửa không tốn thêm truy vấn
nào.

Thêm `reference_type`/`reference_id` vào dòng bằng một `JOIN` sang
`ledger_entry`: đó là thứ làm một dòng ĐỐI CHIẾU ĐƯỢC. `reference_id` trỏ
tới ĐƠN THỰC HIỆN — chính là đơn nhà bán thấy ở màn hình "Việc cần làm".
Không có nó, một đợt chỉ là một con số tổng.

#### Kiểm chứng: dựng một đợt đối soát THẬT trên môi trường phát triển

Chưa đợt nào từng tồn tại — `settlement` có 0 dòng, vì chưa đơn nào hết
hạn đổi trả. Không bịa dữ liệu; đi đúng đường:

```text
1. hạ `returns.window_hours` 168 → 24 qua API admin (min cho phép là 24)
2. worker chạy  → đơn giao ngày 17/09 quá hạn → COMPLETED
                → sinh bút toán SELLER_RELEASE
                → số dư rút được 469.000 đ
3. worker chạy LẠI → tạo đợt đối soát
4. trả `returns.window_hours` về 168
```

Bước 3 cần chạy lại vì job tạo đợt và job hoàn tất đơn chạy trong cùng một
nhịp khởi động, và job tạo đợt chạy TRƯỚC — nó tìm bút toán chưa có. Nhịp
một giờ nên nó tự đúng ở lần sau; đây là chuyện của thứ tự khởi động, không
phải lỗi.

Trên trình duyệt: bấm vào một đợt → `ful_01M1YB…` · 469.000 đ · "Chuyển
sang rút được 18:26 23/9/26" · "1 khoản · cộng lại bằng cột Tổng".

#### Hai điều lộ ra nhờ chạy thật

**Số dư chờ ÂM.** Sau khi giải phóng, `SELLER_PAYABLE` của gian hàng ấy
xuống −469.000 đ, và đợt đối soát trừ đúng khoản đó nên thực nhận bằng 0.
Cơ chế `deficit` đã làm đúng việc nó sinh ra để làm: **từ chối chi ra khoản
không có gì bảo chứng**.

Nhưng màn hình hiện một số âm trần trụi. Số dư âm là trạng thái THẬT — hoàn
hàng của đơn đã giải phóng sẽ trừ vào phần đang chờ — nên nay nó được giải
thích tại chỗ thay vì để nhà bán đoán là hệ thống hỏng.

**Giải phóng KHÔNG kiểm số dư đang chờ.** `MarkAvailable` nhận số tiền
từ bên gọi và không đối chiếu với `SELLER_PAYABLE` hiện có, nên nó đẩy số
dư xuống âm mà không một tiếng động. Ở luồng đúng thì không xảy ra — tiền
được ghi có vào payable lúc đặt đơn. Nhưng không gì cưỡng chế điều đó.

CHƯA sửa: sửa cần một quyết định — từ chối, kẹp về 0, hay cho qua và cảnh
báo? Mỗi lựa chọn có hậu quả khác nhau với tiền thật. Ghi vào đây thay vì
chọn bừa.

#### Việc còn lại: SỔ CHI TIẾT TÀI KHOẢN nhà bán

Câu "số dư của tôi hình thành thế nào" cần một trang khác: mọi chuyển động
trên `SELLER_PAYABLE`/`SELLER_AVAILABLE` của gian hàng, nhóm theo
`entry_type`. Dữ liệu có đủ và tính được CHÍNH XÁC — mỗi bút toán
`ORDER_REVENUE` là một phần đơn của MỘT nhà bán, nên hoa hồng nền tảng trên
chính bút toán ấy là hoa hồng của riêng họ (kiểm trên dữ liệu thật:
259.000 khách trả = 227.920 nhà bán + 31.080 hoa hồng).

Đó mới là chỗ tám con số của đặc tả cũ thuộc về.

**Rà tiếp phần tiền sau mục này** thì gặp một lỗi mất tiền thật ở cùng
khu: khoản nợ bị trừ lại ở mọi đợt vì phép trừ không có bút toán đằng
sau. Xem P3-71.

---

### P3-70 — enum: hàng rào thứ ba của `apicheck`, và một bộ lọc màu chưa từng dựng nổi

P3-60 và P3-61 mỗi cái tìm ra một enum lệch, bằng tay. Hai lần là ngẫu
nhiên; lần thứ ba thì phải có máy tìm.

#### Ba tầng của cùng một hợp đồng

`cmd/apicheck` từ nay kiểm ba thứ, không phải một:

```text
tuyến ⇄ đặc tả    P3-46   endpoint sống ngoài hợp đồng
header ⇄ CORS     P3-58   header đặc tả khai mà preflight chặn
enum ⇄ hằng Go    P3-70   giá trị hợp lệ hai bên không khớp
```

Ba tầng vì ba dạng lỗi ấy đều đã xảy ra thật, và cả ba đều đi qua được
`types:check` — thứ chỉ so file sinh ra với chính nó.

#### Vì sao sổ ghép phải ghi TAY

Phép rà đầu tiên thử ghép theo tên và cho hai cảnh báo giả trên ba kết
quả: hàng chục module đều có kiểu tên `Status`, và có HAI kiểu `LyDo`
khác nhau. Cảnh báo giả là thứ làm người ta tắt hẳn phép kiểm.

Một cặp đúng tên vẫn có thể sai: `CartItem.availability` trông ghép được
với `cart/domain.ItemAvailability` — cùng khái niệm, cùng bốn giá trị —
nhưng tầng HTTP DỊCH ở biên (`QUANTITY_REDUCED` → `LOW_STOCK`). Ghép nó
sẽ báo bốn lệch không có thật. Quy tắc: **chỉ ghép khi giá trị miền đi
thẳng ra JSON.**

Nên `checkedEnumPairs` là 15 cặp ghi tay, mỗi cặp một lý do. Hai enum cố ý
KHÔNG ghép nằm ở `unpairedEnums`, cũng kèm lý do — để "không ghép" là một
quyết định có người ký, không phải một chỗ bị bỏ quên.

63 enum còn lại (phần lớn thuộc module Phase 2 chưa tồn tại) được canh
bằng một CHỐT MỘT CHIỀU: thêm enum mới mà không quyết thì CI đỏ. Chốt chỉ
được giảm — một chốt cao hơn thực tế là chỗ trống để lặng lẽ nới hàng rào.

#### Hai chiều KHÔNG đối xứng

```text
đặc tả có, Go không   → KHÔNG BAO GIỜ hợp lệ: client viết một nhánh không
                        bao giờ chạy tới, hoặc mời người dùng chọn một giá
                        trị luôn trả về rỗng
Go có, đặc tả không   → hợp lệ KHI cặp khai `AllowSubset`. Có thật:
                        `tier` của `/me` không bao giờ trả `ANONYMIZED`,
                        vì khách đã ẩn danh thì không đăng nhập được
```

#### Lệch tìm được: `GRAY` ↔ `GREY`

```text
GRAY → GREY    máy chủ lưu GREY. Truy vấn so `upper(color_family) =
               'GRAY'` và KHÔNG khớp gì — bộ lọc im lặng trả rỗng
+ SILVER       máy chủ sinh ra được, đặc tả không khai
+ OTHER
− MULTI        đặc tả khai mà máy chủ không bao giờ sinh ra
```

#### Nhưng lỗi THẬT nằm sâu hơn một tầng

Sửa xong bốn giá trị rồi mới thấy: enum ấy nằm trong schema `Color`, và
**không `$ref` nào trỏ tới `Color` cả.** Nó chưa từng vào `openapi.d.ts`.

Cùng lúc, chỗ client thật sự dựng bộ lọc màu — tham số `color` của
`GET /products` — khai `type: string` trơn, không enum.

```text
mười bốn nhóm màu   mô tả rất kỹ, ở một nơi không sinh ra kiểu nào
tham số color       nơi cần chúng, không có gì để dựng bộ lọc từ đó
```

Bộ lọc màu chưa từng được viết ở bất kỳ ứng dụng nào. Đây là lý do: không
phải ai quên, mà là **không có gì để viết từ đó.**

Sửa: tách thành schema có tên `ColorFamily`, cho cả `Color.color_family`
lẫn tham số `color` cùng `$ref` vào đó. Tham số khai thành mảng
(`style: form, explode: false`) để khớp cách máy chủ tách theo dấu phẩy.
Kết quả trong `openapi.d.ts`:

```ts
ColorFamily: "WHITE" | "BLACK" | "GREY" | "SILVER" | ... | "OTHER";
color?: components["schemas"]["ColorFamily"][];
```

Bài học lặp lại từ P3-61: **một giá trị được mô tả kỹ ở chỗ không ai đọc
thì bằng không.** Câu hỏi phải hỏi cho mỗi enum là "client sinh kiểu ra
CÓ nhìn thấy nó không", không phải "đặc tả có khai không".

#### Kiểm chứng bằng cách phá

```text
đổi GREY → GRAY trong đặc tả       2 vi phạm, gọi đúng tên CẢ HAI giá trị
                                    và đúng đường dẫn
thêm một enum mới không gác        "64 enum chưa gác, vượt chốt 63"
tách ColorFamily ra schema riêng    công cụ bắt chính tôi: "sổ ghép trỏ
                                    tới … mà đặc tả KHÔNG có enum ở đường
                                    dẫn đó"
```

Cái thứ ba đáng kể nhất: hàng rào bắt được người đang dựng chính nó, ở
đúng thứ nó sinh ra để bắt — sổ trỏ tới một đường dẫn đã chết.

Thêm 9 bài test dựng dự án GIẢ có đúng một lỗi mỗi bài, gồm hai bài cho
thứ dễ hỏng nhất: hai cách viết YAML (`enum: [A, B]` và dạng danh sách)
phải cho CÙNG một đường dẫn, và giá trị nằm trong bình luận hay chuỗi lỗi
KHÔNG được tính là giá trị hợp lệ (đọc AST, không grep).

#### Một sed không làm gì cả

Phép phá đầu tiên dùng `sed -i '' 's/^\(\s*\)- GREY$/\1- GRAY/'`.
`apicheck` báo OK — suýt nữa thì ghi vào đây là "hàng rào không bắt được".

`\s` không tồn tại trong sed của macOS; lệnh chạy xong, trả về 0, và
không thay một chữ nào. **Một phép phá không phá được gì trông hệt như
một phép kiểm bị thủng.** Luôn xác nhận bản phá ĐÃ đổi thật trước khi đọc
kết quả.

---

### P3-71 — khoản nợ bị trừ LẠI mỗi giờ: đợt đối soát trừ trên giấy, không ghi sổ

Đi rà tiếp phần tiền sau P3-69 thì gặp một lỗi mất tiền thật, và nó sống
được vì cùng một lý do với `SELLER_RELEASE` ở P3-60: **một phép tính không
có bút toán đằng sau.**

#### Chuỗi sự việc

```text
khách đặt          CREDIT SELLER_PAYABLE   100.000   (đang chờ)
hết hạn đổi trả    PAYABLE → AVAILABLE     100.000   (rút được)
khách trả hàng     DEBIT  SELLER_PAYABLE    50.000   → đang chờ = −50.000
```

Số âm ấy đúng: nhà bán đang nợ 50.000 vì tiền đã chuyển đi rồi mới hoàn.
`NewSettlementForPeriod` đọc nó và trừ ra khỏi số thực chi. Tới đây vẫn đúng.

Nhưng việc trừ ấy **chỉ nằm trong bộ nhớ**. Tạo đợt không ghi bút toán
nào, nên sau khi trừ xong, `SELLER_PAYABLE` vẫn là −50.000.

`phanAmDangCho()` đọc số dư HIỆN TẠI. Job tạo đợt chạy **mỗi giờ**
(`taoDoiSoatInterval = time.Hour`). Nên:

```text
đợt 1   tổng 100.000   trừ 50.000   thực nhận  50.000
đợt 2   tổng  80.000   trừ 50.000   thực nhận  30.000   ← cùng khoản nợ
đợt 3   tổng  60.000   trừ 50.000   thực nhận  10.000   ← lại nữa
```

Nhà bán mất 50.000 mỗi giờ cho MỘT lần hoàn hàng, không giới hạn, và không
màn hình nào nói cho họ biết vì sao.

#### Sửa: đợt đối soát GHI SỔ

Thu hồi nợ nay là một bút toán như mọi dòng tiền khác:

```text
ADJUSTMENT, tham chiếu SETTLEMENT
  DEBIT   SELLER_AVAILABLE   giảm phần được chi
  CREDIT  SELLER_PAYABLE     đưa số âm về 0
```

Sổ cái là nguồn sự thật, nên một phép trừ chỉ có thật khi nó là bút toán.
Đây đúng là bài học của P3-59 (hàng rào cân bằng ở tầng database) nhìn từ
phía ngược lại: cái gì ảnh hưởng tới tiền thì phải đi qua sổ cái.

#### Ba việc phải nằm CÙNG một giao dịch

```text
1. khóa nhà bán       pg_advisory_xact_lock — không hai lượt job nào cùng
                      lập đợt cho một nhà bán
2. đọc phần nợ        SAU khóa; đọc trước thì số đọc được đã cũ
3. ghi đợt + thu hồi  tách ra là mở lại đúng lỗi đang sửa
```

Ràng buộc UNIQUE trên `settlement_line.ledger_entry_id` chặn được một bút
toán lọt vào hai đợt, nhưng KHÔNG chặn hai đợt cùng thu một khoản nợ: hai
lượt chạy chồng nhau đọc cùng −50.000, gom những dòng khác nhau, và nhà
bán bị trừ 100.000. Khóa theo phiên giao dịch tự nhả khi giao dịch kết
thúc — không có đường nào quên nhả, kể cả khi tiến trình chết giữa chừng.

Kéo theo: `BalanceStore` nay đọc qua `q` như `LedgerStore`, nên có
`BalanceForTx`. Ba truy vấn của nó đều chuyển, không chỉ cái đang cần —
một kho bám giao dịch mà còn hai hàm gọi `pool` là một nil-panic để dành.

#### Thực nhận không bao giờ âm

Nợ có thể lớn hơn tổng kỳ này. `NewSettlement` KẸP phần bị trừ về mức
`gross`, nên `net ≥ 0`. Phần chưa thu hết không mất đi: nó vẫn là số âm
trên tài khoản đang chờ và kỳ sau thu tiếp.

Đặc tả đã viết *"Không bao giờ âm"* từ trước — một lời hứa mã **không
giữ**. Nó chỉ thành thật từ 23/09/2026.

#### Kiểm chứng bằng cách phá

Bốn bài mới dựng sổ cái bằng chính các use case thật (doanh thu → chuyển
rút được → hoàn hàng), rồi tạo hai đợt liên tiếp cho CÙNG một nhà bán.

```text
bỏ bút toán thu hồi     "thu hồi xong đang chờ phải về 0, nhận −50000"
  (hành vi cũ)          và khi tắt phép kiểm ấy đi, bài đi tiếp tới:
                        "đợt 2 KHÔNG được trừ gì, nhận 50000"
bỏ phép kẹp             "thực nhận phải KẸP về 0, nhận −60000"
```

Dòng thứ hai là tác hại thật, hiện nguyên hình bằng con số: cùng 50.000 bị
trừ ở đợt thứ hai.

#### Và hai hàm chưa ai gọi

`Settlement.Confirm` và `Settlement.MarkPaid` khai ra mà **không lời gọi
nào** — mọi đợt nằm `DRAFT` vĩnh viễn. Cùng dạng với `SELLER_RELEASE`,
`AddImage`, `ListBrands`, `getBrand`, `FindExpiringAuthorizations`. Để
riêng, vì khép vòng đời cần quyết định ai được ký chi và một màn hình
admin — không phải việc gộp vào một bản sửa lỗi tiền.

**Đã quyết 01/10/2026 — xem P3-89.** Hai bước, có người ký, quyền riêng.

`phanAmDangCho` thì xóa hẳn: việc của nó chuyển vào trong giao dịch, và
một hàm còn lại mà không ai gọi chính là cách dạng lỗi trên sinh ra.

---

### P3-72 — bộ lọc màu: dựng được rồi, và một kho im lặng không lọc gì

P3-70 tách `ColorFamily` thành schema có tên để client có kiểu mà dựng bộ
lọc. Đây là việc dùng nó.

#### Trước khi viết giao diện: máy chủ có lọc thật không

Chạy API thật trên dữ liệu thật, và lần đầu kết quả là:

```text
color=BLACK   1 sản phẩm    ← đúng
color=GREEN   1 sản phẩm    ← SAI, không có biến thể xanh lá nào
```

Mọi màu trả về cùng một sản phẩm. Nhưng nguyên nhân KHÔNG phải bộ lọc
hỏng: `MODULES_STORAGE` mặc định là `memory` khi `APP_ENV=development`,
nên API đang chạy kho in-memory với dữ liệu seed riêng, không phải
Postgres. Suýt kết luận ngược.

Chạy lại với `MODULES_STORAGE=postgres` thì bản SQL đúng hết: một màu,
nhiều màu, màu không có hàng, chữ thường.

#### Nhưng cái suýt-kết-luận-sai ấy lại là một lỗi thật

Bản in-memory BỎ QUA hẳn `Sizes` và `ColorFamilies`. Và vì nó là mặc định
khi phát triển, mọi lượt chạy ở máy lập trình viên đều trả về TOÀN BỘ danh
mục bất kể lọc gì:

```text
color=GREEN   →  4 sản phẩm   (in-memory, sai)
color=GREEN   →  0 sản phẩm   (postgres, đúng)
```

Không lỗi, không log. Người dựng bộ lọc màu sẽ thấy trang "chạy được" — có
sản phẩm hiện ra — và không bao giờ biết bộ lọc không làm gì.

Trớ trêu: chính hàm `matches` của bản in-memory mở đầu bằng lời cảnh báo
rằng nó phải GIỐNG bản PostgreSQL, *"nếu không test in-memory sẽ xanh cho
hành vi mà production không có"*. Hai bộ lọc ngay dưới lời cảnh báo ấy là
chỗ nó bị vi phạm.

#### Sửa: một phép so khớp, hai kho dùng chung

Chuẩn hóa hoa-thường và phép "tồn tại một biến thể khớp" chuyển về
`domain.Filter` (`NormalizedSizes`, `NormalizedColorFamilies`, `MatchesVariants`). Bản SQL
dùng chung phép chuẩn hóa; bản in-memory dùng chung cả hai.

Đó là QUY TẮC của bộ lọc, không phải chi tiết của PostgreSQL. Mỗi kho tự
viết nghĩa là hai kho có thể lệch — và lệch ở đây không kêu.

Ba hàm `chuanHoa*` bên postgres thành không ai gọi, nên xóa hẳn.

#### Hàng rào: bắt HAI KHO trả lời giống nhau

`TestBothStoresFilterVariantsAlike` nạp cùng một danh mục vào cả hai kho rồi
so 12 bộ lọc. Hai bài test riêng cho hai kho vẫn xanh khi một kho quên mất
một bộ lọc — bài của nó chỉ đơn giản là không có. Bài này hỏi câu khác:
hai cài đặt có trả lời GIỐNG NHAU không.

#### Giao diện

Bộ lọc ở URL (`?color=BLACK,WHITE`), không ở `useState`. Ba thứ chỉ có khi
trạng thái nằm ở URL: gửi link kèm đúng bộ lọc, bấm Back quay lại lựa chọn
trước, tải lại không mất gì.

Nhãn màu khai là `Record<ColorFamily, …>` với `ColorFamily` suy từ đặc tả, nên
thêm một nhóm màu vào đặc tả mà quên nhãn là `typecheck` ĐỎ — không phải
một ô trống khách nhìn thấy trước. Đây là lý do KHÔNG viết bài test kiểu
"mọi nhóm đều có nhãn": nó sẽ là một danh sách chép tay thứ hai, đúng thứ
vừa gây ra lệch GRAY/GREY.

Giá trị lạ trong URL (`?color=CAM_VANG`) bị lọc ở client. Gửi thẳng lên
thì máy chủ trả rỗng và khách thấy "không có sản phẩm nào" mà không hiểu
vì sao.

#### Kiểm chứng bằng cách phá

```text
in-memory bỏ lọc lại        "hai kho trả khác nhau
                             postgres : [Áo sơ mi linen]
                             in-memory: [cả bốn sản phẩm]"
listProducts không gửi mảng  "bấm đủ 14 màu mà danh mục không đổi —
                             bộ lọc không tới máy chủ"
bỏ ranh giới Suspense        `next build` vỡ: "useSearchParams() should be
                             wrapped in a suspense boundary"
```

Cái thứ ba đáng kể: `next dev` chạy ngon với lỗi ấy, chỉ `next build` mới
kêu — đúng thứ cấu hình e2e đã ghi là chỉ trình duyệt/bản dựng mới thấy.

#### Một bài test tự BỎ QUA chính nó

Bản đầu của bài e2e dùng `waitForLoadState("networkidle")` sau mỗi cú bấm.
Nó trả về NGAY — lượt gọi mới chưa kịp bắt đầu — nên mỗi lần đọc danh sách
đều là dữ liệu cũ, vòng lặp không bao giờ thấy danh mục thu hẹp, và
`test.skip` nuốt luôn thất bại.

Khi tôi phá `listProducts`, bài ấy BỎ QUA thay vì đỏ. Bộ chạy in
*"2 passed, 1 skipped"* — trông hệt như đã xanh.

```text
skip  ≠  pass
```

Sửa hai chỗ: chờ đúng `waitForResponse` của lượt gọi danh mục (vừa xác
định, vừa đọc được tham số ĐÃ RỜI trình duyệt), và bỏ `test.skip` cho
trường hợp "không màu nào đổi được kết quả" — mười bốn màu mà danh mục
không đổi chính là lỗi bài này sinh ra để bắt.

#### Ghi nhận, chưa làm

`v.status <> 'ARCHIVED'` trong truy vấn đang canh một trạng thái CHƯA TỚI
ĐƯỢC: `NewVariant` luôn tạo `ACTIVE` và không hàm nào chuyển biến thể sang
lưu trữ. Bài test cố ý KHÔNG dựng ca ấy bằng `RestoreVariant` — một bài
test cho tình huống ứng dụng không tạo ra nổi là một bài nói dối về phạm
vi đang được bảo vệ. Bản in-memory đã sẵn sàng cho ngày lưu trữ biến thể
làm được.

---

### P3-75 — bộ test thỉnh thoảng đỏ vì hạ tầng, và ba giả thuyết sai

`go test ./...` thỉnh thoảng đỏ một gói bất kỳ với:

```text
mở database test "gouse_test_modules_analytics":
  database: không kết nối được: context deadline exceeded
```

Chạy lại thì xanh. Hai lần trong một buổi, hai gói khác nhau.

**Một bộ test thỉnh thoảng đỏ nguy hiểm hơn một bộ test đỏ hẳn**: nó dạy
người ta bấm chạy lại thay vì đọc, và lần đỏ THẬT cũng bị bấm chạy lại
theo.

#### Ba giả thuyết, hai cái sai

```text
1. chạm trần kết nối       SAI. Đo trong lúc chạy cả bộ: đỉnh 22 trên
                           `max_connections = 100`
2. CREATE DATABASE nghẽn   SAI theo nghĩa "chưa được xử lý": vòng thử lại
                           20 lần cho `CREATE ... TEMPLATE` đã có sẵn
3. bắt tay kết nối quá hạn ĐÚNG hướng — và chỗ duy nhất KHÔNG có thử lại
```

Đo là thứ loại được giả thuyết 1. Không đo thì rất dễ đi nâng
`max_connections` rồi tưởng đã xong.

#### Vì sao 5 giây không đủ

Lúc `go test ./...` khởi động, **hai mươi ba gói** cùng chạy
`DROP DATABASE` rồi `CREATE DATABASE ... TEMPLATE` — mỗi lệnh sau là một
lần CHÉP FILE của cả khuôn. Cùng lúc Go biên dịch và chạy test trên mọi
lõi.

Năm giây là con số chỉnh cho một **máy chủ đang ấm phục vụ khách**. Đem
nguyên nó vào một máy đang chép hai mươi ba database là dùng sai chỗ.

#### Sửa

Hạn kết nối RIÊNG cho test: 30 giây. Cộng một vòng **thử lại ba lần**,
cùng khuôn với vòng thử lại của `CREATE DATABASE` ngay bên dưới nó.

Chỉ thử lại khi lỗi là HẾT HẠN. Postgres không chạy, DSN sai, sai mật
khẩu — lần sau vẫn thế, và thử lại chỉ làm mỗi gói treo thêm vài giây
trước khi đỏ, nhân với hai mươi ba gói.

#### Vì sao KHÔNG dùng chung một pool cho cả gói

Đó là cách bỏ được hàng trăm lần dựng pool — `internal/app` gọi
`testdb.Open` **165 lần**, mỗi lần một pool mới.

Nhưng có test CỐ Ý đóng pool để giả lập "database sập"
(`analytics.TestRecordingDoesNotBlockMainFlow`). Một pool dùng chung bị đóng
giữa chừng sẽ làm mọi test sau trong gói đỏ theo — đỏ vì hạ tầng test,
không vì mã. Đúng dạng lỗi đang sửa, chỉ tệ hơn.

#### Kiểm chứng

Vòng thử lại tách khỏi lời gọi thật để kiểm được, ba bài cho ba nhánh:
thử lại khi hết hạn · KHÔNG thử lại lỗi cấu hình · chịu thua sau ba lần.
Phá từng nhánh đều đỏ đúng bài.

**Nhưng chưa chứng minh được là hết.** Lỗi gốc chập chờn và tôi không tái
hiện được theo ý muốn. Bằng chứng hiện có chỉ là: sáu lượt `go test ./...`
liên tiếp không lượt nào đỏ, so với khoảng hai trên sáu trước đó. Nếu nó
xuất hiện lại, chỗ cần nhìn là `testdb.testConnectTimeout` và số lần thử.

---

### P3-76 — `cmd/eventcheck`: hàng rào thứ ba, và bốn event không tồn tại

`archcheck` gác ranh giới module. `apicheck` gác hợp đồng với thế giới bên
ngoài. Giữa hai cái đó có một hợp đồng thứ ba KHÔNG ai gác: **event là
cách các module nói chuyện với nhau**, và nó vô hình với cả hai.

#### Bốn cái tên không có sự kiện đằng sau

```text
order.placed                     khai · 0 nơi phát · 0 bên nghe
inventory.reserved               khai · 0 nơi phát · 0 bên nghe
inventory.committed              khai · 0 nơi phát · 0 bên nghe
inventory.reservation_released   khai · 0 nơi phát · 0 bên nghe
```

`order.placed` là event trung tâm nhất mà một người đọc mã sẽ nghĩ tới —
và **chú thích của HAI module bàn về nó như thể nó đang chạy**:

```text
notification/handlers.go   "Không nghe `order.placed`: payload của nó
                            không mang email và tên sản phẩm."
fulfillment/events.go      "Nghe `order.placed` sẽ phải gọi ngược module
                            order để lấy chi tiết."
```

Ai tin vào cái tên ấy mà viết một bên nhận sẽ có mã **không bao giờ
chạy** — không lỗi, không log, không có gì để lần theo. Cùng dạng với
`SELLER_RELEASE`, `AddImage`, `ListBrands`, `getBrand`,
`FindExpiringAuthorizations`, `Confirm`/`MarkPaid`, và ba hàm
`chuanHoa*`. Dạng lỗi hay gặp NHẤT của dự án này, nay lan sang event.

Bốn hằng số đã xóa. Sự thật mà `order.placed` định mang đã nằm trong
`checkout.completed`: đơn hàng chỉ ra đời từ một phiên thanh toán hoàn
tất, và payload ấy mang cả mã đơn, dòng hàng lẫn phương thức thanh toán.
Hai event cho cùng một sự thật là hai nguồn để lệch nhau.

Ba event inventory thì đi bằng LỜI GỌI THẲNG trong cùng giao dịch với
việc gây ra chúng — chủ ý, vì một lần giữ hàng thành công mà event thất
bại sẽ để tồn kho lệch.

#### Ba quy tắc

```text
R1  khai mà KHÔNG AI PHÁT   một cái tên không có sự kiện đằng sau
R2  khai mà KHÔNG AI NGHE   một sự thật không ai hành động
R3  NGHE mà không ai phát   bên nhận chết, chờ một event không tới
```

R1 và R2 có sổ miễn trừ kèm lý do — cùng khuôn với `notImplemented`,
`outsideContract`, `headersOutsideSpec`, `checkedEnumPairs` của apicheck. Cả hai
sổ hiện **trống**, và đó là trạng thái đúng: event chưa dùng thì XÓA hằng
số đi, thêm lại khi thật sự phát.

**R3 không có sổ miễn trừ.** Một bên nhận không bao giờ chạy không có lý
do hợp lệ nào, và `TestR3CannotBeSilencedByAnOverride` khóa điều đó lại:
khai lý do "cố ý chưa phát" vẫn không tắt được R3.

#### Đọc AST, không grep

Chuỗi `"order.placed"` trong chú thích không phải một khai báo. Grep sẽ
biến mọi đoạn tài liệu bàn về một event thành một khai báo — và cảnh báo
giả là thứ làm người ta tắt hẳn phép kiểm (cùng lý do với tầng enum của
apicheck, P3-70).

File `_test.go` KHÔNG tính là nơi phát: một loại event chỉ phát trong test
là một loại event production không bao giờ phát, đúng thứ công cụ này tìm.

#### Kiểm chứng

Tám bài dựng dự án GIẢ có đúng một lỗi mỗi bài, cộng một bài chạy trên
repo thật. Phá mã thật bằng cách thêm một hằng event mới → R1 và R2 kêu
ngay.

#### Dọn theo

Ba ví dụ đặt tên trong chính `eventbus` dùng `order.placed` làm mẫu. Giữ
nguyên sẽ dạy một cái tên vừa bị xóa — đổi sang `order.paid`,
`checkout.completed`, `returns.requested`, những tên có thật.

---

### P3-77 — rà idempotency: DÒ máy chủ thật thay vì đọc mã

`RequireIdempotencyKey` được bọc THEO TỪNG NHÓM TUYẾN, mỗi nhóm một quyết
định riêng kèm lý do trong chú thích. Không gì đối chiếu những quyết định
ấy với đặc tả, và hai chiều lệch đều hỏng im lặng:

```text
máy chủ BẮT · đặc tả không khai   client sinh từ đặc tả không gửi header
                                  → 400 ở MỌI lệnh ghi
đặc tả khai · máy chủ KHÔNG bắt   client tưởng mình được bảo vệ. Một lần
                                  thử lại sau timeout tạo bản ghi THỨ HAI
```

Chiều thứ hai nguy hiểm hơn: nó không có triệu chứng cho tới lúc mạng
chập, và lúc ấy triệu chứng là đặt đơn hai lần hoặc ghi tiền hai lần.

#### Vì sao DÒ chứ không đọc mã

Middleware bọc quanh một `*http.ServeMux` CON, còn tuyến thì do module tự
đăng ký vào mux ấy. Suy từ mã xem tuyến nào nằm trong chuỗi nào là một
phép xấp xỉ — và một hàng rào xấp xỉ sẽ sai ở đúng chỗ khó thấy.

Gửi thật một lệnh ghi THIẾU header rồi đọc câu trả lời thì không phải suy
gì cả. Bài rà dựng bốn danh tính (vãng lai · khách · nhà bán · quản trị)
và thử lần lượt cho tới khi qua được lớp xác thực.

#### Ba cái bẫy của phép dò

```text
thao tác CHƯA CÓ ROUTE     trả 404, và bài rà kết luận "không bắt khóa" —
                           cảnh báo GIẢ cho sáu thao tác Phase 2
401 của HANDLER            `login` với thân rỗng trả 401, không phân biệt
                           được với 401 của lớp xác thực
chặn ở lớp KHÁC            webhook chặn ở kiểm CHỮ KÝ trước idempotency
```

Cái thứ nhất xử lý bằng cách **đọc chính file `cmd/apicheck/not_implemented.go`**
thay vì chép danh sách sang. Sổ ấy nằm trong `package main` nên không
import được, nhưng chép lại sẽ tạo nguồn sự thật THỨ HAI — và hai danh
sách cùng nội dung sớm muộn sẽ lệch, đúng thứ dự án này đã gặp với
`GRAY`/`GREY`. Đổi chỗ file ấy thì bài test đỏ ngay chứ không im lặng bỏ
gác.

Hai cái sau: một thân request riêng cho `login`, và hai webhook khai vào
sổ `chuaDoDuoc` kèm lý do — dò được chúng thì phải ký giả một webhook,
tức chép lại thuật toán ký.

#### Kết quả

Tám thao tác ghi CỐ Ý không bắt khóa, mỗi cái một lý do trong sổ
`khongBatKhoa`: năm đường `auth` (trình duyệt gửi, token vốn dùng một
lần), `POST /events` (tín hiệu hành vi bắn-và-quên) và hai webhook (bên
gửi không biết quy ước của ta; chống trùng bằng định danh sự kiện CỦA
HỌ).

Mọi thao tác ghi còn lại: máy chủ bắt ⇔ đặc tả khai.

#### Kiểm chứng bằng cách phá

```text
bỏ RequireIdempotencyKey ở nhóm giỏ   3 thao tác đỏ: "đặc tả KHAI khóa mà
                                      máy chủ KHÔNG bắt"
xóa một khai IdempotencyKey            "máy chủ BẮT khóa mà đặc tả KHÔNG
khỏi đặc tả                            khai"
```

Bài rà còn bắt được **sổ của chính tôi**: bốn dòng trong `khongBatKhoa`
ghi sai đường dẫn (`auth/resend-verification` thay vì
`auth/verify-email/resend`, `events/behavior` thay vì `events`, hai
webhook thiếu `{provider}`). Một dòng miễn trừ trỏ sai chỗ là một dòng
không gác gì mà vẫn trông như đang gác.

---

### P3-78 — R6 sở hữu bảng, và hai công cụ CHƯA BAO GIỜ chạy trong CI

#### Phần đã hứa: R6

`dependency-rules.md` mục 9 liệt kê *"Kiểm tra 6: Sở hữu bảng — file SQL
trong module X chỉ nhắc tới bảng thuộc X"* là kiểm tra CI **bắt buộc**. Nó
chưa bao giờ được cài.

R1 chặn module A *import mã* của module B. Nó KHÔNG chặn A viết
`SELECT ... FROM bang_cua_B` — cùng một sự ghép nối, đi bằng đường khác, và
là đường khó thấy hơn nhiều vì **không có import nào để đọc**. Hậu quả cũng
nặng hơn: B đổi lược đồ bảng của mình mà không biết A đang đọc nó, nên một
migration đúng theo mọi nghĩa vẫn làm A vỡ.

Nguồn sự thật là **chính tài liệu**: mục "Dữ liệu sở hữu" của 29 file trong
`docs/04-modules/`, khai 159 bảng, không bảng nào bị hai module khai. R6
đọc chúng thay vì giữ danh sách riêng — một bản sao thứ hai của bảng sở hữu
sớm muộn sẽ lệch, và khi ấy không biết bên nào đúng.

**Hiện trạng đo được: KHÔNG có truy vấn xuyên module nào.** R6 khóa lại một
trạng thái vốn đã sạch, giống R9.

Ba cách làm hỏng bảng sở hữu đều là **LỖI khởi động**, không phải vi phạm:

```text
hai module cùng khai một bảng      → không ai biết đổi lược đồ phải hỏi ai
thư mục module không tra ra tài liệu → R6 im lặng bỏ gác module ấy
tài liệu mất mục "Dữ liệu sở hữu"   → không biết module sở hữu bảng nào
```

Không có bảng sở hữu đáng tin thì R6 không kiểm được gì — và một quy tắc
im lặng không kiểm gì vẫn in ra `OK`.

Sửa theo: bốn bảng thật chưa ai khai đã vào tài liệu
(`email_verification_token`, `fulfillment_order_line`, `price`,
`size_observation`), và `fulfillment_line` sửa thành
`fulfillment_order_line` cho khớp bảng thật. Năm bảng của `platform` khai
trong sổ `platformTables` kèm lý do.

#### Phần TỆ HƠN: `apicheck` và `eventcheck` chưa bao giờ chạy trong CI

Tìm ra khi đi nối R6 vào CI. Có **hai** file `ci.yml`:

```text
.github/workflows/ci.yml        ← GitHub đọc file NÀY
gouse/.github/workflows/ci.yml  ← GitHub KHÔNG BAO GIỜ đọc
```

GitHub Actions chỉ đọc `.github/workflows/` ở **gốc repo**. Tôi đã nối
`eventcheck` vào file thứ hai hôm qua và tuyên bố "đã nối vào CI" — sai.

Nhưng chuyện nặng hơn lộ ra khi kiểm file thật: nó gọi `make fmt-check`,
`make vet`, `make arch`, `make test` — và `make arch` **chỉ chạy
`archcheck`**. Nên:

```text
archcheck    ✓ chạy trong CI
apicheck     ✗ CHƯA BAO GIỜ — dù ba chỗ tài liệu nói "chặn ở CI"
eventcheck   ✗ CHƯA BAO GIỜ
```

Ba tầng của `apicheck` (tuyến · header CORS · enum) được dựng chính vì
những lỗi đi qua CI mà CI vẫn xanh — và bản thân nó cũng chưa bao giờ ở
trong CI. Đúng dạng lỗi hay gặp nhất của dự án: một thứ được tin là đang
chạy mà không chạy. Lần này thứ được tin là *"hợp đồng của chúng ta có
người gác"*.

Sửa: mục tiêu `make hopdong` chạy cả hai công cụ **và test của chúng** (một
công cụ bỏ sót vi phạm còn nguy hiểm hơn không có công cụ), `make arch` nay
cũng chạy test của `archcheck`, `make check` gồm cả `hopdong`, và CI thật
có một bước riêng cho nó.

Còn lại một cái bẫy: file `gouse/.github/workflows/ci.yml` vẫn tồn tại và
vẫn trông như CI. Nó là thứ đã lừa được tôi.

---

### P3-79 — ĐÃ LÀM 01/10/2026 — `price_constraint`: một bảng có mục đích mà không ai đọc

Đo lúc viết [ADR-0021](../adr/0021-commerce-kernel-boundary.md): module
`pricing` **không module nào import**, và nó không có route nào. Nó chỉ
được dựng trong `app.go` để gieo dữ liệu mẫu.

Tài liệu nói nó sở hữu `price_constraint` — *"khung giá ràng buộc seller"*.
Nhưng `marketplace`, nơi duyệt giá của Offer, KHÔNG import `pricing`:

```text
marketplace → catalog · inventory · product · seller
                                     (không có pricing)
```

Nên khung giá ấy hôm nay **không cưỡng chế gì**. Một nhà bán đặt giá ngoài
khung vẫn qua.

Đây là dạng lỗi hay gặp nhất của dự án, lần này ở mức BẢNG: một bảng có
mục đích ghi rõ trong tài liệu mà không ai đọc. Cùng họ với
`notification_preference` (tạo ở migration 000015, không dòng mã nào chạm,
xóa ở 000055) — khác ở chỗ `price_constraint` có lý do tồn tại thật.

**Đã quyết 01/10/2026 — [ADR-0023](../adr/0023-price-range-enforced-on-write.md):**
`marketplace` import `pricing` và chặn lúc GHI. `pricing` thành **KERNEL —
đường mua hàng**.

Ba đường đã cân, và vì sao chọn đường một:

```text
marketplace nhập pricing   ✓ CHỌN. Chặn ở thời điểm GHI: giá ngoài khung
                             bị từ chối, không bao giờ lên sàn
pricing nghe event offer.*   kernel không đổi, nhưng phát hiện MUỘN — và
                             còn cần đường xử lý vi phạm chưa ai dựng
ràng buộc tầng database      khung giá là CẤU HÌNH sửa lúc chạy, không
                             phải bất biến lược đồ; cần trigger
```

Lý do quyết định là quy tắc PH-41 đã rút ra cho dữ liệu tiền: *"phát hiện
xong thì SỬA được không?"* — giá sai lên sàn nghĩa là khách có thể đã mua ở
giá đó, và lúc ấy không có đường sửa nào ngoài hủy đơn hoặc chịu lỗ.

#### Đã làm

```text
marketplace/application  PriceFramePort + PriceOutOfFrameError (mang MÃ)
                         checkPriceFrame() gọi ở CreateOffer (bước 4)
                         và ở UpdatePrice
marketplace/module.go    Config.Pricing + priceFrameAdapter
internal/app + worker    nối ở CẢ HAI gốc ghép nối
internal/app            `pricing` vào `Modules` (test cần dựng khung giá)
docs/04-modules/pricing  Tầng: CHƯA XẾP ĐƯỢC → KERNEL — đường mua hàng
```

`ValidateSellerPrice` **không phải viết mới**: nó đã cài đủ, có test ở hai
tầng, và chú thích của nó từ tháng 8 nói đúng điều cần làm — *"Module
marketplace gọi TRƯỚC khi cho seller lưu offer"*. Nó chỉ chưa bao giờ có bên
gọi.

Thứ tự kiểm KHÔNG đổi: khung giá là **bước 4**, sau hàng rào chống hàng giả.
Bước 3 chặn nhiều hơn, rẻ hơn, và là rủi ro sống còn.

#### Kiểm chứng bằng cách phá

```text
bỏ `Pricing` khỏi nối dây   → cả hai bài đỏ (tái hiện hiện trạng cũ)
bỏ kiểm ở `UpdatePrice`     → bài thứ hai đỏ, bài đầu vẫn xanh
```

Phép thứ hai đáng ghi: `UpdatePrice` là đường vào vùng ngoài khung DỄ NHẤT —
tạo offer giá hợp lệ rồi sửa xuống. Kiểm một chỗ mà bỏ chỗ kia là hàng rào có
cửa sau, và chỉ bài test thứ hai phân biệt được.

#### Một phép phá đỏ vì lý do KHÁC, và cách sửa phép thử

Bài test đầu đỏ ở *"seller không được bán SKU: RESTRICTED_TO_DESIGNATED_SELLER"*
— SKU mẫu duy nhất có khung giá thuộc một thương hiệu HẠN CHẾ, nên bước 3 chặn
trước khi tới bước 4.

Thứ tự ấy ĐÚNG và không đổi. Bài test tự dựng SKU thương hiệu MỞ kèm khung
giá. Một phép thử đỏ vì lý do khác là một phép thử nói về chính nó chứ không
về thứ nó định kiểm.

---

### P3-80 — `apicheck` tầng 4: hình dạng phản hồi, và trường hợp thứ SÁU

Dạng lỗi hay gặp nhất của dự án này là *"nạp rồi vứt ở tầng DTO"* — dữ liệu
đã có trong tay, đặc tả đã khai, và tầng DTO không mang nó ra:

```text
P3-50  shipping_groups   đặc tả có từ đầu, DTO không có trường
P3-64  variants
P3-65  trường sửa được của sản phẩm
P3-69  lines             đợt đối soát không nói được nó GỒM GÌ
P3-73  shipping_method   thiếu ở CẢ HAI phía
```

Năm lần, tìm ra bằng tay, muộn. Bốn cái chỉ lộ ra khi có người mở giao diện
và thấy thiếu dữ liệu. Cả năm đi qua `types:check` mà CI vẫn xanh: phép kiểm
ấy so đặc tả với TypeScript sinh ra từ chính nó, không biết gì về Go.

#### Trường hợp thứ sáu, do chính tầng này tìm ra

Lượt chạy đầu tiên: **`CartItem.product_id`** khai trong đặc tả, `itemJSON`
không có.

Hậu quả nhìn thấy được: giỏ hàng **không có đường về trang sản phẩm**. Kiểm
`apps/storefront/src/app/cart/page.tsx` — không có `Link` nào từ một dòng
giỏ tới `/products/…`. Không phải ai quên, mà là không có mã để liên kết.

**Chưa sửa**, và lý do đáng ghi: nó không rẻ như bốn trường kia. Tầng HTTP
dựng `itemJSON` từ `domain.Item`, và mọi trường hiển thị của Item đều được
LƯU xuống `cart_item` (`product_name TEXT NOT NULL DEFAULT ''`). Thêm
`product_id` cho đúng khuôn ấy là thêm một cột, tức một migration — và một
migration không thuộc phạm vi của việc dựng một hàng rào.

Ba cách sửa:

```text
thêm cột cart_item.product_id   đúng khuôn các trường hiển thị khác;
                                tốn một migration
KHÔNG lưu, chỉ điền lúc đọc     rẻ, nhưng trường sẽ VẮNG ở những đường
                                không đồng bộ giỏ — một hợp đồng lúc có
                                lúc không còn tệ hơn không có
bỏ product_id khỏi đặc tả       thừa nhận giỏ không cần đường về sản phẩm.
                                Rẻ nhất, và sai với điều khách mong đợi
```

Trong lúc chờ quyết, `product_id` nằm ở `AllowMissing` kèm lý do — phần còn
lại của `CartItem` vẫn được gác.

#### Vì sao ghép cặp TAY

Thử ghép tự động theo ĐỘ KHỚP tên trường. Nó tìm đúng phần lớn, và đưa ra
những cặp sai hẳn:

```text
BrandRef  ↔ thuongHieuChoBanJSON   khớp 4 trường, hai thứ khác nhau
Cart      ↔ checkoutJSON           khớp 5, giỏ hàng ≠ phiên thanh toán
Shipment  ↔ sellerFulfillmentJSON           khớp 6, lô hàng ≠ đơn thực hiện
```

Một cặp đúng tên vẫn có thể sai theo chiều khác: `OrderSummary` được phục
vụ bởi `checkout.orderSummaryJSON`, KHÔNG phải struct nào trong module
`order` — nó là thứ trả về khi hoàn tất phiên thanh toán.

12 cặp ghi tay, mỗi cặp kiểm bằng mắt. 20 schema còn lại canh bằng chốt một
chiều: 13 thuộc Phase 2 (không có struct Go nào để ghép), số còn lại là
schema NHÚNG vào schema khác (`BrandRef`, `Image`, `ProductTag`) — gác chúng
cần một phép so lồng nhau, chưa làm.

#### Một lỗi trong phép đọc, tự bắt được

Bản đầu dùng máy trạng thái "đã vào object lồng" và **không bao giờ ra**,
nên `Checkout` chỉ đọc được 7 trong 12 thuộc tính. Phát hiện vì con số
không khớp phép đếm tay.

Luật thay thế đơn giản hơn và đúng: thuộc tính của schema là dòng ở thụt lề
ĐÚNG 4 trong khối `properties:` ở thụt lề 2. Thuộc tính lồng nằm ở thụt lề
≥ 6 nên tự bị loại. `TestDTONestedPropertiesDoNotCount` khóa cả hai chiều lại.

#### Kiểm chứng bằng cách phá

```text
bỏ `lines` khỏi settlementJSON      "đặc tả khai lines mà struct Go KHÔNG có"
thêm trường ngoài hợp đồng           "Go trả bi_mat mà đặc tả KHÔNG khai"
AllowMissing khai sai (Go ĐÃ trả)    "xóa dòng ấy đi"
thêm schema mới không ghép cặp       "21 schema chưa gác, vượt chốt 20"
```

12 bài test dựng dự án giả, cộng bài chạy trên repo thật.

#### Và một lỗi tôi lặp lại trong cùng một ngày

Thêm tầng mới làm vỡ bốn bài test cũ, vì dự án giả không có
`api/components/schemas.yaml`. Đúng lỗi đã mắc vài giờ trước với R6 của
`archcheck` (dự án giả không có `docs/04-modules/`).

Sửa ở `duAn` — nơi dựng dự án giả — chứ không ở từng bài: thêm tầng thứ năm
sau này sẽ lại làm mọi bài cũ vỡ vì cùng một lý do.

---

### P3-81 — chuỗi quy công đứt ở giữa, và phép thử của ADR-0021

[ADR-0021](../adr/0021-commerce-kernel-boundary.md) trả lời *"xây Affiliate
phải sửa Core bao nhiêu?"* bằng một dự đoán. Chặng 1 của phép thử biến nó
thành số đo.

#### Hai đầu có, giữa không

Hạ tầng quy công đã tồn tại ở cả hai đầu từ tháng 8:

```text
cart_item.source_content_id        migration 000009
cart_item.source_creator_id        migration 000009, CÓ index
order_line.attributed_creator_id   migration 000008, CÓ index
order_line.creator_commission_rate migration 000008
order.PlaceOrderLineInput.AttributedCreatorID   đã có sẵn trường
```

`checkout.domain.Line` không mang trường quy công. Nên khi phiên thanh toán
dựng đơn, thông tin creator **biến mất ở chính giữa** — và mọi cột, mọi
index nói trên chưa bao giờ có dữ liệu khác rỗng.

Dạng lỗi hay gặp nhất của dự án, lần này trải dài qua ba module và hai
migration cách nhau một số thứ tự. Không ai thấy vì không có gì để thấy:
không lỗi, không log, chỉ những cột rỗng.

`RestoreLine` của checkout cũng không gán ba trường mới lúc tôi thêm chúng —
tức chuỗi sẽ đứt lần thứ hai ở phép đọc-lại nếu không để ý. Đó là lý do dự
án có hai bài canh "không trường nào biến mất khi lưu rồi đọc lại".

#### Số đo

```text
44 dòng mã · 1 module (checkout) · 1 migration (2 cột + 1 index)

KHÔNG sửa: cart · order · payment · marketplace · inventory · product
```

Khoản **một lần**: creator, livestream, campaign sau này dùng lại đúng chuỗi
ấy.

#### Kernel chỉ CHỞ hai cái mã

`TestKernelKhongTraCreator` dùng một mã creator KHÔNG tồn tại và đòi request
thành công. Ngày nào kernel đi tra mã ấy, bài test đỏ — tín hiệu đúng, vì
lúc ấy kernel đã biết về creator commerce và ranh giới ADR-0021 bị phá.

#### Một cột suýt thêm vào mà không ai ghi

Bản đầu của migration 000057 thêm cả `creator_commission_rate` vào
`checkout_line`, cho cân với `commission_rate` của nhà bán ngay bên trên.

Bỏ đi: affiliate.md mục 7 đã quyết bảng `attribution` của CHÍNH NÓ đóng
băng tỷ lệ (`commission_rate INT NOT NULL -- ĐÓNG BĂNG`). Hai cột cho cùng
một con số tiền là hai nguồn để lệch nhau, và cột ở kernel sẽ không ai ghi.

Suýt tự tạo ra đúng dạng lỗi đang đi sửa.

#### Kiểm chứng bằng cách phá

```text
bỏ nối giỏ→phiên   "checkout_line mang nguồn quy công: mong 1, nhận 0"
bỏ nối phiên→đơn   "order_line nhận quy công: mong 1, nhận 0"
```

Bài test đi qua HTTP, bốn module, ba tầng lưu trữ — gọi thẳng service sẽ bỏ
qua đúng chỗ đã đứt.

#### Chặng 2 — ĐÃ LÀM, 27/09/2026

Module `affiliate` thật: hai bảng (`attribution`, `commission_record`), ba
bên nhận event, kho lưu trữ postgres, mặt công khai một hàm.

**Số đo: 7 dòng core bắt buộc, không phải 0.**

```text
order/public.go   import order/domain
                  OrderLineView.AttributedCreatorID string
                  const ( … )                    ← 2 dòng bao
                  LineStatusActive
                  AdjustmentPromotion
order/module.go   gán trường ấy từ l.AttributedCreatorID()
```

Cộng 5 hằng số bày thêm cho đủ bộ (`LineStatusCancelled`,
`LineStatusReturned`, `AdjustmentTax/Shipping/Commission`) = 12 dòng thực
thêm.

**Vì sao khác 0.** `order_line.attributed_creator_id` có từ migration 000008
và chặng 1 đã chở dữ liệu vào nó — nhưng KHÔNG mặt đọc nào bày nó ra. Chặng 1
sửa nửa đường GHI và để lại nửa đường ĐỌC. Đúng dạng lỗi "nạp rồi vứt ở tầng
DTO", lần thứ BẢY.

Và bốn hằng số kia là chuỗi quyết định TIỀN (`"ACTIVE"`, `"PROMOTION"`) mà
mặt công khai chưa từng bày ra — `checkout/adapters.go` đã gõ tay
`"PROMOTION"` từ trước, tức nó đã có hai nguồn trước khi affiliate ra đời.

Con số 7 KHÔNG phản chứng ADR-0021: điều ADR khẳng định là chiều phụ thuộc,
và chiều ấy giữ nguyên — affiliate đọc order, order không biết affiliate.
Bảy dòng là giá của việc BÀY RA dữ liệu kernel đã có, không phải giá của
việc dạy kernel về hoa hồng.

#### Kiểm chứng bằng cách phá — năm phép, đều đỏ đúng chỗ

```text
nghe checkout.completed thay order.paid  → "đơn CHƯA trả tiền đã có 1 bản
   (kèm MaxEventVersion 9)                  quy công, cần 0"
OrderLineView.AttributedCreatorID = ""   → "0 bản quy công, cần 1"
CommissionBase bỏ vòng trừ giảm giá  → 6 bài đỏ
CommissionBase bỏ phép kẹp về 0      → TestBaseClampsToZero đỏ
UnlockByOrder(orderID, "")               → "hoa hồng của nhà bán CHƯA giao
                                            xong đã AVAILABLE"
```

Phép thứ ba đáng ghi riêng: nó ĐỎ KHÔNG ĐƯỢC ở lần chạy đầu — hàm
`CommissionBase` chưa có bài nào gác, dù nó là phép tính quyết định số
tiền trả creator. Sáu bài ở `tien_goc_test.go` được viết SAU khi phép phá
cho thấy hàng rào không tồn tại.

Phép thứ nhất cũng đáng ghi: lần thử đầu chỉ đổi `EventTypes()`, và bài test
đỏ vì *"không tìm thấy đơn thực hiện"* — một lý do KHÁC. Nguyên nhân là hàng
rào phiên bản của ADR-0016: bên nhận không khai `MaxEventVersion` làm
dispatcher HOÃN event cho TẤT CẢ, nên fulfillment không tách đơn. Phải khai
thêm phiên bản 9 mới chạm được vào điều cần kiểm. Một phép phá đỏ vì lý do
khác là một phép phá CHƯA chứng minh gì.

---

### P3-82 — ĐÃ LÀM 29/10/2026 — hai hằng số dùng chung tiền tố `evt`

`ids.PrefixEmailToken` và `ids.PrefixEvent` đều là `"evt"`. Nghĩa là một mã
token xác minh email và một mã domain event không phân biệt được bằng tiền
tố — thứ mà mọi `ids.Parse` trong hệ thống dựa vào.

**Lý do hoãn trước đây là một tiền đề SAI.** Mục này từng ghi: "sửa nó cần
migration dữ liệu: đổi tiền tố nghĩa là mọi mã đã phát ra không parse được
nữa". Đọc lại đường xác minh thì không phải:

```go
// identity/infrastructure/postgres/email_token.go:47
FROM email_verification_token WHERE token_hash = $1
```

Liên kết gửi cho khách mang **token thô**, và tra cứu đi theo `token_hash`.
Cột `id` chỉ là khoá chính nội bộ: không xuất hiện trong liên kết nào, và
không có khoá ngoại nào trỏ tới (kiểm bằng `pg_constraint` với
`contype='f'`: 0 hàng). Đổi nó không làm hỏng một liên kết đã gửi nào.

Việc nằm chờ một tháng vì một câu phỏng đoán không ai kiểm lại. Bài học
không phải "đừng hoãn" mà là: **lý do hoãn cũng phải đo được**, cùng chuẩn
với lý do làm. Một dòng "cần migration dữ liệu" nghe hợp lý đủ để không ai
hỏi lại.

`emt` cho email token, `evt` giữ nguyên cho event: bảng token nhỏ (4 hàng
trên môi trường phát triển, hạn dùng ngắn), còn `event_outbox.event_id` có
16.061 hàng.

**Đã làm** (migration 000064): `UPDATE` tiền tố 4 hàng, đổi `CHECK` từ
`evt\_%` sang `emt\_%`, đổi hằng số Go, và **sổ `duplicateWithReason` của
`ids_test.go` nay RỖNG** — `TestIDPrefixesAreUnique` không còn ngoại lệ nào.
---

### P3-83 — ĐÃ LÀM 01/10/2026 — `order_line.creator_commission_rate`: cột tỷ lệ TIỀN ở kernel mà không ai ghi

Kiểm trên database phát triển, 27/09/2026:

```text
order_line: 3298 dòng · creator_commission_rate <> 0: 0
```

Cột có từ migration 000008, có đường đi đủ ở Go (`PlaceOrderLineInput` →
`domain.Line` → store → `RestoreLine`), và **không bên gọi nào truyền giá trị
khác 0**. `checkout/adapters.go` chỉ truyền `AttributedCreatorID`.

Từ 27/09 nó còn là một nguồn sự thật THỨ HAI: `attribution.commission_rate`
của module affiliate đóng băng tỷ lệ thật. Hai cột cho cùng một con số tiền là
hai chỗ để lệch — và ADR-0021 nói rõ phần kinh tế thuộc extension, kernel chỉ
chở định danh.

**Đã bỏ** ở migration 000059 cùng trường tương ứng trong `domain.Line`,
`PlaceOrderLineInput`, `application.PlaceOrderLineInput`, store và
`module.go`. Không cần đường di cư dữ liệu — cột rỗng ở mọi dòng. Migration
`down` trả lại cột theo ĐÚNG định nghĩa cũ của 000008, nên lùi rồi tiến lại
cho cùng lược đồ.

Một dấu hiệu nữa cho thấy nó chưa bao giờ chạy: **không một bài test nào**
trong cả repo nhắc tới `CreatorCommissionRate`.

Lưu ý: bản đầu của migration 000057 từng THÊM `creator_commission_rate` vào
`checkout_line` cho cân với nhà bán; nó bị bỏ trước khi áp dụng, đúng vì lý do
này. Cột ở `order_line` là phiên bản cũ hơn của cùng một sai lầm.

---

### P3-84 — ĐÃ LÀM 01/10/2026 — `attribution.content_id` luôn rỗng: chuỗi nội dung dừng ở `checkout_line`

```text
cart_item.source_content_id       migration 000009  ✓
checkout_line.source_content_id   migration 000057  ✓
order_line                        KHÔNG có cột nội dung
attribution.content_id            luôn ''
```

Quy công theo CREATOR chạy đủ. Quy công theo NỘI DUNG thì không — nên câu hỏi
*"video nào bán được hàng"* chưa trả lời được, dù `cart_item` đã ghi
`source_content_id` từ tháng 8.

Ba đường đã cân:

| Đường | Giá | Vấn đề |
|---|---|---|
| **thêm `attributed_content_id` vào `order_line`** | **1 migration + ~6 dòng kernel** | **✓ ĐÃ CHỌN 01/10/2026** |
| affiliate tự có bảng `click` rồi tra nội dung từ đó | 1 bảng + module `creator` | cần Phase 2, và dữ liệu không tạo ngược được |
| `checkout` phát nội dung trong `checkout.completed`, affiliate tự lưu | 1 trường event + tăng phiên bản | ADR-0016 bắt 8 bên nhận khai lại |

**Đã quyết 01/10/2026:** thêm `attributed_content_id` vào `order_line`.

Lý do: [ADR-0022](../adr/0022-microkernel-stable-kernel.md) cho phép kernel
**CHỞ ĐỊNH DANH**. Một mã nội dung là đúng loại ấy — kernel không tra nó,
không biết nội dung là gì, cùng khuôn với `attributed_creator_id` đã có.
Không phải "kernel chở thêm một khái niệm của extension" như bản ghi trước
lo; nó là **một tham chiếu nữa**, và quy tắc đã cho phép.

Đường 2 là đường ADR-0021 ưa về nguyên tắc, nhưng nó chờ Phase 2 — và dữ liệu
nội dung **không tạo ngược được**: không ghi hôm nay thì Phase 3 khởi động với
lịch sử trống, đúng lý do `search.no_result` được ghi từ MVP.

#### Đã làm

```text
migration 000060      order_line.attributed_content_id + chỉ mục một phần
order/domain/line.go   trường + 2 params + getter (NewLine và RestoreLine)
order/public.go        PlaceOrderLineInput + OrderLineView
order/module.go        phân giải mã + bày ra ở view
order/store            INSERT $14 + SELECT
checkout/application   PlaceOrderLine.AttributedContentID
checkout/adapters.go   chở từ `l.SourceContentID()`
affiliate/adapters.go  đọc vào `OrderLine.ContentID`
affiliate/application  truyền vào `NewAttributionParams.ContentID`
```

Khoảng BẢY dòng mã ở kernel, đúng loại ADR-0022 cho phép (kernel CHỞ ĐỊNH
DANH) — nên nó KHÔNG đổi con số "7 dòng" của chặng 2 ADR-0021: đó là một
khoản sửa riêng, với lý do riêng, cho một tính năng riêng.

#### Hai quyết định nhỏ trong lúc làm

**Mã nội dung phân giải RIÊNG, không nằm trong khối `if` của creator.** Một
dòng có thể có nội dung mà không có creator — ví dụ nội dung do nền tảng tự
sản xuất. Gộp vào khối ấy sẽ lặng lẽ bỏ mã nội dung trong đúng trường hợp đó.

**Mã nội dung SAI định dạng thì bỏ qua, không chặn quy công.** Quy công cho
creator là việc chính; một mã nội dung rác không đáng để mất nó. Nhưng ghi
vào bản quy công thì phải hợp lệ — bảng không có `CHECK` định dạng cho cột
ấy, nên hàng rào duy nhất là ở tầng application.

#### Kiểm chứng bằng cách phá

```text
checkout không chở nội dung sang order  → CẢ HAI bài đỏ (hiện trạng cũ)
adapter affiliate đánh rơi nội dung     → chỉ bài CHẶNG CUỐI đỏ
```

Phép thứ hai cho thấy hai bài **bổ sung nhau chứ không trùng**:
`TestNguonQuyCongDiTuGioToiDon` (chặng 4, kiểm `order_line`) vẫn XANH, chỉ
`TestHoaHongCreatorDiHetChuoi` (kiểm `attribution`) đỏ. Một bản cài chở đúng
tới `order_line` mà đánh rơi ở adapter chỉ lộ ra ở bài sau.

---

### P3-85 — ĐÃ LÀM 01/10/2026 — hủy TỪNG PHẦN để hoa hồng creator mắc ở `PENDING` vĩnh viễn

`affiliate.ReverseOnOrderCancelled` nghe `order.cancelled`, và event ấy chỉ phát từ
`CancelWithReason` — tức hủy CẢ đơn.

Đường hủy TỪNG PHẦN thật sự chạy như sau, và nó không đi qua chỗ nào affiliate
nghe được:

```text
đơn thực hiện của MỘT nhà bán bị hủy
  → fulfillment phát `fulfillment.cancelled`  (mang sku_id + quantity)
  → order.RecalculateStatus → status = PARTIALLY_CANCELLED
  → order_line.status vẫn ACTIVE
  → KHÔNG phát `order.cancelled`
```

Hai điều đáng ghi, đã kiểm trên mã:

- `Order.CancelLine` — hàm duy nhất đặt `order_line.status = CANCELLED` —
  **không bên gọi nào ngoài domain**. Nó tồn tại và chưa bao giờ chạy. Trạng
  thái `PARTIALLY_CANCELLED` thì có đường tới, nhưng qua `RecalculateStatus`,
  và đường đó không chạm tới dòng hàng.
- Nên hậu quả cho affiliate KHÔNG phải trả tiền sai. Đơn thực hiện bị hủy
  không bao giờ phát `fulfillment_order.completed`, nên khoản hoa hồng của
  dòng ấy đứng ở `PENDING` **mãi mãi**: không đảo, không mở khóa. Một dòng rác
  trong bảng tiền, và nó im lặng.

`affiliate.ReverseByOrder` hiện đảo theo `order_id`, tức đảo CẢ đơn — dùng nó cho
hủy từng phần sẽ đảo luôn hoa hồng của nhà bán vẫn đang giao.

#### Đã làm

```text
fulfillment.cancelled  →  v2, mỗi dòng mang thêm `order_line_id`
CancelledLine          →  thêm OrderLineID (FOLine đã có sẵn)
inventory              →  khai MaxEventVersion = 2 (KHÔNG dùng trường mới)
affiliate              →  bên nhận thứ TƯ: dao_khi_huy_don_thuc_hien
Service.ReverseByOrderLines →  đảo theo TẬP dòng đơn
Repo.ByOrderLines       →  đọc hoa hồng theo `order_line_id = ANY($1)`
```

`order_line_id` KHÔNG dùng `omitempty`: một trường biến mất khi rỗng buộc
bên nhận phân biệt "không có khóa" với "rỗng", và hai cách hiện cho cùng một
sự thật là chỗ để đọc sai.

**Đơn thực hiện CŨ không có mã dòng** (`FOLine.OrderLineID` chỉ được điền từ
migration 000024). Bên nhận ghi log CẢNH BÁO rồi trả `nil`, không trả lỗi:
thử lại không làm dữ liệu cũ có thêm mã dòng, nên trả lỗi chỉ đẩy event vào
dead letter.

**Lý do đảo nêu rõ đơn thực hiện nào** — `"đơn thực hiện FC-FO-000123 bị
hủy"`, không phải `"đơn bị hủy"`. Lúc đối soát, câu thứ hai không tra ra được
chuyện đã xảy ra.

#### Kiểm chứng bằng cách phá

```text
bỏ đăng ký bên nhận mới       → "nhà bán hủy mà hoa hồng vẫn PENDING"
                                 (tái hiện ĐÚNG lỗi gốc)
dùng ReverseByOrder(order_id)     → "hoa hồng của nhà bán VẪN ĐANG GIAO đã
                                 thành REVERSED"
bỏ order_line_id khỏi payload → như phép 1
```

Phép thứ hai là phép quan trọng: nửa đầu của bài test xanh ở cả hai bản cài,
và chỉ khẳng định "dòng của nhà bán còn lại KHÔNG được chạm" mới phân biệt
được chúng.

#### Còn lại cho module `returns`

Hoàn hàng từng dòng có đúng cùng vấn đề. `order_line_id` nay đã có trên
`fulfillment.cancelled`, nên khi `returns` cần đảo theo dòng thì nó dùng lại
chính khóa ấy — đừng thêm event thứ hai cho cùng một sự thật.

---

### P3-86 — bộ bên nhận của test tích hợp thiếu ba cái, và chỉ một cái có lý do

`internal/app/api_ledger_test.go` có `dangKyBenNhan` — "bộ bên nhận chuẩn,
dùng chung cho mọi bài test cần phát event, **để không có bài nào chạy với
bộ bên nhận khác production**".

So với `cmd/worker/main.go`, nó thiếu ba:

| Thiếu | Lý do |
|---|---|
| `supplychain.NewSignalHandler` | ĐÃ ghi trong chú thích: `supplychain` không nằm trong `Modules` của `internal/app` |
| `payment.NewCarrierCostHandler` | hợp lý: nó cần một nguồn GIÁ, nên `api_shipping_cost_test.go` tự đăng ký kèm giá cố định |
| `inventory.NewReleaseHandler` | **không lý do nào** |

Cái thứ ba là **đường RA của kho**. Hệ quả: tới 01/10/2026 mọi bài test lớp
này chạy với một hệ thống không có đường ra của kho, nên lỗi mà
`order/events.go` mô tả kèm lần kiểm chứng bằng đơn thật — *"đặt 5 món rồi
hủy, tồn kho đứng nguyên 15 khả dụng / 5 cam kết. Không lỗi, không log."* —
không bài nào ở đây bắt được.

#### Tìm ra bằng một phép phá KHÔNG đỏ

Đang kiểm P3-85, tôi bỏ `MaxEventVersion` của
`inventory.release_on_fulfillment_cancelled` để xem hàng rào phiên bản
ADR-0016 có gác thật không. Bài test **xanh**. Lý do không phải hàng rào
hỏng — mà là bên nhận ấy chưa bao giờ chạy ở lớp test.

**Một phép phá không đỏ nói về PHÉP THỬ, không chỉ về mã.** Ở đây nó chỉ ra
một khoảng trống lớn hơn thứ đang kiểm.

#### Đã làm 01/10/2026

Thêm `inventory.NewReleaseHandler` vào bộ chuẩn (dùng `sellerOwner` đã có ở
`internal/app/stock.go` — hai interface `OwnerResolver` cùng chữ ký).

Và thêm `TestHuyDonThucHienThiTraHangVeKho` để bên nhận ấy có bài gác: một
bên nhận được đăng ký mà không bài nào đi qua chỉ là nửa bản sửa.

Bài đó đo **cả hai** con số, và khẳng định tổng GIỮ NGUYÊN:

```text
cam kết   phải GIẢM   — không thì hàng bị giữ cho đơn không còn tồn tại
khả dụng  phải TĂNG   — không thì hàng có thật mà hệ thống không bán được
tổng      phải BẰNG   — nhả hàng là CHUYỂN trạng thái, không tạo thêm hàng
```

Khẳng định thứ ba là khẳng định dễ bỏ qua nhất và nguy hiểm nhất khi thiếu:
một bản cài cộng vào khả dụng mà quên trừ cam kết sẽ xanh ở hai điều đầu, và
hệ quả là tồn kho tự nhân lên — nền tảng bán thứ không có.

Sau khi thêm, phép phá ban đầu đỏ đúng chỗ.

#### Việc còn lại

`supplychain` vẫn ngoài `Modules`. Chú thích đã ghi, nhưng "đã ghi" không
phải "đã gác": tín hiệu nhu cầu của nó không có bài test tích hợp nào. Cần
một phép so DANH SÁCH tự động giữa `cmd/worker` và `dangKyBenNhan` — đúng
khuôn `cmd/eventcheck` đang làm cho event.

---

### P3-87 — hướng microkernel: tài liệu và danh sách đóng băng nói ngược nhau

`docs/README.md` có `ARCHITECTURE FREEZE` với dòng `✗ module mới`.
[ADR-0021](../adr/0021-commerce-kernel-boundary.md) thì lấy việc DỰNG module
mới (`affiliate`) làm phép thử nghiệm thu.

Một người đọc tài liệu rồi đi dựng extension gặp một lệnh cấm; một người đọc
ADR-0021 rồi làm đúng thế thì được khen. Mâu thuẫn ấy quyết định câu trả lời
cho mọi yêu cầu tính năng sắp tới, nên nó không phải chuyện nhỏ.

#### Đã làm 01/10/2026 — ADR-0022

```text
✗ module mới            →   ✗ module KERNEL mới
                            ✓ module EXTENSION mới (có điều kiện)
✗ plugin system         →   GIỮ NGUYÊN
```

Giữ `✗ plugin system` vì microkernel ở đây là cách PHÂN TẦNG, không phải cơ
chế nạp mã lúc chạy: không `Registry`, không vòng đời module — ADR-0021 đã từ
chối cả hai.

Tài liệu đã sửa:

```text
docs/adr/0022-…                   MỚI — quyết định và lý do
docs/03-architecture/microkernel.md  MỚI — bảng tra đầy đủ
docs/README.md                    sơ đồ một hình · danh sách đóng băng
                                  · con số lạc hậu
docs/03-architecture/architecture.md       §1.1 hai trục phân chia
docs/03-architecture/modular-monolith.md   §1.1 đóng gói vs phân tầng
docs/03-architecture/dependency-rules.md   §4.1 + §9 R10
docs/04-modules/*.md (28 file)    hàng `**Tầng (microkernel)**`
docs/04-modules/README.md         hai trục KHÔNG mâu thuẫn
```

#### Con số lạc hậu đã sửa trong README

```text                       trước            sau (đo 01/10/2026)
module có tầng HTTP           3/17             14/20
thao tác API cài đặt          10/71            89/100
số ADR                        11               22
```

#### Và R10 — vì một quy tắc không ai cưỡng chế là quy tắc sẽ bị phá

Tài liệu khai "kernel không import extension", nên phải có hàng rào. R5 chặn
phụ thuộc VÒNG nhưng không chặn `checkout → notification`: đồ thị ấy vẫn là
DAG.

**Bản đầu của R10 SAI, theo cách đáng ghi.** Nó suy tập extension bằng bao
đóng từ `checkout` — cái gì ngoài bao đóng là extension. Phép phá đầu tiên
cho thấy nó vô dụng: thêm `checkout → notification` thì `notification` vào
bao đóng, tức thành kernel, tức công cụ báo `OK`.

> Một quy tắc suy ra ranh giới TỪ thứ nó đang gác thì không gác được gì.

**Bản thứ hai vẫn còn một lỗi.** Phép phá "dựng module mới chưa phân loại"
không đỏ: tập module lấy từ `c.imports`, nên một module chỉ có `public.go`
không import gì thì vô hình — đúng lúc quy tắc cần kêu nhất. Chuyển sang
`c.pkgFiles`.

**Bản thứ ba tạo ra một nguồn sự thật THỨ HAI:** ba sổ trong
`cmd/archcheck/microkernel.go` *và* hàng `Tầng (microkernel)` trong tài liệu
module. Đúng dạng lỗi dự án này gác ở mọi chỗ khác. Bỏ sổ, đọc tài liệu —
cùng khuôn R6.

Bản cuối:

```text
R10a   tài liệu khai EXTENSION mà có bên import  → ĐỎ
R10c   tài liệu khai KERNEL mà module nằm ngoài đường mua hàng VÀ
       không ai import → đó là hình dạng extension, phân loại đã cũ
LỖI    tài liệu thiếu hàng tầng, hoặc ghi giá trị lạ
```

Sổ Go duy nhất còn lại: `crossCuttingCapabilities` cho `identity` và `customer` —
chỗ DUY NHẤT R10 dựa vào phán đoán. Thiếu một dòng ở đó thì R10c đỏ với
chính module ấy.

Tám bài test ở `cmd/archcheck/integration_test.go`, và `TestSelfCheck` đổi
sang `moiChecker` để R10 chạy trong `go test` chứ không chỉ khi gọi tay.

#### Việc còn lại

`pricing` vẫn CHƯA XẾP ĐƯỢC (P3-79). R10 không kết luận gì về nó — xếp sai
còn tệ hơn để trống, vì một module gán nhãn "kernel" sẽ được người sau tin là
ổn định.

---

### P3-88 — `NeedsReview` của khung giá chưa đi đâu

[ADR-0023](../adr/0023-price-range-enforced-on-write.md) nối
`pricing.ValidateSellerPrice` vào `marketplace`, và nó trả BA kết quả:

```text
Allowed = false    → CHẶN. Đã cài.
Allowed = true
  NeedsReview      → giá VẪN hợp lệ mà cần người xem lại
  bình thường      → đi qua
```

Nhánh giữa hiện **không đi đâu**: `checkPriceFrame` đọc cờ rồi bỏ. Giá lệch xa
giá tham chiếu (ngưỡng `suspicious_below_bp`, mặc định 5000 = 50%) thường là
lỗi nhập liệu — gõ thiếu một số 0 — nhưng cũng có thể là hàng thanh lý thật,
nên chặn thẳng sẽ cản việc bán hàng hợp lệ.

Đây là khoảng trống **ĐÃ BIẾT**, ghi ra ngay trong mã (`_ = needsReview` kèm
chú thích) chứ không để lặng. Dựng hàng đợi rà soát bây giờ là dựng thứ chưa
có người dùng — đúng lỗi ADR-0023 vừa sửa.

Việc cần làm khi có người vận hành thật: một hàng đợi `offer cần rà soát` +
màn hình admin. Cùng lúc với P3-89 (màn hình đợt đối soát), vì cả hai là màn
hình vận hành tiền.

---

### P3-89 — ĐÃ LÀM 01/10/2026 — khép vòng đời đợt đối soát: ai được ký chi

`Settlement.Confirm` và `Settlement.MarkPaid` khai ra mà không lời gọi nào, nên
mọi đợt nằm `DRAFT` **vĩnh viễn** — nhà bán không bao giờ được chi.

**Quyết định: HAI BƯỚC, có người ký, quyền riêng.**

```text
DRAFT  ──Confirm──►  CONFIRMED  ──MarkPaid──►  PAID
         người ký                  người ký
         quyền `settlement:approve`
```

Ba lựa chọn đã cân:

| Đường | Vì sao không chọn |
|---|---|
| **hai bước, người ký, quyền riêng** | **✓ CHỌN** |
| tự động `CONFIRMED`, chỉ việc TRẢ cần người | không ai soát con số trước khi nó thành cam kết với nhà bán |
| xóa hai hàm, dựng lại khi có quy trình | thừa nhận đường tiền ra cho nhà bán chưa tồn tại |

Lý do: **tiền RỜI nền tảng thì phải có người chịu trách nhiệm**, và vết kiểm
toán là thứ không tạo ngược được. Quyền `settlement:approve` tách khỏi quyền
admin thường — ai xem được báo cáo không có nghĩa là ký được chi.

#### Đã làm

```text
migration 000061   settlement.confirmed_by / paid_by + HAI ràng buộc CHECK
domain             Confirm(signedBy, now) · MarkPaid(signedBy, now)
                   ErrMissingSigner
store              SaveWithAudit — trạng thái và vết kiểm toán CÙNG giao dịch
application        ConfirmSettlement · MarkSettlementPaid
audit              RecordSettlementSigned, Action tách hai bước
platform/audit     ResourceSettlement = "SETTLEMENT" (+ enum đặc tả)
interfaces/http    hai endpoint + translateSettlement
đặc tả             settlement_confirm · settlement_mark_paid
                   Settlement += confirmed_at/by, paid_at/by
nối dây            cùng chuỗi middleware với điều chỉnh sổ cái
```

#### "Quyền riêng" trong một hệ phân quyền theo VAI TRÒ

Quyết định nói *"quyền `settlement:approve` tách khỏi quyền admin thường"*.
Dự án này KHÔNG có hệ quyền chi tiết theo chuỗi — nó phân quyền theo VAI TRÒ,
và danh sách đóng băng cấm dựng thêm cơ chế tổng quát.

Nên "quyền riêng" được dịch thành: hai endpoint này đòi `ADMIN` hoặc
`OPS_FINANCE` — hai vai trò duy nhất trong nhóm nhân viên mà
`Role.RequiresTwoFactor()` trả true. `OPS_SUPPORT`, `OPS_MERCHANDISING`,
`OPS_WAREHOUSE` KHÔNG tới được, và `TestChiVaiTroTaiChinhKyDuocDoiSoat` gác
cả ba.

Nếu sau này cần tách *xem báo cáo tài chính* khỏi *ký chi*, đó là một vai trò
mới (`OPS_PAYOUT`), không phải một hệ quyền mới — và lúc ấy cần một ADR vì nó
đổi mô hình phân quyền.

#### Người ký lưu TRÊN đợt, không chỉ trong `audit_log`

Hai nguồn này KHÔNG phải hai nguồn sự thật:

```text
audit_log   ghi SỰ KIỆN     ai gọi API nào, lúc nào, vì sao
settlement  ghi TRẠNG THÁI  đợt này do ai ký
```

Câu "ai ký đợt này" xuất hiện trên màn hình chi tiết đợt, trong báo cáo đối
soát, và trong tranh chấp với nhà bán. Bắt mọi bên đọc đi JOIN `audit_log`
theo chuỗi mã là biến một thuộc tính thành một truy vấn.

#### Nhà bán thấy MỐC, không thấy NGƯỜI

`toSettlementJSON` (mặt nhà bán) điền `confirmed_at`/`paid_at` và để trống
`confirmed_by`/`paid_by`; `addSigner` điền chúng cho mặt admin.

Hai mốc là hai câu nhà bán hỏi nhiều nhất về một đợt. Nhân viên nào bấm nút
là việc nội bộ, và định danh nhân viên lọt ra ngoài là một rò rỉ không cần
thiết.

Một hàm BỌC thay vì một tham số cờ: cờ sẽ lan vào mọi chỗ gọi và sớm muộn có
chỗ truyền sai.

#### Nguyên tắc BỐN MẮT — chưa cài, và đó là lựa chọn

Người xác nhận hiện được phép đánh dấu đã trả. Bốn mắt là hàng rào đúng cho
tổ chức có từ hai người vận hành tài chính, nhưng nó chặn hẳn đường chi trả
của một đội một người.

Thêm nó là MỘT dòng trong `MarkPaid`, và dòng ấy được ghi sẵn trong chú
thích của hàm. Việc KHÔNG cài nó là một lựa chọn đọc được, không phải một chỗ
bị quên.

#### Kiểm chứng bằng cách phá — năm phép

```text
bỏ hàng rào trạng thái ở MarkPaid  → "nhảy bước phải 409, nhận 200"
người ký lấy từ thân thay vì token      → 401 "Không xác định được người ký"
mặt nhà bán rò rỉ confirmed_by          → "định danh nhân viên không nên
                                           rời phạm vi quản trị"
audit ghi RỜI, ngoài giao dịch          → 500 (ghi vết ngoài tx bị từ chối)
UPDATE tay đặt PAID không người ký      → database TỪ CHỐI
                                           (settlement_paid_needs_signer)
```

Phép thứ hai lần đầu **không đỏ** — vì bản phá không BIÊN DỊCH được
(`declared and not used: ac`), nên `go test` dừng ở lỗi build và lưới grep
thấy trống. Đúng cái bẫy đã ghi: một lỗi biên dịch giả dạng "hàng rào thủng".
Phá lại cho biên dịch được thì nó đỏ đúng chỗ.

#### Và HAI hàng rào sẵn có đã bắt bản sửa này

```text
apicheck     3 vi phạm — hai endpoint ngoài đặc tả, và bốn trường DTO
             Go trả mà đặc tả không khai
coverage     TestMoiDuongCanQuyenDeuDuocKiem + …DeuCoTrongMaTran:
             đường cần quyền phải có trong danh sách kiểm phân quyền
             VÀ thuộc một nhóm của ma trận quyền
```

Cả hai đỏ TRƯỚC khi tôi kịp quên — đó là thứ một bộ hàng rào tốt làm được:
nó không chờ người nhớ.

#### Màn hình admin — ĐÃ LÀM cùng ngày

Hai endpoint ký mà không màn hình nào gọi vẫn là hai endpoint không ai gọi —
đúng dạng lỗi vừa sửa, chỉ dịch lên một tầng. Nên màn hình làm ngay sau.

```text
GET /api/v1/admin/settlements   endpoint liệt kê, CHƯA có trước đó
api-client                      listSettlements · confirmSettlement
                                markSettlementPaid
apps/admin/settlements/page.tsx trang, lọc theo trạng thái, hai nút
components/shell.tsx            mục menu, CHỈ OPS_FINANCE + ADMIN
lib/status.ts                   settlementTone — DRAFT là `warning`
unit/settlement-signing.spec.ts        6 bài
```

**`GET` cần một chuỗi middleware RIÊNG.** Chuỗi của hai nút có
`RequireIdempotencyKey`, mà middleware ấy chỉ áp cho POST/PATCH — nhưng dùng
chung chuỗi nghĩa là mọi lần đọc danh sách cũng đi qua nó.

**`DRAFT` là `warning`, không phải `neutral`.** `DRAFT` nghe như "bản nháp" —
một thứ chưa cần ai nhìn. Với đợt đối soát nó nghĩa là **nhà bán chưa được
chi**. Sắc thái trung tính làm nó lẫn vào danh sách.

**Nút chốt MỜ khi `net ≤ 0`.** `Confirm` từ chối trường hợp ấy; để nút sáng
rồi trả lỗi là bắt người vận hành học quy tắc bằng cách gặp lỗi — trên màn
hình tiền.

**`PAID` không có nút nào.** Một nút không làm gì là một nút người dùng sẽ
bấm rồi không hiểu vì sao im lặng.

#### Hợp đồng chặn một trường tôi định bịa

Trang cần `seller_id` để hiện gian hàng. `Settlement` KHÔNG khai nó — mặt
nhà bán không cần (họ chỉ thấy đợt của mình), nên nó chưa bao giờ có.

`tsc` đỏ ngay: *"Property 'seller_id' does not exist"*. Giao diện không bịa
được một trường hợp đồng không có — thêm vào đặc tả VÀ vào DTO Go, rồi sinh
lại kiểu.

Một hình dạng dùng chung với một trường dư (nhà bán nhận `seller_id` của
chính mình) ít tệ hơn hai hình dạng cho cùng một tài nguyên: hai hình dạng là
hai chỗ phải cùng đúng mỗi lần đổi.

#### Và chốt một chiều của apicheck bắt enum mới

Thêm `status` vào tham số lọc đẩy số enum chưa gác từ 63 lên 64, vượt chốt.
Ghép cặp nó với `domain.SettlementStatus` — và ghép CẢ HAI chỗ (tham số lọc
và `Settlement/properties/status`) chứ không chỉ một: tham số lọc khai một
trạng thái mà miền không có là một ô lọc không bao giờ ra kết quả.

#### Ba phép phá ranh giới bảo mật của danh sách

```text
trạng thái lạ trả MỌI đợt        → "trả 1 đợt, cần 0"
admin dùng hàm kho của nhà bán   → "quản trị không thấy đợt nào"
route nới cho SELLER_OWNER       → "nhà bán gọi được đường quản trị: 200"
```

Phép thứ hai là lý do backend có HAI hàm kho (`BySeller` /
`ByStatus`) chứ không một hàm với `sellerID` rỗng: một chỗ quên
truyền token sẽ trả dữ liệu mọi gian hàng, và chỗ quên ấy không trông giống
lỗi.

#### Việc còn lại

P3-88 (hàng đợi rà soát cho `NeedsReview` của khung giá) dùng lại đúng khung
quyền và khuôn trang này.

---

### P3-90 — ĐÃ LÀM 01/10/2026 — `supplychain` vào `Modules` của `internal/app`

Phần còn lại của P3-86. `supplychain` không nằm trong `Modules`, nên bộ bên
nhận của test tích hợp thiếu `supplychain.NewSignalHandler` — **tín hiệu nhu
cầu cho sản xuất không có bài test nào đi qua**.

Đây là miễn trừ duy nhất còn lại của `eventcheck` R4 mà không phải lý do kỹ
thuật. (`payment.NewCarrierCostHandler` có lý do thật: nó cần một nguồn
GIÁ, nên `api_shipping_cost_test.go` tự đăng ký kèm giá cố định.)

**Quyết định: thêm vào `Modules`.**

Lý do: khoảng trống này đúng cùng dạng đã làm `inventory.NewReleaseHandler`
lọt nhiều tháng — một bên nhận không chạy ở lớp test thì không bài nào bắt
được lỗi của nó, và nó chỉ lộ ra khi một phép phá KHÔNG đỏ.

#### Đã làm

```text
internal/app/app.go      dựng supplychainModule + vào struct Modules
api_ledger_test.go       bus.Subscribe(supplychain.NewSignalHandler(...))
receiver_sets.go           bỏ dòng supplychain khỏi `receiversOnlyInWorker`
api_demand_signal_test.go   HAI bài mới
```

Thứ tự: nối dây TRƯỚC, bỏ sổ SAU.

#### Hai bài cũ về tín hiệu kiểm OUTBOX, không kiểm `demand_signal`

Trước khi viết bài mới tôi kiểm xem đường ấy đã có ai gác chưa.
`TestBamTimLanHaiKhongPhatTinHieuMoi` và `TestXinTraHangPhatTinHieuKemLyDo`
đều đọc `event_outbox` — chúng khẳng định event được **PHÁT**, không khẳng
định có ai **TIÊU THỤ** nó. Phía tiêu thụ chưa có bài nào.

Đó là một phân biệt dễ trượt: hai bài xanh ở một bảng có dữ liệu, và bảng ấy
là bảng của bên phát.

#### Hai bài mới, và vì sao bài thứ hai đo SỐ LƯỢNG

```text
TestThemGioThiGhiTinHieuNhuCau   ADD_TO_CART tăng ĐÚNG 1
TestDatDonThiGhiTinHieuORDER     ORDER của đúng đơn ấy, và TỔNG SỐ LƯỢNG
```

Lập kế hoạch sản xuất cần biết **BAO NHIÊU**, không chỉ "có nhu cầu". Một bản
cài ghi đủ dòng mà bỏ số lượng sẽ xanh ở phép đếm, và Phase 3 khởi động với
một bảng đầy dòng vô dụng.

`demand_signal` KHÔNG có `reference_id`: cặp truy vết của nó là
`(source_type, source_id)`, vì tham chiếu của nó vượt module nên không có
khóa ngoại nào để đặt tên theo.

#### Kiểm chứng bằng cách phá

```text
bỏ đăng ký bên nhận      → "tín hiệu ADD_TO_CART: 0 → 0" (hiện trạng cũ)
handler ghi Quantity: 1  → "tổng số lượng = 1, cần 2"
```

#### Và một dòng chú thích đã làm hiện trạng sống lâu hơn

Sổ `receiversOnlyInWorker` từng miễn trừ `supplychain.NewSignalHandler` với lý do
*"module không nằm trong `Modules` của internal/app"*. Lý do ấy là một **HIỆN
TRẠNG**, không phải một ràng buộc — và một dòng miễn trừ mô tả hiện trạng
biến một việc phải làm thành một đặc điểm đã được giải thích.

Dòng còn lại trong sổ nêu một ràng buộc KỸ THUẬT thật
(`ChiPhiVanChuyen` cần nguồn giá). Đó là khác biệt đáng giữ khi viết một sổ
miễn trừ.

---

### P3-91 — ĐÃ LÀM 30/10/2026 — khép đổi tên ở tầng DB, và hàng rào thứ năm

Ba migration (000063/64/65) và một hàng rào mới. Xem
[naming-conventions.md](../03-architecture/naming-conventions.md) mục 5 cho chi
tiết; ở đây là phần đáng ghi vào backlog.

**Phép rà lược đồ nói 000062 chưa xong: 28 tên.** PostgreSQL không đổi tên
RÀNG BUỘC khi đổi tên bảng hay cột, và hệ quả nằm trong THÔNG BÁO LỖI — vi
phạm NOT NULL trên `ops_config.key` báo `ops_config_khoa_not_null`, một cột
không còn tồn tại. `size_observation` còn 14 ràng buộc mang tên bảng cũ.

**Ba thứ là DỮ LIỆU, không phải định danh**, và cả ba đều cần `UPDATE`:
giá trị enum (`size_observation.outcome`), tiền tố mã
(`email_verification_token.id`, tức P3-82), và **tên handler**. Cái thứ ba
đáng sợ nhất: `Handler.Name()` là khoá idempotency trong `event_processed`
(42.362 hàng), nên đổi ở Go mà không đổi dữ liệu thì một event phát lại sẽ
được xử lý LẠI — bút toán hai lần, lượt dùng mã trừ hai lần.

**Lý do HOÃN cũng phải đo được.** P3-82 nằm chờ một tháng vì mục ấy ghi "đổi
tiền tố nghĩa là mọi mã đã phát ra không parse được nữa". Đọc lại thì liên
kết xác minh mang TOKEN THÔ, tra cứu đi theo `token_hash`, và 0 khoá ngoại
trỏ tới cột `id`. Việc mất mười phút. Một dòng "cần migration dữ liệu" nghe
hợp lý đủ để không ai hỏi lại — cùng dạng với mục 8, nhưng ở phía ngược:
không phải trường không ai điền, mà là **lý do không ai kiểm**.

**Hàng rào thứ năm: `testdb` kiểm khuôn đã migrate chưa.** Makefile đã ghi
quy ước từ đầu — `test-db: ## … và sau mỗi migration mới` — mà không ai gác.
Tôi vi phạm đúng quy ước mình đọc, và cách nó hỏng là dạng tệ nhất:

```text
--- FAIL: TestASellerBornePromotionRecordsTheRightBearer
    sổ cái trừ nhà bán 0 đ, cần 49000
```

Không một chữ nào về migration, vì lỗi handler im lặng (`drain()` ghi vào
`event_outbox.last_error` rồi đi tiếp). Phải `git stash` chạy lại ở HEAD mới
biết là do mình chứ không phải một bài test chập chờn.

`internal/platform/testdb/template.go` đứng TRƯỚC phép sao khuôn và in đúng
lệnh phải chạy. Đặt ở `testdb` chứ không ở `make check`, cùng lý do với hàng
rào "không chạy test trên database máy chủ": quy ước trong Makefile chỉ bảo
vệ người đi qua Makefile.

CI không gặp lỗi này — nó áp migration mỗi lần chạy. Nên đây là hàng rào cho
VÒNG LẶP CỤC BỘ, loại hàng rào dự án chưa có cái nào.

**Phép phá:** bỏ nhánh so phiên bản → `TestATemplateBehindOnDiskIsRejected`
đỏ. Cho `highestMigration` trả 0 (hàng rào tự TẮT, nhánh im lặng nguy hiểm
nhất) → hai bài đỏ, một nói thẳng *"hàng rào khuôn đang TẮT"*.

**Còn lại sau lượt này:** `cmd/deadcol` — tự động hoá bước 5 của mục 8 thành
hàng rào thứ sáu. Chạy tay một lần ra 76 cột một-giá-trị trên dữ liệu phát
triển; phần lớn là hằng số cố ý (`currency=VND`, `ship_country_code=VN`) nên
công cụ cần sổ gác kèm lý do. Việc thật đã thấy: `event_log.ip_hash` và
`user_agent` rỗng trên 27.560 hàng, `demand_signal.product_id` và
`category_id` rỗng trên 15.961, `fulfillment_order.stock_location_id` rỗng
trên 3.298, `notification_log.channel` chỉ có `EMAIL`.

---

### P3-92 — ĐÃ LÀM 30/10/2026 — `cmd/deadcol`: bước 5 của mục 8 nay chạy lại được

Mục 8 gọi bước 5 — *quét cột DB không bao giờ đổi giá trị* — là **rẻ nhất
trong cả năm bước, và nó bắt được thứ bốn bước kia bỏ sót**. Phép rà ấy được
chạy TAY đúng một lần, cho đúng một cột (`shipping_method`). Lệnh này biến nó
thành thứ chạy lại được, kèm hai sổ ghi tay.

**Ngưỡng 100 dòng, và con số ấy được ĐO chứ không chọn.** Đếm trên dữ liệu
phát triển:

```text
ngưỡng >=1      236 cột một-giá-trị
ngưỡng >=20      76
ngưỡng >=50      59
ngưỡng >=100     59
ngưỡng >=500     55
ngưỡng >=1000    55
```

Từ 50 trở lên đường cong PHẲNG, nên chọn 100 nghĩa là câu trả lời không phụ
thuộc vào con số đã chọn. Dưới 20 thì nó bị các bảng nhỏ chi phối.

**59 cột, và việc phân loại là phần có giá trị.** Ba nhóm trông giống hệt nhau
trước khi có người đọc:

```text
hằng số cố ý     currency=VND, ship_country_code=VN
đường THẤT BẠI   cancel_reason, failure_reason, dead_lettered_at —
                 rỗng nghĩa là KHÔNG CÓ GÌ HỎNG; nhiều giá trị là tin XẤU
không ai ghi     event_log.ip_hash · demand_signal.product_id ·
                 fulfillment_order.stock_location_id · …
```

Nhóm thứ hai là nhóm dễ xếp sai nhất: nó trông như "không ai ghi" nhưng một
ngày nó có giá trị thứ hai thì đó không phải tin tốt.

**Ca thứ 15 của mục 8, tìm ra ngay trong lượt dựng công cụ:**
`event_outbox.causation_id` rỗng trên 16.061 hàng. Cột có, trường
`Event.CausationID` có, câu INSERT ghi nó — và `Event.WithTrace` chỉ được gọi
trong test. Nên chuỗi event gom được theo `correlation_id` mà không xếp được
thành CÂY: không trả lời được *"event nào sinh ra event này"*.

**Ca thứ 16:** `metric_snapshot.granularity` chỉ có `DAY`. `HOUR` và `MONTH`
khai trong enum, có `Truncate`/`Next`, có trong CHECK của migration 000019 —
và chỉ `cmd/worker` ghi chỉ số, với `GranularityDay` ghim cứng. Không xem được
đột biến trong ngày, và báo cáo tháng phải cộng 30 bản ghi ngày lúc đọc.

**Phép phá, sáu lần.** Trên lệnh: bỏ một dòng sổ → cột quay lại "chưa quyết";
dòng sổ trỏ cột không tồn tại → đỏ; dòng sổ cho cột đã có nhiều giá trị → đỏ.
Trên ba bài test: khóa gõ sai `event_log_ip_hash` → đỏ; một cột nằm cả hai sổ
→ đỏ; `columnExists` trả rỗng (bài test tự TẮT) → đỏ với câu *"bài này đang
KHÔNG kiểm gì"*.

Phép phá cuối quan trọng nhất: một bài test đọc lược đồ sẽ XANH khi lược đồ
rỗng, nên nó cần một câu khẳng định đứng đúng ở chỗ ấy.

---

### P3-93 — ĐÃ LÀM 30/10/2026 — ca 15 và 16 của mục 8: hai bên gọi còn thiếu

P3-92 TÌM RA hai ca; mục này SỬA chúng. Cả hai cùng một hình dạng — đường đi
có đủ mọi mảnh **trừ bên gọi** — nên cả hai đều không làm gì đỏ.

**Ca 15 — `causation_id` rỗng trên 16.061 hàng.**

Cơ chế đã có sẵn và đúng; thiếu đúng một chỗ nối. `correlation_id` được điền
tự động vì `PublishTx` lấy nó từ ngữ cảnh, và `dispatcher` đặt nó vào ngữ
cảnh của handler trước khi gọi. `causation_id` có cùng cột, cùng câu INSERT,
cùng trường Go — nhưng không ai đặt nó vào ngữ cảnh, và `Event.WithTrace`
chỉ được gọi trong test.

Sửa bằng cách soi gương cơ chế đang chạy:

```go
hctx := withCausation(
    withCorrelation(withTx(ctx, sp), e.CorrelationID), e.ID.String())
```

**Hai trường, hai việc KHÁC nhau** — và đây là lý do không thể dùng một
trường cho cả hai:

```text
correlation_id  GOM     — mọi event của một chuỗi nghiệp vụ mang CÙNG giá trị
causation_id    XẾP     — mỗi event trỏ về event CHA, nên dựng được CÂY
```

**KHÔNG có bước dự phòng thứ hai, cố ý.** `correlation_id` rơi về
`RequestIDFromContext` khi ngữ cảnh rỗng; `causation_id` thì không. Event
phát ngoài mọi handler là GỐC cây, và rỗng là câu trả lời đúng cho "cha của
nó là event nào". Điền mã request vào đó là trỏ sang một thứ KHÔNG PHẢI
event, và khi ấy cây vừa dựng được vừa sai.

Phép phá xác nhận đúng chỗ này: thêm bước rơi về `RequestIDFromContext` làm
bài test đỏ với `causation_id = "req_01J9X…", cần RỖNG`.

**Ca 16 — `granularity` chỉ có `DAY` trên 153 hàng.**

`ComputeMetrics` hoàn toàn không phụ thuộc mức: nó cắt tròn bằng `Truncate`,
dựng khoảng bằng `Next`, rồi upsert. CHECK của migration 000019 cho phép cả
ba mức. Thiếu đúng bên gọi: `cmd/worker` ghim `GranularityDay`.

Nay có hai job, và nhịp của chúng khác nhau vì CHI PHÍ khác nhau:

```text
giờ + ngày   5 phút   4 khoảng/lượt, mỗi khoảng quét <= 1 ngày event
tháng        1 giờ    2 khoảng/lượt, mỗi khoảng quét <= 31 ngày event
```

Gộp tháng vào nhịp 5 phút nghĩa là mỗi giờ quét 12 lần qua cả tháng để thấy
một con số nhúc nhích vài nghìn đồng.

**Cái bẫy lùi tháng, và nó im lặng hoàn toàn.** Cách viết hiển nhiên nhất là
`now.AddDate(0, -1, 0)`. Vào ngày 31/3 nó cho ra **3/3** — Go chuẩn hóa
"31/2" thành ngày đó — và cắt tròn lại về **1/3**, tức ĐÚNG tháng đang mở.
Hệ quả: tháng 2 không được tính lại trong ba ngày cuối tháng 3, job vẫn
xanh, và không có lỗi nào để lần ra. Phải cắt tròn TRƯỚC rồi mới lùi.

Phép phá cho đúng con số ấy: `tháng trước = 2026-03-01, cần 2026-02-01`.

**Hàng rào là một phép ĐỐI CHIẾU hai danh sách, không phải một bài test giá
trị.** `TestEveryGranularityInTheSchemaHasAJobWritingIt` đọc danh sách mức mà
DATABASE cho phép — từ CHECK trong migration, nguồn sự thật — rồi đòi mỗi
mức phải có một job truyền nó vào. Thêm một mức mà quên bên gọi sẽ đỏ.

Một danh sách viết tay cạnh bài test sẽ thiếu đúng giá trị vừa được thêm, và
khi đó bài test xanh trong khi hàng rào đã thủng. Vì vậy `monthWindows` mang
theo cả `granularity` dù chỉ có một giá trị: để bài test đọc được job truyền
gì thay vì phải đoán.

### Đổi MÃ không đổi DỮ LIỆU — dòng sổ `deadcol` là PHIẾU CHỜ XÁC NHẬN

Sửa xong hai ca, phản xạ đầu tiên là xóa hai dòng khỏi `knownEmpty`. Làm vậy
thì `make deadcol` ĐỎ, với lý do SAI: *"phải QUYẾT"* — đã quyết rồi.

Vì `deadcol` đo **dữ liệu**, và dữ liệu đã ghi không đổi khi mã đổi. 16.061
hàng outbox cũ vẫn rỗng causation; 153 hàng chỉ số cũ vẫn mang `DAY`. Giá
trị thứ hai chỉ xuất hiện khi tiến trình chạy bản mới ghi hàng mới.

Nên hai dòng ấy **ở lại**, với lý do viết lại thành "dữ liệu CŨ không …,
bên gọi nay có — xem `withCausation` / `metricWindows`". Và khi dữ liệu đuổi
kịp, chính công cụ này sẽ đòi xóa chúng bằng lớp vi phạm thứ hai:

```text
SỔ `knownEmpty` còn dòng cho metric_snapshot.granularity
mà cột ấy NAY ĐÃ CÓ nhiều giá trị — xóa đi
```

Nói cách khác: dòng sổ là một phiếu chờ xác nhận, và hàng rào tự đòi lại
phiếu. Không cần ai nhớ.

Đây là hình dạng chung của MỌI công cụ đo dữ liệu, không riêng `deadcol`:
giữa lúc sửa mã và lúc phép đo đồng ý có một khoảng trễ, và khoảng ấy phải
được ghi ở đâu đó — nếu không, người tiếp theo sẽ đọc phép đo đỏ như một
hồi quy.

**Kiểm chứng:** `make check` xanh · `go test -count=1 ./...` exit 0 trên 68
gói, 1 SKIP có từ trước · `make deadcol` exit 0 (59 cột một-giá-trị, 30 + 29
đã khai) · ba bài mới trong `cmd/worker`, ba bài trong `eventbus` · năm phép
phá, mỗi phép đỏ đúng chỗ.

---

### P3-94 — ĐÃ LÀM 30/10/2026 — `cmd/vietident`: "XONG" thôi là lời nói

Mục 6 của `naming-conventions.md` ghi ngày 28/10: *"bộ lọc tiếng Việt trả về
RỖNG trên toàn repo, 7934 định danh"*. Đo lại ngày 30/10 bằng `go/ast`:
**453 định danh còn âm tiết tiếng Việt trên 43.378** — gấp 5,5 lần số định
danh mà lượt trước tưởng là đã đếm hết. Sáu tên là mã CHẠY THẬT, trong đó
`PaymentMethod.HopLe`, `EmailToken.Dung` và `SourceFee.Phi` nằm ở tầng
domain.

Chi tiết hai điểm mù và bốn cái bẫy: `naming-conventions.md` mục 7. Phần
thuộc backlog là **điều rút ra về hàng rào**, không phải về đổi tên:

**Một phép đo không có hàng rào thì chỉ là một câu nói.** Bốn lượt đổi tên
trước đều kết bằng một con số trong tài liệu. Con số trong tài liệu không
đỏ khi nó sai — nó chỉ nằm đó, và lượt sau đọc nó như sự thật. Hàng rào
thứ bảy đổi điều đó: `ratchet` nằm trong mã, `go test ./cmd/vietident/`
chạy trong `make check`.

**Bánh cóc phải đỏ ở CẢ HAI phía.** Đo cao hơn ngưỡng là có tên mới lọt
vào — ai cũng nghĩ tới. Đo THẤP hơn ngưỡng cũng phải đỏ, và đó mới là phía
quan trọng: một ngưỡng tụt lại sau số đo sẽ nhận bất cứ thứ gì nhỏ hơn nó,
tức là không gác gì nữa. Cùng điều này đúng cho hai ngưỡng của `apicheck`
(63 enum, 20 schema chưa gác) — chúng hiện CHỈ đỏ ở phía trên.

**Ngưỡng 0 không phải "hết bài toán", và giới hạn phải ghi cạnh con số.**
`allowed` chứa từ tiếng Anh trùng hình dạng âm tiết Việt. `ten` nằm trong
đó vì `TestTenBuyersRacing…`, nên một `ten` tiếng Việt MỚI sẽ không bị bắt.
Giới hạn ấy được ghi trong `allowlist.go` ngay cạnh `ratchet = 0`.

**Kiểm chứng:** `make check` xanh · `go test -count=1 ./...` exit 0 trên 69
gói · `archcheck`/`apicheck`/`eventcheck`/`deadcol` đều OK · `npm run
typecheck` xanh, 75 bài web · năm phép phá trên `vietident`, mỗi phép đỏ
đúng chỗ.

---

### P3-95 — ĐÃ LÀM 23/12/2026 — hạn đổi trả: máy chủ nói, đặc tả đặt nhầm chỗ, khách không thấy

`getOrder` trả `return_deadline` từ P3-31 (11/09), nhưng khách chưa từng
nhìn thấy nó:

```text
đặc tả     khai ở `Shipment` — thứ không endpoint nào trả
máy chủ    trả ở ĐƠN, ngoài hợp đồng
giao diện  kiểu sinh từ đặc tả không có trường ấy → không hiển thị
```

**Đã làm:** chuyển `return_deadline` sang `OrderDetail` và sửa ví dụ (ví dụ cũ
minh họa `shipments`, thứ `getOrder` không trả); trang đơn hàng nói *"Đổi trả
được đến …"* hoặc *"Đã hết hạn đổi trả từ …"*. Còn hạn hay không do
`can_return` của máy chủ quyết, không so với đồng hồ máy khách.

**Hàng rào:** `apicheck` nay gác `OrderDetail` ↔ `customerDetailJSON` và
`OrderDetailLine.status` ↔ `LineStatus`. Hai chốt giảm: schema chưa gác
20 → 19, enum chưa gác 63 → 62.

**Kiểm chứng:** `make check` xanh với Postgres thật · typecheck, 79 bài web và
build storefront xanh · năm phép phá đều đỏ. Chưa xem trên trình duyệt với
stack đang chạy.

Nút gửi yêu cầu trả hàng trên web: làm ở P3-99.

---

### P3-96 — ĐÃ LÀM 23/12/2026 — nhà bán hủy một gói: khách không trả được hàng, COD không được ghi thu

Tìm ra khi làm P3-95. Đơn hai nhà bán, một gói GIAO XONG, một gói HỦY:
`RecalculateStatus` chỉ cho `DELIVERED` khi `delivered == total`, mà `total`
đếm cả gói đã hủy.

```text
status=PARTIALLY_DELIVERED   deliveredAt=(rỗng)   dòng còn hiệu lực = tất cả
```

Hệ quả: khách không gửi được yêu cầu trả món đã nhận, COD của gói đã giao
không được ghi nhận, và khách trả trước không được hoàn phần không giao.

**Quyết định 23/12/2026:** hoàn tiền đơn trả trước do **quản trị viên duyệt**.

**Đã làm:**

- `fulfillment.progress_changed` v3 mang `order_line_ids`; `order` hủy đúng các
  dòng ấy rồi mới tính trạng thái và thu COD.
- `returns` từ chối dòng đã hủy (`409`).
- `order.line_cancelled` (mới): payment đảo doanh thu, trả khoản giảm giá và
  phí vận chuyển của gói không đi; khách đã trả thì mở `refund_request`.
- API và màn hình quản trị "Hoàn tiền khách". Migration `000066`.

**Kiểm chứng:** bài đầu-cuối COD (hủy trước và sau khi giao), trả trước (có và
không có mã giảm giá), mọi gói lần lượt bị hủy, event phát lại, hai người
duyệt cùng lúc. Chín phép phá đều đỏ — phép "không trả phí ship" ban đầu
XANH vì đơn thử được miễn phí ship; bài test nay đòi phí lớn hơn 0. Chưa xem
màn hình trên trình duyệt.

**Giới hạn:**

- Đơn ĐÃ kẹt trước bản này không tự gỡ: gói đã xong thì không phát tiến độ
  nữa.
- Bước ghi nhận đã chuyển tiền: làm ở P3-100.
- `tax_amount` của đơn giữ con số lúc đặt, chưa giảm theo phần bị hủy.

---

### P3-97 — ĐÃ LÀM 23/12/2026 — hủy đơn: tiền của khách không có đường về

Thấy khi làm P3-96. Ba thứ tự giữa HỦY và TRẢ TIỀN đều hở:

```text
trả tiền → hủy cả đơn        doanh thu không đảo, không yêu cầu hoàn
hủy cả đơn → tiền về         đã thu, đơn từ chối ghi nhận, chỉ còn một dòng log
nhà bán hủy gói → trả tiền   như trên, và gói còn lại bị khóa vĩnh viễn
```

**Đã làm:**

- Hủy cả đơn phát `order.line_cancelled` cho từng nhà bán: dùng lại nguyên
  đường đảo sổ và duyệt hoàn tiền của P3-96.
- Đơn trả trước chưa trả tiền giữ `PENDING_PAYMENT` khi một gói bị hủy.
- `MarkPaid` nhận tiền cho đơn trả trước đã hủy; đơn giữ `CANCELLED`.
- `order.paid` v2 ghi đủ số tiền đã về và mang khoản trả thừa.
- Đối soát hỏi mốc thu tiền thay vì trạng thái, nên không bỏ sót đơn đã hủy.

Mọi khoản hoàn vẫn do **quản trị viên duyệt**.

**Kiểm chứng:** bài đầu-cuối cho từng thứ tự trên, khách hủy và quản trị viên
hủy, COD và trả trước. Tám phép phá đều đỏ — phép "bỏ dồn phần dư" ban đầu
XANH vì chưa bài nào có khoản giảm chưa phân bổ xuống dòng.

**Giới hạn:**

- Khách trả tiền sau khi một gói bị hủy vẫn bị thu số tiền LÚC ĐẶT rồi chờ
  hoàn phần thừa. Khi nối cổng thanh toán thật thì nên cập nhật số tiền ở
  phiên của cổng.
- Đơn hủy trước bản này không tự sinh yêu cầu hoàn tiền.
- Ý định thanh toán của đơn đã hủy vẫn được đếm là "chờ thu quá hạn".

### P3-98 — ĐÃ LÀM 23/12/2026 — `notification_log.user_id` chứa hai loại mã

Thư đơn hàng ghi mã khách, thư xác minh email ghi mã tài khoản, vào cùng một
cột. Đo trên database phát triển: 58 dòng `cus_`, 4 dòng `usr_`. Tra lịch sử
thư của một người theo mã nào cũng thiếu một nửa.

**Vì sao không ai thấy:** `TestIDNamespacesDoNotOverlap` bắt được, nhưng chỉ
khi bài thư xác minh chạy TRƯỚC nó trong cùng database. Thứ tự mặc định thì
không; chạy `-shuffle` mới lộ.

**Đã làm:** migration 000067 đổi cột thành `customer_id` và quy dòng cũ về
đúng khách; `customer` tra mã khách theo tài khoản trước khi phát token. Tra
theo tài khoản chứ không theo email, vì lúc ấy email chưa được xác minh.

**Hàng rào nay tự đứng được:** bài trên tự dựng khách đăng ký, thư xác minh và
một lượt xem, không trông vào bài nào chạy trước. `event_log.session_id` khai
trong `declaredNamespace` là `vis` theo ADR-0020 — vẫn bị KIỂM, chỉ là không suy
từ tên cột: ghi mã giỏ hay mã phiên vào đó thì đỏ.

### P3-99 — ĐÃ LÀM 23/12/2026 — khách gửi yêu cầu trả hàng trên web, và bốn lỗi nó làm lộ

API `requestReturn` có từ lâu nhưng chưa màn hình nào gọi. Nối vào thì lộ ra:

```text
gửi lại cùng Idempotency-Key   tạo yêu cầu THỨ HAI
4 yêu cầu cùng lúc cho 2 món   cả 4 đều được nhận
quá hạn đổi trả                HTTP 500 "Đã có lỗi xảy ra"
trộn hàng hai nhà bán          HTTP 500
```

Hai lỗi đầu là tiền: mỗi yêu cầu thừa có thể thành một lần hoàn tiền thừa.
Ràng buộc UNIQUE ở migration 000033 tự nhận là chặn việc này nhưng không:
nó chỉ duy nhất TRONG một yêu cầu.

**Đã làm:**

- Trang đơn hàng: nút "Trả hàng trong gói này" theo từng gói, chọn món, số
  lượng, lý do; danh sách yêu cầu đã gửi. Khách vãng lai dùng được.
- Migration `000068`: khóa idempotency, duy nhất trong phạm vi một đơn. Gửi
  lại đúng nội dung thì nhận lại yêu cầu cũ, kể cả khi hạn vừa hết; khác nội
  dung thì `409 IDEMPOTENCY_KEY_REUSED`.
- Phép kiểm số lượng chuyển vào CÙNG giao dịch với phép ghi, khóa theo đơn.
- Quá hạn → `409 RETURN_WINDOW_EXPIRED`; trộn nhà bán → `400`.
- Đặc tả sửa theo máy chủ: phản hồi là `return`, có `X-Guest-Phone`, bỏ
  `photo_urls` và `instructions` vốn chưa bao giờ hoạt động.

**Kiểm chứng:** `make check` xanh với Postgres thật · 85 bài web, build ba app ·
Playwright trên stack thật: trả một phần rồi trả nốt, mất mạng rồi gửi lại.
Năm phép phá ở `returns` đều đỏ. Bài đồng thời ban đầu xanh nhờ may; nay nó
khóa bảng để dựng đúng thời điểm nguy hiểm.

**Giới hạn:**

- Chưa gửi được ảnh hàng lỗi.
- Yêu cầu trùng có từ trước bản này không tự gộp.

### P3-100 — ĐÃ LÀM 23/12/2026 — tiền rời nền tảng mà sổ cái không biết

Định làm bước cuối của P3-96 thì thấy cùng lỗ hổng ở đường trả nhà bán:

```text
đợt đối soát → PAID     chỉ đổi trạng thái, KHÔNG bút toán: số dư rút được
                        của nhà bán không giảm, tiền mặt nền tảng ghi dư
hoàn tiền → APPROVED    hết đường: khoản phải trả khách treo mãi
```

Cùng dạng với P3-71: một phép trừ chỉ có thật khi nó là bút toán.

**Đã làm:**

- `mark-paid` của đợt đối soát ghi `SELLER_AVAILABLE → PLATFORM_CASH` trong
  cùng giao dịch.
- Hoàn tiền có bước `APPROVED → PAID` (`markRefundPaid`, migration `000069`),
  ghi `CUSTOMER_REFUND_PAYABLE → PLATFORM_CASH`, lưu người ký và vết kiểm toán.
- Màn hình "Hoàn tiền khách": lọc "Chờ chuyển tiền" / "Đã chuyển", nút ghi nhận.

**Kiểm chứng:** `make check` xanh với Postgres thật · 86 bài web · bấm cả hai
bước trên trình duyệt với API thật · năm phép phá đều đỏ, gồm hai người bấm
cùng lúc.

**Giới hạn:**

- Đợt đã `PAID` TRƯỚC bản này không tự có bút toán; phải điều chỉnh tay.
  Database phát triển không có đợt nào như vậy.
- Tiền hoàn cho hàng TRẢ LẠI (`returns`): làm ở P3-101.
- `payment.RecordPayout` không ai gọi và trừ `SELLER_PAYABLE`, sai tài khoản so
  với đường đối soát. Đừng nối nó vào mà chưa sửa: nhà bán sẽ bị trừ hai lần.

### P3-101 — ĐÃ LÀM 23/12/2026 — hàng trả lại: "đã hoàn tiền" mà tiền chưa đi

Nhà bán nhận hàng xong thì sổ ghi `CUSTOMER_REFUND_PAYABLE` rồi dừng. Không
danh sách nào nói còn nợ khách nào, không bước nào ghi nhận đã chuyển — trong
khi khách và nhà bán đều thấy ngay "Đã hoàn tiền".

**Đã làm:**

- Nhận hàng trả lại mở luôn một `refund_request` (`source = RETURN`) trong cùng
  giao dịch với bút toán. Mở thẳng ở `APPROVED`: nghĩa vụ phát sinh khi nhà bán
  nhận hàng; bước CHUYỂN TIỀN vẫn cần `ADMIN` / `OPS_FINANCE` ký.
- Migration `000070` dựng lại yêu cầu cho các khoản đã ghi sổ từ trước.
- `ReturnRequest.refund_paid_at`: chỉ khi có mốc này, trang khách và trang nhà
  bán mới nói "Đã hoàn tiền".
- Trang quản trị gộp hai nguồn, mặc định mở "Cần xử lý".

**Kiểm chứng:** `make check` xanh với Postgres thật · 86 bài web, build ba app ·
bấm thử trang quản trị với API thật · migration lùi rồi lên trên bản sao có dữ
liệu cho lại đúng danh sách cũ · ba phép phá đều đỏ.

**Còn mở lúc đó:** nhận hàng hỏng ở giữa thì yêu cầu kẹt. Làm ở P3-102.

### P3-102 — ĐÃ LÀM 23/12/2026 — nhận hàng trả lại hỏng giữa chừng thì khách mất tiền

`ReceiveAndRefund` ghi trạng thái `RECEIVED`, nhập kho và ghi sổ ở các giao dịch
rời. Hỏng ở giữa thì yêu cầu kẹt ở `RECEIVED`, bấm lại bị từ chối, và khách
không được hoàn mà không ai hay.

**Đã làm:**

- Kho chống ghi trùng theo (SKU, yêu cầu trả hàng); sổ cái đã có sẵn. Gọi lại
  khi đang ở `RECEIVED` thì chạy tiếp, không ghi thứ gì hai lần.
- Worker quét 5 phút một lần, hoàn tất yêu cầu kẹt quá 2 phút. Cái nào vẫn hỏng
  không chặn cái khác, và job được tính là thất bại.
- Trang nhà bán có nút "Hoàn tất nhận hàng" khi yêu cầu còn dở, và thôi nói
  "tiền đi ngay ở bước này" — từ P3-101 tiền do nền tảng chuyển sau.
- Kiểm định một yêu cầu còn dở thì hoàn tất nhận hàng trước.

**Kiểm chứng:** database từ chối ghi thật ở từng bước (kho, sổ, trạng thái) rồi
bấm lại; bốn lượt chạy tiếp cùng lúc; tám phép phá đều đỏ.

**Còn mở lúc đó:** kiểm định hỏng giữa chừng để hàng kẹt. Làm ở P3-103.

### P3-103 — ĐÃ LÀM 23/12/2026 — kiểm định hàng trả lại: hàng nằm chết trong kho

Hai lỗi, cùng một hậu quả: hàng trả lại không bao giờ bán lại được.

- **Biểu mẫu kiểm định chưa từng hiện trên web.** Đặc tả quy ước `inspection`
  rỗng là chưa kiểm, API lại trả `PENDING`, nên trang nhà bán hiểu là đã kiểm và
  còn ghi "hỏng".
- **Hỏng giữa chừng thì kẹt.** Kết quả lưu trước, kho chuyển sau; bấm lại bị từ
  chối vì "đã kiểm rồi", và không gì tự tìm ra dòng ấy.

**Đã làm:**

- API trả rỗng cho dòng chưa kiểm, đúng đặc tả.
- `return_line.stock_moved_at` (migration `000071`): mốc hàng đã chuyển. Kho
  chống ghi trùng theo mã dòng trả hàng.
- Bấm lại với CÙNG kết quả thì chạy tiếp; kết quả khác bị từ chối. Worker tự
  hoàn tất dòng kẹt quá 2 phút, chung job với P3-102.
- Biểu mẫu chỉ hỏi những món chưa kiểm.

**Kiểm chứng:** database từ chối ghi thật ở lượt chuyển kho và lượt đánh dấu rồi
bấm lại; bấm lại cùng lúc với worker; tám phép phá máy chủ đều đỏ; bài trình
duyệt đi đủ duyệt → nhận → kiểm định.

**Giới hạn:** dòng kiểm TRƯỚC bản này được coi là đã chuyển. Nhật ký kho cũ không
ghi yêu cầu nào, nên không phân biệt được dòng kẹt; nếu có thì chỉnh bằng kiểm kê.

### P3-104 — ĐÃ LÀM 23/12/2026 — ba việc của khách mà không trang nào gọi

So hàm của `@fc/api-client` với mã các trang thì ra tám hàm không ai dùng. Ba
trong số đó là việc khách cần: nhập mã giảm giá, xem đơn của mình, lưu yêu thích.

**Đã làm:**

- Trang thanh toán có ô nhập / gỡ mã. Phiên trả thêm `coupon_code`.
- "Đơn hàng của tôi" cho khách đã đăng nhập, có phân trang; form tra cứu vẫn còn.
- Nút lưu / bỏ yêu thích ở trang sản phẩm; thêm `DELETE /me/wishlist/{product_id}`.

**Ba lỗi có sẵn, lộ ra khi nối màn hình:**

- Mọi mã bị từ chối đều trả 500 "Đã có lỗi xảy ra". Nay là 422
  `COUPON_NOT_APPLICABLE` kèm lý do.
- Mã miễn phí ship mất tác dụng khi khách chọn cách giao SAU khi nhập mã. Phiên
  nay nhớ quyền ấy (`coupon_free_shipping`, migration `000072`).
- `/dang-nhap?next=https://…` đưa khách sang trang lạ sau khi đăng nhập. Nay chỉ
  nhận đường dẫn trong cửa hàng.

**Kiểm chứng:** năm phép phá máy chủ đều đỏ; bốn bài trình duyệt mới; thử mã
giảm 10% và mã miễn phí ship trên trình duyệt với dữ liệu tạm.

**Còn mở:** chưa có cách TẠO mã giảm giá ngoài mã nguồn — module `promotion` có đủ
hàm mà không endpoint quản trị nào gọi. Chưa có nó thì ô nhập mã chưa có gì để nhập.

### P3-105 — ĐÃ LÀM 23/12/2026 — nhà bán được duyệt rồi vẫn không bán được

Hồ sơ dừng ở `APPROVED` mãi mãi: hàm xác minh ngân hàng và kích hoạt có sẵn trong
domain nhưng không endpoint nào gọi, và không ai cấp `SELLER_OWNER`. Lộ ra khi thử
quy trình production từ database trống.

**Đã làm:**

- Ba endpoint quản trị: xem số tài khoản, xác minh, kích hoạt; cả ba ghi nhật ký.
- Tài chính xác minh, bộ phận hàng hóa kích hoạt. Hồ sơ chỉ hiện bốn số cuối.
- Kích hoạt tự cấp `SELLER_OWNER` cho người nộp hồ sơ
  (`seller.applicant_user_id`, migration `000073`). Người đã có gian hàng khác bị
  từ chối, vì trang nhà bán chỉ dùng gian hàng đầu tiên.

**Hai lỗi có sẵn, lộ ra khi nối màn hình:**

- Trang quản trị thiếu nút chuyển hồ sơ mới sang chờ duyệt, nên hồ sơ `APPLIED`
  không duyệt được từ web.
- `OPS_FINANCE` đăng nhập xong kẹt ở "Đang chuyển…". Nay vào trang đối soát.

**Kiểm chứng:** mười phép phá đều đỏ; bài trình duyệt `seller-activation.spec.ts`
đi từ hồ sơ mới nộp tới lúc nhà bán vào được trang của mình.

**Còn mở:** chưa có trang web để nộp hồ sơ nhà bán; chưa từ chối được hồ sơ hay gỡ
đình chỉ; hồ sơ nộp trước migration 73 không ghi người nộp nên phải nộp lại.

### CORE-8 — ĐÃ LÀM 23/12/2026 — khách tới được mọi sản phẩm

Đặc tả khai `limit` và `cursor` cho `listProducts` từ đầu, máy chủ bỏ qua cả hai và
luôn trả 50 sản phẩm đầu. Không lỗi, không log: sản phẩm thứ 51 đơn giản là không
tồn tại với khách.

**Đã làm:**

- `listProducts` và `search` phân trang bằng mốc khóa, chung một bộ lọc. `limit` mặc
  định nay là 20 như đặc tả.
- Lọc danh mục cha gồm cả danh mục con. `GET /products/sizes` cho danh sách size đang
  có, nên bộ lọc không mời khách bấm vào chỗ trống.
- Cửa hàng: ô tìm kiếm ở mọi trang, lọc danh mục và size, "Xem thêm"; bấm Back thì
  danh sách còn nguyên. Trên điện thoại bộ lọc gập sau một nút.
- Tìm "%" hay "_" không còn khớp mọi sản phẩm.
- Tìm kiếm kèm bộ lọc KHÔNG ghi tín hiệu nhu cầu: lọc size ra rỗng không có nghĩa là
  sàn thiếu món ấy.

**Kiểm chứng:** 14 phép phá đều đỏ; 18 bài trình duyệt xanh trên 55 sản phẩm tạm.

**Còn mở:** tìm phải gõ đủ dấu; chưa sắp xếp, lọc giá, lọc còn hàng (MKT-2); danh sách
theo thứ tự đăng, cũ trước. Thẻ sản phẩm chưa hiện tên thương hiệu vì API chỉ trả mã.
Triển khai API trước web.

### CORE-7 — ĐÃ LÀM 23/12/2026 — gỡ, ngừng bán, nhập phân loại hàng loạt

Trước đây gặp một món hàng giả thì chỉ có cách đình chỉ cả nhà bán. Khi làm mới thấy
phần nặng hơn: giỏ hàng, buy box và trang sản phẩm KHÔNG hỏi trạng thái sản phẩm. Hàng
ngừng bán biến khỏi danh sách nhưng ai đã bỏ vào giỏ vẫn mua được.

**Đã làm:**

- Quản trị tìm theo tên, mã hay liên kết, gỡ kèm lý do, khôi phục. Nhà bán thấy lý do,
  không tự bật lại được, sửa rồi gửi duyệt lại được.
- Nhà bán tự ngừng bán và bán lại.
- Mọi nơi bán đều hỏi trạng thái sản phẩm; phiên thanh toán mở trước khi gỡ cũng bị
  chặn. Giỏ ghi "Không còn được bán", trước đây ghi nhầm là hết hàng.
- Khóa lạc quan trên sản phẩm (migration 74): trước đây lưu một bản cũ là ghi đè hết.
- Vá đường vòng: API từng cho thêm phân loại vào hàng đang bán mà không qua duyệt.
- Nhập phân loại từ CSV, tối đa 200 dòng, tất cả hoặc không gì.

**Kiểm chứng:** 21 phép phá đều đỏ; 28 bài trình duyệt xanh.

**Còn mở:** không gửi email báo nhà bán khi bị gỡ (chờ CORE-1); tệp nhập chưa gồm giá
và tồn kho; chưa có nút lưu trữ vĩnh viễn (NDD-6). Bản mã này cần migration 74 trước
khi khởi động.

### NDD — đối chiếu nguyên tắc không phá hủy dữ liệu (P18)

Hiện trạng và hệ quả từng mục: [non-destructive.md](../05-data/non-destructive.md) mục 7.

| Mã | Việc | Nên làm khi |
|---|---|---|
| NDD-1 | Ghi `audit_log` khi duyệt và từ chối sản phẩm, cùng giao dịch | Ngay, trước khi có nhà bán ngoài |
| NDD-2 | Ghi `audit_log` khi chuyển hồ sơ nhà bán sang chờ duyệt | Cùng CORE-6 |
| NDD-3 | Cấp và thu hồi vai trò bắt buộc kèm vết | Trước khi có trang quản lý nhân viên |
| NDD-4 | Lưu sản phẩm bằng cách cập nhật từng biến thể thay vì xóa rồi ghi lại | Trước khi cho sửa hay ngừng từng SKU |
| NDD-5 | Đường xử lý yêu cầu xóa dữ liệu cá nhân, gồm địa chỉ trong đơn | Trước khi mở bán rộng |
| NDD-6 | API và nút lưu trữ sản phẩm | Khi có nhu cầu |

---

## 6. FUTURE — không làm trong giai đoạn này

20 thao tác đã có đặc tả nhưng **không cài đặt bây giờ**. Đặc tả giữ
nguyên; chỉ hoãn phần cài đặt.

### Miền bị KHÓA trong phase Production Hardening

Không triển khai, kể cả khi "chỉ mất một buổi":

```text
Creator · Content platform · Social commerce · Live commerce
AI / advanced recommendation · Loyalty · Affiliate
Advanced supply-chain intelligence · Demand forecasting
```

**Vì sao viết ra thành danh sách thay vì tin vào kỷ luật:** mỗi miền mới
thêm một tập bất biến mới phải chứng minh, trong khi mục tiêu của phase
này là chứng minh tập bất biến ĐANG CÓ. Thêm miền lúc này làm đích lùi ra
xa đúng bằng tốc độ đang tiến tới nó.

`demand_signal` là NGOẠI LỆ đã có và được giữ: nó chỉ GHI tín hiệu, không
suy luận gì. Dự báo nhu cầu — phần suy luận — vẫn bị khóa.

### Phase 2 — Creator Commerce (12 operation)

```text
FUTURE — Phase 2
```

| Operation | Module chưa tồn tại |
|---|---|
| `applyAsCreator` · `getMyEarnings` · `getMyAnalytics` | `creator` |
| `listMyContent` · `createContent` · `publishContent` · `getContent` · `getOutfit` | `content` |
| `listMyAffiliateLinks` · `createAffiliateLink` | `affiliate` |
| `getFeed` | `content` / `recommendation` |
| ~~`requestReturn`~~ — ĐÃ LÀM, xem P3-99 | `returns` |

### Phase 2 — Chi trả tự động (1 operation)

```text
FUTURE — Phase 2
```

`executePayouts` — đặc tả nhận `settlement_ids`, nhưng **`settlement` chưa
có bảng nào trong 40 migration**. `docs/04-modules/payment.md` phân định:

```text
MVP      → Thanh toán một cổng, ledger đầy đủ, ĐỐI SOÁT THỦ CÔNG
Phase 2  → Đối soát tự động, PAYOUT TỰ ĐỘNG, hoàn tiền
```

Phát hiện khi triển khai nhóm finance. Sổ cái đã ghi được payout
(`RecordPayout`), thứ thiếu là khái niệm *kỳ đối soát* gom nhiều đơn lại —
đó mới là việc của Phase 2.

### Phase 2+ (1 operation)

```text
FUTURE — Phase 2+
```

`listProductReviews` — **không có module sở hữu** trong 17 module MVP.

### Phase 3 — Chuỗi cung ứng (2 operation)

```text
FUTURE — Phase 3
```

`createProductionOrder` · `listReplenishmentSuggestions` — module
`supply-chain` hiện chỉ ghi `demand_signal`, chưa có dự báo hay lập kế hoạch.

### Không có đặc tả, không làm

```text
FUTURE      Recommendation ML
FUTURE      Manufacturing Intelligence
FUTURE      Demand Forecasting
FUTURE      Live Commerce
FUTURE      Advanced Attribution
```

Những mục này **chưa có trong docs**. Muốn làm phải viết ADR trước, không tự
thiết kế thêm.

---

## 7. Quy tắc nhận việc mới

Trước khi viết dòng code nào, trả lời:

```text
Việc này làm được bằng kiến trúc hiện có không?

CÓ                  → implement
KHÔNG, thiếu một    → sửa tối thiểu, ghi lý do trong code
  trừu tượng nhỏ
KHÔNG, cần đổi      → viết ADR TRƯỚC
  kiến trúc
```

Nếu lý do chỉ là *"sau này có thể cần"*, *"OSS khác có"*, *"chuẩn hơn"* →
**không làm**.

Và:

> **Tính năng đã có trong docs → xây nó.
> Chưa có trong docs → không tự thiết kế thêm; đề xuất ADR khi thật sự cần.**

---

## 8. Trường không ai điền — dạng lỗi hay gặp nhất của dự án này

Chín lần trong khoảng một tháng, cùng một hình dạng: **một trường có trong
hợp đồng API, có cột trong DB, có phương thức domain — và không dòng mã nào
gán giá trị cho nó.**

| Trường | Mục | Hệ quả khi chưa sửa |
|---|---|---|
| `payment_method` | P3-9 | không biết đơn nào COD, không biết đơn nào chờ thu tiền |
| `TaxAmount` | PH-40 | thuế luôn bằng 0 trên mọi đơn |
| `email_verified_at` | P3-15 | không phân biệt được email đã xác minh |
| `sla_deadline` | P3-17 | không biết đơn nào trễ hạn bàn giao |
| `size_chart` | P3-22 | khách không thấy số đo — hoàn hàng vì sai size |
| `buy_box_offer` | P3-20 | khai ở `ProductDetail`, không bao giờ được trả |
| lượt dùng mã | — | `max_uses`, `max_uses_per_customer` và `max_budget` đều vô hiệu; một mã dùng được vô hạn lần bởi vô hạn người |
| `shipping_method` của đơn thực hiện | P3-36 | rỗng trên CẢ 3.207 đơn; bút toán chi phí hãng vận chuyển không bao giờ ghi được |
| `estimated_delivery_date` | P3-36 | trang theo dõi trả cho KHÁCH một `estimated_arrival` trống |
| `size_recommendation` | P3-50 | tham số được TRUYỀN VÀO hàm dựng response rồi không dùng — Go không báo tham số thừa |
| `shipping_groups` | P3-50 | khai trong đặc tả, không có trong mã; dữ liệu đã tính sẵn rồi bị vứt ở adapter |
| `purchase` (tên sự kiện) | P3-50 | được ĐỌC để tính tỷ lệ chuyển đổi, không ai GHI → chỉ số bằng 0 vĩnh viễn |
| `recipient` của thư đơn hàng | P3-51 | lấy từ `guest_email`, nên khách ĐÃ ĐĂNG KÝ không nhận được thư nào — cả thư xác nhận đơn lẫn thư báo giao |
| `Category.RequiresConsent()` | P3-54 | quy tắc pháp lý viết đúng, có test riêng, KHÔNG ai gọi — thư marketing đầu tiên sẽ đi thẳng ra ngoài |

**Hai cách kết thúc, và phải phân biệt.** Tám dòng là trường ĐÚNG mà
chưa nối dây → nối dây. `buy_box_offer` thì khác: buy box quyết theo SKU
(mỗi size là một cuộc cạnh tranh riêng), nên trường ở mức sản phẩm không
có nghĩa đúng — nó bị BỎ khỏi đặc tả. Không phải trường nào trống cũng
đáng điền; câu hỏi đầu tiên luôn là "giá trị đúng của nó là gì".

Năm trong bảy lần đi kèm một **phương thức domain không ai gọi**:
`Order.MarkPaid`, `Checkout.SetTax`, `User.VerifyEmail`,
`catalog.GetSizeChart`, `promotion.RecordUsage`. Chúng được viết đúng,
được test đúng, và không nằm trên đường đi nào cả.

`RecordUsage` là ca cực đoan nhất của dạng này: nó KHÔNG chỉ được viết
đúng, nó được viết CẨN THẬN — ghi hàng lượt rồi cộng dồn nguyên tử,
idempotent theo đơn, kèm chú thích giải thích vì sao thứ tự đó quan trọng
với outbox giao ít nhất một lần. Toàn bộ sự cẩn thận ấy nằm sau một hàm
không ai gọi. Đầu tư vào chất lượng của một đơn vị KHÔNG thay thế được
câu hỏi ai gọi nó.

### Vì sao test không bắt được

Vì test kiểm tra thứ nó gọi. Một use case không ai gọi vẫn có test xanh
của riêng nó; một trường không ai gán vẫn có DTO đúng đặc tả. Cả hai đầu
đều xanh, còn khoảng trống ở giữa thì không ai đứng.

Test kiểm tra SỰ CÓ MẶT của khóa JSON cũng không bắt được: `size_chart`
vắng mặt hợp lệ (`omitempty`) nên response vẫn hợp đặc tả. Test cũ liệt kê
tên trường và xanh suốt trong lúc khách không bao giờ thấy số đo.

### Cách phát hiện, theo thứ tự rẻ dần

```text
1. grep tên trường trong hợp đồng API → có ai GÁN nó không (không tính
   khai báo struct và tên cột)
2. grep phương thức domain → có ai GỌI ngoài chính test của nó không
3. đo trên dữ liệu THẬT: đếm bản ghi có giá trị khác rỗng/0
4. chạy hệ thống thật và đọc response — cách duy nhất bắt được cả bốn
   trường hợp trên
5. quét CỘT DB không bao giờ đổi giá trị: một cột chỉ có DUY NHẤT một giá
   trị trên hàng nghìn dòng thì hoặc là hằng số cố ý, hoặc là không ai ghi
```

**Bước 5 nay là `cmd/deadcol`** (P3-92). Nó quét mọi cột của mọi bảng cơ sở,
giữ lại cột có ĐÚNG MỘT giá trị phân biệt trên bảng đủ lớn, rồi đối chiếu với
hai sổ ghi tay:

```text
intentionallyConstant   hằng số CÓ CHỦ Ý, lý do nói vì sao không bao giờ
                        có giá trị thứ hai        (30 dòng)
knownEmpty              KHÔNG AI GHI, lý do nói HỆ QUẢ; chỉ được rút ngắn
                                                  (29 dòng)
```

Cột không nằm trong sổ nào → ĐỎ. Dòng sổ trỏ tới cột đã xóa, hoặc tới cột nay
đã có giá trị thứ hai → cũng ĐỎ. Chạy: `make deadcol`.

Nó KHÔNG ở trong `make check` vì nó đo trên DỮ LIỆU, và CI không có dữ liệu —
một database vừa migrate thì cả 741 cột đều rỗng. Phần gác được ở CI là ba bài
test của hai sổ: khóa đúng dạng `bảng.cột`, không cột nào nằm cả hai sổ, và
mọi khóa còn tồn tại trong lược đồ.

Bước 5 rẻ nhất trong cả năm, và nó bắt được thứ bốn bước kia bỏ sót:
`shipping_method` CÓ mặt trong câu `UPDATE` nên grep tìm thấy phép gán, có
mặt trong `SELECT` nên đọc lại được, có phương thức domain được gọi — chỉ
câu `INSERT` là thiếu. Nhìn ở bất kỳ một chỗ nào cũng thấy đúng. Chỉ dữ
liệu mới nói thật: 3.207 dòng, một giá trị duy nhất, rỗng.

Bước 3 đã một lần lật ngược kết luận: P3-15 ban đầu định gộp hồ sơ khách,
đo ra 0 hồ sơ khách vãng lai và 3150 đơn vãng lai, nên việc phải làm là
gộp ĐƠN.

Bước 4 bắt được lỗi mà cả bốn bước trên lẫn test xanh đều không: khi làm
P3-22, ba test đơn vị xanh và bản dựng thật vẫn trả 404 — vì máy chủ chạy
`storage=memory`. Chỉ khi chạy đúng `MODULES_STORAGE=postgres` trên dữ
liệu thật mới thấy được bảng size ra hay không ra.

Bước 2 chạy rộng thì bắt được thứ lớn hơn một trường: cũng phép grep ấy
cho thấy TÁM use case ghi của product không ai gọi — tức cả một mặt của
sản phẩm chưa có cửa vào. Xem P3-25.

**Bước 6, thêm sau P3-50 — ĐỐI CHIẾU HAI RESPONSE với nhau.** Năm bước
trên đều soi MỘT chỗ mỗi lần, nên chúng mù với dạng lỗi mà từng đầu đều
đúng và hai đầu không khớp nhau:

```text
GET /orders/{id}            → order_line_id:  "oln_…"
GET /orders/{id}/shipments  → order_line_ids: ["cln_…"]
```

Cả hai trường đều được gán, đều có dữ liệu, đều đúng kiểu. Phép ghép mà
chúng tồn tại để phục vụ khớp 0 dòng. Cùng hình dạng ấy lặp lại ở cột
`session_id` của `event_log`, nơi ba không gian mã nằm chung một cột và
không tập nào giao tập nào.

Dấu hiệu nhận ra: một trường ở response A chỉ có nghĩa khi ghép với
response B. Cách kiểm rẻ nhất là một bài test gọi CẢ HAI rồi giao nhau
hai tập mã — đúng những gì `TestKienGhepDuocVoiDongHang` làm.

**Bước 7, thêm sau P3-58 — CHẠY QUA ĐÚNG CÁI CỔNG KHÁCH ĐI QUA.** Sáu bước
trên đều soi phần mềm từ bên trong. Chúng mù với thứ hỏng ở tầng mà chỉ
trình duyệt thật mới đi qua:

```text
go test         httptest gọi thẳng handler          → không có preflight
Playwright e2e  cùng origin qua proxy Next.js       → CORS không áp dụng
log máy chủ     request bị chặn trước khi tới nơi   → SẠCH TRƠN
```

`X-Visit-Id` thiếu trong danh sách CORS làm CẢ cửa hàng trắng trang, trong
lúc năm phép kiểm cùng xanh và log máy chủ không có một dòng nào. Không
bước nào từ 1 tới 6 nhìn vào chỗ ấy, vì cả sáu đều giả định request đã tới
được máy chủ.

Cách rẻ nhất: mở trang bằng trình duyệt thật, từ một **origin khác**, và
đọc console. Ba mươi giây, và nó là ba mươi giây duy nhất bắt được dạng
này. Hàng rào thường trực thì nằm ở `cmd/apicheck` (tầng header) — xem
P3-58.

Quy tắc chung rút ra: **một phép kiểm chỉ bảo vệ được đoạn đường nó đi
qua.** Sáu bước đầu đi từ database ra tới handler. Khách thì đi từ trình
duyệt vào, và đoạn đầu con đường ấy tới hôm nay mới có người đi thử.

### Và một bước KHÔNG nên thêm: "thêm một chỉ số"

Bảy bước trên đều là cách PHÁT HIỆN. Với phần lớn dạng lỗi ở mục này, phát
hiện là thứ tốt nhất làm được — một trường không ai điền thì phải có người
nhìn ra nó.

Với dữ liệu TÀI CHÍNH thì không. PH-41 ban đầu định thêm một chỉ số canh sổ
cái lệch; lựa chọn ấy bị bỏ, vì sổ cái bất biến nghĩa là phát hiện muộn
không cứu được gì — bút toán lệch không xóa được, và mọi báo cáo giữa lúc
ghi với lúc đảo đều sai. Thay bằng hàng rào ở tầng database (P3-59).

Câu hỏi phải hỏi trước khi thêm chỉ số: **phát hiện xong thì SỬA được
không?** Trả lời "không, chỉ đảo được" thì việc cần làm là chặn, không phải
đếm.

---

## 9. Tài liệu liên quan

- [../README.md](../README.md) — Architecture Freeze
- [todo.md](todo.md) — việc đã làm và bằng chứng kiểm chứng
- [../../gouse/api/README.md](../../gouse/api/README.md) — trạng thái từng operation
- [mvp.md](mvp.md) — phạm vi MVP (đã đóng băng)
- [future-phases.md](future-phases.md) — Phase 2, 3, 4 (FUTURE)
