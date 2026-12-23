# Sổ tay triển khai production

Các bước đưa Gouse lên một máy chủ Linux, từ máy trống tới lúc khách đặt được
đơn. Nguyên tắc và lý do nằm ở [deployment.md](deployment.md); tài liệu này chỉ
nói **làm gì, gõ lệnh nào, kiểm bằng cách nào**.

Viết ngày 23/12/2026, database ở migration 73; cập nhật cho migration 74 (CORE-7) cùng ngày.

---

## 0. Đọc trước: còn gì chưa sẵn sàng

Mã chạy được ở chế độ production, nhưng những việc dưới đây chưa có. Quyết định
từng dòng trước khi mở cửa cho khách.

### Chặn việc bán hàng, có cách vòng

| Thiếu | Hệ quả | Cách vòng |
|---|---|---|
| Không có đường tạo tài khoản quản trị đầu tiên | Không ai vào được trang admin | Mục 6.1 |
| Không có trang hay API tạo thương hiệu, danh mục, bảng size | Database mới không đăng được sản phẩm nào | Mục 6.2 |
| Không có trang web để nhà bán nộp hồ sơ | Nhà bán không tự mở gian hàng được | Gọi API, mục 6.4 |
| Không có chức năng từ chối hồ sơ hay gỡ đình chỉ nhà bán | Hồ sơ không đạt nằm lại ở chờ duyệt; đình chỉ nhầm thì không mở lại được từ trang admin | Chưa có câu SQL mẫu; cân nhắc kỹ trước khi đình chỉ |

### Chưa có cách vòng

| Thiếu | Hệ quả |
|---|---|
| Email không gửi thật, chỉ ghi vào nhật ký | Khách không nhận xác nhận đơn hay thư xác minh email. Nội dung thư, gồm địa chỉ email của khách, nằm trong log |
| Chưa có chức năng quên mật khẩu | Khách hoặc quản trị viên quên mật khẩu thì không tự lấy lại được |
| Chưa nối cổng thanh toán | Chỉ bán được COD. Cửa hàng web cũng chỉ gửi COD |
| Chưa có trang tạo mã giảm giá | Mã phải thêm bằng SQL |
| Chưa có chỗ tải ảnh lên | Ảnh sản phẩm là URL, phải tự đặt ảnh ở một CDN |
| Chưa có xác thực hai lớp | Mật khẩu của `ADMIN` và `OPS_FINANCE` là lớp bảo vệ duy nhất. Nên chặn trang admin theo IP hoặc VPN |
| Chưa có quy trình xoay `ENCRYPTION_KEY` | Đổi khóa là mất khả năng đọc số tài khoản ngân hàng đã lưu |
| Chưa có Alertmanager | Cảnh báo chỉ hiện trên màn hình Prometheus, không báo cho ai |

### Tài liệu này đã được thử tới đâu

Đã chạy thật trên macOS với `APP_ENV=production` và database trống: migration
bằng tài khoản không phải superuser, mọi câu SQL ở mục 6, chuỗi nhà bán đăng ký →
được duyệt → đăng hàng → khách vãng lai đặt đơn COD → worker tạo đơn thực hiện,
dừng êm, sao lưu và khôi phục, build ba ứng dụng web.

**Chưa thử:** binary Linux mới chỉ biên dịch, chưa chạy trên Linux. File systemd
và cấu hình nginx là mẫu, chưa nạp vào máy thật. Hãy đi hết tài liệu này một lần
trên staging trước.

---

## 1. Sơ đồ và yêu cầu

```text
Internet ─ 443 ─► nginx ─┬─► shop.example.vn    → 127.0.0.1:3001  cửa hàng
                         ├─► admin.example.vn   → 127.0.0.1:3000  quản trị
                         ├─► seller.example.vn  → 127.0.0.1:3002  nhà bán
                         └─► api.example.vn     → 127.0.0.1:8080  API
                                                       │
                              worker (9091, nội bộ) ───┴──► PostgreSQL
```

