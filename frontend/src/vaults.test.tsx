import { act, screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { Kind, Reason } from "./api";
import { ada, cancelled, contents, days, fabrikam, go, item, next, trouble, vault } from "./test/go";
import { later, open, start } from "./test/setup";

const settings = { theme: "system", clipboardSeconds: 30, pins: [] as string[], version: "2.0.0", demo: false, notice: "" };
const rows = () => screen.queryAllByRole("row").slice(1).map((r) => within(r).getAllByRole("gridcell")[0].textContent!.trim());

test("vaults are listed by subscription, pinned ones first", async () => {
  go.Settings.mockResolvedValue({ ...settings, pins: ["web-prod", "build-agents"] });
  start();
  const nav = await screen.findByRole("navigation", { name: "Vaults" });
  await within(nav).findByText("Production");
  expect(within(nav).getAllByRole("group").map((g) => [g.getAttribute("aria-label"), within(g).getAllByRole("button", { name: /^[a-z-]+$/ }).map((b) => b.textContent)])).toEqual([
    ["Pinned", ["build-agents", "web-prod"]],
    ["Development", ["sandbox"]],
    ["Production", ["payments-prod", "web-prod"]],
  ]);
});

// Azure allows any name, and the same one twice.
test("a subscription's name never replaces another group", async () => {
  go.Settings.mockResolvedValue({ ...settings, pins: ["build-agents"] });
  const from = (name: string, subscription: string, subscriptionId: string) => ({ ...vault(name, subscription), subscriptionId });
  go.Vaults.mockResolvedValue([from("a-prod", "Pinned", "1"), from("b-prod", "Production", "2"), from("c-prod", "Production", "3")]);
  start();
  await screen.findByRole("button", { name: "a-prod" });
  expect(screen.getAllByRole("group").map((g) => [g.getAttribute("aria-label"), within(g).getAllByRole("button", { name: /^[a-z-]+$/ }).map((b) => b.textContent)])).toEqual([
    ["Pinned", ["build-agents"]],
    ["Pinned", ["a-prod"]],
    ["Production", ["b-prod"]],
    ["Production", ["c-prod"]],
  ]);
});

test("pinning a vault is saved", async () => {
  const user = start();
  go.Settings.mockResolvedValue({ ...settings, pins: ["sandbox"] });
  await user.click(await screen.findByRole("button", { name: "Pin sandbox" }));
  expect(go.SetPinned).toHaveBeenCalledExactlyOnceWith("sandbox", true);
  await user.click((await screen.findAllByRole("button", { name: "Unpin sandbox" }))[0]);
  expect(go.SetPinned).toHaveBeenLastCalledWith("sandbox", false);
});

test("searching and opening a vault takes only the keyboard", async () => {
  const user = start();
  await screen.findByRole("button", { name: "payments-prod" });
  await user.keyboard("{Control>}k{/Control}pay");
  expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Find a vault" }));
  await waitFor(() => expect(screen.queryByRole("button", { name: "web-prod" })).toBeNull());
  await user.keyboard("{Enter}");
  expect(await screen.findByRole("tab", { name: "payments-prod", selected: true })).toBeTruthy();
  expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Find in payments-prod" }));
});

const slowly = <T,>(value: T) => new Promise<T>((resolve) => setTimeout(() => resolve(value), 200));

// Opening or copying from the list that was there before would be the wrong one.
test("Enter waits for the answer to what was typed", async () => {
  go.FindVaults.mockImplementation(async (query) => slowly(["payments-prod", "web-prod", "sandbox"].filter((name) => name.includes(query))));
  const user = start();
  await screen.findByRole("button", { name: "payments-prod" });
  await user.keyboard("{Control>}k{/Control}web{Enter}");
  expect(screen.queryByRole("tab")).toBeNull();
  expect(await screen.findByRole("tab", { name: "web-prod" })).toBeTruthy();
  await user.keyboard("{Control>}k{/Control}build-agents{Enter}");
  expect(await screen.findByRole("tab", { name: "build-agents" })).toBeTruthy();
  await user.keyboard("{Control>}k{/Control}pay{Enter}");
  expect(await screen.findByRole("tab", { name: "payments-prod" })).toBeTruthy();
  expect(screen.getAllByRole("tab")).toHaveLength(3);

  await waitFor(() => expect(rows()).toHaveLength(5));
  go.FindItems.mockImplementation(async () => slowly(["secret/old-token"]));
  await user.keyboard("old{Enter}{Control>}{Shift>}c{/Shift}{/Control}");
  expect(go.Copy).not.toHaveBeenCalled();
  expect((await screen.findByRole("row", { selected: true })).textContent).toContain("old-token");
});

test("a new search or filter drops a selection that it does not show", async () => {
  const user = await open("payments-prod", "db-password");
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "t");
  expect(screen.queryByRole("region", { name: "db-password" })).toBeNull();
  await user.keyboard("{Escape}");
  await user.click(await screen.findByRole("row", { name: /^db-password/ }));
  await user.click(screen.getByRole("button", { name: "Keys 1" }));
  expect(screen.queryByRole("region", { name: "db-password" })).toBeNull();
});

