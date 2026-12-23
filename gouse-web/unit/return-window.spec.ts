import { expect, test } from "@playwright/test";

import { dateTime, returnWindowLabel } from "../apps/storefront/src/lib/format";

const PAST = "2020-01-08T10:15:00Z";
const FUTURE = "2099-01-08T10:15:00Z";

test("còn hạn thì nói tới bao giờ", () => {
  expect(returnWindowLabel({ can_return: true, return_deadline: FUTURE }))
    .toBe(`Đổi trả được đến ${dateTime(FUTURE)}`);
});

test("hết hạn thì nói đã hết, không im lặng", () => {
  expect(returnWindowLabel({ can_return: false, return_deadline: PAST }))
    .toBe(`Đã hết hạn đổi trả từ ${dateTime(PAST)}`);
});

/**
 * Đồng hồ máy khách KHÔNG được quyền quyết định.
 *
 * Hai cặp dưới đây cố ý mâu thuẫn với đồng hồ của máy chạy test: chỉ có
 * `can_return` của máy chủ mới phân xử được.
 */
test("tin can_return của máy chủ, không tin đồng hồ máy khách", () => {
  expect(returnWindowLabel({ can_return: true, return_deadline: PAST }))
    .toMatch(/^Đổi trả được/);
  expect(returnWindowLabel({ can_return: false, return_deadline: FUTURE }))
    .toMatch(/^Đã hết hạn/);
});

/** Đơn chưa giao xong: `can_return` là false mà KHÔNG phải vì hết hạn. */
test("chưa có mốc thì không nói gì", () => {
  expect(returnWindowLabel({ can_return: false })).toBeNull();
  expect(returnWindowLabel({ can_return: false, return_deadline: "hong" })).toBeNull();
});
