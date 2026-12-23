"use client";

import { isApiError, listMyOrders, type MyOrders } from "@fc/api-client";
import { Alert, Badge, Button, Field, Input } from "@fc/ui";
import Link from "next/link";
import { useRouter } from "next/navigation";
import * as React from "react";

import { dateTime, money, orderStatusLabel } from "@/lib/format";
import { useShop } from "@/lib/shop";

/**
 * Đơn hàng: danh sách của khách đã đăng nhập, và form tra cứu.
 *
 * Form hiện cho CẢ HAI: khách có tài khoản vẫn có thể có đơn đặt lúc chưa đăng
 * nhập, và đơn ấy không nằm trong danh sách.
 */
export default function OrdersPage() {
  const { me, authLoading } = useShop();
  // Chưa biết khách là ai thì chờ: hiện form rồi thay bằng danh sách làm trang
  // nhảy ngay lúc khách định bấm.
  if (authLoading) return <p className="muted">Đang tải…</p>;
  return (
    <div>
      {me && <MyOrderList />}
      <OrderLookup heading={me ? "h2" : "h1"} />
    </div>
  );
}

function MyOrderList() {
  const { api } = useShop();
  const [orders, setOrders] = React.useState<MyOrders["data"] | null>(null);
  const [cursor, setCursor] = React.useState<string | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const [busy, setBusy] = React.useState(false);

  const load = React.useCallback(
    async (after?: string) => {
      setBusy(true);
      setError(null);
      try {
        const page = await listMyOrders(api, { cursor: after });
        setOrders((shown) => (after ? [...(shown ?? []), ...(page.data ?? [])] : page.data ?? []));
        setCursor(page.pagination?.next_cursor ?? null);
      } catch (e) {
        setError(isApiError(e) ? e.message : "Không tải được danh sách đơn hàng");
      } finally {
        setBusy(false);
      }
    },
    [api],
  );

  React.useEffect(() => {
    void load();
  }, [load]);

  return (
    <section>
      <h1>Đơn hàng của tôi</h1>
      {/* Lỗi KHÁC "chưa có đơn": nhầm hai thứ là bảo khách họ chưa mua gì. */}
      {error && <Alert tone="danger">{error}</Alert>}
      {!orders && busy && <p className="muted">Đang tải…</p>}
      {orders?.length === 0 && <p className="muted">Bạn chưa có đơn hàng nào.</p>}

      {orders && orders.length > 0 && (
        <ul className="lines">
          {orders.map((o) => (
            <li key={o.id} className="line">
              <div>
                <Link href={`/orders/${o.order_number}`}>{o.order_number}</Link>{" "}
                <Badge>{orderStatusLabel(o.status)}</Badge>
                <div className="muted">
                  Đặt lúc {dateTime(o.placed_at)}
                  {o.item_count ? ` · ${o.item_count} món` : ""}
                </div>
              </div>
              <div>{money(o.total)}</div>
            </li>
          ))}
        </ul>
      )}

      {(cursor || (error && !orders)) && (
        <div className="actions">
          <Button disabled={busy} onClick={() => void load(cursor ?? undefined)}>
            {cursor ? "Xem thêm" : "Thử lại"}
          </Button>
        </div>
      )}
    </section>
  );
}

/**
 * Tra cứu đơn hàng.
 *
 * # Vì sao là một FORM chứ không phải danh sách
 *
 * Khách VÃNG LAI không có tài khoản, nên không có "đơn hàng của tôi" để
 * liệt kê — họ chứng minh quyền xem bằng mã đơn + số điện thoại. Đó cũng là
 * cặp thông tin duy nhất họ có: mã đơn nằm trong email xác nhận.
 *
 * Số điện thoại KHÔNG lưu ở đây, chỉ chuyển qua trang chi tiết trong một
 * lần điều hướng.
 */
function OrderLookup({ heading: Heading }: { heading: "h1" | "h2" }) {
  const router = useRouter();
  const [orderNumber, setOrderNumber] = React.useState("");
  const [phone, setPhone] = React.useState("");

  function onSubmit(e: React.FormEvent) {
    e.preventDefault();
    const key = orderNumber.trim();
    if (!key) return;
    router.push(
      `/orders/${encodeURIComponent(key)}?phone=${encodeURIComponent(phone.trim())}`,
    );
  }

  return (
    <div>
      <Heading>Tra cứu đơn hàng</Heading>
      <p className="muted">
        Nhập mã đơn trong email xác nhận và số điện thoại bạn đã dùng khi đặt.
      </p>

      <form onSubmit={onSubmit} className="stack" style={{ maxWidth: 420 }}>
        <Field label="Mã đơn hàng" htmlFor="order_number" hint="Ví dụ: FC-2026-08-000001">
          <Input
            id="order_number"
            value={orderNumber}
            onChange={(e) => setOrderNumber(e.target.value)}
            required
          />
        </Field>

        <Field label="Số điện thoại" htmlFor="phone">
          <Input
            id="phone"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            required
          />
        </Field>

        <div className="actions">
          <Button type="submit">Tra cứu</Button>
        </div>
      </form>
    </div>
  );
}
