import { useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { Kind, problem, service, until, type Item, type Problem } from "./api";
import { AppContext } from "./context";
import { away, moment, validity } from "./format";
import { shortcut, useKeys, useLoad } from "./hooks";
import * as Icon from "./icons";
import { typed } from "./Sidebar";
import { Trouble } from "./Trouble";

const visible = 30_000; // how long a secret is shown
const pause = 150; // before loading, for people who hold an arrow key down

/** Details is the panel about one item. Its value is hidden, and gone with it. */
export function Details({ vault, item, close }: { vault: string; item: Item; close: () => void }) {
  const app = useContext(AppContext);
  const { connection } = app.session;
  const versions = useLoad(`${connection}`, () => service.Versions(vault, item.kind, item.name), pause);
  const [version, setVersion] = useState(""); // empty means the current one
  const all = versions.value ?? [];
  const shown = all.find((v) => v.version === version) ?? all[0] ?? item;
  const limit = validity(shown);

  return (
    <section className="details" aria-label={item.name}>
      <header>
        <Icon.KindIcon kind={item.kind} />
        <h2>{item.name}</h2>
        <button className="quiet" aria-label="Open in the Azure portal" title="Open in the Azure portal" onClick={() => void service.OpenPortal(vault, item.kind, item.name).then(null, app.fail)}>
          <Icon.Outside />
        </button>
        <button className="quiet" aria-label="Close details" title="Close (Esc)" onClick={close}>
          <Icon.Close />
        </button>
      </header>
      {(!shown.enabled || limit?.level) && (
        <p className="state" data-level={limit?.level}>
          {[!shown.enabled && "Disabled", limit?.level && limit.text].filter(Boolean).join(". ")}
        </p>
      )}
      {item.kind === Kind.Secret && <Value key={`${connection} ${version}`} vault={vault} name={item.name} version={version} />}
      {versions.problem && <Trouble problem={versions.problem} vault={vault} retry={versions.reload} />}
      <dl>
        <Fact name="Content type">{shown.contentType}</Fact>
        <Fact name="Expires">{moment(shown.expires)}</Fact>
        <Fact name="Valid from">{moment(shown.notBefore)}</Fact>
        <Fact name="Created">{moment(shown.created)}</Fact>
        <Fact name="Updated">{moment(shown.updated)}</Fact>
        <Fact name="Identifier" code>{`https://${vault}.vault.azure.net/${item.kind}s/${item.name}${version && `/${version}`}`}</Fact>
      </dl>
      {Object.keys(shown.tags ?? {}).length > 0 && (
        <>
          <h3>Tags</h3>
          <dl>
            {Object.entries(shown.tags!).map(([name, value]) => (
              <Fact key={name} name={name}>
                {value ?? ""}
              </Fact>
            ))}
          </dl>
        </>
      )}
      {item.kind === Kind.Key && <KeyPart vault={vault} name={item.name} version={version} />}
      {item.kind === Kind.Certificate && <CertificatePart vault={vault} name={item.name} version={version} />}
      {all.length > 0 && (
        <>
          <h3 id="versions">Versions</h3>
          <div className="versions" role="group" aria-labelledby="versions">
            {all.map((v, i) => (
              <button key={v.version} aria-pressed={i === 0 ? !version : version === v.version} onClick={() => setVersion(i === 0 ? "" : v.version)} title={v.version}>
                <span>{moment(v.created)}</span>
                <small>{[i === 0 ? "Current" : away(v.created), !v.enabled && "disabled"].filter(Boolean).join(", ")}</small>
              </button>
            ))}
          </div>
        </>
      )}
    </section>
  );
}

/** Fact is a line of a list, left out if there is nothing to say. */
function Fact({ name, code, children }: { name: string; code?: boolean; children: ReactNode }) {
  if (!children) return null;
  return (
    <div>
      <dt>
        <bdi>{name}</bdi>
      </dt>
      <dd>{code ? <code>{children}</code> : <bdi>{children}</bdi>}</dd>
    </div>
  );
}

/** selectedIn returns what is selected of an element's text. The selection can start and end outside of it. */
function selectedIn(e: Element): string {
  const selection = getSelection();
  const all = selection?.rangeCount ? selection.getRangeAt(0) : null;
  if (!all?.intersectsNode(e)) return "";
  const part = document.createRange();
  part.selectNodeContents(e);
  if (all.compareBoundaryPoints(Range.START_TO_START, part) > 0) part.setStart(all.startContainer, all.startOffset);
  if (all.compareBoundaryPoints(Range.END_TO_END, part) < 0) part.setEnd(all.endContainer, all.endOffset);
  return part.toString();
}

/** Value shows a secret when asked, for a short time. */
function Value({ vault, name, version }: { vault: string; name: string; version: string }) {
  const app = useContext(AppContext);
  const [value, setValue] = useState<string | null>(null);
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const asking = useRef<AbortController>(null);
  const text = useRef<HTMLPreElement>(null);

  const hide = () => {
    asking.current?.abort();
    setValue(null);
  };
  const show = () => {
    hide();
    setTrouble(null);
    const stop = (asking.current = new AbortController());
    until(stop.signal, service.Reveal(vault, name, version)).then(
      (v) => stop.signal.aborted || setValue(v),
      (e) => stop.signal.aborted || setTrouble(problem(e)),
    );
  };
  useEffect(() => {
    const away = () => document.hidden && hide(); // also if it is still on its way
    document.addEventListener("visibilitychange", away);
    return () => {
      document.removeEventListener("visibilitychange", away);
      hide();
    };
  }, []);
  useEffect(() => {
    if (value === null) return;
    const timer = setTimeout(hide, visible);
    return () => clearTimeout(timer);
  }, [value]);

  // The browser would put it on the clipboard unmarked and for good. It asks
  // where the selection starts, so that can be anywhere in the window.
  useEffect(() => {
    if (value === null) return;
    const copy = (e: Event) => {
      const part = selectedIn(text.current!);
      if (!part && document.activeElement !== text.current) return; // it is about something else
      e.preventDefault();
      app.copy(vault, name, version, part === value ? "" : part);
    };
    document.addEventListener("copy", copy);
    document.addEventListener("cut", copy);
    return () => {
      document.removeEventListener("copy", copy);
      document.removeEventListener("cut", copy);
    };
  }, [value]);
  const copy = () => app.copy(vault, name, version);
  useKeys({ "mod+shift+c": copy });

  return (
    <div className="value">
      {value === null ? (
        <p className="mask" role="img" aria-label="Hidden value">
          ••••••••••••
        </p>
      ) : (
        // macOS offers to search the web for selected text, and to translate it.
        <pre ref={text} tabIndex={0} onContextMenu={(e) => e.preventDefault()}>
          {value}
        </pre>
      )}
      {value !== null && /^\s|\s$/.test(value) && (
        <p className="hint">
          This value {/^\s/.test(value) ? "begins" : "ends"} with a {/^[^\S\r\n]|[^\S\r\n]$/.test(value) ? "space" : "line break"}. Copying keeps it.
        </p>
      )}
      {value === "" && <p className="hint">This value is empty.</p>}
      {trouble && <Trouble problem={trouble} vault={vault} />}
      <div className="buttons">
        <button className="primary" title={`Copy (${shortcut("mod", "shift", "C")})`} onClick={copy}>
          <Icon.Copy />
          Copy value
        </button>
        <button onClick={value === null ? show : hide}>
          {value === null ? <Icon.Eye /> : <Icon.EyeOff />}
          {value === null ? "Show value" : "Hide value"}
        </button>
      </div>
    </div>
  );
}

function KeyPart({ vault, name, version }: { vault: string; name: string; version: string }) {
  const { connection } = useContext(AppContext).session;
  const key = useLoad(`${connection} ${version}`, () => service.KeyDetails(vault, name, version), pause);
  return (
    <>
      {key.problem && <Trouble problem={key.problem} vault={vault} retry={key.reload} />}
      {key.value && (
        <>
          <h3>Key</h3>
          <dl>
            <Fact name="Type">{key.value.type}</Fact>
            <Fact name="Used to">{key.value.operations?.join(", ")}</Fact>
          </dl>
          <PEM label="Public key" text={key.value.publicKey} />
        </>
      )}
    </>
  );
}

function CertificatePart({ vault, name, version }: { vault: string; name: string; version: string }) {
  const { connection } = useContext(AppContext).session;
  const { value, problem, reload } = useLoad(`${connection} ${version}`, () => service.CertificateDetails(vault, name, version), pause);
  return (
    <>
      {problem && <Trouble problem={problem} vault={vault} retry={reload} />}
      {value && (
        <>
          <h3>Certificate</h3>
          <dl>
            <Fact name="Subject">{value.subject}</Fact>
            <Fact name="Issuer">{value.issuer}</Fact>
            <Fact name="Names">{value.names?.join(", ")}</Fact>
            <Fact name="Serial number" code>{value.serial}</Fact>
            <Fact name="Thumbprint" code>{value.thumbprint}</Fact>
            <Fact name="Format">{value.contentType}</Fact>
          </dl>
          <PEM label="Certificate, without its private key" text={value.pem} />
        </>
      )}
    </>
  );
}

const PEM = ({ label, text }: { label: string; text: string }) =>
  text ? <textarea readOnly {...typed} aria-label={label} title={label} rows={6} value={text} onFocus={(e) => e.target.select()} /> : null;
