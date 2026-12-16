import { useContext, useEffect, type ReactNode } from "react";
import { service } from "./api";
import { AppContext } from "./context";
import { Dialog } from "./Dialog";
import { useLoad } from "./hooks";
import * as Icon from "./icons";
import { Trouble } from "./Trouble";

/** Welcome is what the window shows while nobody is signed in. */
export function Welcome({ notices }: { notices: ReactNode }) {
  const app = useContext(AppContext);
  return (
    <main className="welcome">
      <div className="notices">{notices}</div>
      <section>
        <Icon.Vault />
        <h1>Strongroom</h1>
        <p>Find, read and copy what your Azure key vaults hold.</p>
        <button className="primary" autoFocus onClick={() => app.signIn()}>
          Sign in with your browser
        </button>
        <button onClick={app.takeCLI}>{app.askingCLI ? "Asking the Azure CLI…" : "Use the Azure CLI"}</button>
        <small>
          The browser opens Microsoft's own sign-in page. If you have run “az login” on this computer, the Azure CLI's session works as well. Strongroom talks to
          Azure and to nobody else.
        </small>
      </section>
    </main>
  );
}

/** SignIn waits while the user is in the browser. */
export function SignIn({ ask, close }: { ask: string; close: () => void }) {
  const app = useContext(AppContext);
  const { value, problem, busy, reload } = useLoad(`sign in ${ask}`, () => service.SignIn(ask));
  useEffect(() => {
    if (!value) return;
    app.enter(value);
    close();
  }, [value]);
  const failed = !busy && problem;
  return (
    <Dialog title={failed ? "You are not signed in" : "Finish signing in in your browser"} close={close}>
      {failed ? <Trouble problem={problem} retry={reload} /> : <p>Microsoft's sign-in page is open there. Strongroom goes on by itself as soon as you are done.</p>}
      <div className="buttons">
        <button onClick={close}>{failed ? "Close" : "Cancel"}</button>
      </div>
    </Dialog>
  );
}
