"use client";

import {
  addMyProductVariant,
  createMyProduct,
  getCategoryTree,
  isApiError,
  listBrandsIMaySell,
  listMyProducts,
  pauseMyProduct,
  resumeMyProduct,
  submitMyProduct,
  updateMyProduct,
  type BrandsIMaySell,
  type CategoryTree,
  type MyProducts,
} from "@fc/api-client";
import { Alert, Badge, Button, Field, Input, Select, Textarea } from "@fc/ui";
import * as React from "react";

import { Shell } from "@/components/shell";
import { VariantImport } from "@/components/variant-import";
import { dateTime } from "@/lib/format";
import {
  GENDERS,
  COLOR_KEY,
  SIZE_KEY,
  PRODUCT_TYPES,
  suggestSkuCode,
  describeVariant,
  productStatusLabel,
  productTone,
  slugFrom,
} from "@/lib/product";
import { useSession } from "@/lib/session";

type Product = NonNullable<MyProducts["data"]>[number];
type Brand = NonNullable<BrandsIMaySell["data"]>[number];
type Cat = NonNullable<CategoryTree["data"]>[number];

/**
 * Sản phẩm của tôi — xem, tạo nháp, gửi duyệt.
 *
 * # Vòng đời quyết định bố cục
 *
 *	DRAFT           chỉ mình thấy. Sửa thoải mái, thiếu gì cũng được.
 *	PENDING_REVIEW  đang chờ người kiểm duyệt. Không sửa được.
 *	ACTIVE          khách thấy.
 *	INACTIVE        tạm ngừng bán.
 *	ARCHIVED        đã lưu trữ.
 *
 * KHÔNG có `REJECTED`: bị từ chối đưa sản phẩm VỀ LẠI `DRAFT` kèm
 * `rejection_reason`. Nên "nháp mới viết" và "nháp vừa bị trả về" trông
 * khác nhau trên màn hình dù cùng một `status` — và LÝ DO TRẢ VỀ là thứ
 * quan trọng nhất trang này mang.
 *
 * # Điều kiện "đủ thông tin" bật ở GỬI DUYỆT, không ở lúc tạo
 *
 * Tạo nháp thiếu ảnh, thiếu mô tả, thiếu biến thể đều được — đó là cách
 * người ta làm việc thật. Gửi duyệt thì không, và backend nói rõ thiếu gì.
 * Biểu mẫu ở đây vì thế chỉ đòi những trường mà CHÍNH lượt tạo cần.
 */
export default function ProductsPage() {
  return (
    <Shell>
      <Products />
    </Shell>
  );
}

