/**
 * Đích quay lại sau khi đăng nhập, CHỈ trong cửa hàng này.
 *
 * `next` nằm trên URL nên ai cũng viết được. Đi theo nó nguyên văn thì một liên
 * kết `/dang-nhap?next=https://trang-gia` đưa khách sang trang giả ngay sau khi
 * họ đăng nhập ở trang THẬT — lúc họ tin nhất.
 *
 * Hỏi bộ phân tích URL thay vì tự so chuỗi: `//evil.vn`, `/\\evil.vn` và ký tự
 * tab ở đầu đều là địa chỉ ngoài với trình duyệt mà nhìn không ra.
 */
export function safeNextPath(raw: string | null, fallback: string): string {
  if (!raw?.startsWith("/")) return fallback;
  const base = "http://storefront.invalid";
  try {
    const url = new URL(raw, base);
    // `/..//evil.vn` chỉ lộ ra là địa chỉ ngoài SAU khi chuẩn hóa.
    if (url.origin !== base || url.pathname.startsWith("//")) return fallback;
    return url.pathname + url.search + url.hash;
  } catch {
    return fallback;
  }
}
