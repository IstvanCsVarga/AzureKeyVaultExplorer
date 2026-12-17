import { useEffect, useRef, useState } from "react";
import { problem, service, until, type Imported, type Problem } from "./api";
import { Dialog } from "./Dialog";
import { Trouble } from "./Trouble";

type Props = {
  vault: string;
  /** changed says that the vault may have new secrets. */
  changed: () => void;
  close: () => void;
};

/** some lists the first names. */
export const some = (names: string[]) => (names.length > 12 ? `${names.slice(0, 12).join(", ")} and ${names.length - 12} more` : names.join(", "));

/** ImportDialog creates the secrets in a file. Go has the user choose it, and reads it: the page never gets to see any of it. */
export function ImportDialog({ vault, changed, close }: Props) {
  const [busy, setBusy] = useState(false);
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const [done, setDone] = useState<Imported | null>(null);
  const asking = useRef<AbortController>(null);
  useEffect(() => () => asking.current?.abort(), []);

  const choose = () => {
    if (busy) return;
    setBusy(true);
    setTrouble(null);
    setDone(null);
    const stop = (asking.current = new AbortController());
    until(stop.signal, service.ImportSecrets(vault)).then(
      (result) => {
        setBusy(false);
        if (!result) return;
        setDone(result);
        changed();
      },
      (e) => {
        if (stop.signal.aborted) return;
        setBusy(false);
        setTrouble(problem(e));
      },
    );
  };
  const cancel = () => {
    if (busy) changed(); // some may be there by now
    close();
  };
  const created = done?.created ?? [];
  const skipped = done?.skipped ?? [];
  const deleted = done?.deleted ?? [];
  // If it has stopped, the one where it did may have been created as well.
  const stopped = !!done?.problem;
  return (
    <Dialog title={`Import secrets into ${vault}`} close={cancel}>
      {!done && (
        <p>
          Choose a CSV file. Its first line names the columns: <code>name</code>, <code>value</code> and, if you like, <code>content type</code>. Secrets that the vault already has stay as they are.
        </p>
      )}
      {trouble && <Trouble problem={trouble} vault={vault} change="import" />}
      <div role="status" className="outcome">
        {busy && <p>Importing…</p>}
        {done && (
          <>
            {stopped && !created.length ? (
              <p>It stopped at {done.failed}.</p>
            ) : (
              <p>
                {created.length === 1 ? "1 secret was created" : `${created.length || "No"} secrets were created`}
                {stopped && ` before it stopped at ${done.failed}`}.
              </p>
            )}
            {skipped.length > 0 && (
              <p>
                {skipped.length} {skipped.length === 1 ? "was there already and stays as it is" : "were there already and stay as they are"}: {some(skipped)}.
              </p>
            )}
            {deleted.length > 0 && (
              <p>
                {deleted.length} {deleted.length === 1 ? "was left out, because a deleted secret has its name" : "were left out, because deleted secrets have their names"}: {some(deleted)}.
              </p>
            )}
            <p>The file still has all the values. Delete it if you do not need it any more.</p>
          </>
        )}
      </div>
      {done?.problem && <Trouble problem={done.problem} vault={vault} change="import" />}
      <div className="buttons">
        {!done && <button onClick={cancel}>Cancel</button>}
        {(!done || stopped) && (
          <button className={done ? undefined : "primary"} aria-disabled={busy} onClick={choose}>
            Choose a file…
          </button>
        )}
        {done && (
          <button autoFocus className="primary" onClick={close}>
            Done
          </button>
        )}
      </div>
    </Dialog>
  );
}
