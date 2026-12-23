import { expect, test } from "@playwright/test";

import { watchApi } from "./network-errors";

const SELLER_URL = process.env.SELLER_URL ?? "http://localhost:3002";
const EMAIL = process.env.SELLER_EMAIL ?? "nhaban@example.com";
const PASSWORD = process.env.SELLER_PASSWORD ?? "mat-khau-du-dai-123";

/**
 * Trung tâm người bán chạy ở ORIGIN KHÁC (cổng 3002).
 *
 * Đó là toàn bộ lý do các bài test này tồn tại tách khỏi cửa hàng: mỗi
 * origin mới là một dòng phải thêm vào danh sách trắng CORS, và quên nó
 * làm hỏng TOÀN BỘ ứng dụng đó trong khi hai ứng dụng kia vẫn chạy bình
 * thường. Log máy chủ không ghi gì.
 */

/**
 * login đăng nhập rồi CHỜ tới khi phiên thực sự sẵn sàng.
 *
 * Chờ là bắt buộc, không phải cho chắc: `click` chỉ khởi động lời gọi
 * đăng nhập. Điều hướng ngay sau đó sẽ hủy lời gọi giữa chừng, cookie làm
 * mới chưa kịp đặt, và trang mới hiện lại form đăng nhập — trông hệt như
 * lỗi khôi phục phiên trong khi ứng dụng không hề sai.
 *
 * Mốc chờ là thanh điều hướng: nó chỉ dựng khi đã có hồ sơ người dùng.
 */
async function login(page: import("@playwright/test").Page) {
  await page.goto("/");
  const email = page.getByLabel(/Email/i);
  await expect(email).toBeVisible({ timeout: 15_000 });
  await email.fill(EMAIL);
  await page.getByLabel(/Mật khẩu/i).fill(PASSWORD);
  await page.getByRole("button", { name: /Đăng nhập/i }).click();

  await expect(
    page.getByRole("link", { name: "Hàng đang bán" }),
  ).toBeVisible({ timeout: 15_000 });
}

/**
 * pickAnySku lấy một mã SKU CÓ THẬT từ danh mục.
 *
 * Không hardcode mã: dữ liệu mẫu sinh ULID mới mỗi lần nạp lại, nên mã
 * viết cứng sẽ hỏng ở lần seed tiếp theo — và hỏng theo kiểu khó hiểu
 * ("không tìm thấy SKU") chứ không phải kiểu nói rõ nguyên nhân.
 */
async function pickAnySku(
  page: import("@playwright/test").Page,
): Promise<string> {
  const api = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

  const productList = await page.request.get(`${api}/api/v1/products?limit=1`);
  const products = (await productList.json()).data ?? [];
  if (products.length === 0) throw new Error("danh mục trống");

  const productDetail = await page.request.get(`${api}/api/v1/products/${products[0].id}`);
  const body = await productDetail.json();
  for (const v of body.variants ?? []) {
    for (const sku of v.skus ?? []) {
      if (sku.id) return sku.id;
    }
  }
  throw new Error("sản phẩm không có SKU nào");
}

/**
 * placeNewOrder đặt một đơn qua API để nhà bán CÓ VIỆC mà làm.
 *
 * # Vì sao test tự dựng dữ liệu thay vì dùng dữ liệu có sẵn
 *
 * Bài bàn giao vận chuyển TIÊU THỤ chính thứ nó cần: bàn giao xong thì
 * đơn rời hàng chờ. Dựa vào dữ liệu mẫu nghĩa là xanh đúng một lần, rồi
 * những lần sau lặng lẽ bị bỏ qua — và một bài test bị bỏ qua trông y hệt
 * một bài test đã chạy.
 *
 * Đặt qua API chứ không qua giao diện cửa hàng: bài này kiểm TRUNG TÂM
 * NGƯỜI BÁN, và dựng dữ liệu qua giao diện khác sẽ làm nó đỏ vì lý do
 * chẳng liên quan.
 */
