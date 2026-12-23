"use client";

import {
  isApiError,
  requestReturn,
  type ApiClient,
  type ReturnReasonCode,
  type ReturnRequest,
} from "@fc/api-client";
import { Alert, Button, Field, Select, Textarea } from "@fc/ui";
import * as React from "react";

import { RETURN_REASONS, type ReturnableLine } from "@/lib/returns";

type Choice = { quantity: number; reason: ReturnReasonCode | ""; detail: string };

/**
 * Form gửi yêu cầu trả hàng cho MỘT gói.
 *
 * Lý do nằm ở TỪNG MÓN: khách trả hai món vì hai lý do khác nhau là chuyện
 * thường, và mỗi lý do dẫn tới một hành động khắc phục khác nhau.
 */
export function ReturnForm({
  api,
  orderKey,
  guestPhone,
  lines,
  onDone,
  onCancel,
}: {
  api: ApiClient;
  orderKey: string;
  guestPhone?: string;
  lines: ReturnableLine[];
  onDone: (created: ReturnRequest) => void;
  onCancel: () => void;
}) {
  const [choices, setChoices] = React.useState<Record<string, Choice>>({});
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  // Một khóa cho một NỘI DUNG. Mất mạng rồi bấm lại thì giữ khóa cũ, để yêu
  // cầu đã ghi không bị gửi lần hai. Sửa form, hoặc máy chủ đã trả lời từ
  // chối, thì lần sau là một yêu cầu khác và cần khóa mới.
  const idempotencyKey = React.useRef<string | null>(null);

  function update(id: string, next: Choice | null) {
    idempotencyKey.current = null;
    setChoices((prev) => {
      const { [id]: _, ...rest } = prev;
      return next ? { ...rest, [id]: next } : rest;
    });
  }

  const selected = Object.entries(choices);
  const ready = selected.length > 0 && selected.every(([, c]) => c.reason !== "");

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!ready || busy) return;
    setBusy(true);
    setError(null);
    idempotencyKey.current ??= crypto.randomUUID();
    try {
      const res = await requestReturn(
        api,
        orderKey,
        selected.map(([id, c]) => ({
          order_line_id: id,
          quantity: c.quantity,
          reason_code: c.reason as ReturnReasonCode,
          reason_detail: c.detail.trim() || undefined,
        })),
        { idempotencyKey: idempotencyKey.current, guestPhone },
      );
      onDone(res.return);
    } catch (err) {
      if (isApiError(err)) idempotencyKey.current = null;
      setError(
        isApiError(err)
          ? err.message
          : "Không kết nối được máy chủ. Yêu cầu có thể đã được ghi — bấm gửi lại là an toàn.",
      );
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} aria-label="Yêu cầu trả hàng">
      <ul className="lines">
        {lines.map(({ line, remaining }) => {
          const id = line.order_line_id;
          const choice = choices[id];
          return (
            <li key={id} className="line">
              <div className="return-line">
                <label>
                  <input
                    type="checkbox"
                    checked={!!choice}
                    onChange={(e) =>
                      update(
                        id,
                        e.target.checked
                          ? { quantity: remaining, reason: "", detail: "" }
                          : null,
                      )
                    }
                  />{" "}
                  {line.product_name}
                  {line.variant_description && (
                    <span className="muted"> · {line.variant_description}</span>
                  )}
                </label>

                {choice && (
                  <div className="form-row">
                    {remaining > 1 && (
                      <Field label="Số lượng trả" htmlFor={`return-quantity-${id}`}>
                        <Select
                          value={choice.quantity}
                          onChange={(e) =>
                            update(id, { ...choice, quantity: Number(e.target.value) })
                          }
                        >
                          {Array.from({ length: remaining }, (_, i) => i + 1).map((n) => (
                            <option key={n} value={n}>
                              {n}
                            </option>
                          ))}
                        </Select>
                      </Field>
                    )}
                    <Field label="Lý do trả" htmlFor={`return-reason-${id}`}>
                      <Select
                        required
                        value={choice.reason}
                        onChange={(e) =>
                          update(id, {
                            ...choice,
                            reason: e.target.value as ReturnReasonCode | "",
                          })
                        }
                      >
                        <option value="">Chọn lý do</option>
                        {Object.entries(RETURN_REASONS).map(([code, label]) => (
                          <option key={code} value={code}>
                            {label}
                          </option>
                        ))}
                      </Select>
                    </Field>
                    <Field label="Mô tả thêm (không bắt buộc)" htmlFor={`return-detail-${id}`}>
                      <Textarea
                        rows={2}
                        value={choice.detail}
                        onChange={(e) => update(id, { ...choice, detail: e.target.value })}
                      />
                    </Field>
                  </div>
                )}
              </div>
            </li>
          );
        })}
      </ul>

      {error && <Alert tone="danger">{error}</Alert>}

      <p className="muted">
        Nhà bán duyệt yêu cầu trước, rồi bạn gửi hàng về. Tiền hoàn tính theo
        giá bạn thực trả cho món hàng.
      </p>
      <div className="actions">
        <Button type="submit" variant="primary" loading={busy} disabled={!ready}>
          Gửi yêu cầu trả hàng
        </Button>
        <Button type="button" disabled={busy} onClick={onCancel}>
          Thôi
        </Button>
      </div>
    </form>
  );
}
