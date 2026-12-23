import { expect, test, type APIRequestContext, type Page } from "@playwright/test";

const API = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
const STOREFRONT_URL = process.env.STOREFRONT_URL ?? "http://localhost:3001";
const ADMIN_URL = process.env.ADMIN_URL ?? "http://localhost:3000";
const SELLER_URL = process.env.SELLER_URL ?? "http://localhost:3002";
const ADMIN_EMAIL = process.env.ADMIN_EMAIL ?? "admin@gouse.test";
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD ?? "Gouse@Test2026";
const REASON = "Khách báo hàng giả, thương hiệu đã xác nhận";

/**
 * Gỡ một sản phẩm vi phạm: khách đang có món đó trong giỏ thì không mua được nữa,
 * và nền tảng cho bán lại được.
 */

async function sellableProduct(page: Page) {
  const list = await (await page.request.get(`${API}/api/v1/products?limit=50`)).json();
  for (const product of list.data) {
    const offers = await (
      await page.request.get(`${API}/api/v1/products/${product.id}/offers`)
    ).json();
    const offer = offers.data?.find((o: { is_sellable: boolean }) => o.is_sellable);
    if (offer) return { id: product.id as string, name: product.name as string, offerId: offer.id };
  }
  throw new Error("không có sản phẩm nào mua được");
}

test("gỡ sản phẩm: giỏ của khách báo không còn bán, rồi cho bán lại", async ({ browser }) => {
  const customer = await (await browser.newContext()).newPage();
  const staff = await (await browser.newContext()).newPage();

  await customer.goto(STOREFRONT_URL);
  const product = await sellableProduct(customer);
  await customer.goto(`${STOREFRONT_URL}/products/${product.id}`);
  await customer.getByRole("button", { name: /Thêm vào giỏ/ }).first().click();
  await expect(customer).toHaveURL(/\/cart/);

  await staff.goto(ADMIN_URL);
  await staff.getByLabel(/Email/i).fill(ADMIN_EMAIL);
  await staff.getByLabel(/Mật khẩu/i).fill(ADMIN_PASSWORD);
  await staff.getByRole("button", { name: /Đăng nhập/i }).click();
  await staff.getByRole("link", { name: "Sản phẩm trên sàn" }).click();

  // Dán đúng liên kết khách gửi khi khiếu nại.
  await staff.getByLabel("Tìm sản phẩm").fill(`${STOREFRONT_URL}/products/${product.id}`);
  await staff.getByRole("button", { name: "Tìm", exact: true }).click();
  const card = staff.getByRole("region", { name: product.name });
  await expect(card).toHaveCount(1);
  await card.getByRole("button", { name: "Gỡ khỏi sàn" }).click();

  const dialog = staff.getByRole("dialog");
  await dialog.getByRole("textbox").fill(REASON);
  await dialog.getByRole("button", { name: "Gỡ sản phẩm" }).click();
  await expect(card.getByText("Đã gỡ", { exact: true })).toBeVisible();

  try {
    await customer.goto(`${STOREFRONT_URL}/cart`);
    await expect(customer.getByText("Không còn được bán")).toBeVisible();
    await customer.goto(`${STOREFRONT_URL}/products/${product.id}`);
    await expect(customer.getByText("Không tìm thấy sản phẩm")).toBeVisible();
  } finally {
    await card.getByRole("button", { name: "Cho bán lại" }).click();
    await staff.getByRole("dialog").getByRole("textbox").fill("Nhà bán đã nộp hóa đơn nhập hàng");
    await staff.getByRole("dialog").getByRole("button", { name: "Cho bán lại" }).click();
  }
  await expect(card.getByText("Đang bán", { exact: true })).toBeVisible();
  await customer.goto(`${STOREFRONT_URL}/cart`);
  await expect(customer.getByText("Không còn được bán")).toHaveCount(0);
});

async function call(request: APIRequestContext, token: string, path: string, data?: object) {
  const res = await request.post(`${API}/api/v1${path}`, {
    headers: {
      "Idempotency-Key": crypto.randomUUID(),
      ...(token && { Authorization: `Bearer ${token}` }),
    },
    data: data ?? {},
  });
  expect(res.ok(), `${path}: ${await res.text()}`).toBe(true);
  return res.json();
}

