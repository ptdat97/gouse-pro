import { expect, test } from "@playwright/test";

import { productStatusLabel, productTone } from "../apps/seller/src/lib/product";
import {
  describeRowField,
  parseVariantCsv,
  variantCsvTemplate,
} from "../apps/seller/src/lib/variant-csv";

test("tệp mẫu tự đọc lại được", () => {
  const parsed = parseVariantCsv(variantCsvTemplate("ao-linen"));
  expect(parsed.errors).toEqual([]);
  expect(parsed.rows[1]).toEqual({
    color: "Đen",
    size: "L",
    sku_code: "AO-LINEN-DEN-L",
    color_hex: "#000000",
    weight_gram: 260,
    length_mm: 300,
    width_mm: 200,
    height_mm: 30,
  });
});

test("Excel tiếng Việt: chấm phẩy, BOM, CRLF, tiêu đề không dấu", () => {
  const parsed = parseVariantCsv("\ufeffMAU;size;ma sku\r\nĐỏ;S;A-1\r\n\r\nXanh;M;A-2\r\n");
  expect(parsed.errors).toEqual([]);
  expect(parsed.rows.map((r) => r.sku_code)).toEqual(["A-1", "A-2"]);
  // Dòng trống bị bỏ nhưng số dòng vẫn theo TỆP.
  expect(parsed.lines).toEqual([2, 4]);
});

test("ô có dấu phẩy, ngoặc kép và xuống dòng không làm lệch cột", () => {
  const parsed = parseVariantCsv('Màu,Size,Mã SKU\n"Đỏ, đô ""đậm""\nmờ",S,A-1\nXanh,M,A-2');
  expect(parsed.rows[0]).toEqual({ color: 'Đỏ, đô "đậm"\nmờ', size: "S", sku_code: "A-1" });
  expect(parsed.lines).toEqual([2, 4]);
});

test("sai tiêu đề thì dừng và nói cột nào", () => {
  expect(parseVariantCsv("Màu,Kích cỡ lạ\nĐỏ,S").errors).toEqual([
    'Không hiểu cột "Kích cỡ lạ".',
    'Thiếu cột "Mã SKU".',
  ]);
  expect(parseVariantCsv("Mã SKU,SKU\nA,B").errors).toHaveLength(1);
  expect(parseVariantCsv("").errors).toHaveLength(1);
  expect(parseVariantCsv("Màu,Mã SKU\n").errors).toHaveLength(1);
});

test("số không rõ nghĩa thì báo, không đoán", () => {
  const parsed = parseVariantCsv("Mã SKU,Khối lượng (g),Màu\nA-1,1.200,Đỏ\nA-2,250,Đỏ,thừa");
  expect(parsed.errors).toHaveLength(2);
  expect(parsed.errors[0]).toContain("Dòng 2");
  expect(parsed.errors[1]).toContain("Dòng 3");
});

test("lỗi của máy chủ chỉ đúng dòng trong tệp", () => {
  expect(describeRowField("rows[1].sku_code", [2, 4])).toBe("Dòng 4, Mã SKU");
  expect(describeRowField("rows", [2])).toBe("rows");
});

test("bị nền tảng gỡ khác với tự tạm ngừng", () => {
  expect(productStatusLabel("INACTIVE", null)).toBe("Tạm ngừng bán");
  expect(productStatusLabel("INACTIVE", null, true)).toBe("Bị nền tảng gỡ");
  expect(productTone("INACTIVE", null, true)).toBe("danger");
  // Đã sửa và đang chờ duyệt lại: việc tiếp theo thuộc về nền tảng.
  expect(productStatusLabel("PENDING_REVIEW", null, true)).toBe("Chờ duyệt");
});
