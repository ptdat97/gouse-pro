/**
 * Chỉ số hiệu suất: nhãn, đơn vị, và HƯỚNG tốt.
 *
 * # Vì sao cần một bảng, không đoán theo tên
 *
 * API trả `{name: "cancellation_rate", value: 0.03, threshold: 0.03}` và
 * KHÔNG nói đơn vị. Hiện thẳng `0.03` cho một thứ nghĩa là 3% là sai ở mức
 * người đọc không nhận ra — con số trông hợp lệ.
 *
 * Suy đơn vị từ hậu tố `_rate` thì chạy được hôm nay và hỏng im lặng vào
 * ngày có chỉ số đầu tiên không phải tỷ lệ. Một bảng khai rõ thì chỉ số lạ
 * rơi vào nhánh mặc định và LỘ RA, thay vì được định dạng sai.
 *
 * # Hướng tốt cũng phải khai
 *
 * `ngưỡng 3%` một mình không nói được gì: 3% là sàn hay trần? Với tỷ lệ hủy
 * thì càng thấp càng tốt, với giao đúng hạn thì ngược lại. Hiện sai hướng
 * là nói với nhà bán rằng họ đang đạt trong khi họ đang vi phạm.
 */

type Direction = "higherIsBetter" | "lowerIsBetter";

interface MetricInfo {
  label: string;
  unit: "ratio";
  direction: Direction;
  /** Vì sao chỉ số này tồn tại — nhà bán đọc được lý do mình bị chấm. */
  meaning: string;
}

const METRICS: Record<string, MetricInfo> = {
  cancellation_rate: {
    label: "Tỷ lệ hủy đơn",
    unit: "ratio",
    direction: "lowerIsBetter",
    meaning: "Mỗi đơn hủy là một khách đã đặt rồi không nhận được hàng.",
  },
  on_time_shipping_rate: {
    label: "Giao đúng hạn",
    unit: "ratio",
    direction: "higherIsBetter",
    meaning: "Tính từ lúc đơn thực hiện được tạo, theo hạn bàn giao bên dưới.",
  },

  // Bốn chỉ số dưới đây CHƯA được chấm, nhưng vẫn cần nhãn: chúng xuất
  // hiện trong `not_measured`, và hiện mã thô `buy_box_win_rate` cho nhà
  // bán là bắt họ đoán.
  return_rate_description: {
    label: "Tỷ lệ hoàn vì mô tả sai",
    unit: "ratio",
    direction: "lowerIsBetter",
    meaning: "Hàng về vì khác mô tả — dấu hiệu trang sản phẩm nói quá.",
  },
  average_rating: {
    label: "Điểm đánh giá trung bình",
    unit: "ratio",
    direction: "higherIsBetter",
    meaning: "Điểm khách chấm sau khi nhận hàng.",
  },
  inventory_accuracy: {
    label: "Độ chính xác tồn kho",
    unit: "ratio",
    direction: "higherIsBetter",
    meaning: "Số trên hệ thống khớp số thật trong kho.",
  },
  buy_box_win_rate: {
    label: "Tỷ lệ thắng ô mua",
    unit: "ratio",
    direction: "higherIsBetter",
    meaning: "Tỷ lệ bạn là người bán được hiển thị mặc định cho một SKU.",
  },
};

/** Nhãn tiếng Việt. Mã lạ trả về CHÍNH NÓ, không trả ô trống. */
export function metricLabel(name: string | undefined): string {
  if (!name) return "—";
  return METRICS[name]?.label ?? name;
}

export function metricMeaning(name: string | undefined): string {
  return (name && METRICS[name]?.meaning) ?? "";
}

/**
 * Giá trị đã định dạng.
 *
 * Chỉ số LẠ hiện số thô — đúng và nhìn rõ là lạ, thay vì nhân 100 một thứ
 * chưa chắc là tỷ lệ rồi gắn dấu %.
 */
export function metricValue(name: string | undefined, v: number | undefined): string {
  if (v === undefined || v === null || Number.isNaN(v)) return "—";
  if (name && METRICS[name]?.unit === "ratio") {
    return `${(v * 100).toLocaleString("vi-VN", {
      maximumFractionDigits: 1,
    })}%`;
  }
  return v.toLocaleString("vi-VN");
}

/**
 * Ngưỡng kèm HƯỚNG: "≤ 3%" hay "≥ 95%".
 *
 * Không biết hướng thì nói "ngưỡng: X" chứ KHÔNG đoán một dấu — đoán sai
 * là nói ngược hoàn toàn về việc nhà bán có đạt hay không.
 */
export function metricThreshold(name: string | undefined, v: number | undefined): string {
  const value = metricValue(name, v);
  if (value === "—") return "—";
  const h = name ? METRICS[name]?.direction : undefined;
  if (h === "lowerIsBetter") return `≤ ${value}`;
  if (h === "higherIsBetter") return `≥ ${value}`;
  return `ngưỡng ${value}`;
}

export type Tone = "neutral" | "success" | "warning" | "danger" | "info";

export function metricTone(status: string | undefined): Tone {
  switch (status) {
    case "GOOD":
      return "success";
    case "WARNING":
      return "warning";
    case "CRITICAL":
      return "danger";
    default:
      return "info";
  }
}

export function metricStatusLabel(status: string | undefined): string {
  switch (status) {
    case "GOOD":
      return "Đạt";
    case "WARNING":
      return "Cần chú ý";
    case "CRITICAL":
      // KHÔNG gọi là "Kém": chữ này đi kèm hậu quả thật (mất ô mua, bị
      // tạm ngưng), nên nó phải nghe như một cảnh báo chứ không như một
      // lời chê.
      return "Vi phạm ngưỡng";
    default:
      return status ?? "—";
  }
}

export const PERIODS: { code: "LAST_7_DAYS" | "LAST_30_DAYS" | "LAST_90_DAYS"; label: string }[] = [
  { code: "LAST_7_DAYS", label: "7 ngày" },
  { code: "LAST_30_DAYS", label: "30 ngày" },
  { code: "LAST_90_DAYS", label: "90 ngày" },
];
