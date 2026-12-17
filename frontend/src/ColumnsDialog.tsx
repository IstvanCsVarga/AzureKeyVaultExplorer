import { useContext, useState } from "react";
import { service, type Problem } from "./api";
import { AppContext } from "./context";
import { Dialog } from "./Dialog";
import * as Icon from "./icons";
import { columns, type Column } from "./items";
import { Trouble } from "./Trouble";

const all = Object.keys(columns) as Column[];

/** ColumnsDialog lets the user choose what the lists of all vaults show, and in which order. */
export function ColumnsDialog({ close }: { close: () => void }) {
  const app = useContext(AppContext);
  const [shown, setShown] = useState(app.settings.columns as Column[]);
  const [problem, setProblem] = useState<Problem | null>(null);
  const change = (next: Column[]) => {
    setShown(next);
    void app.save(service.SetColumns(next)).then(() => setProblem(null), setProblem);
  };
  const move = (from: number, to: number) => {
    if (to < 0 || to >= shown.length) return;
    const next = [...shown];
    next.splice(to, 0, ...next.splice(from, 1));
    change(next);
  };
  return (
    <Dialog title="Columns" close={close}>
      <p>For the lists of all vaults. Where there is not enough room, the last ones are left out.</p>
      {problem && <Trouble problem={problem} />}
      <ul className="columns">
        {[...shown, ...all.filter((c) => !shown.includes(c))].map((c, at) => {
          const { label } = columns[c];
          return (
            <li key={c}>
              <label className="check">
                <input type="checkbox" checked={at < shown.length} onChange={(e) => change(e.target.checked ? [...shown, c] : shown.filter((other) => other !== c))} />
                {label}
              </label>
              {at < shown.length && (
                <>
                  <button className="quiet up" aria-label={`Move ${label} to the left`} title="To the left" aria-disabled={at === 0} onClick={() => move(at, at - 1)}>
                    <Icon.Chevron />
                  </button>
                  <button className="quiet" aria-label={`Move ${label} to the right`} title="To the right" aria-disabled={at === shown.length - 1} onClick={() => move(at, at + 1)}>
                    <Icon.Chevron />
                  </button>
                </>
              )}
            </li>
          );
        })}
      </ul>
      <div className="buttons">
        <button className="primary" onClick={close}>
          Done
        </button>
      </div>
    </Dialog>
  );
}
