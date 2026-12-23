import type { operations } from "@fc/types/openapi";
import type { ApiClient } from "./client";

/**
 * Các lời gọi API quản trị.
 *
 * # Kiểu lấy TỪ đặc tả OpenAPI, không viết tay
 *
 * `operations[...]` là kiểu sinh từ `api/openapi.yaml`. Backend đổi hợp
 * đồng mà quên sinh lại kiểu → `npm run types:check` trong CI đỏ. Backend
 * đổi hợp đồng VÀ sinh lại kiểu → chỗ nào dùng sai sẽ gãy lúc biên dịch,
 * không phải lúc chạy.
 *
 * Đó là toàn bộ lý do tồn tại của tầng này. Viết tay `interface Seller`
 * thì frontend tin vào một hợp đồng mà backend không cam kết.
 */

/** Rút kiểu response 200 của một operation. */
type Ok<T extends { responses: { 200: { content: { "application/json": unknown } } } }> =
  T["responses"][200]["content"]["application/json"];

// ---------------------------------------------------------------- Xác thực

export type LoginResult = Ok<operations["login"]>;
export type AdminMe = Ok<operations["getAdminMe"]>;

/**
 * Vai trò hệ thống — LẤY TỪ hợp đồng, không viết lại.
 *
 * Viết lại một danh sách chín chuỗi ở đây sẽ tạo bản sao thứ hai của thứ
 * `identity/domain/user.go` đã định nghĩa, và hai bản sao sẽ lệch. Suy ra
 * từ kiểu sinh bởi `openapi-typescript` thì đặc tả đổi là kiểu đổi theo,
 * và `types:check` canh cho đặc tả khớp mã.
 *
 * Danh sách này TỪNG lệch: đặc tả thiếu `CUSTOMER`, `SELLER_OWNER`,
 * `SELLER_STAFF`, `CREATOR` — bốn vai trò phổ biến nhất — nên mọi phép
 * kiểm vai trò ở giao diện phải viết `includes(r as never)`. Sửa 17/09/2026.
 */
export type AdminRole = AdminMe["roles"][number];

export async function login(
  api: ApiClient,
  email: string,
  password: string,
): Promise<LoginResult> {
  const res = await api.post<LoginResult>("/api/v1/auth/login", {
    email,
    password,
  });
  api.setAccessToken(res.access_token);
  return res;
}

export async function logout(api: ApiClient): Promise<void> {
  await api.post<void>("/api/v1/auth/logout");
  api.setAccessToken(null);
}

export function getMe(api: ApiClient): Promise<AdminMe> {
  return api.get<AdminMe>("/api/v1/admin/me");
}

// ---------------------------------------------------------------- Nhà bán

export type SellerList = Ok<operations["listSellers"]>;
export type SellerDetail = Ok<operations["getSellerDetail"]>;
export type ApproveResult = Ok<operations["approveSeller"]>;
export type SuspendResult = Ok<operations["suspendSeller"]>;
export type SellerBankAccount = Ok<operations["revealSellerBankAccount"]>;

export type SellerStatus = NonNullable<
  operations["listSellers"]["parameters"]["query"]
>["status"];

export function listSellers(
  api: ApiClient,
  filter: { status?: SellerStatus; limit?: number } = {},
): Promise<SellerList> {
  return api.get<SellerList>("/api/v1/admin/sellers", {
    status: filter.status,
    limit: filter.limit,
  });
}

export function getSeller(api: ApiClient, id: string): Promise<SellerDetail> {
  return api.get<SellerDetail>(`/api/v1/admin/sellers/${id}`);
}

export function approveSeller(
  api: ApiClient,
  id: string,
  body: { commission_rate_bp: number; notes?: string },
  idempotencyKey?: string,
): Promise<ApproveResult> {
  return api.post<ApproveResult>(
    `/api/v1/admin/sellers/${id}/approve`,
    body,
    { idempotencyKey },
  );
}

export function suspendSeller(
  api: ApiClient,
  id: string,
  body: { reason: string; reason_code: string },
  idempotencyKey?: string,
): Promise<SuspendResult> {
  return api.post<SuspendResult>(
    `/api/v1/admin/sellers/${id}/suspend`,
    body,
    { idempotencyKey },
  );
}