| Thành phần | Phiên bản |
|---|---|
| PostgreSQL | 18 (cùng bản CI kiểm; ADR-0010 đòi tối thiểu 16) |
| Go | 1.26.5, chỉ cần trên máy build |
| Node.js | 20 trở lên |
| golang-migrate | v4.17.1 trở lên |

Bốn điều bắt buộc:

- **Worker phải chạy.** Thiếu nó thì khách vẫn đặt được đơn nhưng không đơn nào
  được chuyển sang kho.
- **Chạy đúng một worker.** Chỉ việc phát event có khóa chống trùng; các tác vụ
  định kỳ khác thì không.
- **Bốn tên miền phải cùng một miền gốc và chạy HTTPS.** Cookie đăng nhập có cờ
  `Secure` và `SameSite=Strict`; khác miền gốc thì trình duyệt không gửi, người
  dùng bị đăng xuất khi tải lại trang.
- **Chỉ mở cổng 443 (và 80 để chuyển hướng) ra ngoài.** API nghe trên mọi địa chỉ
  của máy, nên tường lửa phải chặn 8080, 9091, 3000–3002 và 5432.

---

## 2. Cấu hình

Tạo `/etc/gouse/gouse.env`, chủ `root`, quyền `0600`. API và worker dùng chung.

```bash
APP_ENV=production
DATABASE_URL="postgres://gouse:MAT_KHAU@DB_HOST:5432/gouse?sslmode=verify-full"
AUTH_JWT_SECRET="..."     # openssl rand -base64 48
ENCRYPTION_KEY="..."      # openssl rand -base64 32
AUTH_ALLOWED_ORIGINS="https://shop.example.vn,https://admin.example.vn,https://seller.example.vn"
```

Mật khẩu có ký tự đặc biệt (`@ : / ? #`) phải mã hóa kiểu URL trong
`DATABASE_URL`. Database nằm cùng máy và không bật TLS thì dùng
`sslmode=disable`.

| Biến | Sai thì sao |
|---|---|
| `APP_ENV` | **Quên đặt thì hệ thống chạy như máy lập trình viên:** nạp dữ liệu mẫu, ký token bằng khóa có sẵn trong mã nguồn, và không báo lỗi. Luôn kiểm bằng mục 7 |
| `AUTH_JWT_SECRET` | Thiếu hoặc dưới 32 ký tự: không khởi động |
| `ENCRYPTION_KEY` | Thiếu hoặc sai định dạng: không khởi động. **Mất khóa là mất số tài khoản ngân hàng của nhà bán.** Cất một bản ở nơi tách khỏi bản sao lưu database |
| `AUTH_ALLOWED_ORIGINS` | Thiếu: trình duyệt chặn mọi lời gọi, trong khi log máy chủ vẫn sạch. Ghi đủ `https://`, không có dấu `/` ở cuối |

Tùy chọn: `HTTP_PORT` (8080), `WORKER_METRICS_PORT` (9091), `LOG_LEVEL` (`info`),
`HTTP_MAX_REQUEST_BYTES` (1 MiB), `WEBHOOK_SECRETS` (`ghn:khóa,vnpay:khóa`; hãng
nào không khai thì webhook của hãng đó bị từ chối).

> Các biến `DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`, `DB_CONN_*` được đọc nhưng
> **không có tác dụng**. Mỗi tiến trình luôn dùng tối đa 10 kết nối. Tính
> `max_connections` của PostgreSQL theo số đó: 10 × (số bản API + 1 worker), cộng
> phần dự trữ.

---

## 3. Build

Chạy trên máy build, từ một commit đã có CI xanh.

### API và worker

```bash
cd gouse
V=$(git describe --tags --always --dirty)
for c in api worker; do
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -ldflags "-X main.version=$V" -o "release/$c" "./cmd/$c" || exit 1
done
```

Máy ARM thì đổi `GOARCH=arm64`. Đừng dùng `make build` để phát hành: nó bỏ qua
lỗi biên dịch của worker và vẫn báo thành công.

### Web

