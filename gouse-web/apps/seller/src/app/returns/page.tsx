"use client";

import {
  approveReturn,
  inspectReturn,
  isApiError,
  listMyReturns,
  receiveReturn,
  rejectReturn,
  type InspectLine,
  type MyReturns,
} from "@fc/api-client";
import { Alert, Badge, Button, Field, Input } from "@fc/ui";
import * as React from "react";

import { Shell } from "@/components/shell";
import { dateTime, money } from "@/lib/format";
import { returnReasonLabel, returnStatusLabel, returnTone } from "@/lib/status";
import { useSession } from "@/lib/session";

type Return = NonNullable<MyReturns["data"]>[number];

/**
 * Trả hàng — bốn bước, và mỗi bước có hậu quả khác nhau.
 *
 * # Vì sao màn hình này tồn tại
 *
 * Backend có đủ cả bốn bước từ lâu (duyệt · từ chối · nhận hàng · kiểm
 * định) và không ai bấm được: sáu tuyến của luồng này sống ngoài đặc tả
 * OpenAPI cho tới 17/09, nên `openapi-typescript` không sinh kiểu và trang
 * này không gọi được theo cách có kiểu. Xem P3-56.
 *
 * # Thứ tự các bước KHÔNG tùy ý
 *
 *	Chờ duyệt   → duyệt hoặc từ chối
 *	Đã duyệt    → nhận hàng  (đây là bước ĐI TIỀN)
 *	Đã nhận     → kiểm định  (đây là bước quyết định hàng bán lại được không)
 *
 * Giao diện chỉ hiện nút của bước HIỆN TẠI. Hiện cả bốn rồi để backend từ
 * chối là bắt nhà bán học quy trình bằng cách bấm sai.
 */
export default function ReturnsPage() {
  return (
    <Shell>
      <Returns />
    </Shell>
  );
}

function Returns() {
  const { api } = useSession();
  const [rows, setRows] = React.useState<Return[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  const load = React.useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await listMyReturns(api);
      setRows(res.data ?? []);
    } catch (e) {
      setError(isApiError(e) ? e.message : "Không tải được danh sách trả hàng");
    } finally {
      setLoading(false);
    }
  }, [api]);

  React.useEffect(() => {
    void load();
  }, [load]);

  if (loading) return <p>Đang tải…</p>;

  // Việc CẦN LÀM lên trước, theo đúng thứ tự khách đang chờ.
  //
  // Yêu cầu đã xong vẫn hiện: nhà bán cần tra lại khi khách hỏi "tiền của
  // tôi đâu", và một danh sách chỉ có việc chưa làm không trả lời được.
  const actionable = rows.filter((r) =>
    ["REQUESTED", "APPROVED", "RECEIVED"].includes(r.status ?? ""),
  );
  const finished = rows.filter(
    (r) => !["REQUESTED", "APPROVED", "RECEIVED"].includes(r.status ?? ""),
  );

  return (
    <div>
      <h1>Trả hàng</h1>
      {error && <Alert tone="danger">{error}</Alert>}

      {rows.length === 0 && <p className="muted">Chưa có yêu cầu trả hàng nào.</p>}

      {actionable.map((r) => (
        <ReturnCard key={r.id} r={r} onDone={load} />
      ))}

      {finished.length > 0 && (
        <>
          <h2>Đã xử lý</h2>
          {finished.map((r) => (
            <ReturnCard key={r.id} r={r} onDone={load} />
          ))}
        </>
      )}
    </div>
  );
}

