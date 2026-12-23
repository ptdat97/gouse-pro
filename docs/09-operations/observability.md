# Quan sát hệ thống (Observability)

## 0. Trạng thái triển khai (20/08/2026)

Tài liệu này mô tả THIẾT KẾ. Bảng dưới ghi mức đã thực sự cài — đọc phần
còn lại với hiểu biết đó.

| Phần | Trạng thái |
|---|---|
| Log có cấu trúc (`slog`, `platform/logger`) | ✅ dùng ở mọi module |
| Request ID trong log và trong mọi response lỗi | ✅ |
| **Correlation ID xuyên tiến trình** | ✅ mặc định ở outbox, kế thừa qua bên nhận |
| **Metrics kỹ thuật** (mục 3) | ✅ Prometheus — độ trễ HTTP, request đang xử lý, goroutine, bộ nhớ |
| **Metrics outbox** | ✅ tồn đọng · dead letter · tuổi event cũ nhất |
| **Metrics nghiệp vụ** (mục 4) | ✅ thất bại theo bước + ba chỉ số ĐỐI SOÁT TIỀN — xem mục 4.1 |
| Distributed tracing (mục 5) | ⬜ hoãn có chủ ý — xem dưới |
| **Sức khỏe worker** | ✅ 4 chỉ số phân biệt 4 câu hỏi khác nhau — xem mục 0.1 |
| **Luật cảnh báo** | ✅ `deploy/prometheus/alerts.yml` — 17 luật, có bài kiểm chạy trong CI |
| Cảnh báo (mục 7) · Dashboard (mục 8) | 🟡 chỉ số đã đủ để đặt cảnh báo, chưa dựng dashboard |
| Nhật ký kiểm toán (`platform/audit`) | ✅ có, kèm ranh giới giao dịch |

### Endpoint

```text
API     http://localhost:8080/metrics
worker  http://localhost:9091/metrics   (WORKER_METRICS_PORT)
```

Hai tiến trình, hai đích thu thập. Chỉ số là của TIẾN TRÌNH: các gauge về
outbox được đặt ở worker và API không biết chúng. Gộp vào một endpoint
nghĩa là hoặc mất số liệu, hoặc phải đẩy qua lại giữa hai tiến trình.

**Ở production, `/metrics` phải chặn khỏi internet.** Nó phơi ra số đơn,
số lỗi và hình dạng lưu lượng của cả hệ thống.

### Ba quyết định đáng ghi

**Nhãn `route` là MẪU đường dẫn, không phải đường dẫn thật.**
`/api/v1/orders/ord_01ABC…` và `/api/v1/orders/ord_01XYZ…` là hai giá trị
nhãn khác nhau, nên mỗi đơn hàng sẽ sinh một chuỗi thời gian riêng —
Prometheus ngốn hết bộ nhớ trong vài giờ và biểu đồ vô nghĩa vì mỗi đường
chỉ có một điểm. Request không khớp route nào gộp thành `unknown`: một
máy quét dò đường là cách để kẻ tấn công làm sập chính hệ thống theo dõi.

**Lý do thất bại được CẮT về một tập đóng.** `RecordFailure` không tin vào
bên gọi — thông điệp lỗi thường chứa tên sản phẩm hoặc mã đơn, và một nhãn
sai ở chỗ hiếm gặp sẽ không ai phát hiện cho tới khi hệ thống theo dõi sập.
Có test khẳng định lý do lạ bị cắt về `other`.

**Correlation ID mặc định ở OUTBOX, không bắt từng bên phát nhớ.** Trước
20/08 chỉ 2 trong 4 nơi phát có gọi `WithTrace`; `cart` và `product` thì
không. Một trường truy vết chỉ có giá trị khi nó có mặt ở MỌI mắt xích —
thiếu một mắt là chuỗi đứt, và chuỗi đứt thì không lần được gì. Thứ tự ưu
tiên: giá trị bên phát tự đặt (thường là mã đơn, có ý nghĩa nghiệp vụ) →
correlation kế thừa từ event đang xử lý → mã request HTTP.

### Vì sao hoãn distributed tracing

Gouse là một monolith một tiến trình cộng một worker. Span đầy đủ cần chạy
collector và backend lưu trữ — hạ tầng cho một bài toán chưa xuất hiện.
Correlation ID đã trả lời được câu hỏi thực tế đang cần: "đơn này đã đi
qua những đâu". Dựng tracing khi có sự cố độ trễ mà correlation không đủ.

Việc còn lại ở [backlog.md mục 2.13](../10-roadmap/backlog.md).

---

## 1. Ba trụ cột và một bổ sung

