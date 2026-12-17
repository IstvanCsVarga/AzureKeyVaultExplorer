import { useContext, useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { service } from "./api";
import { AppContext } from "./context";
import { enter, shortcut, useKeys, useLoad } from "./hooks";
import * as Icon from "./icons";
import { SettingsDialog } from "./SettingsDialog";
import { Sidebar } from "./Sidebar";
import { TenantDialog } from "./TenantDialog";
import { VaultView } from "./VaultView";

const scrollTo = (tab: HTMLElement | null) => tab?.scrollIntoView({ block: "nearest", inline: "nearest" });

/** Workspace is the window once somebody is signed in: vaults, and open ones in tabs. */
export function Workspace({ notices }: { notices: ReactNode }) {
  const app = useContext(AppContext);
  const vaults = useLoad("vaults", service.Vaults, { again: `${app.session.connection}` });
  const [tabs, setTabs] = useState<string[]>([]);
  const [active, setActive] = useState("");
  const [visits, setVisits] = useState(0);
  const [dialog, setDialog] = useState<"settings" | "tenants" | null>(null);
  const search = useRef<HTMLInputElement>(null);

  const show = (tab: string) => {
    setTabs((old) => (old.includes(tab) ? old : [...old, tab]));
    setActive(tab);
    setVisits((n) => n + 1);
  };
  // Vault names are the same in any case, so there is only one way to write them here.
  const open = (name: string) => {
    const tab = name.toLowerCase();
    if (tabs.includes(tab) || vaults.value?.some((v) => v.name.toLowerCase() === tab)) return show(tab);
    void service.AllowVault(tab).then((yes) => yes && show(tab), app.fail); // the user is asked about this one
  };
  const close = (tab: string) => {
    const at = tabs.indexOf(tab);
    const left = tabs.filter((t) => t !== tab);
    setTabs(left);
    if (tab === active) setActive(left[Math.min(at, left.length - 1)] ?? "");
  };
  // The first thing to do, also after the last tab is closed, is to open a vault.
  useEffect(() => {
    if (!active) search.current?.focus();
  }, [active]);
  useKeys({
    "mod+k": () => enter(search.current),
    "mod+w": () => active && close(active),
    "mod+,": () => setDialog("settings"),
  });
  // As screen readers expect of tabs: the arrow keys go to one, Enter opens it.
  const keys = (e: KeyboardEvent<HTMLElement>) => {
    const all = [...e.currentTarget.querySelectorAll<HTMLElement>("[role=tab]")];
    const at = all.indexOf(e.target as HTMLElement);
    if (e.key === "Delete" || e.key === "Backspace") return close(tabs[at]);
    const to = { ArrowLeft: at - 1, ArrowRight: at + 1, Home: 0, End: -1 }[e.key];
    if (to === undefined) return;
    e.preventDefault(); // scrolling
    all.at(to % all.length)!.focus();
  };

  return (
    <div className="workspace">
      <Sidebar vaults={vaults} active={active} open={open} search={search} ask={setDialog} />
      <main>
        <div className="tabs" role="tablist" aria-label="Open vaults" onKeyDown={keys}>
          {tabs.map((tab) => (
            <div key={tab} className="tab" data-active={tab === active} ref={tab === active ? scrollTo : undefined} onAuxClick={(e) => e.button === 1 && close(tab)}>
              <button role="tab" aria-selected={tab === active} aria-keyshortcuts="Delete" tabIndex={tab === active ? 0 : -1} onClick={() => setActive(tab)} title={tab}>
                {tab}
              </button>
              {/* Only for the mouse. A list of tabs has no place for other buttons. */}
              <button className="quiet" aria-hidden="true" tabIndex={-1} title={`Close ${tab}${tab === active ? ` (${shortcut("mod", "W")})` : ""}`} onClick={() => close(tab)}>
                <Icon.Close />
              </button>
            </div>
          ))}
        </div>
        <div className="notices">{notices}</div>
        {tabs.map((tab) => (
          <VaultView key={tab} name={tab} vault={vaults.value && (vaults.value.find((v) => v.name.toLowerCase() === tab) ?? null)} active={tab === active} visits={visits} />
        ))}
        {!active && (
          <div className="empty">
            <Icon.Vault />
            <h1>Open a vault</h1>
            <p>
              Choose one on the left, or press <kbd>{shortcut("mod", "K")}</kbd> and type a part of its name.
            </p>
          </div>
        )}
      </main>
      {dialog === "settings" && <SettingsDialog close={() => setDialog(null)} />}
      {dialog === "tenants" && <TenantDialog close={() => setDialog(null)} />}
    </div>
  );
}