function Products() {
  const { api } = useSession();
  const [rows, setRows] = React.useState<Product[]>([]);
  const [brands, setBrands] = React.useState<Brand[]>([]);
  const [cats, setCats] = React.useState<Cat[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [creating, setCreating] = React.useState(false);

  const load = React.useCallback(async () => {
    setError(null);
    try {
      const [productRes, brandRes, categoryRes] = await Promise.all([
        listMyProducts(api),
        listBrandsIMaySell(api),
        getCategoryTree(api),
      ]);
      setRows(productRes.data ?? []);
      setBrands(brandRes.data ?? []);
      setCats(categoryRes.data ?? []);
    } catch (e) {
      setError(isApiError(e) ? e.message : "Không tải được danh sách sản phẩm");
    } finally {
      setLoading(false);
    }
  }, [api]);

  React.useEffect(() => {
    void load();
  }, [load]);

  if (loading) return <p>Đang tải…</p>;

  return (
    <div>
      <h1>Sản phẩm của tôi</h1>
      {error && <Alert tone="danger">{error}</Alert>}

      {!creating && (
        <p>
          <Button onClick={() => setCreating(true)} disabled={brands.length === 0}>
            Tạo sản phẩm mới
          </Button>
        </p>
      )}

      {/*
        KHÔNG có thương hiệu nào thì nói vì sao, thay vì hiện một nút bấm
        không được. Đây là hàng rào chống hàng giả đang làm việc, không
        phải hệ thống hỏng — và nhà bán cần biết phải làm gì tiếp.
      */}
      {brands.length === 0 && (
        <Alert tone="warning">
          Gian hàng của bạn chưa được phép đăng bán dưới thương hiệu nào.
          Liên hệ nền tảng để được cấp quyền cho thương hiệu bạn phân phối.
        </Alert>
      )}

      {creating && (
        <CreateProduct
          brands={brands}
          cats={cats}
          onDone={() => {
            setCreating(false);
            void load();
          }}
          onCancel={() => setCreating(false)}
        />
      )}

      <ProductTable rows={rows} onChange={load} />
    </div>
  );
}

function CreateProduct({
  brands,
  cats,
  onDone,
  onCancel,
}: {
  brands: Brand[];
  cats: Cat[];
  onDone: () => void;
  onCancel: () => void;
}) {
  const { api } = useSession();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const [brandID, setBrandID] = React.useState(brands[0]?.id ?? "");
  const [catID, setCatID] = React.useState("");
  const [name, setName] = React.useState("");
  const [slug, setSlug] = React.useState("");
  const [slugEdited, setSlugEdited] = React.useState(false);
  const [productType, setProductType] = React.useState("TOP");
  const [gender, setGender] = React.useState("WOMEN");
  const [description, setDescription] = React.useState("");
  const [material, setMaterial] = React.useState("");
  const [image, setImage] = React.useState("");

  const flatCategories = React.useMemo(() => flatten(cats), [cats]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await createMyProduct(api, {
        brand_id: brandID,
        category_id: catID,
        name: name.trim(),
        slug: slug.trim(),
        product_type: productType,
        gender_target: gender,
        description: description.trim() || undefined,
        material_composition: material.trim() || undefined,
        images: image
          .split("\n")
          .map((x) => x.trim())
          .filter(Boolean),
      });
      onDone();
    } catch (err) {
      setError(isApiError(err) ? err.message : "Không tạo được sản phẩm");
      setBusy(false);
    }
  }

  return (
    <section className="panel">
      <h2>Sản phẩm mới</h2>
      <p className="muted">
        Sản phẩm sinh ra ở trạng thái <strong>Nháp</strong> — chưa ai thấy.
        Ảnh, biến thể và bảng size bổ sung sau; chúng chỉ bắt buộc khi gửi
        duyệt.
      </p>

      {error && <Alert tone="danger">{error}</Alert>}

      <form onSubmit={submit}>
        <Field label="Thương hiệu" htmlFor="th">
          <Select
            id="th"
            value={brandID}
            onChange={(e) => setBrandID(e.target.value)}
            required
          >
            {brands.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
                {b.protection_level === "RESTRICTED" ? " (của bạn)" : ""}
              </option>
            ))}
          </Select>
        </Field>

        {/*
          Danh mục BẮT BUỘC, và ô này có `required`.
          Miền đòi danh mục; tầng HTTP từng coi nó là tùy chọn và trả 500
          khi thiếu. Chặn ở đây là để nhà bán không bao giờ chạm vào lỗi
          ấy — nhưng backend vẫn kiểm lại, vì giao diện không phải hàng rào.
        */}
        <Field label="Danh mục" htmlFor="dm">
          <Select
            id="dm"
            value={catID}
            onChange={(e) => setCatID(e.target.value)}
            required
          >
            <option value="">— chọn danh mục —</option>
            {flatCategories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.label}
              </option>
            ))}
          </Select>
        </Field>

        <Field label="Tên sản phẩm" htmlFor="ten">
          <Input
            id="ten"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              // Slug tự sinh cho tới khi người dùng tự sửa. Bắt gõ tay một
              // chuỗi không dấu là bước dễ bỏ nhất của cả biểu mẫu.
              if (!slugEdited) setSlug(slugFrom(e.target.value));
            }}
            required
          />
        </Field>

        <Field
          label="Đường dẫn (slug)"
          htmlFor="slug"
          hint="Nằm trong địa chỉ trang sản phẩm. Phải khác mọi sản phẩm đã có."
        >
          <Input
            id="slug"
            value={slug}
            onChange={(e) => {
              setSlugEdited(true);
              setSlug(e.target.value);
            }}
            required
          />
        </Field>

        <Field label="Loại" htmlFor="loai">
          <Select id="loai" value={productType} onChange={(e) => setProductType(e.target.value)}>
            {PRODUCT_TYPES.map((x) => (
              <option key={x.code} value={x.code}>
                {x.label}
              </option>
            ))}
          </Select>
        </Field>

        <Field label="Dành cho" htmlFor="gioi">
          <Select id="gioi" value={gender} onChange={(e) => setGender(e.target.value)}>
            {GENDERS.map((x) => (
              <option key={x.code} value={x.code}>
                {x.label}
              </option>
            ))}
          </Select>
        </Field>

        <Field label="Mô tả" htmlFor="mota">
          <Textarea
            id="mota"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            rows={3}
          />
        </Field>

        <Field
          label="Thành phần chất liệu"
          htmlFor="cl"
          hint="Ví dụ: 80% cotton, 20% polyester. Bắt buộc khi gửi duyệt."
        >
          <Input
            id="cl"
            value={material}
            onChange={(e) => setMaterial(e.target.value)}
          />
        </Field>

        {/*
          Ảnh KHÔNG bắt buộc lúc tạo.

          Từ 17 tới 19/09/2026 ô này có `required`, vì khi ấy KHÔNG có
          đường sửa sản phẩm: tạo thiếu ảnh là tạo một bản ghi chết vĩnh
          viễn. Nay có PATCH (P3-65), nên nháp thiếu ảnh bổ sung sau được —
          đúng như miền vốn cho phép.
        */}
        <Field
          label="Ảnh sản phẩm"
          htmlFor="anh"
          hint="Mỗi dòng một địa chỉ ảnh; ảnh đầu là ảnh bìa. Bổ sung sau được."
        >
          <Textarea
            id="anh"
            value={image}
            onChange={(e) => setImage(e.target.value)}
            rows={3}
            placeholder="https://cdn.example.com/anh-1.jpg"
          />
        </Field>

        <p className="actions">
          <Button type="submit" disabled={busy}>
            Tạo nháp
          </Button>
          <Button type="button" variant="secondary" disabled={busy} onClick={onCancel}>
            Hủy
          </Button>
        </p>
      </form>
    </section>
  );
}

