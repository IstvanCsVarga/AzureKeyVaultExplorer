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

// What date fields take: after 1970 has begun for Azure, and before years have
// five digits, wherever the user is.
export const first = "1970-01-02T00:00";
export const last = "9999-12-30T23:59";

/** local is how date fields want a time: in the user's time zone, without its seconds, and not before first or after last. */
export function local(time: string | null): string {
  const at = known(time);
  if (isNaN(at)) return "";
  const here = at - new Date(at).getTimezoneOffset() * minute;
  return new Date(Math.min(Math.max(here, Date.parse(`${first}Z`)), Date.parse(`${last}Z`))).toISOString().slice(0, 16);
}

/** ends says which spaces and line breaks a value has at its ends, where nobody sees them. */
export function ends(value: string): string {
  const kind = (blank: string) => (/[\r\n]/.test(blank) ? "a line break" : "a space");
  const before = value.slice(0, value.length - value.trimStart().length);
  const after = value.slice(value.trimEnd().length);
  return [before && `begins with ${kind(before)}`, after && `ends with ${kind(after)}`].filter(Boolean).join(" and ");
}

/** tenantName includes the domain, because anybody can call their tenant "Contoso". */
export const tenantName = (t: Tenant) => (t.name && t.domain ? `${t.name} (${t.domain})` : t.name || t.domain || t.id);