async function placeNewOrder(page: import("@playwright/test").Page) {
  const api = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
  const newKey = () => ({ "Idempotency-Key": `req_${Date.now()}${Math.random()}` });

  /**
   * Gọi API và ĐÒI nó thành công.
   *
   * # Vì sao từng bước phải kiểm
   *
   * Bản trước không kiểm bước nào. Nó đọc mã phiên bằng
   * `(await phien.json()).checkout?.id` trong khi `POST /checkout` trả
   * object ở CẤP CAO NHẤT, nên `checkoutID` là `undefined` — và ba lời gọi
   * sau đó đi tới `/api/v1/checkout/undefined/...`, nhận 404, rồi bị bỏ
   * qua im lặng.
   *
   * Không đơn nào được đặt. Ba mươi giây sau bài test đỏ với thông báo
   * *"worker chưa tách đơn thực hiện sau khi đặt hàng"* — đổ lỗi cho
   * worker, trong khi worker chạy đúng và chưa bao giờ có đơn để tách.
   *
   * Một bài test dựng dữ liệu mà không kiểm việc dựng sẽ đổ lỗi sai chỗ,
   * và người đọc đi sửa nhầm hệ thống.
   */
  async function callApi(
    name: string,
    f: () => Promise<import("@playwright/test").APIResponse>,
  ) {
    const res = await f();
    if (!res.ok()) {
      throw new Error(
        `${name}: HTTP ${res.status()} — ${(await res.text()).slice(0, 300)}`,
      );
    }
    return res.json();
  }

  // Đặt hàng của CHÍNH nhà bán đang đăng nhập.
  //
  // # Vì sao không lấy offer bán được đầu tiên
  //
  // Bản trước lấy `products?limit=1` rồi chọn offer bán được ĐẦU TIÊN.
  // Sản phẩm đầu danh mục có nhiều nhà bán, nên offer ấy thường thuộc nhà
  // bán KHÁC — và đơn thực hiện sinh ra cho họ, không cho ta.
  //
  // Bài test rồi chờ 30 giây, không thấy phiếu nào, và đỏ với thông báo
  // "worker chưa tách đơn thực hiện" — đổ lỗi cho worker trong khi worker
  // làm đúng. Tệ hơn: offer nào "bán được đầu tiên" phụ thuộc tồn kho mà
  // các bài trước để lại, nên bài này ĐỎ CHẬP CHỜN, khoảng hai trên ba
  // lượt chạy cả bộ.
  //
  // Một bài chập chờn còn tệ hơn một bài đỏ hẳn: nó dạy người ta bấm chạy
  // lại thay vì đọc.
  //
  // Mỏ neo là trang "Hàng đang bán" — nó chỉ liệt kê SKU của nhà bán đang
  // đăng nhập, nên một mã lấy từ đó chắc chắn là của ta.
  await page.goto("/offers");
  const skuText = await page
    .getByText(/^SKU sku_/)
    .first()
    .innerText({ timeout: 15_000 });
  const skuID = skuText.replace(/^SKU\s+/, "").trim();
  if (!skuID.startsWith("sku_")) {
    throw new Error(`không đọc được SKU của nhà bán: ${skuText}`);
  }

  // Tìm sản phẩm chứa SKU ấy, rồi offer của ta trên chính SKU ấy.
  const productList = await callApi("đọc danh mục", () =>
    page.request.get(`${api}/api/v1/products?limit=50`),
  );
  const products = productList.data ?? [];
  if (products.length === 0) throw new Error("danh mục trống");

  let offer: { id: string } | undefined;
  const tried: string[] = [];
  for (const p of products) {
    const offers = await callApi(`đọc offer của ${p.name}`, () =>
      page.request.get(`${api}/api/v1/products/${p.id}/offers`),
    );
    const matching = (offers.data ?? []).filter(
      (o: { sku_id?: string }) => o.sku_id === skuID,
    );
    if (matching.length === 0) continue;

    offer = matching.find((o: { is_sellable?: boolean }) => o.is_sellable);
    if (offer) break;
    tried.push(`${p.name}: có SKU nhưng hết hàng`);
  }
  if (!offer) {
    throw new Error(
      `không tìm được offer BÁN ĐƯỢC cho SKU ${skuID} của nhà bán đang ` +
        `đăng nhập. Đã thử: ${tried.join(" · ") || "(không sản phẩm nào chứa SKU này)"}`,
    );
  }

  const cart = await callApi("thêm vào giỏ", () =>
    page.request.post(`${api}/api/v1/cart/items`, {
      headers: newKey(),
      data: { offer_id: offer.id, quantity: 1 },
    }),
  );
  const cartID = cart.cart?.id;
  if (!cartID) throw new Error(`không đọc được mã giỏ: ${JSON.stringify(cart)}`);

  // `POST /checkout` trả phiên ở CẤP CAO NHẤT, khác `POST /cart/items`
  // vốn bọc trong `{ cart }`. Hai hình dạng khác nhau là chỗ rất dễ đọc
  // nhầm — và đọc nhầm ở đây không nổ ngay, nó nổ ở một bài test khác.
  const checkout = await callApi("mở phiên thanh toán", () =>
    page.request.post(`${api}/api/v1/checkout`, {
      headers: newKey(),
      data: {
        cart_id: cartID,
        guest_email: "nhaban-e2e@example.com",
        guest_phone: "0900999888",
      },
    }),
  );
  const checkoutID = checkout.id;
  if (!checkoutID) {
    throw new Error(`không đọc được mã phiên: ${JSON.stringify(checkout)}`);
  }

  await callApi("ghi địa chỉ giao", () =>
    page.request.patch(`${api}/api/v1/checkout/${checkoutID}/shipping-address`, {
      headers: newKey(),
      data: {
        recipient_name: "Người Nhận E2E",
        phone: "0900999888",
        street_address: "1 Đường Thử",
        ward: "Phường 1",
        district: "Quận 1",
        province: "TP.HCM",
        country_code: "VN",
      },
    }),
  );
  await callApi("chọn cách giao", () =>
    page.request.patch(`${api}/api/v1/checkout/${checkoutID}/shipping-method`, {
      headers: newKey(),
      data: { shipping_method: "STANDARD" },
    }),
  );
  await callApi("hoàn tất phiên", () =>
    page.request.post(`${api}/api/v1/checkout/${checkoutID}/complete`, {
      headers: newKey(),
      data: { payment_method: "COD" },
    }),
  );
}

