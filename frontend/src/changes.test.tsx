import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import { Kind, Reason } from "./api";
import { cancelled, contents, days, go, item, trouble } from "./test/go";
import { later, open, start } from "./test/setup";

const rows = () => screen.queryAllByRole("row").slice(1).map((r) => within(r).getAllByRole("gridcell")[0].textContent!.trim());
const bar = () => within(screen.getByRole("complementary", { name: "Clipboard" })).getByRole("status").textContent;
const box = () => within(screen.getByRole("dialog"));
const text = (label: string) => (box().getByLabelText(label) as HTMLInputElement).value;
const closed = () => waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
const never = () => new Promise<never>(() => {});
const plain = { enabled: true, expires: null, notBefore: null, contentType: "", tags: {} };
const current = "2".repeat(32);
const older = "1".repeat(32);

/** local is how a date field shows a time. */
const local = (time: string) => {
  const t = new Date(time);
  return new Date(t.getTime() - t.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
};

/** create fills in what a new secret needs at least. */
const create = async (user: ReturnType<typeof start>, value = "hunter2") => {
  await user.click(await screen.findByRole("button", { name: "New secret" }));
  await user.type(box().getByLabelText("Name"), "smtp-login");
  await user.click(box().getByLabelText("Value"));
  await user.paste(value);
};

test("a new secret is saved as it was typed, and opened", async () => {
  const user = await open("payments-prod");
  await waitFor(() => expect(rows()).toHaveLength(5));
  // What the user was looking for would hide it.
  await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), "sign");
  await user.click(screen.getByRole("button", { name: "Keys 1" }));
  await create(user, " line 1\nline 2");
  expect(screen.getByRole("dialog", { name: "New secret in payments-prod" })).toBeTruthy();
  await user.type(box().getByLabelText("Content type"), "text/plain");
  await user.click(box().getByRole("checkbox", { name: "Expires" }));
  await user.tab();
  expect(document.activeElement).toBe(box().getByLabelText("Expires, date and time"));
  fireEvent.change(box().getByLabelText("Expires, date and time"), { target: { value: "2027-01-31T09:30" } });
  await user.click(box().getByRole("button", { name: "Add a tag" }));
  await user.keyboard("owner{Tab}payments");
  await user.click(box().getByRole("button", { name: "Add a tag" })); // and then nothing in it
  await user.click(box().getByRole("button", { name: "Add a tag" }));
  go.Items.mockImplementation(never);
  await user.click(box().getByRole("button", { name: "Create" }));
  expect(go.SaveSecret).toHaveBeenCalledExactlyOnceWith(
    "payments-prod", "smtp-login", " line 1\nline 2",
    { ...plain, expires: new Date("2027-01-31T09:30").toISOString(), contentType: "text/plain", tags: { owner: "payments" } }, true,
  );
  await closed();
  expect(screen.getByText("smtp-login was saved").closest("[role=status]")).toBeTruthy();
  // It does not take the whole list to see it.
  expect(screen.getByRole("region", { name: "smtp-login" })).toBeTruthy();
  expect(screen.getByRole("row", { name: /^smtp-login/ }).getAttribute("aria-selected")).toBe("true");
  expect(rows()).toHaveLength(6);
});

test("every new secret is announced, also one like the last", async () => {
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Secrets 3" }));
  const save = async () => {
    await create(user);
    await user.click(box().getByRole("button", { name: "Create" }));
    await closed();
    return screen.getByText("smtp-login was saved");
  };
  const first = await save();
  await later(1000);
  expect(await save()).not.toBe(first); // screen readers only read out what is new
  expect(first.isConnected).toBe(false);
  expect(screen.getByRole("button", { name: /^Secrets/ }).getAttribute("aria-pressed")).toBe("true"); // no need to leave that
});

test("the list is read again after a change", async () => {
  const user = await open("payments-prod");
  await create(user);
  contents["payments-prod"].push(item(Kind.Secret, "smtp-login"), item(Kind.Secret, "from-somebody-else"));
  await user.click(box().getByRole("button", { name: "Create" }));
  await waitFor(() => expect(rows()).toContain("from-somebody-else"));
  expect(rows().filter((name) => name === "smtp-login")).toHaveLength(1);
});