/** Đưa hồ sơ mới nộp vào hàng đợi duyệt. Chưa qua bước này thì không duyệt được. */
export function submitSellerForReview(api: ApiClient, id: string) {
  return api.post<Ok<operations["submitSellerForReview"]>>(
    `/api/v1/admin/sellers/${id}/submit-review`,
  );
}

/** Số tài khoản đầy đủ. MỖI LẦN GỌI ghi một dòng nhật ký. */
export function revealSellerBankAccount(
  api: ApiClient,
  id: string,
  reason: string,
): Promise<SellerBankAccount> {
  return api.post<SellerBankAccount>(
    `/api/v1/admin/sellers/${id}/reveal-bank-account`,
    { reason },
  );
}

export function verifySellerBankAccount(
  api: ApiClient,
  id: string,
  reason: string,
) {
  return api.post<Ok<operations["verifySellerBankAccount"]>>(
    `/api/v1/admin/sellers/${id}/verify-bank-account`,
    { reason },
  );
}

/** Mở gian hàng và trao quyền chủ cho người đã nộp hồ sơ. */
export function activateSeller(api: ApiClient, id: string) {
  return api.post<Ok<operations["activateSeller"]>>(
    `/api/v1/admin/sellers/${id}/activate`,
  );
}

// ---------------------------------------------------------------- Đơn hàng

export type OrderList = Ok<operations["listAdminOrders"]>;
export type OrderDetail = Ok<operations["getAdminOrderDetail"]>;
export type CancelOrderResult = Ok<operations["cancelAdminOrder"]>;

export function listOrders(
  api: ApiClient,
  filter: { order_number?: string; status?: string; limit?: number } = {},
): Promise<OrderList> {
  return api.get<OrderList>("/api/v1/admin/orders", filter);
}

/**
 * Đọc chi tiết đơn.
 *
 * `reason` là BẮT BUỘC — response chứa tên người nhận, số điện thoại và
 * địa chỉ, và mỗi lần gọi ghi một bản ghi vào nhật ký thao tác.
 */
export function getOrder(
  api: ApiClient,
  id: string,
  reason: string,
): Promise<OrderDetail> {
  return api.get<OrderDetail>(`/api/v1/admin/orders/${id}`, { reason });
}

export function cancelOrder(
  api: ApiClient,
  id: string,
  reason: string,
  idempotencyKey?: string,
): Promise<CancelOrderResult> {
  return api.post<CancelOrderResult>(
    `/api/v1/admin/orders/${id}/cancel`,
    { reason },
    { idempotencyKey },
  );
}

// ------------------------------------------------------------ Nhật ký

export type AuditLog = Ok<operations["listAuditLog"]>;

export type AuditResourceType = NonNullable<
  operations["listAuditLog"]["parameters"]["query"]
>["resource_type"];

export function listAuditLog(
  api: ApiClient,
  filter: {
    resource_type?: AuditResourceType;
    resource_id?: string;
    action?: string;
    actor_id?: string;
    from?: string;
    to?: string;
    limit?: number;
    cursor?: string;
  } = {},
): Promise<AuditLog> {
  return api.get<AuditLog>("/api/v1/admin/audit-log", filter);
}

// ------------------------------------------------------- Cấu hình vận hành

export type OpsConfigList = Ok<operations["listOpsConfig"]>;
export type OpsConfigItem = NonNullable<OpsConfigList["data"]>[number];
export type OpsConfigSet = Ok<operations["setOpsConfig"]>;

export function listOpsConfig(api: ApiClient): Promise<OpsConfigList> {
  return api.get<OpsConfigList>("/api/v1/admin/config");
}

/**
 * Đổi một tham số vận hành.
 *
 * `reason` BẮT BUỘC, tối thiểu 20 ký tự — backend từ chối nếu thiếu.
 *
 * Đổi tham số vận hành ảnh hưởng tới người NGOÀI công ty: hạ hạn giao hàng
 * làm hàng loạt gian hàng đột ngột bị chấm là giao trễ. Một lần đổi không
 * có lý do thì không giải thích được khi nhà bán khiếu nại.
 */
