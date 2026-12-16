import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { problem, service, until, type Problem, type Settings, type State } from "./api";
import { ClipboardBar, useClipboard } from "./ClipboardBar";
import { AppContext, type App as AppState } from "./context";
import { useLoad } from "./hooks";
import { SignIn, Welcome } from "./SignIn";
import { Notice, Trouble } from "./Trouble";
import { Workspace } from "./Workspace";

/** useTheme follows the system unless the user has chosen. */
function useTheme(setting = "system") {
  useLayoutEffect(() => {
    const dark = matchMedia("(prefers-color-scheme: dark)");
    const apply = () => (document.documentElement.dataset.theme = setting === "system" ? (dark.matches ? "dark" : "light") : setting);
    apply();
    dark.addEventListener("change", apply);
    return () => dark.removeEventListener("change", apply);
  }, [setting]);
}

/**
 * Dropped files and links would otherwise open in place of the app. And what is
 * dragged away, such as a selection with a secret in it, would end up elsewhere.
 */
function useNoDrags() {
  useEffect(() => {
    const refuse = (e: Event) => e.preventDefault();
    const events = ["dragstart", "dragover", "drop"];
    events.forEach((e) => window.addEventListener(e, refuse));
    return () => events.forEach((e) => window.removeEventListener(e, refuse));
  }, []);
}

export default function App() {
  const [settings, setSettings] = useState<Settings>();
  const [session, setSession] = useState<State>();
  const [asking, setAsking] = useState<string | null>(null); // what the browser is open for
  const [askingCLI, setAskingCLI] = useState(false);
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const { copy, ...clipboard } = useClipboard();
  const newest = useRef(-1);
  useTheme(settings?.theme);
  useNoDrags();

  const fail = useCallback((e: unknown) => setTrouble(problem(e)), []);
  const enter = useCallback((s: State) => {
    if (s.connection < newest.current) return; // it took longer than a later one
    if (s.connection > newest.current) {
      newest.current = s.connection;
      setSession(s);
      setTrouble(null); // Go has forgotten how to solve the old ones
      clipboard.forget();
    }
    if (s.problem) setTrouble(s.problem);
  }, []);

  useEffect(() => {
    const stop = new AbortController();
    const unless = <T,>(then: (v: T) => void) => (v: T) => stop.signal.aborted || then(v);
    until(stop.signal, service.Settings()).then(unless(setSettings), unless(fail));
    until(stop.signal, service.Start()).then(unless(enter), unless(fail));
    return () => stop.abort();
  }, []);

  const tenants = useLoad(session?.signedIn ? `${session.connection}` : "", service.Tenants);

  if (!settings || !session) return trouble ? <Trouble problem={trouble} /> : <Starting />;

  const app: AppState = {
    settings,
    session,
    tenants,
    signIn: (ask = "") => setAsking(ask),
    takeCLI: () => {
      if (askingCLI) return;
      setAskingCLI(true);
      void service.UseCLI().then(enter, fail).then(() => setAskingCLI(false));
    },
    askingCLI,
    enter,
    copy,
    fail,
    save: (call) =>
      call.then(
        () => service.Settings().then(setSettings, fail),
        (e) => {
          throw problem(e);
        },
      ),
  };
  const notices = (
    <>
      {settings.notice && <Notice text={settings.notice} close={() => setSettings({ ...settings, notice: "" })} />}
      {trouble && <Notice problem={trouble} close={() => setTrouble(null)} />}
    </>
  );

  return (
    <AppContext.Provider value={app}>
      {session.signedIn ? <Workspace key={`${session.tenant} ${session.account}`} notices={notices} /> : <Welcome notices={notices} />}
      <ClipboardBar {...clipboard} />
      {asking !== null && <SignIn ask={asking} close={() => setAsking(null)} />}
    </AppContext.Provider>
  );
}

const Starting = () => (
  <main className="starting" aria-busy="true">
    Connecting to Azure
  </main>
);