// The question is asked by the system, so the page only hears the answer.
test("who says no keeps what they have typed", async () => {
  go.SaveSecret.mockResolvedValue(null);
  const user = await open("payments-prod");
  await create(user);
  await user.click(box().getByRole("button", { name: "Create" }));
  expect(text("Value")).toBe("hunter2");
  expect(box().queryByRole("alert")).toBeNull();
  go.SaveSecret.mockResolvedValue(item(Kind.Secret, "smtp-login"));
  await user.click(box().getByRole("button", { name: "Create" }));
  await closed();
  expect(go.SaveSecret).toHaveBeenCalledTimes(2);
});

test("a new secret is in view, however long the list is", async () => {
  contents["payments-prod"] = Array.from({ length: 300 }, (_, i) => item(Kind.Secret, `m${i}`));
  const user = await open("payments-prod");
  await screen.findByRole("button", { name: "All 300" });
  go.Items.mockImplementation(never);
  for (const [looking, name] of [["", "smtp-login"], ["m1", "tls-seed"]]) {
    screen.getByRole("grid").scrollTop = 0;
    if (looking) await user.type(screen.getByRole("searchbox", { name: "Find in payments-prod" }), looking);
    await create(user);
    await user.clear(box().getByLabelText("Name"));
    await user.type(box().getByLabelText("Name"), name);
    await user.click(box().getByRole("button", { name: "Create" }));
    await closed();
    // Rows that cannot be seen are not there.
    expect((await screen.findByRole("row", { selected: true })).textContent).toContain(name);
  }
});

// Systems keep what is typed there from other programs, and keyboards do not
// learn it. But it has no line breaks, which keys and certificates need.
test("a secret is typed into a password field, as long as it is one line", async () => {
  const user = await open("payments-prod");
  await create(user, "hunter2");
  const value = () => box().getByLabelText("Value") as HTMLInputElement;
  expect(value().type).toBe("password");
  await user.click(box().getByRole("button", { name: "Show the value" }));
  expect(value().type).toBe("text");
  await user.click(box().getByRole("button", { name: "Show the value" }));
  await user.type(value(), "{Enter}"); // which is no part of a password
  expect(go.SaveSecret.mock.lastCall![2]).toBe("hunter2");

  await create(user, "hunter2");
  value().setSelectionRange(1, 6);
  await user.paste("1\r\n2\n");
  expect(text("Value")).toBe("h1\n2\n2");
  expect(value().type).toBe("textarea");
  expect(document.activeElement).toBe(value());
  expect(value().selectionStart).toBe(5); // after what was pasted
  await user.keyboard("{Backspace}");
  expect(text("Value")).toBe("h1\n22");
  await user.keyboard("{Backspace}{Backspace}"); // no line break is left
  expect(document.activeElement).toBe(value());
  expect(text("Value")).toBe("h12");
  await user.paste("{\n}");
  await user.click(box().getByRole("button", { name: "Create" }));
  expect(go.SaveSecret.mock.lastCall![2]).toBe("h1{\n}2");

  // The browser must not paste it once more, into the larger field.
  await create(user, "");
  const clipboardData = (text: string) => ({ clipboardData: { getData: () => text } });
  expect(fireEvent.paste(value(), clipboardData("one line"))).toBe(true);
  expect(fireEvent.paste(value(), clipboardData("two\nlines"))).toBe(false);
});

test.each(["hunter2", "hunter\n2"])("a typed secret is hidden, and the browser never copies it", async (typed) => {
  const user = await open("payments-prod");
  await create(user, typed);
  const value = box().getByLabelText("Value") as HTMLInputElement;
  const show = box().getByRole("button", { name: "Show the value" });
  const hidden = () => (value.type === "password" || value.dataset.hidden === "true") && show.getAttribute("aria-pressed") === "false";
  expect(hidden()).toBe(true);
  await user.click(show);
  expect(hidden()).toBe(false);
  expect(fireEvent.copy(value)).toBe(false);
  expect(fireEvent.cut(value)).toBe(false);
  expect(fireEvent.contextMenu(value)).toBe(false); // macOS would offer to search the web for it
  expect(go.Copy).not.toHaveBeenCalled();

  // It stays as long as somebody types.
  await later(29_000);
  await user.type(value, "!");
  await later(29_000);
  expect(hidden()).toBe(false);
  await later(1_100);
  expect(hidden()).toBe(true);
  await user.click(show);
  vi.spyOn(document, "hidden", "get").mockReturnValue(true);
  act(() => void document.dispatchEvent(new Event("visibilitychange")));
  expect(hidden()).toBe(true);
  expect(text("Value")).toBe(`${typed}!`);
  expect(value.isConnected).toBe(true); // it is still the same field, and nobody loses their place in it
  vi.restoreAllMocks();
});

