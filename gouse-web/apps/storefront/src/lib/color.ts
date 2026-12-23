import type { ColorFamily } from "@fc/api-client";

/**
 * Nhãn tiếng Việt và ô màu cho từng NHÓM màu.
 *
 * # Vì sao lọc theo nhóm, không theo tên màu
 *
 * Khách lọc "màu xanh", không lọc "Xanh navy đậm". Một sàn thời trang có
 * hàng trăm tên màu do người bán tự đặt — "Trắng ngà", "Trắng kem",
 * "Off-white" — và bộ lọc liệt kê từng cái là bộ lọc không ai dùng.
 *
 * Máy chủ SUY RA nhóm từ tên màu (`domain.InferColorFamily`), nên người bán
 * không phải khai thêm gì.
 *
 * # `Record<ColorFamily, …>` là HÀNG RÀO, không phải trang trí
 *
 * `ColorFamily` suy từ `ColorFamily` trong đặc tả. Thêm một nhóm vào đặc tả mà
 * quên nhãn ở đây thì `npm run typecheck` ĐỎ — không phải một ô trống mà
 * khách nhìn thấy trước.
 *
 * Chiều ngược lại cũng được gác: bỏ một nhóm khỏi đặc tả thì khóa thừa ở
 * đây thành lỗi biên dịch. Đó là điều một danh sách chép tay không làm
 * được, và là lý do bài test kiểu "mọi mã đều có nhãn" không cần tồn tại
 * cho bảng này.
 */
export const COLOR_FAMILIES: Record<ColorFamily, { label: string; swatch: string }> = {
  WHITE: { label: "Trắng", swatch: "var(--swatch-white)" },
  BLACK: { label: "Đen", swatch: "var(--swatch-black)" },
  GREY: { label: "Xám", swatch: "var(--swatch-grey)" },
  SILVER: { label: "Bạc", swatch: "var(--swatch-silver)" },
  BEIGE: { label: "Be", swatch: "var(--swatch-beige)" },
  BROWN: { label: "Nâu", swatch: "var(--swatch-brown)" },
  RED: { label: "Đỏ", swatch: "var(--swatch-red)" },
  PINK: { label: "Hồng", swatch: "var(--swatch-pink)" },
  ORANGE: { label: "Cam", swatch: "var(--swatch-orange)" },
  YELLOW: { label: "Vàng", swatch: "var(--swatch-yellow)" },
  GREEN: { label: "Xanh lá", swatch: "var(--swatch-green)" },
  BLUE: { label: "Xanh dương", swatch: "var(--swatch-blue)" },
  PURPLE: { label: "Tím", swatch: "var(--swatch-purple)" },
  OTHER: { label: "Nhiều màu", swatch: "var(--swatch-other)" },
};

/**
 * Thứ tự hiển thị — theo MẮT, không theo bảng chữ cái.
 *
 * Trung tính trước (khách mua đồ cơ bản tìm chúng nhiều nhất), rồi ấm sang
 * lạnh. "Nhiều màu" xuống cuối vì nó là nhóm gom phần còn lại.
 *
 * Kiểu `ColorFamily[]` nên gõ sai một nhóm là lỗi biên dịch; nhưng THIẾU một
 * nhóm thì không — xem `displayColorFamilies`.
 */
const DISPLAY_ORDER: ColorFamily[] = [
  "BLACK", "WHITE", "GREY", "SILVER", "BEIGE", "BROWN",
  "RED", "PINK", "ORANGE", "YELLOW", "GREEN", "BLUE", "PURPLE", "OTHER",
];

/**
 * Danh sách nhóm màu để dựng bộ lọc, đã sắp xếp.
 *
 * Nhóm có trong `COLOR_FAMILIES` mà thiếu trong `DISPLAY_ORDER` vẫn được hiện — ở cuối.
 * Bỏ sót một dòng trong bảng thứ tự là chuyện sẽ xảy ra; hậu quả của nó
 * phải là "màu ấy nằm sai chỗ", không phải "khách không lọc được màu ấy".
 */
export function displayColorFamilies(): ColorFamily[] {
  const remaining = (Object.keys(COLOR_FAMILIES) as ColorFamily[]).filter(
    (m) => !DISPLAY_ORDER.includes(m),
  );
  return [...DISPLAY_ORDER, ...remaining];
}

/**
 * Đọc bộ lọc màu từ query string.
 *
 * # Giá trị LẠ bị bỏ, không làm hỏng trang
 *
 * `?color=CAM_VANG` là thứ ai cũng gõ được vào thanh địa chỉ. Gửi thẳng
 * lên máy chủ thì nó trả rỗng và khách thấy "không có sản phẩm nào" mà
 * không hiểu vì sao. Lọc ở đây để URL hỏng chỉ đơn giản là không lọc.
 */
export function parseColorsFromURL(raw: string | null): ColorFamily[] {
  if (!raw) return [];
  const valid = new Set(Object.keys(COLOR_FAMILIES));
  return raw
    .split(",")
    .map((x) => x.trim().toUpperCase())
    .filter((x) => valid.has(x)) as ColorFamily[];
}
