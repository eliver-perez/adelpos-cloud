// El armazón del panel: el logo arriba y la navegación. En el teléfono la navegación es una
// barra abajo (Inicio, Cuentas, Alertas, Más); en la computadora, un menú lateral.

import type { ReactNode } from "react";

import { usePanel } from "../context";
import { Link, type Route } from "../router";
import { AccountsIcon, AlertsIcon, HomeIcon, MoreIcon } from "./Icons";

// Logo es el marcador de texto del logo de AD-EL POS (no hay archivo del logo en el proyecto).
export function Logo() {
  return (
    <span className="logo" aria-label="AD-EL POS Cloud">
      <span className="logo-mark" aria-hidden="true">
        AD
      </span>
      <span className="logo-text">
        <span className="logo-name">AD-EL POS</span>
        <span className="logo-product">Cloud · Panel</span>
      </span>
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
        {environmentBadge}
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
        <p className="nav-footer">{session.email}</p>
      </nav>
      <main className="content">{props.children}</main>
    </div>
  );
}