test("what cannot be saved is not sent to Azure", async () => {
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "New secret" }));
  const tries = async () => {
    await user.click(box().getByRole("button", { name: "Create" }));
    return [...screen.getByRole("dialog").querySelectorAll("input:invalid, textarea:invalid")].map((e) => (e as HTMLInputElement).labels?.[0]?.textContent || e.getAttribute("aria-label"));
  };
  expect(await tries()).toEqual(["Name", "Value"]);
  await user.type(box().getByLabelText("Name"), "smtp_login");
  await user.type(box().getByLabelText("Value"), "x");
  expect(await tries()).toEqual(["Name"]);
  await user.clear(box().getByLabelText("Name"));
  await user.type(box().getByLabelText("Name"), "smtp-login");
  await user.click(box().getByLabelText("Value"));
  await user.paste("é".repeat(12_800)); // two bytes each
  expect(await tries()).toEqual(["Value"]);
  await user.type(box().getByLabelText("Value"), "{Backspace}");
  await user.click(box().getByRole("checkbox", { name: "Expires" }));
  expect(await tries()).toEqual(["Expires, date and time"]);
  await user.click(box().getByRole("checkbox", { name: "Expires" }));
  await user.click(box().getByRole("button", { name: "Add a tag" }));
  await user.type(box().getByLabelText("Value of tag 1"), "payments");
  expect(await tries()).toEqual(["Name of tag 1"]);
  await user.type(box().getByLabelText("Name of tag 1"), "owner");
  await user.click(box().getByRole("button", { name: "Add a tag" }));
  await user.keyboard("owner");
  expect(await tries()).toEqual(["Name of tag 2"]);
  expect(go.SaveSecret).not.toHaveBeenCalled();
  await user.type(box().getByLabelText("Name of tag 2"), "2");
  await user.click(box().getByRole("button", { name: "Create" }));
  expect(go.SaveSecret.mock.calls[0][3].tags).toEqual({ owner: "payments", owner2: "" });
});

test("spaces and line breaks at the ends of a new value are pointed out, and go if the user says so", async () => {
  const user = await open("payments-prod");
  await create(user, "\thunter2\n");
  const hint = box().getByText(/begins with a space and ends with a line break/);
  expect(box().getByLabelText("Value").getAttribute("aria-describedby")).toBe(hint.id);
  await user.click(box().getByRole("button", { name: "Remove" }));
  expect(text("Value")).toBe("hunter2");
  expect(document.activeElement).toBe(box().getByLabelText("Value"));
  expect(box().queryByText(/ends with/)).toBeNull();
});

test("Azure takes fifteen tags", async () => {
  const user = await open("payments-prod");
  await create(user);
  const add = box().getByRole("button", { name: "Add a tag" });
  for (let i = 0; i < 20; i++) fireEvent.click(add);
  expect(box().getAllByPlaceholderText("Name")).toHaveLength(15);
  expect(add.getAttribute("aria-disabled")).toBe("true");
  await user.click(box().getByRole("button", { name: "Remove tag 15" }));
  expect(add.getAttribute("aria-disabled")).toBe("false");
});

test("a refused change says what it takes", async () => {
  const user = await open("payments-prod");
  await create(user);
  for (const [reason, what] of [
    [Reason.NoRole, /Key Vault Secrets Officer/],
    [Reason.NoPolicy, /permission Set/],
    [Reason.Exists, /another name/],
    // Nobody knows how far it got.
    [Reason.Unreachable, /may have been saved/],
  ] as const) {
    go.SaveSecret.mockRejectedValueOnce(trouble(reason));
    await user.click(box().getByRole("button", { name: "Create" }));
    expect((await box().findByRole("alert")).textContent).toMatch(what);
  }
  expect(text("Value")).toBe("hunter2");
  go.SaveSecret.mockImplementation(never);
  await user.click(box().getByRole("button", { name: "Create" }));
  expect(box().queryByRole("alert")).toBeNull(); // that was about the last try
});