// With data roles alone, Azure does not show a vault in any list.
test("a vault that is not listed can be opened by name", async () => {
  const user = start();
  await screen.findByRole("button", { name: "payments-prod" });
  const search = screen.getByRole("searchbox", { name: "Find a vault" });
  for (const impossible of ["ab", "1password", "a--b", "has space", "x".repeat(25), "under_score"]) {
    await user.clear(search);
    await user.type(search, impossible);
    expect(screen.queryByRole("button", { name: /by name/ }), impossible).toBeNull();
  }
  await user.clear(search);
  await user.type(search, "Build-Agents");
  await user.click(await screen.findByRole("button", { name: "Open Build-Agents by name" }));
  await waitFor(() => expect(go.Items).toHaveBeenCalledWith("build-agents", Kind.Secret, ""));
  // The listed one is the same vault, whatever the case.
  await user.clear(search);
  await user.type(search, "WEB-PROD");
  await user.keyboard("{Enter}");
  expect(await screen.findByRole("tab", { name: "web-prod" })).toBeTruthy();
});

test("a vault that is not listed opens only if the user agrees", async () => {
  go.Settings.mockImplementation(async () => ({ theme: "system", clipboardSeconds: 30, pins: ["build-agents"], version: "2.0.0", demo: false, notice: "" }));
  const user = start();
  const pinned = await screen.findByRole("button", { name: "build-agents" });
  await screen.findByRole("button", { name: "payments-prod" });
  go.AllowVault.mockResolvedValueOnce(false);
  await user.click(pinned);
  await later(100);
  expect(go.AllowVault.mock.calls).toEqual([["build-agents"]]);
  expect(screen.queryByRole("tab")).toBeNull();
  go.AllowVault.mockRejectedValueOnce(trouble(Reason.Other, { message: "there is another question to answer first" }));
  await user.click(pinned);
  expect(await screen.findByText("There is another question to answer first")).toBeTruthy();
  expect(screen.queryByRole("tab")).toBeNull();
  expect(go.Items).not.toHaveBeenCalled();
  await user.click(pinned);
  expect(await screen.findByRole("tab", { name: "build-agents" })).toBeTruthy();
  // Neither a listed vault nor one that is open needs to be asked about.
  await user.click(screen.getByRole("button", { name: "payments-prod" }));
  await user.click(pinned);
  expect(go.AllowVault).toHaveBeenCalledTimes(3);
});