```text
LOGS     — chuyện gì đã xảy ra, chi tiết
METRICS  — số liệu tổng hợp theo thời gian
TRACES   — một request đi qua đâu, mất bao lâu

+ BUSINESS METRICS — chỉ số nghiệp vụ (khác với chỉ số kỹ thuật)
```

Trụ cột thứ tư thường bị bỏ qua nhưng quan trọng nhất với nền tảng thương mại: hệ thống có thể "khỏe" về mặt kỹ thuật nhưng đang mất doanh thu.

---

## 2. Logging

### Cấu trúc log

```json
{
  "timestamp": "2026-08-11T14:23:11.123Z",
  "level": "error",
  "message": "failed to reserve inventory",
  "request_id": "req_01J9X...",
  "correlation_id": "cor_01J9X...",
  "user_id": "usr_01J9X...",
  "module": "inventory",
  "operation": "Reserve",
  "sku_id": "sku_01J9X...",
  "error": "insufficient quantity: requested 5, available 2",
  "duration_ms": 45
}
```

### Quy tắc

| Quy tắc | Lý do |
|---|---|
| Log có cấu trúc (JSON), không phải văn bản tự do | Truy vấn được |
| Luôn có `request_id` | Liên kết mọi log của một request |
| Có `correlation_id` | Liên kết chuỗi nghiệp vụ qua nhiều request |
| **Không log dữ liệu nhạy cảm** | Mật khẩu, số thẻ, số đo cơ thể, token |
| Không log toàn bộ payload request | Có thể chứa dữ liệu cá nhân |
| Mức log phù hợp | `error` cho lỗi thật, không phải mọi thứ |

### Mức log

```text
error  — cần người xử lý
warn   — bất thường nhưng hệ thống tự xử lý được
info   — sự kiện nghiệp vụ quan trọng (đơn được tạo, payout thực hiện)
debug  — chi tiết gỡ lỗi, TẮT ở production
```

---

## 3. Metrics kỹ thuật

```text
Theo endpoint:
    - Số request/giây
    - Độ trễ (p50, p95, p99)
    - Tỷ lệ lỗi theo mã HTTP

Database:
    - Số kết nối đang dùng
    - Độ trễ truy vấn
    - Truy vấn chậm
    - Độ trễ sao chép

Event:
    - Độ trễ outbox (event chờ phát)
    - Tỷ lệ xử lý event thất bại
    - Kích thước dead letter queue

Tiến trình:
    - CPU, bộ nhớ
    - Số goroutine
    - Thời gian GC
```

### Ngưỡng cảnh báo

| Chỉ số | Ngưỡng |
|---|---|
| Độ trễ API p95 | > 300ms |
| Độ trễ API p99 | > 1s |
| Tỷ lệ lỗi 5xx | > 0,1% |
| Kết nối database | > 80% giới hạn |
| Độ trễ outbox | > 60 giây |
| Dead letter queue | > 10 |

---

## 4. Metrics nghiệp vụ — quan trọng nhất

Đây là điểm phân biệt: hệ thống "khỏe" về kỹ thuật vẫn có thể đang mất tiền.

```text
Đơn hàng:
    - Số đơn/giờ  ← so với cùng giờ hôm qua, tuần trước
    - Tỷ lệ chuyển đổi checkout
    - Tỷ lệ thanh toán thất bại
    - Giá trị đơn trung bình

Tồn kho:
    - Số SKU hết hàng
    - Tỷ lệ hủy do hết hàng
    - Reservation quá hạn chưa giải phóng

Tài chính:
    - Độ lệch đối soát        ← PHẢI BẰNG 0
    - Bút toán không cân bằng ← PHẢI BẰNG 0
    - Payout thất bại

Marketplace:
    - Số seller hoạt động
    - Đơn quá hạn SLA chưa xử lý

Creator:
    - Tỷ lệ quy kết bị đảo ngược
```

### 4.1 Đối soát tiền — ba chỉ số, hai cảnh báo

Ba job đối chiếu biến một hỏng hóc VÔ HÌNH thành một con số. Chúng chỉ có
tác dụng nếu có người canh con số đó:

| Chỉ số | Cảnh báo | Vì sao |
|---|---|---|
| `gouse_payment_reconcile_mismatch` | `PaymentReconcileMismatch` (critical, `> 0`, `for: 5m`) | Tiền đã vào tài khoản mà đơn chưa cập nhật. KHÔNG có ca hợp lệ nào, nên ngưỡng là 0 |
| `gouse_fulfillment_delivery_silent` | `DeliverySilenceGrowing` (warning, `deriv(...[6h]) > 0`, `for: 2h`) | Canh XU HƯỚNG, không canh mức: vài gói bặt tin là chuyện thường (đo được 20 trên dữ liệu thật), tăng đều mới là nguồn webhook đã chết |
| `gouse_payment_intent_pending_stale` | **cố ý KHÔNG có** | Phần lớn là khách bỏ giữa chừng. Chỉ để theo dõi xu hướng trên bảng |

