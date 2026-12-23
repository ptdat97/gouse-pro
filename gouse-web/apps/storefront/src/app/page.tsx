"use client";

import {
  getCategoryTree,
  listProductSizes,
  type BuyBoxPrice,
  type CategoryTree,
  type ProductList,
} from "@fc/api-client";
import { Alert, Button } from "@fc/ui";
import Link from "next/link";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import * as React from "react";

import { ChoiceFilter } from "@/components/choice-filter";
import { ColorFilter } from "@/components/color-filter";
import {
  catalogFilterToQuery,
  categoryPath,
  isNarrowed,
  parseCatalogFilter,
  sameSize,
  sizeChoices,
  type CatalogFilter,
  type CategoryNode,
} from "@/lib/catalog-filter";
import { money } from "@/lib/format";
import { useShop } from "@/lib/shop";
import { useCatalogPages } from "@/lib/use-catalog-pages";

/**
 * Trang chủ — danh sách sản phẩm.
 *
 * # Giá tra RIÊNG, không nằm trong danh mục
 *
 * Giá thuộc về OFFER, và module `product` cùng tầng với `marketplace` nên
 * không gọi được. Nhồi giá vào danh mục sẽ bắt mọi lời gọi sản phẩm kéo
 * theo truy vấn giá, kể cả trang quản trị nơi không hiển thị giá bán.
 *
 * Trang gọi thêm MỘT lượt cho cả danh sách — cùng mẫu với việc tra tên
 * nhà bán ở trang chi tiết.
 *
 * # `price_from`, không phải "giá"
 *
 * Một sản phẩm có thể có nhiều nhà bán với giá khác nhau. Con số ở đây là
 * giá THẤP NHẤT trong các offer ĐANG THẮNG BUY BOX — tức giá khách thật sự
 * mua được, đã loại offer hết hàng. Giá thật khách trả phụ thuộc offer họ
 * chọn ở trang chi tiết.
 *
 * # Trước 26/08 chỗ này hiện dấu gạch
 *
 * Đặc tả khai `price_from` là bắt buộc trên `ProductSummary` trong khi API
 * chưa bao giờ trả nó. TypeScript tin đặc tả nên không báo gì, và cửa hàng
 * liệt kê sản phẩm không có giá suốt nhiều tuần.
 *
 * # Bộ lọc nằm ở URL
 *
 * `?q=áo&size=M&color=BLACK,WHITE` chứ không phải `useState`. Ba thứ chỉ có khi
 * trạng thái ở URL: gửi link cho bạn bè kèm đúng bộ lọc, bấm Back quay về lựa
 * chọn trước, và tải lại trang không mất gì.
 *
 * `useSearchParams` buộc phải nằm trong một ranh giới `<Suspense>`, nếu
 * không cả cây component phía trên nó mất khả năng render sẵn — xem
 * `node_modules/next/dist/docs/01-app/.../use-search-params.md`.
 */
export default function HomePage() {
  return (
    <React.Suspense fallback={<p className="muted">Đang tải…</p>}>
      <Catalog />
    </React.Suspense>
  );
}

function Catalog() {
  const { api } = useShop();
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const filter = React.useMemo(() => parseCatalogFilter(searchParams), [searchParams]);
  const { products, prices, ready, hasMore, busy, error, loadMore, retry } =
    useCatalogPages(api, filter);

  function changeFilter(change: Partial<CatalogFilter>) {
    const q = catalogFilterToQuery({ ...filter, ...change });
    // `replace` chứ không `push`: bật tắt năm màu liên tiếp sẽ nhồi năm
    // mục vào lịch sử, và khách bấm Back năm lần mới rời được trang.
    //
    // `scroll: false`: danh sách đổi ngay dưới bộ lọc, nhảy lên đầu trang
    // làm mất chỗ khách đang nhìn.
    router.replace(q ? `${pathname}?${q}` : pathname, { scroll: false });
  }
  // Số nằm trên nút: bộ lọc đang gập mà danh sách ngắn bất thường thì khách phải
  // thấy được lý do.
  const [filtersOpen, setFiltersOpen] = React.useState(false);
  const filterCount = (filter.categoryId ? 1 : 0) + filter.sizes.length + filter.colors.length;
  const clearFilters = () => changeFilter({ categoryId: "", sizes: [], colors: [] });

  return (
    <div>
      <h1>{filter.text ? `Kết quả cho “${filter.text}”` : "Sản phẩm"}</h1>

      <div className="filters">
        <div className="filters__toggle">
          <Button
            aria-expanded={filtersOpen}
            aria-controls="catalog-filters"
            onClick={() => setFiltersOpen((open) => !open)}
          >
            {`Bộ lọc${filterCount > 0 ? ` (${filterCount})` : ""}`}
          </Button>
        </div>
        <div
          id="catalog-filters"
          className={`filters__panel${filtersOpen ? " filters__panel--open" : ""}`}
        >
          <CategoryFilter
            selected={filter.categoryId}
            onChange={(categoryId) => changeFilter({ categoryId })}
          />
          <SizeFilter
            categoryId={filter.categoryId}
            selected={filter.sizes}
            onChange={(sizes) => changeFilter({ sizes })}
          />
          <ColorFilter
            selected={filter.colors}
            onChange={(colors) => changeFilter({ colors })}
          />
        </div>
      </div>

      {!ready && !error && products.length === 0 && <p className="muted">Đang tải…</p>}

      {ready && products.length === 0 && (
        <EmptyResult filter={filter} onClearFilters={clearFilters} />
      )}

      <ul className="grid" aria-busy={busy}>
        {products.map((p) => (
          <ProductCard key={p.id} product={p} price={prices[p.id]} />
        ))}
      </ul>

      {/* Lỗi nằm DƯỚI danh sách: hỏng trang ba không được xóa mất hai trang đầu. */}
      {error && (
        <div className="actions">
          <Alert tone="danger">{error}</Alert>
          <Button onClick={retry}>Thử lại</Button>
        </div>
      )}

      {hasMore && !error && (
        <div className="load-more">
          <Button loading={busy} onClick={loadMore}>
            Xem thêm
          </Button>
        </div>
      )}
    </div>
  );
}

