"use client";

import {
  isApiError,
  listOpsConfig,
  setOpsConfig,
  type OpsConfigItem,
} from "@fc/api-client";
import { Alert, Badge, Button, ReasonDialog, Table, type Column } from "@fc/ui";
import * as React from "react";

import { Shell } from "@/components/shell";
import { dateTime } from "@/lib/format";
import { useSession } from "@/lib/session";

/**
 * Cấu hình vận hành.
 *
 * # Trang này KHÔNG thêm được tham số mới, và đó là chủ đích
 *
 * Danh sách khóa là tập ĐÓNG khai trong mã nguồn backend. Thêm một tham số
 * là việc của người viết mã, có review — vì mỗi tham số mới là một câu hỏi
 * "sửa được lúc chạy có an toàn không", và câu hỏi đó không trả lời được
 * bằng một cái form.
 *
 * # Vì sao mỗi lần đổi đều hỏi LÝ DO
 *
 * Những con số ở đây quyết định cách hệ thống chấm điểm nhà bán. Hạ hạn
 * giao hàng làm hàng loạt gian hàng đột ngột bị chấm là giao trễ, và điểm
 * đó ảnh hưởng tới việc họ thắng buy box.
 *
 * Nói cách khác: đổi một con số ở đây làm thay đổi thu nhập của người
 * ngoài công ty. Một lần đổi không có người chịu trách nhiệm và không có
 * lý do thì không giải thích được khi họ khiếu nại.
 */
export default function ConfigPage() {
  return (
    <Shell>
      <ConfigTable />
    </Shell>
  );
}

/** Đổi giá trị lưu trữ thành chuỗi người đọc được. */
function displayValue(item: OpsConfigItem): string {
  const v = item.value ?? 0;
  switch (item.type) {
    case "duration":
      return `${v} giờ`;
    case "ratio":
      // Tỷ lệ hiện bằng phần trăm: "0.03" khó đọc hơn "3%", và người đọc
      // sai một chữ số thập phân ở đây là đổi ngưỡng gấp mười lần.
      return `${(v * 100).toFixed(1)}%`;
    default:
      return String(v);
  }
}

/** Đơn vị người dùng NHẬP — phải khớp với cách hiển thị. */
function unit(item: OpsConfigItem): string {
  switch (item.type) {
    case "duration":
      return "giờ";
    case "ratio":
      return "phần trăm (%)";
    default:
      return "";
  }
}

/** Đổi số người nhập thành giá trị gửi lên API. */
function toApiValue(item: OpsConfigItem, enteredValue: number): number {
  return item.type === "ratio" ? enteredValue / 100 : enteredValue;
}

function toInputValue(item: OpsConfigItem): number {
  const v = item.value ?? 0;
  return item.type === "ratio" ? v * 100 : v;
}