test("giving up while it is being saved", async () => {
  go.SaveSecret.mockImplementation(never);
  const user = await open("payments-prod");
  await create(user);
  await user.click(box().getByRole("button", { name: "Create" }));
  await user.keyboard("{Enter}");
  expect(go.SaveSecret).toHaveBeenCalledOnce(); // once is enough
  expect(box().getByRole("status").textContent).toBe("Saving…");
  const read = go.Items.mock.calls.length;
  await user.click(box().getByRole("button", { name: "Cancel" }));
  await closed();
  expect(cancelled).toContain("SaveSecret");
  await waitFor(() => expect(go.Items.mock.calls.length).toBeGreaterThan(read)); // it may have been too late
  expect(screen.queryByRole("alert")).toBeNull();
});

// Nobody knows what has become of it, so the window has to look.
test("a save without an answer has the vault read again", async () => {
  go.SaveSecret.mockRejectedValue(trouble(Reason.Unreachable));
  const user = await open("payments-prod");
  await create(user);
  await user.click(box().getByRole("button", { name: "Create" }));
  await box().findByRole("alert");
  const read = go.Items.mock.calls.length;
  await user.click(box().getByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(go.Items.mock.calls.length).toBeGreaterThan(read));
});

test("having to sign in again does not lose what was typed", async () => {
  go.SaveSecret.mockRejectedValueOnce(trouble(Reason.SignIn, { signIn: "again" }));
  const user = await open("payments-prod");
  await create(user);
  await user.click(box().getByRole("button", { name: "Create" }));
  await user.click(await box().findByRole("button", { name: "Sign in" }));
  expect(go.SignIn).toHaveBeenCalledOnce();
  await waitFor(() => expect(box().queryByRole("alert")).toBeNull()); // that is solved
  expect(text("Value")).toBe("hunter2");
  await user.click(box().getByRole("button", { name: "Create" }));
  await closed();
});

test("new secrets have a shortcut, where there is something to add to", async () => {
  const user = await open("sandbox");
  await screen.findByText("This vault is empty");
  await user.keyboard("{Control>}n{/Control}");
  expect(screen.getByRole("dialog", { name: "New secret in sandbox" })).toBeTruthy();
  await user.click(box().getByRole("button", { name: "Cancel" }));
  go.Items.mockRejectedValue(trouble(Reason.NoRole));
  await user.click(screen.getByRole("button", { name: "web-prod" }));
  await screen.findByText(/none of yours/);
  expect(screen.queryByRole("button", { name: "New secret" })).toBeNull();
  await user.keyboard("{Control>}n{/Control}");
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("a new version takes over what describes the secret, but not its dates", async () => {
  const newest = item(Kind.Secret, "db-password", { enabled: false, contentType: "text/plain", expires: days(9), notBefore: days(-9), tags: { owner: "payments" } });
  contents["payments-prod"][0] = newest;
  go.Versions.mockResolvedValue([
    { ...newest, version: current },
    { ...newest, version: older, contentType: "text/html", tags: {} },
  ]);
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByTitle(older));
  await user.click(screen.getByRole("button", { name: "New version" }));
  expect(screen.getByRole("dialog", { name: "New version of db-password" })).toBeTruthy();
  expect(box().queryByLabelText("Name")).toBeNull();
  expect(box().queryByText(/older version/)).toBeNull();
  expect(box().getByText(/The current version expires on/)).toBeTruthy();
  await user.type(box().getByLabelText("Value"), "hunter3");
  go.Items.mockImplementation(never);
  await user.click(box().getByRole("button", { name: "Save" }));
  expect(go.SaveSecret).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password", "hunter3", { ...plain, contentType: "text/plain", tags: { owner: "payments" } }, false);
  await closed();
  // The older version that was open makes way for it.
  expect(screen.getByText("https://payments-prod.vault.azure.net/secrets/db-password")).toBeTruthy();
  expect(screen.queryByText("Disabled. Expires in 9 days")).toBeNull();
});

test("giving up on a new version goes back to what was open", async () => {
  contents["payments-prod"][0] = item(Kind.Secret, "db-password", { expires: days(-9) });
  go.SaveSecret.mockRejectedValue(trouble(Reason.NoRole));
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByTitle(older));
  await user.click(screen.getByRole("button", { name: "New version" }));
  expect(box().getByText(/The current version expired on/)).toBeTruthy();
  await user.type(box().getByLabelText("Value"), "x");
  await user.click(box().getByRole("button", { name: "Save" }));
  await box().findByRole("alert");
  await user.click(box().getByRole("button", { name: "Cancel" }));
  expect(screen.getByTitle(older).getAttribute("aria-pressed")).toBe("true");
});

