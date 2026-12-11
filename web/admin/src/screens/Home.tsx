// Inicio: tarjetas con los números que importan, cada una lleva a su lista.

import { get } from "../api";
import { Button, Loading, Message, PageHeader, ZoneNote } from "../components/Ui";
import { usePanel } from "../context";
import { formatCount, formatInstant, formatNumber, statusLabels } from "../format";
import { useResource } from "../hooks";
import { Link } from "../router";
import type { BranchStatus, Overview } from "../types";

// Card es una tarjeta de inicio: un número grande, qué cuenta y a dónde lleva.
function Card(props: { to: string; value: number; label: string; tone: string }) {
  return (
    <Link to={props.to} className={"card card-" + props.tone}>
      <span className="card-value">{formatNumber(props.value)}</span>
      <span className="card-label">{props.label}</span>
    </Link>
  );
}

// Las cuatro tarjetas de estados, en el orden en que importan al revisar.
const statusCards: BranchStatus[] = ["up_to_date", "no_contact", "waiting", "trouble"];

// HomeScreen es la pantalla de inicio.
export function HomeScreen() {
  const { session } = usePanel();
  const overview = useResource("overview", () => get<Overview>("/api/admin/overview"));
  const data = overview.data;
  return (
    <>
      <PageHeader
        title="Inicio"
        actions={
          <Button onClick={overview.reload} busy={overview.loading && data !== null}>
            Actualizar
          </Button>
        }
      />
      <Message kind="error">{overview.error}</Message>
      {data === null ? (
        overview.loading ? <Loading /> : null
      ) : (
        <>
          <h2 className="cards-title">Sucursales</h2>
          <div className="cards">
            {statusCards.map((status) => (
              <Card
                key={status}
                to={"/sucursales?estado=" + status}
                value={data.branches[status]}
                label={statusLabels[status]}
                tone={status}
              />
            ))}
          </div>
          <h2 className="cards-title">Por atender</h2>
          <div className="cards">
            <Card to="/alertas" value={data.open_alerts} label="Alertas sin atender" tone="alerts" />
            <Card
              to="/sucursales?estado=trouble&motivo=quarantine"
              value={data.quarantined_records}
              label="Registros en cuarentena"
              tone="quarantine"
            />
            <Card
              to="/sucursales?estado=trouble&motivo=replacement_pending"
              value={data.pending_replacements}
              label="Reemplazos de computadora pendientes"
              tone="replacements"
            />
          </div>
          <p className="summary">
            {formatCount(data.total, "sucursal", "sucursales")} en {formatCount(data.accounts, "cuenta", "cuentas")}
            {data.branches.suspended > 0 ? `, ${formatCount(data.branches.suspended, "suspendida", "suspendidas")}` : ""}.{" "}
            <Link to="/sucursales">Ver todas las sucursales</Link>
          </p>
          <ZoneNote>
            Actualizado: {formatInstant(data.generated_at, session.timezone)} (zona {session.timezone}). «Sin contacto»: más
            de {session.stale_hours} horas sin comunicación.
          </ZoneNote>
        </>
      )}
    </>
  );
}
