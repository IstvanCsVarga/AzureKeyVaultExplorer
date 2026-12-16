import { useContext } from "react";
import { Reason, type Problem } from "./api";
import { AppContext, type App } from "./context";
import * as Icon from "./icons";

type Help = { title: string; text: string; action?: { label: string; run: () => void } };

/** help says what a problem means and what the user can do about it. */
export function help(p: Problem, vault: string, app: App): Help {
  const signIn = (label: string) => ({ label, run: () => app.signIn(p.signIn) });
  switch (p.reason) {
    case Reason.NoRole:
      return {
        title: "You don't have access to this",
        text: "The vault uses Azure roles, and none of yours allows this. Ask someone who manages it for the role Key Vault Secrets User, or Key Vault Reader if you only need the names.",
      };
    case Reason.NoPolicy:
      return {
        title: "You don't have access to this",
        text: "The vault uses access policies, and you are not in them. Ask someone who manages it to add you with the permissions Get and List.",
      };
    case Reason.Firewall:
      return {
        title: "The vault's firewall keeps you out",
        text: `It does not accept ${p.address ? `your address, ${p.address}` : "the address you connect from"}. Connect through a network that it accepts, or ask for your address to be added.`,
      };
    case Reason.PrivateOnly:
      return {
        title: "This vault only takes private connections",
        text: "Connect to your company's network or VPN, then try again.",
      };
    case Reason.WrongTenant: {
      const tenant = app.tenants.value?.find((t) => t.id === p.tenant)?.name || "another tenant";
      return {
        title: `This vault belongs to ${tenant}`,
        text: p.signIn
          ? `${tenant === "another tenant" ? "That tenant" : tenant} wants you to sign in once. You stay in the tenant that you are in now.`
          : "Switch to that tenant in the menu at the bottom left, then open the vault again.",
        action: p.signIn ? signIn(tenant === "another tenant" ? "Sign in there" : `Sign in to ${tenant}`) : undefined,
      };
    }
    case Reason.Unreachable:
      return {
        title: vault ? `No answer from ${vault}` : "No answer from Azure",
        text: vault
          ? "Check your connection and the vault's name. A vault that was deleted, or that only a private network knows, looks the same."
          : "Check your connection, then try again.",
      };
    case Reason.Intercepted:
      return {
        title: "Something on your network answers instead of Azure",
        text: "That is often a proxy, or a network that wants you to sign in first. Open any page in your browser to find out.",
      };
    case Reason.NotFound:
      return { title: "It is not there any more", text: "Somebody may have deleted it. Refresh the vault to see what is left." };
    case Reason.Disabled:
      return { title: "This version is disabled", text: "Azure only gives out values that are enabled." };
    case Reason.Throttled:
      return { title: "Azure asks you to slow down", text: "The vault is getting too many requests. Wait a few seconds, then try again." };
    case Reason.SignIn:
      return { title: "Azure wants you to sign in", text: capital(p.message), action: signIn("Sign in") };
    case Reason.NoCLI:
      return { title: "The Azure CLI is not installed", text: "You can sign in with your browser instead.", action: signIn("Sign in with your browser") };
    case Reason.OtherUser:
      return {
        title: "The Azure CLI has changed to another account",
        text: `${capital(p.message)}. Continue with that account, or change back with "az login".`,
        action: { label: "Continue with that account", run: app.takeCLI },
      };
    default:
      return { title: "That did not work", text: capital(p.message) };
  }
}

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

export function Trouble({ problem, vault = "", retry }: { problem: Problem; vault?: string; retry?: () => void }) {
  const { title, text, action } = help(problem, vault, useContext(AppContext));
  return (
    <div className="trouble" role="alert">
      <Icon.Warning />
      <div>
        <h3>{title}</h3>
        <p>{text}</p>
        {(action || retry) && (
          <div className="buttons">
            {action && (
              <button className="primary" onClick={action.run}>
                {action.label}
              </button>
            )}
            {retry && <button onClick={retry}>Try again</button>}
          </div>
        )}
        {problem.message && !text.includes(capital(problem.message)) && (
          <details>
            <summary>Details</summary>
            <pre>{problem.message}</pre>
          </details>
        )}
      </div>
    </div>
  );
}

/** Notice is a line at the top that stays until it is dismissed. */
export function Notice({ text, problem, close }: { text?: string; problem?: Problem; close: () => void }) {
  return (
    <div className="notice">
      {problem ? <Trouble problem={problem} /> : <p role="status">{capital(text!)}</p>}
      <button className="quiet" aria-label="Dismiss" title="Dismiss" onClick={close}>
        <Icon.Close />
      </button>
    </div>
  );
}
