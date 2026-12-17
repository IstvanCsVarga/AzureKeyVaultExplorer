import { useContext, useEffect, useRef, useState } from "react";
import { problem, service, until, type Problem } from "./api";
import { AppContext } from "./context";
import { Dialog } from "./Dialog";
import { away, date } from "./format";
import { useLoad } from "./hooks";
import { Trouble } from "./Trouble";

type Props = {
  vault: string;
  /** back gets the name of a secret that is back, or nothing if one may be. */
  back: (name?: string) => void;
  close: () => void;
};

/** DeletedDialog lists the deleted secrets that Azure still keeps, and brings them back. */
export function DeletedDialog({ vault, back, close }: Props) {
  const { session } = useContext(AppContext);
  const deleted = useLoad("deleted", () => service.DeletedSecrets(vault), { again: `${session.connection}` });
  const [coming, setComing] = useState(""); // the one that is on its way
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const asking = useRef<AbortController>(null);
  useEffect(() => () => asking.current?.abort(), []);

  const bring = (name: string) => {
    if (coming) return;
    setComing(name);
    setTrouble(null);
    const stop = (asking.current = new AbortController());
    until(stop.signal, service.RecoverSecret(vault, name)).then(
      (yes) => {
        setComing("");
        if (!yes) return;
        back(name);
        close();
      },
      (e) => {
        if (stop.signal.aborted) return;
        setComing("");
        setTrouble(problem(e));
      },
    );
  };
  const cancel = () => {
    if (coming || trouble) back(); // it may be too late, or the last try may have got through
    close();
  };
  return (
    <Dialog title={`Deleted secrets in ${vault}`} close={cancel}>
      <p>Azure keeps them for a while. Until they are gone for good, nothing else can have their names.</p>
      {trouble && <Trouble problem={trouble} vault={vault} change="recover" />}
      {deleted.problem && <Trouble problem={deleted.problem} vault={vault} retry={deleted.reload} />}
      <ul className="deleted">
        {deleted.value?.map(({ name, deleted: at, until: end }) => (
          <li key={name}>
            <div>
              <b>{name}</b>
              <small>
                Deleted {away(at)}
                {end && `, gone for good on ${date(end)}`}
              </small>
            </div>
            <button aria-label={`Bring ${name} back`} aria-disabled={!!coming} onClick={() => bring(name)}>
              Bring back
            </button>
          </li>
        ))}
      </ul>
      {!deleted.problem && !deleted.value?.length && <p className="hint">{deleted.busy ? "Asking Azure…" : "There are none. One that was deleted just now can take a moment to show up."}</p>}
      <div className="buttons">
        <p role="status">{coming && `Bringing ${coming} back…`}</p>
        <button onClick={cancel}>Close</button>
      </div>
    </Dialog>
  );
}