test("a list of vaults that fails says why and can be tried again", async () => {
  go.Vaults.mockRejectedValueOnce(trouble(Reason.Unreachable)).mockReturnValueOnce(new Promise(() => {})).mockImplementationOnce(() => slowly([vault("payments-prod", "Production")]));
  const user = start();
  expect(await screen.findByText("No answer from Azure")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Try again" }));
  await later(100);
  await user.click(screen.getByRole("button", { name: "Try again" })); // it takes too long for some
  await later(100);
  expect(cancelled).toEqual(["Vaults"]);
  expect(screen.queryByText(/cancelled/i)).toBeNull();
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
});

test("a vault shows every kind, and marks what is unusual", async () => {
  await open("payments-prod");
  await waitFor(() => expect(rows()).toEqual(["api-token", "db-password", "old-token Disabled", "pay", "signing"]));
  const names = screen.getAllByRole("row").map((r) => r.textContent);
  expect(names[1]).toContain("Expires in 9 days");
  for (const [name, count] of [["Secrets", 3], ["Keys", 1], ["Certificates", 1], ["All", 5]]) {
    expect(screen.getByRole("button", { name: `${name} ${count}` })).toBeTruthy();
  }
});

test("items can be used before the last page has arrived", async () => {
  let last!: () => void;
  go.Items.mockImplementation(async (_, kind, next) => {
    if (kind !== Kind.Secret) return { items: null, next: "" };
    if (next === "") return { items: [item(kind, "first")], next: "2" };
    await new Promise<void>((resolve) => (last = resolve));
    return { items: [item(kind, "second")], next: "" };
  });
  await open("payments-prod");
  await waitFor(() => expect(rows()).toEqual(["first"]));
  last();
  await waitFor(() => expect(rows()).toEqual(["first", "second"]));
  expect(go.Items.mock.calls.filter((c) => c[1] === Kind.Secret).map((c) => c[2])).toEqual(["", "2"]);
});

test("a page that fails is not passed off as the end of the list", async () => {
  go.Items.mockImplementation(async (_, kind, next) => {
    if (kind !== Kind.Secret) return { items: null, next: "" };
    if (next === "") return { items: [item(kind, "first")], next: "2" };
    throw trouble(Reason.Throttled);
  });
  await open("payments-prod");
  await waitFor(() => expect(rows()).toEqual(["first"]));
  expect(await screen.findByText(/Secrets are incomplete/)).toBeTruthy();
});

test("one kind without access does not hide the others", async () => {
  go.Items.mockImplementation(async (name, kind) => {
    if (kind !== Kind.Secret) throw trouble(Reason.NoRole);
    return { items: contents[name].filter((i) => i.kind === kind), next: "" };
  });
  const user = await open("payments-prod");
  await waitFor(() => expect(rows()).toHaveLength(3));
  expect(screen.getByText(/Keys and certificates are missing/)).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Keys" }));
  expect(screen.getByText(/Key Vault Secrets User/)).toBeTruthy();
});

test("a vault without any access explains it once", async () => {
  go.Items.mockRejectedValue(trouble(Reason.Firewall, { address: "203.0.113.7" }));
  await open("payments-prod");
  expect(await screen.findByText(/203\.0\.113\.7/)).toBeTruthy();
  expect(screen.getAllByRole("alert")).toHaveLength(1);
  expect(screen.queryByRole("searchbox", { name: "Find in payments-prod" })).toBeNull(); // there is nothing to find
});

test("an empty vault is not an error", async () => {
  await open("sandbox");
  expect(await screen.findByText("This vault is empty")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("a certificate's own secret and key are not shown twice", async () => {
  contents["payments-prod"].push(item(Kind.Secret, "pay", { managed: true }), item(Kind.Key, "pay", { managed: true }), item(Kind.Secret, "orphan", { managed: true }));
  await open("payments-prod");
  await waitFor(() => expect(rows()).toContain("orphan"));
  expect(rows().filter((name) => name === "pay")).toHaveLength(1);
});

test("searching in a vault", async () => {
  const user = await open("payments-prod");
  await waitFor(() => expect(rows()).toHaveLength(5));
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "token");
  await waitFor(() => expect(rows()).toEqual(["api-token", "old-token Disabled"]));
  expect(go.FindItems).toHaveBeenLastCalledWith("payments-prod", "token", { regex: false, caseSensitive: false });

  go.FindItems.mockRejectedValue(trouble(Reason.Other, { message: "missing closing )" }));
  await user.click(screen.getByRole("button", { name: "Regular expression" }));
  expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Find in payments-prod" }));
  expect(await screen.findByText(/Missing closing \)/)).toBeTruthy();
  expect(rows()).toHaveLength(2);

  go.FindItems.mockResolvedValue([]);
  await user.click(screen.getByRole("button", { name: "Match case" }));
  await waitFor(() => expect(go.FindItems).toHaveBeenLastCalledWith("payments-prod", "token", { regex: true, caseSensitive: true }));
  await user.click(await screen.findByRole("button", { name: "Clear search" }));
  await waitFor(() => expect(rows()).toHaveLength(5));
});

test("items that arrive during a search are searched as well", async () => {
  let last!: () => void;
  go.Items.mockImplementation(async (_, kind, next) => {
    if (kind !== Kind.Secret) return { items: null, next: "" };
    if (next === "") return { items: [item(kind, "db-a"), item(kind, "other")], next: "2" };
    await new Promise<void>((resolve) => (last = resolve));
    return { items: [item(kind, "db-b")], next: "" };
  });
  const user = await open("payments-prod");
  go.FindItems.mockResolvedValue(["secret/db-a"]);
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "db");
  await waitFor(() => expect(rows()).toEqual(["db-a"]));
  go.FindItems.mockResolvedValue(["secret/db-a", "secret/db-b"]);
  last();
  await waitFor(() => expect(rows()).toEqual(["db-a", "db-b"]));
});

test("a search is answered while pages keep arriving", async () => {
  let more = true;
  go.Items.mockImplementation(async (_, kind, next) => {
    if (kind !== Kind.Secret) return { items: null, next: "" };
    await new Promise((resolve) => setTimeout(resolve, 20));
    return { items: [item(kind, `db-${next || 0}`)], next: more ? `${Number(next) + 1}` : "" };
  });
  const user = await open("payments-prod");
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "db-1");
  await waitFor(() => expect(go.FindItems).toHaveBeenCalled());
  more = false;
});

