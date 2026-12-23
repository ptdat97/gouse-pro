/**
 * Ánh xạ trạng thái sang sắc thái hiển thị.
 *
 * # Giá trị lạ KHÔNG được làm crash
 *
 * Đặc tả OpenAPI ghi rõ: server có thể thêm giá trị enum mới trong cùng
 * phiên bản API, và client PHẢI rơi vào nhánh mặc định. Vì thế mọi hàm ở
 * đây nhận `string`, không nhận union — union sẽ khiến TypeScript cho qua
 * nhưng runtime nhận giá trị không có trong bản đồ.
 */

type Tone = "neutral" | "success" | "warning" | "danger" | "info";

const SELLER_TONES: Record<string, Tone> = {
  APPLIED: "neutral",
  PENDING_REVIEW: "warning",
  APPROVED: "info",
  ACTIVE: "success",
  REJECTED: "danger",
  SUSPENDED: "danger",
  ON_VACATION: "neutral",
  TERMINATED: "danger",
};

const ORDER_TONES: Record<string, Tone> = {
  PENDING_PAYMENT: "warning",
  PAID: "info",
  PROCESSING: "info",
  SHIPPED: "info",
  DELIVERED: "success",
  COMPLETED: "success",
  CANCELLED: "danger",
  REFUNDED: "neutral",
};

const SETTLEMENT_TONES: Record<string, Tone> = {
  // DRAFT là trạng thái CẦN NGƯỜI LÀM GÌ, nên nó warning chứ không neutral:
  // một đợt nằm DRAFT nghĩa là nhà bán chưa được chi, và tới 01/10/2026 MỌI
  // đợt đều nằm đó vì vòng đời chưa khép (P3-89).
  DRAFT: "warning",
  CONFIRMED: "info",
  PAID: "success",
};

const REFUND_REQUEST_TONES: Record<string, Tone> = {
  // PENDING cần người duyệt: khách đang chờ tiền của mình.
  PENDING: "warning",
  // Đã ký, đang chờ chuyển tiền — cùng sắc thái với CONFIRMED của đối soát.
  APPROVED: "info",
  PAID: "success",
};

// Nhận `undefined` vì kiểu sinh từ OpenAPI cho biết `status` không phải
// trường bắt buộc. Ép kiểu để làm TypeScript im lặng chỉ giấu vấn đề tới
// lúc chạy.
export function sellerTone(status: string | undefined): Tone {
  return status ? SELLER_TONES[status] ?? "neutral" : "neutral";
}

export function orderTone(status: string | undefined): Tone {
  return status ? ORDER_TONES[status] ?? "neutral" : "neutral";
}

export function settlementTone(status: string | undefined): Tone {
  return status ? SETTLEMENT_TONES[status] ?? "neutral" : "neutral";
}

export function refundRequestTone(status: string | undefined): Tone {
  return status ? REFUND_REQUEST_TONES[status] ?? "neutral" : "neutral";
}
