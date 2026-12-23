import { expect, test, type Page } from "@playwright/test";

const API = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
const ADMIN_URL = process.env.ADMIN_URL ?? "http://localhost:3000";
const SELLER_URL = process.env.SELLER_URL ?? "http://localhost:3002";
const ADMIN_EMAIL = process.env.ADMIN_EMAIL ?? "admin@gouse.test";
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD ?? "Gouse@Test2026";
const APPLICANT_PASSWORD = "MatKhauDuDai@2026";
const ACCOUNT_NUMBER = "1903888777666";

/**
 * Đưa một hồ sơ nhà bán từ lúc mới nộp tới lúc chủ gian hàng vào được.
 *
 * Đường này từng đứt ở ba chỗ mà không nơi nào báo: trang quản trị không có nút
 * đưa hồ sơ vào hàng đợi, không có nút xác minh, và không ai cấp quyền.
 */

const newKey = () => ({ "Idempotency-Key": crypto.randomUUID() });

async function applyAsSeller(page: Page) {
  const suffix = Date.now().toString(36);
  const email = `chushop-${suffix}@example.com`;
  const shopName = `Shop Kich Hoat ${suffix}`;
  const account = { email, password: APPLICANT_PASSWORD };

  const registered = await page.request.post(`${API}/api/v1/auth/register`, {
    headers: newKey(),
    data: account,
  });
  expect(registered.status(), await registered.text()).toBe(201);
  const session = await (
    await page.request.post(`${API}/api/v1/auth/login`, { data: account })
  ).json();

  const applied = await page.request.post(`${API}/api/v1/sellers`, {
    headers: { ...newKey(), Authorization: `Bearer ${session.access_token}` },
    data: {
      seller_type: "BUSINESS",
      business_name: shopName,
      contact_email: email,
      contact_phone: "0900112233",
      bank_account: {
        bank_code: "VCB",
        account_number: ACCOUNT_NUMBER,
        account_holder: "SHOP KICH HOAT",
      },
    },
  });
  expect(applied.status(), await applied.text()).toBe(201);
  // Bỏ phiên của người nộp: trang quản trị phải bắt đầu từ form đăng nhập.
  await page.context().clearCookies();
  return { email, shopName };
}

async function logIn(page: Page, url: string, email: string, password: string) {
  await page.goto(url);
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Mật khẩu/i).fill(password);
  await page.getByRole("button", { name: /Đăng nhập/i }).click();
}

test("hồ sơ mới nộp đi tới lúc chủ gian hàng vào được", async ({ page }) => {
  const { email, shopName } = await applyAsSeller(page);

  await logIn(page, ADMIN_URL, ADMIN_EMAIL, ADMIN_PASSWORD);
  await page.getByRole("link", { name: "Nhà bán" }).click();
  await page.getByLabel("Trạng thái").selectOption("APPLIED");
  await page.getByText(shopName).click();

  // Mới nộp thì chưa có nút duyệt: bấm vào chỉ nhận lỗi.
  await expect(page.getByRole("button", { name: "Duyệt hồ sơ" })).toHaveCount(0);
  await page.getByRole("button", { name: "Chuyển sang chờ duyệt" }).click();
  await page.getByRole("button", { name: "Duyệt hồ sơ" }).click();
  await expect(page.getByText("Chờ xác minh tài khoản ngân hàng")).toBeVisible();
  await expect(
    page.getByRole("button", { name: "Kích hoạt gian hàng" }),
  ).toHaveCount(0);

  await expect(page.getByText(ACCOUNT_NUMBER)).toHaveCount(0);
  await page.getByRole("button", { name: "Xem số tài khoản" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel(/Lý do/).fill("Lấy số để chuyển khoản thử xác minh");
  await dialog.getByRole("button", { name: "Xem số tài khoản" }).click();
  await expect(page.getByText(ACCOUNT_NUMBER)).toBeVisible();

  await page.getByRole("button", { name: "Xác nhận đã xác minh" }).click();
  await dialog.getByLabel(/Lý do/).fill("Chuyển thử 1.000đ, tên người nhận khớp");
  await dialog.getByRole("button", { name: "Xác nhận đã xác minh" }).click();
  await expect(page.getByText("Đã xác minh tài khoản ngân hàng")).toBeVisible();

  await page.getByRole("button", { name: "Kích hoạt gian hàng" }).click();
  await expect(page.getByText("Gian hàng đã mở")).toBeVisible();

  await page.context().clearCookies();
  await logIn(page, SELLER_URL, email, APPLICANT_PASSWORD);
  await expect(page.getByText(email).first()).toBeVisible();
  const offers = page.waitForResponse((r) => r.url().includes("/api/v1/seller/offers"));
  await page.goto(`${SELLER_URL}/offers`);
  expect((await offers).status()).toBe(200);
});
