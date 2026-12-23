import type { ColorFamily } from "@fc/api-client";

import { parseColorsFromURL } from "./color";

/** Bộ lọc của trang danh mục. Toàn bộ nằm ở URL — xem `app/page.tsx`. */
export interface CatalogFilter {
  text: string;
  categoryId: string;
  sizes: string[];
  colors: ColorFamily[];
}

const CATEGORY_ID = /^cat_[0-9A-Z]{26}$/;

/** Độ dài tối đa của từ khóa, khớp ô nhập ở đầu trang. */
export const MAX_SEARCH_LENGTH = 100;

/**
 * Đọc bộ lọc từ thanh địa chỉ. Giá trị hỏng bị BỎ: mã danh mục sai định dạng gửi
 * lên máy chủ sẽ nhận 400 và cả trang thành thông báo lỗi.
 */
export function parseCatalogFilter(params: { get(name: string): string | null }): CatalogFilter {
  const categoryId = params.get("category_id") ?? "";
  return {
    text: (params.get("q") ?? "").trim().slice(0, MAX_SEARCH_LENGTH),
    categoryId: CATEGORY_ID.test(categoryId) ? categoryId : "",
    sizes: uniqueSizes((params.get("size") ?? "").split(",")),
    colors: parseColorsFromURL(params.get("color")),
  };
}

/** Ngược của `parseCatalogFilter`. Cũng dùng làm KHÓA nhận ra hai bộ lọc giống nhau. */
export function catalogFilterToQuery(f: CatalogFilter): string {
  const q = new URLSearchParams();
  if (f.text) q.set("q", f.text);
  if (f.categoryId) q.set("category_id", f.categoryId);
  if (f.sizes.length > 0) q.set("size", f.sizes.join(","));
  if (f.colors.length > 0) q.set("color", f.colors.join(","));
  return q.toString();
}

/** Có lọc gì không, KHÔNG tính từ khóa tìm kiếm. */
export function isNarrowed(f: CatalogFilter): boolean {
  return f.categoryId !== "" || f.sizes.length > 0 || f.colors.length > 0;
}

export function sameSize(a: string, b: string): boolean {
  return a.toLowerCase() === b.toLowerCase();
}

function uniqueSizes(raw: string[]): string[] {
  const out: string[] = [];
  for (const size of raw.map((x) => x.trim())) {
    if (size && !out.some((x) => sameSize(x, size))) out.push(size);
  }
  return out;
}

/**
 * Size để hiện trong bộ lọc: những size đang có, CỘNG size khách đã chọn mà danh
 * mục này không có. Giấu size đang chọn thì khách không có chỗ nào để bỏ nó.
 */
export function sizeChoices(available: string[], selected: string[]): string[] {
  return [
    ...available,
    ...selected.filter((s) => !available.some((a) => sameSize(a, s))),
  ];
}

export interface CategoryNode {
  id: string;
  name: string;
  children: CategoryNode[];
}

/** Đường từ gốc tới danh mục đang chọn; rỗng khi không tìm thấy. */
export function categoryPath(tree: CategoryNode[], id: string): CategoryNode[] {
  for (const node of tree) {
    if (node.id === id) return [node];
    const below = categoryPath(node.children, id);
    if (below.length > 0) return [node, ...below];
  }
  return [];
}