Dòng cuối quan trọng ngang hai dòng trên: **không phải chỉ số nào cũng
đáng một cảnh báo.** Một cảnh báo luôn kêu làm người trực học cách bỏ qua
cả bảng, và khi đó nó tệ hơn không có cảnh báo nào.

Cùng lý do đó, `DeliverySilenceGrowing` canh đạo hàm chứ không canh mức:
luật `> 0` sẽ đỏ ngay ngày đầu và đỏ mãi.

### 4.2 Ngưỡng cảnh báo phải theo NHỊP CỦA JOB

`WorkerJobStalled` từng dùng một ngưỡng cố định 300 giây cho mọi job. Nhịp
thật của worker trải từ 5 giây tới 1 giờ:

```text
phát domain event                 5s
dọn giữ hàng quá hạn             30s
dọn phiên thanh toán quá hạn     60s
tính chỉ số phân tích           300s   ← chạm ngưỡng
đối soát tiền đã thu            300s   ← chạm ngưỡng
hoàn tất đơn đã giao            600s   ← VƯỢT
tạo đợt đối soát cho nhà bán   3600s   ← VƯỢT
tìm gói hàng mất tin           3600s   ← VƯỢT
```

Ba job luôn vượt ngưỡng khi hoàn toàn khỏe mạnh, nên bảng cảnh báo có một
dòng **critical đỏ vĩnh viễn**. promtool xác nhận: job nhịp 10 phút làm
luật kêu ở phút thứ 9.

Sửa bằng cách công bố nhịp thành chỉ số (`gouse_worker_job_interval_seconds`)
rồi so tương đối — `> 3 × nhịp`. Luật tự điều chỉnh, nên thêm job mới hay
đổi nhịp không phải sửa luật, và luật không bao giờ lệch khỏi mã nguồn.

### Ví dụ cảnh báo nghiệp vụ

```text
"Số đơn hàng trong 1 giờ qua giảm 60% so với cùng giờ tuần trước"

→ Kỹ thuật có thể hoàn toàn bình thường:
  API trả 200, độ trễ tốt, database khỏe

→ Nhưng: có thể nút "Thêm giỏ" bị lỗi hiển thị,
  hoặc cổng thanh toán từ chối im lặng,
  hoặc trang chủ hiển thị sai
```

**Nguyên tắc:** cảnh báo nghiệp vụ bắt được lỗi mà cảnh báo kỹ thuật bỏ sót.

---

## 5. Distributed tracing

```text
Mỗi request có trace_id, truyền qua:
    HTTP handler → use case → module khác → database
                              → dịch vụ ngoài
                              → domain event → bên xử lý event
```

### Vì sao cần ngay từ monolith

```text
Ngay trong một tiến trình, một request đi qua nhiều module:
    checkout → inventory → pricing → promotion
             → fulfillment → payment → order

Trace cho biết: bước nào chậm, bước nào lỗi.

Và: khi tách service sau này, trace đã sẵn sàng
    → không phải thêm vào sau
```

### Liên kết trace với nghiệp vụ

```text
request_id      — một lời gọi HTTP
correlation_id  — toàn bộ chuỗi nghiệp vụ
                  (checkout → payment → order → fulfillment)
causation_id    — event nào sinh ra event nào
```

Ba định danh này cho phép trả lời: *"khách khiếu nại bị trừ tiền hai lần lúc 14:23"* → tra ngược toàn bộ chuỗi từ request tới bút toán.

Xem [../05-data/audit.md](../05-data/audit.md) mục 9.

### Ai điền hai trường truy vết, và vì sao `causation_id` ĐƯỢC PHÉP rỗng

Không bên phát nào tự điền. Bắt từng chỗ phát nhớ gọi `WithTrace` là cách
chắc chắn để có một nửa số event thiếu nó — và trước 20/08 thì đúng như vậy.
Cả hai trường được `PublishTx` lấy từ **ngữ cảnh**, và `dispatcher` đặt
chúng vào ngữ cảnh của handler trước khi gọi:

```text
correlation_id  kế thừa từ event đang xử lý; rỗng thì rơi về request_id
causation_id    = ID của event đang xử lý; KHÔNG có bước rơi về
```

Khác biệt ở bước rơi về là CỐ Ý. Event phát ngoài mọi handler là **gốc cây**,
và rỗng là câu trả lời đúng cho *"cha của nó là event nào"*. Điền
`request_id` vào đó là trỏ sang một thứ không phải event — khi ấy cây vừa
dựng được vừa sai, và sai theo cách không ai phát hiện khi đọc.

