// Alertas: la lista con filtros (sin atender o todas, por tipo y por sucursal) y el botón para
// atender cada una.

import { useState } from "react";

import { get, post, query } from "../api";
import { Button, Empty, Loading, Message, PageHeader, Segmented, ZoneNote } from "../components/Ui";
import { usePanel } from "../context";
import { formatInstant, restaurantZone } from "../format";
import { useAction, useResource } from "../hooks";
import { Link, navigate } from "../router";
import type { AlertItem, AlertList, BranchItem } from "../types";

// alertsPath arma la dirección de la pantalla con sus filtros.
function alertsPath(all: boolean, type: string, branch: string): string {
  return "/alertas" + query({ todas: all ? "1" : "", tipo: type, sucursal: branch });
}

// AlertCard es una alerta.
function AlertCard(props: { alert: AlertItem; onAttended: () => void }) {
  const { session } = usePanel();
  const action = useAction();
  const alert = props.alert;
  // Las alertas de un restaurante van en su zona; las del panel, en la del panel.
  const zone = alert.source === "cloud" ? alert.timezone || "UTC" : session.timezone;
  const zoneText = alert.source === "cloud" ? restaurantZone(alert.timezone) : session.timezone;
  const attend = async () => {
    const result = await action.run(() => post<unknown>(`/api/admin/alerts/${alert.id}/attend`, {}));
    if (result !== null) {
      props.onAttended();
    }
  };
  return (
    <li className={alert.attended_at ? "alert-card alert-attended" : "alert-card"}>
      <div className="alert-head">
        <span className="alert-title">{alert.description}</span>
        {alert.attended_at ? <span className="badge badge-waiting">Atendida</span> : <span className="badge badge-trouble">Sin atender</span>}
      </div>
      <div className="alert-where">
        {alert.source === "panel" ? (
          "Acceso al panel"
        ) : (
          <>
            <Link to={"/sucursales/" + alert.branch_id}>{alert.branch_name}</Link> · {alert.account_name}
          </>
        )}
      </div>
      <div className="alert-when muted">
        {alert.occurrences} {alert.occurrences === 1 ? "vez" : "veces"} · primera {formatInstant(alert.first_seen_at, zone)} · última{" "}
        {formatInstant(alert.last_seen_at, zone)} ({zoneText})
        {alert.attended_at ? ` · atendida ${formatInstant(alert.attended_at, zone)}` : ""}
      </div>
      <Message kind="error">{action.error}</Message>
      <div className="alert-foot">
        <details className="alert-detail">
          <summary>Detalle</summary>
          <p className="mono">{alert.type}</p>
          <pre>{JSON.stringify(alert.detail, null, 2)}</pre>
        </details>
        {alert.attended_at ? null : (
          <Button onClick={attend} variant="primary" busy={action.busy}>
            Atender
          </Button>
        )}
      </div>
    </li>
  );
}

// AlertsScreen es la pantalla de alertas.
export function AlertsScreen(props: { all: boolean; type: string; branch: string }) {
  const [attended, setAttended] = useState(0);
  const alerts = useResource(`alerts:${props.all}:${props.type}:${props.branch}:${attended}`, () =>
    get<AlertList>("/api/admin/alerts" + query({ all: props.all ? "1" : "", type: props.type, branch: props.branch })),
  );
  const branches = useResource("alert-branches", () => get<{ branches: BranchItem[] }>("/api/admin/branches"));
  const list = alerts.data?.alerts ?? [];
  return (
    <>
      <PageHeader title="Alertas" />
      <div className="filters">
        <Segmented
          label="Cuáles"
          value={props.all ? "all" : "open"}
          onChange={(value) => navigate(alertsPath(value === "all", props.type, props.branch), true)}
          options={[
            { value: "open", label: "Sin atender" },
            { value: "all", label: "Todas" },
          ]}
        />
        <div className="field">
          <label htmlFor="alert-type">Tipo</label>
          <select id="alert-type" value={props.type} onChange={(event) => navigate(alertsPath(props.all, event.target.value, props.branch), true)}>
            <option value="">Todos los tipos</option>
            {(alerts.data?.types ?? []).map((item) => (
              <option key={item.type} value={item.type}>
                {item.description}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label htmlFor="alert-branch">Sucursal</label>
          <select id="alert-branch" value={props.branch} onChange={(event) => navigate(alertsPath(props.all, props.type, event.target.value), true)}>
            <option value="">Todas las sucursales</option>
            {(branches.data?.branches ?? []).map((branch) => (
              <option key={branch.id} value={branch.id}>
                {branch.name} · {branch.account_name}
              </option>
            ))}
          </select>
        </div>
      </div>
      <Message kind="error">{alerts.error}</Message>
      {alerts.loading && alerts.data === null ? <Loading /> : null}
      {alerts.data !== null && list.length === 0 ? <Empty>{props.all ? "No hay alertas." : "No hay alertas sin atender."}</Empty> : null}
      <ul className="list alerts">
        {list.map((alert) => (
          <AlertCard key={alert.source + alert.id} alert={alert} onAttended={() => setAttended((value) => value + 1)} />
        ))}
      </ul>
      <ZoneNote>Las alertas de un restaurante van en su zona horaria; las del acceso al panel, en la del panel.</ZoneNote>
    </>
  );
}
