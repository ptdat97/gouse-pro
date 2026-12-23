"use client";

import {
  addWishlistItem,
  getMyWishlist,
  getProduct,
  sendEvents,
  isApiError,
  listProductOffers,
  listSellersByIds,
  removeWishlistItem,
  type ProductDetail,
  type ProductOffers,
  type SellerRef,
} from "@fc/api-client";
import { Alert, Button, Input } from "@fc/ui";
import Link from "next/link";
import { useRouter } from "next/navigation";
import * as React from "react";

import { pickInitial, switchColor, groupByColor } from "@/lib/variant-selection";
import { money } from "@/lib/format";
import { useShop } from "@/lib/shop";

type Offer = NonNullable<ProductOffers["data"]>[number];

/**
 * Chi tiết sản phẩm — nơi khách quyết định mua gì.
 *
 * # Ba lựa chọn, theo đúng thứ tự khách nghĩ
 *
 *   màu → size → nhà bán
 *
 * Không phải thứ tự tùy ý. Màu và size xác định MÓN HÀNG (một SKU); nhà
 * bán chỉ là chọn mua món đó của ai. Đảo thứ tự — bắt chọn nhà bán trước —
 * là hỏi "mua của ai" khi còn chưa biết "mua cái gì".
 *
 * Bản trước của trang này bỏ hẳn hai bước đầu: nó đổ toàn bộ offer của mọi
 * SKU vào một danh sách. Khách chọn theo giá mà không biết mình đang mua
 * size nào — với thời trang thì đó không phải chi tiết phụ. Ba dòng cùng
 * gắn nhãn "Đề xuất" cũng vì vậy: buy box tính theo TỪNG SKU, nên gộp ba
 * SKU lại thì cả ba cùng thắng.
 *
 * # Hết hàng thì HIỆN, không ẩn
 *
 * Size và màu không mua được vẫn nằm nguyên trong danh sách, chỉ bị vô
 * hiệu hóa. Ẩn đi thì khách kết luận thương hiệu không làm size của mình
 * và rời đi — thay vì biết là tạm hết.
 *
 * # Việc gom dữ liệu nằm ở lib/variant-selection.ts
 *
 * Đó là logic thuần, có test riêng chạy không cần trình duyệt. Ở đây chỉ
 * còn việc hiển thị và nối sự kiện.
 */
