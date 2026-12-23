import { expect, test, type APIResponse, type Page } from "@playwright/test";

import { watchApi } from "./network-errors";

const API = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
const SELLER_URL = process.env.SELLER_URL ?? "http://localhost:3002";
const EMAIL = process.env.SELLER_EMAIL ?? "nhaban@example.com";
const PASSWORD = process.env.SELLER_PASSWORD ?? "mat-khau-du-dai-123";
const GUEST_PHONE = "0900777333";

/**
 * Khách vãng lai gửi yêu cầu trả hàng từ trang đơn hàng.
 *
 * Quyền đổi trả có ở máy chủ từ lâu mà không màn hình nào gọi tới, nên hai lỗi
 * HTTP 500 trên đường ấy nằm im. Bài này đi đúng đường khách đi.
 */

async function ok(name: string, res: APIResponse) {
  if (!res.ok()) {
    throw new Error(`${name}: HTTP ${res.status()} — ${(await res.text()).slice(0, 300)}`);
  }
  return res.json();
}

const newKey = () => ({ "Idempotency-Key": crypto.randomUUID() });

/** Dựng một đơn ĐÃ GIAO qua API, trả mã đơn hiển thị. */
async function deliverOrder(page: Page): Promise<string> {
  const http = page.request;
  const session = await ok(
    "nhà bán đăng nhập",
    await http.post(`${API}/api/v1/auth/login`, {
      headers: newKey(),
      data: { email: EMAIL, password: PASSWORD },
    }),
  );
  const seller = { Authorization: `Bearer ${session.access_token}` };

  // Hàng của CHÍNH nhà bán này: đơn của người khác thì họ không giao được.
  const offers = await ok("đọc hàng đang bán", await http.get(`${API}/api/v1/seller/offers`, { headers: seller }));
  const offer = offers.data.find((o: { is_sellable?: boolean }) => o.is_sellable);
  if (!offer) throw new Error("nhà bán không có món nào bán được");

  const cart = await ok(
    "thêm vào giỏ",
    await http.post(`${API}/api/v1/cart/items`, {
      headers: newKey(),
      data: { offer_id: offer.id, quantity: 2 },
    }),
  );
  const checkout = await ok(
    "mở phiên thanh toán",
    await http.post(`${API}/api/v1/checkout`, {
      headers: newKey(),
      data: {
        cart_id: cart.cart.id,
        guest_email: "return-e2e@example.com",
        guest_phone: GUEST_PHONE,
      },
    }),
  );
  await ok(
    "ghi địa chỉ giao",
    await http.patch(`${API}/api/v1/checkout/${checkout.id}/shipping-address`, {
      headers: newKey(),
      data: {
        recipient_name: "Người Nhận E2E",
        phone: GUEST_PHONE,
        street_address: "1 Đường Thử",
        ward: "Phường 1",
        district: "Quận 1",
        province: "TP.HCM",
        country_code: "VN",
      },
    }),
  );
  const placed = await ok(
    "hoàn tất phiên",
    await http.post(`${API}/api/v1/checkout/${checkout.id}/complete`, {
      headers: newKey(),
      data: { payment_method: "COD" },
    }),
  );
  const orderNumber: string = placed.order.order_number;
  const guest = { "X-Guest-Phone": GUEST_PHONE };

  // Worker tách đơn thực hiện từ event, nên phải chờ.
  let parcelNumber = "";
  await expect(async () => {
    const s = await ok("đọc gói giao", await http.get(`${API}/api/v1/orders/${orderNumber}/shipments`, { headers: guest }));
    parcelNumber = s.data[0]?.fulfillment_number ?? "";
    expect(parcelNumber, "worker chưa tách đơn thực hiện — cmd/worker có chạy không?").not.toBe("");
  }).toPass({ timeout: 30_000 });

  const work = await ok("đọc việc cần giao", await http.get(`${API}/api/v1/seller/fulfillment-orders`, { headers: seller }));
  const parcel = work.data.find((f: { fulfillment_number?: string }) => f.fulfillment_number === parcelNumber);
  if (!parcel) throw new Error(`không thấy gói ${parcelNumber} trong việc của nhà bán: ${JSON.stringify(work.data[0])}`);

  await ok(
    "bàn giao",
    await http.post(`${API}/api/v1/seller/fulfillment-orders/${parcel.id}/ship`, {
      headers: { ...seller, ...newKey() },
      data: { shipping_provider: "GHN", tracking_number: `RET${Date.now()}` },
    }),
  );
  await ok(
    "xác nhận đã giao",
    await http.post(`${API}/api/v1/seller/fulfillment-orders/${parcel.id}/deliver`, {
      headers: { ...seller, ...newKey() },
    }),
  );
  await expect(async () => {
    const o = await ok("đọc đơn", await http.get(`${API}/api/v1/orders/${orderNumber}`, { headers: guest }));
    expect(o.can_return, "đơn chưa ghi nhận đã giao").toBe(true);
  }).toPass({ timeout: 30_000 });

  return orderNumber;
}

