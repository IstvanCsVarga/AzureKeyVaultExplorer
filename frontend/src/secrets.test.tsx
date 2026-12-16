import { act, createEvent, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { Kind, Reason } from "./api";
import { contents, days, go, item, trouble } from "./test/go";
import { later, open, start } from "./test/setup";

const shown = () => document.body.innerHTML.includes("value of");
const status = () => screen.getByRole("status").textContent;

test("copying a secret never brings it into the window", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  expect(go.Copy).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password", "", "");
  await waitFor(() => expect(status()).toBe("db-password from payments-prod is on the clipboard."));
  await user.keyboard("{Control>}{Shift>}c{/Shift}{/Control}");
  expect(go.Copy).toHaveBeenCalledTimes(2);
  await user.click(within(screen.getByRole("row", { name: /^api-token/ })).getByRole("button", { name: "Copy api-token" }));
  expect(go.Copy).toHaveBeenLastCalledWith("payments-prod", "api-token", "", "");
  expect(screen.getByRole("region", { name: "db-password" })).toBeTruthy(); // and it is still the one selected
  expect(go.Reveal).not.toHaveBeenCalled();
});

test("a secret is hidden until somebody asks, and again after 30 seconds", async () => {
  const user = await open("payments-prod", "db-password");
  expect(await screen.findByRole("button", { name: "Show value" })).toBeTruthy();
  expect(go.Reveal).not.toHaveBeenCalled();
  await user.click(screen.getByRole("button", { name: "Show value" }));
  expect(await screen.findByText("value of db-password")).toBeTruthy();
  await later(28_000);
  expect(shown()).toBe(true);
  await later(3000);
  expect(shown()).toBe(false);
});

test("copying something else by hand is left to the browser once the value is hidden", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  await screen.findByText("value of db-password");
  await user.click(screen.getByRole("button", { name: "Hide value" }));
  getSelection()!.selectAllChildren(document.body);
  const copy = createEvent.copy(document.body);
  fireEvent(document.body, copy);
  expect(copy.defaultPrevented).toBe(false);
  expect(go.Copy).not.toHaveBeenCalled();
});

test("a shown secret is gone as soon as the user turns to something else", async () => {
  const user = await open("payments-prod", "db-password");
  const show = async () => {
    await user.click(await screen.findByRole("button", { name: "Show value" }));
    await waitFor(() => expect(shown()).toBe(true));
  };
  await show();
  await user.click(screen.getByRole("button", { name: "Hide value" }));
  expect(shown()).toBe(false);

  await show();
  await user.click(screen.getByRole("row", { name: /^api-token/ }));
  expect(shown()).toBe(false);

  await show();
  await user.click(screen.getByRole("button", { name: "web-prod" }));
  expect(shown()).toBe(false);
  await user.click(screen.getByRole("tab", { name: "payments-prod" }));
  expect(shown()).toBe(false);

  await show();
  vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  expect(shown()).toBe(false);
  vi.restoreAllMocks();
});

test("a value that arrives too late is not shown", async () => {
  let arrive!: (value: string) => void;
  go.Reveal.mockImplementation(() => new Promise((resolve) => (arrive = resolve)));
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  await user.click(screen.getByRole("row", { name: /^api-token/ }));
  await act(async () => arrive("value of db-password"));
  expect(shown()).toBe(false);

  // Somebody came by, and the window was hidden just in time.
  await user.click(screen.getByRole("row", { name: /^db-password/ }));
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  const hidden = vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  hidden.mockReturnValue(false);
  await act(async () => arrive("value of db-password"));
  expect(shown()).toBe(false);
  vi.restoreAllMocks();
});

// The browser would put it there unmarked and for good. It asks the element
// where the selection starts, and that can be outside of the value.
test("copying a shown secret by hand goes through the app", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  const value = await screen.findByText("value of db-password");
  const name = screen.getByRole("heading", { name: "db-password" });
  const link = screen.getByText(/vault\.azure\.net/);
  const copies = (how: "copy" | "cut") => {
    const at = getSelection()!.anchorNode ?? document.body;
    const e = createEvent[how](at);
    fireEvent(at, e);
    return e.defaultPrevented;
  };
  const [text, title, address] = [value, name, link].map((e) => e.firstChild!);
  for (const [select, part] of [
    [() => getSelection()!.setBaseAndExtent(text, 0, text, 20), ""],
    [() => getSelection()!.setBaseAndExtent(text, 12, text, 20), "password"],
    [() => getSelection()!.setBaseAndExtent(text, 20, text, 12), "password"], // dragged to the left
    [() => getSelection()!.setBaseAndExtent(title, 3, text, 5), "value"],
    [() => getSelection()!.setBaseAndExtent(text, 12, address, 7), "password"],
    [() => getSelection()!.setBaseAndExtent(title, 0, address, 7), ""],
    [() => getSelection()!.selectAllChildren(document.body), ""],
    [() => (getSelection()!.removeAllRanges(), value.focus()), ""], // there with the keyboard
  ] as const) {
    select();
    for (const how of ["copy", "cut"] as const) {
      go.Copy.mockClear();
      expect(copies(how), `${select}`).toBe(true);
      expect(go.Copy, `${select}`).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password", "", part);
    }
  }
  // The rest is no secret.
  go.Copy.mockClear();
  value.blur();
  for (const select of [
    () => getSelection()!.selectAllChildren(name),
    () => getSelection()!.setBaseAndExtent(title, 0, value, 0), // what three clicks on the name select
    () => getSelection()!.selectAllChildren(link),
    () => getSelection()!.removeAllRanges(),
  ]) {
    select();
    expect(copies("copy"), `${select}`).toBe(false);
  }
  expect(go.Copy).not.toHaveBeenCalled();
  // macOS offers to search the web for a selected text, or to translate it.
  const menu = createEvent.contextMenu(value);
  fireEvent(value, menu);
  expect(menu.defaultPrevented).toBe(true);
});

