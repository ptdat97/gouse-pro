import { expect, test } from "@playwright/test";

import { safeNextPath } from "../apps/storefront/src/lib/next-path";

test("đường dẫn trong cửa hàng được giữ nguyên", () => {
  for (const path of ["/tai-khoan", "/products/prd_1?color=XANH#size", "/checkout"]) {
    expect(safeNextPath(path, "/x")).toBe(path);
  }
});

test("đích ngoài cửa hàng bị bỏ, kể cả dạng ngụy trang", () => {
  for (const raw of [
    null,
    "",
    "https://evil.vn/dang-nhap",
    "//evil.vn",
    "/\\evil.vn",
    "/\t/evil.vn",
    "javascript:alert(1)",
    "evil.vn",
  ]) {
    expect(safeNextPath(raw, "/tai-khoan"), String(raw)).toBe("/tai-khoan");
  }
});

/** `/..//evil.vn` chuẩn hóa thành `//evil.vn` — địa chỉ ngoài. */
test("đường dẫn chuẩn hóa xong mới thành địa chỉ ngoài cũng bị bỏ", () => {
  expect(safeNextPath("/..//evil.vn", "/tai-khoan")).toBe("/tai-khoan");
});
