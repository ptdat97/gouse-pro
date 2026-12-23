import { expect, test } from "@playwright/test";

import { watchApi } from "./network-errors";

/**
 * Bộ lọc màu của danh mục.
 *
 * # Vì sao qua trình duyệt thật
 *
 * Logic lọc đã có test ở backend — và có cả một bài bắt HAI KHO phải trả
 * lời giống nhau (`TestBothStoresFilterVariantsAlike`). Lặp lại chúng ở đây là
 * trả giá đắt cho cùng một câu trả lời.
 *
 * Ba thứ chỉ chỗ này thấy được:
 *
 *	tham số có RỜI trình duyệt không   mảng `color` phải ghép bằng dấu
 *	                                   phẩy trước khi lên dây. Ghép sai
 *	                                   thì client biên dịch được, máy chủ
 *	                                   bỏ qua tham số, và danh mục trả về
 *	                                   ĐỦ — trông hệt như "không có lỗi"
 *	Suspense quanh useSearchParams     thiếu nó thì `next build` hỏng,
 *	                                   còn `next dev` vẫn chạy ngon
 *	trạng thái sống qua tải lại        bộ lọc ở URL chứ không ở useState
 *
 * # Không giả định danh mục có màu gì
 *
 * Dữ liệu mẫu đổi theo từng lần nạp. Bài test đọc danh sách TRƯỚC và SAU
 * khi lọc rồi so hai tập với nhau, thay vì chờ một tên sản phẩm cụ thể.
 */

type Page = import("@playwright/test").Page;

const isCatalogRequest = (u: string) =>
  new URL(u).pathname === "/api/v1/products" && !u.includes("ids=");

/**
 * Chạy `action` rồi chờ ĐÚNG lượt gọi danh mục mà nó gây ra.
 *
 * # Vì sao không dùng `networkidle`
 *
 * Bản đầu của bài này dùng `waitForLoadState("networkidle")` sau mỗi cú
 * bấm, và nó trả về NGAY — lượt gọi mới chưa kịp bắt đầu. Mỗi lần đọc
 * danh sách đều là dữ liệu CŨ, nên vòng lặp không bao giờ thấy danh mục
 * thu hẹp, và bài test tự `skip` chính mình.
 *
 * Một bài bị bỏ qua trông hệt như một bài đã chạy: bộ chạy in màu xanh,
 * tổng số tăng lên, và không ai đọc chữ "skipped".
 *
 * Chờ đúng response thì vừa xác định vừa cho ta đọc luôn tham số ĐÃ RỜI
 * trình duyệt — thứ bài này tồn tại để kiểm.
 */
async function actAndWaitForCatalog(page: Page, action: () => Promise<void>) {
  const [res] = await Promise.all([
    page.waitForResponse((r) => isCatalogRequest(r.url()) && r.request().method() === "GET"),
    action(),
  ]);
  const body = (await res.json()) as { data?: unknown[] };
  const expectedCount = body.data?.length ?? 0;

  // Chờ React vẽ xong đúng số thẻ ấy — `toHaveCount` tự thử lại.
  await expect(page.locator(".card__name")).toHaveCount(expectedCount);
  return {
    name: await page.locator(".card__name").allTextContents(),
    colorParam: new URL(res.url()).searchParams.get("color"),
  };
}

async function catalogFitsOnePage(page: Page): Promise<boolean> {
  const api = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
  const res = await page.request.get(`${api}/api/v1/products?limit=24`);
  return !((await res.json()) as { pagination: { has_more: boolean } }).pagination.has_more;
}

async function openCatalog(page: Page, path: string) {
  return actAndWaitForCatalog(page, async () => {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: "Sản phẩm" })).toBeVisible();
  });
}

