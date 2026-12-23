"use client";

import {
  activateSeller,
  approveSeller,
  getSeller,
  isApiError,
  listSellers,
  revealSellerBankAccount,
  submitSellerForReview,
  suspendSeller,
  verifySellerBankAccount,
  type SellerBankAccount,
  type SellerDetail,
  type SellerStatus,
} from "@fc/api-client";
import {
  Alert,
  Badge,
  Button,
  Field,
  Input,
  ReasonDialog,
  Select,
  Table,
  type Column,
} from "@fc/ui";
import * as React from "react";

import { Shell } from "@/components/shell";
import { basisPoints, dateTime } from "@/lib/format";
import { sellerTone } from "@/lib/status";
import { useSession } from "@/lib/session";

/**
 * Trang quản trị nhà bán.
 *
 * Nguyên tắc từ admin.md mục 8: **ưu tiên "cần xử lý ngay"**. Nhân viên vào
 * đây để làm việc, nên bộ lọc mặc định là hồ sơ CHỜ DUYỆT, không phải toàn
 * bộ danh sách.
 */

type Row = SellerDetail;

export default function SellersPage() {
  return (
    <Shell>
      <SellersView />
    </Shell>
  );
}

function SellersView() {
  const { api, hasRole } = useSession();

  // Mặc định là hàng đợi việc phải làm, không phải "tất cả". Việc của tài
  // chính bắt đầu sau khi hồ sơ được duyệt.
  const [status, setStatus] = React.useState<SellerStatus | "">(
    hasRole("OPS_MERCHANDISING") ? "PENDING_REVIEW" : "APPROVED",
  );
  const [rows, setRows] = React.useState<Row[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [error, setError] = React.useState<string | null>(null);
  const [selected, setSelected] = React.useState<Row | null>(null);

  const load = React.useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await listSellers(api, {
        status: status === "" ? undefined : status,
        limit: 50,
      });
      setRows((res.data ?? []) as Row[]);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setLoading(false);
    }
  }, [api, status]);

  React.useEffect(() => {
    void load();
  }, [load]);

  const columns: Column<Row>[] = [
    {
      header: "Nhà bán",
      cell: (r) => (
        <>
          <div style={{ fontWeight: "var(--weight-medium)" }}>{r.name}</div>
          <div className="mono" style={{ color: "var(--color-text-muted)" }}>
            {r.slug}
          </div>
        </>
      ),
    },
    { header: "Loại", cell: (r) => r.seller_type },
    {
      header: "Trạng thái",
      cell: (r) => <Badge tone={sellerTone(r.status)}>{r.status}</Badge>,
    },
    {
      header: "Hoa hồng",
      numeric: true,
      cell: (r) => basisPoints(r.commission_rate_bp),
    },
    { header: "Ngày tạo", cell: (r) => dateTime(r.created_at) },
  ];

  return (
    <>
      <div className="page__header">
        <div>
          <h1>Nhà bán</h1>
          <p className="page__lead">
            Duyệt hồ sơ và quản lý trạng thái gian hàng.
          </p>
        </div>
      </div>

      <div className="toolbar">
        <Field label="Trạng thái" htmlFor="status">
          <Select
            value={status}
            onChange={(e) => setStatus(e.target.value as SellerStatus | "")}
          >
            <option value="PENDING_REVIEW">Chờ duyệt</option>
            <option value="APPLIED">Mới nộp</option>
            <option value="APPROVED">Đã duyệt</option>
            <option value="ACTIVE">Đang bán</option>
            <option value="SUSPENDED">Bị đình chỉ</option>
            <option value="">Tất cả</option>
          </Select>
        </Field>
        <Button onClick={() => void load()}>Tải lại</Button>
      </div>

      {error && <Alert tone="danger">{error}</Alert>}

      {loading ? (
        <p>Đang tải…</p>
      ) : (
        <Table
          columns={columns}
          rows={rows}
          rowKey={(r) => r.id}
          onRowClick={(r) => setSelected(r)}
          empty={
            status === ("PENDING_REVIEW" as SellerStatus)
              ? "Không có hồ sơ nào chờ duyệt."
              : "Không có nhà bán nào khớp bộ lọc."
          }
        />
      )}

      {selected && (
        <SellerPanel
          sellerId={selected.id}
          onClose={() => setSelected(null)}
          onChanged={() => {
            setSelected(null);
            void load();
          }}
        />
      )}
    </>
  );
}

