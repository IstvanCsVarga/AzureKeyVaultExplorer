import { act, screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { Kind, Reason } from "./api";
import { cancelled, contents, go, item, trouble } from "./test/go";
import { later, open, start } from "./test/setup";

const rows = () => screen.queryAllByRole("row").slice(1).map((r) => within(r).getAllByRole("gridcell")[0].textContent!.trim());
const remove = () => screen.findByRole("button", { name: "Delete secret" });
const box = () => within(screen.getByRole("dialog"));
const closed = () => waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
const bin = async (user: ReturnType<typeof start>) => {
  await user.click(await screen.findByRole("button", { name: "Deleted secrets" }));
  await box().findByText("old-login");
};

test("a deleted secret leaves the list, and the window says how to get it back", async () => {
  const user = await open("payments-prod", "db-password");
  const reads = go.Items.mock.calls.length;
  let answer!: (yes: boolean) => void;
  go.DeleteSecret.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)));
  await user.click(await remove());
  await user.click(screen.getByRole("button", { name: "Asking Azure…" })); // once is enough
  expect(go.DeleteSecret).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password");
  go.Items.mockImplementation(() => new Promise(() => {})); // it does not take the whole list to see that
  await act(async () => answer(true));
  expect(rows()).not.toContain("db-password");
  expect(rows()).toHaveLength(4);
  expect(screen.queryByRole("region", { name: "db-password" })).toBeNull();
  expect(go.Items.mock.calls.length).toBeGreaterThan(reads);
  const notice = screen.getByText("db-password was deleted.", { exact: false }).closest("p")!;
  expect(notice.closest("[role=status]")).toBeTruthy();
  await user.click(within(notice).getByRole("button", { name: "Deleted secrets" }));
  expect(screen.getByRole("dialog", { name: "Deleted secrets in payments-prod" })).toBeTruthy();
  await user.click(box().getByRole("button", { name: "Close" }));
  await user.click(screen.getByRole("row", { name: /^api-token/ }));
  expect(screen.queryByText(/was deleted/)).toBeNull();
});

// Its address is still what the window was asked for.
test("a secret that was opened by its address is not missed once it is deleted", async () => {
  const user = start();
  await screen.findByRole("button", { name: "payments-prod" });
  await user.click(screen.getByRole("searchbox", { name: "Find a vault" }));
  await user.paste("https://payments-prod.vault.azure.net/secrets/db-password");
  await user.keyboard("{Enter}");
  await user.click(await remove());
  await screen.findByText(/was deleted/);
  await waitFor(() => expect(rows()).toHaveLength(4));
  expect(screen.queryByText(/There is no secret/)).toBeNull();
});

test("deleting a secret does not open another one", async () => {
  const user = await open("payments-prod", "api-token");
  const search = screen.getByRole("searchbox", { name: "Find a vault" });
  await user.click(search);
  await user.paste("https://payments-prod.vault.azure.net/secrets/db-password");
  await user.keyboard("{Enter}");
  await screen.findByRole("region", { name: "db-password" });
  await user.click(await remove());
  await screen.findByText(/db-password was deleted/);
  expect(screen.queryByRole("region")).toBeNull();
});

test("nothing is gone after a no", async () => {
  const user = await open("payments-prod", "db-password");
  go.DeleteSecret.mockResolvedValueOnce(false);
  await user.click(await remove());
  expect(await remove()).toBeTruthy();
  expect(rows()).toHaveLength(5);
  expect(screen.queryByText(/was deleted/)).toBeNull();
});

test("people hear why a secret cannot be deleted, next to it", async () => {
  const user = await open("payments-prod", "db-password");
  const details = () => within(screen.getByRole("region", { name: "db-password" }));
  for (const [reason, text] of [
    [Reason.NoRole, /Key Vault Secrets Officer/],
    [Reason.NoPolicy, /the permission Delete/],
    [Reason.Unsure, /The secret may be gone/],
    [Reason.Other, /azure says other/i],
  ] as const) {
    go.DeleteSecret.mockRejectedValueOnce(trouble(reason));
    await user.click(await remove());
    expect((await details().findByRole("alert")).textContent).toMatch(text);
    expect(rows()).toHaveLength(5);
  }
  // It is about this one, and about now.
  await user.click(screen.getByRole("row", { name: /^api-token/ }));
  expect(within(screen.getByRole("region", { name: "api-token" })).queryByRole("alert")).toBeNull();
  await user.click(screen.getByRole("row", { name: /^db-password/ }));
  await user.click(await remove());
  await waitFor(() => expect(rows()).toHaveLength(4));
  expect(screen.queryByRole("alert")).toBeNull();
});

// It can have worked all the same.
test("a deletion without a clear answer has the vault read again", async () => {
  const user = await open("payments-prod", "db-password");
  go.DeleteSecret.mockImplementationOnce(async (vault) => {
    contents[vault] = contents[vault].filter((i) => i.name !== "db-password");
    throw trouble(Reason.Unsure);
  });
  await user.click(await remove());
  await waitFor(() => expect(rows()).not.toContain("db-password"));
});

