"use client";

import {
  importMyProductVariants,
  isApiError,
  MAX_IMPORT_ROWS,
  type VariantsImported,
} from "@fc/api-client";
import { Alert, Button, Field, Input } from "@fc/ui";
import * as React from "react";

import { useSession } from "@/lib/session";
import {
  describeRowField,
  parseVariantCsv,
  variantCsvTemplate,
  type ParsedVariants,
} from "@/lib/variant-csv";

/**
 * Nhập nhiều biến thể từ tệp CSV.
 *
 * Trình duyệt đọc tệp và cho XEM TRƯỚC thứ máy hiểu, rồi mới gửi. Máy chủ nhận tất
 * cả hoặc không gì, nên sửa tệp rồi tải lại không bao giờ sinh dòng trùng.
 */
export function VariantImport({
  product,
  onChange,
}: {
  product: VariantsImported;
  onChange: () => void;
}) {
  const { api } = useSession();
  const [open, setOpen] = React.useState(false);
  const [parsed, setParsed] = React.useState<ParsedVariants | null>(null);
  const [serverErrors, setServerErrors] = React.useState<string[]>([]);
  const [busy, setBusy] = React.useState(false);
  const inputId = `import-${product.id}`;

  if (!open) {
    return (
      <Button variant="secondary" onClick={() => setOpen(true)}>
        Nhập từ tệp CSV
      </Button>
    );
  }

  async function read(file: File | undefined) {
    setServerErrors([]);
    setParsed(file ? parseVariantCsv(await file.text()) : null);
  }

  async function submit() {
    if (!parsed) return;
    setBusy(true);
    setServerErrors([]);
    try {
      await importMyProductVariants(api, product.id, parsed.rows);
      setOpen(false);
      setParsed(null);
      onChange();
    } catch (e) {
      if (!isApiError(e)) setServerErrors(["Không gửi được tệp, hãy thử lại."]);
      else {
        setServerErrors(
          e.fieldErrors.length > 0
            ? e.fieldErrors.map((f) => `${describeRowField(f.field, parsed.lines)}: ${f.message}`)
            : [e.message],
        );
      }
    } finally {
      setBusy(false);
    }
  }

  function downloadTemplate() {
    const url = URL.createObjectURL(
      new Blob([variantCsvTemplate(product.slug ?? "")], { type: "text/csv;charset=utf-8" }),
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = `bien-the-${product.slug ?? "mau"}.csv`;
    link.click();
    URL.revokeObjectURL(url);
  }

  const tooMany = (parsed?.rows.length ?? 0) > MAX_IMPORT_ROWS;
  const errors = [
    ...(parsed?.errors ?? []),
    ...(tooMany ? [`Mỗi lần nhập tối đa ${MAX_IMPORT_ROWS} dòng.`] : []),
    ...serverErrors,
  ];
  const ready = parsed !== null && parsed.errors.length === 0 && !tooMany;

  return (
    <div>
      {product.status !== "DRAFT" && (
        <Alert tone="warning">
          Thêm biến thể sẽ đưa sản phẩm về hàng chờ duyệt và <strong>tạm ẩn khỏi cửa hàng</strong>{" "}
          cho tới khi được duyệt lại.
        </Alert>
      )}
      <Field
        label="Tệp CSV"
        htmlFor={inputId}
        hint={`Mỗi dòng một tổ hợp màu + size, tối đa ${MAX_IMPORT_ROWS} dòng.`}
      >
        <Input
          id={inputId}
          type="file"
          accept=".csv,text/csv"
          onChange={(e) => void read(e.target.files?.[0])}
        />
      </Field>

      {errors.length > 0 && (
        <Alert tone="danger" title="Chưa có dòng nào được nhập">
          <ul>
            {errors.map((message, i) => (
              <li key={i}>{message}</li>
            ))}
          </ul>
        </Alert>
      )}

      {ready && (
        <ul className="lines" aria-label="Xem trước">
          {parsed.rows.map((r, i) => (
            <li key={i} className="line">
              <div>{[r.color, r.size].filter(Boolean).join(" / ") || "—"}</div>
              <div className="muted">{r.sku_code || "(thiếu mã SKU)"}</div>
            </li>
          ))}
        </ul>
      )}

      <p className="actions">
        <Button disabled={!ready || busy} onClick={() => void submit()}>
          {ready ? `Nhập ${parsed.rows.length} biến thể` : "Nhập"}
        </Button>
        <Button variant="secondary" onClick={downloadTemplate}>
          Tải tệp mẫu
        </Button>
        <Button
          variant="secondary"
          disabled={busy}
          onClick={() => {
            setOpen(false);
            setParsed(null);
            setServerErrors([]);
          }}
        >
          Hủy
        </Button>
      </p>
    </div>
  );
}
