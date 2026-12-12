// El detalle de una sucursal: su estado, la función cloud, la computadora vinculada, la clave
// de conexión, la conexión automática, el reemplazo pendiente, la licencia y lo recibido. Las
// horas van en la zona del restaurante.

import { useState, type FormEvent } from "react";

import { get, post } from "../api";
import {
  Button,
  ConfirmDialog,
  CopyButton,
  Dialog,
  Empty,
  Facts,
  Field,
  Loading,
  Message,
  Mono,
  PageHeader,
  Reasons,
  Section,
  StatusBadge,
  Toggle,
  ZoneNote,
} from "../components/Ui";
import {
  cloudReasonLabels,
  formatCount,
  formatInstant,
  formatNumber,
  formatRelative,
  formatSkew,
  label,
  problemLabels,
  restaurantZone,
} from "../format";
import { useAction, useResource, useWide } from "../hooks";
import { Link } from "../router";
import type { BranchDetail, LinkCode, Replacement } from "../types";

// noData es lo que se muestra cuando una solicitud de reemplazo no tiene un dato: las que se
// guardaron antes de la migración 0004 no tienen revisión, activación ni IP.
const noData = "sin dato";

// replacementLicense describe la licencia que presentó la computadora que pide el reemplazo.
// Si se conoce la revisión de la computadora vinculada, la pone al lado: una revisión mayor
// delata una transferencia de la licencia.
function replacementLicense(item: Replacement, currentRevision: number | null | undefined): string {
  if (item.license_revision === null) {
    return noData;
  }
  let text = "revisión " + formatNumber(item.license_revision);
  if (currentRevision !== null && currentRevision !== undefined) {
    text += " (la vinculada tiene la " + formatNumber(currentRevision) + ")";
  }
  return text;
}

// Las acciones peligrosas que piden el nombre de la sucursal.
type Danger =
  | { kind: "unlink" }
  | { kind: "approve"; replacement: Replacement }
  | { kind: "reject"; replacement: Replacement }
  | { kind: "license"; licenseId: string };

