import { useContext, useEffect, useRef, useState } from "react";
import type { Target } from "./address";
import { Expiry, problem, service, until, type Problem } from "./api";
import { AppContext } from "./context";
import { Dialog } from "./Dialog";
import { moment, validity } from "./format";
import { useLoad } from "./hooks";
import * as Icon from "./icons";
import { kinds, plural } from "./items";
import { typed } from "./Sidebar";
import { capital, help, Trouble } from "./Trouble";

type Props = {
  /** query is what the user has typed to find a vault. */
  query: string;
  /** vaults is how many the list at the left has. */
  vaults: number;
  /** open goes to what was found, which closes this. */
  open: (vault: string, item: Target) => void;
  close: () => void;
};

const count = (vaults: number) => `${vaults.toLocaleString("en")} ${vaults === 1 ? "vault" : "vaults"}`;

/** choices are what the list can be narrowed down to. Go knows which thing belongs to which. */
const choices = [
  [Expiry.$zero, "All"],
  [Expiry.Expired, "Expired"],
  [Expiry.ExpiresSoon, "Expires soon"],
  [Expiry.NoExpiry, "No expiry"],
] as const;

/** nothing says that a choice has left nothing, or nothing of what is typed. */
function nothing(expiry: Expiry, typed: boolean) {
  const what = typed ? "no name that matches" : "nothing";
  if (expiry === Expiry.Expired) return `${what} has expired`;
  if (expiry === Expiry.ExpiresSoon) return `${what} expires soon`;
  if (expiry === Expiry.NoExpiry) return `${what} is without an expiry date`;
  return typed ? "no name matches" : "nothing was found";
}

/**
 * InsideDialog finds secrets, keys and certificates by name in all vaults, and
 * lists what has expired, expires soon or never does. Go asks the vaults what
 * they hold, but only when the user says so here, and answers every search from
 * what they have said.
 */
