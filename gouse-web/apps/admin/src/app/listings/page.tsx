"use client";

import {
  isApiError,
  listAllProducts,
  listSellersByIds,
  restoreProduct,
  takeDownProduct,
  type AllProductsQuery,
  type SellerRef,
  type StaffProduct,
} from "@fc/api-client";
import { Alert, Badge, Button, Field, Input, ReasonDialog, Select } from "@fc/ui";
import * as React from "react";

import { Shell } from "@/components/shell";
import { dateTime } from "@/lib/format";
import { useSession } from "@/lib/session";

type Status = NonNullable<AllProductsQuery["status"]>;
type Tone = React.ComponentProps<typeof Badge>["tone"];

const STATUSES: { code: Status; label: string; tone: Tone }[] = [
  { code: "ACTIVE", label: "Đang bán", tone: "success" },
  { code: "INACTIVE", label: "Ngừng bán", tone: "neutral" },
  { code: "PENDING_REVIEW", label: "Chờ duyệt", tone: "info" },
  { code: "DRAFT", label: "Nháp", tone: "warning" },
  { code: "ARCHIVED", label: "Đã lưu trữ", tone: "neutral" },
];

/**
 * Tìm và gỡ sản phẩm trên sàn.
 *
 * Trước CORE-7, cách duy nhất để lấy một sản phẩm vi phạm xuống là đình chỉ cả
 * nhà bán. Trang này gỡ đúng một sản phẩm và cho bán lại được.
 */
export default function ListingsPage() {
  return (
    <Shell>
      <Listings />
    </Shell>
  );
}

function Listings() {
  const { api } = useSession();
  const [input, setInput] = React.useState("");
  const [query, setQuery] = React.useState<{ q: string; status: Status | "" }>({
    q: "",
    status: "ACTIVE",
  });
  const [rows, setRows] = React.useState<StaffProduct[]>([]);
  const [cursor, setCursor] = React.useState<string | null>(null);
  const [sellers, setSellers] = React.useState<Record<string, SellerRef>>({});
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  // Đổi bộ lọc khi lượt trước chưa về: kết quả cũ không được đè lên cái mới.
  const latest = React.useRef(0);

  const load = React.useCallback(
    async (after: string | null) => {
      const request = ++latest.current;
      setLoading(true);
      setError(null);
      try {
        const res = await listAllProducts(api, {
          q: query.q || undefined,
          status: query.status || undefined,
          cursor: after ?? undefined,
        });
        if (request !== latest.current) return;
        setRows((old) => (after ? [...old, ...res.data] : res.data));
        setCursor(res.pagination.next_cursor ?? null);

        const ids = [...new Set(res.data.map((p) => p.created_by_seller_id).filter(Boolean))];
        if (ids.length === 0) return;
        const found = await listSellersByIds(api, ids as string[]);
        setSellers((old) => ({ ...old, ...Object.fromEntries(found.map((s) => [s.id!, s])) }));
      } catch (e) {
        if (request === latest.current) {
          setError(isApiError(e) ? e.message : "Không tải được danh sách sản phẩm");
        }
      } finally {
        if (request === latest.current) setLoading(false);
      }
    },
    [api, query],
  );

  React.useEffect(() => {
    void load(null);
  }, [load]);

  return (
    <div>
      <header className="page__header">
        <h1>Sản phẩm trên sàn</h1>
        <p className="page__lead">
          Gỡ đúng một sản phẩm vi phạm. Các sản phẩm khác của nhà bán vẫn bán, và đơn
          đã đặt vẫn được giao.
        </p>
      </header>

      <form
        className="toolbar"
        onSubmit={(e) => {
          e.preventDefault();
          setQuery({ ...query, q: input.trim() });
        }}
      >
        <Field label="Tìm sản phẩm" htmlFor="listing-q">
          <Input id="listing-q" placeholder="Tên, mã hoặc liên kết" value={input} onChange={(e) => setInput(e.target.value)} />
        </Field>
        <Field label="Trạng thái" htmlFor="listing-status">
          <Select
            id="listing-status"
            value={query.status}
            onChange={(e) => setQuery({ q: input.trim(), status: e.target.value as Status | "" })}
          >
            <option value="">Tất cả</option>
            {STATUSES.map((s) => (
              <option key={s.code} value={s.code}>
                {s.label}
              </option>
            ))}
          </Select>
        </Field>
        <Button type="submit">Tìm</Button>
      </form>

      {error && <Alert tone="danger">{error}</Alert>}
      {!loading && !error && rows.length === 0 && (
        <p className="muted">
          Không có sản phẩm nào khớp
          {query.status !== "" && " ở trạng thái đang chọn — thử “Tất cả”"}.
        </p>
      )}

      {rows.map((p) => (
        <ListingCard
          key={p.id}
          p={p}
          seller={p.created_by_seller_id ? sellers[p.created_by_seller_id] : undefined}
          // Thay tại chỗ, không tải lại: tải lại làm mất vị trí đang xem, và hàng
          // vừa gỡ biến khỏi bộ lọc "Đang bán" trước khi kịp thấy kết quả.
          onChange={(next) => setRows((old) => old.map((x) => (x.id === next.id ? next : x)))}
        />
      ))}

      {loading && <p>Đang tải…</p>}
      {!loading && cursor && (
        <Button variant="secondary" onClick={() => void load(cursor)}>
          Xem thêm
        </Button>
      )}
    </div>
  );
}

