"use client";

import {
  isApiError,
  listBuyBoxPrices,
  listProducts,
  searchProducts,
  type ApiClient,
  type BuyBoxPrice,
  type ProductList,
} from "@fc/api-client";
import * as React from "react";

import { catalogFilterToQuery, type CatalogFilter } from "./catalog-filter";
import { RequestSequence } from "./request-sequence";

type Product = ProductList["data"][number];

interface Loaded {
  key: string;
  products: Product[];
  nextCursor: string | null;
  prices: Record<string, BuyBoxPrice>;
  /** Lúc tải trang ĐẦU — xem lại không làm danh sách mới ra. */
  loadedAt: number;
}

const PAGE_SIZE = 24;
const REMEMBER_MS = 5 * 60_000;

/**
 * Danh sách vừa xem, giữ trong bộ nhớ của TAB.
 *
 * Khách bấm "Xem thêm" ba lần, mở một sản phẩm rồi bấm Back. Không giữ thì họ về
 * lại trang đầu tiên và phải cuộn tìm lại từ đầu. Chỉ giữ MỘT danh sách và chỉ
 * trong vài phút, vì giá đổi.
 */
let remembered: Loaded | null = null;

function recall(key: string): Loaded | null {
  if (remembered?.key !== key) return null;
  return Date.now() - remembered.loadedAt < REMEMBER_MS ? remembered : null;
}

async function fetchPage(api: ApiClient, f: CatalogFilter, cursor?: string) {
  const query = {
    limit: PAGE_SIZE,
    cursor,
    category_id: f.categoryId || undefined,
    size: f.sizes,
    color: f.colors,
  };
  const res = f.text
    ? await searchProducts(api, f.text, query)
    : await listProducts(api, query);
  return {
    products: "products" in res ? res.products : res.data,
    // `?.` dù đặc tả ghi bắt buộc: lúc triển khai, web mới có thể gọi API cũ chưa
    // trả trường này. Mất nút "Xem thêm" vài phút tốt hơn mất cả trang.
    nextCursor: res.pagination?.next_cursor ?? null,
  };
}

/** Tải danh mục theo bộ lọc, từng trang một. */
export function useCatalogPages(api: ApiClient, filter: CatalogFilter) {
  const key = catalogFilterToQuery(filter);
  const [loaded, setLoaded] = React.useState<Loaded | null>(() => recall(key));
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const [sequence] = React.useState(() => new RequestSequence());
  const latestFilter = React.useRef(filter);
  React.useEffect(() => {
    latestFilter.current = filter;
  });

  const load = React.useCallback(
    async (after: Loaded | null) => {
      // Đổi bộ lọc trong lúc trang cũ đang về: kết quả cũ phải bị bỏ, không được
      // nối vào danh sách của bộ lọc mới.
      const isLatest = sequence.start();
      setBusy(true);
      setError(null);
      try {
        const page = await fetchPage(api, latestFilter.current, after?.nextCursor ?? undefined);
        if (!isLatest()) return;
        setLoaded({
          key,
          products: [...(after?.products ?? []), ...page.products],
          nextCursor: page.nextCursor,
          prices: after?.prices ?? {},
          loadedAt: after?.loadedAt ?? Date.now(),
        });
        setBusy(false);

        // Giá tra SAU khi đã hiện sản phẩm, và hỏng thì chỉ mất giá: thẻ hiện
        // dấu gạch, khách vẫn mở được sản phẩm.
        const prices = await listBuyBoxPrices(api, page.products.map((p) => p.id)).catch(() => []);
        if (!isLatest()) return;
        setLoaded((shown) =>
          shown && {
            ...shown,
            prices: {
              ...shown.prices,
              ...Object.fromEntries(prices.map((x) => [x.product_id, x])),
            },
          },
        );
      } catch (e) {
        if (!isLatest()) return;
        setError(isApiError(e) ? e.message : "Không tải được danh sách sản phẩm");
        setBusy(false);
      }
    },
    [api, key, sequence],
  );

  React.useEffect(() => {
    const kept = recall(key);
    if (kept) {
      sequence.start();
      setLoaded(kept);
      setBusy(false);
      setError(null);
    } else {
      void load(null);
    }
    return () => {
      sequence.start();
    };
  }, [key, load, sequence]);

  React.useEffect(() => {
    if (loaded) remembered = loaded;
  }, [loaded]);

  const current = loaded?.key === key ? loaded : null;
  return {
    /** Danh sách để hiện. Trong lúc đổi bộ lọc vẫn là danh sách CŨ, tránh nháy trắng. */
    products: loaded?.products ?? [],
    prices: loaded?.prices ?? {},
    /** Danh sách đang hiện đúng là của bộ lọc hiện tại. */
    ready: current !== null,
    hasMore: current?.nextCursor != null,
    busy,
    error,
    loadMore: () => void load(current),
    retry: () => void load(current),
  };
}