Trước 30/10/2026 cột `causation_id` rỗng trên 16.061 hàng: cột có, trường
Go có, câu INSERT ghi nó, chỉ thiếu bên gọi. Xem P3-93.

---

## 6. Phân biệt Observability và Analytics

| | Observability | Analytics |
|---|---|---|
| Mục đích | Hệ thống có chạy đúng không | Nghiệp vụ có hiệu quả không |
| Người dùng | Kỹ sư, vận hành | Quản lý, merchandiser |
| Độ trễ | Thời gian thực | Chấp nhận trễ |
| Lưu trữ | Ngắn (30–90 ngày) | Dài |
| Ví dụ | "API p99 = 800ms" | "Tỷ lệ hoàn hàng size M = 30%" |

Hai hệ thống riêng, không gộp. Xem [../04-modules/analytics.md](../04-modules/analytics.md).

---

## 7. Cảnh báo — nguyên tắc

```text
✓ Cảnh báo khi cần NGƯỜI HÀNH ĐỘNG
✗ Không cảnh báo cho mọi bất thường nhỏ

Cảnh báo quá nhiều → người ta bỏ qua → bỏ sót cảnh báo thật
```

### Phân cấp

```text
P1 — Sự cố nghiêm trọng, gọi ngay bất kể giờ nào
    · Không đặt hàng được
    · Không thanh toán được
    · Độ lệch đối soát tài chính ≠ 0
    · Bút toán không cân bằng
    · Tồn kho âm
    · Rò rỉ dữ liệu

P2 — Cần xử lý trong giờ làm việc
    · Độ trễ API cao
    · Tỷ lệ lỗi tăng
    · Outbox chậm
    · Payout thất bại

P3 — Theo dõi, xử lý theo lịch
    · Truy vấn chậm
    · Chỉ mục không dùng
    · Chứng nhận nhà cung cấp sắp hết hạn
```

### Cảnh báo P1 về tài chính

```text
Ba chỉ số PHẢI LUÔN BẰNG 0:
    1. Độ lệch đối soát
    2. Bút toán không cân bằng
    3. Số SKU có tồn kho âm

Bất kỳ giá trị nào khác = sự cố nghiêm trọng, KHÔNG phải sai số.
```

---

## 8. Dashboard cần có

```text
1. Sức khỏe hệ thống
   Độ trễ, tỷ lệ lỗi, throughput, database

2. Phễu thương mại (thời gian thực)
   Truy cập → xem SP → thêm giỏ → checkout → đơn → thanh toán
   → phát hiện ngay chỗ rò rỉ

3. Tài chính
   Độ lệch đối soát, payout, bút toán bất thường

4. Chuỗi cung ứng
   SKU hết hàng, đơn sản xuất trễ, đề xuất bổ sung chờ duyệt

5. Marketplace
   Đơn quá hạn SLA, seller có vấn đề, tỷ lệ hủy
```

Dashboard số 2 là quan trọng nhất — nó phát hiện vấn đề nhanh hơn mọi cảnh báo kỹ thuật.

---

## 9. Kiểm tra định kỳ tự động

```text
Hàng ngày:
    ✓ Mọi ledger_entry cân bằng?
    ✓ balance_snapshot khớp tổng bút toán?
    ✓ Có inventory_item âm?
    ✓ Reservation quá hạn chưa xử lý?

Hàng tuần:
    ✓ Đối chiếu với sao kê PSP
    ✓ Đối chiếu với sao kê ngân hàng
    ✓ Tham chiếu treo (order_line → offer không tồn tại)
    ✓ Order PAID nhưng không có FulfillmentOrder

Hàng tháng:
    ✓ Rà soát audit log thao tác nhạy cảm
    ✓ Rà soát truy cập dữ liệu cá nhân bất thường
```

**Nguyên tắc:** job kiểm tra **phát hiện và cảnh báo**, không tự động sửa. Tự sửa có thể che giấu lỗi thật.

Ngoại lệ: giải phóng reservation quá hạn được tự động — hành động an toàn và có tính lặp lại.

---

## 10. Tài liệu liên quan

- [deployment.md](deployment.md)
- [../05-data/consistency.md](../05-data/consistency.md) mục 10
- [../05-data/audit.md](../05-data/audit.md)
- [../01-business/kpi.md](../01-business/kpi.md)

---

## Đo tải

Xem [load-testing.md](load-testing.md) — chỉ ghi những phép đo ĐÃ chạy thật, kèm cách
chạy lại và danh sách những gì CHƯA đo.