export default function ProductPage({
  params,
}: {
  params: Promise<{ productId: string }>;
}) {
  const { productId } = React.use(params);
  const { api, addItem } = useShop();
  const router = useRouter();

  const [product, setProduct] = React.useState<ProductDetail | null>(null);
  const [offers, setOffers] = React.useState<Offer[]>([]);
  const [sellers, setSellers] = React.useState<Record<string, SellerRef>>({});

  const [skuID, setSkuID] = React.useState<string | null>(null);
  const [selectedColor, setSelectedColor] = React.useState<string | null>(null);
  const [offerID, setOfferID] = React.useState<string | null>(null);

  const [quantity, setQuantity] = React.useState(1);
  const [error, setError] = React.useState<string | null>(null);
  const [adding, setAdding] = React.useState(false);

  React.useEffect(() => {
    let cancelled = false;
    void (async () => {
      try {
        const [p, o] = await Promise.all([
          getProduct(api, productId),
          listProductOffers(api, productId),
        ]);
        if (cancelled) return;

        const list = o.data ?? [];
        setProduct(p);
        setOffers(list);

        const initial = pickInitial(groupByColor(p.variants, list));
        if (initial) {
          setSelectedColor(initial.color);
          setSkuID(initial.skuId);
        }

        // Tên nhà bán tra SAU, không nằm trong Promise.all: giá và nút mua
        // không được chờ một thông tin chỉ dùng để hiển thị.
        const ids = [...new Set(list.map((x) => x.seller_id))];
        const found = await listSellersByIds(api, ids);
        if (cancelled) return;
        setSellers(Object.fromEntries(found.map((seller) => [seller.id, seller])));

        // GHI NHẬN LƯỢT XEM — nửa TRÊN của phễu chuyển đổi.
        //
        // Máy chủ biết mọi việc sau khi khách bấm mua và không biết gì
        // trước đó, nên nếu trang không gửi thì mẫu số của
        // `conversion_rate` vĩnh viễn rỗng (ADR-0020).
        //
        // Gửi SAU khi sản phẩm đã hiện, và không `await` chặn gì: đo đạc
        // không được làm chậm thứ khách tới để xem. Hỏng thì im lặng.
        void sendEvents(api, [
          {
            name: "product_view",
            subject_type: "PRODUCT",
            subject_id: productId,
          },
        ]);
      } catch (e) {
        if (!cancelled) {
          setError(isApiError(e) ? e.message : "Không tải được sản phẩm");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [api, productId]);

  const colorOptions = React.useMemo(
    () => groupByColor(product?.variants, offers),
    [product, offers],
  );

  const color = colorOptions.find((m) => m.color === selectedColor) ?? colorOptions[0];
  const selectedSize =
    color?.sizes.find((s) => s.skuId === skuID)?.size ?? null;

  // Offer của ĐÚNG món hàng đang chọn. Đây là điều làm nhãn "Đề xuất" có
  // nghĩa trở lại: trong phạm vi một SKU, buy box chỉ có một người thắng.
  const skuOffers = React.useMemo(
    () => offers.filter((o) => o.sku_id === skuID),
    [offers, skuID],
  );

  // Chọn sẵn offer thắng buy box mỗi khi món hàng đổi.
  React.useEffect(() => {
    const sellable = skuOffers.filter((o) => o.is_sellable);
    const best =
      sellable.find((o) => o.is_buy_box) ?? sellable[0] ?? skuOffers[0];
    setOfferID(best?.id ?? null);
  }, [skuOffers]);

  if (error) return <Alert tone="danger">{error}</Alert>;
  if (!product) return <p className="muted">Đang tải…</p>;

  const p = product;
  const chosen = skuOffers.find((o) => o.id === offerID);
  const canBuy = chosen?.is_sellable === true;

  // Ảnh theo MÀU đang chọn. Khách chọn màu xanh phải thấy áo xanh — ảnh
  // sai màu là một nguyên nhân hoàn hàng.
  const productImage = [...(p.images ?? [])].sort(
    (a, b) => (a.order ?? 0) - (b.order ?? 0),
  )[0]?.url;
  const image = color?.image ?? productImage;

  function selectColor(name: string) {
    const next = colorOptions.find((m) => m.color === name);
    if (!next) return;
    setSelectedColor(name);
    setSkuID(switchColor(next, selectedSize));
  }

  async function onAdd() {
    if (!offerID) return;
    setAdding(true);
    setError(null);
    try {
      await addItem(offerID, quantity);
      router.push("/cart");
    } catch (e) {
      setError(isApiError(e) ? e.message : "Không thêm được vào giỏ");
    } finally {
      setAdding(false);
    }
  }

  return (
    <div className="product">
      <div className="product__media">
        {image ? <img src={image} alt={p.name} /> : null}
      </div>

      <div>
        <h1>{p.name}</h1>
        {p.description ? <p className="muted">{p.description}</p> : null}

        {colorOptions.length === 0 ? (
          <Alert tone="warning">Sản phẩm này chưa có phiên bản nào để bán.</Alert>
        ) : (
          <>
            <ColorPicker
              colorOptions={colorOptions}
              selected={color?.color ?? null}
              onSelect={selectColor}
            />
            <SizePicker
              color={color}
              selectedSku={skuID}
              onSelect={setSkuID}
            />
          </>
        )}

        <SellerPicker
          offers={skuOffers}
          sellers={sellers}
          selected={offerID}
          onSelect={setOfferID}
        />

        <div className="line__qty">
          <label htmlFor="qty">Số lượng</label>
          <Input
            id="qty"
            type="number"
            min={1}
            value={quantity}
            onChange={(e) => setQuantity(Math.max(1, Number(e.target.value)))}
          />
        </div>

        <div className="actions">
          <Button onClick={onAdd} disabled={!offerID || !canBuy || adding}>
            {adding ? "Đang thêm…" : "Thêm vào giỏ"}
          </Button>
          <WishlistButton productId={productId} />
        </div>

        {colorOptions.length > 0 && skuOffers.length === 0 && (
          <p className="muted">
            Chưa có nhà bán nào chào bán phiên bản này.
          </p>
        )}
        {chosen && !canBuy && (
          <p className="muted">
            Nhà bán này đang hết hàng. Chọn nhà bán khác nếu có.
          </p>
        )}
      </div>
    </div>
  );
}

/**
 * Lưu / bỏ lưu sản phẩm.
 *
 * Khách chưa đăng nhập thấy đường tới trang đăng nhập rồi quay lại đây, thay vì
 * một nút bấm vào mới báo lỗi.
 */
function WishlistButton({ productId }: { productId: string }) {
  const { api, me, authLoading } = useShop();
  // `null` là CHƯA BIẾT: đoán "chưa lưu" thì khách bấm lưu lại món đã lưu.
  const [saved, setSaved] = React.useState<boolean | null>(null);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!me) return;
    let cancelled = false;
    getMyWishlist(api)
      .then((list) => {
        if (cancelled) return;
        setSaved((list.data ?? []).some((i) => i.product_id === productId && !i.variant_id));
      })
      .catch(() => {
        if (!cancelled) setSaved(false);
      });
    return () => {
      cancelled = true;
    };
  }, [api, me, productId]);

  if (authLoading) return null;
  if (!me) {
    return <Link href={`/dang-nhap?next=/products/${productId}`}>Đăng nhập để lưu yêu thích</Link>;
  }

  async function toggle() {
    setBusy(true);
    setError(null);
    try {
      await (saved ? removeWishlistItem(api, productId) : addWishlistItem(api, productId));
      setSaved(!saved);
    } catch (e) {
      setError(isApiError(e) ? e.message : "Không lưu được sản phẩm");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <Button
        variant="secondary"
        aria-pressed={saved === true}
        disabled={busy || saved === null}
        onClick={() => void toggle()}
      >
        {saved ? "Bỏ yêu thích" : "Lưu yêu thích"}
      </Button>
      {error && <Alert tone="danger">{error}</Alert>}
    </>
  );
}

/**
 * ColorPicker — bước 1.
 *
 * Màu hết sạch hàng vẫn hiện, chỉ mờ đi và ghi rõ. Bấm vào vẫn được: khách
 * có quyền xem ảnh màu đó rồi tự quyết định chờ hay đổi màu. Chặn hẳn là
 * giấu thông tin chứ không bảo vệ ai.
 */
function ColorPicker({
  colorOptions,
  selected,
  onSelect,
}: {
  colorOptions: ReturnType<typeof groupByColor>;
  selected: string | null;
  onSelect: (color: string) => void;
}) {
  if (colorOptions.length <= 1) return null;

  return (
    <section className="chon">
      <h2 className="chon__nhan">Màu</h2>
      <div role="radiogroup" aria-label="Màu">
        {colorOptions.map((m) => (
          <button
            key={m.color}
            type="button"
            role="radio"
            aria-checked={m.color === selected}
            className={`chip${m.color === selected ? " chip--chon" : ""}${
              m.inStock ? "" : " chip--het"
            }`}
            onClick={() => onSelect(m.color)}
          >
            {m.color}
            {!m.inStock && <span className="chip__ghi"> · hết hàng</span>}
          </button>
        ))}
      </div>
    </section>
  );
}

/**
 * SizePicker — bước 2.
 *
 * Size hết hàng bị VÔ HIỆU HÓA chứ không ẩn, và khác với màu: chọn một
 * size không mua được thì phần dưới trống rỗng, không nói thêm được gì.
 * Còn màu thì ít nhất đổi được ảnh.
 *
 * Ẩn size hết hàng là sai lầm phổ biến và tốn kém: khách kết luận thương
 * hiệu không làm size của họ và rời đi, thay vì biết là tạm hết.
 */
function SizePicker({
  color,
  selectedSku,
  onSelect,
}: {
  color: ReturnType<typeof groupByColor>[number] | undefined;
  selectedSku: string | null;
  onSelect: (skuId: string) => void;
}) {
  if (!color || color.sizes.length === 0) return null;

  return (
    <section className="chon">
      <h2 className="chon__nhan">Size</h2>
      <div role="radiogroup" aria-label="Size">
        {color.sizes.map((s) => (
          <button
            key={s.skuId}
            type="button"
            role="radio"
            aria-checked={s.skuId === selectedSku}
            disabled={!s.inStock}
            title={s.inStock ? undefined : "Tạm hết hàng"}
            className={`chip${s.skuId === selectedSku ? " chip--chon" : ""}${
              s.inStock ? "" : " chip--het"
            }`}
            onClick={() => onSelect(s.skuId)}
          >
            {s.size}
          </button>
        ))}
      </div>
    </section>
  );
}

/**
 * SellerPicker — bước 3.
 *
 * Chỉ hiện offer của ĐÚNG món hàng đã chọn ở hai bước trên. Nhờ vậy nhãn
 * "Đề xuất" có nghĩa trở lại: buy box tính theo từng SKU, nên trong phạm
 * vi này chỉ có một người thắng.
 *
 * Offer không bán được vẫn hiện (mờ đi): khách cần biết nhà bán đó CÓ bán
 * món này, chỉ là đang hết — đó là thông tin để quyết định chờ hay mua của
 * người khác.
 */
function SellerPicker({
  offers,
  sellers,
  selected,
  onSelect,
}: {
  offers: Offer[];
  sellers: Record<string, SellerRef>;
  selected: string | null;
  onSelect: (offerId: string) => void;
}) {
  if (offers.length === 0) return null;

  return (
    <section className="chon">
      <h2 className="chon__nhan">Nhà bán</h2>
      <div role="radiogroup" aria-label="Nhà bán">
        {offers.map((o) => (
          <label
            key={o.id}
            className={`offer${o.id === selected ? " offer--selected" : ""}${
              o.is_sellable ? "" : " offer--het"
            }`}
          >
            <div className="offer__row">
              <span>
                <input
                  type="radio"
                  name="offer"
                  value={o.id}
                  checked={o.id === selected}
                  onChange={() => onSelect(o.id)}
                />{" "}
                <strong>{money(o.price)}</strong>
                {o.is_buy_box && o.is_sellable && " · Đề xuất"}
              </span>
              <span className="offer__seller">
                {o.condition === "NEW" ? "Hàng mới" : "Đã qua sử dụng"}
              </span>
            </div>

            <div className="offer__seller">
              {sellers[o.seller_id]?.name ?? "Đang tra nhà bán…"}
              {sellers[o.seller_id]?.is_official && " · Chính hãng"}
            </div>

            <div className="offer__seller">
              {o.is_sellable ? "Còn hàng" : "Hết hàng"}
              {o.handling_time_hours
                ? ` · Chuẩn bị ${o.handling_time_hours} giờ`
                : ""}
            </div>
          </label>
        ))}
      </div>
    </section>
  );
}
