import { useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { service } from "./api";
import { AppContext } from "./context";
import { enter, shortcut, useKeys, useLoad } from "./hooks";
import * as Icon from "./icons";
import { SettingsDialog } from "./SettingsDialog";
import { Sidebar } from "./Sidebar";
import { VaultView } from "./VaultView";

const scrollTo = (tab: HTMLElement | null) => tab?.scrollIntoView({ block: "nearest", inline: "nearest" });

/** Workspace is the window once somebody is signed in: vaults, and open ones in tabs. */
export function Workspace({ notices }: { notices: ReactNode }) {
  const app = useContext(AppContext);
  const vaults = useLoad(`${app.session.connection}`, service.Vaults);
  const [tabs, setTabs] = useState<string[]>([]);
  const [active, setActive] = useState("");
  const [settings, setSettings] = useState(false);
  const search = useRef<HTMLInputElement>(null);

  const show = (tab: string) => {
    setTabs((old) => (old.includes(tab) ? old : [...old, tab]));
    setActive(tab);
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
    "mod+,": () => setSettings(true),
  });

  return (
    <div className="workspace">
      <Sidebar vaults={vaults} active={active} open={open} search={search} settings={() => setSettings(true)} />
      <main>
        <div className="tabs" role="tablist" aria-label="Open vaults">
          {tabs.map((tab) => (
            <div key={tab} className="tab" data-active={tab === active} ref={tab === active ? scrollTo : undefined} onAuxClick={(e) => e.button === 1 && close(tab)}>
              <button role="tab" aria-selected={tab === active} onClick={() => setActive(tab)} title={tab}>
                {tab}
              </button>
              <button className="quiet" aria-label={`Close ${tab}`} title={`Close (${shortcut("mod", "W")})`} onClick={() => close(tab)}>
                <Icon.Close />
              </button>
            </div>
          ))}
        </div>
        <div className="notices">{notices}</div>
        {tabs.map((tab) => (
          <VaultView key={tab} name={tab} vault={vaults.value?.find((v) => v.name.toLowerCase() === tab)} active={tab === active} />
        ))}
        {!active && (
          <div className="empty">
            <Icon.Vault />
            <h2>Open a vault</h2>
            <p>
              Choose one on the left, or press <kbd>{shortcut("mod", "K")}</kbd> and type a part of its name.
            </p>
          </div>
        )}
      </main>
      {settings && <SettingsDialog close={() => setSettings(false)} />}
    </div>
  );
}
