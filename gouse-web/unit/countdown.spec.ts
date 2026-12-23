import { expect, test } from "@playwright/test";

import { countdown, msRemaining } from "../apps/storefront/src/lib/format";

function secondsFromNow(seconds: number): string {
  return new Date(Date.now() + seconds * 1000).toISOString();
}

test("đếm ngược hiện phút:giây", () => {
  expect(countdown(secondsFromNow(754))).toMatch(/^12:3[0-4]$/);
});

test("hết hạn hiện 00:00", () => {
  expect(countdown(secondsFromNow(-60))).toBe("00:00");
});

/**
 * "—" và "00:00" nói HAI chuyện khác nhau.
 *
 * `—` là KHÔNG BIẾT; `00:00` là ĐÃ HẾT HẠN. Gộp chúng lại tạo ra một trang
 * tự mâu thuẫn: `expires_at` hỏng làm phép tính của trang thành NaN, mà
 * `NaN <= 0` là false — nên trang coi phiên CHƯA hết hạn và cho bấm tiếp,
 * trong khi đồng hồ hiện "00:00".
 *
 * Khách đọc "Hàng được giữ cho bạn trong 00:00" và không biết tin cái nào.
 */
test("mốc thời gian hỏng là KHÔNG BIẾT, không phải đã hết hạn", () => {
  for (const bad of ["", "khong-phai-ngay", "2026-13-45T99:99:99Z"]) {
    expect(countdown(bad)).toBe("—");
    expect(msRemaining(bad)).toBeNull();
  }
  expect(countdown(undefined)).toBe("—");
  expect(msRemaining(undefined)).toBeNull();
});

/**
 * `null` phải KHÁC 0.
 *
 * Trả 0 cho giá trị không đọc được sẽ ép mọi bên gọi coi phiên là đã hết
 * hạn — và trang thanh toán khi đó KHÓA hết nút, chặn khách vì một mốc
 * thời gian hỏng chứ không phải vì phiên thật sự hết.
 */
test("không biết KHÁC không còn thời gian", () => {
  expect(msRemaining(undefined)).not.toBe(0);
  const expired = msRemaining(secondsFromNow(-10));
  expect(expired).not.toBeNull();
  expect(expired!).toBeLessThanOrEqual(0);
});

test("còn thời gian thì trả số dương", () => {
  const children = msRemaining(secondsFromNow(300));
  expect(children).not.toBeNull();
  expect(children!).toBeGreaterThan(290_000);
});