test.describe("Trung tâm người bán", () => {
  test.use({ baseURL: SELLER_URL });

  test("đăng nhập rồi thấy hàng đang bán", async ({ page }) => {
    const failures = watchApi(page);

    await login(page);

    await page.getByRole("link", { name: "Hàng đang bán" }).click();
    await expect(
      page.getByRole("heading", { name: "Hàng đang bán" }),
    ).toBeVisible();

    // Phải có ít nhất một offer, nếu không thì không có gì để quản lý.
    await expect(page.getByText(/^SKU sku_/).first()).toBeVisible({
      timeout: 15_000,
    });

    expect(failures.map((l) => l.description)).toEqual([]);
  });

  /**
   * Kiểm kê nhận con số ĐÃ ĐẾM và trả về con số THẬT trong kho.
   *
   * Hai con số đó lệch nhau khi có đơn chen vào giữa lúc ghi, nên giao
   * diện phải hiện cái máy chủ trả về chứ không phải cái vừa gõ.
   */
  test("kiểm kê ghi được và hiện số máy chủ trả về", async ({ page }) => {
    const failures = watchApi(page);

    await login(page);

    // Điều hướng CỨNG, không phải bấm link: access token nằm trong bộ nhớ
    // nên tải lại trang là mất, và ứng dụng phải khôi phục phiên bằng
    // cookie làm mới. Đường này chỉ chạy khi người dùng gõ thẳng URL hoặc
    // bấm F5 — tức là thường xuyên.
    await page.goto("/offers");
    await expect(
      page.getByRole("heading", { name: "Hàng đang bán" }),
    ).toBeVisible({ timeout: 15_000 });

    const countedInput = page.getByLabel("Số lượng đã đếm").first();
    await expect(countedInput).toBeVisible({ timeout: 15_000 });
    await countedInput.fill("77");
    await page.getByLabel("Lý do").first().fill("Kiem ke tu dong E2E");
    await page.getByRole("button", { name: "Cập nhật kho" }).first().click();

    await expect(page.getByText(/Tồn kho hiện tại: 77/)).toBeVisible({
      timeout: 15_000,
    });

    expect(failures.map((l) => l.description)).toEqual([]);
  });

  /**
   * Bàn giao vận chuyển — bước tiền RA khỏi kho.
   *
   * Đây là hành động không lùi được: sau khi bàn giao, đơn không hủy được
   * nữa (quy tắc 8 của fulfillment — từ PACKED trở đi đã tốn công và vật
   * tư). Nên nút này có hai lớp chặn, và bài test kiểm cả hai.
   */
  test("bàn giao vận chuyển ghi được mã vận đơn", async ({ page }) => {
    const failures = watchApi(page);
    await login(page);

    // Tự tạo việc cho mình: xem chú thích của placeNewOrder.
    await placeNewOrder(page);

    const parcels = page.locator("section.panel").filter({
      has: page.getByRole("button", { name: "Đã bàn giao vận chuyển" }),
    });

    // Đơn thực hiện được tạo BẤT ĐỒNG BỘ.
    //
    // `checkout.completed` vào outbox, worker đọc theo nhịp rồi mới tách
    // đơn theo nguồn hàng. Nhìn ngay sau khi đặt là nhìn quá sớm — và đó
    // là hành vi ĐÚNG của kiến trúc event, không phải chỗ cần sửa.
    //
    // KHÔNG dùng test.skip khi chưa thấy: một bài test bị bỏ qua trông y
    // hệt một bài test đã chạy, và đó là cách hỏng tệ nhất của bộ test.
    //
    // # Đếm SAU khi danh sách nạp xong, không phải sau `goto`
    //
    // `page.goto` trả về khi tài liệu tải xong; danh sách đơn thì do React
    // gọi API SAU đó. Đếm ngay sau `goto` là đếm một trang còn trống, và
    // mỗi vòng poll lại `goto` một lần nữa nên nó không bao giờ kịp
    // nguội — bài test đỏ khoảng hai trên ba lượt chạy cả bộ, với thông
    // báo đổ lỗi cho worker.
    //
    // Chờ đúng lượt gọi mình đang đợi thì xác định. Cùng lỗi, cùng cách
    // sửa với bài lọc màu (P3-72).
    await expect
      .poll(
        async () => {
          await Promise.all([
            page.waitForResponse(
              (r) =>
                r.url().includes("/api/v1/seller/fulfillment-orders") &&
                r.request().method() === "GET",
            ),
            page.goto("/"),
          ]);
          // `loading` còn true thì trang chỉ có chữ "Đang tải…".
          await expect(page.getByText("Đang tải…")).toHaveCount(0);
          return parcels.count();
        },
        {
          message: "worker chưa tách đơn thực hiện sau khi đặt hàng",
          timeout: 30_000,
          intervals: [1000, 2000, 3000],
        },
      )
      .toBeGreaterThan(0);

    // Chọn đơn BÀN GIAO ĐƯỢC, không phải đơn đầu tiên.
    //
    // Dữ liệu phát triển còn những đơn cũ tách trước khi có địa chỉ giao;
    // nút của chúng bị KHÓA có chủ ý — giao nhầm địa chỉ đoán ra tốn hơn
    // nhiều so với chờ hỏi lại. Lấy `first()` sẽ trúng một đơn như vậy và
    // bài test tự bỏ qua chính mình, ngẫu nhiên theo thứ tự dữ liệu.
    //
    // Đồng thời KHẲNG ĐỊNH luôn quy tắc đó: đơn nào thiếu địa chỉ thì nút
    // phải khóa.
    let parcel = parcels.first();
    let button = parcel.getByRole("button", { name: "Đã bàn giao vận chuyển" });
    let found = false;

    const parcelCount = await parcels.count();
    for (let i = 0; i < parcelCount; i++) {
      const p = parcels.nth(i);
      const b = p.getByRole("button", { name: "Đã bàn giao vận chuyển" });
      if (await b.isEnabled()) {
        parcel = p;
        button = b;
        found = true;
        break;
      }
      // Nút khóa thì PHẢI có lời nhắc nói vì sao.
      await expect(p.getByText(/địa chỉ/i)).toBeVisible();
    }
    expect(found, "không có đơn nào bàn giao được").toBe(true);

    const trackingNumber = `GHN${Date.now().toString().slice(-8)}`;
    await parcel.getByLabel("Đơn vị vận chuyển").fill("GHN");
    await parcel.getByLabel("Mã vận đơn").fill(trackingNumber);
    await button.click();

    // Đơn rời khỏi hàng chờ và xuất hiện ở mục "Đã bàn giao", kèm mã.
    await expect(page.getByRole("heading", { name: "Đã bàn giao" })).toBeVisible({
      timeout: 10_000,
    });
    await expect(page.getByText(trackingNumber)).toBeVisible();

    expect(failures.map((l) => l.description)).toEqual([]);
  });

  /**
   * Đăng bán một sản phẩm mới.
   *
   * `initial_inventory` KHÔNG phải tùy chọn trong thực tế: offer không có
   * hàng thì hết hàng ngay từ giây đầu, và không có đường nào nhập sau —
   * kiểm kê chỉ SỬA bản ghi đã có.
   */
  test("đăng bán sản phẩm mới kèm tồn kho ban đầu", async ({ page }) => {
    const failures = watchApi(page);
    await login(page);
    await page.goto("/offers");

    const before = await page.locator("section.panel").count();

    await page.getByRole("button", { name: "Đăng bán sản phẩm" }).click();

    // Mã SKU lấy từ chính danh mục: offer phải trỏ tới hàng CÓ THẬT.
    const skuID = await pickAnySku(page);
    await page.getByLabel("Mã SKU").fill(skuID);
    await page.getByLabel("Giá bán (đ)").fill("259000");
    await page.getByLabel("Số lượng có sẵn").fill("7");
    await page.getByRole("button", { name: "Đăng bán", exact: true }).click();

    // Danh sách dài thêm, HOẶC báo lỗi rõ ràng nếu SKU đã có offer.
    //
    // Một seller chỉ được một offer ACTIVE cho mỗi SKU — quy tắc domain.
    // Chấp nhận cả hai kết cục vì dữ liệu mẫu có thể đã dùng hết SKU, và
    // một test đòi hỏi trạng thái ban đầu chính xác là test sẽ chập chờn.
    await expect
      .poll(
        async () => {
          const after = await page.locator("section.panel").count();
          const failed = await page.getByText(/đã có offer|không đăng bán được/i).count();
          return after > before || failed > 0;
        },
        { message: "không thấy offer mới cũng không thấy lỗi", timeout: 10_000 },
      )
      .toBe(true);

    expect(failures.map((l) => l.description)).toEqual([]);
  });

  /**
   * Hết hàng phải NHÌN THẤY ĐƯỢC trên màn hình nhà bán.
   *
   * # Vì sao chỉ trình duyệt bắt được lỗi này
   *
   * Đây đúng loại thứ hai trong bảng ở `e2e/README.md`: máy chủ trả một
   * trường, giao diện không đọc nó, và mọi tầng đều xanh. `is_sellable`
   * có trong đặc tả, có trong kiểu TypeScript, có trong phản hồi thật —
   * mà màn hình này chỉ đọc `status`, nên một offer hết sạch hàng vẫn đeo
   * huy hiệu xanh "Đang bán". Backend xanh, TypeScript xanh, nhà bán
   * không biết mình đã ngừng bán được hàng.
   *
   * # Vì sao đưa tồn kho về 0 qua CHÍNH giao diện
   *
   * Ô kiểm kê là đường nhà bán thật đi. Gọi tắt API rồi tải lại trang sẽ
   * bỏ qua đúng thứ cần kiểm: danh sách có tự cập nhật sau khi ghi không.
   */
  test("hết hàng hiện thành tín hiệu trên thẻ offer", async ({ page }) => {
    const failures = watchApi(page);

    await login(page);
    await page.goto("/offers");
    await expect(
      page.getByRole("heading", { name: "Hàng đang bán" }),
    ).toBeVisible({ timeout: 15_000 });

    const card = page.locator("section.panel").filter({ hasText: /SKU sku_/ }).first();
    await expect(card).toBeVisible({ timeout: 15_000 });

    // Đưa về 0 qua ô kiểm kê, rồi TRẢ LẠI ở cuối bài: bộ test này chạy
    // trên stack chung, để lại một offer hết hàng là bẫy cho bài sau.
    await card.getByLabel("Số lượng đã đếm").fill("0");
    await card.getByLabel("Lý do").fill("E2E kiem chung tin hieu het hang");
    await card.getByRole("button", { name: "Cập nhật kho" }).click();
    await expect(card.getByText(/Tồn kho hiện tại: 0/)).toBeVisible({
      timeout: 15_000,
    });

    // Huy hiệu KHÔNG còn nói "Đang bán", và lời nhắc phải nêu việc cần làm.
    await expect(card.getByText("Đang bán")).toBeHidden({ timeout: 15_000 });
    await expect(card.getByText(/Khách KHÔNG mua được món này/)).toBeVisible();

    // Nhập hàng lại thì tín hiệu phải TẮT — nếu không, nó là nhãn dán
    // vĩnh viễn chứ không phải trạng thái.
    await card.getByLabel("Số lượng đã đếm").fill("50");
    await card.getByLabel("Lý do").fill("E2E tra lai ton kho sau kiem chung");
    await card.getByRole("button", { name: "Cập nhật kho" }).click();
    await expect(card.getByText(/Tồn kho hiện tại: 50/)).toBeVisible({
      timeout: 15_000,
    });
    await expect(card.getByText(/Khách KHÔNG mua được món này/)).toBeHidden({
      timeout: 15_000,
    });

    expect(failures.map((l) => l.description)).toEqual([]);
  });
});
