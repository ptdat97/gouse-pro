/**
 * Nhãn và tiện ích cho luồng đăng sản phẩm.
 */

type Tone = "neutral" | "success" | "warning" | "danger" | "info";

/**
 * Trạng thái sản phẩm, nói theo góc nhìn NHÀ BÁN.
 *
 * # KHÔNG có trạng thái `REJECTED`
 *
 * Bản đầu của tệp này khai một nhãn cho `REJECTED`, và TypeScript từ chối
 * biên dịch: `domain.Status` chỉ có năm giá trị và không có cái đó.
 *
 * Mô hình thật khác: `Reject` đưa sản phẩm VỀ LẠI `DRAFT` rồi ghi
 * `rejection_reason`. Hợp lý — bị từ chối nghĩa là quay lại bàn làm việc,
 * không phải một ngõ cụt riêng.
 *
 * Nhưng với nhà bán, "nháp mới viết" và "nháp vừa bị trả về" là hai tình
 * huống khác hẳn nhau, nên nhãn tính từ CẢ HAI trường thay vì chỉ `status`.
 */
export function productStatusLabel(
  s: string | undefined,
  rejectionReason?: string | null,
  takenDown = false,
): string {
  if (s === "DRAFT" && rejectionReason) return "Bị trả về";
  // Cùng `INACTIVE` nhưng nhà bán không tự bật lại được, nên phải gọi khác tên.
  if (s === "INACTIVE" && takenDown) return "Bị nền tảng gỡ";
  switch (s) {
    case "DRAFT":
      return "Nháp";
    case "PENDING_REVIEW":
      return "Chờ duyệt";
    case "ACTIVE":
      return "Đang bán";
    case "INACTIVE":
      return "Tạm ngừng bán";
    case "ARCHIVED":
      return "Đã lưu trữ";
    default:
      return s ?? "—";
  }
}

export function productTone(
  s: string | undefined,
  rejectionReason?: string | null,
  takenDown = false,
): Tone {
  if (s === "INACTIVE" && takenDown) return "danger";
  // Bị trả về là việc CẦN LÀM: có lý do để đọc và có thể gửi lại ngay.
  if (s === "DRAFT" && rejectionReason) return "danger";
  switch (s) {
    case "ACTIVE":
      return "success";
    case "PENDING_REVIEW":
      return "info";
    case "DRAFT":
      return "warning";
    case "INACTIVE":
      return "neutral";
    default:
      return "neutral";
  }
}

export const PRODUCT_TYPES = [
  { code: "TOP", label: "Áo" },
  { code: "BOTTOM", label: "Quần / chân váy" },
  { code: "DRESS", label: "Đầm" },
  { code: "OUTERWEAR", label: "Áo khoác" },
  { code: "SHOES", label: "Giày" },
  { code: "BAG", label: "Túi" },
  { code: "ACCESSORY", label: "Phụ kiện" },
];

export const GENDERS = [
  { code: "WOMEN", label: "Nữ" },
  { code: "MEN", label: "Nam" },
  { code: "UNISEX", label: "Unisex" },
  { code: "KIDS", label: "Trẻ em" },
];

/**
 * Tên tiếng Việt → slug không dấu.
 *
 * # Vì sao làm ở giao diện
 *
 * Bắt nhà bán tự gõ một chuỗi không dấu, không khoảng trắng là bước dễ bỏ
 * nhất của cả biểu mẫu — và một slug gõ vội ("ao-so-mi-2") sống mãi trong
 * địa chỉ trang sản phẩm.
 *
 * Đây là GỢI Ý, không phải quy tắc: người dùng sửa được, và backend vẫn là
 * nơi quyết định slug có hợp lệ và có trùng hay không.
 *
 * `normalize("NFD")` tách dấu thành ký tự riêng rồi xóa chúng — cách này
 * xử đúng cả "ê", "ư", "ộ" mà không cần bảng tra. Riêng "đ" không phải chữ
 * "d" kèm dấu nên phải thay riêng.
 */
export function slugFrom(name: string): string {
  return name
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/đ/g, "d")
    .replace(/Đ/g, "D")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

/**
 * KHÓA thuộc tính là CHUẨN CHUNG, không phải do nhà bán đặt.
 *
 * `variant.go` nói rõ vì sao: *"Nếu mỗi seller tự đặt tên khóa ('color',
 * 'colour', 'mau_sac'), bộ lọc theo màu sẽ vô dụng."*
 *
 * Nên biểu mẫu cho các Ô CỐ ĐỊNH thay vì để nhà bán tự nhập cặp khóa–giá
 * trị. Ràng buộc được cưỡng chế bằng hình dạng giao diện, không bằng một
 * dòng hướng dẫn mà ai cũng bỏ qua.
 */
export const COLOR_KEY = "color";
export const SIZE_KEY = "size";

/**
 * Gợi ý mã SKU từ slug sản phẩm và tổ hợp thuộc tính.
 *
 * Mã SKU là thứ `inventory` đếm và người trong kho đọc, nên nó nên nói
 * được món hàng là gì. Bắt nhà bán tự nghĩ ra một quy ước đặt mã là cách
 * chắc chắn để có `SP1`, `SP2`, `test123` trong kho thật.
 *
 * Đây là GỢI Ý: sửa được, và backend vẫn từ chối mã trùng (409).
 */
export function suggestSkuCode(slug: string, color: string, size: string): string {
  const parts = [slug, color, size]
    .map((x) => slugFrom(x))
    .filter(Boolean)
    .join("-");
  return parts.toUpperCase();
}

/**
 * Thuộc tính do MÁY CHỦ suy ra, không phải nhà bán nhập.
 *
 * `color_family` sinh từ tên màu: "Đỏ" → `RED`. Khách lọc theo "màu đỏ",
 * không lọc theo "Đỏ đô", nên nhóm màu là thứ bộ lọc dùng (`color.go`).
 *
 * Nó CÓ trong dữ liệu trả về và không nên hiện như một thuộc tính nhà bán
 * gõ vào — hiện thô `color_family: RED` cạnh "Đỏ" trông như lỗi lặp.
 */
const DERIVED_KEYS = new Set(["color_family", "color_hex"]);

/** "Đen / M" — mô tả một biến thể theo cách người đọc hiểu ngay. */
export function describeVariant(attrs: Record<string, string> | undefined): string {
  if (!attrs) return "—";
  const keyOrder = [COLOR_KEY, SIZE_KEY];
  const parts: string[] = [];
  for (const k of keyOrder) {
    if (attrs[k]) parts.push(attrs[k]);
  }
  // Thuộc tính NGOÀI hai khóa chuẩn vẫn hiện — chúng hợp lệ (material,
  // pattern, fit), và giấu đi thì hai biến thể khác nhau trông giống hệt.
  // Trừ những thuộc tính máy chủ tự suy ra.
  for (const [k, v] of Object.entries(attrs)) {
    if (!keyOrder.includes(k) && !DERIVED_KEYS.has(k) && v) parts.push(`${k}: ${v}`);
  }
  return parts.length ? parts.join(" / ") : "—";
}
