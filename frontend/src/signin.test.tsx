import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect, test, type Mock } from "vitest";
import type { UserEvent } from "@testing-library/user-event";
import { Method, Reason, type State } from "./api";
import { ada, cancelled, contoso, fabrikam, go, next, nobody, trouble } from "./test/go";
import { later, open, start } from "./test/setup";

const problem = (reason: Reason, more = {}) => trouble(reason, more).cause as NonNullable<typeof ada.problem>;

/** tenants opens the choice of tenants. */
const tenants = async (user: UserEvent) => {
  await user.click(await screen.findByRole("button", { name: "Contoso (contoso.com)" }));
  return within(await screen.findByRole("dialog", { name: "Change the tenant" }));
};

test("the first start asks before it opens a browser", async () => {
  go.Start.mockResolvedValue(nobody);
  let done!: (s: typeof ada) => void;
  go.SignIn.mockReturnValue(new Promise((resolve) => (done = resolve)));
  const user = start();
  const button = await screen.findByRole("button", { name: "Sign in with your browser" });
  await later(5000);
  expect(go.SignIn).not.toHaveBeenCalled();
  expect(go.Vaults).not.toHaveBeenCalled();

  await user.click(button);
  expect(await screen.findByRole("dialog", { name: /in your browser/ })).toBeTruthy();
  expect(go.SignIn).toHaveBeenCalledExactlyOnceWith("");
  done(next({ ...ada, method: Method.MethodBrowser }));
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("a sign-in can be cancelled, and tried again when it fails", async () => {
  go.Start.mockResolvedValue(nobody);
  go.SignIn.mockReturnValueOnce(new Promise(() => {}));
  go.Stay.mockResolvedValue(nobody);
  const user = start();
  await user.click(await screen.findByRole("button", { name: "Sign in with your browser" }));
  await user.click(await screen.findByRole("button", { name: "Cancel" }));
  expect(cancelled).toContain("SignIn");
  expect(screen.queryByRole("dialog")).toBeNull();

  go.SignIn.mockRejectedValueOnce(trouble(Reason.Other, { message: "your administrator has blocked this" }));
  await user.click(screen.getByRole("button", { name: "Sign in with your browser" }));
  expect(await screen.findByText("Your administrator has blocked this")).toBeTruthy();
  expect(screen.getByRole("dialog", { name: "The sign-in did not work" })).toBeTruthy(); // others may have
  let answer!: () => void;
  go.SignIn.mockImplementationOnce(() => new Promise((resolve) => (answer = () => resolve(next(ada)))));
  await user.click(screen.getByRole("button", { name: "Try again" }));
  // Microsoft's page shows that name, which would look wrong to whoever is careful.
  expect(screen.getByRole("dialog", { name: "Finish signing in in your browser" }).textContent).toContain("“Microsoft Azure CLI”");
  await later(10);
  await act(async () => answer());
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
});

// Go may be done just then. The window has to show what is true.
test("a sign-in that is cancelled too late", async () => {
  go.Start.mockResolvedValue(nobody);
  go.SignIn.mockReturnValue(new Promise(() => {}));
  go.Stay.mockResolvedValue(nobody);
  const user = start();
  await user.click(await screen.findByRole("button", { name: "Sign in with your browser" }));
  await user.click(await screen.findByRole("button", { name: "Cancel" }));
  expect(go.Stay).toHaveBeenCalledOnce();
  expect(screen.getByRole("button", { name: "Sign in with your browser" })).toBeTruthy();

  go.Stay.mockResolvedValue(next(ada));
  await user.click(screen.getByRole("button", { name: "Sign in with your browser" }));
  const dialog = await screen.findByRole<HTMLDialogElement>("dialog");
  dialog.close();
  fireEvent(dialog, new Event("close")); // what Escape does
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
  expect(screen.queryByRole("dialog")).toBeNull();
});

test("the first start can use the Azure CLI, or says why not", async () => {
  go.Start.mockResolvedValue(nobody);
  let fail!: (e: Error) => void;
  go.UseCLI.mockImplementationOnce(() => new Promise((_, reject) => (fail = reject)));
  const user = start();
  const button = await screen.findByRole("button", { name: "Use the Azure CLI" });
  await user.click(button);
  expect(button.textContent).toBe("Asking the Azure CLI…"); // which can take seconds
  await user.click(button);
  expect(go.UseCLI).toHaveBeenCalledOnce();
  await act(async () => fail(trouble(Reason.NoCLI)));
  expect(await screen.findByText("The Azure CLI is not installed")).toBeTruthy();
  expect(button.textContent).toBe("Use the Azure CLI");
  await user.click(button);
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
});

// A laptop is often awake before its network is.
test("a company can have its own app for the sign-in", async () => {
  const id = "abcdef01-2345-6789-abcd-ef0123456789";
  const settings = await go.Settings();
  go.Start.mockResolvedValue({ ...nobody, problem: problem(Reason.SignIn, { signIn: "as the Azure CLI", message: "it has expired" }) });
  const user = start();
  expect(await screen.findByText(/it has expired/i)).toBeTruthy();
  await user.click(await screen.findByRole("button", { name: "Use an app of your company" }));
  const dialog = within(await screen.findByRole("dialog", { name: "An app of your company" }));
  await user.click(dialog.getByRole("button", { name: "Save" }));
  expect(go.SetApp).not.toHaveBeenCalled(); // the fields are still empty
  await user.type(dialog.getByRole("textbox", { name: "Application (client) ID" }), ` ${id} `); // as people copy it
  await user.type(dialog.getByRole("textbox", { name: "Directory (tenant) ID" }), fabrikam);
  go.SetApp.mockResolvedValueOnce(false); // a no to the question of the system
  await user.click(dialog.getByRole("button", { name: "Save" }));
  expect(go.SetApp).toHaveBeenCalledExactlyOnceWith(id, fabrikam);
  go.SetApp.mockRejectedValueOnce(trouble(Reason.Other, { message: "sign out first" }));
  await user.click(dialog.getByRole("button", { name: "Save" }));
  expect(await dialog.findByText("Sign out first")).toBeTruthy();

  go.Settings.mockResolvedValue({ ...settings, appId: id, appTenant: fabrikam });
  go.Stay.mockResolvedValueOnce(next(nobody));
  await user.click(dialog.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(screen.queryByText(/it has expired/i)).toBeNull(); // that was the other app's sign-in
  expect(screen.getByText(new RegExp(id))).toBeTruthy();

  // Microsoft's page shows the company's name for it, not the Azure CLI's.
  go.SignIn.mockReturnValue(new Promise(() => {}));
  go.Stay.mockResolvedValue(nobody);
  await user.click(screen.getByRole("button", { name: "Sign in with your browser" }));
  expect((await screen.findByRole("dialog", { name: /in your browser/ })).textContent).not.toContain("Azure CLI");
  await user.click(screen.getByRole("button", { name: "Cancel" }));

  await user.click(screen.getByRole("button", { name: "Use an app of your company" }));
  expect(screen.getByRole<HTMLInputElement>("textbox", { name: "Application (client) ID" }).value).toBe(id);
  go.Settings.mockResolvedValue(settings);
  await user.click(screen.getByRole("button", { name: "Stop using it" }));
  expect(go.SetApp).toHaveBeenLastCalledWith("", "");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(screen.queryByText(new RegExp(id))).toBeNull();
});

test("a start without a network can be tried again", async () => {
  const offline = { ...nobody, problem: problem(Reason.Unreachable, { message: "dial tcp: lookup login.microsoftonline.com: no such host" }) };
  go.Start.mockResolvedValueOnce(offline).mockResolvedValueOnce(offline);
  const user = start();
  const again = async () => within(await screen.findByRole("alert")).getByRole("button", { name: "Try again" });
  await user.click(await again());
  expect(await again()).toBeTruthy();
  expect(go.Start).toHaveBeenCalledTimes(2);

  let answer!: () => void;
  go.Start.mockImplementationOnce(() => new Promise((resolve) => (answer = () => resolve(next(ada)))));
  await user.click(await again());
  expect(screen.getByText("Connecting to Azure")).toBeTruthy(); // which can take seconds
  await act(async () => answer());
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(go.SignIn).not.toHaveBeenCalled();
});

test("a session that has run out is renewed with what Azure asks for", async () => {
  go.Start.mockResolvedValue({ ...nobody, problem: problem(Reason.SignIn, { message: "your session has expired", signIn: "renew" }) });
  const user = start();
  const alert = await screen.findByRole("alert");
  expect(within(alert).getByText("Your session has expired")).toBeTruthy();
  await user.click(within(alert).getByRole("button", { name: "Sign in" }));
  expect(go.SignIn).toHaveBeenCalledExactlyOnceWith("renew");
});

test("changing the tenant starts over with its vaults", async () => {
  const user = start();
  await user.click(await screen.findByRole("button", { name: "payments-prod" }));
  expect(await screen.findByRole("tab", { name: "payments-prod" })).toBeTruthy();
  go.Vaults.mockResolvedValue([]);
  const dialog = await tenants(user);
  expect(dialog.getByRole("button", { name: "Contoso (contoso.com)" }).getAttribute("aria-current")).toBe("true");
  await user.click(dialog.getByRole("button", { name: "Fabrikam (fabrikam.com)" }));
  expect(go.SwitchTenant).toHaveBeenCalledExactlyOnceWith(fabrikam);
  expect(await screen.findByText(/No vaults/)).toBeTruthy();
  expect(screen.queryByRole("tab")).toBeNull();
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(screen.getByRole("button", { name: "Fabrikam (fabrikam.com)" })).toBeTruthy();
});

// A menu would change on the first key that is pressed on it, and close every tab.
test("the tenant only changes once another one is chosen", async () => {
  const user = await open("payments-prod");
  const button = await screen.findByRole("button", { name: "Contoso (contoso.com)" });
  act(() => button.focus());
  await user.keyboard("f{ArrowDown}");
  expect(screen.queryByRole("dialog")).toBeNull();
  await user.keyboard("{Enter}");
  const dialog = within(await screen.findByRole("dialog", { name: "Change the tenant" }));
  await user.click(dialog.getByRole("button", { name: "Contoso (contoso.com)" })); // where the user is already
  expect(screen.queryByRole("dialog")).toBeNull();
  await user.click((await tenants(user)).getByRole("button", { name: "Cancel" }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(go.SwitchTenant).not.toHaveBeenCalled();
  expect(screen.getByRole("tab", { name: "payments-prod" })).toBeTruthy();
});

test.each(["Cancel", "Contoso (contoso.com)"])("giving up on another tenant with %s", async (way) => {
  go.SwitchTenant.mockReturnValue(new Promise(() => {}));
  const user = await open("payments-prod");
  const dialog = await tenants(user);
  const fabrikam = dialog.getByRole("button", { name: "Fabrikam (fabrikam.com)" });
  await user.click(fabrikam);
  expect(dialog.getByRole("status").textContent).toBe("Changing to Fabrikam (fabrikam.com)…");
  await user.click(fabrikam);
  expect(go.SwitchTenant).toHaveBeenCalledOnce();
  await user.click(dialog.getByRole("button", { name: way }));
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(cancelled).toContain("SwitchTenant");
  expect(go.Stay).toHaveBeenCalledOnce();
  expect(screen.getByRole("tab", { name: "payments-prod" })).toBeTruthy();
});

// What the former tenant has said is not for the next one, such as a vault's name.
test("a failure of the former tenant goes with it", async () => {
  const user = await open("payments-prod", "db-password");
  go.Copy.mockRejectedValueOnce(trouble(Reason.NoRole, { message: "Caller is not authorized. Vault: payments-prod" }));
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  await screen.findByText(/Vault: payments-prod/);
  go.Vaults.mockResolvedValue([]);
  await user.click((await tenants(user)).getByRole("button", { name: "Fabrikam (fabrikam.com)" }));
  await screen.findByText(/No vaults/);
  expect(document.body.textContent).not.toMatch(/payments-prod/);
});

test("a tenant that wants a sign-in first offers one, and the old one stays", async () => {
  go.SwitchTenant.mockRejectedValue(trouble(Reason.SignIn, { signIn: "there" }));
  go.SignIn.mockReturnValue(new Promise(() => {}));
  const user = start();
  const dialog = await tenants(user);
  await user.click(dialog.getByRole("button", { name: "Fabrikam (fabrikam.com)" }));
  await dialog.findByRole("alert");
  expect(dialog.getByRole("status").textContent).toBe("");
  expect(screen.getByRole("button", { name: "payments-prod" })).toBeTruthy();
  let fail!: () => void;
  go.SwitchTenant.mockImplementation(() => new Promise((_, reject) => (fail = () => reject(trouble(Reason.SignIn, { signIn: "there" })))));
  await user.click(dialog.getByRole("button", { name: "Fabrikam (fabrikam.com)" }));
  expect(dialog.queryByRole("alert")).toBeNull();
  await act(async () => fail());
  const alert = dialog.getByRole("alert");
  await user.click(within(alert).getByRole("button", { name: "Sign in" }));
  expect(go.SignIn).toHaveBeenCalledExactlyOnceWith("there");
});

test("signing out leaves nothing of the vaults", async () => {
  const user = start();
  await user.click(await screen.findByRole("button", { name: "payments-prod" }));
  await user.click(await screen.findByRole("row", { name: /^db-password/ }));
  await user.click(await screen.findByRole("button", { name: "Show value" }));
  expect(await screen.findByText("value of db-password")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Settings" }));
  await user.click(await screen.findByRole("button", { name: "Sign out" }));
  expect(await screen.findByRole("button", { name: "Sign in with your browser" })).toBeTruthy();
  expect(document.body.innerHTML).not.toMatch(/payments-prod|db-password/);
});

// Azure can take longer to answer than the user to change their mind.
test("only the newest state counts, whatever arrives last", async () => {
  let arrive!: (s: State) => void;
  go.Items.mockRejectedValue(trouble(Reason.OtherUser));
  go.UseCLI.mockImplementation(() => new Promise((resolve) => (arrive = resolve)));
  const user = await open("payments-prod");
  await user.click(await screen.findByRole("button", { name: "Continue with that account" }));
  const older = next({ ...ada, account: "grace@contoso.com" });
  await user.click(screen.getByRole("button", { name: "Settings" }));
  await user.click(await screen.findByRole("button", { name: "Sign out" }));
  await screen.findByRole("button", { name: "Sign in with your browser" });
  await act(async () => arrive(older));
  expect(screen.getByRole("button", { name: "Sign in with your browser" })).toBeTruthy();
  expect(screen.queryByRole("navigation")).toBeNull();
});

// What went wrong there can no longer be solved, and Go has forgotten how.
test("a problem does not outlive the session it is from", async () => {
  const user = await open("payments-prod", "db-password");
  for (const [call, button] of [
    [go.Copy, "Copy value"],
    [go.Reveal, "Show value"],
    [go.OpenPortal, "Open in the Azure portal"],
  ] as const) {
    call.mockRejectedValueOnce(trouble(Reason.SignIn, { signIn: "old", message: "prove that it is you" }));
    await user.click(within(screen.getByRole("region", { name: "db-password" })).getByRole("button", { name: button }));
    const alert = (await screen.findByText("Prove that it is you")).closest<HTMLElement>("[role=alert]")!;
    await user.click(within(alert).getByRole("button", { name: "Sign in" }));
    await waitFor(() => expect(screen.queryByText("Prove that it is you"), button).toBeNull());
  }
  expect(go.SignIn).toHaveBeenCalledTimes(3);
});

// The bar must not say that it is on its way either: Go does not go on with it.
test("a copy under way ends with the session", async () => {
  let fail!: (e: Error) => void;
  go.Copy.mockImplementation(() => new Promise((_, reject) => (fail = reject)));
  const user = await open("payments-prod", "db-password");
  await user.click(await screen.findByRole("button", { name: "Copy value" }));
  const status = () => within(screen.getByRole("complementary", { name: "Clipboard" })).getByRole("status").textContent;
  expect(status()).toBe("Copying db-password…");
  await user.click(screen.getByRole("button", { name: "Settings" }));
  await user.click(await screen.findByRole("button", { name: "Sign out" }));
  await screen.findByRole("button", { name: "Sign in with your browser" });
  expect(status()).toBe("");
  await act(async () => fail(trouble(Reason.Other)));
  expect(screen.queryByRole("alert")).toBeNull();
});

test("tenants that cannot be listed are not passed off as none", async () => {
  go.Tenants.mockRejectedValueOnce(trouble(Reason.Throttled));
  const user = start();
  expect(await screen.findByText(/other tenants are missing. Azure asks you to slow down/)).toBeTruthy();
  expect(screen.getByRole("button", { name: contoso })).toBeTruthy(); // its name is missing as well
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect((await tenants(user)).getByRole("button", { name: "Fabrikam (fabrikam.com)" })).toBeTruthy();
  expect(screen.queryByText(/missing/)).toBeNull();
});

test("a sign-in brings back the lists that were missing without it", async () => {
  go.Tenants.mockRejectedValueOnce(trouble(Reason.SignIn, { signIn: "tenants" }));
  go.Vaults.mockRejectedValueOnce(trouble(Reason.SignIn, { signIn: "vaults" }));
  const user = start();
  const footer = (await screen.findByText(/other tenants are missing. Azure wants you to sign in/)).closest("footer")!;
  await user.click(within(footer).getByRole("button", { name: "Sign in" }));
  expect(go.SignIn).toHaveBeenCalledExactlyOnceWith("tenants");
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
  expect(await screen.findByRole("button", { name: "Contoso (contoso.com)" })).toBeTruthy();
  expect(screen.queryByText(/missing/)).toBeNull();
});

// Anybody can call their tenant "Contoso" and invite somebody to it.
test("tenants are told apart by their domain", async () => {
  go.Tenants.mockResolvedValue([
    { id: contoso, name: "Contoso", domain: "contoso.com" },
    { id: fabrikam, name: "Contoso", domain: "c0ntoso.example" },
    { id: "3", name: "Nameless domain", domain: "" },
    { id: "4", name: "", domain: "only.example" },
    { id: "5", name: "", domain: "" },
  ]);
  const dialog = await tenants(start());
  expect(within(dialog.getByRole("list")).getAllByRole("button").map((b) => b.textContent)).toEqual([
    "Contoso (contoso.com)",
    "Contoso (c0ntoso.example)",
    "Nameless domain",
    "only.example",
    "5",
  ]);
});

// After a sign-in, Go has forgotten the lists that the window was reading.
test("signing in again as the same person reloads what is open", async () => {
  go.KeyDetails.mockRejectedValue(trouble(Reason.SignIn, { signIn: "again" }));
  const user = start();
  await user.click(await screen.findByRole("button", { name: "payments-prod" }));
  await user.click(await screen.findByRole("row", { name: /^signing/ }));
  const before = go.Items.mock.calls.length;
  await user.click(await screen.findByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(go.Items.mock.calls.length).toBe(2 * before));
  await waitFor(() => expect(go.Versions).toHaveBeenCalledTimes(2));
  expect(screen.getByRole("tab", { name: "payments-prod" })).toBeTruthy();
});

// That can take a while in a large vault, and nothing of it was wrong.
test("signing in again keeps everything in place until it has been read again", async () => {
  go.KeyDetails.mockRejectedValueOnce(trouble(Reason.SignIn, { signIn: "again" }));
  const user = await open("payments-prod", "signing");
  const button = await screen.findByRole("button", { name: "Sign in" });
  await screen.findByRole("group", { name: "Versions" });
  for (const call of [go.Items, go.Vaults, go.Tenants, go.Versions] as Mock[]) call.mockReturnValue(new Promise(() => {}));
  const look = () => [
    screen.getAllByRole("row").length,
    screen.getByRole("group", { name: "Versions" }).textContent,
    screen.getByRole("navigation").textContent,
    screen.getByRole("tabpanel").querySelector("header")!.textContent,
  ];
  const before = look();
  await user.click(button);
  await waitFor(() => expect(go.Items).toHaveBeenCalledTimes(6));
  expect(look()).toEqual(before);
  expect(screen.queryByRole("button", { name: "Sign in" })).toBeNull();
});
