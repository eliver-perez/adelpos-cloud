// Las pantallas de acceso: correo y contraseña, el código del segundo factor, activarlo la
// primera vez (con el código QR) y los códigos de respaldo, que se muestran una sola vez.

import { useEffect, useState, type FormEvent, type ReactNode } from "react";

import { get, post } from "../api";
import { Logo } from "../components/Layout";
import { QrCode } from "../components/QrCode";
import { Button, Checkbox, CopyButton, Field, Loading, Message } from "../components/Ui";
import { groupSecret } from "../format";
import { useAction } from "../hooks";
import type { EnrollResult, SessionView, SetupView } from "../types";

// AccessCard es el marco de las pantallas de acceso: el logo y una tarjeta centrada.
function AccessCard(props: { title: string; children: ReactNode }) {
  return (
    <div className="access">
      <div className="access-card">
        <Logo large />
        <h1>{props.title}</h1>
        {props.children}
      </div>
    </div>
  );
}

// LoginScreen pide el correo y la contraseña.
export function LoginScreen(props: { notice: string; onSession: (session: SessionView) => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const action = useAction();
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const session = await action.run(() => post<SessionView>("/api/admin/login", { email, password }));
    if (session !== null) {
      setPassword("");
      props.onSession(session);
    }
  };
  return (
    <AccessCard title="Entrar al panel">
      <form onSubmit={submit} className="stack">
        <Message kind="info">{props.notice}</Message>
        <Field
          label="Correo"
          type="email"
          autoComplete="username"
          inputMode="email"
          required
          value={email}
          onChange={(event) => setEmail(event.target.value)}
        />
        <Field
          label="Contraseña"
          type="password"
          autoComplete="current-password"
          required
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />
        <Message kind="error">{action.error}</Message>
        <Button type="submit" variant="primary" busy={action.busy} wide>
          Entrar
        </Button>
      </form>
    </AccessCard>
  );
}

// CodeScreen pide el código de la aplicación de autenticación o uno de respaldo.
export function CodeScreen(props: { session: SessionView; onSession: (session: SessionView) => void; onCancel: () => void }) {
  const [code, setCode] = useState("");
  const [remember, setRemember] = useState(false);
  const action = useAction();
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const session = await action.run(() => post<SessionView>("/api/admin/login/code", { code, remember }));
    if (session !== null) {
      props.onSession(session);
    } else {
      setCode("");
    }
  };
  return (
    <AccessCard title="Código de verificación">
      <form onSubmit={submit} className="stack">
        <p>
          Escribe el código de 6 números de tu aplicación de autenticación para <strong>{props.session.email}</strong>.
          Si no tienes el teléfono, escribe uno de tus códigos de respaldo.
        </p>
        <Field
          label="Código"
          autoComplete="one-time-code"
          autoCapitalize="characters"
          spellCheck={false}
          required
          value={code}
          onChange={(event) => setCode(event.target.value)}
        />
        <Checkbox label="Recordar este dispositivo 30 días" checked={remember} onChange={setRemember} />
        <Message kind="error">{action.error}</Message>
        <Button type="submit" variant="primary" busy={action.busy} wide>
          Verificar
        </Button>
        <Button onClick={props.onCancel} variant="ghost" wide>
          Usar otra cuenta
        </Button>
      </form>
    </AccessCard>
  );
}

// EnrollScreen activa el segundo factor la primera vez: muestra el código QR y pide el primer
// código. Al terminar muestra los códigos de respaldo.
export function EnrollScreen(props: { session: SessionView; onEnrolled: (result: EnrollResult) => void; onCancel: () => void }) {
  const [setup, setSetup] = useState<SetupView | null>(null);
  const [code, setCode] = useState("");
  const [remember, setRemember] = useState(false);
  const loading = useAction();
  const action = useAction();
  useEffect(() => {
    void loading.run(() => get<SetupView>("/api/admin/2fa/setup")).then((value) => {
      if (value !== null) {
        setSetup(value);
      }
    });
  }, []);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const result = await action.run(() => post<EnrollResult>("/api/admin/2fa/setup", { code, remember }));
    if (result !== null) {
      props.onEnrolled(result);
    } else {
      setCode("");
    }
  };
  return (
    <AccessCard title="Activa el segundo factor">
      <ol className="steps">
        <li>Abre tu aplicación de autenticación (Google Authenticator, Microsoft Authenticator, 1Password…).</li>
        <li>Escanea este código QR, o escribe la clave a mano.</li>
        <li>Escribe el código de 6 números que te muestra.</li>
      </ol>
      {setup === null ? (
        loading.error !== "" ? <Message kind="error">{loading.error}</Message> : <Loading />
      ) : (
        <div className="enroll-qr">
          <QrCode text={setup.otpauth_uri} label={`Código QR para ${setup.account}`} />
          <p className="secret">
            Clave: <span className="mono">{groupSecret(setup.secret)}</span>
          </p>
          <p className="field-hint">
            Aparecerá como «{setup.issuer}» con tu correo {setup.account}.
          </p>
        </div>
      )}
      <form onSubmit={submit} className="stack">
        <Field
          label="Código de 6 números"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9 ]*"
          required
          value={code}
          onChange={(event) => setCode(event.target.value)}
        />
        <Checkbox label="Recordar este dispositivo 30 días" checked={remember} onChange={setRemember} />
        <Message kind="error">{action.error}</Message>
        <Button type="submit" variant="primary" busy={action.busy} disabled={setup === null} wide>
          Activar
        </Button>
        <Button onClick={props.onCancel} variant="ghost" wide>
          Cancelar
        </Button>
      </form>
    </AccessCard>
  );
}

// BackupCodesScreen muestra los códigos de respaldo recién generados. Es la única vez que se
// ven: hay que guardarlos antes de seguir.
export function BackupCodes(props: { codes: string[] }) {
  return (
    <div className="stack">
      <ul className="backup-codes">
        {props.codes.map((code) => (
          <li key={code} className="mono">
            {code}
          </li>
        ))}
      </ul>
      <CopyButton text={props.codes.join("\n")} label="Copiar los 10 códigos" />
    </div>
  );
}

// BackupCodesScreen es la pantalla que sigue a activar el segundo factor.
export function BackupCodesScreen(props: { codes: string[]; onDone: () => void }) {
  const [saved, setSaved] = useState(false);
  return (
    <AccessCard title="Guarda tus códigos de respaldo">
      <p>
        Si pierdes el teléfono, cada uno de estos códigos te deja entrar <strong>una sola vez</strong>. Guárdalos en un
        lugar seguro: no se vuelven a mostrar.
      </p>
      <BackupCodes codes={props.codes} />
      <Checkbox label="Ya los guardé en un lugar seguro" checked={saved} onChange={setSaved} />
      <Button onClick={props.onDone} variant="primary" disabled={!saved} wide>
        Entrar al panel
      </Button>
    </AccessCard>
  );
}