/** Cây danh mục → danh sách phẳng có thụt lề, giữ quan hệ cha–con. */
function flatten(cats: Cat[], depth = 0): { id: string; label: string }[] {
  const out: { id: string; label: string }[] = [];
  for (const c of cats) {
    out.push({ id: c.id!, label: `${"— ".repeat(depth)}${c.name}` });
    const children = (c.children ?? []) as Cat[];
    if (children.length) out.push(...flatten(children, depth + 1));
  }
  return out;
}

function ProductTable({ rows, onChange }: { rows: Product[]; onChange: () => void }) {
  if (rows.length === 0) {
    return <p className="muted">Chưa có sản phẩm nào.</p>;
  }
  return (
    <section>
      <h2>Đã có</h2>
      {rows.map((p) => (
        <ProductRow key={p.id} p={p} onChange={onChange} />
      ))}
    </section>
  );
}

function ProductRow({ p, onChange }: { p: Product; onChange: () => void }) {
  const { api } = useSession();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const takenDown = Boolean(p.takedown);

  async function run(action: typeof submitMyProduct, fallback: string) {
    setBusy(true);
    setError(null);
    try {
      await action(api, p.id!);
      onChange();
    } catch (e) {
      // Backend nói THIẾU GÌ ("Sản phẩm chưa có ảnh nào", "chưa có biến
      // thể nào"). Hiện nguyên văn: đó là danh sách việc cần làm.
      setError(isApiError(e) ? e.message : fallback);
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="panel">
      <p>
        <strong>{p.name}</strong>{" "}
        <Badge tone={productTone(p.status, p.rejection_reason, takenDown)}>
          {productStatusLabel(p.status, p.rejection_reason, takenDown)}
        </Badge>{" "}
        <span className="muted">{p.slug}</span>
      </p>
      <p className="muted">Tạo lúc {dateTime(p.created_at)}</p>

      {/*
        LÝ DO TỪ CHỐI là thông tin quan trọng nhất trang này mang.
        Không có nó, nhà bán chỉ biết mình bị từ chối và sẽ gửi lại y hệt.
      */}
      {p.rejection_reason && (
        <Alert tone="danger">
          Bị trả về: {p.rejection_reason}
        </Alert>
      )}

      {p.takedown && (
        <Alert tone="danger" title="Nền tảng đã gỡ sản phẩm này">
          {p.takedown.reason}
          {p.status === "INACTIVE" &&
            " — sửa thông tin theo lý do này, sản phẩm sẽ được gửi duyệt lại."}
        </Alert>
      )}

      {error && <Alert tone="danger">{error}</Alert>}

      {isEditable(p) && (
        <EditProduct p={p} onChange={onChange} />
      )}

      <Variants p={p} onChange={onChange} />

      {p.status === "DRAFT" && (
        <p>
          <Button disabled={busy} onClick={() => void run(submitMyProduct, "Không gửi duyệt được")}>
            Gửi duyệt
          </Button>
          <span className="muted">
            {" "}
            Cần đủ mô tả, ảnh, biến thể và bảng size.
          </span>
        </p>
      )}

      {p.status === "ACTIVE" && (
        <p>
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => void run(pauseMyProduct, "Không ngừng bán được")}
          >
            Ngừng bán
          </Button>
          <span className="muted"> Khách không mua được nữa; bán lại lúc nào cũng được.</span>
        </p>
      )}

      {p.status === "INACTIVE" && !takenDown && (
        <p>
          <Button disabled={busy} onClick={() => void run(resumeMyProduct, "Không bán lại được")}>
            Bán lại
          </Button>
        </p>
      )}
    </section>
  );
}

