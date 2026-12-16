import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import { problem, service, until, type Problem, type Settings, type State } from "./api";
import { ClipboardBar, type Copied } from "./ClipboardBar";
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

/** Dropped files and links would otherwise open in place of the app. */
function useNoDrops() {
  useEffect(() => {
    const refuse = (e: Event) => e.preventDefault();
    window.addEventListener("dragover", refuse);
    window.addEventListener("drop", refuse);
    return () => {
      window.removeEventListener("dragover", refuse);
      window.removeEventListener("drop", refuse);
    };
  }, []);
}

export default function App() {
  const [settings, setSettings] = useState<Settings>();
  const [session, setSession] = useState<State>();
  const [connection, setConnection] = useState(0);
  const [asking, setAsking] = useState<string | null>(null); // what the browser is open for
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const [copied, setCopied] = useState<Copied | null>(null);
  const copies = useRef(0);
  useTheme(settings?.theme);
  useNoDrops();

  const fail = useCallback((e: unknown) => setTrouble(problem(e)), []);
  const enter = useCallback((s: State) => {
    setSession(s);
    setConnection((n) => n + 1);
    setAsking(null);
    setTrouble(s.problem);
  }, []);

  useEffect(() => {
    const stop = new AbortController();
    const unless = <T,>(then: (v: T) => void) => (v: T) => stop.signal.aborted || then(v);
    until(stop.signal, service.Settings()).then(unless(setSettings), unless(fail));
    until(stop.signal, service.Start()).then(unless(enter), unless(fail));
    return () => stop.abort();
  }, []);

  const tenants = useLoad(session?.signedIn ? `${session.account} ${connection}` : "", service.Tenants);

  if (!settings || !session) return trouble ? <Trouble problem={trouble} /> : <Starting />;

  const app: AppState = {
    settings,
    session,
    connection,
    tenants,
    signIn: (ask = "") => setAsking(ask),
    takeCLI: () => void service.UseCLI().then(enter, fail),
    enter,
    copy: (vault, name, version, part = "") => {
      const mine = ++copies.current;
      const show = (c: Copied) => mine === copies.current && setCopied(c); // only the last one counts
      show({ name });
      service.Copy(vault, name, version, part).then(
        (seconds) => show({ name, until: seconds ? Date.now() + seconds * 1000 : Infinity }),
        (e) => show({ name, problem: problem(e) }),
      );
    },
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
      <ClipboardBar copied={copied} change={setCopied} />
      {asking !== null && <SignIn ask={asking} close={() => setAsking(null)} />}
    </AppContext.Provider>
  );
}

const Starting = () => (
  <main className="starting" aria-busy="true">
    Connecting to Azure
  </main>
);
