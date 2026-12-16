import { useContext, useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Kind, service, type Vault } from "./api";
import { AppContext } from "./context";
import { Details } from "./Details";
import { enter, shortcut, useKeys, useSearch, useWhen } from "./hooks";
import * as Icon from "./icons";
import { id, kinds, plural, sorted, together, useItems, type Order } from "./items";
import { typed } from "./Sidebar";
import { Table, type TableHandle } from "./Table";
import { capital, help, Trouble } from "./Trouble";

type Props = {
  name: string;
  vault?: Vault | null; // null if Azure does not list it
  active: boolean;
  visits: number; // changes when the user opens a vault
};

/** VaultView is an open vault. While another tab is active it stays, but hidden. */
export function VaultView({ name, vault, active, visits }: Props) {
  const app = useContext(AppContext);
  const { lists, again, refresh } = useItems(name, app.session.connection);
  const [kind, setKind] = useState(Kind.$zero);
  const [query, setQuery] = useState("");
  const [regex, setRegex] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [order, setOrder] = useState<Order>({ by: "name", down: false });
  const [selected, select] = useState("");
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

  const nothing = !!refused && !kind; // also nothing to search in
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
  useKeys(
    active
      ? {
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
        {problem ? <p className="partly">{capital(problem.message)}</p> : found && settled && <p className="unseen">{shown.length || "Nothing"} found</p>}
        {!refused &&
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
      {refused ? (
        <div className="refused">
          <Trouble problem={refused} vault={name} retry={refresh} />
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
          {active && item && <Details key={selected} vault={name} item={item} again={again} close={() => select("")} />}
        </div>
      )}
    </section>
  );
}
