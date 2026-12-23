import type { OrderView, ReturnReasonCode, ReturnRequest } from "@fc/api-client";

type OrderLine = NonNullable<OrderView["lines"]>[number];

/** Một dòng còn trả được, kèm số lượng TỐI ĐA khách còn xin được. */
export type ReturnableLine = { line: OrderLine; remaining: number };

/**
 * Lý do trả hàng, bằng lời của KHÁCH.
 *
 * `Record<ReturnReasonCode, …>` là hàng rào: thêm một mã vào đặc tả mà quên
 * nhãn ở đây là lỗi biên dịch, không phải một lựa chọn biến mất im lặng.
 */
export const RETURN_REASONS: Record<ReturnReasonCode, string> = {
  SIZE_TOO_SMALL: "Mặc chật",
  SIZE_TOO_LARGE: "Mặc rộng",
  NOT_AS_DESCRIBED: "Khác mô tả",
  COLOR_DIFFERENT: "Màu khác ảnh",
  QUALITY_ISSUE: "Chất lượng không như mong đợi",
  DEFECTIVE: "Hàng bị lỗi",
  WRONG_ITEM_SENT: "Giao sai món",
  DAMAGED_IN_TRANSIT: "Hỏng khi vận chuyển",
  LATE_DELIVERY: "Giao quá chậm",
  CHANGED_MIND: "Đổi ý",
};

/** Yêu cầu bị từ chối hoặc đã hủy không giữ chỗ: khách xin lại được. */
const RELEASED = new Set(["REJECTED", "CANCELLED"]);

/**
 * Các dòng của MỘT GÓI mà khách còn trả được.
 *
 * # Theo gói, không theo đơn
 *
 * Một gói thuộc đúng một nhà bán, và một yêu cầu trả hàng cũng vậy. Mời khách
 * chọn trên cả đơn là mời họ trộn hai nhà bán rồi bị máy chủ từ chối.
 *
 * # Trừ phần đã xin
 *
 * Mua ba, đã xin trả một thì còn hai. Cùng phép trừ với máy chủ
 * (`AlreadyRequestedLines`); máy chủ vẫn là nơi quyết định.
 */
export function returnableLines(
  order: Pick<OrderView, "can_return" | "lines">,
  packageLineIds: string[],
  returns: Pick<ReturnRequest, "status" | "items">[],
): ReturnableLine[] {
  if (!order.can_return) return [];

  const requested = new Map<string, number>();
  for (const r of returns) {
    if (RELEASED.has(r.status)) continue;
    for (const item of r.items) {
      requested.set(
        item.order_line_id,
        (requested.get(item.order_line_id) ?? 0) + item.quantity,
      );
    }
  }

  const out: ReturnableLine[] = [];
  for (const line of order.lines ?? []) {
    if (line.status !== "ACTIVE" || !packageLineIds.includes(line.order_line_id)) continue;
    const remaining = line.quantity - (requested.get(line.order_line_id) ?? 0);
    if (remaining > 0) out.push({ line, remaining });
  }
  return out;
}

/**
 * Nhãn trạng thái yêu cầu, nói KHÁCH phải làm gì tiếp.
 *
 * `REFUNDED` chỉ nói khoản hoàn đã GHI SỔ; tiền đi sau. Nói "đã hoàn tiền"
 * lúc ấy là bảo khách kiểm tài khoản và không thấy gì.
 *
 * Mã lạ trả về chính nó, không trả ô trống.
 */
export function returnStatusLabel(
  status: string | undefined,
  refundPaidAt?: string,
): string {
  switch (status) {
    case "REQUESTED":
      return "Chờ nhà bán duyệt";
    case "APPROVED":
      return "Đã duyệt — hãy gửi hàng về nhà bán";
    case "REJECTED":
      return "Nhà bán từ chối";
    case "RECEIVED":
      return "Nhà bán đã nhận hàng";
    case "REFUNDED":
      return refundPaidAt ? "Đã hoàn tiền" : "Đã nhận hàng — đang chuyển tiền hoàn";
    case "CANCELLED":
      return "Đã hủy yêu cầu";
    default:
      return status ?? "—";
  }
}