// BranchDetailScreen es la pantalla de una sucursal.
export function BranchDetailScreen(props: { id: string }) {
  const branch = useResource("branch:" + props.id, () => get<BranchDetail>("/api/admin/branches/" + props.id));
  const [danger, setDanger] = useState<Danger | null>(null);
  const [code, setCode] = useState<LinkCode | null>(null);
  const action = useAction();
  const data = branch.data;
  const path = "/api/admin/branches/" + props.id;

  // act hace una acción que responde el detalle actualizado de la sucursal.
  const act = async (route: string, body: unknown) => {
    const updated = await action.run(() => post<BranchDetail>(path + route, body));
    if (updated !== null) {
      branch.replace(updated);
      setDanger(null);
    }
  };
  // generateCode genera una clave de conexión y la muestra una vez.
  const generateCode = async () => {
    const created = await action.run(() => post<LinkCode>(path + "/link-code", {}));
    if (created !== null) {
      setCode(created);
    }
  };

  if (data === null) {
    return (
      <>
        <PageHeader title="Sucursal" back={{ to: "/sucursales", label: "Sucursales" }} />
        {branch.loading ? <Loading /> : <Message kind="error">{branch.error}</Message>}
      </>
    );
  }
  const zone = data.timezone || "UTC";
  const when = (value: string | null | undefined) => formatInstant(value, zone);
  // changeLicense cambia la licencia; si hay una computadora vinculada, antes pide confirmarlo.
  const changeLicense = (licenseId: string) => {
    if (data.link !== null) {
      setDanger({ kind: "license", licenseId });
    } else {
      void act("/license", { license_id: licenseId });
    }
  };
  const pending = data.replacements.filter((item) => item.status === "pending");
  const approved = data.replacements.filter((item) => item.status === "approved");

  return (
    <>
      <PageHeader
        title={data.name}
        back={{ to: "/cuentas/" + data.account_id, label: data.account_name }}
        subtitle={
          <>
            <StatusBadge status={data.status} /> <Reasons reasons={data.reasons} />
          </>
        }
        actions={<Button onClick={branch.reload}>Actualizar</Button>}
      />
      <ZoneNote>Horas en la zona del restaurante: {restaurantZone(data.timezone)}.</ZoneNote>
      {danger === null ? <Message kind="error">{action.error}</Message> : null}

      {pending.length > 0 ? (
        <Section
          title="Reemplazo de computadora pendiente"
          note="Otra computadora con la licencia de esta sucursal pidió conectarse en lugar de la actual."
        >
          {pending.map((item) => (
            <div className="callout" key={item.id}>
              <Facts
                items={[
                  ["Computadora nueva", <Mono>{item.server_id}</Mono>],
                  ["Versión de AD-EL POS", item.app_version || "—"],
                  ["Licencia presentada", replacementLicense(item, data.cloud?.license_revision)],
                  ["Activación", item.activation_id === null ? noData : <Mono>{item.activation_id}</Mono>],
                  ["Dirección IP", item.ip === null ? noData : <Mono>{item.ip}</Mono>],
                  ["Lo pidió", `${when(item.requested_at)} (${item.requests} ${item.requests === 1 ? "vez" : "veces"})`],
                  ["Última vez", when(item.last_requested_at)],
                ]}
              />
              <p className="field-hint">
                Si la apruebas, esa computadora podrá conectarse sola durante {data.replacement_approval_days} días y la actual
                dejará de enviar datos.
              </p>
              <div className="form-actions">
                <Button onClick={() => setDanger({ kind: "reject", replacement: item })} variant="secondary">
                  Rechazar
                </Button>
                <Button onClick={() => setDanger({ kind: "approve", replacement: item })} variant="danger">
                  Aprobar
                </Button>
              </div>
            </div>
          ))}
        </Section>
      ) : null}
      {approved.length > 0 ? (
        <Message kind="info">
          Reemplazo aprobado para la computadora <Mono>{approved[0].server_id}</Mono>, vigente hasta{" "}
          {when(approved[0].approval_expires_at)}. Se usará cuando esa computadora se conecte. Licencia presentada:{" "}
          {replacementLicense(approved[0], data.cloud?.license_revision)}; activación:{" "}
          {approved[0].activation_id === null ? noData : <Mono>{approved[0].activation_id}</Mono>}; dirección IP:{" "}
          {approved[0].ip === null ? noData : <Mono>{approved[0].ip}</Mono>}.
        </Message>
      ) : null}

      <Section
        title="Computadora vinculada"
        actions={
          data.link !== null ? (
            <Button onClick={() => setDanger({ kind: "unlink" })} variant="danger">
              Desvincular
            </Button>
          ) : null
        }
      >
        {data.link === null ? (
          <Empty>Ninguna computadora está vinculada. Genera una clave de conexión o deja la conexión automática encendida.</Empty>
        ) : (
          <Facts
            items={[
              ["Instalación", <Mono>{data.link.server_id}</Mono>],
              ["Vinculada desde", when(data.link.linked_at)],
              ["Versión de AD-EL POS", data.link.app_version || "—"],
              ["Último contacto", `${when(data.link.last_contact_at)} (${formatRelative(data.link.last_contact_at)})`],
              ["Último lote", when(data.link.last_batch_at)],
              ["Diferencia de hora", formatSkew(data.link.skew_seconds)],
            ]}
          />
        )}
      </Section>

      <Section title="Conectar una computadora">
        <Toggle
          label={data.auto_link ? "Conexión automática encendida" : "Conexión automática apagada"}
          checked={data.auto_link}
          busy={action.busy}
          onChange={(enabled) => act("/auto-link", { enabled })}
        />
        <p className="field-hint">
          {data.auto_link
            ? "Una computadora con la licencia de esta sucursal y la función cloud activa se conecta sola. " +
              "Si ya hay otra vinculada, se pide tu aprobación."
            : "Para conectar una computadora hace falta una clave de conexión."}
        </p>
        <div className="form-actions">
          <Button onClick={generateCode} variant="primary" busy={action.busy}>
            Generar clave de conexión
          </Button>
        </div>
        <p className="field-hint">La clave se muestra una sola vez y vence en {data.link_code_hours} horas.</p>
      </Section>

      <Section title="Función cloud">
        {data.cloud === null ? (
          <Empty>Se conoce cuando una computadora se vincula con su licencia.</Empty>
        ) : (
          <Facts
            items={[
              ["Estado", <span className={data.cloud.active ? "ok-text" : "bad-text"}>{label(cloudReasonLabels, data.cloud.reason)}</span>],
              ["Vigente hasta", when(data.cloud.until)],
              ["Tolerancia hasta", when(data.cloud.grace_ends_at)],
              ["Revisión de la licencia", data.cloud.license_revision === null ? "—" : String(data.cloud.license_revision)],
              ["Evaluada", when(data.cloud.evaluated_at)],
            ]}
          />
        )}
      </Section>

      <LicenseSection data={data} busy={action.busy} onChange={changeLicense} />

      <DataSection data={data} when={when} />
      <RecordsSection data={data} when={when} />
      <QuarantineSection data={data} when={when} />

      <p className="summary">
        Cuenta: <Link to={"/cuentas/" + data.account_id}>{data.account_name}</Link>
        {data.account_status === "suspended" ? " (suspendida)" : ""}. Creada: {when(data.created_at)}.
      </p>

      {code !== null ? <LinkCodeDialog code={code} onClose={() => { setCode(null); branch.reload(); }} /> : null}
      {danger !== null ? (
        <DangerDialog
          danger={danger}
          name={data.name}
          busy={action.busy}
          error={action.error}
          onClose={() => {
            setDanger(null);
            action.clear();
          }}
          onConfirm={(typed) => {
            switch (danger.kind) {
              case "unlink":
                void act("/unlink", { confirm_name: typed });
                break;
              case "approve":
                void act(`/replacements/${danger.replacement.id}/approve`, { confirm_name: typed });
                break;
              case "reject":
                void act(`/replacements/${danger.replacement.id}/reject`, {});
                break;
              case "license":
                void act("/license", { license_id: danger.licenseId, confirm_name: typed });
                break;
            }
          }}
        />
      ) : null}
    </>
  );
}