test("a shown value is gone once there is a newer one", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  expect(await screen.findByText("value of db-password")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "New version" }));
  await user.type(box().getByLabelText("Value"), "x");
  go.Versions.mockImplementation(never);
  await user.click(box().getByRole("button", { name: "Save" }));
  await closed();
  expect(screen.queryByText("value of db-password")).toBeNull();
});

test("editing sends what was there and what is to be there", async () => {
  // Azure knows seconds. Date fields don't show them, and must not lose them.
  const was = { enabled: true, expires: "2026-09-01T10:20:33Z", notBefore: "2026-01-02T03:04:05Z", contentType: "text/plain", tags: { owner: "payments", team: "a" } };
  contents["payments-prod"][0] = item(Kind.Secret, "db-password", was);
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  expect(screen.getByRole("dialog", { name: "Edit db-password" })).toBeTruthy();
  expect(box().queryByLabelText("Value")).toBeNull();
  expect(text("Expires, date and time")).toBe(local(was.expires));
  expect(box().queryByText(/current version/)).toBeNull();
  await user.clear(box().getByLabelText("Content type"));
  await user.type(box().getByLabelText("Content type"), "text/html");
  await user.click(box().getByRole("checkbox", { name: "Valid from" }));
  await user.click(box().getByRole("button", { name: "Remove tag team" }));
  expect(screen.getByRole("dialog").contains(document.activeElement)).toBe(true); // although the button is gone
  go.Items.mockImplementation(never);
  go.Versions.mockImplementation(never);
  await user.click(box().getByRole("button", { name: "Save" }));
  expect(go.SaveProperties).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password", current, was, { ...was, notBefore: null, contentType: "text/html", tags: { owner: "payments" } });
  await closed();
  expect(screen.getByText("text/html")).toBeTruthy();
  expect(within(screen.getByRole("region", { name: "db-password" })).queryByText("Valid from")).toBeNull();
  // Once more, from what is there by now.
  await user.click(screen.getByRole("button", { name: "Edit" }));
  await user.click(box().getByRole("checkbox", { name: "Enabled" }));
  await user.click(box().getByRole("button", { name: "Save" }));
  const [, , version, from, to] = go.SaveProperties.mock.lastCall!;
  expect([version, from.contentType, from.enabled, to.enabled]).toEqual([current, "text/html", true, false]);
  await waitFor(() => expect(within(screen.getByRole("row", { name: /^db-password/ })).getByText("Disabled")).toBeTruthy());
});

// Go only changes what differs between what the user saw and what they want.
// "Never" is often written as the last second that fits into a date.
test.each([
  ["9999-12-31T23:59:59Z", "1970-01-01T00:00:00Z"],
  ["9999-12-31T00:00:00Z", "1970-01-01T23:59:59Z"],
])("dates that no field can show are kept, and in nobody's way: %s", async (expires, notBefore) => {
  const was = { enabled: true, expires, notBefore, contentType: "", tags: {} };
  contents["payments-prod"][0] = item(Kind.Secret, "db-password", was);
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Edit" }));
  await user.type(box().getByLabelText("Content type"), "text/html");
  await user.click(box().getByRole("button", { name: "Save" }));
  expect(go.SaveProperties).toHaveBeenCalledExactlyOnceWith("payments-prod", "db-password", current, was, { ...was, contentType: "text/html" });
});

