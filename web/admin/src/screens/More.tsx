// Más: la seguridad, la bitácora del panel, la apariencia (el tema), la versión del programa y
// salir.

import { ChevronIcon } from "../components/Icons";
import { ThemeOptions } from "../components/Theme";
import { Button, Facts, PageHeader, Section } from "../components/Ui";
import { usePanel } from "../context";
import { Link } from "../router";

// MoreScreen es la pantalla «Más».
export function MoreScreen() {
  const { session, logout } = usePanel();
  return (
    <>
      <PageHeader title="Más" />
      <ul className="list">
        <li>
          <Link to="/mas/seguridad" className="list-card">
            <span className="list-card-body">
              <span className="list-card-title">Seguridad</span>
              <span className="list-card-line muted">Contraseña, códigos de respaldo y dispositivos recordados</span>
            </span>
            <ChevronIcon />
          </Link>
        </li>
        <li>
          <Link to="/mas/bitacora" className="list-card">
            <span className="list-card-body">
              <span className="list-card-title">Bitácora del panel</span>
              <span className="list-card-line muted">Todo lo que se hizo en el panel, con la IP</span>
            </span>
            <ChevronIcon />
          </Link>
        </li>
      </ul>
      <Section
        title="Apariencia"
        note="Automático sigue el modo claro u oscuro de este dispositivo. La elección se guarda en este navegador."
      >
        <ThemeOptions />
      </Section>
      <Section title="Versión">
        <Facts
          items={[
            ["Programa", "adelcloud " + session.version],
            ["Contrato con AD-EL POS", session.contract_version],
            ["Entorno", session.environment],
            ["API pública", session.public_host],
            ["Zona horaria del panel", session.timezone],
            ["«Sin contacto» después de", `${session.stale_hours} horas`],
          ]}
        />
      </Section>
      <Section title="Sesión">
        <p>
          Entraste como <strong>{session.email}</strong>. La sesión se cierra sola después de 12 horas sin uso.
        </p>
        <div className="form-actions">
          <Button onClick={logout} variant="secondary">
            Salir
          </Button>
        </div>
      </Section>
    </>
  );
}