test("copying a part is called that", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  const value = await screen.findByText("value of db-password");
  getSelection()!.setBaseAndExtent(value.firstChild!, 12, value.firstChild!, 20);
  fireEvent.copy(value);
  await waitFor(() => expect(status()).toBe("db-password from payments-prod (only a part) is on the clipboard."));
});

test("the clipboard's countdown, and clearing it early", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  expect(await screen.findByText(/30 s/)).toBeTruthy();
  await later(10_000);
  expect(screen.getByText(/20 s/)).toBeTruthy();
  go.ClearClipboard.mockRejectedValueOnce(trouble(Reason.Other, { message: "another app is using the clipboard" }));
  await user.click(screen.getByRole("button", { name: "Clear now" }));
  expect(await screen.findByText(/Another app is using the clipboard/)).toBeTruthy();
  expect(status()).toMatch(/db-password from payments-prod is still on the clipboard/);
  await user.click(screen.getByRole("button", { name: "Clear now" }));
  await waitFor(() => expect(status()).not.toMatch(/db-password/));

  await user.click(screen.getByRole("button", { name: "Copy value" }));
  await waitFor(() => expect(status()).toMatch(/db-password/));
  await later(31_000);
  expect(status()).not.toMatch(/db-password/);
});

test("a copy that is never cleared says so", async () => {
  go.Copy.mockResolvedValue(0);
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  await waitFor(() => expect(status()).toMatch(/stays .* until you copy something else/));
  expect(screen.queryByRole("button", { name: "Clear now" })).toBeNull();
  await later(3600_000);
  expect(status()).toMatch(/db-password/);
});

test("only the last of several copies is reported", async () => {
  const answers: ((e?: Error) => void)[] = [];
  go.Copy.mockImplementation(() => new Promise((resolve, reject) => answers.push((e) => (e ? reject(e) : resolve(30)))));
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  await user.click(screen.getByRole("button", { name: "Copy api-token" }));
  await act(async () => answers[1]());
  expect(status()).toMatch(/api-token from payments-prod is on the clipboard/);
  await act(async () => answers[0](trouble(Reason.Other)));
  expect(status()).toMatch(/api-token from payments-prod is on the clipboard/);
  expect(screen.queryByRole("alert")).toBeNull();

  // The first one worked just before the second one was asked for, and that fails.
  await user.click(screen.getByRole("button", { name: "Copy value" }));
  await user.click(screen.getByRole("button", { name: "Copy old-token" }));
  await act(async () => answers[2]());
  expect(status()).toBe("Copying old-token… db-password from payments-prod is still on the clipboard.");
  await act(async () => answers[3](trouble(Reason.Disabled)));
  expect(status()).toBe("db-password from payments-prod is still on the clipboard.");

  // Both worked, and the first answer got held up on its way here.
  await user.click(screen.getByRole("button", { name: "Copy value" }));
  await user.click(screen.getByRole("button", { name: "Copy api-token" }));
  await act(async () => answers[5]());
  await act(async () => answers[4]());
  expect(status()).toMatch(/api-token from payments-prod is on the clipboard/);
});

test("a copy that fails leaves the earlier one, and the bar says so", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  await screen.findByText(/30 s/);
  go.Copy.mockRejectedValueOnce(trouble(Reason.Disabled));
  await user.click(screen.getByRole("button", { name: "Copy old-token" }));
  expect(await screen.findByText("This version is disabled")).toBeTruthy();
  expect(status()).toBe("db-password from payments-prod is still on the clipboard.");
  await later(5000);
  expect(screen.getByText(/2[45] s/)).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Dismiss" }));
  expect(screen.queryByText("This version is disabled")).toBeNull();
  expect(status()).toBe("db-password from payments-prod is on the clipboard.");
  await user.click(screen.getByRole("button", { name: "Clear now" }));
  expect(go.ClearClipboard).toHaveBeenCalledOnce();
  await waitFor(() => expect(status()).toBe(""));
});

test("a copy that fails does not look like one that worked", async () => {
  go.Copy.mockRejectedValue(trouble(Reason.Disabled));
  const user = await open("payments-prod", "old-token");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  expect(await screen.findByText("This version is disabled")).toBeTruthy();
  expect(status()).not.toMatch(/on the clipboard/);
});