test("Escape clears the vault search and leaves the open item alone", async () => {
  const user = await open("payments-prod", "db-password");
  const search = screen.getByRole<HTMLInputElement>("searchbox", { name: "Find a vault" });
  await user.type(search, "web{Escape}");
  expect(search.value).toBe("");
  expect(screen.getByRole("region", { name: "db-password" })).toBeTruthy();
});

test("sorting by a column, and back", async () => {
  contents["payments-prod"] = [item(Kind.Secret, "b", { updated: days(-1) }), item(Kind.Secret, "a", { updated: days(-3) }), item(Kind.Secret, "c", { updated: days(-2) })];
  const user = await open("payments-prod");
  await waitFor(() => expect(rows()).toEqual(["a", "b", "c"]));
  const updated = screen.getByRole("columnheader", { name: "Updated" });
  await user.click(within(updated).getByRole("button"));
  expect(rows()).toEqual(["b", "c", "a"]); // the newest change first
  expect(updated.getAttribute("aria-sort")).toBe("descending");
  await user.click(within(updated).getByRole("button"));
  expect(rows()).toEqual(["a", "c", "b"]);

  within(updated).getByRole("button").blur();
  screen.getByRole("grid").focus();
  await user.tab();
  expect(document.activeElement).toBe(screen.getByRole("button", { name: "Name" }));
  await user.keyboard("{Enter}");
  expect(rows()).toEqual(["a", "b", "c"]);
});

/** pages answers with the first items at once, and with the rest later. */
const pages = (first: string[], rest: string[]) => {
  let arrive!: () => void;
  const made = (names: string[]) => names.map((name) => item(Kind.Secret, name));
  go.Items.mockImplementation(async (_, kind, next) => {
    if (kind !== Kind.Secret) return { items: null, next: "" };
    if (next === "") return { items: made(first), next: "2" };
    await new Promise<void>((resolve) => (arrive = resolve));
    return { items: made(rest), next: "" };
  });
  return () => act(async () => arrive());
};
const many = (prefix: string, n: number) => Array.from({ length: n }, (_, i) => `${prefix}${String(i).padStart(3, "0")}`);
const height = 32;

// What slides away under the pointer gets clicked, and copied.
test("items that arrive do not push away what the user is looking at", async () => {
  const rest = pages(many("m", 100), [...many("a", 10), ...many("z", 10)]);
  const user = await open("payments-prod");
  const grid = screen.getByRole("grid");
  await user.click(await screen.findByRole("row", { name: /^m003/ }));
  await user.unhover(screen.getByRole("row", { name: /^m003/ }));
  await rest();
  await screen.findByRole("button", { name: "All 120" });
  expect(grid.scrollTop).toBe(10 * height);
  expect(screen.getByRole("row", { selected: true }).getAttribute("aria-rowindex")).toBe("15");
});

test("items that arrive leave the row under the pointer there", async () => {
  const rest = pages(many("m", 100), many("a", 10));
  const user = await open("payments-prod");
  await user.hover(await screen.findByRole("row", { name: /^m003/ }));
  await rest();
  await screen.findByRole("button", { name: "All 110" });
  expect(screen.getByRole("grid").scrollTop).toBe(10 * height);
});