// DangerDialog pide confirmar una acción sobre la sucursal.
function DangerDialog(props: {
  danger: Danger;
  name: string;
  busy: boolean;
  error: string;
  onConfirm: (typed: string) => void;
  onClose: () => void;
}) {
  const common = { busy: props.busy, error: props.error, onConfirm: props.onConfirm, onClose: props.onClose };
  switch (props.danger.kind) {
    case "unlink":
      return (
        <ConfirmDialog
          {...common}
          title="Desvincular la computadora"
          description={
            <p>
              La computadora dejará de enviar datos de <strong>{props.name}</strong> y la conexión automática se
              apagará. Para volver a conectar una, genera una clave o enciende la conexión automática.
            </p>
          }
          confirmLabel="Desvincular"
          expected={props.name}
          what="la sucursal"
        />
      );
    case "approve":
      return (
        <ConfirmDialog
          {...common}
          title="Aprobar el reemplazo"
          description={
            <p>
              La computadora <span className="mono">{props.danger.replacement.server_id}</span> podrá conectarse sola
              a <strong>{props.name}</strong>, y la actual dejará de enviar datos.
            </p>
          }
          confirmLabel="Aprobar reemplazo"
          expected={props.name}
          what="la sucursal"
        />
      );
    case "reject":
      return (
        <ConfirmDialog
          {...common}
          title="Rechazar el reemplazo"
          description={<p>La computadora actual sigue vinculada. Si la otra vuelve a pedirlo, aparecerá una solicitud nueva.</p>}
          confirmLabel="Rechazar"
        />
      );
    case "license":
      return (
        <ConfirmDialog
          {...common}
          title="Cambiar la licencia"
          description={
            <p>
              La sucursal tiene una computadora vinculada. Con otra licencia, la nube revisará la función cloud con la
              licencia nueva: <span className="mono">{props.danger.licenseId}</span>.
            </p>
          }
          confirmLabel="Cambiar licencia"
          expected={props.name}
          what="la sucursal"
        />
      );
  }
}