test("an older version is shown and copied when it is selected", async () => {
  const user = await open("payments-prod", "db-password");
  const versions = await screen.findByRole("group", { name: "Versions" });
  await user.click(within(versions).getAllByRole("button")[1]);
  await user.click(screen.getByRole("button", { name: "Copy value" }));
  expect(go.Copy).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password", "1".repeat(32), "");
  await waitFor(() => expect(status()).toBe("db-password from payments-prod (only an older version) is on the clipboard."));
  await user.keyboard("{Control>}{Shift>}c{/Shift}{/Control}");
  expect(go.Copy.mock.lastCall).toEqual(["payments-prod", "db-password", "1".repeat(32), ""]);
  expect(go.Copy).toHaveBeenCalledTimes(2);
  await user.click(screen.getByRole("button", { name: "Show value" }));
  expect(await screen.findByText("value of db-password at 1111")).toBeTruthy();
  await user.click(within(versions).getAllByRole("button")[0]);
  expect(shown()).toBe(false);
});

test("spaces and line breaks at the ends of a value are pointed out", async () => {
  go.Reveal.mockResolvedValue("value of db-password\n");
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  expect(await screen.findByText(/ends with a line break/)).toBeTruthy();
});

test("text from a vault is never markup", async () => {
  const evil = `<img src=x onerror="document.title='owned'"><b>bold</b>`;
  contents["payments-prod"] = [item(Kind.Secret, "db-password", { contentType: evil, tags: { [evil]: evil } })];
  go.Reveal.mockResolvedValue(evil);
  go.Vaults.mockResolvedValue([{ id: "1", name: "payments-prod", subscription: evil, subscriptionId: "1", resourceGroup: evil, location: evil, rbac: true }]);
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  await waitFor(() => expect(screen.getAllByText(evil).length).toBeGreaterThanOrEqual(4));
  expect(document.querySelector("img, b")).toBeNull();
});

test("messages are never markup either, and the code has no way to make any", async () => {
  const evil = `<img src=x><b>bold</b>`;
  go.Items.mockRejectedValue(trouble(Reason.Other, { message: evil }));
  await open("payments-prod");
  expect(await screen.findByText(evil)).toBeTruthy();
  expect(document.querySelector("img, b")).toBeNull();
  const code = import.meta.glob("./**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true }) as Record<string, string>;
  expect(Object.keys(code).length).toBeGreaterThan(15);
  for (const [file, text] of Object.entries(code)) {
    if (!file.includes("test")) expect(text, file).not.toMatch(/innerHTML|outerHTML|insertAdjacent|document\.write|srcdoc|\beval\b|new Function/i);
  }
});

test("keys and certificates show their public part", async () => {
  const user = await open("payments-prod", "signing");
  expect(await screen.findByDisplayValue(/BEGIN PUBLIC KEY/)).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Show value" })).toBeNull();
  await user.click(screen.getByRole("row", { name: /^pay/ }));
  expect(await screen.findByDisplayValue(/BEGIN CERTIFICATE/)).toBeTruthy();
  expect(screen.getByText("CN=Contoso CA")).toBeTruthy();
});

test("details that cannot be read say why, and the rest stays usable", async () => {
  go.Versions.mockRejectedValue(trouble(Reason.NoRole));
  contents["payments-prod"][0].expires = days(3);
  const user = await open("payments-prod", "db-password");
  expect(await screen.findByText("You don't have access to this")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Copy value" }));
  expect(go.Copy).toHaveBeenCalled();
});

test("opening the portal", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(within(screen.getByRole("region", { name: "db-password" })).getByRole("button", { name: "Open in the Azure portal" }));
  expect(go.OpenPortal).toHaveBeenLastCalledWith("payments-prod", Kind.Secret, "db-password");
  go.OpenPortal.mockRejectedValue(trouble(Reason.Other, { message: "no browser found" }));
  await user.keyboard("{Escape}");
  await user.click(screen.getByRole("button", { name: "Open in the Azure portal" }));
  expect(go.OpenPortal).toHaveBeenLastCalledWith("payments-prod", Kind.$zero, "");
  expect(await screen.findByText("No browser found")).toBeTruthy();
});

// What the user types would end up in the system's word lists and forms.
test("no field keeps or checks what is typed", async () => {
  const user = await open("payments-prod", "signing");
  await screen.findByDisplayValue(/BEGIN PUBLIC KEY/);
  const fields = [...document.querySelectorAll("input, textarea")];
  expect(fields.length).toBeGreaterThanOrEqual(3);
  for (const field of fields) {
    expect(["autocomplete", "autocorrect", "autocapitalize", "spellcheck"].map((a) => field.getAttribute(a)), field.outerHTML).toEqual(["off", "off", "off", "false"]);
  }
  await user.keyboard("{Escape}");
});

// Whoever drags a selection away takes everything in it along, so also a value.
test("nothing can be dragged out of the window, and dropping does nothing", async () => {
  start();
  for (const e of [createEvent.dragStart(document.body), createEvent.dragOver(document.body), createEvent.drop(document.body)]) {
    fireEvent(document.body, e);
    expect(e.defaultPrevented).toBe(true);
  }
});