```bash
cd gouse-web
npm ci
NEXT_PUBLIC_API_URL=https://api.example.vn npm run build
```

`NEXT_PUBLIC_API_URL` được **đóng cứng vào file lúc build**; đặt lúc chạy không có
tác dụng. File `gouse-web/.env` cũng không được đọc. Quên biến này thì web gọi về
`http://localhost:8080` trên máy của khách, nên kiểm ngay sau khi build:

```bash
for a in admin storefront seller; do
  grep -rq 'https://api.example.vn' "apps/$a/.next/static" && echo "$a: đúng" || echo "$a: SAI"
done
```

### Bố trí trên máy chủ

```text
/opt/gouse/releases/<phiên bản>/
    api  worker                 từ gouse/release/
    migrations/                 từ gouse/migrations/
    gouse-web/                  cả thư mục đã build, gồm node_modules
/opt/gouse/current  → releases/<phiên bản>
```

`node_modules` phải được cài trên cùng hệ điều hành và kiến trúc với máy chủ.
Build trên máy khác loại thì chạy lại `npm ci` trên máy chủ.

---

## 4. Database

```sql
CREATE ROLE gouse LOGIN PASSWORD 'MAT_KHAU';
CREATE DATABASE gouse OWNER gouse;
```

Không cần quyền superuser và không cần extension nào. Áp migration (chạy bằng
`root`, vì file cấu hình chỉ `root` đọc được):

```bash
cd /opt/gouse/releases/<phiên bản>
set -a; . /etc/gouse/gouse.env; set +a
migrate -path migrations -database "$DATABASE_URL" up
migrate -path migrations -database "$DATABASE_URL" version    # phải in 74, không có chữ dirty
```

> Trên production, không bao giờ chạy `make migrate-reset` (xóa toàn bộ bảng),
> `cmd/taotaikhoan` hay `cmd/taonhaban` (tạo tài khoản với mật khẩu có trong mã
> nguồn).

---

## 5. Chạy dịch vụ

### systemd

`/etc/systemd/system/gouse-api.service`:

```ini
[Unit]
Description=Gouse API
After=network-online.target
Wants=network-online.target

[Service]
User=gouse
EnvironmentFile=/etc/gouse/gouse.env
ExecStart=/opt/gouse/current/api
Restart=always
RestartSec=3
TimeoutStopSec=30
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true

[Install]
WantedBy=multi-user.target
```

`gouse-worker.service` giống hệt, đổi `Description` và
`ExecStart=/opt/gouse/current/worker`.

`gouse-web@.service`, dùng cho cả ba ứng dụng:

```ini
[Unit]
Description=Gouse web %i
After=network-online.target

[Service]
User=gouse
Environment=NODE_ENV=production
WorkingDirectory=/opt/gouse/current/gouse-web
ExecStart=/usr/bin/npm run start --workspace=@fc/%i -- -H 127.0.0.1
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload
systemctl enable --now gouse-api
curl -fsS http://127.0.0.1:8080/health/ready
systemctl enable --now gouse-worker gouse-web@admin gouse-web@storefront gouse-web@seller
```

Lần đầu tiên, chạy **một** bản API và chờ nó sẵn sàng rồi mới thêm bản khác: lần
khởi động đầu tạo nhà bán nội bộ `own-brand`.

### nginx

Phần `location` cho API. Chứng chỉ TLS và chuyển hướng 80 → 443 cấu hình như bình
thường.

```nginx
server {
    listen 443 ssl;
    server_name api.example.vn;
    client_max_body_size 1m;

    location = /metrics { return 404; }

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_read_timeout 35s;
    }
}
```

**`X-Forwarded-For` phải là `$remote_addr`, không phải
`$proxy_add_x_forwarded_for`.** API tin giá trị đầu tiên trong header này. Nối
thêm thay vì ghi đè thì kẻ dò mật khẩu chỉ cần tự gửi một IP giả mỗi lượt là qua
được giới hạn tần suất. Có CDN đứng trước thì dùng module `real_ip` để
`$remote_addr` là IP thật của khách.