function ListingCard({
  p,
  seller,
  onChange,
}: {
  p: StaffProduct;
  seller: SellerRef | undefined;
  onChange: (next: StaffProduct) => void;
}) {
  const { api } = useSession();
  const [open, setOpen] = React.useState(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  const takenDown = Boolean(p.takedown);
  const status = STATUSES.find((s) => s.code === p.status);
  const canTakeDown = !takenDown && (p.status === "ACTIVE" || p.status === "INACTIVE");
  const canRestore = takenDown && p.status === "INACTIVE";

  async function run(reason: string) {
    setBusy(true);
    setError(null);
    try {
      const action = canRestore ? restoreProduct : takeDownProduct;
      onChange(await action(api, p.id, reason));
      setOpen(false);
    } catch (e) {
      setError(isApiError(e) ? e.message : "Thao tác không thành công");
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="panel" aria-label={p.name}>
      <p>
        <strong>{p.name}</strong>{" "}
        <Badge tone={takenDown ? "danger" : (status?.tone ?? "neutral")}>
          {takenDown && p.status === "INACTIVE" ? "Đã gỡ" : (status?.label ?? p.status)}
        </Badge>{" "}
        <span className="muted">{p.slug}</span>
      </p>
      <p className="muted">
        Gian hàng: {seller?.name ?? (p.created_by_seller_id || "nền tảng")} · Tạo lúc{" "}
        {dateTime(p.created_at)}
      </p>

      {p.images?.[0] && (
        <div className="anh-duyet">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={p.images[0]} alt="" loading="lazy" />
        </div>
      )}

      {p.takedown && (
        <Alert tone="warning">
          Gỡ lúc {dateTime(p.takedown.at)}: {p.takedown.reason}
          {p.status === "PENDING_REVIEW" && " — nhà bán đã sửa, xem ở trang Duyệt sản phẩm."}
        </Alert>
      )}

      {(canTakeDown || canRestore) && (
        <Button variant={canRestore ? "secondary" : "danger"} onClick={() => setOpen(true)}>
          {canRestore ? "Cho bán lại" : "Gỡ khỏi sàn"}
        </Button>
      )}

      <ReasonDialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          setError(null);
        }}
        title={`${canRestore ? "Cho bán lại" : "Gỡ khỏi sàn"}: ${p.name}`}
        impact={
          canRestore ? (
            <span>
              Sản phẩm trở về trạng thái <strong>trước khi bị gỡ</strong>.
            </span>
          ) : (
            <span>
              Khách <strong>không mua được nữa</strong>, kể cả món đã nằm trong giỏ. Đơn đã
              đặt không bị ảnh hưởng. Lý do dưới đây <strong>nhà bán đọc được nguyên văn</strong>.
            </span>
          )
        }
        confirmLabel={canRestore ? "Cho bán lại" : "Gỡ sản phẩm"}
        confirmTone={canRestore ? "primary" : "danger"}
        submitting={busy}
        serverError={error}
        onConfirm={(reason) => void run(reason)}
      />
    </section>
  );
}
