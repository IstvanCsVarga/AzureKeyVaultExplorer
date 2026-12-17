import { expect, test, vi } from "vitest";
import { random } from "./random";

test("a random value has 32 letters and digits, and at least one of each sort", () => {
  const made = Array.from({ length: 2000 }, random);
  for (const value of made) expect(value).toMatch(/^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)[A-Za-z0-9]{32}$/);
  expect(new Set(made).size).toBe(made.length);
});

// Taking the rest of a division would make some characters more likely than others.
test("every character is as likely as the others", () => {
  const counts = new Map<string, number>();
  for (let i = 0; i < 4000; i++) for (const c of random()) counts.set(c, (counts.get(c) ?? 0) + 1);
  expect(counts.size).toBe(62);
  const mean = (4000 * 32) / 62;
  for (const [c, n] of counts) expect(Math.abs(n - mean) / mean, c).toBeLessThan(0.15);
});

test("only the secure source of the system is used", () => {
  const source = vi.spyOn(crypto, "getRandomValues");
  const weak = vi.spyOn(Math, "random");
  random();
  expect(source).toHaveBeenCalled();
  expect(weak).not.toHaveBeenCalled();
  vi.restoreAllMocks();
});