Ba tên miền web chỉ cần `proxy_pass` tới 3000, 3001, 3002 cùng `Host`. Với
`admin.example.vn`, thêm `allow`/`deny` theo IP văn phòng hoặc VPN.

---

## 6. Khởi tạo dữ liệu, chỉ làm lần đầu

Chạy bằng `psql "$DATABASE_URL"`. Đây là cách vòng cho các chức năng còn thiếu ở
mục 0: ghi thẳng database, **không để lại dòng nào trong nhật ký kiểm toán**, nên
hãy tự ghi lại ai đã chạy và lúc nào.

### 6.1 Quản trị viên đầu tiên

Đăng ký tài khoản như khách, ở `https://shop.example.vn/dang-ky`, với mật khẩu
mạnh. Sau đó lưu thành `bootstrap-admin.sql`:

```sql
INSERT INTO user_role (user_id, role, granted_at, granted_by)
SELECT id, 'ADMIN', now(), 'bootstrap' FROM "user" WHERE email = lower(:'email')
ON CONFLICT DO NOTHING RETURNING user_id, role;
```

```bash
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -v email=quantri@example.vn -f bootstrap-admin.sql
```

Phải in ra đúng một dòng; `0 rows` nghĩa là sai email hoặc quyền đã có. Đăng xuất
rồi đăng nhập lại ở trang admin.

Nhân viên khác làm tương tự, đổi `'ADMIN'` thành `OPS_FINANCE`, `OPS_WAREHOUSE`,
`OPS_MERCHANDISING` hoặc `OPS_SUPPORT`.

### 6.2 Thương hiệu, danh mục, bảng size

**Sửa tên, slug và số đo cho đúng cửa hàng của bạn trước khi chạy.** Tất cả nằm
trong một giao dịch: hỏng giữa chừng thì không có gì được ghi.

```sql
BEGIN;
CREATE FUNCTION pg_temp.new_id(prefix text) RETURNS text LANGUAGE sql VOLATILE AS
$$ SELECT prefix || '_0' || upper(substr(replace(gen_random_uuid()::text, '-', ''), 1, 25)) $$;

-- Tên hiển thị của gian hàng nền tảng. Mã nguồn đặt sẵn là "Lumière".
UPDATE seller SET name = 'Tên cửa hàng', updated_at = now() WHERE slug = 'own-brand';

-- Thương hiệu riêng: RESTRICTED, chỉ gian hàng nền tảng được bán.
INSERT INTO brand (id, name, slug, brand_type, protection_level, owner_seller_id,
                   country_of_origin, status, created_at, updated_at)
SELECT pg_temp.new_id('brd'), 'Thương hiệu riêng', 'thuong-hieu-rieng', 'OWN', 'RESTRICTED',
       id, 'VN', 'ACTIVE', now(), now()
  FROM seller WHERE slug = 'own-brand';

-- Thương hiệu mở: OPEN, nhà bán nào cũng bán được.
INSERT INTO brand (id, name, slug, brand_type, protection_level,
                   country_of_origin, status, created_at, updated_at)
VALUES (pg_temp.new_id('brd'), 'Thương hiệu mở', 'thuong-hieu-mo', 'THIRD_PARTY', 'OPEN',
        'VN', 'ACTIVE', now(), now());

INSERT INTO category (id, name, slug, depth, display_order, status, created_at, updated_at)
VALUES (pg_temp.new_id('cat'), 'Nữ',  'nu',  0, 1, 'ACTIVE', now(), now()),
       (pg_temp.new_id('cat'), 'Nam', 'nam', 0, 2, 'ACTIVE', now(), now());

INSERT INTO category (id, parent_id, name, slug, depth, display_order, status, created_at, updated_at)
SELECT pg_temp.new_id('cat'), id, 'Áo', slug || '-ao', 1, 1, 'ACTIVE', now(), now()
  FROM category WHERE slug IN ('nu', 'nam');

-- Bảng size áo cho mọi thương hiệu. Mỗi cặp (thương hiệu, loại hàng) cần một bảng;
-- loại hàng: TOP, BOTTOM, DRESS, OUTERWEAR, SHOES, BAG, ACCESSORY.
WITH chart AS (
  INSERT INTO size_chart (id, brand_id, product_type, system, note, created_at, updated_at)
  SELECT pg_temp.new_id('szc'), id, 'TOP', 'ALPHA', 'Số đo cơ thể (cm)', now(), now() FROM brand
  RETURNING id)
INSERT INTO size_chart_entry (size_chart_id, size, measurements, display_order)
SELECT chart.id, s.size, s.m::jsonb, s.ord
  FROM chart, (VALUES ('S', '{"chest_cm":"84-88"}', 1),
                      ('M', '{"chest_cm":"88-92"}', 2),
                      ('L', '{"chest_cm":"92-96"}', 3)) AS s(size, m, ord);
COMMIT;
```

