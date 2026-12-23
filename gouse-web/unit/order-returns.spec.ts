import { expect, test } from "@playwright/test";

import {
  RETURN_REASONS,
  returnableLines,
  returnStatusLabel,
} from "../apps/storefront/src/lib/returns";

/**
 * Khách còn trả được món nào.
 *
 * Sai theo hướng nào cũng tốn: mời trả món không trả được là một lời từ chối
 * chờ sẵn, còn giấu món trả được là giấu một quyền của khách.
 */

function line(id: string, quantity = 1, status: "ACTIVE" | "CANCELLED" = "ACTIVE") {
  const money = { amount: 100_000, currency: "VND" };
  return {
    order_line_id: id,
    product_name: `Món ${id}`,
    quantity,
    unit_price: money,
    line_total: money,
    status,
  };
}

function request(status: string, orderLineId: string, quantity: number) {
  return {
    status,
    items: [{ order_line_id: orderLineId, quantity }],
  } as unknown as Parameters<typeof returnableLines>[2][number];
}

const summary = (rows: ReturnType<typeof returnableLines>) =>
  rows.map((r) => [r.line.order_line_id, r.remaining]);

test("chỉ mời trả món TRONG gói, không trộn sang gói của nhà bán khác", () => {
  const order = { can_return: true, lines: [line("a"), line("b")] };
  expect(summary(returnableLines(order, ["a"], []))).toEqual([["a", 1]]);
});

test("hết hạn hoặc chưa giao xong thì không mời gì", () => {
  const order = { can_return: false, lines: [line("a")] };
  expect(returnableLines(order, ["a"], [])).toEqual([]);
});

test("món đã hủy không trả được", () => {
  const order = { can_return: true, lines: [line("a", 1, "CANCELLED")] };
  expect(returnableLines(order, ["a"], [])).toEqual([]);
});

test("trừ đúng số lượng đã xin, cộng dồn qua nhiều yêu cầu", () => {
  const order = { can_return: true, lines: [line("a", 3)] };
  expect(
    summary(returnableLines(order, ["a"], [request("REQUESTED", "a", 1)])),
  ).toEqual([["a", 2]]);
  expect(
    returnableLines(order, ["a"], [
      request("REFUNDED", "a", 1),
      request("APPROVED", "a", 2),
    ]),
  ).toEqual([]);
});

test("yêu cầu bị từ chối hoặc đã hủy KHÔNG giữ chỗ", () => {
  const order = { can_return: true, lines: [line("a", 1)] };
  for (const status of ["REJECTED", "CANCELLED"]) {
    expect(
      summary(returnableLines(order, ["a"], [request(status, "a", 1)])),
      status,
    ).toEqual([["a", 1]]);
  }
});

test("mọi trạng thái đều có nhãn, mã lạ không thành ô trống", () => {
  for (const s of ["REQUESTED", "APPROVED", "REJECTED", "RECEIVED", "REFUNDED", "CANCELLED"]) {
    expect(returnStatusLabel(s)).not.toBe(s);
  }
  expect(returnStatusLabel("NEW_STATUS")).toBe("NEW_STATUS");
  expect(returnStatusLabel("REFUNDED")).not.toContain("Đã hoàn tiền");
  expect(returnStatusLabel("REFUNDED", "2026-12-23T13:00:00Z")).toBe("Đã hoàn tiền");
  expect(new Set(Object.values(RETURN_REASONS)).size).toBe(10);
});
