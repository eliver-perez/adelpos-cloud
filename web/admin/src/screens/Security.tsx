// Seguridad: cambiar la contraseña, generar códigos de respaldo nuevos y los dispositivos
// recordados.

import { useState, type FormEvent } from "react";

import { get, post } from "../api";
import { BackupCodes } from "./Access";
import { Button, ConfirmDialog, Empty, Facts, Field, Loading, Message, PageHeader, Section, ZoneNote } from "../components/Ui";
import { usePanel } from "../context";
import { formatInstant } from "../format";
import { useAction, useResource } from "../hooks";
import type { DeviceView, SecurityView, SessionView } from "../types";

// PasswordForm cambia la contraseña. Al terminar, el panel cierra todas las sesiones.
function PasswordForm(props: { onChanged: () => void }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [repeat, setRepeat] = useState("");
  const [code, setCode] = useState("");
  const [mismatch, setMismatch] = useState("");
  const action = useAction();
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (next !== repeat) {
      setMismatch("Las dos contraseñas nuevas no coinciden.");
      return;
    }
    setMismatch("");
    const result = await action.run(() =>
      post<SessionView>("/api/admin/security/password", { current_password: current, new_password: next, code }),
    );
    if (result !== null) {
      props.onChanged();
    }
  };
  return (
    <form className="stack" onSubmit={submit}>
      <Field
        label="Contraseña actual"
        type="password"
        autoComplete="current-password"
        required
        value={current}
        onChange={(event) => setCurrent(event.target.value)}
      />
      <Field
        label="Contraseña nueva"
        type="password"
        autoComplete="new-password"
        minLength={12}
        hint="De 12 a 200 caracteres."
        required
        value={next}
        onChange={(event) => setNext(event.target.value)}
      />
      <Field
        label="Repite la contraseña nueva"
        type="password"
        autoComplete="new-password"
        required
        value={repeat}
        onChange={(event) => setRepeat(event.target.value)}
      />
      <Field
        label="Código del segundo factor"
        hint="De tu aplicación de autenticación, o uno de respaldo."
        autoComplete="one-time-code"
        required
        value={code}
        onChange={(event) => setCode(event.target.value)}
      />
      <Message kind="error">{mismatch || action.error}</Message>
      <p className="field-hint">Al cambiarla se cierran todas las sesiones, también esta, y se olvidan los dispositivos recordados.</p>
      <div className="form-actions">
        <Button type="submit" variant="primary" busy={action.busy}>
          Cambiar contraseña
        </Button>
      </div>
    </form>
  );
}

// BackupCodesForm genera códigos de respaldo nuevos; pide la contraseña.
function BackupCodesForm(props: { left: number; onGenerated: () => void }) {
  const [password, setPassword] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const action = useAction();
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const result = await action.run(() => post<{ backup_codes: string[] }>("/api/admin/security/backup-codes", { password }));
    if (result !== null) {
      setPassword("");
      setCodes(result.backup_codes);
      props.onGenerated();
    }
  };
  if (codes !== null) {
    return (
      <div className="stack">
        <Message kind="success">Estos son tus códigos nuevos. Los anteriores ya no sirven. Guárdalos: no se vuelven a mostrar.</Message>
        <BackupCodes codes={codes} />
        <div className="form-actions">
          <Button onClick={() => setCodes(null)} variant="secondary">
            Ya los guardé
          </Button>
        </div>
      </div>
    );
  }
  return (
    <form className="stack" onSubmit={submit}>
      <p>
        Te quedan <strong>{props.left}</strong> de 10. Al generar códigos nuevos, los anteriores dejan de servir.
      </p>
      <Field
        label="Tu contraseña"
        type="password"
        autoComplete="current-password"
        required
        value={password}
        onChange={(event) => setPassword(event.target.value)}
      />
      <Message kind="error">{action.error}</Message>
      <div className="form-actions">
        <Button type="submit" variant="primary" busy={action.busy}>
          Generar códigos nuevos
        </Button>
      </div>
    </form>
  );
}

// Devices muestra los dispositivos recordados y deja quitarlos.
function Devices(props: { devices: DeviceView[]; onChanged: () => void }) {
  const { session } = usePanel();
  const [confirmAll, setConfirmAll] = useState(false);
  const action = useAction();
  const forget = async (id: string) => {
    if ((await action.run(() => post<unknown>(`/api/admin/security/devices/${id}/forget`, {}))) !== null) {
      props.onChanged();
    }
  };
  const forgetAll = async () => {
    if ((await action.run(() => post<unknown>("/api/admin/security/devices/forget-all", {}))) !== null) {
      setConfirmAll(false);
      props.onChanged();
    }
  };
  if (props.devices.length === 0) {
    return <Empty>Ningún dispositivo recordado. Al entrar puedes marcar «Recordar este dispositivo 30 días».</Empty>;
  }
  return (
    <>
      <ul className="list">
        {props.devices.map((device) => (
          <li key={device.id} className="device">
            <div className="device-body">
              <span className="list-card-title">
                {device.browser}
                {device.current ? <span className="badge badge-active">Este dispositivo</span> : null}
              </span>
              <span className="muted">
                Último uso {formatInstant(device.last_used_at, session.timezone)} desde {device.last_ip} · vence{" "}
                {formatInstant(device.expires_at, session.timezone)}
              </span>
            </div>
            <Button onClick={() => forget(device.id)} variant="secondary" busy={action.busy}>
              Quitar
            </Button>
          </li>
        ))}
      </ul>
      <Message kind="error">{confirmAll ? "" : action.error}</Message>
      <div className="form-actions">
        <Button onClick={() => setConfirmAll(true)} variant="danger">
          Quitar todos
        </Button>
      </div>
      {confirmAll ? (
        <ConfirmDialog
          title="Quitar todos los dispositivos"
          description={<p>La próxima vez, cada navegador pedirá el código del segundo factor.</p>}
          confirmLabel="Quitar todos"
          busy={action.busy}
          error={action.error}
          onConfirm={forgetAll}
          onClose={() => setConfirmAll(false)}
        />
      ) : null}
    </>
  );
}

// SecurityScreen es la pantalla de seguridad.
export function SecurityScreen() {
  const { session, refreshSession } = usePanel();
  const security = useResource("security", () => get<SecurityView>("/api/admin/security"));
  const data = security.data;
  return (
    <>
      <PageHeader title="Seguridad" back={{ to: "/mas", label: "Más" }} />
      <Message kind="error">{security.error}</Message>
      {data === null ? (
        security.loading ? <Loading /> : null
      ) : (
        <>
          <Section title="Acceso">
            <Facts
              items={[
                ["Correo", data.email],
                ["Contraseña cambiada", formatInstant(data.password_changed_at, session.timezone)],
                ["Segundo factor desde", formatInstant(data.second_factor_since, session.timezone)],
              ]}
            />
          </Section>
          <Section title="Cambiar contraseña">
            <PasswordForm onChanged={refreshSession} />
          </Section>
          <Section title="Códigos de respaldo">
            <BackupCodesForm left={data.backup_codes_left} onGenerated={security.reload} />
          </Section>
          <Section title="Dispositivos recordados">
            <Devices devices={data.devices} onChanged={security.reload} />
          </Section>
          <ZoneNote>
            Horas en zona {session.timezone}. Para restablecer el segundo factor (si pierdes el teléfono y los códigos), en el
            servidor: adelcloud admin panel-2fa-restablecer.
          </ZoneNote>
        </>
      )}
    </>
  );
}
