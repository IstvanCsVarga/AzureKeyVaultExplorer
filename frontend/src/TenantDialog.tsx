import { useContext, useRef, useState } from "react";
import { problem, service, until, type Problem, type Tenant } from "./api";
import { AppContext } from "./context";
import { Dialog } from "./Dialog";
import { tenantName } from "./format";
import * as Icon from "./icons";
import { Trouble } from "./Trouble";

/** TenantDialog lets the user go to another tenant, which closes all open vaults. */
export function TenantDialog({ close }: { close: () => void }) {
  const app = useContext(AppContext);
  const [to, setTo] = useState<Tenant | null>(null);
  const [trouble, setTrouble] = useState<Problem | null>(null);
  const asking = useRef<AbortController>(null);
  const tenants = app.tenants.value ?? [];
  const here = app.session.tenant;

  const change = (tenant: Tenant) => {
    if (tenant.id === here) return cancel();
    if (to) return;
    setTo(tenant);
    setTrouble(null);
    const stop = (asking.current = new AbortController());
    until(stop.signal, service.SwitchTenant(tenant.id)).then(
      app.enter, // the workspace starts over, without this dialog
      (e) => {
        if (stop.signal.aborted) return;
        setTo(null);
        setTrouble(problem(e));
      },
    );
  };
  const cancel = () => {
    close();
    if (!to) return;
    asking.current!.abort();
    void service.Stay().then(app.enter); // it may have been too late
  };
  return (
    <Dialog title="Change the tenant" close={cancel}>
      <p>Vaults that are open will be closed.</p>
      {trouble && <Trouble problem={trouble} />}
      <ul className="choices">
        {tenants.map((t) => (
          <li key={t.id}>
            <button aria-current={t.id === here} title={t.id} onClick={() => change(t)}>
              <bdi>{tenantName(t)}</bdi>
              {t.id === here && <Icon.Check />}
            </button>
          </li>
        ))}
      </ul>
      {!tenants.length && <p className="hint">{app.tenants.busy ? "Asking Azure for your tenants…" : "Azure does not name any other tenant."}</p>}
      <div className="buttons">
        <p role="status">{to && `Changing to ${tenantName(to)}…`}</p>
        <button onClick={cancel}>Cancel</button>
      </div>
    </Dialog>
  );
}