/** Hộp thoại đang mở. Ba thao tác cùng cần lý do nên dùng chung một hộp. */
type OpenDialog = "suspend" | "reveal" | "verify" | null;

/** Bảng chi tiết và các bước đưa một hồ sơ tới lúc bán được hàng. */
function SellerPanel({
  sellerId,
  onClose,
  onChanged,
}: {
  sellerId: string;
  onClose: () => void;
  onChanged: () => void;
}) {
  const { api, hasRole } = useSession();
  const [seller, setSeller] = React.useState<SellerDetail | null>(null);
  const [error, setError] = React.useState<string | null>(null);
  const [done, setDone] = React.useState<{
    title: string;
    items: string[];
  } | null>(null);
  const [account, setAccount] = React.useState<SellerBankAccount | null>(null);

  const [dialog, setDialog] = React.useState<OpenDialog>(null);
  const [submitting, setSubmitting] = React.useState(false);
  const [dialogError, setDialogError] = React.useState<string | null>(null);

  const [rate, setRate] = React.useState("1000");

  const load = React.useCallback(async () => {
    try {
      setSeller(await getSeller(api, sellerId));
    } catch (e) {
      setError(errorText(e));
    }
  }, [api, sellerId]);

  React.useEffect(() => {
    void load();
  }, [load]);

  if (!seller) {
    return error ? (
      <Alert tone="danger">{error}</Alert>
    ) : (
      <p>Đang tải hồ sơ…</p>
    );
  }

  // Ẩn nút theo vai trò chỉ để khỏi bấm rồi nhận 403; máy chủ mới là nơi chặn.
  const isMerchandising = hasRole("OPS_MERCHANDISING");
  const isFinance = hasRole("OPS_FINANCE");

  const canSubmit = isMerchandising && seller.status === "APPLIED";
  const canApprove = isMerchandising && seller.status === "PENDING_REVIEW";
  const canSuspend = isMerchandising && seller.status === "ACTIVE";
  const awaitingBank =
    seller.status === "APPROVED" && !seller.bank_account_verified;
  const awaitingActivation =
    seller.status === "APPROVED" && seller.bank_account_verified;

  /** Thao tác một nút: chạy, báo việc đã xong, đọc lại hồ sơ. */
  async function run(action: () => Promise<{ title: string; items: string[] }>) {
    setSubmitting(true);
    setError(null);
    setDone(null);
    try {
      setDone(await action());
      await load();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setSubmitting(false);
    }
  }

  const onSubmitReview = () =>
    run(async () => {
      await submitSellerForReview(api, sellerId);
      return { title: "Đã chuyển sang chờ duyệt", items: [] };
    });

  const onApprove = () =>
    run(async () => {
      const res = await approveSeller(api, sellerId, {
        commission_rate_bp: Number(rate),
      });
      return { title: "Đã duyệt", items: res.side_effects ?? [] };
    });

  const onActivate = () =>
    run(async () => {
      await activateSeller(api, sellerId);
      return {
        title: "Gian hàng đã mở",
        items: [
          "Người nộp hồ sơ đã được cấp quyền chủ gian hàng",
          "Họ cần đăng nhập lại để vào trung tâm người bán",
        ],
      };
    });

  function openDialog(next: OpenDialog) {
    setDialogError(null);
    setDialog(next);
  }

  async function onDialogConfirm(reason: string) {
    setSubmitting(true);
    setDialogError(null);
    try {
      if (dialog === "suspend") {
        await suspendSeller(api, sellerId, {
          reason,
          reason_code: "PERFORMANCE_VIOLATION",
        });
        setDialog(null);
        onChanged();
      } else if (dialog === "reveal") {
        setAccount(await revealSellerBankAccount(api, sellerId, reason));
        setDialog(null);
      } else if (dialog === "verify") {
        await verifySellerBankAccount(api, sellerId, reason);
        setDialog(null);
        setAccount(null);
        setDone({
          title: "Đã xác minh tài khoản ngân hàng",
          items: ["Bước tiếp theo: kích hoạt gian hàng"],
        });
        await load();
      }
    } catch (e) {
      // Giữ hộp thoại mở và giữ nguyên lý do đã nhập — đóng nó đi nghĩa là
      // người dùng phải gõ lại toàn bộ.
      setDialogError(errorText(e));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="detail" style={{ marginTop: "var(--space-6)" }}>
      <div className="page__header">
        <h2>{seller.name}</h2>
        <Button onClick={onClose}>Đóng</Button>
      </div>

      {error && <Alert tone="danger">{error}</Alert>}

      {done && (
        <Alert tone="success" title={done.title}>
          {done.items.length > 0 && (
            <ul style={{ margin: "var(--space-2) 0 0", paddingLeft: "1.2em" }}>
              {done.items.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
          )}
        </Alert>
      )}

      <div
        className="detail__grid"
        style={{ marginBottom: "var(--space-4)" }}
      >
        <Item label="Trạng thái">
          <Badge tone={sellerTone(seller.status)}>{seller.status}</Badge>
        </Item>
        <Item label="Loại">{seller.seller_type}</Item>
        <Item label="Tên pháp lý">{seller.legal_name || "—"}</Item>
        <Item label="Mã số thuế">{seller.tax_code || "—"}</Item>
        <Item label="Email">{seller.email || "—"}</Item>
        <Item label="Điện thoại">{seller.phone || "—"}</Item>
        <Item label="Hoa hồng">{basisPoints(seller.commission_rate_bp)}</Item>
        <Item label="Nhận tiền tại">
          {seller.bank_code
            ? `${seller.bank_code} ••••${seller.bank_account_last4 ?? ""}`
            : "—"}
        </Item>
        <Item label="Chủ tài khoản">{seller.bank_account_holder || "—"}</Item>
        <Item label="Tài khoản ngân hàng">
          {seller.bank_account_verified ? (
            <Badge tone="success">Đã xác minh</Badge>
          ) : (
            <Badge tone="warning">CHƯA xác minh</Badge>
          )}
        </Item>
        {seller.approved_by && (
          <Item label="Người duyệt">
            <span className="mono">{seller.approved_by}</span>
          </Item>
        )}
        {seller.suspension_reason && (
          <Item label="Lý do đình chỉ">{seller.suspension_reason}</Item>
        )}
      </div>

      {/*
        Xác minh tài khoản ngân hàng là bước bắt buộc trước khi seller bán
        được hàng — nêu rõ ở đây thay vì để người duyệt tự phát hiện sau.
      */}
      {canApprove && !seller.bank_account_verified && (
        <Alert tone="warning" title="Duyệt xong vẫn chưa bán được hàng">
          Sau khi duyệt còn hai bước: tài chính xác minh tài khoản ngân hàng,
          rồi kích hoạt gian hàng.
        </Alert>
      )}
      {awaitingBank && (
        <Alert tone="warning" title="Chờ xác minh tài khoản ngân hàng">
          {isFinance
            ? "Chuyển khoản thử và đối chiếu tên chủ tài khoản với tên pháp lý. Sai tài khoản nghĩa là chuyển tiền nhầm người, rất khó thu hồi."
            : "Bộ phận tài chính cần xác minh trước khi kích hoạt được gian hàng."}
        </Alert>
      )}
      {awaitingActivation && !isMerchandising && (
        <Alert tone="info" title="Chờ kích hoạt">
          Tài khoản đã xác minh. Bộ phận hàng hóa sẽ kích hoạt gian hàng.
        </Alert>
      )}
      {account && (
        <Alert tone="info" title="Số tài khoản nhận tiền">
          {account.bank_code}{" "}
          <span className="mono">{account.account_number}</span>
          {" — "}
          {account.account_holder}
        </Alert>
      )}

      <div className="actions" style={{ marginTop: "var(--space-6)" }}>
        {canSubmit && (
          <Button
            variant="primary"
            loading={submitting}
            onClick={() => void onSubmitReview()}
          >
            Chuyển sang chờ duyệt
          </Button>
        )}

        {canApprove && (
          <>
            <Field label="Tỷ lệ hoa hồng (phần vạn)" htmlFor="rate">
              <Input
                type="number"
                min={0}
                max={10000}
                value={rate}
                onChange={(e) => setRate(e.target.value)}
              />
            </Field>
            <Button
              variant="primary"
              loading={submitting}
              onClick={() => void onApprove()}
            >
              Duyệt hồ sơ
            </Button>
          </>
        )}

        {awaitingBank && isFinance && (
          <>
            <Button onClick={() => openDialog("reveal")}>
              Xem số tài khoản
            </Button>
            <Button variant="primary" onClick={() => openDialog("verify")}>
              Xác nhận đã xác minh
            </Button>
          </>
        )}

        {awaitingActivation && isMerchandising && (
          <Button
            variant="primary"
            loading={submitting}
            onClick={() => void onActivate()}
          >
            Kích hoạt gian hàng
          </Button>
        )}

        {canSuspend && (
          <Button variant="danger" onClick={() => openDialog("suspend")}>
            Đình chỉ
          </Button>
        )}
      </div>

      <ReasonDialog
        open={dialog === "suspend"}
        onOpenChange={(open) => openDialog(open ? "suspend" : null)}
        title={`Đình chỉ ${seller.name}`}
        warning="Toàn bộ offer của nhà bán này sẽ bị ẩn khỏi sàn."
        impact={
          <span>
            Đơn đang xử lý <strong>KHÔNG bị hủy</strong> — seller phải hoàn
            tất, hoặc chuyển admin xử lý kèm hoàn tiền khách.
          </span>
        }
        confirmLabel="Xác nhận đình chỉ"
        submitting={submitting}
        serverError={dialogError}
        onConfirm={(reason) => void onDialogConfirm(reason)}
      />
      <ReasonDialog
        open={dialog === "reveal"}
        onOpenChange={(open) => openDialog(open ? "reveal" : null)}
        title="Xem số tài khoản đầy đủ"
        impact="Lần xem này được ghi vào nhật ký thao tác kèm lý do."
        confirmLabel="Xem số tài khoản"
        confirmTone="primary"
        submitting={submitting}
        serverError={dialogError}
        onConfirm={(reason) => void onDialogConfirm(reason)}
      />
      <ReasonDialog
        open={dialog === "verify"}
        onOpenChange={(open) => openDialog(open ? "verify" : null)}
        title={`Xác nhận tài khoản của ${seller.name}`}
        warning="Tiền chi trả sẽ đi theo tài khoản này."
        impact="Nêu đã xác minh bằng cách nào, ví dụ: chuyển thử 1.000đ ngày 23/12, tên người nhận khớp."
        confirmLabel="Xác nhận đã xác minh"
        confirmTone="primary"
        submitting={submitting}
        serverError={dialogError}
        onConfirm={(reason) => void onDialogConfirm(reason)}
      />
    </div>
  );
}

function Item({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div>
      <span className="detail__label">{label}</span>
      <div className="detail__value">{children}</div>
    </div>
  );
}

/** Chuyển lỗi thành câu người đọc được, không lộ chi tiết nội bộ. */
function errorText(e: unknown): string {
  if (isApiError(e)) {
    if (e.isForbidden) return "Bạn không có quyền thực hiện thao tác này.";
    return e.message;
  }
  return "Không kết nối được máy chủ.";
}