function ReturnCard({ r, onDone }: { r: Return; onDone: () => void }) {
  const { api } = useSession();
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [rejecting, setRejecting] = React.useState(false);
  const [reason, setReason] = React.useState("");

  async function run(action: () => Promise<unknown>) {
    setBusy(true);
    setError(null);
    try {
      await action();
      onDone();
    } catch (e) {
      setError(isApiError(e) ? e.message : "Không thực hiện được");
      setBusy(false);
    }
  }

  const items = r.items ?? [];

  return (
    <section className="panel">
      <p>
        <strong>{r.id}</strong>{" "}
        <Badge tone={returnTone(r.status)}>{returnStatusLabel(r.status, r.refund_paid_at)}</Badge>{" "}
        <span className="muted">gửi lúc {dateTime(r.requested_at)}</span>
      </p>

      <p>
        Lý do: <strong>{returnReasonLabel(r.reason_code)}</strong>
        {r.customer_note && <span className="muted"> · “{r.customer_note}”</span>}
      </p>

      <ul className="lines">
        {items.map((i, idx) => (
          <li key={idx} className="line">
            <div>
              <span className="muted">{i.sku_id}</span> × {i.quantity}
              {i.reason_detail && (
                <span className="muted"> · {i.reason_detail}</span>
              )}
            </div>
            <div>{money(i.refund)}</div>
          </li>
        ))}
      </ul>

      <p>
        Hoàn cho khách: <strong>{money(r.refund_amount)}</strong>
      </p>

      {r.reject_reason && (
        <p className="muted">Lý do từ chối: {r.reject_reason}</p>
      )}

      {error && <Alert tone="danger">{error}</Alert>}

      {/* Chờ duyệt: hai lựa chọn, và chúng KHÔNG cân nhau. */}
      {r.status === "REQUESTED" && !rejecting && (
        <p>
          <Button disabled={busy} onClick={() => void run(() => approveReturn(api, r.id!))}>
            Duyệt
          </Button>{" "}
          <Button variant="secondary" disabled={busy} onClick={() => setRejecting(true)}>
            Từ chối
          </Button>
        </p>
      )}

      {/*
        Từ chối BẮT BUỘC có lý do, và ô nhập hiện ra TRƯỚC khi bấm được.
        Một nút "Từ chối" bấm phát ăn ngay sẽ sinh ra những lần từ chối
        không ai giải thích được cho khách.
      */}
      {r.status === "REQUESTED" && rejecting && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            void run(() => rejectReturn(api, r.id!, reason.trim()));
          }}
        >
          <Field label="Lý do từ chối (khách sẽ đọc được)" htmlFor={`tuchoi-${r.id}`}>
            <Input
              id={`tuchoi-${r.id}`}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              required
              minLength={1}
              placeholder="Hàng đã qua sử dụng, không còn tem mác"
            />
          </Field>
          <p>
            <Button type="submit" disabled={busy || reason.trim() === ""}>
              Gửi từ chối
            </Button>{" "}
            <Button
              type="button"
              variant="secondary"
              disabled={busy}
              onClick={() => setRejecting(false)}
            >
              Quay lại
            </Button>
          </p>
        </form>
      )}

      {/* Đã duyệt: chỉ bấm khi hàng ĐÃ về tới nơi — đây là bước ghi khoản
          hoàn. RECEIVED là lượt trước hỏng giữa chừng: bấm lại để chạy tiếp. */}
      {(r.status === "APPROVED" || r.status === "RECEIVED") && (
        <p>
          <Button disabled={busy} onClick={() => void run(() => receiveReturn(api, r.id!))}>
            {r.status === "APPROVED"
              ? "Đã nhận được hàng — hoàn tiền"
              : "Hoàn tất nhận hàng"}
          </Button>
          <span className="muted">
            {" "}
            {r.status === "APPROVED"
              ? "Bấm sau khi hàng về tới kho. Nền tảng sẽ chuyển tiền cho khách."
              : "Lần trước chưa xử lý xong. Bấm lại không ghi trùng."}
          </span>
        </p>
      )}

      {r.status === "REFUNDED" && (
        <Inspect r={r} busy={busy} onRun={run} />
      )}
    </section>
  );
}

/**
 * Kiểm định theo TỪNG DÒNG.
 *
 * Một yêu cầu trả hai món hoàn toàn có thể một món bán lại được và một
 * món hỏng, nên không có nút "duyệt tất".
 *
 * Mặc định là CHƯA chọn, không phải "đạt". Mặc định đạt sẽ đưa hàng hỏng
 * trở lại kệ chỉ vì người kiểm bấm nhanh — và bán lại hàng hỏng cho khách
 * khác gây thiệt hại uy tín lớn hơn nhiều lần giá trị món hàng.
 */
function Inspect({
  r,
  busy,
  onRun,
}: {
  r: Return;
  busy: boolean;
  onRun: (action: () => Promise<unknown>) => void;
}) {
  const { api } = useSession();
  const items = r.items ?? [];
  // Rỗng nghĩa là CHƯA kiểm. Chỉ hỏi những món ấy: gửi lại món đã kiểm thì
  // máy chủ từ chối cả lượt.
  const pending = items.filter((i) => !i.inspection);

  const [results, setResults] = React.useState<Record<string, boolean>>({});
  const [notes, setNotes] = React.useState<Record<string, string>>({});

  if (pending.length === 0) {
    return (
      <p className="muted">
        Đã kiểm định:{" "}
        {items
          .map((i) => `${i.sku_id}: ${i.inspection === "PASSED" ? "đạt" : "hỏng"}`)
          .join(" · ")}
      </p>
    );
  }

  const allChosen = pending.every((i) => results[i.order_line_id!] !== undefined);

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        const lines: InspectLine[] = pending.map((i) => ({
          order_line_id: i.order_line_id!,
          passed: results[i.order_line_id!] === true,
          note: notes[i.order_line_id!]?.trim() || undefined,
        }));
        onRun(() => inspectReturn(api, r.id!, lines));
      }}
    >
      <h3>Kiểm định hàng về</h3>
      {pending.map((i) => {
        const id = i.order_line_id!;
        return (
          <div key={id} className="line">
            <div>
              <span className="muted">{i.sku_id}</span> × {i.quantity}
            </div>
            <div>
              <label>
                <input
                  type="radio"
                  name={`kq-${id}`}
                  checked={results[id] === true}
                  onChange={() => setResults({ ...results, [id]: true })}
                />{" "}
                Bán lại được
              </label>{" "}
              <label>
                <input
                  type="radio"
                  name={`kq-${id}`}
                  checked={results[id] === false}
                  onChange={() => setResults({ ...results, [id]: false })}
                />{" "}
                Hỏng
              </label>
            </div>
            {results[id] === false && (
              <Field label="Hỏng thế nào (bắt buộc)" htmlFor={`ghichu-${id}`}>
                <Input
                  id={`ghichu-${id}`}
                  value={notes[id] ?? ""}
                  onChange={(e) => setNotes({ ...notes, [id]: e.target.value })}
                  required
                  placeholder="Rách vai trái, mất cúc"
                />
              </Field>
            )}
          </div>
        );
      })}
      <p>
        <Button type="submit" disabled={busy || !allChosen}>
          Ghi kết quả kiểm định
        </Button>
        {!allChosen && (
          <span className="muted"> Chọn kết quả cho từng món trước.</span>
        )}
      </p>
    </form>
  );
}
