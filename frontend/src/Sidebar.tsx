import { useContext, useState, type KeyboardEvent, type RefObject } from "react";
import { service, type Vault } from "./api";
import { AppContext } from "./context";
import { mac, shortcut, useSearch, useWhen, type Loaded } from "./hooks";
import * as Icon from "./icons";
import { Trouble } from "./Trouble";

/** typed are the attributes of every field, so that nothing that is typed is kept, checked or changed. */
export const typed = { autoComplete: "off", autoCorrect: "off", autoCapitalize: "off", spellCheck: false } as const;

/** possible says whether Azure would allow this name for a vault. */
const possible = (name: string) => /^(?!.*--)[a-z][a-z0-9-]{1,22}[a-z0-9]$/i.test(name);

type Props = {
  vaults: Loaded<Vault[] | null>;
  active: string;
  open: (name: string) => void;
  search: RefObject<HTMLInputElement | null>;
  settings: () => void;
};

export function Sidebar({ vaults, active, open, search, settings }: Props) {
  const app = useContext(AppContext);
  const [query, setQuery] = useState("");
  const wanted = query.trim();
  const { found, settled } = useSearch(query, () => service.FindVaults(wanted), [vaults.value]);

  const all = vaults.value ?? [];
  const pins = [...(app.settings.pins ?? [])].sort();
  const listed = (name: string) => all.some((v) => v.name.toLowerCase() === name.toLowerCase());
  const matches = all.filter((v) => !found || found.has(v.name));
  const groups = new Map<string, string[]>();
  const pinned = found ? pins.filter((p) => !listed(p) && p.includes(wanted.toLowerCase())) : pins;
  if (pinned.length) groups.set("Pinned", pinned);
  // Azure keeps some subscriptions' names to itself. Those go last, with their ID.
  const unnamed = new Set(all.filter((v) => v.subscription === v.subscriptionId).map((v) => v.subscription));
  const order = (a: string, b: string) => Number(unnamed.has(a)) - Number(unnamed.has(b)) || a.localeCompare(b);
  for (const subscription of [...new Set(matches.map((v) => v.subscription))].sort(order)) {
    const names = matches.filter((v) => v.subscription === subscription).map((v) => v.name);
    groups.set(subscription, names.sort());
  }
  const byName = possible(wanted) && !listed(wanted) && !pins.includes(wanted.toLowerCase());
  const names = [...groups.values()].flat();
  const first = wanted && (names.find((n) => n.toLowerCase() === wanted.toLowerCase()) ?? names[0] ?? (byName ? wanted : ""));

  const go = (name: string) => {
    setQuery("");
    open(name);
  };
  const openFirst = useWhen(settled && !vaults.busy, () => first && go(first));
  const keys = (e: KeyboardEvent) => {
    if (e.key === "Enter") openFirst();
    if (e.key === "Escape") {
      setQuery("");
      e.stopPropagation(); // it also closes things in the open vault
    }
  };

  return (
    <nav className="sidebar" aria-label="Vaults">
      <header>
        <label className="search">
          <Icon.Search />
          <input ref={search} type="search" {...typed} maxLength={256} aria-label="Find a vault" placeholder="Find a vault" value={query} onChange={(e) => setQuery(e.target.value)} onKeyDown={keys} />
          {!query && <kbd>{shortcut("mod", "K")}</kbd>}
        </label>
      </header>
      <div className="vaults">
        {[...groups].map(([group, names]) => (
          <section key={group} role="group" aria-label={group}>
            <h3 title={group}>{group}</h3>
            {names.map((name) => (
              <div key={name} className="vault" data-active={name.toLowerCase() === active}>
                <button onClick={() => go(name)} title={name}>
                  <Icon.Vault />
                  <span>{name}</span>
                </button>
                {name === first && <Enter />}
                <Pin name={name} />
              </div>
            ))}
          </section>
        ))}
        {byName && (
          <button className="by-name" onClick={() => go(wanted)}>
            Open <b>{wanted}</b> by name {wanted === first && <Enter />}
          </button>
        )}
        {vaults.busy && !vaults.value && <Skeleton />}
        {vaults.problem && <Trouble problem={vaults.problem} retry={vaults.reload} />}
        {vaults.value !== undefined && !all.length && !wanted && (
          <p className="hint">
            No vaults are listed for you in this tenant. You may still have access to one. If you know its name, type it above.
          </p>
        )}
        {wanted && found && !groups.size && !byName && <p className="hint">No vault matches.</p>}
      </div>
      <Account settings={settings} />
    </nav>
  );
}

/** Enter marks what the key would open. */
const Enter = () => <kbd aria-hidden="true">{mac ? "↩" : "Enter"}</kbd>;

function Pin({ name }: { name: string }) {
  const app = useContext(AppContext);
  const pinned = !!app.settings.pins?.some((p) => p.toLowerCase() === name.toLowerCase());
  const label = `${pinned ? "Unpin" : "Pin"} ${name}`;
  return (
    <button className="quiet pin" aria-label={label} title={label} data-pinned={pinned} onClick={() => void app.save(service.SetPinned(name, !pinned)).then(null, app.fail)}>
      {pinned ? <Icon.Pinned /> : <Icon.Pin />}
    </button>
  );
}

function Account({ settings }: { settings: () => void }) {
  const app = useContext(AppContext);
  const [going, setGoing] = useState("");
  const here = app.session.tenant;
  const tenants = app.tenants.value ?? [];
  const change = (id: string) => {
    setGoing(id);
    service.SwitchTenant(id).then(app.enter, (e) => {
      setGoing("");
      app.fail(e);
    });
  };
  return (
    <footer>
      <div>
        <label className="select">
          <select aria-label="Tenant" value={going || here} disabled={!!going} onChange={(e) => change(e.target.value)}>
            {!tenants.some((t) => t.id === here) && <option value={here}>{here}</option>}
            {tenants.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name || t.domain || t.id}
              </option>
            ))}
          </select>
          <Icon.Chevron />
        </label>
        <small title={app.session.account}>{app.session.account}</small>
      </div>
      {app.settings.demo && <span className="badge">Demo</span>}
      <button className="quiet" aria-label="Settings" title={`Settings (${shortcut("mod", ",")})`} onClick={settings}>
        <Icon.Sliders />
      </button>
    </footer>
  );
}

const Skeleton = () => (
  <div className="skeleton" aria-busy="true" aria-label="Loading the vaults">
    {[64, 48, 72, 56, 40, 60].map((width, i) => (
      <i key={i} style={{ width: `${width}%` }} />
    ))}
  </div>
);
