import { useContext, useEffect, useId, useImperativeHandle, useRef, useState, type KeyboardEvent, type ReactNode, type Ref } from "react";
import { Kind, type Item } from "./api";
import { AppContext } from "./context";
import { away, moment, validity } from "./format";
import * as Icon from "./icons";
import { id, type Column, type Order } from "./items";

const height = 32; // of a row, as in the style sheet
const spare = 8; // rows above and below what can be seen

type Props = {
  vault: string;
  items: Item[];
  order: Order;
  sort: (o: Order) => void;
  selected: string;
  select: (item: string) => void;
  handle: Ref<{ focus: () => void }>;
  children: ReactNode; // what to show without any items
};

/** Table draws only the rows that can be seen, so that size does not matter. */
export function Table({ vault, items, order, sort, selected, select, handle, children }: Props) {
  const app = useContext(AppContext);
  const box = useRef<HTMLDivElement>(null);
  const [view, setView] = useState({ top: 0, height: 800 });
  const rowId = useId();
  const at = items.findIndex((i) => id(i) === selected);

  useEffect(() => {
    const measure = () => setView({ top: box.current!.scrollTop, height: box.current!.clientHeight });
    const observer = new ResizeObserver(measure);
    observer.observe(box.current!);
    return () => observer.disconnect();
  }, []);

  const go = (to: number) => {
    if (!items.length) return;
    const row = Math.max(0, Math.min(items.length - 1, to));
    select(id(items[row]));
    const b = box.current!;
    const top = row * height;
    // The head covers the first line of what can be seen.
    if (top < b.scrollTop) b.scrollTop = top;
    else if (top + 2 * height > b.scrollTop + view.height) b.scrollTop = top + 2 * height - view.height;
    setView({ top: b.scrollTop, height: view.height });
  };
  useImperativeHandle(handle, () => ({
    focus: () => {
      box.current!.focus();
      if (at < 0) go(0);
    },
  }));

  const keys = (e: KeyboardEvent) => {
    const page = Math.max(1, Math.floor(view.height / height) - 2);
    const to = { ArrowDown: at + 1, ArrowUp: at - 1, PageDown: at + page, PageUp: at - page, Home: 0, End: items.length - 1 }[e.key];
    if (to === undefined || e.metaKey || e.ctrlKey || e.altKey) return;
    e.preventDefault();
    go(to);
  };

  const first = Math.max(0, Math.floor(view.top / height) - spare);
  const last = Math.min(items.length, Math.ceil((view.top + view.height) / height) + spare);

  const head = (by: Column, label: string, firstDown = false) => {
    const sortedBy = order.by === by;
    return (
      <div role="columnheader" className={by} aria-label={label} aria-sort={sortedBy ? (order.down ? "descending" : "ascending") : "none"}>
        <button tabIndex={-1} onClick={() => sort({ by, down: sortedBy ? !order.down : firstDown })}>
          {label}
          {sortedBy && <Icon.Chevron />}
        </button>
      </div>
    );
  };

  return (
    <div
      ref={box}
      className="table"
      role="grid"
      aria-label={`Contents of ${vault}`}
      aria-rowcount={items.length + 1}
      aria-activedescendant={at >= first && at < last ? `${rowId}${at}` : undefined}
      tabIndex={0}
      onScroll={(e) => setView({ top: e.currentTarget.scrollTop, height: e.currentTarget.clientHeight || view.height })}
      onKeyDown={keys}
    >
      <div role="row" className="row head" aria-rowindex={1}>
        {head("name", "Name")}
        {head("expires", "Expires")}
        {head("updated", "Updated", true)}
        <div role="columnheader" className="actions" aria-label="Actions" />
      </div>
      {!items.length && children}
      <div className="rows" role="rowgroup" style={{ height: items.length * height }}>
        {items.slice(first, last).map((item, i) => {
          const row = first + i;
          const until = validity(item);
          return (
            <div
              key={id(item)}
              id={`${rowId}${row}`}
              role="row"
              className="row"
              aria-rowindex={row + 2}
              aria-selected={row === at}
              style={{ transform: `translateY(${row * height}px)` }}
              onClick={() => go(row)}
            >
              <div role="gridcell" className="name" title={item.name}>
                <Icon.KindIcon kind={item.kind} />
                <span>{item.name}</span>{" "}
                {!item.enabled && <span className="badge">Disabled</span>}
              </div>
              <div role="gridcell" className="expires" data-level={until?.level} title={until ? `${moment(item.notBefore) && `From ${moment(item.notBefore)} `}${moment(item.expires) && `until ${moment(item.expires)}`}` : undefined}>
                {until?.text}
              </div>
              <div role="gridcell" className="updated" title={moment(item.updated)}>
                {away(item.updated)}
              </div>
              <div role="gridcell" className="actions">
                {item.kind === Kind.Secret && (
                  <button
                    className="quiet"
                    tabIndex={-1}
                    aria-label={`Copy ${item.name}`}
                    title="Copy value"
                    onClick={(e) => {
                      e.stopPropagation(); // copying does not select
                      app.copy(vault, item.name, "");
                    }}
                  >
                    <Icon.Copy />
                  </button>
                )}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
