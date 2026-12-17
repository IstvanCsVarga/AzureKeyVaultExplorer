import { screen, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { Reason } from "./api";
import { go, nobody, trouble } from "./test/go";
import { later, start } from "./test/setup";

const settings = { theme: "system", clipboardSeconds: 30, pins: [], updates: "tell", version: "2.0.0", demo: false, notice: "" };
const hour = 60 * 60 * 1000;
const problem = trouble(Reason.Other, { message: "the signature does not match" }).cause as NonNullable<Awaited<ReturnType<typeof go.Update>>["problem"]>;

test("a newer version is announced, also to those who cannot sign in", async () => {
  go.Start.mockResolvedValue(nobody);
  go.Update.mockResolvedValue({ version: "2.1.0", problem: null });
  const user = start();
  expect((await screen.findByText(/2\.1\.0/)).textContent).toContain("Strongroom 2.1.0 is out");
  await user.click(screen.getByRole("button", { name: "What is new" }));
  expect(go.ShowUpdate).toHaveBeenCalledOnce();

  await user.click(screen.getByRole("button", { name: "Dismiss" }));
  expect(screen.queryByText(/2\.1\.0/)).toBeNull();
});

test("without a newer version, or an answer, nobody is bothered", async () => {
  go.Update.mockResolvedValue({ version: "", problem });
  start();
  await screen.findByRole("button", { name: "payments-prod" });
  await later(10);
  expect(go.Update).toHaveBeenCalledOnce();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(document.querySelector(".notice")).toBeNull();
});

// People leave it open for weeks. Go decides whether that takes a request.
test("a window that stays open hears of a new version", async () => {
  const user = start();
  await screen.findByRole("button", { name: "payments-prod" });
  go.Update.mockResolvedValue({ version: "2.1.0", problem: null });
  await later(hour);
  await screen.findByText(/2\.1\.0 is out/);
  await user.click(screen.getByRole("button", { name: "Dismiss" }));
  await later(3 * hour);
  expect(screen.queryByText(/2\.1\.0 is out/)).toBeNull(); // once is enough
  go.Update.mockResolvedValue({ version: "2.1.1", problem: null });
  await later(hour);
  await screen.findByText(/2\.1\.1 is out/);
});

test("the settings say what is known about new versions", async () => {
  const user = start();
  await user.click(await screen.findByRole("button", { name: "Settings" }));
  const dialog = within(await screen.findByRole("dialog", { name: "Settings" }));
  await user.click(dialog.getByRole("button", { name: "Look now" }));
  expect(await dialog.findByText("This is the newest version.")).toBeTruthy();

  go.LookForUpdate.mockResolvedValue({ version: "", problem });
  await user.click(dialog.getByRole("button", { name: "Look now" }));
  expect((await dialog.findByRole("alert")).textContent).toContain("The signature does not match");

  go.LookForUpdate.mockResolvedValue({ version: "2.1.0", problem: null });
  await user.click(dialog.getByRole("button", { name: "Look now" }));
  expect(await dialog.findByText(/2\.1\.0 is out/)).toBeTruthy();
  expect(dialog.queryByRole("alert")).toBeNull();
  await user.click(dialog.getByRole("button", { name: "What is new" }));
  expect(go.ShowUpdate).toHaveBeenCalledOnce();
});

test("nobody has to be told", async () => {
  const user = start();
  await user.click(await screen.findByRole("button", { name: "Settings" }));
  const select = await screen.findByRole<HTMLSelectElement>("combobox", { name: "New versions" });
  expect(select.selectedOptions[0].textContent).toBe("Tell me");
  go.Settings.mockResolvedValue({ ...settings, updates: "off" });
  const asked = go.Update.mock.calls.length;
  await user.selectOptions(select, "Never look for them");
  expect(go.SetUpdates).toHaveBeenCalledExactlyOnceWith("off");
  await later(10);
  expect(go.Update.mock.calls.length).toBe(asked + 1); // Go says that there is none
});