test("items that arrive leave the list where it was scrolled to, or at its start", async () => {
  const rest = pages(many("m", 100), many("a", 10));
  await open("payments-prod");
  const grid = screen.getByRole("grid");
  await screen.findByRole("row", { name: /^m003/ });
  grid.scrollTop = 50 * height + 7;
  await rest();
  await screen.findByRole("button", { name: "All 110" });
  expect(grid.scrollTop).toBe(60 * height + 7);
});

test("items that arrive leave the list there even if something further up is selected", async () => {
  const rest = pages(many("m", 100), many("m020-", 10)); // between that and what is in view
  const user = await open("payments-prod");
  const grid = screen.getByRole("grid");
  const row = await screen.findByRole("row", { name: /^m003/ });
  await user.click(row);
  await user.unhover(row);
  grid.scrollTop = 50 * height;
  await rest();
  await screen.findByRole("button", { name: "All 110" });
  expect(grid.scrollTop).toBe(60 * height);
});

test("items that arrive at the start of the list are seen there", async () => {
  const rest = pages(many("m", 100), many("a", 10));
  const user = await open("payments-prod");
  const row = await screen.findByRole("row", { name: /^m003/ });
  await user.hover(row); // on the way to somewhere else
  await user.unhover(row);
  await rest();
  await screen.findByRole("button", { name: "All 110" });
  expect(screen.getByRole("grid").scrollTop).toBe(0);
});

test("a new search, kind or order starts at the top, or at what is selected", async () => {
  contents["payments-prod"] = [...many("m", 100).map((name) => item(Kind.Secret, name)), item(Kind.Key, "signing")];
  const user = await open("payments-prod");
  const grid = screen.getByRole("grid");
  await screen.findByRole("button", { name: "All 101" });
  const down = () => (grid.scrollTop = 50 * height);
  down();
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "m");
  expect(grid.scrollTop).toBe(0);
  down();
  await user.click(screen.getByRole("button", { name: "Secrets 100" }));
  expect(grid.scrollTop).toBe(0);
  down();
  await user.click(screen.getByRole("button", { name: "Name" }));
  expect(grid.scrollTop).toBe(0);
  await user.click(screen.getByRole("row", { name: /^m099/ })); // now the first one
  await user.click(screen.getByRole("button", { name: "Name" }));
  const top = 99 * height - grid.scrollTop;
  expect(top).toBeGreaterThan(0);
  expect(top).toBeLessThanOrEqual(800 - 2 * height); // of the 800 that the table has here

  // The keyboard starts over, too. It went on from m099 before.
  await user.keyboard("{Escape}");
  await user.click(screen.getByRole("button", { name: "Name" }));
  grid.focus();
  await user.keyboard("{ArrowDown}");
  expect(screen.getByRole("row", { selected: true }).getAttribute("aria-rowindex")).toBe("2");
});

test("a large vault stays quick, and the keyboard reaches all of it", async () => {
  contents["payments-prod"] = Array.from({ length: 5000 }, (_, i) => item(Kind.Secret, `secret-${String(i).padStart(4, "0")}`));
  const user = await open("payments-prod");
  await screen.findByRole("button", { name: "All 5,000" });
  expect(rows().length).toBeLessThan(80);
  const grid = screen.getByRole("grid");
  expect(grid.getAttribute("aria-rowcount")).toBe("5001");
  await user.click(screen.getByRole("searchbox", { name: "Find in payments-prod" }));
  await user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}");
  expect(screen.getByRole("row", { selected: true }).textContent).toContain("secret-0002");
  await user.keyboard("{End}");
  expect(await screen.findByRole("region", { name: "secret-4999" })).toBeTruthy();
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("region", { name: "secret-4999" })).toBeNull();
});

// Holding an arrow key down must not send Azure a request for every row.
test("details are only loaded for items that stay selected", async () => {
  const user = await open("payments-prod");
  await waitFor(() => expect(rows()).toHaveLength(5));
  await user.click(screen.getByRole("searchbox", { name: "Find in payments-prod" }));
  await user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}");
  await later(1000);
  expect(go.Versions.mock.calls).toEqual([["payments-prod", Kind.Secret, "old-token"]]);
});