test("khách vãng lai gửi yêu cầu trả một phần, rồi vẫn trả được phần còn lại", async ({ page }) => {
  test.setTimeout(120_000);
  const orderNumber = await deliverOrder(page);
  const failures = watchApi(page);

  await page.goto(`/orders/${orderNumber}?phone=${GUEST_PHONE}`);
  await page.getByRole("button", { name: "Trả hàng trong gói này" }).click();

  const form = page.getByRole("form", { name: "Yêu cầu trả hàng" });
  const send = form.getByRole("button", { name: "Gửi yêu cầu trả hàng" });
  await expect(send).toBeDisabled();
  await form.getByRole("checkbox").first().check();
  await expect(send, "chưa chọn lý do thì chưa gửi được").toBeDisabled();
  await form.getByLabel("Số lượng trả").selectOption("1");
  await form.getByLabel("Lý do trả").selectOption("SIZE_TOO_SMALL");
  await form.getByLabel(/Mô tả thêm/).fill("Vai chật");
  await send.click();

  const requests = page.locator("section.panel").filter({
    has: page.getByRole("heading", { name: "Yêu cầu trả hàng" }),
  });
  await expect(requests.getByText("Chờ nhà bán duyệt")).toBeVisible();
  await expect(requests.getByText(/SL 1 · Mặc chật/)).toBeVisible();

  // Tải lại: yêu cầu phải đọc từ MÁY CHỦ, không phải trạng thái của trang.
  await page.reload();
  await expect(requests.getByText("Chờ nhà bán duyệt")).toBeVisible();

  // Mua hai, đã xin một: còn đúng một, nên không còn gì để chọn số lượng.
  await page.getByRole("button", { name: "Trả hàng trong gói này" }).click();
  await form.getByRole("checkbox").first().check();
  await expect(form.getByLabel("Số lượng trả")).toHaveCount(0);
  await form.getByLabel("Lý do trả").selectOption("CHANGED_MIND");
  await send.click();

  await expect(requests.getByText("Chờ nhà bán duyệt")).toHaveCount(2);
  await expect(page.getByRole("button", { name: "Trả hàng trong gói này" })).toHaveCount(0);

  expect(failures.map((f) => f.description)).toEqual([]);
});

test("mất mạng rồi gửi lại thì chỉ có MỘT yêu cầu", async ({ page }) => {
  test.setTimeout(120_000);
  const orderNumber = await deliverOrder(page);
  await page.goto(`/orders/${orderNumber}?phone=${GUEST_PHONE}`);

  // Máy chủ GHI xong rồi phản hồi mới mất — lúc khách không biết đã gửi chưa.
  let dropped = false;
  await page.route("**/returns", async (route) => {
    if (route.request().method() === "POST" && !dropped) {
      dropped = true;
      await route.fetch();
      await route.abort("connectionreset");
      return;
    }
    await route.continue();
  });

  await page.getByRole("button", { name: "Trả hàng trong gói này" }).click();
  const form = page.getByRole("form", { name: "Yêu cầu trả hàng" });
  await form.getByRole("checkbox").first().check();
  await form.getByLabel("Lý do trả").selectOption("DEFECTIVE");
  await form.getByRole("button", { name: "Gửi yêu cầu trả hàng" }).click();
  await expect(form.getByText(/bấm gửi lại là an toàn/)).toBeVisible();

  await form.getByRole("button", { name: "Gửi yêu cầu trả hàng" }).click();
  await expect(page.getByText("Chờ nhà bán duyệt")).toHaveCount(1);
  await page.reload();
  await expect(page.getByText("Chờ nhà bán duyệt")).toHaveCount(1);
});

/**
 * Nhà bán đi hết đường: duyệt → nhận hàng → kiểm định.
 *
 * Biểu mẫu kiểm định từng KHÔNG BAO GIỜ hiện: máy chủ trả `PENDING`, trang hiểu
 * là đã kiểm. Hàng trả lại nằm chết trong kho, và mọi test ở máy chủ vẫn xanh.
 */
test("nhà bán nhận hàng trả lại rồi ghi được kết quả kiểm định", async ({ page }) => {
  test.setTimeout(60_000);
  const orderNumber = await deliverOrder(page);
  const guest = { "X-Guest-Phone": GUEST_PHONE };
  const order = await ok("đọc đơn", await page.request.get(`${API}/api/v1/orders/${orderNumber}`, { headers: guest }));
  const created = await ok(
    "xin trả hàng",
    await page.request.post(`${API}/api/v1/orders/${order.id}/returns`, {
      headers: { ...guest, ...newKey() },
      data: {
        lines: order.lines.map((l: { order_line_id: string }) => ({
          order_line_id: l.order_line_id,
          quantity: 1,
          reason_code: "DEFECTIVE",
        })),
      },
    }),
  );

  // `deliverOrder` đã đăng nhập nhà bán: cookie phiên dùng chung với trang.
  const failures = watchApi(page);
  await page.goto(`${SELLER_URL}/returns`);

  await expect(page.getByRole("heading", { name: "Trả hàng" })).toBeVisible({ timeout: 15_000 });
  const card = page.locator("section.panel").filter({ hasText: created.return.id });
  await card.getByRole("button", { name: "Duyệt" }).click();
  await card.getByRole("button", { name: "Đã nhận được hàng — hoàn tiền" }).click();

  const save = card.getByRole("button", { name: "Ghi kết quả kiểm định" });
  await expect(save, "chưa chọn kết quả thì chưa ghi được").toBeDisabled();
  await card.getByLabel("Hỏng", { exact: true }).check();
  await card.getByLabel(/Hỏng thế nào/).fill("Rách vai trái");
  await save.click();
  await expect(card.getByText(/Đã kiểm định:.*hỏng/)).toBeVisible();
  await expect(save).toHaveCount(0);

  expect(failures.map((f) => f.description)).toEqual([]);
});
