import type { Item, Tenant } from "./api";

const minute = 60_000;
const hour = 60 * minute;
export const day = 24 * hour;

const dates = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });
const moments = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
const distances = new Intl.RelativeTimeFormat("en");

/** known drops what Go and Azure use for "no date": nothing, and the year 1. */
const known = (time: string | null | undefined) => (time && !time.startsWith("0001-") ? Date.parse(time) : NaN);

export const date = (time: string | null) => (isNaN(known(time)) ? "" : dates.format(known(time)));
export const moment = (time: string | null) => (isNaN(known(time)) ? "" : moments.format(known(time)));

/** away says how far from now a time is, such as "in 9 days" or "3 months ago". */
export function away(time: string | null, now = Date.now()): string {
  const left = known(time) - now;
  if (isNaN(left)) return "";
  const far = Math.abs(left);
  if (far < minute) return "just now";
  for (const [unit, length, limit] of [
    ["minute", minute, hour],
    ["hour", hour, day],
    ["day", day, 45 * day],
    ["month", 30.44 * day, 548 * day],
    ["year", 365.25 * day, Infinity],
  ] as const) {
    if (far < limit) return distances.format(Math.round(left / length), unit);
  }
  return "";
}

export type Validity = { text: string; level: "" | "warn" | "bad" };

/** validity says until or from when an item can be used, if that is limited. */
export function validity(item: Pick<Item, "expires" | "notBefore">, now = Date.now()): Validity | null {
  const from = known(item.notBefore);
  if (from > now) return { text: `Not valid yet, starts ${away(item.notBefore, now)}`, level: "warn" };
  const until = known(item.expires);
  if (isNaN(until)) return null;
  if (until <= now) return { text: `Expired ${away(item.expires, now)}`, level: "bad" };
  if (until - now < 30 * day) return { text: `Expires ${away(item.expires, now)}`, level: "warn" };
  return { text: date(item.expires), level: "" };
}

/** tenantName includes the domain, because anybody can call their tenant "Contoso". */
export const tenantName = (t: Tenant) => (t.name && t.domain ? `${t.name} (${t.domain})` : t.name || t.domain || t.id);
