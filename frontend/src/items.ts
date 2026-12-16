import { useCallback, useEffect, useState } from "react";
import { Kind, problem, service, until, type Item, type Problem } from "./api";

export const kinds = [Kind.Secret, Kind.Key, Kind.Certificate];
export const plural = { [Kind.$zero]: "All", [Kind.Secret]: "Secrets", [Kind.Key]: "Keys", [Kind.Certificate]: "Certificates" };

/** An item's name is only unique within its kind. Go's searches return this, too. */
export const id = (i: Item) => `${i.kind}/${i.name}`;

export type List = { items: Item[]; problem?: Problem; busy: boolean };

/**
 * useList reads all pages of a vault's secrets, keys or certificates, and again
 * when connection or tries changes. The first time, every page shows up as soon
 * as it arrives. After that, the old list stays until the new one is complete.
 */
function useList(vault: string, kind: Kind, connection: number, tries: number): List {
  const [list, setList] = useState<List>({ items: [], busy: true });
  useEffect(() => {
    const stop = new AbortController();
    const show = (l: List) => stop.signal.aborted || setList((old) => (l.busy && old.items.length > l.items.length ? { ...old, busy: true } : l));
    const read = async () => {
      let items: Item[] = [];
      show({ items, busy: true });
      try {
        let next = "";
        do {
          const page = await until(stop.signal, service.Items(vault, kind, next));
          items = items.concat(page.items ?? []);
          next = page.next;
          show({ items, busy: next !== "" });
        } while (next);
      } catch (e) {
        show({ items, problem: problem(e), busy: false });
      }
    };
    void read();
    return () => stop.abort();
  }, [vault, kind, connection, tries]);
  return list;
}

/** useItems reads everything in a vault. Each kind can fail on its own. */
export function useItems(vault: string, connection: number) {
  const [tries, setTries] = useState(0);
  const lists: Record<string, List> = {
    [Kind.Secret]: useList(vault, Kind.Secret, connection, tries),
    [Kind.Key]: useList(vault, Kind.Key, connection, tries),
    [Kind.Certificate]: useList(vault, Kind.Certificate, connection, tries),
  };
  return { lists, refresh: useCallback(() => setTries((n) => n + 1), []) };
}

/** together leaves out the secret and the key that Azure keeps for each certificate. */
export function together(lists: Record<string, List>): Item[] {
  const certificates = lists[Kind.Certificate];
  const names = new Set(certificates.items.map((i) => i.name));
  return kinds.flatMap((k) => lists[k].items).filter((i) => !i.managed || !(certificates.busy || names.has(i.name)));
}

const byName = new Intl.Collator("en", { numeric: true, sensitivity: "base" }).compare;
const time = (t: string | null) => (t ? Date.parse(t) : Infinity);

export type Column = "name" | "expires" | "updated";
export type Order = { by: Column; down: boolean };

export function sorted(items: Item[], { by, down }: Order): Item[] {
  const compare = {
    name: (a: Item, b: Item) => byName(a.name, b.name),
    expires: (a: Item, b: Item) => time(a.expires) - time(b.expires) || byName(a.name, b.name),
    updated: (a: Item, b: Item) => time(a.updated) - time(b.updated) || byName(a.name, b.name),
  }[by];
  return [...items].sort((a, b) => (down ? compare(b, a) : compare(a, b)));
}
