import type { CancellablePromise } from "@wailsio/runtime";
import { useCallback, useEffect, useRef, useState } from "react";
import { problem, until, type Problem } from "./api";

export type Loaded<T> = { value?: T; problem?: Problem; busy: boolean; reload: () => void };

/**
 * useLoad loads something, and again whenever key changes or reload is called.
 * An empty key stands for nothing. It drops answers that nobody waits for any
 * more, and never returns what was loaded for another key.
 */
export function useLoad<T>(key: string, load: () => CancellablePromise<T>, wait = 0): Loaded<T> {
  const [state, setState] = useState<{ key: string; value?: T; problem?: Problem; busy: boolean }>({ key, busy: true });
  const [tries, setTries] = useState(0);
  useEffect(() => {
    if (!key) return;
    setState((old) => (old.key === key ? { ...old, busy: true } : { key, busy: true }));
    const stop = new AbortController();
    const timer = setTimeout(() => {
      until(stop.signal, load()).then(
        (value) => stop.signal.aborted || setState({ key, value, busy: false }),
        (e) => stop.signal.aborted || setState({ key, problem: problem(e), busy: false }),
      );
    }, wait);
    return () => {
      clearTimeout(timer);
      stop.abort();
    };
  }, [key, tries]);
  const reload = useCallback(() => setTries((n) => n + 1), []);
  return { ...(state.key === key ? state : { busy: true }), reload };
}

/**
 * useSearch returns what matches a query, or null if that is everything. While
 * the user types it keeps the last answer, so that lists don't flicker. Only
 * once it is settled is this the answer to what they have typed.
 */
export function useSearch(query: string, find: () => CancellablePromise<string[] | null>, changes: unknown[]) {
  const [state, setState] = useState<{ found: Set<string> | null; problem?: Problem; settled: boolean }>({ found: null, settled: true });
  const last = useRef("");
  useEffect(() => {
    const typing = query !== last.current;
    last.current = query;
    if (!query.trim()) {
      setState({ found: null, settled: true });
      return;
    }
    setState((old) => ({ ...old, settled: false }));
    const stop = new AbortController();
    const timer = setTimeout(() => {
      until(stop.signal, find()).then(
        (names) => stop.signal.aborted || setState({ found: new Set(names), settled: true }),
        (e) => stop.signal.aborted || setState(({ found }) => ({ found, problem: problem(e), settled: true })),
      );
    }, typing ? 50 : 0); // what arrives meanwhile must not put it off again and again
    return () => {
      clearTimeout(timer);
      stop.abort();
    };
  }, [query, ...changes]);
  return state;
}

/** useWhen returns a function that has act run now, or as soon as ready is true. */
export function useWhen(ready: boolean, act: () => void) {
  const [asked, setAsked] = useState(false);
  useEffect(() => {
    if (!asked || !ready) return;
    setAsked(false);
    act();
  }, [asked, ready]);
  return () => setAsked(true);
}

export const mac = navigator.userAgent.includes("Mac");

/** useKeys runs what belongs to a shortcut, such as "mod+k". Dialogs come first. */
export function useKeys(keys: Record<string, () => void>) {
  const latest = useRef(keys);
  latest.current = keys;
  useEffect(() => {
    const pressed = (e: KeyboardEvent) => {
      const name = [
        (mac ? e.metaKey : e.ctrlKey) && "mod",
        mac && e.ctrlKey && "ctrl",
        e.altKey && "alt",
        e.shiftKey && "shift",
        e.key.toLowerCase(),
      ]
        .filter(Boolean)
        .join("+");
      const run = latest.current[name];
      if (!run || document.querySelector("dialog[open]")) return;
      e.preventDefault();
      run();
    };
    window.addEventListener("keydown", pressed);
    return () => window.removeEventListener("keydown", pressed);
  }, []);
}

/** enter goes to a field, ready to replace what it says. */
export const enter = (field: HTMLInputElement | null) => {
  field?.focus();
  field?.select(); // which alone does not give it the focus
};

/** shortcut writes a shortcut the way the system does. */
export const shortcut = (...keys: string[]) =>
  mac ? keys.map((k) => ({ mod: "⌘", shift: "⇧" })[k] ?? k).join("") : keys.map((k) => ({ mod: "Ctrl", shift: "Shift" })[k] ?? k).join("+");