Kiểm: `curl https://api.example.vn/api/v1/categories` trả về cây danh mục.

### 6.3 Chính sách kinh doanh

Mở trang cấu hình trong admin và xác nhận từng số. Các mặc định dễ gây thiệt hại:

| Tham số | Mặc định | Lưu ý |
|---|---|---|
| Hoa hồng mặc định và mức sàn | **0%** | Để nguyên thì nền tảng không thu gì |
| Chi phí trả hãng vận chuyển | **0 đ** | Để nguyên thì sổ cái không ghi chi phí giao hàng |
| Phí giao thường / nhanh | 30.000 đ / 60.000 đ | |
| Miễn phí giao từ | 499.000 đ | |
| Thuế | 8% | Xác nhận với kế toán |
| Hạn đổi trả | 7 ngày | |

**Đổi xong phải `systemctl restart gouse-worker`.** API tự nạp lại sau tối đa 30
giây; worker chỉ đọc cấu hình lúc khởi động. Ý nghĩa từng tham số:
[business-configuration.md](business-configuration.md).

### 6.4 Mở gian hàng cho từng nhà bán

Chưa có trang web để nhà bán nộp hồ sơ, nên bước 2 phải gọi API. Các bước sau làm
trên trang admin, mục **Nhà bán**.

1. Nhà bán đăng ký tài khoản ở cửa hàng web.
2. Nộp hồ sơ **bằng chính tài khoản của nhà bán**: `POST /api/v1/sellers` kèm token
   đăng nhập. Người nộp hồ sơ sẽ là chủ gian hàng, nên đừng nộp hộ bằng tài khoản
   quản trị.
3. `ADMIN` hoặc `OPS_MERCHANDISING`: **Chuyển sang chờ duyệt**, rồi **Duyệt**.
4. `ADMIN` hoặc `OPS_FINANCE`: **Xem số tài khoản**, chuyển khoản thử, đối chiếu tên
   chủ tài khoản, rồi **Xác nhận đã xác minh**. Tiền chi trả sẽ đi theo số này.
5. `ADMIN` hoặc `OPS_MERCHANDISING`: **Kích hoạt gian hàng**. Hệ thống tự cấp vai trò
   `SELLER_OWNER` cho người nộp hồ sơ.
6. Nhà bán đăng nhập lại để nhận quyền.

Lệnh cho bước 2, `$TOKEN` là `access_token` mà `POST /api/v1/auth/login` trả về khi
đăng nhập bằng tài khoản của nhà bán:

```bash
curl -fsS https://api.example.vn/api/v1/sellers \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{"seller_type":"BUSINESS","business_name":"Công ty ABC",
       "contact_email":"chu-shop@example.vn","contact_phone":"0900000000",
       "bank_account":{"bank_code":"VCB","account_number":"...","account_holder":"CONG TY ABC"}}'
```

Mỗi tài khoản chỉ làm chủ được một gian hàng. Hồ sơ nộp trước migration 73 không lưu
người nộp nên không kích hoạt được; nhà bán phải nộp hồ sơ mới.

### 6.5 Gỡ một sản phẩm vi phạm