export function InsideDialog({ query: typedBefore, vaults, open, close }: Props) {
  const app = useContext(AppContext);
  const [query, setQuery] = useState(typedBefore);
  const [regex, setRegex] = useState(false);
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [expiry, setExpiry] = useState<Expiry>(Expiry.$zero);
  const [asking, setAsking] = useState(false);
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const [changed, setChanged] = useState<{ from: number; to: number } | null>(null); // how many vaults Azure lists
  const [asked, setAsked] = useState(0); // how often Go was asked how far it is
  const call = useRef<AbortController>(null);
  useEffect(() => () => call.current?.abort(), []); // nothing goes on that nobody can see

  const looked = useLoad("looked", service.Looked, { again: `${asked}` });
  const look = looked.value;
  const running = asking || !!look?.running;
  useEffect(() => {
    if (!running) return;
    const timer = setInterval(() => setAsked((n) => n + 1), 500);
    return () => clearInterval(timer);
  }, [running]);
  const never = !!look && !looked.busy && !running && !look.at;
  // What one choice has found is never shown as another's, so it loads by the choice.
  const found = useLoad(look?.running || look?.at ? `found ${expiry}` : "", () => service.FindInside(query, { regex, caseSensitive }, expiry), {
    again: JSON.stringify([query, regex, caseSensitive, look?.asked, look?.at]),
    wait: 50,
  });
  const items = found.value?.items ?? [];
  const total = found.value?.total ?? 0;

  // Go asks as many vaults as the user was told of here, or none.
  const told = changed?.to ?? (look?.at ? look.vaults : vaults);
  const start = () => {
    setAsking(true);
    setTrouble(null);
    setChanged(null);
    const stop = (call.current = new AbortController());
    const done = () => {
      setAsking(false);
      setAsked((n) => n + 1);
    };
    until(stop.signal, service.LookInside(told)).then(
      (now) => {
        done();
        if (now !== told) setChanged({ from: told, to: now });
      },
      (e) => {
        if (stop.signal.aborted) return;
        done();
        setTrouble(problem(e));
      },
    );
  };
  const stop = () => {
    call.current?.abort(); // which ends it in Go
    setAsking(false);
    setAsked((n) => n + 1);
  };

  // A vault refuses each kind by itself, though mostly all of them for one reason.
  const reasons = new Map<string, Map<string, string[]>>();
  for (const { vault, kind, problem: why } of look?.refused ?? []) {
    const { title } = help(why!, "", app);
    const these = reasons.get(title) ?? reasons.set(title, new Map()).get(title)!;
    these.set(vault, [...(these.get(vault) ?? []), plural[kind].toLowerCase()]);
  }
  const refused = new Set(look?.refused?.map((r) => r.vault)).size;
  const answered = (look?.asked ?? 0) - refused;
  // "Nothing" is only true of the vaults that were asked and have answered.
  const partly = !!look && (look.asked < look.vaults || refused > 0);
  const ended = look?.at && `${look.asked < look.vaults ? `Stopped after ${look.asked} of ${count(look.vaults)}: ${answered}` : `${answered} of ${count(look.vaults)}`} answered in full, ${moment(look.at)}.`;

  return (
    <Dialog title="Look inside all vaults" close={close}>
      <div className="wanted">
        <label className="search">
          <Icon.Search />
          <input type="search" {...typed} maxLength={256} aria-label="Find in all vaults" placeholder="Find by name" value={query} onChange={(e) => setQuery(e.target.value)} />
          <button aria-pressed={caseSensitive} aria-label="Match case" title="Match case" onClick={() => setCaseSensitive((was) => !was)}>
            Aa
          </button>
          <button aria-pressed={regex} aria-label="Regular expression" title="Regular expression" onClick={() => setRegex((was) => !was)}>
            .*
          </button>
        </label>
        <div className="segments" role="group" aria-label="Expiry">
          {choices.map(([choice, label]) => (
            <button key={choice} aria-pressed={expiry === choice} onClick={() => setExpiry(choice)}>
              {label}
            </button>
          ))}
        </div>
      </div>
      {never && (
        <p>
          This asks every vault that Azure lists for you ({count(told)}) for its lists of secrets, keys and certificates. They have the names, dates and tags, never a value. The log of every vault
          will show that you have read them. Of all that, Strongroom keeps the names, when each expires and whether it is enabled, until you sign out or quit, and in no file.
        </p>
      )}
      {/* Before what was found, so that the keyboard gets there first. */}
      <div className="buttons looking">
        <p className="hint">
          {/* Announced when it starts and when it ends, not with every vault. */}
          <span role="status">{running ? "Looking inside the vaults…" : changed ? `Azure lists ${count(changed.to)} now, not ${changed.from}, so none was asked.` : ended}</span>
          {look?.running && ` Asked ${look.asked} of ${count(look.vaults)}.`}
        </p>
        {running ? (
          <button onClick={stop}>Stop</button>
        ) : never || changed ? (
          <button className="primary" onClick={start}>
            Look inside {count(told)}
          </button>
        ) : (
          look?.at && <button onClick={start}>Look again</button>
        )}
      </div>
      {trouble && <Trouble problem={trouble} />}
      {found.problem && <p className="hint">{capital(found.problem.message)}</p>}
      {items.length > 0 && (
        <ul className="found" aria-label="Found">
          {items.map(({ vault, kind, name, expires, enabled }) => {
            const limit = validity({ expires, notBefore: null });
            return (
              <li key={`${vault}/${kind}/${name}`}>
                <button title={name} onClick={() => open(vault, { kind, name, version: "" })}>
                  <Icon.KindIcon kind={kind} />
                  <b>{name}</b>
                  {!enabled && <> <span className="badge">Disabled</span></>} <small>{`${kind} in ${vault}`}</small>
                  {limit && <> <small data-level={limit.level}>{limit.text}</small></>}
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {total > items.length && (
        <p className="hint">
          These are the first {items.length.toLocaleString("en")} of {total.toLocaleString("en")}. Type more of the name to see fewer.
        </p>
      )}
      {found.value && !found.busy && !total && !running && <p className="hint">{capital(`${partly ? "in the vaults that answered, " : ""}${nothing(expiry, !!query.trim())}.`)}</p>}
      {refused > 0 && (
        <div className="outcome">
          <p>{refused === 1 ? "1 vault did not show everything that it holds:" : `${refused} vaults did not show everything that they hold:`}</p>
          {[...reasons].map(([title, these]) => (
            <p key={title}>
              {title}: {[...these].map(([vault, some]) => (some.length < kinds.length ? `${vault} (${some.join(" and ")})` : vault)).join(", ")}.
            </p>
          ))}
        </div>
      )}
      <div className="buttons">
        <button onClick={close}>Close</button>
      </div>
    </Dialog>
  );
}