test("what others change meanwhile is not undone", async () => {
  const user = await open("payments-prod", "db-password");
  await screen.findByRole("button", { name: "Edit" });
  let arrive!: () => void;
  const late = new Promise<void>((resolve) => (arrive = resolve));
  go.Versions.mockImplementation(async (_, kind, name) => {
    await late;
    return [item(kind, name, { version: "9".repeat(32), contentType: "text/html", updated: days(0) })];
  });
  await user.keyboard("{F5}");
  await later(1000);
  await user.click(screen.getByRole("button", { name: "Edit" }));
  await act(async () => arrive());
  await screen.findByTitle("9".repeat(32));
  await user.click(box().getByRole("checkbox", { name: "Enabled" }));
  await user.click(box().getByRole("button", { name: "Save" }));
  const [, , version, from, to] = go.SaveProperties.mock.lastCall!;
  expect([version, from.contentType, to.contentType]).toEqual([current, "", ""]);
});

test("editing an older version leaves the current one alone", async () => {
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByTitle(older));
  await user.click(screen.getByRole("button", { name: "Edit" }));
  expect(box().getByText(/older version/)).toBeTruthy();
  await user.click(box().getByRole("checkbox", { name: "Enabled" }));
  go.Items.mockImplementation(never);
  await user.click(box().getByRole("button", { name: "Save" }));
  expect(go.SaveProperties.mock.lastCall![2]).toBe(older);
  await closed();
  expect(screen.getByText("db-password was saved")).toBeTruthy();
  expect(within(screen.getByRole("row", { name: /^db-password/ })).queryByText("Disabled")).toBeNull();
});

// Azure changes versions, and the list of a vault does not name them.
test("nothing can be edited before its version is known", async () => {
  go.Versions.mockRejectedValue(trouble(Reason.NoRole));
  await open("payments-prod", "db-password");
  await screen.findByRole("alert");
  expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
  expect(screen.getByRole("button", { name: "New version" })).toBeTruthy();
});

test("only secrets that people look after can be changed", async () => {
  contents["payments-prod"].push(item(Kind.Secret, "left-behind", { managed: true }));
  const user = await open("payments-prod");
  for (const name of ["signing", "pay", "left-behind"]) {
    await user.click(await screen.findByRole("row", { name: new RegExp(`^${name}`) }));
    await screen.findByTitle(current);
    expect(screen.queryByRole("button", { name: "Edit" })).toBeNull();
    expect(screen.queryByRole("button", { name: "New version" })).toBeNull();
  }
});

test("people who manage a vault can give themselves access, and it opens by itself", async () => {
  go.Items.mockRejectedValue(trouble(Reason.NoRole));
  const user = await open("payments-prod");
  go.GrantAccess.mockResolvedValueOnce(false);
  await user.click(await screen.findByRole("button", { name: "Give yourself access" }));
  expect(screen.queryByText(/ten minutes/)).toBeNull(); // they have said no
  const told = screen.getAllByRole("status"); // screen readers only read out what changes in these
  const before = go.Items.mock.calls.length;
  await user.click(screen.getByRole("button", { name: "Give yourself access" }));
  expect(go.GrantAccess).toHaveBeenLastCalledWith("payments-prod");
  expect(await screen.findByText(/ten minutes/)).toBeTruthy();
  expect(go.Items.mock.calls.length).toBeGreaterThan(before); // it may work at once
  expect(told.map((e) => e.textContent)).toContain("Waiting for Azure to let you in");
  for (let i = 0; i < 3; i++) {
    const tries = go.Items.mock.calls.length;
    await later(10_100);
    expect(go.Items.mock.calls.length).toBeGreaterThan(tries);
    expect(screen.getByText(/ten minutes/)).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  }
  // One answer can come long before another.
  go.Items.mockImplementation(async (_, kind) => {
    if (kind !== Kind.Secret) await new Promise((resolve) => setTimeout(resolve, 15_000));
    throw trouble(Reason.NoRole);
  });
  const tries = go.Items.mock.calls.length;
  await later(10_100);
  await later(1_000);
  expect(screen.getByText(/ten minutes/)).toBeTruthy();
  expect(screen.queryByText(/missing/)).toBeNull();
  await later(11_000); // longer than between two looks, but nobody gives up on an answer
  expect(go.Items.mock.calls.length).toBe(tries + 3);

  const opens = () => go.Items.mockImplementation(async (name, kind) => ({ items: contents[name].filter((i) => i.kind === kind), next: "" }));
  opens();
  await later(5_000); // for the last of those answers
  await later(10_100);
  expect(rows()).toHaveLength(5);
  const all = go.Items.mock.calls.length;
  await later(30_000);
  expect(go.Items.mock.calls.length).toBe(all);

  // Not all of Azure hears of the roles at the same time.
  go.Items.mockRejectedValue(trouble(Reason.NoRole));
  await user.keyboard("{F5}");
  expect(await screen.findByText(/ten minutes/)).toBeTruthy();
  opens();
  await later(10_100);
  expect(rows()).toHaveLength(5);
});