test("refreshing drops what is under way and keeps the list until the new one is there", async () => {
  const user = await open("payments-prod");
  await waitFor(() => expect(rows()).toHaveLength(5));
  let answer!: () => void;
  go.Items.mockImplementation(async (_, kind) => {
    if (kind === Kind.Secret) await new Promise<void>((resolve) => (answer = resolve));
    return { items: kind === Kind.Secret ? [item(kind, "new")] : null, next: "" };
  });
  await user.click(screen.getByRole("button", { name: "Refresh" }));
  await waitFor(() => expect(rows()).toEqual(["api-token", "db-password", "old-token Disabled"]));
  await user.keyboard("{F5}");
  expect(cancelled.filter((c) => c === "Items")).toHaveLength(1);
  answer();
  await waitFor(() => expect(rows()).toEqual(["new"]));
});

// A lost focus leaves people without a mouse at the start of the window.
test("closing something hands the keyboard on", async () => {
  const user = await open("payments-prod", "db-password");
  const grid = screen.getByRole("grid");
  await user.click(await screen.findByRole("button", { name: "Close details" }));
  expect(document.activeElement).toBe(grid);
  await user.keyboard("{ArrowDown}"); // goes on from there: after db-password comes old-token
  const details = await screen.findByRole("region", { name: "old-token" });
  within(details).getByRole("button", { name: "Show value" }).focus();
  await user.keyboard("{Escape}");
  expect(document.activeElement).toBe(grid);

  const search = screen.getByRole("searchbox", { name: "Find in payments-prod" });
  await user.click(screen.getByRole("row", { name: /^db-password/ }));
  search.focus();
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("region", { name: "db-password" })).toBeNull();
  expect(document.activeElement).toBe(search); // nothing was lost here

  await user.click(screen.getByRole("button", { name: "Copy db-password" }));
  for (const button of ["Clear now", "Dismiss"]) {
    go.Copy.mockResolvedValue(0); // the next one stays
    const clear = await screen.findByRole("button", { name: button });
    grid.focus();
    clear.focus();
    await user.keyboard("{Enter}");
    await waitFor(() => expect(screen.queryByRole("button", { name: button })).toBeNull());
    expect(document.activeElement, button).toBe(grid);
    await user.click(screen.getByRole("button", { name: "Copy db-password" }));
  }
  // But it does not take the keyboard from what the user has turned to since.
  await user.click(await screen.findByRole("button", { name: "Dismiss" }));
  go.Copy.mockResolvedValue(30);
  await user.click(screen.getByRole("button", { name: "Copy db-password" }));
  (await screen.findByRole("button", { name: "Clear now" })).focus();
  search.focus();
  await later(31_000);
  expect(screen.queryByRole("button", { name: "Clear now" })).toBeNull();
  expect(document.activeElement).toBe(search);

  await user.keyboard("{Control>}w{/Control}");
  expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Find a vault" }));
});

test("closing a tab goes to its neighbour and stops its calls", async () => {
  const user = await open("payments-prod");
  go.Items.mockReturnValue(new Promise(() => {}));
  await user.click(screen.getByRole("button", { name: "web-prod" }));
  expect(await screen.findByRole("tab", { name: "web-prod", selected: true })).toBeTruthy();
  await user.keyboard("{Control>}w{/Control}");
  expect(screen.getByRole("tab", { name: "payments-prod", selected: true })).toBeTruthy();
  expect(cancelled.filter((c) => c === "Items")).toHaveLength(3);
  await user.click(screen.getByRole("button", { name: "Close payments-prod" }));
  expect(screen.queryByRole("tab")).toBeNull();
});

test("a vault in another tenant names it and offers the way in", async () => {
  go.Items.mockRejectedValue(trouble(Reason.WrongTenant, { tenant: fabrikam, signIn: "shared" }));
  const user = await open("web-prod");
  expect(await screen.findByText("This vault belongs to Fabrikam (fabrikam.com)")).toBeTruthy();
  go.SignIn.mockResolvedValue(next(ada));
  await user.click(screen.getByRole("button", { name: "Sign in there" }));
  expect(go.SignIn).toHaveBeenCalledExactlyOnceWith("shared");
});

test("a vault whose subscription is unknown still shows up", async () => {
  const unknown = "00000000-0000-0000-0000-000000000004";
  go.Vaults.mockResolvedValue([vault("shared", unknown), { ...vault("web-prod", "Production"), subscriptionId: "5" }]);
  start();
  await screen.findByRole("button", { name: "shared" });
  expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual(["Production", unknown]);
});