/** Khớp `Product.IsEditable` ở máy chủ. */
function isEditable(p: Product): boolean {
  return (
    p.status === "DRAFT" ||
    p.status === "ACTIVE" ||
    (p.status === "INACTIVE" && Boolean(p.takedown))
  );
}

/**
 * Biến thể của một sản phẩm — xem cái đã có, thêm cái mới.
 *
 * # Ô CỐ ĐỊNH, không phải cặp khóa–giá trị tự do
 *
 * `variant.go` nói vì sao: nếu mỗi gian hàng tự đặt tên khóa ("color",
 * "colour", "mau_sac") thì bộ lọc theo màu của cả danh mục vô dụng. Biểu
 * mẫu cho hai ô Màu và Size, nên chuẩn ấy được cưỡng chế bằng HÌNH DẠNG
 * giao diện chứ không bằng một dòng hướng dẫn ai cũng bỏ qua.
 *
 * # Thêm từng cái chỉ ở DRAFT; nhập tệp thì cả hàng đang bán
 *
 * Thêm vào hàng đang bán đưa nó về hàng chờ duyệt, tức tạm ẩn. Làm từng cái một
 * thì mỗi size mới là một lần ẩn, nên ở đó chỉ mời nhập cả lượt.
 */
function Variants({ p, onChange }: { p: Product; onChange: () => void }) {
  const { api } = useSession();
  const vs = p.variants ?? [];
  const [open, setOpen] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const [color, setColor] = React.useState("");
  const [size, setSize] = React.useState("");
  const [code, setCode] = React.useState("");
  const [codeEdited, setCodeEdited] = React.useState(false);

  function applySuggestion(m: string, s: string) {
    if (!codeEdited) setCode(suggestSkuCode(p.slug ?? "", m, s));
  }

  async function addVariant(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await addMyProductVariant(api, p.id!, {
        attributes: { [COLOR_KEY]: color.trim(), [SIZE_KEY]: size.trim() },
        skus: [{ sku_code: code.trim() }],
      });
      setColor("");
      setSize("");
      setCode("");
      setCodeEdited(false);
      setOpen(false);
      onChange();
    } catch (err) {
      // Backend từ chối tổ hợp TRÙNG (409) và mã SKU đã có người dùng.
      // Hiện nguyên văn: cả hai đều là việc nhà bán sửa được ngay.
      setError(isApiError(err) ? err.message : "Không thêm được biến thể");
    } finally {
      // `finally`, KHÔNG chỉ ở nhánh lỗi.
      //
      // Bản đầu chỉ đặt lại `busy` khi thất bại. Component này KHÔNG bị
      // tháo sau một lần thêm thành công — danh sách chỉ render lại — nên
      // `busy` đứng mãi ở `true` và nút "Thêm" tắt vĩnh viễn. Nhà bán thêm
      // được ĐÚNG MỘT biến thể mỗi lần tải trang.
      //
      // Trình duyệt bắt được, TypeScript thì không: một biến trạng thái
      // không bao giờ trở về là chuyện đúng kiểu.
      setBusy(false);
    }
  }

  return (
    <div>
      {vs.length === 0 ? (
        <p className="muted">
          Chưa có biến thể nào — sản phẩm chưa gửi duyệt được.
        </p>
      ) : (
        <ul className="lines">
          {vs.map((v) => (
            <li key={v.id} className="line">
              <div>{describeVariant(v.attributes)}</div>
              <div className="muted">
                {(v.skus ?? []).map((s) => s.sku_code).join(" · ") || "—"}
              </div>
            </li>
          ))}
        </ul>
      )}

      {!open && isEditable(p) && (
        <div className="actions">
          {p.status === "DRAFT" && (
            <Button variant="secondary" onClick={() => setOpen(true)}>
              Thêm biến thể
            </Button>
          )}
          <VariantImport product={p} onChange={onChange} />
        </div>
      )}

      {p.status === "DRAFT" && open && (
        <form onSubmit={addVariant}>
          {error && <Alert tone="danger">{error}</Alert>}

          <Field label="Màu" htmlFor={`mau-${p.id}`}>
            <Input
              id={`mau-${p.id}`}
              value={color}
              onChange={(e) => {
                setColor(e.target.value);
                applySuggestion(e.target.value, size);
              }}
              placeholder="Đen"
              required
            />
          </Field>

          <Field
            label="Size"
            htmlFor={`size-${p.id}`}
            hint="Theo bảng size của sản phẩm: S/M/L, 38/39/40…"
          >
            <Input
              id={`size-${p.id}`}
              value={size}
              onChange={(e) => {
                setSize(e.target.value);
                applySuggestion(color, e.target.value);
              }}
              placeholder="M"
              required
            />
          </Field>

          <Field
            label="Mã SKU"
            htmlFor={`sku-${p.id}`}
            hint="Mã kho đọc được. Phải khác mọi mã đã có trên hệ thống."
          >
            <Input
              id={`sku-${p.id}`}
              value={code}
              onChange={(e) => {
                setCodeEdited(true);
                setCode(e.target.value);
              }}
              required
            />
          </Field>

          <p className="actions">
            <Button type="submit" disabled={busy}>
              Thêm
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={busy}
              onClick={() => setOpen(false)}
            >
              Hủy
            </Button>
          </p>
        </form>
      )}
    </div>
  );
}

