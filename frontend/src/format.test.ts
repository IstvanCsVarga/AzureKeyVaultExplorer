import { expect, test } from "vitest";
import { away, date, validity } from "./format";

const now = Date.parse("2026-06-01T12:00:00Z");
const at = (days: number, hours = 0) => new Date(now + (days * 24 + hours) * 3600_000).toISOString();

test("how far away a time is", () => {
  for (const [time, want] of [
    [at(0), "just now"],
    [at(0, -2), "2 hours ago"],
    [at(1), "in 1 day"],
    [at(-12), "12 days ago"],
    [at(90), "in 3 months"],
    [at(-400), "13 months ago"],
    [at(-900), "2 years ago"],
    ["0001-01-01T00:00:00Z", ""],
    [null, ""],
  ] as const) {
    expect(away(time, now), String(time)).toBe(want);
  }
});

test("only what limits an item is worth a warning", () => {
  const of = (expires: string | null, notBefore: string | null = null) => validity({ expires, notBefore }, now);
  expect(of(null)).toBeNull();
  expect(of("0001-01-01T00:00:00Z")).toBeNull();
  expect(of(at(200))).toEqual({ text: date(at(200)), level: "" });
  expect(of(at(9))).toEqual({ text: "Expires in 9 days", level: "warn" });
  expect(of(at(-12))).toEqual({ text: "Expired 12 days ago", level: "bad" });
  expect(of(at(200), at(2))).toEqual({ text: "Not valid yet, starts in 2 days", level: "warn" });
  expect(of(null, at(-2))).toBeNull();
});

// A search in all vaults has a choice for what expires soon, and Go decides
// what that is: soon in internal/app/inside.go, which TestFindInsideByExpiry
// holds to the same 30 days.
test("what expires within 30 days expires soon, and what has expired is no longer soon", () => {
  const day = 24 * 3600_000;
  const level = (ms: number) => validity({ expires: new Date(now + ms).toISOString(), notBefore: null }, now)?.level;
  expect([level(-1), level(0), level(1), level(30 * day - 1), level(30 * day), level(30 * day + 1)]).toEqual(["bad", "bad", "warn", "warn", "", ""]);
});
