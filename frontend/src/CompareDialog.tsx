import type { CancellablePromise } from "@wailsio/runtime";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { problem, service, until, Verdict, type Compared, type Comparison, type Item, type Problem, type Vault } from "./api";
import { CopyDialog } from "./CopyDialog";
import { Dialog } from "./Dialog";
import { moment } from "./format";
import { useFar } from "./hooks";
import * as Icon from "./icons";
import { tagged } from "./items";
import { Field } from "./SecretDialog";
import { Trouble } from "./Trouble";

type Props = {
  vault: string;
  /** vaults are those that Azure lists. The other vault is one of them. */
  vaults: Vault[];
  /** changed says that a vault may have new secrets. */
  changed: (vault: string) => void;
  close: () => void;
};

const count = (n: number) => n || "none";

/**
 * CompareDialog puts the secrets of two vaults side by side. Go reads the lists
 * of both and says where they differ. It reads values only when the user asks
 * for that here and says yes to Go's question, and of those it tells the page
 * one word for each name. What only one vault has can go to the other one
 * through the dialog that copies.
 */
export function CompareDialog({ vault, vaults, changed, close }: Props) {
  const [other, setOther] = useState("");
  const [reading, setReading] = useState<"" | "lists" | "values">("");
  const [found, setFound] = useState<Comparison | null>(null);
  const [valued, setValued] = useState(false); // whether found is about the values as well
  const [stopped, setStopped] = useState(false); // by the user, while values were read
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const [differences, setDifferences] = useState(false);
  const [copying, copy] = useState<{ from: string; to: string; names: string[] } | null>(null); // to as Azure spells it
  const call = useRef<AbortController>(null);
  useEffect(() => () => call.current?.abort(), []); // nothing is read that nobody waits for
  const far = useFar(reading === "values", service.Comparing);

  const same = (a: string, b: string) => a.toLowerCase() === b.toLowerCase();
  const choices = vaults.filter((v) => !same(v.name, vault)).sort((a, b) => a.name.localeCompare(b.name));
  const chosen = choices.find((v) => v.name === other);
  const facts = [chosen?.subscription, chosen?.resourceGroup, chosen?.location].filter(Boolean);

  // The lists take no question. Before it reads a value, Go asks the user.
  const read = (values: boolean) => {
    if (reading) return;
    const stop = (call.current = new AbortController());
    setReading(values ? "values" : "lists");
    setTrouble(null);
    setStopped(false);
    // What was said about the values is from before this reading. It may end
    // without a word about them, and nothing of before stays next to that.
    setValued(false);
    setFound((was) => (was?.rows ? { rows: was.rows.map((r) => ({ ...r, values: Verdict.$zero })), failed: "", vault: "", problem: null } : was));
    const asked: CancellablePromise<Comparison | null> = values ? service.CompareValues(vault, other) : service.Compare(vault, other);
    until(stop.signal, asked).then(
      (answer) => {
        setReading("");
        if (!answer) return; // the user has said no
        setFound(answer);
        setValued(values);
      },
      (e) => {
        if (stop.signal.aborted) return;
        setReading("");
        setTrouble(problem(e));
        if (!values) setFound(null); // what the lists said before is not what they say now
      },
    );
  };
  const compare = (e: FormEvent) => {
    e.preventDefault();
    read(false);
  };
  // Reading changes nothing, so the page gives up on it like on any read.
  const stop = () => {
    call.current?.abort();
    setReading("");
    setStopped(true);
  };

  const rows = found?.rows ?? [];
  const both = rows.filter((r) => r.one && r.other);
  const only = { [vault]: rows.filter((r) => !r.other), [other]: rows.filter((r) => !r.one) };
  const differs = (r: Compared) => !r.one || !r.other || Object.values(r.differs).some(Boolean) || r.values === Verdict.Different;
  const shown = differences ? rows.filter(differs) : rows;
  const told = (verdict: Verdict) => both.filter((r) => r.values === verdict).length;
  const unknown = both.length - told(Verdict.Same) - told(Verdict.Different);
  // Go copies only to a vault that Azure lists, and never a certificate's secret.
  const missing = [
    { from: vault, into: other },
    { from: other, into: vault },
  ].flatMap(({ from, into }) => {
    const names = only[from].filter((r) => !(r.one ?? r.other)!.managed).map((r) => r.name);
    const to = vaults.find((v) => same(v.name, into))?.name;
    return names.length && to ? [{ from, into, to, names }] : [];
  });

  // Each side says what it has, where Go says that the two differ.
  const side = (i: Item | null, { differs }: Compared) => {
    if (!i) return <span data-level="warn">Not there</span>;
    const said = [
      differs.enabled && (i.enabled ? "Enabled" : "Disabled"),
      differs.expires && (i.expires ? `${Date.parse(i.expires) <= Date.now() ? "Expired" : "Expires"} ${moment(i.expires)}` : "No expiry"),
      differs.contentType && (i.contentType || "No content type"),
      differs.tags && (tagged(i) || "No tags"),
    ].filter(Boolean);
    if (said.length) return <span data-level="warn">{said.join("\n")}</span>;
    return (
      <>
        <Icon.Check />
        <span className="unseen">There</span>
      </>
    );
  };
  const values = (r: Compared) => {
    const [here, there] = [!r.one?.enabled, !r.other?.enabled];
    switch (r.values) {
      case Verdict.Same:
        return "Same";
      case Verdict.Different:
        return <span data-level="warn">Different</span>;
      case Verdict.Off:
        return `Not compared: disabled ${here && there ? "in both vaults" : here ? `in ${vault}` : there ? `in ${other}` : "by now"}`;
      case Verdict.Private:
        return "Not compared: it belongs to a certificate";
      case Verdict.Gone:
        return "Not compared: it is not in both vaults any more";
      default:
        return r.one && r.other ? "Not compared" : "";
    }
  };

  return (
    <>
      <Dialog title={`Compare ${vault} with another vault`} close={close}>
        <p>
          This puts the secrets of two vaults side by side, by their names. Strongroom reads the lists of both vaults for it, which have names, dates and tags, and no value. Keys and certificates are
          not compared.
        </p>
        <form className="comparison" onSubmit={compare}>
          <fieldset disabled={!!reading}>
            <Field label="With" hint={chosen ? facts.flatMap((text, i) => [i > 0 && " / ", <bdi key={i}>{text}</bdi>]) : "Only vaults that Azure lists for you in this tenant."}>
              {(field) => (
                <span className="select">
                  <select
                    {...field}
                    required
                    value={other}
                    onChange={(e) => {
                      // What was said is about the vault that it was said for.
                      setOther(e.target.value);
                      setFound(null);
                      setTrouble(null);
                      setStopped(false);
                    }}
                  >
                    <option value="" disabled>
                      Choose a vault
                    </option>
                    {choices.map((v) => (
                      <option key={v.name}>{v.name}</option>
                    ))}
                  </select>
                  <Icon.Chevron />
                </span>
              )}
            </Field>
          </fieldset>
          {trouble && <Trouble problem={trouble} />}
          <div role="status" className="outcome">
            {reading === "lists" ? (
              <p>Reading the lists of both vaults…</p>
            ) : reading === "values" ? (
              <p>Comparing the values…</p>
            ) : (
              found &&
              (found.rows ? (
                <>
                  <p>
                    {rows.length
                      ? `${both.length === 1 ? "1 secret is" : `${both.length || "No"} secrets are`} in both vaults, ${count(only[vault].length)} only in ${vault} and ${count(only[other].length)} only in ${other}.`
                      : "Neither vault has a secret."}
                  </p>
                  {valued && (
                    <p>
                      Values: {count(told(Verdict.Same))} the same, {count(told(Verdict.Different))} different{unknown > 0 && `, ${unknown} not compared`}.
                      {found.problem && ` It stopped${found.failed && ` at ${found.failed} in ${found.vault}`}.`}
                    </p>
                  )}
                  {stopped && <p>You have stopped it, so there is nothing to say about the values.</p>}
                </>
              ) : (
                <p>Nothing was compared, because {found.vault} did not show its list.</p>
              ))
            )}
          </div>
          {/* Not where screen readers listen: they would say every number. */}
          {!!far?.of && (
            <div className="outcome">
              <p className="hint">
                {far.done} of {far.of} so far.
              </p>
            </div>
          )}
          {/* A vault's trouble is told once, and not in every row. */}
          {!reading && found?.problem && <Trouble problem={found.problem} vault={found.vault} role={found.rows ? "Key Vault Secrets User" : undefined} />}
          {rows.length > 0 && (
            <div className="compared">
              <label className="check">
                <input type="checkbox" checked={differences} onChange={(e) => setDifferences(e.target.checked)} />
                Only differences
              </label>
              {shown.length ? (
                <div className="sides">
                  <table aria-label="Secrets of both vaults">
                    <thead>
                      <tr>
                        {["Name", vault, other, ...(valued ? ["Values"] : [])].map((title, i) => (
                          <th key={i} scope="col">
                            {title}
                          </th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {shown.map((r) => (
                        <tr key={r.name}>
                          <th scope="row">{r.name}</th>
                          <td>{side(r.one, r)}</td>
                          <td>{side(r.other, r)}</td>
                          {valued && <td>{values(r)}</td>}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              ) : (
                <p className="hint">Nothing that was compared differs.</p>
              )}
              {missing.length > 0 && (
                <div className="buttons">
                  {missing.map((m) => (
                    <button key={m.into} type="button" aria-disabled={!!reading} onClick={() => reading || copy(m)}>{`Copy ${m.names.length} to ${m.into}…`}</button>
                  ))}
                </div>
              )}
              {both.length > 0 && <p className="hint">The values are only read when you ask for it. Then Strongroom says whether the two are the same, and a value is never shown.</p>}
            </div>
          )}
          <div className="buttons">
            {reading === "values" ? (
              <button type="button" onClick={stop}>
                Stop
              </button>
            ) : (
              !found && (
                <button type="button" onClick={close}>
                  Cancel
                </button>
              )
            )}
            <button className={found ? undefined : "primary"} aria-disabled={!!reading}>
              Compare
            </button>
            {both.length > 0 && (
              <button type="button" aria-disabled={!!reading} onClick={() => read(true)}>
                Compare values…
              </button>
            )}
            {found && (
              <button type="button" className="primary" onClick={close}>
                Close
              </button>
            )}
          </div>
        </form>
      </Dialog>
      {/* Not inside the other dialog: a form cannot hold another one. */}
      {copying && (
        <CopyDialog
          vault={copying.from}
          names={copying.names}
          to={copying.to}
          vaults={vaults}
          changed={(to) => {
            changed(to);
            read(false); // the lists say something else now
          }}
          close={() => copy(null)}
        />
      )}
    </>
  );
}