/**
 * Sửa sản phẩm — nháp, hoặc hàng ĐANG BÁN.
 *
 * # Điền sẵn giá trị hiện tại, gửi đi CHỈ những gì đã đổi
 *
 * Điền sẵn để nhà bán sửa một chữ không phải gõ lại cả mô tả. Chỉ gửi phần
 * đã đổi vì đó là nghĩa của PATCH: trường vắng thì máy chủ giữ nguyên. Gửi
 * lại mọi ô thì đúng hôm nay, và sai vào ngày có hai người cùng sửa — người
 * sau ghi đè phần người trước vừa đổi mà mình không hề chạm vào.
 *
 * # Hàng đang bán: nói TRƯỚC hậu quả, không để họ phát hiện sau
 *
 * Sửa hàng đang bán đưa nó về hàng chờ duyệt, tức TẠM ẨN khỏi cửa hàng.
 * Một nhà bán sửa một dấu phẩy rồi thấy hàng biến mất mà không được báo
 * trước sẽ nghĩ hệ thống hỏng — và lần sau họ không dám sửa gì nữa.
 *
 * # Thương hiệu KHÔNG có ở đây
 *
 * Không phải quên: thương hiệu được kiểm quyền bán một lần lúc tạo, và cho
 * đổi ở đây là cửa sau qua hàng rào chống hàng giả. Máy chủ từ chối; giao
 * diện không mời.
 */