function ConfigTable() {
  const { api } = useSession();
  const [rows, setRows] = React.useState<OpsConfigItem[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);

  const [editing, setEditing] = React.useState<OpsConfigItem | null>(null);
  const [newValue, setNewValue] = React.useState("");
  const [saveError, setSaveError] = React.useState<string | null>(null);
  const [saving, setSaving] = React.useState(false);

  const load = React.useCallback(() => {
    setLoading(true);
    listOpsConfig(api)
      .then((r) => {
        setRows(r.data ?? []);
        setError(null);
      })
      .catch((e) =>
        setError(isApiError(e) ? e.message : "Không tải được cấu hình"),
      )
      .finally(() => setLoading(false));
  }, [api]);

  React.useEffect(load, [load]);

  function openEditor(item: OpsConfigItem) {
    setEditing(item);
    setNewValue(String(toInputValue(item)));
    setSaveError(null);
  }

  function save(reason: string) {
    if (!editing) return;

    const enteredValue = Number(newValue);
    if (!Number.isFinite(enteredValue)) {
      setSaveError("Giá trị phải là một con số");
      return;
    }

    setSaving(true);
    setSaveError(null);
    setOpsConfig(api, editing.key ?? "", toApiValue(editing, enteredValue), reason)
      .then(() => {
        setEditing(null);
        load();
      })
      .catch((e) =>
        // Giữ hộp thoại MỞ khi lỗi: đóng nó làm mất lý do vừa gõ, và
        // người dùng phải gõ lại từ đầu chỉ vì nhập sai một con số.
        setSaveError(isApiError(e) ? e.message : "Không lưu được"),
      )
      .finally(() => setSaving(false));
  }

  const cols: Column<OpsConfigItem>[] = [
    {
      header: "Tham số",
      cell: (r: OpsConfigItem) => (
        <div>
          <code>{r.key}</code>
          <p className="muted">{r.description}</p>
        </div>
      ),
    },
    {
      header: "Giá trị",
      cell: (r: OpsConfigItem) => (
        <div>
          <strong>{displayValue(r)}</strong>{" "}
          {r.is_default ? (
            <Badge tone="neutral">mặc định</Badge>
          ) : (
            <Badge tone="info">đã đổi</Badge>
          )}
        </div>
      ),
    },
    {
      header: "Cho phép",
      cell: (r: OpsConfigItem) =>
        r.type === "ratio"
          ? `${((r.min ?? 0) * 100).toFixed(0)}–${((r.max ?? 0) * 100).toFixed(0)}%`
          : `${r.min}–${r.max}`,
    },
    {
      header: "Lần đổi gần nhất",
      cell: (r: OpsConfigItem) =>
        r.updated_at ? (
          <div>
            <div>{dateTime(r.updated_at)}</div>
            <p className="muted">{r.reason}</p>
          </div>
        ) : (
          <span className="muted">chưa đổi lần nào</span>
        ),
    },
    {
      header: "",
      cell: (r: OpsConfigItem) => (
        <Button onClick={() => openEditor(r)} variant="secondary">
          Đổi
        </Button>
      ),
    },
  ];

  return (
    <section>
      <h1>Cấu hình vận hành</h1>
      <p className="muted">
        Những con số này quyết định cách hệ thống chấm điểm nhà bán. Mọi lần
        đổi đều được ghi vào nhật ký thao tác kèm lý do, giá trị cũ và giá
        trị mới.
      </p>

      {error && <Alert tone="danger">{error}</Alert>}

      {loading ? (
        <p className="muted">Đang tải…</p>
      ) : (
        <Table
          columns={cols}
          rows={rows}
          empty="Không có tham số nào"
          rowKey={(r) => r.key ?? ""}
        />
      )}

      <ReasonDialog
        open={editing !== null}
        onOpenChange={(o) => !o && setEditing(null)}
        title={`Đổi ${editing?.key ?? ""}`}
        // Hệ quả hiện TRƯỚC khi bấm. Người đổi con số hiếm khi là người
        // viết đoạn mã đọc nó, và "48" không tự nói rằng hạ nó xuống sẽ
        // làm hàng loạt gian hàng đột ngột bị chấm là giao trễ.
        impact={editing?.impact}
        warning={
          <>
            Áp dụng NGAY cho mọi lượt tính sau đó, kể cả những đơn đã hoàn
            tất từ trước.
          </>
        }
        confirmLabel="Đổi tham số"
        confirmTone="danger"
        serverError={saveError}
        submitting={saving}
        onConfirm={save}
      >
        <label>
          Giá trị mới{editing ? ` (${unit(editing)})` : ""}
          <input
            type="number"
            step="any"
            value={newValue}
            onChange={(e) => setNewValue(e.target.value)}
          />
        </label>
        {editing && (
          <p className="muted">
            Hiện tại: {displayValue(editing)} · mặc định:{" "}
            {editing.type === "ratio"
              ? `${((editing.default ?? 0) * 100).toFixed(1)}%`
              : editing.default}
          </p>
        )}
      </ReasonDialog>
    </section>
  );
}