export function setOpsConfig(
  api: ApiClient,
  key: string,
  value: number,
  reason: string,
): Promise<OpsConfigSet> {
  return api.put<OpsConfigSet>(`/api/v1/admin/config/${encodeURIComponent(key)}`, {
    value,
    reason,
  });
}

// ------------------------------------------------- Duyệt sản phẩm

export type PendingProducts = Ok<operations["listPendingProducts"]>;
export type ProductReviewed = Ok<operations["approveProduct"]>;

/**
 * Sản phẩm đang chờ duyệt của MỌI gian hàng.
 *
 * Hàng chờ có HAI nguồn, và người duyệt cần phân biệt được:
 *
 *	sản phẩm MỚI      chưa ai từng thấy
 *	hàng ĐANG BÁN     vừa bị sửa nên phải duyệt lại (23/09/2026) — nó đang
 *	                  TẠM ẨN khỏi cửa hàng, nên để lâu là mất doanh số thật
 */
export function listPendingProducts(api: ApiClient): Promise<PendingProducts> {
  return api.get<PendingProducts>("/api/v1/admin/products/pending");
}

/** Duyệt: sản phẩm ra cửa hàng ngay. */
export function approveProduct(
  api: ApiClient,
  id: string,
): Promise<ProductReviewed> {
  return api.post<ProductReviewed>(
    `/api/v1/admin/products/${encodeURIComponent(id)}/approve`,
  );
}

/**
 * Từ chối — LÝ DO bắt buộc, và nhà bán đọc được nguyên văn.
 *
 * Backend từ chối `reason` rỗng. Một lần từ chối không nói lý do là một
 * gian hàng đứng im không hiểu vì sao, rồi gửi lại đúng sản phẩm đó —
 * tốn công cả hai bên.
 */
export function rejectProduct(
  api: ApiClient,
  id: string,
  reason: string,
): Promise<ProductReviewed> {
  return api.post<ProductReviewed>(
    `/api/v1/admin/products/${encodeURIComponent(id)}/reject`,
    { reason },
  );
}

export type AllProducts = Ok<operations["listAllProducts"]>;
export type StaffProduct = AllProducts["data"][number];
export type AllProductsQuery = NonNullable<operations["listAllProducts"]["parameters"]["query"]>;

/** Sản phẩm ở MỌI trạng thái của mọi gian hàng. `q` nhận cả liên kết sản phẩm. */
export function listAllProducts(api: ApiClient, query: AllProductsQuery): Promise<AllProducts> {
  return api.get<AllProducts>("/api/v1/admin/products", query);
}

/** Gỡ sản phẩm vi phạm. Nhà bán đọc được nguyên văn lý do. */
export function takeDownProduct(api: ApiClient, id: string, reason: string): Promise<StaffProduct> {
  return api.post<StaffProduct>(
    `/api/v1/admin/products/${encodeURIComponent(id)}/take-down`,
    { reason },
  );
}

/** Gỡ lệnh gỡ: sản phẩm về trạng thái trước khi bị gỡ. */
export function restoreProduct(api: ApiClient, id: string, reason: string): Promise<StaffProduct> {
  return api.post<StaffProduct>(
    `/api/v1/admin/products/${encodeURIComponent(id)}/restore`,
    { reason },
  );
}

// ------------------------------------------------- Đợt đối soát

export type AdminSettlements = Ok<operations["listSettlements"]>;
export type SettlementSigned = Ok<operations["confirmSettlement"]>;

/** Một đợt đối soát ở mặt quản trị. */
export type AdminSettlement = AdminSettlements["data"][number];

/**
 * Danh sách đợt đối soát của MỌI gian hàng.
 *
 * Khác `listMySettlements` của nhà bán ở đúng ranh giới bảo mật: đường kia
 * lọc theo `seller_id` lấy từ token. Backend dùng hai hàm kho khác nhau chứ
 * không một hàm có tham số rỗng — xem mô tả của `listSettlements` trong đặc
 * tả.
 *
 * `status` lạ trả mảng rỗng, không trả mọi đợt.
 */