function EditProduct({ p, onChange }: { p: Product; onChange: () => void }) {
  const { api } = useSession();
  const [open, setOpen] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const initial = React.useMemo(
    () => ({
      name: p.name ?? "",
      description: p.description ?? "",
      material_composition: p.material_composition ?? "",
      care_instructions: p.care_instructions ?? "",
      origin_country: p.origin_country ?? "",
      images: (p.images ?? []).join("\n"),
    }),
    [p],
  );
  const [f, setF] = React.useState(initial);

  // Mở lại biểu mẫu thì bắt đầu từ giá trị MỚI NHẤT, không phải giá trị
  // của lần mở trước — danh sách đã tải lại sau mỗi lần lưu.
  React.useEffect(() => {
    if (!open) setF(initial);
  }, [initial, open]);

  function change(k: keyof typeof initial) {
    return (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      setF({ ...f, [k]: e.target.value });
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();

    const body: Record<string, unknown> = {};
    for (const k of [
      "name",
      "description",
      "material_composition",
      "care_instructions",
      "origin_country",
    ] as const) {
      if (f[k].trim() !== initial[k].trim()) body[k] = f[k].trim();
    }
    if (f.images !== initial.images) {
      body.images = f.images
        .split("\n")
        .map((x) => x.trim())
        .filter(Boolean);
    }
    if (Object.keys(body).length === 0) {
      setOpen(false);
      return;
    }

    setBusy(true);
    setError(null);
    try {
      await updateMyProduct(api, p.id!, body);
      setOpen(false);
      onChange();
    } catch (err) {
      setError(isApiError(err) ? err.message : "Không lưu được");
    } finally {
      setBusy(false);
    }
  }

  const isActive = p.status === "ACTIVE";
  const needsReview = p.status !== "DRAFT";

  if (!open) {
    return (
      <p>
        <Button variant="secondary" onClick={() => setOpen(true)}>
          Sửa thông tin
        </Button>
        {isActive && (
          <span className="muted">
            {" "}
            Sửa hàng đang bán sẽ đưa nó về hàng chờ duyệt.
          </span>
        )}
      </p>
    );
  }

  return (
    <form onSubmit={save}>
      {error && <Alert tone="danger">{error}</Alert>}

      {/*
        Cảnh báo đặt TRONG biểu mẫu, ngay trên các ô — không phải ở hộp
        xác nhận sau khi bấm Lưu. Người ta đọc trước khi gõ, không đọc
        trước khi bấm.
      */}
      {isActive && (
        <Alert tone="warning">
          Sản phẩm này <strong>đang bán</strong>. Lưu thay đổi sẽ đưa nó về
          hàng chờ duyệt và <strong>tạm ẩn khỏi cửa hàng</strong> cho tới
          khi được duyệt lại.
        </Alert>
      )}
      <Field label="Tên sản phẩm" htmlFor={`s-ten-${p.id}`}>
        <Input id={`s-ten-${p.id}`} value={f.name} onChange={change("name")} required />
      </Field>
      <Field label="Mô tả" htmlFor={`s-mota-${p.id}`}>
        <Textarea
          id={`s-mota-${p.id}`}
          value={f.description}
          onChange={change("description")}
          rows={3}
        />
      </Field>
      <Field label="Thành phần chất liệu" htmlFor={`s-cl-${p.id}`}>
        <Input
          id={`s-cl-${p.id}`}
          value={f.material_composition}
          onChange={change("material_composition")}
        />
      </Field>
      <Field label="Hướng dẫn bảo quản" htmlFor={`s-bq-${p.id}`}>
        <Input
          id={`s-bq-${p.id}`}
          value={f.care_instructions}
          onChange={change("care_instructions")}
        />
      </Field>
      <Field label="Xuất xứ" htmlFor={`s-xx-${p.id}`}>
        <Input
          id={`s-xx-${p.id}`}
          value={f.origin_country}
          onChange={change("origin_country")}
        />
      </Field>
      <Field
        label="Ảnh sản phẩm"
        htmlFor={`s-anh-${p.id}`}
        hint="Mỗi dòng một ảnh; ảnh đầu là ảnh bìa. Danh sách này THAY THẾ danh sách cũ."
      >
        <Textarea
          id={`s-anh-${p.id}`}
          value={f.images}
          onChange={change("images")}
          rows={3}
        />
      </Field>
      <p className="actions">
        <Button type="submit" disabled={busy}>
          {needsReview ? "Lưu và gửi duyệt lại" : "Lưu"}
        </Button>
        <Button
          type="button"
          variant="secondary"
          disabled={busy}
          onClick={() => setOpen(false)}
        >
          Hủy
        </Button>
      </p>
    </form>
  );
}
