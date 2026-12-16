import type { CancellablePromise } from "@wailsio/runtime";
import { useContext, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Kind, Reason, service, type Item, type Vault } from "./api";
import { AppContext } from "./context";
import { Details } from "./Details";
import { enter, shortcut, useKeys, useSearch, useWhen } from "./hooks";
import * as Icon from "./icons";
import { id, kinds, plural, sorted, together, useItems, type Order } from "./items";
import { SecretDialog } from "./SecretDialog";
import { typed } from "./Sidebar";
import { Table, type TableHandle } from "./Table";
import { capital, help, Trouble } from "./Trouble";

const pause = 10_000; // between two looks at whether a vault lets the user in by now
const patience = 600_000; // which is what Azure says that new roles can take

type Props = {
  name: string;
  vault?: Vault | null; // null if Azure does not list it
  active: boolean;
  visits: number; // changes when the user opens a vault
};

/** VaultView is an open vault. While another tab is active it stays, but hidden. */
export function VaultView({ name, vault, active, visits }: Props) {
  const app = useContext(AppContext);
  const { lists, again, refresh, changed } = useItems(name, app.session.connection);
  const [kind, setKind] = useState(Kind.$zero);
  const [query, setQuery] = useState("");
  const [regex, setRegex] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [order, setOrder] = useState<Order>({ by: "name", down: false });
  const [selected, select] = useState("");
  const [creating, setCreating] = useState(false);
  const [saved, setSaved] = useState<Item>();
  const search = useRef<HTMLInputElement>(null);
  const reload = useRef<HTMLButtonElement>(null);
  const table = useRef<TableHandle>(null);

  const everything = useMemo(() => together(lists), [lists[Kind.Secret], lists[Kind.Key], lists[Kind.Certificate]]);
  const { found, problem, settled } = useSearch(query, () => service.FindItems(name, query, { regex, caseSensitive }), [regex, caseSensitive, everything]);
  const shown = useMemo(
    () => sorted(everything.filter((i) => (!kind || i.kind === kind) && (!found || found.has(id(i)))), order),
    [everything, kind, found, order],
  );
  const item = shown.find((i) => id(i) === selected);

  const wanted = kind ? [kind] : kinds;
  const busy = wanted.some((k) => lists[k].busy);
  const broken = wanted.filter((k) => lists[k].problem);
  const reasons = new Set(broken.map((k) => lists[k].problem!.reason));
  // Nothing to show, for one reason: say that instead of an empty table.
  const refused = broken.length === wanted.length && reasons.size === 1 && !wanted.some((k) => lists[k].items.length) && lists[broken[0]].problem;

  // What the user has just changed about the vault takes Azure a while.
  const [allowed, setAllowed] = useState<{ reason: Reason; until: number } | null>(null);
  const waiting = allowed && Date.now() < allowed.until && (refused ? refused.reason === allowed.reason : busy && !wanted.some((k) => lists[k].items.length)) ? allowed.reason : null;
  useEffect(() => {
    if (!waiting || busy) return;
    const timer = setTimeout(refresh, pause);
    return () => clearTimeout(timer);
  }, [waiting, busy]);
  const [allowing, setAllowing] = useState(false);
  const allow = (label: string, reason: Reason, change: (vault: string) => CancellablePromise<boolean>) => ({
    label: allowing ? "Asking Azure…" : label,
    run: () => {
      if (allowing) return;
      setAllowing(true);
      const done = (yes?: boolean) => {
        setAllowing(false);
        if (!yes) return;
        setAllowed({ reason, until: Date.now() + patience });
        refresh();
      };
      change(name).then(done, (e) => {
        done();
        app.fail(e);
      });
    },
  });
  // Only a vault that Azure lists can be changed, and firewalls only know IPv4.
  const fix = !vault
    ? undefined
    : refused && refused.reason === Reason.NoRole
      ? allow("Give yourself access", Reason.NoRole, service.GrantAccess)
      : refused && refused.reason === Reason.Firewall && /^[\d.]+$/.test(refused.address)
        ? allow("Let this address through", Reason.Firewall, service.AllowAddress)
        : undefined;

  const nothing = (waiting || !!refused) && !kind; // also nothing to search in
  useEffect(() => {
    if (active) (nothing ? reload : search).current?.focus();
  }, [active, visits]);
  // What was selected is not what the user is looking for now.
  const type = (text: string) => {
    setQuery(text);
    select("");
  };
  // These are about the search, so the user can go on typing afterwards.
  const toggle = (set: (on: (was: boolean) => boolean) => void) => () => {
    set((was) => !was);
    search.current?.focus();
  };
  const clear = () => {
    setQuery("");
    search.current?.focus();
  };
  const create = () => nothing || setCreating(true);
  const save = (secret?: Item, older?: boolean) => {
    setSaved(secret);
    changed(older ? undefined : secret);
  };
  const created = (secret?: Item) => {
    save(secret);
    if (!secret) return;
    // Nothing that the user was looking for before may hide it.
    setQuery("");
    if (kind !== Kind.Secret) setKind(Kind.$zero);
    select(id(secret));
  };
  useKeys(
    active
      ? {
          "mod+n": create,
          "mod+f": () => enter(search.current),
          "mod+r": refresh,
          f5: refresh,
          escape: () => (selected ? select("") : setQuery("")),
        }
      : {},
  );
  const asked = JSON.stringify([query, regex, caseSensitive, kind, order]);
  const toTable = useWhen(settled && (!busy || shown.length > 0), asked, () => table.current?.enter());
  const keys = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "Enter") {
      e.preventDefault();
      toTable();
    }
  };

  return (
    <section className="open-vault" role="tabpanel" hidden={!active} aria-label={name}>
      <header>
        <div>
          <h1>{name}</h1>
          <p>
            {vault && [vault.subscription, vault.resourceGroup, vault.location].filter(Boolean).map((text, i) => <bdi key={i}>{text}</bdi>)}
            {vault === null && "Opened by name. Azure does not list it for you in this tenant."}
          </p>
        </div>
        {!nothing && (
          <button title={`New secret (${shortcut("mod", "N")})`} onClick={create}>
            <Icon.Plus />
            New secret
          </button>
        )}
        <button ref={reload} className="quiet" aria-label="Refresh" title={`Refresh (${shortcut("mod", "R")})`} data-busy={busy} onClick={refresh}>
          <Icon.Refresh />
        </button>
        {vault && (
          <button className="quiet" aria-label="Open in the Azure portal" title="Open in the Azure portal" onClick={() => void service.OpenPortal(name, Kind.$zero, "").then(null, app.fail)}>
            <Icon.Outside />
          </button>
        )}
      </header>
      <div className="bar" hidden={nothing}>
        <div className="segments" role="group" aria-label="Kind">
          {[Kind.$zero, ...kinds].map((k) => {
            const count = everything.filter((i) => !k || i.kind === k).length;
            const more = (k ? [k] : kinds).some((k) => lists[k].busy);
            return (
              <button key={k} aria-pressed={kind === k} onClick={() => setKind(k)}>
                {plural[k]} {!(k && lists[k].problem) && <small>{`${count || !more ? count.toLocaleString("en") : ""}${more ? "…" : ""}`}</small>}
                {k && lists[k].problem && <Icon.Warning />}
              </button>
            );
          })}
        </div>
        <label className="search">
          <Icon.Search />
          <input ref={search} type="search" {...typed} maxLength={256} aria-label={`Find in ${name}`} placeholder="Find by name, tag or type" value={query} onChange={(e) => type(e.target.value)} onKeyDown={keys} />
          <button aria-pressed={caseSensitive} aria-label="Match case" title="Match case" onClick={toggle(setCaseSensitive)}>
            Aa
          </button>
          <button aria-pressed={regex} aria-label="Regular expression" title="Regular expression" onClick={toggle(setRegex)}>
            .*
          </button>
        </label>
      </div>
      <div role="status" aria-atomic="false">
        {waiting && <p className="unseen">Waiting for Azure to let you in</p>}
        {saved && (
          <p key={saved.updated} className="unseen">
            {saved.name} was saved
          </p>
        )}
        {problem ? <p className="partly">{capital(problem.message)}</p> : found && settled && <p className="unseen">{shown.length || "Nothing"} found</p>}
        {!refused &&
          !waiting &&
          [...reasons].map((reason) => {
            const these = broken.filter((k) => lists[k].problem!.reason === reason);
            const some = these.some((k) => lists[k].items.length);
            return (
              <p key={reason} className="partly">
                <Icon.Warning />
                <span>
                  {capital(these.map((k) => plural[k].toLowerCase()).join(" and "))} are {some ? "incomplete" : "missing"}. {help(lists[these[0]].problem!, name, app).title}.
                </span>
                <button onClick={some ? refresh : () => setKind(these[0])}>{some ? "Try again" : "Details"}</button>
              </p>
            );
          })}
      </div>
      {waiting ? (
        <div className="refused">
          <h2>Waiting for Azure to let you in</h2>
          <p>
            {waiting === Reason.Firewall
              ? "The firewall has its new rule. It can take a few minutes until it works."
              : "You have the roles now. It can take up to ten minutes until they work."}{" "}
            The vault opens here by itself.
          </p>
        </div>
      ) : refused ? (
        <div className="refused">
          <Trouble problem={refused} vault={name} fix={fix} retry={refresh} />
        </div>
      ) : (
        <div className="contents">
          <Table vault={name} items={shown} busy={busy} asked={asked} order={order} sort={setOrder} selected={selected} select={select} handle={table}>
            {busy ? (
              <div className="skeleton">
                <span className="unseen">Loading {name}…</span>
                {[38, 52, 30, 44, 60, 36, 48].map((width, i) => (
                  <i key={i} style={{ width: `${width}%` }} />
                ))}
              </div>
            ) : found ? (
              <div className="empty">
                <h2>No match</h2>
                <p>{kind ? `None of the ${plural[kind].toLowerCase()} match what you typed.` : "Nothing in this vault matches what you typed."}</p>
                <button onClick={clear}>Clear search</button>
              </div>
            ) : (
              !broken.length && (
                <div className="empty">
                  <h2>{kind ? `No ${plural[kind].toLowerCase()} in this vault` : "This vault is empty"}</h2>
                </div>
              )
            )}
          </Table>
          {active && item && <Details key={selected} vault={name} item={item} again={again} changed={save} close={() => select("")} />}
        </div>
      )}
      {active && creating && <SecretDialog vault={name} saved={created} close={() => setCreating(false)} />}
    </section>
  );
}