/**
 * Trạng thái rỗng phải nói ĐÚNG lý do.
 *
 * "Chưa có sản phẩm nào được đăng bán" trong lúc khách vừa lọc màu tím là một câu
 * sai — họ nghĩ cửa hàng trống, chứ không nghĩ tới việc bỏ bộ lọc.
 */
function EmptyResult({
  filter,
  onClearFilters,
}: {
  filter: CatalogFilter;
  onClearFilters: () => void;
}) {
  if (isNarrowed(filter)) {
    return (
      <p className="muted">
        Không có sản phẩm nào khớp với lựa chọn của bạn.{" "}
        <button type="button" className="lien-ket" onClick={onClearFilters}>
          Bỏ tất cả bộ lọc
        </button>
      </p>
    );
  }
  if (filter.text) {
    return (
      <p className="muted">
        Không tìm thấy sản phẩm nào có tên chứa “{filter.text}”. Hãy thử từ ngắn hơn
        và gõ đủ dấu, hoặc <Link href="/" className="lien-ket">xem tất cả sản phẩm</Link>.
      </p>
    );
  }
  return <p className="muted">Chưa có sản phẩm nào được đăng bán.</p>;
}

function CategoryFilter({
  selected,
  onChange,
}: {
  selected: string;
  onChange: (categoryId: string) => void;
}) {
  const { api } = useShop();
  const [tree, setTree] = React.useState<CategoryNode[]>([]);

  React.useEffect(() => {
    let cancelled = false;
    // Hỏng thì mất bộ lọc danh mục, không mất danh sách sản phẩm.
    getCategoryTree(api)
      .then((res) => {
        if (!cancelled) setTree(toCategoryNodes(res.data));
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [api]);

  if (tree.length === 0) return null;

  const path = categoryPath(tree, selected);
  const rows = [tree, ...path.map((node) => node.children)]
    .filter((row) => row.length > 0)
    .map((row, depth) =>
      row.map((node) => ({
        value: node.id,
        label: node.name,
        selected: path[depth]?.id === node.id,
      })),
    );

  return (
    <ChoiceFilter
      title="Danh mục"
      rows={rows}
      // Bấm lại danh mục đang chọn thì lùi lên danh mục cha.
      onToggle={(id) => {
        const depth = path.findIndex((node) => node.id === id);
        onChange(depth < 0 ? id : (path[depth - 1]?.id ?? ""));
      }}
      onClear={selected ? () => onChange("") : undefined}
    />
  );
}

function toCategoryNodes(data: CategoryTree["data"]): CategoryNode[] {
  return (data ?? []).map((c) => ({
    id: c.id ?? "",
    name: c.name ?? "",
    children: toCategoryNodes(c.children as CategoryTree["data"]),
  }));
}

function SizeFilter({
  categoryId,
  selected,
  onChange,
}: {
  categoryId: string;
  selected: string[];
  onChange: (sizes: string[]) => void;
}) {
  const { api } = useShop();
  const [available, setAvailable] = React.useState<string[]>([]);

  React.useEffect(() => {
    let cancelled = false;
    listProductSizes(api, categoryId || undefined)
      .then((res) => {
        if (!cancelled) setAvailable(res.data);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [api, categoryId]);

  const choices = sizeChoices(available, selected);
  if (choices.length === 0) return null;

  const isSelected = (size: string) => selected.some((s) => sameSize(s, size));
  return (
    <ChoiceFilter
      title="Size"
      rows={[choices.map((size) => ({ value: size, label: size, selected: isSelected(size) }))]}
      onToggle={(size) =>
        onChange(
          isSelected(size) ? selected.filter((s) => !sameSize(s, size)) : [...selected, size],
        )
      }
      onClear={selected.length > 0 ? () => onChange([]) : undefined}
    />
  );
}

function ProductCard({
  product: p,
  price,
}: {
  product: ProductList["data"][number];
  price?: BuyBoxPrice;
}) {
  return (
    <li className="card">
      <Link href={`/products/${p.id}`} className="card__link">
        <div className="card__media">
          {p.primary_image_url ? (
            // Ảnh từ CDN của nhà bán: dùng <img> thay vì next/image
            // để không phải khai báo trước mọi tên miền có thể có.
            // eslint-disable-next-line @next/next/no-img-element
            <img src={p.primary_image_url} alt="" loading="lazy" />
          ) : (
            <div className="card__placeholder" aria-hidden="true" />
          )}
        </div>

        <div className="card__body">
          <p className="card__brand">{p.brand?.name}</p>
          <h2 className="card__name">{p.name}</h2>
          <p className="card__price">
            {price ? money(price.price_from) : "—"}
            {price?.compare_at_price && (
              <span className="card__compare">{money(price.compare_at_price)}</span>
            )}
          </p>
        </div>
      </Link>
    </li>
  );
}