Trang admin, mục **Sản phẩm trên sàn**, vai trò `ADMIN` hoặc `OPS_MERCHANDISING`. Dán
liên kết sản phẩm, bấm **Gỡ khỏi sàn**, ghi lý do. Khách không mua được nữa, kể cả khi
món đã nằm trong giỏ. Đơn đã đặt vẫn giao; muốn dừng thì hủy từng đơn.

Nhà bán chưa nhận được email, chỉ thấy lý do ở trung tâm người bán, nên hãy báo riêng.

---

## 7. Kiểm sau triển khai

Làm sau **mọi** lần triển khai, không chỉ lần đầu.

```bash
curl -fsS https://api.example.vn/health/ready    # "database":"ok"
curl -fsS https://api.example.vn/version         # "env":"production", đúng phiên bản vừa build
curl -s -o /dev/null -w '%{http_code}\n' https://api.example.vn/metrics       # 404
curl -fsS http://127.0.0.1:9091/metrics | grep '^gouse_worker_heartbeat'      # trên máy chủ
curl -s -i -X OPTIONS https://api.example.vn/api/v1/cart \
  -H 'Origin: https://shop.example.vn' \
  -H 'Access-Control-Request-Method: GET' | grep -i allow-origin              # phải có một dòng
```

`"env":"development"` thì **dừng API và worker ngay**: hệ thống đang ký token bằng
khóa ai đọc mã nguồn cũng biết, và có thể đã nạp dữ liệu mẫu.

Từ một máy ngoài mạng, xác nhận 8080, 9091, 3000–3002 và 5432 không mở. Rồi thử
bằng trình duyệt:

- [ ] Đăng nhập trang admin, tải lại trang vẫn còn đăng nhập (cookie đúng)
- [ ] Đặt một đơn COD ở cửa hàng
- [ ] Trong khoảng 10 giây, đơn hiện ở trang của nhà bán (worker đang chạy)
- [ ] Hủy đơn thử

Kiểm hàng đợi event và sổ cái:

```sql
-- Event chưa phát: phải về 0 sau vài giây.
SELECT count(*) FROM event_outbox WHERE published_at IS NULL AND dead_lettered_at IS NULL;

-- Event hỏng hẳn: phải là 0 dòng. Lý do nằm ở last_error.
SELECT event_type, last_error, dead_lettered_at FROM event_outbox
 WHERE dead_lettered_at IS NOT NULL ORDER BY dead_lettered_at DESC LIMIT 20;

-- Bút toán lệch nợ/có: phải là 0 dòng.
SELECT entry_id FROM ledger_line GROUP BY entry_id, currency
HAVING sum(CASE direction WHEN 'DEBIT' THEN amount ELSE -amount END) <> 0;
```

---

## 8. Giám sát

Chép `gouse/deploy/prometheus/` sang máy Prometheus và sửa `targets` thành địa chỉ
nội bộ của API và worker. **Giữ nguyên hai tên `gouse-api` và `gouse-worker`**: luật
cảnh báo lọc theo chúng, đổi tên thì cảnh báo im lặng mà không báo lỗi.

Bốn cảnh báo phải có người nhận ngay:

| Cảnh báo | Nghĩa là |
|---|---|
| `WorkerDown`, `WorkerLoopStalled` | Đơn không được xử lý |
| `OutboxDeadLettered` | Một việc sau đơn hàng đã hỏng hẳn, cần người xem |
| `PaymentReconcileMismatch` | Đã thu tiền mà đơn chưa cập nhật |
| `APIHighErrorRate` | Khách đang gặp lỗi |

Log là JSON trên stdout, xem bằng `journalctl -u gouse-api -o cat`. Log của API và
worker có email khách và nội dung thư, nên giới hạn người đọc và đặt thời hạn lưu.

Chi tiết từng cảnh báo: [observability.md](observability.md).

---

## 9. Sao lưu

Bật lưu WAL liên tục (hoặc PITR của nhà cung cấp) theo [backup.md](backup.md).
Tối thiểu, chạy hằng ngày và trước mỗi lần triển khai:

