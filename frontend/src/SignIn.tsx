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
        <Icon.Mark />
        <h1>Strongroom</h1>
        <p>Find, read and copy what your Azure key vaults hold.</p>
        <button className="primary" autoFocus onClick={() => app.signIn()}>
          Sign in with your browser
        </button>
        <button onClick={app.takeCLI}>{app.askingCLI ? "Asking the Azure CLI…" : "Use the Azure CLI"}</button>
        <small>
          The browser opens Microsoft's own sign-in page. If you have run “az login” on this computer, the Azure CLI's session works as well. Strongroom talks to
          Azure, and asks GitHub whether there is a newer version.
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
  // Go may have been faster, so it says who is signed in now.
  const cancel = () => {
    close();
    void service.Stay().then(app.enter);
  };
  const failed = !busy && problem;
  return (
    <Dialog title={failed ? "The sign-in did not work" : "Finish signing in in your browser"} close={cancel}>
      {failed ? (
        <Trouble problem={problem} retry={reload} />
      ) : (
        <p>Microsoft's sign-in page is open there. It may say “Microsoft Azure CLI”, because Strongroom signs in under that name. As soon as you are done, Strongroom goes on by itself.</p>
      )}
      <div className="buttons">
        <button onClick={cancel}>{failed ? "Close" : "Cancel"}</button>
      </div>
    </Dialog>
  );
}