export function listSettlements(
  api: ApiClient,
  params?: { status?: string; limit?: number },
): Promise<AdminSettlements> {
  return api.get<AdminSettlements>("/api/v1/admin/settlements", {
    status: params?.status,
    limit: params?.limit,
  });
}

/**
 * Bước MỘT: chốt đợt — `DRAFT` → `CONFIRMED`.
 *
 * Đây là lúc một con số **tính được** thành một **cam kết** với nhà bán: số
 * đó hiện trên màn hình của họ và họ dựa vào nó.
 *
 * `reason` tối thiểu 20 ký tự — backend từ chối lý do rác. Với đường tiền,
 * "vì sao" là thứ duy nhất phân biệt một lần chi chính đáng với một lần biển
 * thủ.
 *
 * Người ký lấy TỪ TOKEN ở backend, không gửi trong thân.
 */
export function confirmSettlement(
  api: ApiClient,
  id: string,
  reason: string,
  idempotencyKey?: string,
): Promise<SettlementSigned> {
  return api.post<SettlementSigned>(
    `/api/v1/admin/settlements/${encodeURIComponent(id)}/confirm`,
    { reason },
    { idempotencyKey },
  );
}

/**
 * Bước HAI: ghi nhận đã chuyển tiền — `CONFIRMED` → `PAID`.
 *
 * **KHÔNG chuyển tiền.** Việc chuyển xảy ra ngoài hệ thống (chuyển khoản
 * ngân hàng); lời gọi này ghi nhận rằng nó đã xảy ra.
 *
 * `409 CONFLICT` khi đợt không ở `CONFIRMED` — thường vì người khác vừa bấm.
 */
export function markSettlementPaid(
  api: ApiClient,
  id: string,
  reason: string,
  idempotencyKey?: string,
): Promise<SettlementSigned> {
  return api.post<SettlementSigned>(
    `/api/v1/admin/settlements/${encodeURIComponent(id)}/mark-paid`,
    { reason },
    { idempotencyKey },
  );
}

// ------------------------------------------------- Hoàn tiền cho khách

export type AdminRefundRequests = Ok<operations["listRefundRequests"]>;
export type RefundRequestApproved = Ok<operations["approveRefundRequest"]>;

/** Một yêu cầu hoàn tiền cho phần hàng không được giao. */
export type AdminRefundRequest = AdminRefundRequests["data"][number];

/** Danh sách yêu cầu hoàn tiền, mới nhất trước. `status` lạ trả mảng rỗng. */
export function listRefundRequests(
  api: ApiClient,
  params?: { status?: string; limit?: number },
): Promise<AdminRefundRequests> {
  return api.get<AdminRefundRequests>("/api/v1/admin/refund-requests", {
    status: params?.status,
    limit: params?.limit,
  });
}

/**
 * Duyệt hoàn tiền — `PENDING` → `APPROVED`.
 *
 * **KHÔNG chuyển tiền**: chỉ ghi khoản phải trả khách vào sổ cái. `reason`
 * tối thiểu 20 ký tự; người duyệt lấy TỪ TOKEN ở backend.
 *
 * `409 CONFLICT` khi yêu cầu đã được duyệt — thường vì người khác vừa bấm.
 */
export function approveRefundRequest(
  api: ApiClient,
  id: string,
  reason: string,
  idempotencyKey?: string,
): Promise<RefundRequestApproved> {
  return api.post<RefundRequestApproved>(
    `/api/v1/admin/refund-requests/${encodeURIComponent(id)}/approve`,
    { reason },
    { idempotencyKey },
  );
}

/**
 * Ghi nhận ĐÃ chuyển tiền hoàn cho khách — `APPROVED` → `PAID`.
 *
 * **KHÔNG chuyển tiền**: gọi sau khi đã chuyển khoản xong. `409 CONFLICT` khi
 * yêu cầu chưa duyệt hoặc đã được ghi nhận rồi.
 */
export function markRefundPaid(
  api: ApiClient,
  id: string,
  reason: string,
  idempotencyKey?: string,
): Promise<RefundRequestApproved> {
  return api.post<RefundRequestApproved>(
    `/api/v1/admin/refund-requests/${encodeURIComponent(id)}/mark-paid`,
    { reason },
    { idempotencyKey },
  );
}
