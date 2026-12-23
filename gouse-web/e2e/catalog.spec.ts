import { expect, test, type Page } from "@playwright/test";

import { watchApi } from "./network-errors";

/**
 * Tới được MỌI sản phẩm đang bán bằng thao tác trên trang: tìm, lọc, xem thêm.
 *
 * Quy tắc lọc và phân trang đã kiểm ở backend. Bài này kiểm phần chỉ trình duyệt
 * thấy: ô tìm kiếm có tới máy chủ không, và Back có trả khách về đúng chỗ không.
 */

const API = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

interface CatalogPage {
  data: { id: string; name: string }[];
  pagination: { next_cursor: string | null };
}

async function allProducts(page: Page): Promise<CatalogPage["data"]> {
  const out: CatalogPage["data"] = [];
  let cursor = "";
  do {
    const res = await page.request.get(`${API}/api/v1/products?limit=100&cursor=${cursor}`);
    const body = (await res.json()) as CatalogPage;
    out.push(...body.data);
    cursor = body.pagination.next_cursor ?? "";
  } while (cursor);
  return out;
}

const cards = (page: Page) => page.locator("a.card__link");

test("bấm Xem thêm tới hết thì thấy đủ mọi sản phẩm, và Back giữ nguyên danh sách", async ({
  page,
}) => {
  const failures = watchApi(page);
  const all = await allProducts(page);
  test.skip(all.length <= 24, "danh mục gọn trong một trang — không có gì để lật");

  await page.goto("/");
  await expect(cards(page)).toHaveCount(24);
  const more = page.getByRole("button", { name: "Xem thêm" });
  for (let shown = 24; shown < all.length; ) {
    await more.click();
    shown = Math.min(shown + 24, all.length);
    await expect(cards(page)).toHaveCount(shown);
  }
  await expect(more).toHaveCount(0);

  const hrefs = await cards(page).evaluateAll((a) => a.map((x) => x.getAttribute("href")));
  expect(new Set(hrefs)).toEqual(new Set(all.map((p) => `/products/${p.id}`)));

  // Mở sản phẩm CUỐI rồi Back: không giữ danh sách thì khách rơi về trang đầu.
  await cards(page).last().click();
  await expect(page).toHaveURL(/\/products\//);
  await page.goBack();
  await expect(cards(page)).toHaveCount(all.length);
  await expect(cards(page).last()).toBeInViewport();

  expect(failures).toEqual([]);
});

test("tìm từ một trang khác, kết quả sống qua tải lại và bỏ bộ lọc cũ", async ({ page }) => {
  const failures = watchApi(page);
  const [first] = await allProducts(page);
  test.skip(!first, "danh mục rỗng");

  await page.goto("/cart");
  const box = page.getByRole("searchbox", { name: "Tìm sản phẩm" });
  await box.fill(first!.name);
  await box.press("Enter");

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(`Kết quả cho “${first!.name}”`);
  await expect(cards(page).first()).toContainText(first!.name);
  await page.reload();
  await expect(box).toHaveValue(first!.name);
  await expect(cards(page).first()).toContainText(first!.name);

  // Lọc rồi tìm từ khác: bộ lọc cũ phải biến mất, nếu không khách thấy rỗng.
  await page.locator("button.mau").first().click();
  await expect(page).toHaveURL(/color=/);
  await box.fill("khong-co-san-pham-nao-ten-nay");
  await page.getByRole("button", { name: "Tìm", exact: true }).click();
  await expect(page.getByText("Không tìm thấy sản phẩm nào có tên chứa")).toBeVisible();
  await expect(page).not.toHaveURL(/color=/);

  await page.goBack();
  await expect(box).toHaveValue(first!.name);
  expect(failures).toEqual([]);
});

test("mỗi danh mục và mỗi size được mời chọn đều lọc đúng", async ({ page }) => {
  const failures = watchApi(page);
  await page.goto("/");
  await expect(cards(page).first()).toBeVisible();

  const sizes = page.getByRole("region", { name: "Size" }).locator("button.choice");
  await expect(sizes.first()).toBeVisible();
  const label = (await sizes.first().textContent())!.trim();
  // Đọc tham số ĐÃ RỜI trình duyệt: quên gửi thì danh sách vẫn hiện đủ, trông như
  // không có lỗi.
  const [request] = await Promise.all([
    page.waitForRequest((r) => new URL(r.url()).pathname === "/api/v1/products"),
    sizes.first().click(),
  ]);
  expect(new URL(request.url()).searchParams.get("size")).toBe(label);
  await expect(sizes.first()).toHaveAttribute("aria-pressed", "true");
  await expect(page).toHaveURL(/size=/);
  await expect(cards(page).first()).toBeVisible();

  const categories = page.getByRole("region", { name: "Danh mục" });
  await categories.getByRole("button").first().click();
  await expect(page).toHaveURL(/category_id=cat_.*size=/);
  await expect(page.getByText("Không có sản phẩm nào khớp").or(cards(page).first())).toBeVisible();

  // Bấm lại thì bỏ chọn, về đúng trạng thái trước.
  await categories.locator('button.choice[aria-pressed="true"]').first().click();
  await expect(page).not.toHaveURL(/category_id=/);
  expect(failures).toEqual([]);
});

test("điện thoại: bộ lọc gập lại, mở ra lọc được và báo đang lọc mấy thứ", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto("/");
  await expect(cards(page).first()).toBeInViewport();

  const sizes = page.getByRole("region", { name: "Size" }).locator("button.choice");
  await expect(sizes.first()).toBeHidden();
  await page.getByRole("button", { name: "Bộ lọc" }).click();
  await sizes.first().click();
  await expect(page.getByRole("button", { name: "Bộ lọc (1)" })).toBeVisible();
});
