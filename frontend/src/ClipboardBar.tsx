import { useCallback, useEffect, useRef, useState } from "react";
import { problem, service, type Problem } from "./api";
import type { Secret } from "./context";
import { Copy } from "./icons";
import { Trouble } from "./Trouble";

type Copied = {
  /** there is the secret on the clipboard. Its time is up at until, or never if that is Infinity. */
  there?: { what: string; until: number };
  /** last is a try that has not put anything there, or not yet. */
  last?: { name: string; problem?: Problem };
};

/** useClipboard copies secrets and knows what has become of them. */
export function useClipboard() {
  const [copied, setCopied] = useState<Copied>({});
  const tries = useRef({ last: 0, there: 0 });
  /** gone is for what is not there any more, whatever may have come after it. */
  const gone = useCallback((what: Copied["there"]) => setCopied((old) => (old.there === what ? { last: old.last } : old)), []);
  return {
    copied,
    copy: ({ vault, name, version = "", older, part = "" }: Secret) => {
      const mine = ++tries.current.last;
      setCopied(({ there }) => ({ there, last: { name } }));
      service.Copy(vault, name, version, part).then(
        (seconds) => {
          if (mine < tries.current.there) return; // a later one has replaced it
          tries.current.there = mine;
          const only = [part && "a part", older && "an older version"].filter(Boolean).join(" of ");
          const there = { what: `${name} from ${vault}${only && ` (only ${only})`}`, until: seconds ? Date.now() + seconds * 1000 : Infinity };
          setCopied(({ last }) => ({ there, last: mine === tries.current.last ? undefined : last }));
        },
        // Go leaves what is on the clipboard there.
        (e) => mine === tries.current.last && setCopied(({ there }) => ({ there, last: { name, problem: problem(e) } })),
      );
    },
    clear: () =>
      void service.ClearClipboard().then(
        () => gone(copied.there),
        (e) => setCopied(({ there }) => ({ there, last: { name: "", problem: problem(e) } })),
      ),
    gone,
    /** forget drops the last try, and what may still be heard of it. */
    forget: useCallback(() => {
      tries.current.last++;
      setCopied(({ there }) => ({ there }));
    }, []),
  };
}

export function ClipboardBar({ copied: { there, last }, clear, gone, forget }: Omit<ReturnType<typeof useClipboard>, "copy">) {
  const [now, setNow] = useState(Date.now());
  const [seen, setSeen] = useState(0); // when Go has last said that it is still there
  // The buttons go away once they have done their job. Then the keyboard goes
  // back to what had it before the bar.
  const before = useRef<Element | null>(null);
  const handBack = useCallback((button: HTMLButtonElement | null) => () => {
    if (button === document.activeElement) (before.current as HTMLElement | null)?.focus();
  }, []);

  const until = there?.until ?? Infinity;
  useEffect(() => {
    setNow(Date.now());
    if (until === Infinity) return;
    const timer = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(timer);
  }, [until]);
  // Only Go knows whether it is still there. Something else may have been copied,
  // and clearing can take a few tries while another app uses the clipboard.
  const up = now >= until;
  useEffect(() => {
    if (!there) return;
    const ask = () => void service.OnClipboard().then((yes) => (yes ? setSeen(Date.now()) : gone(there)));
    if (up) ask();
    const timer = setInterval(ask, 1000);
    return () => clearInterval(timer);
  }, [there, up]);
  const late = seen > until + 2000;

  const status = [
    last && !last.problem && `Copying ${last.name}…`,
    there && `${there.what} ${last || late ? "is still on the clipboard" : until === Infinity ? "stays on the clipboard until you copy something else" : "is on the clipboard"}.`,
    late && "It could not be cleared yet.",
  ];
  return (
    <aside
      className={there || last ? "clipboard open" : "clipboard"}
      aria-label="Clipboard"
      onFocus={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) before.current = e.relatedTarget;
      }}
    >
      {last?.problem && <Trouble problem={last.problem} />}
      <div>
        {(there || last) && <Copy />}
        {/* The countdown is left out of what screen readers announce. */}
        <p role="status">{status.filter(Boolean).join(" ")}</p>
        {there && until !== Infinity && !late && <span className="countdown">Cleared in {Math.max(1, Math.ceil((until - now) / 1000))} s</span>}
        {(last?.problem || (there && until === Infinity)) && (
          <button ref={handBack} onClick={last ? forget : () => gone(there)}>
            Dismiss
          </button>
        )}
        {there && until !== Infinity && (
          <button ref={handBack} onClick={clear}>
            Clear now
          </button>
        )}
      </div>
    </aside>
  );
}