/** Dựng một gian hàng đã mở cùng một sản phẩm nháp, qua API. */
async function shopWithDraft(request: APIRequestContext) {
  const suffix = Date.now().toString(36);
  const email = `nhaptep-${suffix}@example.com`;
  const password = "MatKhauDuDai@2026";
  const login = async (account: object) =>
    (await call(request, "", "/auth/login", account)).access_token as string;

  await call(request, "", "/auth/register", { email, password });
  const shop = await call(request, await login({ email, password }), "/sellers", {
    seller_type: "BUSINESS",
    business_name: `Shop Nhap Tep ${suffix}`,
    contact_email: email,
    contact_phone: "0900112233",
    bank_account: {
      bank_code: "VCB",
      account_number: "1903888777666",
      account_holder: "SHOP NHAP TEP",
    },
  });

  const staff = await login({ email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  const shopId = shop.id ?? shop.seller?.id;
  for (const step of ["submit-review", "approve", "verify-bank-account", "activate"]) {
    await call(request, staff, `/admin/sellers/${shopId}/${step}`,
      step === "verify-bank-account" ? { reason: "Chuyển thử 1.000đ, tên người nhận khớp" } : {});
  }

  const seller = await login({ email, password });
  const read = async (path: string) =>
    (
      await request.get(`${API}/api/v1${path}`, { headers: { Authorization: `Bearer ${seller}` } })
    ).json();
  const name = `Túi thử nhập tệp ${suffix}`;
  const product = await call(request, seller, "/seller/products", {
    brand_id: (await read("/seller/brands")).data[0].id,
    category_id: (await read("/categories")).data[0].id,
    name,
    slug: `tui-nhap-tep-${suffix}`,
    description: "Dựng cho bài kiểm trình duyệt.",
    material_composition: "100% cotton",
    product_type: "BAG",
    gender_target: "UNISEX",
    images: ["https://cdn.example.com/a.jpg"],
  });
  return { email, password, name, productId: product.id as string, seller, staff, suffix };
}

test("nhà bán nhập biến thể từ tệp, ngừng bán và đọc lý do bị gỡ", async ({ page, request }) => {
  const shop = await shopWithDraft(request);
  const code = (n: number) => `NT-${shop.suffix}-${n}`.toUpperCase();
  await page.context().clearCookies();

  await page.goto(SELLER_URL);
  await page.getByLabel(/Email/i).fill(shop.email);
  await page.getByLabel(/Mật khẩu/i).fill(shop.password);
  await page.getByRole("button", { name: /Đăng nhập/i }).click();
  await page.getByRole("link", { name: /Sản phẩm/ }).click();
  await expect(page.getByText(shop.name)).toBeVisible();

  const upload = async (text: string) => {
    await page.getByLabel("Tệp CSV").setInputFiles({
      name: "bien-the.csv",
      mimeType: "text/csv",
      buffer: Buffer.from(text),
    });
  };
  await page.getByRole("button", { name: "Nhập từ tệp CSV" }).click();

  // Hai dòng cùng mã: máy chủ chỉ đúng dòng 3 của tệp, không dòng nào được nhập.
  await upload(`\ufeffMàu;Size;Mã SKU\r\nĐen;M;${code(1)}\r\nĐen;L;${code(1)}\r\n`);
  await page.getByRole("button", { name: "Nhập 2 biến thể" }).click();
  await expect(page.getByText(/Dòng 3, Mã SKU/)).toBeVisible();
  await expect(page.getByText("Chưa có biến thể nào")).toBeVisible();

  await upload(`Màu,Size,Mã SKU\nĐen,M,${code(1)}\nĐen,L,${code(2)}\n`);
  await page.getByRole("button", { name: "Nhập 2 biến thể" }).click();
  await expect(page.getByText(code(2))).toBeVisible();

  await page.getByRole("button", { name: "Gửi duyệt" }).click();
  await expect(page.getByText("Chờ duyệt", { exact: true })).toBeVisible();
  await call(request, shop.staff, `/admin/products/${shop.productId}/approve`);

  await page.reload();
  await page.getByRole("button", { name: "Ngừng bán" }).click();
  await expect(page.getByText("Tạm ngừng bán", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Bán lại" }).click();
  await expect(page.getByText("Đang bán", { exact: true })).toBeVisible();

  await call(request, shop.staff, `/admin/products/${shop.productId}/take-down`, { reason: REASON });
  await page.reload();
  await expect(page.getByText("Bị nền tảng gỡ", { exact: true })).toBeVisible();
  await expect(page.getByText(REASON)).toBeVisible();
  await expect(page.getByRole("button", { name: "Bán lại" })).toHaveCount(0);

  // Sửa theo lý do là đường quay lại.
  await page.getByRole("button", { name: "Sửa thông tin" }).click();
  await page.getByLabel("Mô tả").fill("Mô tả đã sửa theo lý do gỡ.");
  await page.getByRole("button", { name: "Lưu và gửi duyệt lại" }).click();
  await expect(page.getByText("Chờ duyệt", { exact: true })).toBeVisible();
});
