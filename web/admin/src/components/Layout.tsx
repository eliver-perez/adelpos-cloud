// El armazón del panel: el logo arriba y la navegación. En el teléfono la navegación es una
// barra abajo (Inicio, Cuentas, Alertas, Más); en la computadora, un menú lateral. El selector
// de tema va en la barra superior (teléfono) y al pie del menú lateral (computadora).

import type { ReactNode } from "react";

import logoForDark from "../assets/logo-fondo-oscuro.png";
import logoForLight from "../assets/logo-fondo-claro.png";
import { usePanel } from "../context";
import { Link, type Route } from "../router";
import { AccountsIcon, AlertsIcon, HomeIcon, MoreIcon } from "./Icons";
import { ThemeMenu } from "./Theme";

// Logo es el logo de AD-EL POS con la palabra «Cloud» a su derecha, como texto (D-136). Van
// las dos versiones del logo y styles.css muestra la del tema en uso: así el cambio de tema es
// inmediato, sin esperar a que cargue la otra imagen. «large» es el de la pantalla de entrada.
export function Logo(props: { large?: boolean }) {
  return (
    <span className={props.large === true ? "logo logo-large" : "logo"}>
      <img className="logo-image logo-for-light" src={logoForLight} alt="AD-EL POS" width={384} height={89} />
      <img className="logo-image logo-for-dark" src={logoForDark} alt="AD-EL POS" width={384} height={89} />
      <span className="logo-cloud">Cloud</span>
    </span>
  );
}

// section dice a qué apartado de la navegación pertenece una pantalla.
function section(route: Route): string {
  switch (route.name) {
    case "home":
      return "home";
    case "accounts":
    case "account":
    case "branches":
    case "branch":
      return "accounts";
    case "alerts":
      return "alerts";
    default:
      return "more";
  }
}

// Los cuatro apartados de la navegación.
const items = [
  { key: "home", to: "/", label: "Inicio", icon: <HomeIcon /> },
  { key: "accounts", to: "/cuentas", label: "Cuentas", icon: <AccountsIcon /> },
  { key: "alerts", to: "/alertas", label: "Alertas", icon: <AlertsIcon /> },
  { key: "more", to: "/mas", label: "Más", icon: <MoreIcon /> },
];

// Layout pone el logo, la navegación y el contenido de la pantalla.
export function Layout(props: { route: Route; children: ReactNode }) {
  const { session } = usePanel();
  const current = section(props.route);
  const environmentBadge =
    session.environment !== "production" ? <span className="environment">Entorno: {session.environment}</span> : null;
  return (
    <div className="shell">
      <header className="topbar">
        <Logo />
        <div className="topbar-actions">
          {environmentBadge}
          <ThemeMenu placement="down" />
        </div>
      </header>
      <nav className="nav" aria-label="Navegación principal">
        <div className="nav-logo">
          <Logo />
          {environmentBadge}
        </div>
        <ul>
          {items.map((item) => (
            <li key={item.key}>
              <Link to={item.to} className={item.key === current ? "nav-item nav-item-active" : "nav-item"} ariaCurrent={item.key === current}>
                {item.icon}
                <span>{item.label}</span>
              </Link>
            </li>
          ))}
        </ul>
        <div className="nav-footer">
          <ThemeMenu placement="up" withLabel />
          <p className="nav-email">{session.email}</p>
        </div>
      </nav>
      <main className="content">{props.children}</main>
    </div>
  );
}
