# Architecture Decision Records (ADR)

## Mục đích

ADR ghi lại **vì sao** một quyết định kiến trúc được đưa ra, không chỉ **quyết định là gì**.

Giá trị thật của ADR xuất hiện sau 1–2 năm, khi có người hỏi "sao lại làm thế này?" — và người quyết định ban đầu đã không còn ở dự án.

## Khung chuẩn

Mỗi ADR gồm:

```text
Context      — bối cảnh, vấn đề cần giải quyết
Decision     — quyết định
Alternatives — các phương án đã cân nhắc và vì sao bị loại
Consequences — hệ quả (cả tốt và xấu)
Trade-offs   — đánh đổi chấp nhận
```

## Trạng thái

```text
Proposed   — đang đề xuất
Accepted   — đã chấp nhận, đang áp dụng
Superseded — đã bị thay thế bởi ADR khác
Deprecated — không còn áp dụng
```

## Chỉ mục

| # | Quyết định | Trạng thái | Ảnh hưởng |
|---|---|---|---|
| [0001](0001-modular-monolith.md) | Bắt đầu bằng Modular Monolith | Accepted | Toàn hệ thống |
| [0002](0002-api-first.md) | API First | Accepted | Toàn hệ thống |
| [0003](0003-go-backend.md) | Go cho backend | Accepted | Backend |
| [0004](0004-nextjs-frontend.md) | Next.js cho frontend | Accepted | Frontend |
| [0005](0005-module-boundaries.md) | Ranh giới module tường minh | Accepted | Toàn hệ thống |
| [0006](0006-internal-events.md) | Domain event nội bộ + Outbox | Accepted | Toàn hệ thống |
| [0007](0007-marketplace-order-model.md) | Offer và tách Order/FulfillmentOrder | Accepted | Commerce, Marketplace |
| [0008](0008-financial-ledger.md) | Sổ cái bất biến | Accepted | Financial |
| [0009](0009-service-extraction.md) | Hoãn tách service | Accepted | Toàn hệ thống |
| [0010](0010-database-layer.md) | PostgreSQL + SQL viết tay, KHÔNG sinh code | Accepted | Toàn hệ thống |
| [0011](0011-audit-log.md) | Audit log là năng lực platform | Accepted | Toàn hệ thống |
| [0012](0012-inventory-ownership.md) | Chủ sở hữu tồn kho suy ra từ nhà bán | Accepted | Commerce, Marketplace, Inventory |
| [0013](0013-write-transaction-boundary.md) | Ranh giới giao dịch bao trọn phép đọc-rồi-ghi | Accepted | Cart, Checkout, Order |
| [0014](0014-sensitive-field-encryption.md) | Mã hóa trường nhạy cảm bằng AES-256-GCM | Accepted | Seller, Platform |
| [0015](0015-operational-configuration.md) | Cấu hình vận hành sửa được lúc chạy — sổ đăng ký ĐÓNG | Accepted | Platform, Admin |
| [0016](0016-event-versioning.md) | Bên nhận khai phiên bản hiểu được; event mới hơn bị HOÃN | Accepted | Platform, mọi bên nhận event |
| [0017](0017-payment-intent.md) | `payment_intent` — số tiền chờ thu, thứ webhook đối chiếu vào | Accepted | Payment, Checkout, Order |
| [0018](0018-checkout-completed-is-not-paid.md) | `checkout.completed` bị dùng như "đã trả tiền" — giao hàng và ghi sổ đều sớm | Accepted | Payment, Fulfillment, Order |
| [0019](0019-size-recommendation-ownership.md) | Gợi ý size cần dữ liệu của ba module và bên gọi là module thứ tư — đặt ở đâu để không tạo phụ thuộc vòng | Accepted | Recommendation, Product, Order, Returns |
| [0020](0020-session-definition.md) | Một "phiên" là LƯỢT TRUY CẬP, không phải giỏ hàng hay phiên thanh toán — ba khái niệm trong một cột làm `conversion_rate` bằng 0 vĩnh viễn | Accepted | Analytics, Cart, Checkout, Storefront |
| [0021](0021-commerce-kernel-boundary.md) | Ranh giới Commerce Kernel — `Offer` là primitive, marketplace KHÔNG phải extension | Accepted | Toàn hệ thống |
| [0022](0022-microkernel-stable-kernel.md) | Microkernel — kernel ỔN ĐỊNH, business là tính năng bổ sung. Module EXTENSION mới được phép; module KERNEL mới vẫn đóng băng | Accepted | Toàn hệ thống |
| [0023](0023-price-range-enforced-on-write.md) | `pricing` thuộc Kernel — khung giá cưỡng chế lúc GHI, không phát hiện sau | Accepted | Marketplace, Pricing |

## Quy trình thêm ADR mới

```text
1. Đánh số tiếp theo
2. Viết theo khung chuẩn
3. Rà soát với đội
4. Cập nhật chỉ mục này
5. Nếu thay thế ADR cũ → đánh dấu ADR cũ là Superseded, liên kết hai chiều
```

**Khi nào cần ADR:** quyết định khó đảo ngược, ảnh hưởng nhiều module, hoặc có phương án thay thế hợp lý bị loại. Không cần ADR cho quyết định nhỏ, dễ đổi.

---

## Sau Architecture Freeze — ADR là cửa duy nhất

Kiến trúc đã đóng băng (xem [../README.md](../README.md)). Từ thời điểm này,
**mọi thay đổi kiến trúc phải đi qua ADR**, và ADR phải xuất phát từ một vấn
đề triển khai THẬT:

```text
Implementation  →  Vấn đề THẬT  →  ADR  →  Architecture change
```

Không phải:

```text
Khả năng tương lai  →  Trừu tượng hóa mới
```

### Khi triển khai cần phá một quy tắc của archcheck

```text
DỪNG LẠI
   ↓
Hiểu VÌ SAO quy tắc tồn tại
   ↓
Viết ADR
   ↓
Đổi quy tắc một cách có ý thức
```

**Không bypass archcheck để làm tính năng cho nhanh.** Một quy tắc bị vô
hiệu hóa trong lúc vội sẽ không bao giờ được bật lại — và ranh giới module
mất đi âm thầm, không ai nhận ra cho tới khi việc tách service trở nên bất
khả thi.

Tiền lệ: khi cần `HashIP` ở tầng interfaces, archcheck chặn vì R8 cấm
interfaces import infrastructure. Cách xử lý đúng là **đổi import sang
`platform/privacy`**, không phải thêm ngoại lệ cho archcheck.

### Ba câu hỏi trước khi viết ADR mới

```text
1. Vấn đề cụ thể nào trong code hiện tại buộc phải thay đổi này?
2. Đã thử làm bằng kiến trúc hiện có chưa? Vướng ở đâu?
3. Sửa tối thiểu có đủ không, hay thật sự cần đổi kiến trúc?
```

Trả lời được cả ba thì viết. Nếu câu trả lời là *"sẽ cần sau này"* — không
viết.
