// Enrutador mínimo con la History API, sin librerías. El panel en Go responde index.html en
// cualquier ruta que no sea /api/, así que las direcciones se pueden recargar o compartir.

import { useEffect, useState, type MouseEvent, type ReactNode } from "react";

// Route es una pantalla del panel, con sus datos de la dirección.
export type Route =
  | { name: "home" }
  | { name: "accounts"; search: string }
  | { name: "account"; id: string }
  | { name: "branches"; status: string; reason: string }
  | { name: "branch"; id: string }
  | { name: "alerts"; all: boolean; type: string; branch: string }
  | { name: "more" }
  | { name: "security" }
  | { name: "audit" }
  | { name: "notFound" };

// parseRoute convierte la dirección actual en una pantalla.
export function parseRoute(path: string, search: string): Route {
  const parameters = new URLSearchParams(search);
  const parts = path.replace(/\/+$/, "").split("/").filter((part) => part !== "");
  if (parts.length === 0) {
    return { name: "home" };
  }
  switch (parts[0]) {
    case "cuentas":
      if (parts.length === 1) {
        return { name: "accounts", search: parameters.get("q") ?? "" };
      }
      return parts.length === 2 ? { name: "account", id: parts[1] } : { name: "notFound" };
    case "sucursales":
      if (parts.length === 1) {
        return { name: "branches", status: parameters.get("estado") ?? "", reason: parameters.get("motivo") ?? "" };
      }
      return parts.length === 2 ? { name: "branch", id: parts[1] } : { name: "notFound" };
    case "alertas":
      return {
        name: "alerts",
        all: parameters.get("todas") === "1",
        type: parameters.get("tipo") ?? "",
        branch: parameters.get("sucursal") ?? "",
      };
    case "mas":
      if (parts.length === 1) {
        return { name: "more" };
      }
      if (parts[1] === "seguridad") {
        return { name: "security" };
      }
      if (parts[1] === "bitacora") {
        return { name: "audit" };
      }
      return { name: "notFound" };
    default:
      return { name: "notFound" };
  }
}

// navigate cambia de pantalla sin recargar la página.
export function navigate(to: string, replace = false): void {
  if (replace) {
    window.history.replaceState(null, "", to);
  } else {
    window.history.pushState(null, "", to);
  }
  window.dispatchEvent(new Event("panel:navigate"));
  if (!replace) {
    window.scrollTo(0, 0);
  }
}

// useRoute devuelve la pantalla actual y se actualiza al navegar (también con «atrás»).
export function useRoute(): Route {
  const read = () => parseRoute(window.location.pathname, window.location.search);
  const [route, setRoute] = useState<Route>(read);
  useEffect(() => {
    const update = () => setRoute(read());
    window.addEventListener("popstate", update);
    window.addEventListener("panel:navigate", update);
    return () => {
      window.removeEventListener("popstate", update);
      window.removeEventListener("panel:navigate", update);
    };
  }, []);
  return route;
}

// Link es un enlace del panel: navega sin recargar, salvo que se abra en otra pestaña.
export function Link(props: { to: string; className?: string; children: ReactNode; ariaCurrent?: boolean }) {
  const handleClick = (event: MouseEvent<HTMLAnchorElement>) => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    event.preventDefault();
    navigate(props.to);
  };
  return (
    <a
      href={props.to}
      className={props.className}
      onClick={handleClick}
      aria-current={props.ariaCurrent ? "page" : undefined}
    >
      {props.children}
    </a>
  );
}