test("only secrets can be deleted, and not those of certificates", async () => {
  contents["payments-prod"] = [item(Kind.Key, "signing"), item(Kind.Certificate, "pay"), item(Kind.Secret, "lost", { managed: true })];
  const user = await open("payments-prod");
  for (const name of ["signing", "pay", "lost"]) {
    await user.click(await screen.findByRole("row", { name: new RegExp(`^${name}`) }));
    await screen.findByRole("region", { name });
    await later(300);
    expect(screen.queryByRole("button", { name: "Delete secret" }), name).toBeNull();
  }
});

test("a deleted secret is brought back, and opened", async () => {
  const user = await open("payments-prod");
  await user.type(await screen.findByRole("searchbox", { name: "Find in payments-prod" }), "sign");
  await bin(user);
  const [first, second] = box().getAllByRole("listitem");
  expect(first.textContent).toMatch(/old-login.*Deleted 3 days ago, gone for good on /);
  expect(second.textContent).toMatch(/older-login.*Deleted 3 months ago/);
  expect(second.textContent).not.toMatch(/for good/);
  let answer!: () => void;
  const real = go.RecoverSecret.getMockImplementation()!;
  go.RecoverSecret.mockImplementationOnce((...args) => new Promise((resolve) => (answer = () => resolve(real(...args)))) as never);
  await user.click(within(first).getByRole("button", { name: "Bring old-login back" }));
  await user.click(within(second).getByRole("button", { name: "Bring older-login back" })); // one at a time
  expect(go.RecoverSecret).toHaveBeenCalledExactlyOnceWith("payments-prod", "old-login");
  expect(box().getByRole("status").textContent).toBe("Bringing old-login back…");
  await act(async () => answer());
  await closed();
  expect(await screen.findByRole("region", { name: "old-login" })).toBeTruthy();
  expect(rows()).toHaveLength(6);
  expect(screen.getByText("old-login is back.").closest("[role=status]")).toBeTruthy();
  await user.click(screen.getByRole("row", { name: /^api-token/ }));
  expect(screen.queryByText("old-login is back.")).toBeNull();
});

test("after a no the deleted secrets stay where they are", async () => {
  const user = await open("payments-prod");
  await bin(user);
  go.RecoverSecret.mockResolvedValueOnce(false);
  await user.click(box().getByRole("button", { name: "Bring old-login back" }));
  await waitFor(() => expect(box().getByRole("status").textContent).toBe(""));
  go.RecoverSecret.mockRejectedValueOnce(trouble(Reason.NotFound));
  await user.click(box().getByRole("button", { name: "Bring old-login back" }));
  expect((await box().findByRole("alert")).textContent).toMatch(/may have brought it back/);
  go.RecoverSecret.mockRejectedValueOnce(trouble(Reason.NoPolicy));
  await user.click(box().getByRole("button", { name: "Bring old-login back" }));
  expect((await box().findByRole("alert")).textContent).toMatch(/the permission Recover/);
});

test("closing the deleted secrets gives up, and looks at what has come of it", async () => {
  const user = await open("payments-prod");
  await bin(user);
  go.RecoverSecret.mockImplementationOnce(() => new Promise(() => {}));
  await user.click(box().getByRole("button", { name: "Bring old-login back" }));
  const reads = go.Items.mock.calls.length;
  await user.click(box().getByRole("button", { name: "Close" }));
  await closed();
  expect(cancelled).toContain("RecoverSecret");
  expect(go.Items.mock.calls.length).toBeGreaterThan(reads);
});

test("no deleted secrets, or none that can be listed", async () => {
  const user = await open("payments-prod");
  go.DeletedSecrets.mockResolvedValueOnce([]);
  await user.click(await screen.findByRole("button", { name: "Deleted secrets" }));
  expect(await box().findByText(/There are none/)).toBeTruthy();
  await user.click(box().getByRole("button", { name: "Close" }));
  go.DeletedSecrets.mockRejectedValueOnce(trouble(Reason.NoRole));
  await user.click(screen.getByRole("button", { name: "Deleted secrets" }));
  await user.click(await box().findByRole("button", { name: "Try again" }));
  expect(await box().findByText("old-login")).toBeTruthy();
});

test("a new secret with the name of a deleted one says where that is", async () => {
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "New secret" }));
  await user.type(box().getByLabelText("Name"), "old-login");
  await user.type(box().getByLabelText("Value"), "x");
  go.SaveSecret.mockRejectedValueOnce(trouble(Reason.Deleted));
  await user.click(box().getByRole("button", { name: "Create" }));
  expect((await box().findByRole("alert")).textContent).toMatch(/A deleted secret has this name.*Deleted secrets/);
});
