import { useContext, useEffect, useState } from "react";
import { problem, service, type Update } from "./api";
import { AppContext } from "./context";
import { useLoad } from "./hooks";
import * as Icon from "./icons";
import { capital } from "./Trouble";

const hour = 60 * 60 * 1000;

const choices: Record<string, string> = { tell: "Tell me", off: "Never look for them" };

/** useUpdate is what Go knows about newer versions. It asks often, and Go decides when that takes a request. */
export function useUpdate(wish?: string) {
  const [hours, setHours] = useState(0);
  useEffect(() => {
    const timer = setInterval(() => setHours((h) => h + 1), hour);
    return () => clearInterval(timer);
  }, []);
  return useLoad(wish ? "update" : "", service.Update, { again: `${wish} ${hours}` });
}

function News({ version }: { version: string }) {
  const app = useContext(AppContext);
  return (
    <>
      <p role="status">Strongroom {version} is out.</p>
      <button onClick={() => void service.ShowUpdate().catch(app.fail)}>What is new</button>
    </>
  );
}

/** UpdateNotice says at the top that there is a newer version, once for each. */
export function UpdateNotice() {
  const { update } = useContext(AppContext);
  const [read, setRead] = useState("");
  const version = update.value?.version;
  if (!version || version === read) return null;
  return (
    <div className="notice news">
      <News version={version} />
      <button className="quiet" aria-label="Dismiss" title="Dismiss" onClick={() => setRead(version)}>
        <Icon.Close />
      </button>
    </div>
  );
}

/** UpdateSettings are two lines of the settings. */
export function UpdateSettings({ save }: { save: (call: PromiseLike<void>) => void }) {
  const app = useContext(AppContext);
  const [looked, setLooked] = useState<Update>();
  const [busy, setBusy] = useState(false);
  const known = looked ?? app.update.value;
  const look = () => {
    if (busy) return;
    setBusy(true);
    service
      .LookForUpdate()
      .then(setLooked, (e) => setLooked({ version: "", problem: problem(e) }))
      .then(() => {
        setBusy(false);
        app.update.reload();
      });
  };
  return (
    <>
      <dt>
        <label htmlFor="updates">New versions</label>
      </dt>
      <dd>
        <span className="select">
          <select id="updates" value={app.settings.updates} onChange={(e) => save(service.SetUpdates(e.target.value))}>
            {Object.entries(choices).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
          <Icon.Chevron />
        </span>
        <button aria-disabled={busy} onClick={look}>
          {busy ? "Looking…" : "Look now"}
        </button>
      </dd>
      <dd className="news">
        {known?.problem && <p role="alert">Strongroom could not look for one. {capital(known.problem.message)}.</p>}
        {known?.version ? (
          <News version={known.version} />
        ) : (
          !known?.problem && <p role="status">{looked ? "This is the newest version." : "To find them, Strongroom asks GitHub when it starts, and once a day."}</p>
        )}
      </dd>
    </>
  );
}
