import { expect, test, type Page } from "@playwright/test";

import { watchApi } from "./network-errors";

/**
 * Ba việc máy chủ làm được từ lâu mà không trang nào gọi (P3-104): xem lại đơn
 * của mình, lưu yêu thích, nhập mã giảm giá.
 */

async function login(page: Page) {
  await page.getByLabel("Email").fill("khach@gouse.test");
  await page.getByLabel("Mật khẩu").fill("Gouse@Test2026");
  await page.getByRole("button", { name: "Đăng nhập" }).click();
  await expect(page).not.toHaveURL(/dang-nhap/, { timeout: 10_000 });
}

async function openCheckout(page: Page) {
  await page.goto("/");
  await page.locator("a.card__link").first().click();
  await page.locator('input[name="offer"]').first().check();
  await page.getByRole("button", { name: "Thêm vào giỏ" }).click();
  await page.waitForURL("**/cart");
  await page.getByRole("button", { name: "Tiến hành thanh toán" }).click();
  await page.waitForURL("**/checkout");
}

test("mã giảm giá sai báo lý do tại ô nhập, và không chặn đặt hàng", async ({ page }) => {
  const failures = watchApi(page);
  await openCheckout(page);
  await page.getByLabel("Email").fill("coupon-e2e@example.com");
  await page.getByLabel("Số điện thoại").fill("0900104999");
  await page.getByRole("button", { name: "Tiếp tục" }).click();

  const apply = page.getByRole("button", { name: "Áp dụng mã" });
  await expect(apply).toBeDisabled();
  await page.getByLabel("Mã giảm giá").fill("KHONG-CO-MA-NAY");
  await apply.click();
  await expect(page.getByText("Mã giảm giá không tồn tại")).toBeVisible();
  await expect(page.getByText(/Đang dùng mã/)).toHaveCount(0);

  // Nhập địa chỉ rồi vẫn đặt được như thường.
  await page.getByLabel("Người nhận").fill("Khách Thử Mã");
  await page.getByLabel("Số điện thoại").fill("0900104999");
  await page.getByLabel("Địa chỉ").fill("1 Đường Thử");
  await page.getByLabel("Tỉnh/Thành phố").fill("TP.HCM");
  await page.getByRole("button", { name: "Lưu địa chỉ" }).click();
  await page.getByLabel("Hình thức").selectOption("STANDARD");
  await page.getByRole("button", { name: "Đặt hàng" }).click();
  await page.waitForURL("**/orders/**", { timeout: 15_000 });

  expect(failures.map((f) => f.description)).toEqual([]);
});

test("khách đã đăng nhập thấy đơn vừa đặt trong danh sách của mình", async ({ page }) => {
  const failures = watchApi(page);
  await page.goto("/dang-nhap");
  await login(page);
  await openCheckout(page);
  await page.getByLabel("Người nhận").fill("Trần Thị B");
  await page.getByLabel("Số điện thoại").fill("0911222333");
  await page.getByLabel("Địa chỉ").fill("5 Lê Lợi");
  await page.getByLabel("Tỉnh/Thành phố").fill("TP.HCM");
  await page.getByRole("button", { name: "Lưu địa chỉ" }).click();
  await page.getByLabel("Hình thức").selectOption("STANDARD");
  await page.getByRole("button", { name: "Đặt hàng" }).click();
  await page.waitForURL("**/orders/FC-**", { timeout: 15_000 });
  const orderNumber = new URL(page.url()).pathname.split("/").pop()!;

  await page.getByRole("link", { name: "Đơn hàng", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Đơn hàng của tôi" })).toBeVisible();
  const row = page.getByRole("link", { name: orderNumber });
  await expect(row).toHaveCount(1);
  await row.click();
  await expect(page.getByRole("heading", { name: `Đơn ${orderNumber}` })).toBeVisible();

  expect(failures.map((f) => f.description)).toEqual([]);
});

test("đăng nhập không đưa khách sang trang lạ", async ({ page }) => {
  await page.goto("/dang-nhap?next=https://example.com/");
  await login(page);
  await expect(page).toHaveURL(/\/tai-khoan$/);
});

test("khách vãng lai được mời đăng nhập rồi quay lại đúng món để lưu", async ({ page }) => {
  await page.goto("/orders");
  await expect(page.getByRole("heading", { name: "Tra cứu đơn hàng" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Đơn hàng của tôi" })).toHaveCount(0);

  await page.goto("/");
  await page.locator("a.card__link").first().click();
  await expect(page.getByRole("heading", { name: "Nhà bán" })).toBeVisible();
  const productUrl = page.url();
  await page.getByRole("link", { name: "Đăng nhập để lưu yêu thích" }).click();
  await login(page);
  await expect(page).toHaveURL(productUrl);

  // Tài khoản này dùng chung: đưa về "chưa lưu" trước khi đo.
  const save = page.getByRole("button", { name: "Lưu yêu thích" });
  const unsave = page.getByRole("button", { name: "Bỏ yêu thích" });
  await expect(save.or(unsave)).toBeEnabled();
  if (await unsave.isVisible()) await unsave.click();

  await save.click();
  await expect(unsave).toBeEnabled();
  // Tải lại: trạng thái phải đọc từ MÁY CHỦ.
  await page.reload();
  await expect(unsave).toBeEnabled();
  await unsave.click();
  await expect(save).toBeEnabled();
  await page.reload();
  await expect(save).toBeEnabled();
});