```bash
pg_dump -Fc -d "$DATABASE_URL" -f "gouse-$(date +%Y%m%d-%H%M).dump"
```

Thử khôi phục vào một database khác, mỗi tháng một lần:

```bash
createdb gouse_restore
pg_restore --no-owner --exit-on-error -d gouse_restore gouse-....dump
psql -d gouse_restore -c 'SELECT version, dirty FROM schema_migrations'
```

Bản sao lưu không chứa `ENCRYPTION_KEY`. Khôi phục mà thiếu khóa thì số tài khoản
ngân hàng không đọc lại được.

---

## 10. Triển khai bản mới

1. CI của commit xanh, đã thử trên staging.
2. Đọc các migration mới. Bản cũ vẫn đang chạy trong lúc migration áp vào, nên
   migration không được xóa hay đổi tên thứ bản cũ còn dùng (xem
   [deployment.md](deployment.md) mục 5).
3. Sao lưu (mục 9).
4. Chép bản mới vào `/opt/gouse/releases/<phiên bản>/`.
5. Áp migration (mục 4).
6. Chuyển bản và khởi động lại:

   ```bash
   ln -sfn /opt/gouse/releases/<phiên bản> /opt/gouse/current
   systemctl restart gouse-api && curl -fsS --retry 10 --retry-connrefused \
     --retry-delay 1 http://127.0.0.1:8080/health/ready
   systemctl restart gouse-worker gouse-web@admin gouse-web@storefront gouse-web@seller
   ```

7. Kiểm theo mục 7 và theo dõi 30 phút.

Với một bản API, bước 6 làm gián đoạn vài giây. Cả hai tiến trình chờ việc đang dở
xong rồi mới tắt. Muốn không gián đoạn thì chạy hai bản API sau nginx và khởi động
lại từng bản; worker vẫn chỉ một.

---

## 11. Lùi bản

```bash
ln -sfn /opt/gouse/releases/<phiên bản trước> /opt/gouse/current
systemctl restart gouse-api gouse-worker gouse-web@admin gouse-web@storefront gouse-web@seller
```

**Không lùi migration.** `migrate down` xóa cột cùng dữ liệu vừa ghi vào đó. Nếu
bản cũ không chạy được với schema mới thì sửa tiếp bằng một bản mới. Khôi phục từ
bản sao lưu là lựa chọn cuối cùng, vì nó mất mọi đơn đặt sau thời điểm sao lưu.

Migration hỏng giữa chừng thì `migrate version` in kèm chữ `dirty`, và mọi lần
`up` sau bị từ chối. Xem lỗi, sửa schema về đúng trạng thái của một phiên bản xác
định, rồi `migrate ... force <số phiên bản đó>`. `force` chỉ sửa con số, không sửa
schema.

---

## 12. Sự cố hay gặp

| Triệu chứng | Nguyên nhân thường gặp |
|---|---|
| API thoát ngay, in `cấu hình không hợp lệ` | Thiếu biến ở mục 2. Thông báo liệt kê mọi lỗi cùng lúc |
| Web mở được nhưng không có dữ liệu, log API sạch | `AUTH_ALLOWED_ORIGINS` sai, hoặc web build thiếu `NEXT_PUBLIC_API_URL`. Xem console trình duyệt |
| Tải lại trang là bị đăng xuất | Không chạy HTTPS, hoặc API khác miền gốc với web |
| Đơn đặt xong đứng yên | Worker không chạy, hoặc event hỏng: xem `last_error` ở mục 7 |
| Nhiều khách cùng bị báo "thao tác quá nhanh" | Proxy không gửi IP thật, mọi khách bị tính chung một địa chỉ |
| Nhà bán đã duyệt vẫn bị 403 | Chưa xác minh ngân hàng hoặc chưa kích hoạt (mục 6.4), hoặc chưa đăng nhập lại |
| Đổi chi phí hãng vận chuyển hay nhịp đối soát mà không có tác dụng | Chưa khởi động lại worker |

Sự cố lớn hơn: [disaster-recovery.md](disaster-recovery.md).
