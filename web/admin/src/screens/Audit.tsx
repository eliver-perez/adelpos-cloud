// La bitácora del panel: todo lo que se hizo, de lo más reciente a lo más antiguo, con la IP y
// el navegador. Las consultas se pueden ocultar.

import { useState } from "react";

import { get, query } from "../api";
import { Button, Checkbox, Empty, Loading, Message, PageHeader, ZoneNote } from "../components/Ui";
import { usePanel } from "../context";
import { actionLabels, formatInstant, label } from "../format";
import { useAction, useResource, useWide } from "../hooks";
import { Link } from "../router";
import type { AuditEntry } from "../types";

// Detail resume el detalle de un renglón: sus pares «clave: valor».
function Detail(props: { entry: AuditEntry }) {
  const pairs = Object.entries(props.entry.detail ?? {}).filter(([, value]) => value !== null && value !== "");
  if (pairs.length === 0 && !props.entry.branch_id) {
    return null;
  }
  return (
    <span className="audit-detail">
      {props.entry.branch_id ? <Link to={"/sucursales/" + props.entry.branch_id}>Ver sucursal</Link> : null}
      {pairs.map(([key, value]) => (
        <span key={key}>
          {key}: <span className="mono">{typeof value === "object" ? JSON.stringify(value) : String(value)}</span>
        </span>
      ))}
    </span>
  );
}

// AuditScreen es la pantalla de la bitácora.
export function AuditScreen() {
  const { session } = usePanel();
  const wide = useWide();
  const [showViews, setShowViews] = useState(false);
  const [older, setOlder] = useState<AuditEntry[]>([]);
  const [finished, setFinished] = useState(false);
  const more = useAction();
  const pageSize = 100;
  const audit = useResource("audit:" + showViews, () => {
    setOlder([]);
    setFinished(false);
    return get<{ entries: AuditEntry[] }>("/api/admin/audit" + query({ views: showViews ? "" : "0", limit: String(pageSize) }));
  });
  const entries = [...(audit.data?.entries ?? []), ...older];

  // loadMore trae los renglones anteriores al último que se ve.
  const loadMore = async () => {
    const last = entries[entries.length - 1];
    const page = await more.run(() =>
      get<{ entries: AuditEntry[] }>(
        "/api/admin/audit" + query({ views: showViews ? "" : "0", limit: String(pageSize), before: last.created_at }),
      ),
    );
    if (page !== null) {
      setOlder((current) => [...current, ...page.entries]);
      setFinished(page.entries.length < pageSize);
    }
  };

  return (
    <>
      <PageHeader title="Bitácora del panel" back={{ to: "/mas", label: "Más" }} />
      <Checkbox label="Mostrar también las consultas" checked={showViews} onChange={setShowViews} />
      <Message kind="error">{audit.error}</Message>
      {audit.loading && audit.data === null ? <Loading /> : null}
      {audit.data !== null && entries.length === 0 ? <Empty>La bitácora está vacía.</Empty> : null}
      {entries.length > 0 && wide ? (
        <table className="table">
          <thead>
            <tr>
              <th>Hora</th>
              <th>Qué</th>
              <th>Quién</th>
              <th>Desde</th>
              <th>Detalle</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((entry) => (
              <tr key={entry.id}>
                <td className="nowrap">{formatInstant(entry.created_at, session.timezone)}</td>
                <td>{label(actionLabels, entry.action)}</td>
                <td>{entry.actor}</td>
                <td>
                  {entry.ip}
                  {entry.browser ? (
                    <>
                      <br />
                      <span className="muted">{entry.browser}</span>
                    </>
                  ) : null}
                </td>
                <td>
                  <Detail entry={entry} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
      {entries.length > 0 && !wide ? (
        <ul className="list compact">
          {entries.map((entry) => (
            <li key={entry.id} className="list-row">
              <span className="list-card-title">{label(actionLabels, entry.action)}</span>
              <span className="muted">
                {[formatInstant(entry.created_at, session.timezone), entry.actor, entry.ip, entry.browser].filter(Boolean).join(" · ")}
              </span>
              <Detail entry={entry} />
            </li>
          ))}
        </ul>
      ) : null}
      <Message kind="error">{more.error}</Message>
      {entries.length >= pageSize && !finished ? (
        <div className="form-actions">
          <Button onClick={loadMore} busy={more.busy}>
            Ver anteriores
          </Button>
        </div>
      ) : null}
      <ZoneNote>Horas en zona {session.timezone}.</ZoneNote>
    </>
  );
}
