"use client";

import {
  approveRefundRequest,
  isApiError,
  listRefundRequests,
  markRefundPaid,
  type AdminRefundRequest,
} from "@fc/api-client";
import { Alert, Badge, Button, ReasonDialog, Table, type Column } from "@fc/ui";
import * as React from "react";

import { Shell } from "@/components/shell";
import { dateTime, money, shortId } from "@/lib/format";
import { useSession } from "@/lib/session";
import { refundRequestTone } from "@/lib/status";

/**
 * Trang HOÀN TIỀN KHÁCH — phần hàng đã trả tiền mà không được giao (P3-96,
 * P3-97), và hàng khách trả lại (P3-101). Khoản trả hàng vào thẳng bước chuyển
 * tiền: nhà bán nhận hàng là lúc phát sinh nghĩa vụ.
 *
 * Hệ thống tự mở yêu cầu, nhưng KHÔNG tự hoàn. Hai bước, mỗi bước cần lý do:
 * duyệt khoản phải hoàn, rồi ghi nhận khi đã chuyển khoản xong. Không có nút từ chối — khách đã trả cho món không được giao,
 * nên khoản này luôn phải hoàn.
 */
export default function RefundRequestsPage() {
  return (
    <Shell>
      <RefundRequestsView />
    </Shell>
  );
}

/** Hai trạng thái còn việc phải làm. */
const OPEN = "OPEN";

const FILTERS = [
  { value: OPEN, label: "Cần xử lý" },
  { value: "PENDING", label: "Chờ duyệt" },
  { value: "APPROVED", label: "Chờ chuyển tiền" },
  { value: "PAID", label: "Đã chuyển" },
  { value: "", label: "Tất cả" },
];

const SOURCE_LABELS: Record<string, string> = {
  CANCELLATION: "Hàng không được giao",
  RETURN: "Khách trả hàng",
};

/** Bước ký ứng với từng trạng thái. Trạng thái không có ở đây là đã xong. */
const STEPS: Record<
  string,
  {
    sign: typeof approveRefundRequest;
    button: string;
    title: string;
    warning: string;
  }
> = {
  PENDING: {
    sign: approveRefundRequest,
    button: "Duyệt",
    title: "Duyệt hoàn tiền",
    warning:
      "Bước này KHÔNG chuyển tiền — chỉ ghi khoản phải trả khách vào sổ cái. Duyệt rồi không rút lại được.",
  },
  APPROVED: {
    sign: markRefundPaid,
    button: "Đã chuyển tiền",
    title: "Ghi nhận đã chuyển tiền",
    warning:
      "Bước này KHÔNG chuyển tiền. Chỉ bấm sau khi đã chuyển khoản cho khách xong; nên ghi mã giao dịch vào lý do.",
  },
};