test("access is asked for once at a time", async () => {
  go.Items.mockRejectedValue(trouble(Reason.NoRole));
  go.GrantAccess.mockImplementation(never);
  const user = await open("payments-prod");
  expect((await screen.findByRole("alert")).textContent).toMatch(/If you manage it yourself/);
  await user.click(screen.getByRole("button", { name: "Give yourself access" }));
  await user.click(screen.getByRole("button", { name: "Asking Azure…" }));
  expect(go.GrantAccess).toHaveBeenCalledOnce();
});

test("waiting for access ends after ten minutes, and when something else is in the way", async () => {
  go.Items.mockRejectedValue(trouble(Reason.Firewall, { address: "203.0.113.7" }));
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Let this address through" }));
  expect(go.AllowAddress).toHaveBeenCalledExactlyOnceWith("payments-prod");
  expect(await screen.findByText(/a few minutes/)).toBeTruthy();
  go.Items.mockRejectedValue(trouble(Reason.NoRole));
  await later(10_100);
  await user.click(await screen.findByRole("button", { name: "Give yourself access" }));
  expect(await screen.findByText(/ten minutes/)).toBeTruthy();
  for (let i = 0; i < 61; i++) await later(10_100);
  expect(screen.getByRole("button", { name: "Give yourself access" })).toBeTruthy();
  const tries = go.Items.mock.calls.length;
  await later(30_000);
  expect(go.Items.mock.calls.length).toBe(tries);
});

test("access is only offered where Strongroom can give it", async () => {
  const user = start();
  const offered = async (vault: string, problem: Error) => {
    go.Items.mockRejectedValue(problem);
    const box = await screen.findByRole("searchbox", { name: "Find a vault" });
    await user.clear(box);
    await user.type(box, `${vault}{Enter}`);
    const alert = await screen.findByRole("alert");
    const buttons = within(alert).getAllByRole("button").map((b) => b.textContent);
    await user.keyboard("{Control>}w{/Control}");
    return buttons;
  };
  await screen.findByRole("button", { name: "payments-prod" });
  expect(await offered("payments-prod", trouble(Reason.NoRole))).toEqual(["Give yourself access", "Try again"]);
  expect(await offered("payments-prod", trouble(Reason.NoPolicy))).toEqual(["Try again"]);
  expect(await offered("payments-prod", trouble(Reason.Firewall, { address: "203.0.113.7" }))).toEqual(["Let this address through", "Try again"]);
  expect(await offered("payments-prod", trouble(Reason.Firewall, { address: "2001:db8::1" }))).toEqual(["Try again"]); // the firewall knows no such addresses
  expect(await offered("payments-prod", trouble(Reason.Firewall))).toEqual(["Try again"]);
  expect(await offered("not-listed", trouble(Reason.NoRole))).toEqual(["Try again"]);
});

test("who may not give access is told so", async () => {
  go.Items.mockRejectedValue(trouble(Reason.NoRole));
  go.GrantAccess.mockRejectedValue(trouble(Reason.NotAllowed));
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Give yourself access" }));
  expect(await screen.findByText("You may not change who can use this vault")).toBeTruthy();
  expect(screen.queryByText(/ten minutes/)).toBeNull();
  expect(screen.getByRole("button", { name: "Give yourself access" })).toBeTruthy(); // later perhaps
});

