import { screen, waitFor, within } from "@testing-library/react";
import { expect, test } from "vitest";
import { Method, Reason } from "./api";
import { ada, cancelled, contoso, fabrikam, go, nobody, trouble } from "./test/go";
import { later, start } from "./test/setup";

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
  done({ ...ada, method: Method.MethodBrowser });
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
  go.UseCLI.mockRejectedValueOnce(trouble(Reason.NoCLI));
  const user = start();
  const button = await screen.findByRole("button", { name: "Use the Azure CLI" });
  await user.click(button);
  expect(await screen.findByText("The Azure CLI is not installed")).toBeTruthy();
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
  await user.selectOptions(await screen.findByRole("combobox", { name: "Tenant" }), "Fabrikam");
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
  await user.selectOptions(tenant, "Fabrikam");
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

// After a sign-in, Go has forgotten the lists that the window was reading.
test("signing in again as the same person reloads what is open", async () => {
  go.KeyDetails.mockRejectedValue(trouble(Reason.SignIn, { signIn: "again" }));
  const user = start();
  await user.click(await screen.findByRole("button", { name: "payments-prod" }));
  await user.click(await screen.findByRole("row", { name: /^signing/ }));
  const before = go.Items.mock.calls.length;
  await user.click(await screen.findByRole("button", { name: "Sign in" }));
  await waitFor(() => expect(go.Items.mock.calls.length).toBe(2 * before));
  expect(screen.getByRole("tab", { name: "payments-prod" })).toBeTruthy();
});
