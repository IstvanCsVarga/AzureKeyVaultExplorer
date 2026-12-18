import { useId, useLayoutEffect, useRef, type ReactNode } from "react";

/** Dialog covers the window until it is closed, also with Escape. While it has to stay, nothing closes it. */
export function Dialog({ title, close, stay = false, children }: { title: string; close: () => void; stay?: boolean; children: ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const id = useId();
  useLayoutEffect(() => {
    dialog.current!.showModal();
    return () => dialog.current?.close(); // gives the focus back to where it was
  }, []);
  return (
    <dialog
      ref={dialog}
      aria-labelledby={id}
      onCancel={(e) => stay && e.preventDefault()}
      // Not every browser asks before Escape closes it.
      onClose={() => dialog.current?.open || (stay ? dialog.current?.showModal() : close())}
    >
      <h2 id={id}>{title}</h2>
      {children}
    </dialog>
  );
}
