import { expect, test } from "@playwright/test";

import {
  catalogFilterToQuery,
  categoryPath,
  parseCatalogFilter,
  sizeChoices,
} from "../apps/storefront/src/lib/catalog-filter";

const parse = (query: string) => parseCatalogFilter(new URLSearchParams(query));
const CATEGORY = "cat_01M0C73VP5AWXN83FT66710KY5";

test("ghi bộ lọc ra URL rồi đọc lại thì không mất gì", () => {
  const filter = {
    text: "áo 100% & linen",
    categoryId: CATEGORY,
    sizes: ["M", "2XL"],
    colors: ["BLACK" as const, "WHITE" as const],
  };
  expect(parse(catalogFilterToQuery(filter))).toEqual(filter);
});

test("giá trị hỏng trong URL bị bỏ, không gửi lên máy chủ", () => {
  expect(parse("category_id=rac&size=,,&color=CAM_VANG&q=%20%20")).toEqual({
    text: "",
    categoryId: "",
    sizes: [],
    colors: [],
  });
  expect(catalogFilterToQuery(parse("category_id=rac&size=,"))).toBe("");
});

test("cùng một size viết hoa hay thường chỉ là một lựa chọn", () => {
  expect(parse("size=m,M,L").sizes).toEqual(["m", "L"]);
});

test("size đang chọn mà danh mục không có VẪN hiện để bỏ được", () => {
  expect(sizeChoices(["S", "M"], ["m"])).toEqual(["S", "M"]);
  expect(sizeChoices(["S"], ["38"])).toEqual(["S", "38"]);
});

test("đường tới danh mục con đi qua danh mục cha", () => {
  const tree = [
    { id: "a", name: "Nữ", children: [{ id: "b", name: "Áo", children: [] }] },
    { id: "c", name: "Nam", children: [] },
  ];
  expect(categoryPath(tree, "b").map((x) => x.id)).toEqual(["a", "b"]);
  expect(categoryPath(tree, "la")).toEqual([]);
});
