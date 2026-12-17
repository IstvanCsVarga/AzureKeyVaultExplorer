import { act, screen, waitFor } from "@testing-library/react";
import { expect, test } from "vitest";
import { Kind, Reason } from "./api";
import { cancelled, contents, go, item, trouble } from "./test/go";
import { open } from "./test/setup";

const save = () => screen.findByRole("button", { name: "Save secrets to a file" });
const ready = () => waitFor(async () => expect((await save()).getAttribute("aria-disabled")).toBe("false"));
const said = (text: RegExp) => waitFor(() => expect(screen.getAllByRole("status").map((s) => s.textContent).join(" ")).toMatch(text));

test("the secrets in the list are saved, and nothing else", async () => {
  contents["payments-prod"] = [item(Kind.Secret, "db-password"), item(Kind.Secret, "db-user"), item(Kind.Secret, "api-token"), item(Kind.Key, "db-key"), item(Kind.Secret, "db-lost", { managed: true })];
  const user = await open("payments-prod");
  await ready();
  await user.click(await save());
  expect(go.ExportSecrets.mock.lastCall).toEqual(["payments-prod", ["api-token", "db-password", "db-user"]]);
  await said(/3 secrets were saved in payments-prod\.csv\. Anyone who can open that file can read them, so delete it when you are done\./);
  // A search chooses some of them.
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "db");
  await waitFor(() => expect(screen.queryByRole("row", { name: /^api-token/ })).toBeNull());
  await user.click(await save());
  expect(go.ExportSecrets.mock.lastCall).toEqual(["payments-prod", ["db-password", "db-user"]]);
});

test("people hear what is not in the file, and what Excel would do with it", async () => {
  const user = await open("payments-prod");
  await ready();
  go.ExportSecrets.mockResolvedValueOnce({ file: "x.csv", saved: 1, left: ["old", "off"], formulas: 2, refused: "" });
  await user.click(await save());
  await said(/1 secret was saved in x\.csv\. Anyone who can open that file can read it,/);
  await said(/Not in it: old, off\./);
  await said(/Excel would take 2 values for formulas and run them, so open it in a text editor\./);
});

test("people hear that Strongroom could not import the file", async () => {
  const user = await open("payments-prod");
  await ready();
  go.ExportSecrets.mockResolvedValueOnce({ file: "x.csv", saved: 2, left: null, formulas: 0, refused: "line 3: there is no value" });
  await user.click(await save());
  await said(/Strongroom could not import this file as it is: line 3: there is no value\./);
});

test("one at a time, and a no changes nothing", async () => {
  const user = await open("payments-prod");
  await ready();
  let answer!: (saved: null) => void;
  go.ExportSecrets.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)) as never);
  await user.click(await save());
  expect((await save()).getAttribute("aria-disabled")).toBe("true");
  await user.click(await save());
  expect(go.ExportSecrets).toHaveBeenCalledOnce();
  await act(async () => answer(null));
  await ready();
  expect(screen.queryByText(/saved in/)).toBeNull();
});

test("a file that could not be saved", async () => {
  const user = await open("payments-prod");
  await ready();
  go.ExportSecrets.mockRejectedValueOnce(trouble(Reason.Other, { message: "the disk is full" }));
  await user.click(await save());
  expect((await screen.findByRole("alert")).textContent).toContain("The disk is full");
  await ready();
});

// A file with only some of the secrets would look like all of them.
test("nothing is saved from a list that is not complete", async () => {
  const items = go.Items.getMockImplementation()!;
  go.Items.mockImplementation(async (vault, kind, next) => {
    if (kind !== Kind.Secret) return items(vault, kind, next);
    if (!next) return { items: [item(Kind.Secret, "a")], next: "2" };
    throw trouble(Reason.Throttled);
  });
  const user = await open("payments-prod");
  await screen.findByRole("row", { name: /^a / });
  await screen.findByText(/incomplete/);
  await user.click(await save());
  expect(go.ExportSecrets).not.toHaveBeenCalled();
});

test("nothing is saved while the list still grows", async () => {
  const items = go.Items.getMockImplementation()!;
  let rest!: () => void;
  go.Items.mockImplementation(async (vault, kind, next) => {
    if (kind !== Kind.Secret) return items(vault, kind, next);
    if (!next) return { items: [item(Kind.Secret, "a")], next: "2" };
    await new Promise<void>((resolve) => (rest = resolve));
    return { items: [item(Kind.Secret, "b")], next: "" };
  });
  const user = await open("payments-prod");
  await screen.findByRole("row", { name: /^a / });
  await user.click(await save());
  expect(go.ExportSecrets).not.toHaveBeenCalled();
  await act(async () => rest());
  await ready();
  await user.click(await save());
  expect(go.ExportSecrets.mock.lastCall).toEqual(["payments-prod", ["a", "b"]]);
});

// The list still shows what the last search has found.
test("nothing is saved while a search is under way or after it failed", async () => {
  const user = await open("payments-prod");
  await ready();
  let fail!: (e: unknown) => void;
  go.FindItems.mockImplementation(() => new Promise((_, reject) => (fail = reject)) as never);
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "d");
  await waitFor(() => expect(go.FindItems).toHaveBeenCalled());
  await user.click(await save());
  expect(go.ExportSecrets).not.toHaveBeenCalled();
  await act(async () => fail(trouble(Reason.Other, { message: "the search is broken" })));
  await screen.findByText(/The search is broken/);
  await user.click(await save());
  expect(go.ExportSecrets).not.toHaveBeenCalled();
});

test("closing the vault gives up", async () => {
  const user = await open("payments-prod");
  await ready();
  go.ExportSecrets.mockImplementationOnce(() => new Promise(() => {}) as never);
  await user.click(await save());
  await user.click(screen.getByRole("tab", { name: "payments-prod" }));
  await user.keyboard("{Delete}");
  await waitFor(() => expect(cancelled).toContain("ExportSecrets"));
});
