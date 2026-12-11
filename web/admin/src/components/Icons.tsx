// Íconos del panel, dibujados en SVG aquí mismo (sin librerías de íconos). Todos son de
// 24 × 24, con el color del texto que los rodea.

import type { ReactNode } from "react";

// Icon envuelve los trazos de un ícono.
function Icon(props: { children: ReactNode }) {
  return (
    <svg
      className="icon"
      viewBox="0 0 24 24"
      width="24"
      height="24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {props.children}
    </svg>
  );
}

// HomeIcon: una casa (Inicio).
export function HomeIcon() {
  return (
    <Icon>
      <path d="M3 10.5 12 3l9 7.5" />
      <path d="M5 9.5V21h5v-6h4v6h5V9.5" />
    </Icon>
  );
}

// AccountsIcon: un edificio (Cuentas).
export function AccountsIcon() {
  return (
    <Icon>
      <rect x="4" y="3" width="16" height="18" rx="1.5" />
      <path d="M8 7h2M14 7h2M8 11h2M14 11h2M8 15h2M14 15h2" />
      <path d="M10 21v-3h4v3" />
    </Icon>
  );
}

// AlertsIcon: una campana (Alertas).
export function AlertsIcon() {
  return (
    <Icon>
      <path d="M6 16V11a6 6 0 0 1 12 0v5l1.5 2h-15Z" />
      <path d="M10 20a2 2 0 0 0 4 0" />
    </Icon>
  );
}

// MoreIcon: tres puntos (Más).
export function MoreIcon() {
  return (
    <Icon>
      <circle cx="5" cy="12" r="1.3" />
      <circle cx="12" cy="12" r="1.3" />
      <circle cx="19" cy="12" r="1.3" />
    </Icon>
  );
}

// ChevronIcon: una flecha a la derecha, para las filas que llevan a un detalle.
export function ChevronIcon() {
  return (
    <Icon>
      <path d="m9 6 6 6-6 6" />
    </Icon>
  );
}

// BackIcon: una flecha a la izquierda, para regresar.
export function BackIcon() {
  return (
    <Icon>
      <path d="m15 6-6 6 6 6" />
    </Icon>
  );
}