test("the public part of a key or certificate is saved as a file", async () => {
  const user = await open("payments-prod", "signing");
  // What was saved of one version says nothing about another.
  const both = async (save: string, file: string) => {
    await user.click(await screen.findByRole("button", { name: save }));
    expect(await screen.findByText(file)).toBeTruthy();
    await user.click(await screen.findByTitle(older));
    expect(await screen.findByRole("button", { name: save })).toBeTruthy();
    expect(screen.queryByText(file)).toBeNull();
    await user.click(screen.getByRole("button", { name: save }));
    expect(await screen.findByText(file)).toBeTruthy();
  };
  await both("Save public key", "signing.pem");
  expect(go.ExportKey.mock.calls).toEqual([["payments-prod", "signing", ""], ["payments-prod", "signing", older]]);
  await user.click(screen.getByRole("row", { name: /^pay/ }));
  expect(screen.queryByText("signing.pem")).toBeNull();
  await both("Save certificate", "pay.crt");
  expect(go.ExportCertificate.mock.calls).toEqual([["payments-prod", "pay", "", false], ["payments-prod", "pay", older, false]]);
  expect(screen.queryByRole("button", { name: "Copy its password" })).toBeNull();
  expect(bar()).toBe("");
});

test("a key without a public part has nothing to save", async () => {
  go.KeyDetails.mockResolvedValue({ type: "oct-HSM", operations: ["wrapKey"], publicKey: "" });
  await open("payments-prod", "signing");
  expect(await screen.findByText("oct-HSM")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Save public key" })).toBeNull();
});

test("a private key is saved with a password, which goes to the clipboard", async () => {
  const user = await open("payments-prod", "pay");
  await user.click(screen.getByRole("button", { name: "Copy db-password" }));
  await waitFor(() => expect(bar()).toBe("db-password from payments-prod is on the clipboard."));
  await user.click(await screen.findByRole("button", { name: "Save with private key" }));
  expect(go.ExportCertificate).toHaveBeenCalledExactlyOnceWith("payments-prod", "pay", "", true);
  expect(await screen.findByText("pay.pfx")).toBeTruthy();
  expect(bar()).toBe("The password for pay.pfx is on the clipboard.");
  await later(31_000);
  go.OnClipboard.mockResolvedValue(false);
  await later(1_100);
  expect(bar()).toBe("");
  go.OnClipboard.mockResolvedValue(true);
  await user.click(screen.getByRole("button", { name: "Copy its password" }));
  expect(go.CopyPassword).toHaveBeenCalledOnce();
  await waitFor(() => expect(bar()).toBe("The password for pay.pfx is on the clipboard."));

  // Go forgets the password with the session.
  go.Copy.mockRejectedValue(trouble(Reason.SignIn, { signIn: "again" }));
  await user.click(screen.getByRole("button", { name: "Copy db-password" }));
  await user.click(await screen.findByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(screen.queryByRole("button", { name: "Copy its password" })).toBeNull());
  expect(await screen.findByRole("button", { name: "Save with private key" })).toBeTruthy();
});

test("a private key that Azure keeps to itself is not offered", async () => {
  const info = await go.CertificateDetails("", "", "");
  go.CertificateDetails.mockResolvedValue({ ...info, exportable: false });
  await open("payments-prod", "pay");
  expect(await screen.findByRole("button", { name: "Save certificate" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Save with private key" })).toBeNull();
});

test("signing in again takes a solved problem away", async () => {
  go.ExportKey.mockRejectedValueOnce(trouble(Reason.SignIn, { signIn: "again" }));
  const user = await open("payments-prod", "signing");
  await user.click(await screen.findByRole("button", { name: "Save public key" }));
  await user.click(await screen.findByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  expect(await screen.findByRole("button", { name: "Save public key" })).toBeTruthy();
});

test("files that were not saved", async () => {
  const user = await open("payments-prod", "pay");
  const save = async () => user.click(await screen.findByRole("button", { name: "Save with private key" }));
  go.ExportCertificate.mockRejectedValueOnce(trouble(Reason.Other, { message: "the disk is full" }));
  await save();
  expect((await screen.findByRole("alert")).textContent).toMatch(/The disk is full/);
  go.ExportCertificate.mockResolvedValueOnce(null); // nobody has chosen a place
  await save();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByText(/Saved/)).toBeNull();
  expect(bar()).toBe("");
  await user.click(screen.getByRole("button", { name: "Save certificate" }));
  expect(await screen.findByText("pay.crt")).toBeTruthy();
  go.ExportCertificate.mockImplementation(never);
  await save();
  expect(screen.queryByText("pay.crt")).toBeNull(); // that was the last one
  await save(); // once is enough
  expect(go.ExportCertificate).toHaveBeenCalledTimes(4);
  await user.click(screen.getByRole("button", { name: "Close details" }));
  expect(cancelled).toContain("ExportCertificate");
});
