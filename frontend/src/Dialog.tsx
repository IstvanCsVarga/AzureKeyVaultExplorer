import { useId, useLayoutEffect, useRef, type ReactNode } from "react";

/** Dialog covers the window until it is closed, also with Escape. */
export function Dialog({ title, close, children }: { title: string; close: () => void; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const id = useId();
  useLayoutEffect(() => {
    dialog.current!.showModal();
    return () => dialog.current?.close(); // gives the focus back to where it was
  }, []);
  return (
    <dialog ref={dialog} aria-labelledby={id} onClose={() => dialog.current?.open || close()}>
      <h2 id={id}>{title}</h2>
      {children}
    </dialog>
  );
}