function RefundRequestsView() {
  const { api } = useSession();
  // Mở ra là thấy việc CẦN LÀM, không phải toàn bộ lịch sử.
  const [status, setStatus] = React.useState(OPEN);
  const [rows, setRows] = React.useState<AdminRefundRequest[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  const [pending, setPending] = React.useState<AdminRefundRequest | null>(null);
  const [actionError, setActionError] = React.useState<string | null>(null);
  const [submitting, setSubmitting] = React.useState(false);

  const load = React.useCallback(
    async (wanted: string) => {
      setLoading(true);
      setError(null);
      try {
        const statuses = wanted === OPEN ? ["PENDING", "APPROVED"] : [wanted || undefined];
        const pages = await Promise.all(
          statuses.map((s) => listRefundRequests(api, { status: s, limit: 100 })),
        );
        setRows(pages.flatMap((p) => p.data ?? []));
      } catch (e) {
        setError(errorText(e));
      } finally {
        setLoading(false);
      }
    },
    [api],
  );

  React.useEffect(() => {
    void load(status);
  }, [load, status]);

  async function onConfirm(reason: string) {
    const step = pending && STEPS[pending.status];
    if (!step) return;
    setSubmitting(true);
    setActionError(null);
    try {
      await step.sign(api, pending.id, reason, crypto.randomUUID());
      setPending(null);
      await load(status);
    } catch (e) {
      setActionError(errorText(e));
    } finally {
      setSubmitting(false);
    }
  }

  const activeStep = pending ? STEPS[pending.status] : undefined;

  const columns: Column<AdminRefundRequest>[] = [
    {
      header: "Đơn hàng",
      cell: (r) => <span className="mono">{r.order_number}</span>,
    },
    {
      header: "Gian hàng",
      cell: (r) => <span className="mono">{shortId(r.seller_id)}</span>,
    },
    {
      header: "Lý do hoàn",
      cell: (r) => SOURCE_LABELS[r.source] ?? r.source,
    },
    { header: "Mở lúc", cell: (r) => dateTime(r.created_at) },
    {
      header: "Trạng thái",
      cell: (r) => <Badge tone={refundRequestTone(r.status)}>{r.status}</Badge>,
    },
    {
      header: "Hoàn khách",
      numeric: true,
      cell: (r) => <strong>{money(r.amount)}</strong>,
    },
    {
      header: "Người duyệt",
      cell: (r) =>
        r.approved_by ? (
          <small className="muted">
            <span className="mono">{shortId(r.approved_by)}</span>
            {" · "}
            {dateTime(r.approved_at)}
          </small>
        ) : r.source === "RETURN" ? (
          <small className="muted">Nhà bán nhận hàng · {dateTime(r.approved_at)}</small>
        ) : (
          "—"
        ),
    },
    {
      header: "Người chuyển",
      cell: (r) =>
        r.paid_by ? (
          <small className="muted">
            <span className="mono">{shortId(r.paid_by)}</span>
            {" · "}
            {dateTime(r.paid_at)}
          </small>
        ) : (
          "—"
        ),
    },
    {
      header: "",
      cell: (r) =>
        STEPS[r.status] ? (
          <Button
            type="button"
            variant="primary"
            onClick={() => {
              setActionError(null);
              setPending(r);
            }}
          >
            {STEPS[r.status]?.button}
          </Button>
        ) : null,
    },
  ];

  return (
    <>
      <div className="page__header">
        <div>
          <h1>Hoàn tiền khách</h1>
          <p className="page__lead">
            Tiền phải trả khách: hàng đã thanh toán mà không được giao, và hàng
            khách trả lại. Duyệt xong thì chuyển khoản, rồi quay lại
            ghi nhận. Mỗi bước cần lý do và được ghi vào nhật ký thao tác.
          </p>
        </div>
      </div>

      <div className="toolbar">
        {FILTERS.map((f) => (
          <Button
            key={f.value}
            type="button"
            variant={status === f.value ? "primary" : undefined}
            onClick={() => setStatus(f.value)}
          >
            {f.label}
          </Button>
        ))}
      </div>

      {error && <Alert tone="danger">{error}</Alert>}

      {loading ? (
        <p>Đang tải…</p>
      ) : (
        <Table
          columns={columns}
          rows={rows}
          rowKey={(r) => r.id}
          empty="Không có yêu cầu hoàn tiền nào."
        />
      )}

      {pending && activeStep && (
        <ReasonDialog
          open
          onOpenChange={(open) => {
            if (!open) setPending(null);
          }}
          title={activeStep.title}
          warning={activeStep.warning}
          impact={
            <>
              Đơn <span className="mono">{pending.order_number}</span> · hoàn{" "}
              <strong>{money(pending.amount)}</strong>
            </>
          }
          confirmLabel={activeStep.button}
          confirmTone="danger"
          serverError={actionError}
          submitting={submitting}
          onConfirm={(reason) => void onConfirm(reason)}
        />
      )}
    </>
  );
}

function errorText(e: unknown): string {
  if (isApiError(e)) return e.message;
  return "Không kết nối được máy chủ. Thử lại sau.";
}
