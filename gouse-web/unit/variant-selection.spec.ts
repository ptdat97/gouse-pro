import { expect, test } from "@playwright/test";

import {
  pickInitial,
  switchColor,
  groupByColor,
  type ColorOption,
} from "../apps/storefront/src/lib/variant-selection";

/**
 * Dữ liệu giống hệt hình dạng API thật trả về: danh sách biến thể PHẲNG,
 * trong đó cùng một màu xuất hiện nhiều lần — mỗi lần một size.
 */
function variants(color: string, size: string, skuId: string, image?: string) {
  return {
    id: `var_${skuId}`,
    color,
    images: image ? [{ url: image }] : [],
    skus: [{ id: skuId, sku_code: `CODE-${skuId}`, size }],
  };
}

function offer(skuId: string, sellable: boolean) {
  return {
    id: `off_${skuId}${sellable ? "" : "_x"}`,
    sku_id: skuId,
    seller_id: "sel_1",
    price: { amount: 100, currency: "VND" },
    condition: "NEW" as const,
    handling_time_hours: 24,
    is_buy_box: true,
    is_sellable: sellable,
    // Offer hết hàng vẫn ACTIVE — `OUT_OF_STOCK` không còn là trạng thái
    // của lời chào bán (P3-23), và dữ liệu giả dùng một mã đã bị bỏ khỏi
    // enum sẽ dạy bài test một hình dạng API không tồn tại.
    status: "ACTIVE" as const,
  };
}

test("gom biến thể phẳng thành cây màu → size", () => {
  const color = groupByColor(
    [
      variants("Trắng", "M", "sku_wm", "anh-trang.jpg"),
      variants("Trắng", "L", "sku_wl"),
      variants("Xanh navy", "M", "sku_nm", "anh-xanh.jpg"),
    ],
    [offer("sku_wm", true), offer("sku_wl", true), offer("sku_nm", true)],
  );

  expect(color.map((m) => m.color)).toEqual(["Trắng", "Xanh navy"]);
  expect(color[0]!.sizes.map((s) => s.size)).toEqual(["M", "L"]);
  expect(color[1]!.sizes.map((s) => s.size)).toEqual(["M"]);

  // Ảnh là thuộc tính của MÀU. Biến thể "Trắng/L" không có ảnh riêng,
  // nhưng màu Trắng vẫn phải có ảnh từ biến thể đầu tiên.
  expect(color[0]!.image).toBe("anh-trang.jpg");
  expect(color[1]!.image).toBe("anh-xanh.jpg");
});

test("còn hàng suy từ OFFER, không phải từ việc SKU có tồn tại", () => {
  const color = groupByColor(
    [variants("Trắng", "M", "sku_wm"), variants("Trắng", "L", "sku_wl")],
    [
      offer("sku_wm", true),
      // Size L CÓ offer nhưng offer đó không bán được.
      offer("sku_wl", false),
    ],
  );

  expect(color[0]!.sizes.find((s) => s.size === "M")!.inStock).toBe(true);
  expect(color[0]!.sizes.find((s) => s.size === "L")!.inStock).toBe(false);

  // Size hết hàng VẪN có mặt. Ẩn đi thì khách tưởng thương hiệu không làm
  // size của họ, và bỏ đi thay vì đăng ký nhận thông báo.
  expect(color[0]!.sizes).toHaveLength(2);
});

test("size KHÔNG có offer nào cũng hiện ra, và là hết hàng", () => {
  const color = groupByColor(
    [variants("Trắng", "M", "sku_wm"), variants("Trắng", "XL", "sku_wxl")],
    [offer("sku_wm", true)],
  );

  const xl = color[0]!.sizes.find((s) => s.size === "XL");
  expect(xl, "size không có nhà bán nào chào vẫn phải hiện").toBeTruthy();
  expect(xl!.inStock).toBe(false);
});

test("màu hết sạch hàng vẫn hiện, nhưng đánh dấu hết", () => {
  const color = groupByColor(
    [variants("Trắng", "M", "sku_wm"), variants("Đen", "M", "sku_bm")],
    [offer("sku_wm", true), offer("sku_bm", false)],
  );

  expect(color.map((m) => m.inStock)).toEqual([true, false]);
});

test("chọn sẵn tổ hợp MUA ĐƯỢC, không phải cái đầu tiên", () => {
  const color = groupByColor(
    [
      // Màu đầu tiên hết sạch.
      variants("Trắng", "M", "sku_wm"),
      variants("Xanh navy", "M", "sku_nm"),
    ],
    [offer("sku_wm", false), offer("sku_nm", true)],
  );

  expect(pickInitial(color)).toEqual({ color: "Xanh navy", skuId: "sku_nm" });
});

test("size đầu tiên hết hàng thì chọn size còn hàng trong cùng màu", () => {
  const color = groupByColor(
    [variants("Trắng", "M", "sku_wm"), variants("Trắng", "L", "sku_wl")],
    [offer("sku_wm", false), offer("sku_wl", true)],
  );

  expect(pickInitial(color)).toEqual({ color: "Trắng", skuId: "sku_wl" });
});

test("hết sạch hàng vẫn chọn sẵn một tổ hợp, không để trống", () => {
  const color = groupByColor(
    [variants("Trắng", "M", "sku_wm")],
    [offer("sku_wm", false)],
  );

  // Để trống thì trang trông như chưa tải xong, thay vì nói rõ "hết hàng".
  expect(pickInitial(color)).toEqual({ color: "Trắng", skuId: "sku_wm" });
});

test("đổi màu thì GIỮ NGUYÊN size nếu màu mới có size đó", () => {
  const color = groupByColor(
    [
      variants("Trắng", "M", "sku_wm"),
      variants("Trắng", "L", "sku_wl"),
      variants("Xanh navy", "M", "sku_nm"),
      variants("Xanh navy", "L", "sku_nl"),
    ],
    [
      offer("sku_wm", true),
      offer("sku_wl", true),
      offer("sku_nm", true),
      offer("sku_nl", true),
    ],
  );
  const blue = color.find((m) => m.color === "Xanh navy")!;

  // Khách đang xem Trắng/L, bấm sang Xanh navy → phải ra Xanh navy/L.
  expect(switchColor(blue, "L")).toBe("sku_nl");
});

test("đổi sang màu KHÔNG có size đang chọn thì lùi về size còn hàng", () => {
  const color = groupByColor(
    [
      variants("Trắng", "XL", "sku_wxl"),
      variants("Xanh navy", "M", "sku_nm"),
      variants("Xanh navy", "L", "sku_nl"),
    ],
    [
      offer("sku_wxl", true),
      // M hết, L còn.
      offer("sku_nm", false),
      offer("sku_nl", true),
    ],
  );
  const blue = color.find((m) => m.color === "Xanh navy")!;

  expect(switchColor(blue, "XL")).toBe("sku_nl");
});

test("không có biến thể nào thì không nổ", () => {
  const color: ColorOption[] = groupByColor(undefined, []);
  expect(color).toEqual([]);
  expect(pickInitial(color)).toBeNull();
});
