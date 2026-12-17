import { Kind } from "./api";

/** Target is an item as an address names it. Without a version it is the current one. */
export type Target = { kind: Kind; name: string; version: string };

/** Address is the vault, and maybe the item in it, that an address stands for. */
export type Address = { vault: string; item?: Target };

const kinds: Record<string, Kind> = { secrets: Kind.Secret, keys: Kind.Key, certificates: Kind.Certificate };

/** possible says whether Azure would allow this name for a vault. */
export const possible = (name: string) => /^(?!.*--)[a-z][a-z0-9-]{1,22}[a-z0-9]$/i.test(name);

/**
 * address reads the address of a vault or an item, also from within something
 * else, such as a Key Vault reference in the settings of an app. It only takes
 * the names out of it: Go checks those, and makes its own address of them.
 */
export function address(text: string): Address | null {
  const [, host, path] = /(?:^|[^\w.@-])([a-z0-9-]+)\.vault\.azure\.net(?::443)?([^\s"'`()<>;,]*)/i.exec(text) ?? [];
  if (!host || !possible(host)) return null;
  const vault = host.toLowerCase();
  if (path === "" || path === "/") return { vault };
  const [, kind, name, version = ""] = /^\/(secrets|keys|certificates)\/([0-9a-z-]{1,127})(?:\/([0-9a-f]{32}))?\/?(?:\?.*)?$/i.exec(path) ?? [];
  return kind ? { vault, item: { kind: kinds[kind.toLowerCase()], name, version: version.toLowerCase() } } : null;
}