test("lọc màu THU HẸP danh mục, và trạng thái sống qua tải lại", async ({ page }) => {
  const failures = watchApi(page);

  const { name: allNames } = await openCatalog(page, "/");

  // Danh mục rỗng là trạng thái duy nhất bỏ qua được: không có hàng thì
  // không bộ lọc nào chứng minh được gì. Mọi trường hợp khác phải ĐỎ.
  test.skip(allNames.length === 0, "danh mục rỗng — không có gì để lọc");

  // Tìm một màu THỰC SỰ thu hẹp được: bấm lần lượt cho tới khi số sản
  // phẩm giảm. Không hardcode "Đen" vì dữ liệu mẫu có thể không có màu ấy.
  const button = page.locator("button.mau");
  const swatchCount = await button.count();
  expect(swatchCount, "bộ lọc màu phải hiện ra").toBeGreaterThan(0);

  // Tìm một màu ĐỔI được kết quả. Không hardcode "Đen": dữ liệu mẫu có
  // thể không có màu ấy.
  //
  // Điều kiện là ĐỔI, không phải THU HẸP. Nếu cả danh mục chỉ có một nhóm
  // màu thì không màu nào thu hẹp được — nhưng mọi màu KHÁC phải trả về
  // rỗng, và đó vẫn là bằng chứng bộ lọc đang chạy.
  let filtered: string[] | null = null;
  let colorName = "";
  let param: string | null = null;
  for (let i = 0; i < swatchCount; i++) {
    const n = button.nth(i);
    colorName = (await n.textContent())?.trim() ?? "";
    const out = await actAndWaitForCatalog(page, () => n.click());
    if (out.name.join("|") !== allNames.join("|")) {
      filtered = out.name;
      param = out.colorParam;
      break;
    }
    await actAndWaitForCatalog(page, () => n.click()); // tắt đi, thử màu kế tiếp
  }

  // KHÔNG `test.skip` ở đây.
  //
  // Bản đầu viết `test.skip(filtered === null, …)`, và khi tôi cố tình phá
  // `listProducts` để nó không gửi mảng lên dây, bài này BỎ QUA chính nó
  // thay vì đỏ — bộ chạy in "2 passed, 1 skipped" và trông như đã xanh.
  //
  // Mười bốn màu mà không màu nào đổi được kết quả nghĩa là bộ lọc không
  // tới được máy chủ. Đó là chính lỗi bài này sinh ra để bắt.
  expect(
    filtered,
    `bấm đủ ${swatchCount} màu mà danh mục không đổi — bộ lọc không tới máy chủ`,
  ).not.toBeNull();

  // Tham số PHẢI rời trình duyệt. Đây là chỗ hỏng im lặng: mảng không
  // ghép thành chuỗi thì máy chủ bỏ qua và danh mục trả về ĐỦ — trông hệt
  // như không có lỗi.
  expect(param, "tham số color phải nằm trong request thật").toBeTruthy();
  expect(new URL(page.url()).searchParams.get("color")).toBe(param);

  // Kết quả lọc phải là TẬP CON, không phải một danh sách khác: lọc chỉ
  // được BỚT đi, không được mang về thứ danh mục đầy đủ không có.
  //
  // Chỉ so được khi danh mục đầy đủ nằm gọn trong MỘT trang.
  if (await catalogFitsOnePage(page)) {
    for (const t of filtered!) expect(allNames).toContain(t);
  }

  await expect(
    page.getByRole("button", { name: colorName }),
  ).toHaveAttribute("aria-pressed", "true");

  // Tải lại: bộ lọc ở URL nên phải sống sót — cả kết quả lẫn nút đang bật.
  const afterReload = await actAndWaitForCatalog(page, () => page.reload().then(() => {}));
  expect(afterReload.name).toEqual(filtered);
  expect(afterReload.colorParam).toBe(param);
  await expect(
    page.getByRole("button", { name: colorName }),
  ).toHaveAttribute("aria-pressed", "true");

  expect(failures, "không request nào được hỏng").toEqual([]);
});

test("màu không có hàng nói ĐÚNG lý do, không nói cửa hàng trống", async ({ page }) => {
  // "Chưa có sản phẩm nào được đăng bán" trong lúc khách vừa lọc màu là
  // một câu SAI: nó khiến họ nghĩ cửa hàng trống chứ không nghĩ tới việc
  // bỏ bộ lọc.
  await page.goto("/?color=PURPLE,ORANGE,YELLOW,SILVER");
  await expect(page.getByRole("heading", { name: "Sản phẩm" })).toBeVisible();

  const emptyNotice = page.getByText("Không có sản phẩm nào khớp với lựa chọn");
  const inStock = page.locator(".card__name").first();

  // Một trong hai phải đúng: hoặc có hàng, hoặc thông báo nói rõ vì sao.
  await expect(emptyNotice.or(inStock)).toBeVisible({ timeout: 15_000 });
  if (await emptyNotice.isVisible()) {
    await expect(page.getByRole("button", { name: "Bỏ tất cả bộ lọc" })).toBeVisible();
    await expect(page.getByText("Chưa có sản phẩm nào được đăng bán")).toHaveCount(0);
  }
});

test("nhóm màu LẠ trong URL không lọc gì và không làm hỏng trang", async ({ page }) => {
  // `?color=CAM_VANG` là thứ ai cũng gõ được vào thanh địa chỉ. Gửi thẳng
  // lên máy chủ thì nó trả rỗng và khách thấy cửa hàng trống.
  const { name: allNames } = await openCatalog(page, "/");
  const junk = await openCatalog(page, "/?color=CAM_VANG");

  expect(junk.name).toEqual(allNames);

  // …và tham số rác KHÔNG được gửi lên máy chủ: gửi thẳng thì nó trả rỗng
  // và khách thấy cửa hàng trống.
  expect(junk.colorParam).toBeNull();
});
