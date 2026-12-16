import { useEffect, useState } from "react";
import { problem, service, type Problem } from "./api";
import { Copy } from "./icons";
import { Trouble } from "./Trouble";

/** Copied is the last secret that was copied, or is about to be. */
export type Copied = {
  name: string;
  until?: number; // when Go clears the clipboard; Infinity if never
  problem?: Problem;
};

export function ClipboardBar({ copied, change }: { copied: Copied | null; change: (c: Copied | null) => void }) {
  const [now, setNow] = useState(Date.now());
  const until = copied?.until;
  useEffect(() => {
    setNow(Date.now());
    if (!until || until === Infinity) return;
    const timer = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(timer);
  }, [until]);
  useEffect(() => {
    if (until && now >= until) change(null);
  }, [until, now]);

  const clear = () =>
    void service.ClearClipboard().then(
      () => change(null),
      (e) => change({ ...copied!, problem: problem(e) }),
    );
  const there = copied && until;
  return (
    <aside className={copied ? "clipboard open" : "clipboard"} aria-label="Clipboard">
      {copied?.problem && <Trouble problem={copied.problem} />}
      <div>
        {copied && <Copy />}
        {/* The countdown is left out of what screen readers announce. */}
        <p role="status">
          {copied && !until && !copied.problem && `Copying ${copied.name}…`}
          {there && (until === Infinity ? `${copied.name} stays on the clipboard until you copy something else.` : `${copied.name} is on the clipboard.`)}
        </p>
        {there && until !== Infinity && (
          <>
            <span className="countdown">Cleared in {Math.max(1, Math.ceil((until - now) / 1000))} s</span>
            <button onClick={clear}>Clear now</button>
          </>
        )}
        {copied && (until === Infinity || (!until && copied.problem)) && <button onClick={() => change(null)}>Dismiss</button>}
      </div>
    </aside>
  );
}
