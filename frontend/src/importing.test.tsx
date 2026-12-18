import { act, screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { Kind, Reason, type Item } from "./api";
import { cancelled, contents, go, trouble } from "./test/go";
import { open } from "./test/setup";

const rows = () => screen.queryAllByRole("row").slice(1).map((r) => within(r).getAllByRole("gridcell")[0].textContent!.trim());
const box = () => within(screen.getByRole("dialog", { name: "Import secrets into payments-prod" }));
const choose = () => box().getByRole("button", { name: "Choose a file…" });

async function start() {
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "New secret" }));
  await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Import many from a file" }));
  return user;
}

test("secrets from a file are in the list afterwards", async () => {
  const user = await start();
  expect(screen.getAllByRole("dialog")).toHaveLength(1);
  let answer!: () => void;
  const real = go.ImportSecrets.getMockImplementation()!;
  go.ImportSecrets.mockImplementationOnce((vault) => new Promise((resolve) => (answer = () => resolve(real(vault)))) as never);
  await user.click(choose());
  await user.click(choose()); // once is enough
  expect(go.ImportSecrets).toHaveBeenCalledExactlyOnceWith("payments-prod");
  expect(box().getByRole("status").textContent).toBe("Importing…");
  await act(async () => answer());
  expect(box().getByRole("status").textContent).toMatch(/2 secrets were created.*The file still has all the values/);
  expect(box().queryByRole("button", { name: "Choose a file…" })).toBeNull();
  expect(document.activeElement).toBe(box().getByRole("button", { name: "Done" }));
  await waitFor(() => expect(rows()).toEqual(expect.arrayContaining(["smtp-login", "smtp-password"])));
  await user.click(box().getByRole("button", { name: "Done" }));
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("people hear what was left as it is, and where an import has stopped", async () => {
  const user = await start();
  go.ImportSecrets.mockResolvedValueOnce({ created: ["a"], skipped: ["db-password"], deleted: ["old", "older"], rest: [], failed: "c", problem: trouble(Reason.Unsure).cause as never });
  await user.click(choose());
  const said = (await box().findByText("1 secret was created before it stopped at c.")).closest("[role=status]")!.textContent;
  expect(said).toMatch(/1 was there already and stays as it is: db-password\./);
  expect(said).toMatch(/2 were left out, because deleted secrets have their names: old, older\./);
  expect(box().getByRole("alert").textContent).toMatch(/may have been created/);
  // From here they can go on.
  await user.click(choose());
  expect(await box().findByText("2 secrets were created.")).toBeTruthy();
  expect(box().queryByRole("alert")).toBeNull();
});

test("nobody hears that nothing was created if that is not certain", async () => {
  const user = await start();
  go.ImportSecrets.mockResolvedValueOnce({ created: [], skipped: [], deleted: [], rest: [], failed: "a", problem: trouble(Reason.Unsure).cause as never });
  await user.click(choose());
  expect(await box().findByText("It stopped at a.")).toBeTruthy();
  expect(box().queryByText(/No secrets were created/)).toBeNull();
});

test("nothing new in the file", async () => {
  const user = await start();
  go.ImportSecrets.mockResolvedValueOnce({ created: [], skipped: ["a", "b"], deleted: [], rest: [], failed: "", problem: null });
  await user.click(choose());
  expect(await box().findByText(/No secrets were created/)).toBeTruthy();
  expect(box().getByText(/2 were there already and stay as they are: a, b/)).toBeTruthy();
});

test("a file that is no use, and no file", async () => {
  const user = await start();
  go.ImportSecrets.mockRejectedValueOnce(trouble(Reason.Other, { message: "line 3: there is no value" }));
  await user.click(choose());
  expect((await box().findByRole("alert")).textContent).toContain("Line 3: there is no value");
  go.ImportSecrets.mockResolvedValueOnce(null);
  await user.click(choose());
  await waitFor(() => expect(box().queryByRole("alert")).toBeNull());
  expect(box().getByRole("status").textContent).toBe("");
  expect(choose()).toBeTruthy();
});

test("closing the window in the middle stops the import, and has the vault read again", async () => {
  const user = await start();
  go.ImportSecrets.mockImplementationOnce(() => new Promise(() => {}));
  await user.click(choose());
  contents["payments-prod"] = [{ ...contents["payments-prod"][0], kind: Kind.Secret, name: "half-way" } as Item];
  await user.click(box().getByRole("button", { name: "Cancel" }));
  expect(cancelled).toContain("ImportSecrets");
  await waitFor(() => expect(rows()).toContain("half-way"));
});
