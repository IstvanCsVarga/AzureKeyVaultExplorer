import { act, screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { Method, Reason, type State } from "./api";
import { ada, cancelled, contoso, fabrikam, go, next, nobody, trouble } from "./test/go";
import { later, open, start } from "./test/setup";

const problem = (reason: Reason, more = {}) => trouble(reason, more).cause as NonNullable<typeof ada.problem>;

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
  const user = start();
  await user.click(await screen.findByRole("button", { name: "Sign in with your browser" }));
  await user.click(await screen.findByRole("button", { name: "Cancel" }));
  expect(cancelled).toContain("SignIn");
  expect(screen.queryByRole("dialog")).toBeNull();

  go.SignIn.mockRejectedValueOnce(trouble(Reason.Other, { message: "your administrator has blocked this" }));
  await user.click(screen.getByRole("button", { name: "Sign in with your browser" }));
  expect(await screen.findByText("Your administrator has blocked this")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByRole("button", { name: "payments-prod" })).toBeTruthy();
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
  await user.selectOptions(await screen.findByRole("combobox", { name: "Tenant" }), "Fabrikam (fabrikam.com)");
  expect(go.SwitchTenant).toHaveBeenCalledExactlyOnceWith(fabrikam);
  expect(await screen.findByText(/No vaults/)).toBeTruthy();
  expect(screen.queryByRole("tab")).toBeNull();
});

test("a tenant that wants a sign-in first offers one, and the old one stays", async () => {
  go.SwitchTenant.mockRejectedValue(trouble(Reason.SignIn, { signIn: "there" }));
  go.SignIn.mockReturnValue(new Promise(() => {}));
  const user = start();
  const tenant = await screen.findByRole<HTMLSelectElement>("combobox", { name: "Tenant" });
  await waitFor(() => expect(within(tenant).getAllByRole("option")).toHaveLength(2));
  await user.selectOptions(tenant, fabrikam);
  const alert = await screen.findByRole("alert");
  expect(tenant.value).toBe(contoso);
  expect(screen.getByRole("button", { name: "payments-prod" })).toBeTruthy();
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
  go.SwitchTenant.mockImplementation(() => new Promise((resolve) => (arrive = resolve)));
  const user = start();
  const tenant = await screen.findByRole<HTMLSelectElement>("combobox", { name: "Tenant" });
  await waitFor(() => expect(within(tenant).getAllByRole("option")).toHaveLength(2));
  await user.selectOptions(tenant, fabrikam);
  const older = next({ ...ada, tenant: fabrikam });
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
  expect(screen.getByRole("status").textContent).toBe("Copying db-password…");
  await user.click(screen.getByRole("button", { name: "Settings" }));
  await user.click(await screen.findByRole("button", { name: "Sign out" }));
  await screen.findByRole("button", { name: "Sign in with your browser" });
  expect(screen.getByRole("status").textContent).toBe("");
  await act(async () => fail(trouble(Reason.Other)));
  expect(screen.queryByRole("alert")).toBeNull();
});

test("tenants that cannot be listed are not passed off as none", async () => {
  go.Tenants.mockRejectedValueOnce(trouble(Reason.Throttled));
  const user = start();
  expect(await screen.findByText(/other tenants are missing. Azure asks you to slow down/)).toBeTruthy();
  await user.click(screen.getByRole("button", { name: "Try again" }));
  const tenant = screen.getByRole("combobox", { name: "Tenant" });
  await waitFor(() => expect(within(tenant).getAllByRole("option")).toHaveLength(2));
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
  start();
  const tenant = await screen.findByRole("combobox", { name: "Tenant" });
  await waitFor(() =>
    expect(within(tenant).getAllByRole("option").map((o) => o.textContent)).toEqual(["Contoso (contoso.com)", "Contoso (c0ntoso.example)", "Nameless domain", "only.example", "5"]),
  );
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