// LinkCodeDialog muestra la clave de conexión recién generada, con su vencimiento.
function LinkCodeDialog(props: { code: LinkCode; onClose: () => void }) {
  return (
    <Dialog title="Clave de conexión" onClose={props.onClose}>
      <div className="stack">
        <p>
          Para <strong>{props.code.branch_name}</strong> ({props.code.account_name}). Escríbela en AD-EL POS, en la pantalla de
          conexión con la nube.
        </p>
        <p className="link-code mono">{props.code.code}</p>
        <CopyButton text={props.code.code} label="Copiar clave" />
        <p className="field-hint">
          Vence: {formatInstant(props.code.expires_at, props.code.timezone || "UTC")} ({restaurantZone(props.code.timezone)}). Se muestra
          una sola vez: si la pierdes, genera otra.
        </p>
        <div className="dialog-actions">
          <Button onClick={props.onClose} variant="primary">
            Listo
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

// LicenseSection muestra el license_id de la sucursal y deja cambiarlo.
function LicenseSection(props: { data: BranchDetail; busy: boolean; onChange: (licenseId: string) => void }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(props.data.license_id);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    props.onChange(value.trim());
    setEditing(false);
  };
  return (
    <Section
      title="Licencia"
      actions={
        editing ? null : (
          <Button onClick={() => setEditing(true)} variant="secondary">
            Cambiar licencia
          </Button>
        )
      }
    >
      {editing ? (
        <form className="stack" onSubmit={submit}>
          <Field
            label="license_id nuevo"
            required
            spellCheck={false}
            autoCapitalize="off"
            autoComplete="off"
            className="mono-input"
            value={value}
            onChange={(event) => setValue(event.target.value)}
          />
          <div className="form-actions">
            <Button onClick={() => setEditing(false)} variant="ghost">
              Cancelar
            </Button>
            <Button type="submit" variant="primary" busy={props.busy}>
              Guardar
            </Button>
          </div>
        </form>
      ) : (
        <Facts items={[["license_id", <Mono>{props.data.license_id}</Mono>]]} />
      )}
    </Section>
  );
}

// DataSection muestra lo recibido: los flujos, el avance del historial y los lotes del
// historial anterior.
function DataSection(props: { data: BranchDetail; when: (value: string | null | undefined) => string }) {
  const data = props.data.data;
  if (data === null) {
    return null;
  }
  const history = data.streams.history;
  const progress =
    history.total_records > 0 ? Math.min(100, Math.floor((history.sent_records * 100) / history.total_records)) : history.complete ? 100 : 0;
  return (
    <Section title="Datos recibidos">
      <Facts
        items={[
          ["Época", data.epoch === null ? "Todavía no envía lotes" : <Mono>{data.epoch}</Mono>],
          ["Lotes en vivo", `${formatNumber(data.streams.live.last_sequence)} (último ${props.when(data.streams.live.last_batch_at)})`],
          [
            "Historial",
            history.complete
              ? `Completo: ${formatCount(history.sent_records, "registro", "registros")}`
              : `${formatNumber(history.sent_records)} de ${formatCount(history.total_records, "registro", "registros")} (${progress} %)`,
          ],
          ["Ya no están en el punto de venta", formatNumber(data.missing_after_restore)],
        ]}
      />
      {props.data.legacy_lots.length > 0 ? (
        <>
          <h3>Lotes del historial anterior</h3>
          <ul className="list compact">
            {props.data.legacy_lots.map((lot) => (
              <li key={lot.id} className="list-row">
                <Mono>{lot.id}</Mono>
                <span>
                  {formatCount(lot.rows, "registro", "registros")} · desde {props.when(lot.first_seen_at)}
                  {lot.completed_at ? ` · completo ${props.when(lot.completed_at)}` : " · incompleto"}
                  {lot.replaced_at ? ` · reemplazado ${props.when(lot.replaced_at)} (${lot.replaced_reason})` : ""}
                  {lot.current ? " · vigente" : ""}
                </span>
              </li>
            ))}
          </ul>
        </>
      ) : null}
    </Section>
  );
}

// RecordsSection cuenta los registros por tipo. Son decenas de tipos: la lista va plegada y se
// abre a petición, para que no tape el resto de la sucursal en el teléfono.
function RecordsSection(props: { data: BranchDetail; when: (value: string | null | undefined) => string }) {
  const wide = useWide();
  const records = props.data.records;
  if (records.length === 0) {
    return null;
  }
  const total = records.reduce((sum, record) => sum + record.total, 0);
  return (
    <Section title="Registros por tipo">
      <details className="records">
        <summary>
          Ver {formatCount(records.length, "tipo", "tipos")} · {formatCount(total, "registro", "registros")}
        </summary>
        {wide ? (
          <table className="table">
            <thead>
              <tr>
                <th>Tipo</th>
                <th className="number">Registros</th>
                <th className="number">Borrados</th>
                <th className="number">Ya no están</th>
                <th>Última actualización</th>
              </tr>
            </thead>
            <tbody>
              {records.map((record) => (
                <tr key={record.type}>
                  <td>
                    <Mono>{record.type}</Mono>
                    {record.legacy ? " (historial anterior)" : ""}
                    {record.known ? "" : " (desconocido)"}
                  </td>
                  <td className="number">{formatNumber(record.total)}</td>
                  <td className="number">{formatNumber(record.deleted)}</td>
                  <td className="number">{formatNumber(record.missing)}</td>
                  <td>{props.when(record.last_updated)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <ul className="record-list">
            {records.map((record) => (
              <li key={record.type} className="record-row">
                <span className="record-type">
                  <Mono>{record.type}</Mono>
                  {record.known ? "" : " (desconocido)"}
                </span>
                <span className="record-count">
                  {formatNumber(record.total)}
                  {record.deleted > 0 || record.missing > 0 ? (
                    <span className="muted">
                      {record.deleted > 0 ? formatCount(record.deleted, "borrado", "borrados") : ""}
                      {record.deleted > 0 && record.missing > 0 ? " · " : ""}
                      {record.missing > 0 ? `${formatNumber(record.missing)} ya no` : ""}
                    </span>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        )}
      </details>
    </Section>
  );
}

// QuarantineSection muestra los registros en cuarentena.
function QuarantineSection(props: { data: BranchDetail; when: (value: string | null | undefined) => string }) {
  const quarantine = props.data.quarantine;
  if (quarantine.total === 0) {
    return null;
  }
  return (
    <Section
      title="Cuarentena"
      note={
        quarantine.total > quarantine.shown
          ? `${formatCount(quarantine.total, "registro", "registros")}; se muestran los ${quarantine.shown} más recientes.`
          : `${formatCount(quarantine.total, "registro", "registros")}.`
      }
    >
      <ul className="list compact">
        {quarantine.rows.map((row) => (
          <li key={row.id} className="list-row">
            <span>
              <Mono>{row.type}</Mono> · {label(problemLabels, row.problem)}
              {row.column ? ` en «${row.column}»` : ""}
            </span>
            <span className="muted">
              {row.message} · registro <span className="mono">{row.record_id}</span> v{row.version} · {props.when(row.received_at)}
            </span>
          </li>
        ))}
      </ul>
    </Section>
  );
}
