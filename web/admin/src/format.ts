// Formatos para mostrar: horas en una zona horaria, tiempos relativos, números y los textos de
// los estados y los códigos que manda la API.

import type { BranchStatus } from "./types";

// parseInstant lee un instante de la API. La API manda microsegundos («.000000Z»); se recortan
// a milisegundos, que es lo que entiende Date en todos los navegadores.
export function parseInstant(value: string): Date {
  return new Date(value.replace(/(\.\d{3})\d+/, "$1"));
}

// formatInstant muestra un instante en una zona horaria: «11 dic 2026, 14:05».
export function formatInstant(value: string | null | undefined, timezone: string): string {
  if (!value) {
    return "—";
  }
  const date = parseInstant(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return new Intl.DateTimeFormat("es-MX", {
    timeZone: timezone || "UTC",
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(date);
}

// formatRelative dice hace cuánto pasó un instante: «hace 5 min», «hace 3 h», «hace 2 días».
export function formatRelative(value: string | null | undefined, now: Date = new Date()): string {
  if (!value) {
    return "nunca";
  }
  const seconds = Math.round((now.getTime() - parseInstant(value).getTime()) / 1000);
  if (seconds < 0) {
    return "en el futuro";
  }
  if (seconds < 60) {
    return "hace un momento";
  }
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) {
    return `hace ${minutes} min`;
  }
  const hours = Math.floor(minutes / 60);
  if (hours < 48) {
    return `hace ${hours} h`;
  }
  return `hace ${Math.floor(hours / 24)} días`;
}

// formatNumber escribe un número con separador de miles.
export function formatNumber(value: number): string {
  return new Intl.NumberFormat("es-MX").format(value);
}

// formatCount escribe una cantidad con su palabra en singular o plural: «1 registro», «3,378 registros».
export function formatCount(value: number, singular: string, plural: string): string {
  return formatNumber(value) + " " + (value === 1 ? singular : plural);
}

// formatSkew describe la diferencia de hora del punto de venta con la nube.
export function formatSkew(seconds: number | null): string {
  if (seconds === null) {
    return "—";
  }
  if (seconds === 0) {
    return "ninguna";
  }
  const amount = Math.abs(seconds);
  const text = amount < 120 ? `${amount} s` : `${Math.round(amount / 60)} min`;
  return seconds > 0 ? `${text} adelantada` : `${text} atrasada`;
}

// restaurantZone dice en qué zona están las horas de un restaurante.
export function restaurantZone(timezone: string): string {
  return timezone !== "" ? timezone : "UTC (el restaurante todavía no envía su zona horaria)";
}

// Textos de los estados, en el orden de la tabla del prompt.
export const statusOrder: BranchStatus[] = ["suspended", "waiting", "trouble", "no_contact", "up_to_date"];

// statusFilterOrder es el orden de los estados en el filtro de sucursales: del normal al raro.
export const statusFilterOrder: BranchStatus[] = ["up_to_date", "no_contact", "waiting", "trouble", "suspended"];

export const statusLabels: Record<BranchStatus, string> = {
  suspended: "Suspendida",
  waiting: "Esperando conexión",
  trouble: "Con problema",
  no_contact: "Sin contacto",
  up_to_date: "Al día",
};

// Motivos de «Con problema».
export const reasonLabels: Record<string, string> = {
  cloud_inactive: "La función cloud no está activa",
  quarantine: "Registros en cuarentena",
  control_mismatch: "Diferencia en los totales de control",
  replacement_pending: "Reemplazo de computadora pendiente",
};

// Motivos del estado de la función «cloud».
export const cloudReasonLabels: Record<string, string> = {
  active: "Activa",
  grace: "Activa, en su periodo de tolerancia",
  license_revoked: "Inactiva: la licencia no está activa",
  license_expired: "Inactiva: la licencia está vencida",
  not_in_features: "Inactiva: la licencia no incluye cloud",
  without_terms: "Inactiva: la licencia no trae la condición de cloud",
  malformed_terms: "Inactiva: la condición de cloud está mal formada",
  expired: "Inactiva: venció, incluida su tolerancia",
  license_missing: "Sin licencia guardada",
};

// Problemas de un registro en cuarentena (los del contrato).
export const problemLabels: Record<string, string> = {
  data_missing: "No trae «data»",
  forbidden_column: "Trae una columna prohibida",
  missing_column: "Falta una columna obligatoria",
  invalid_value: "Valor que no cumple su tipo o formato",
  id_mismatch: "El id no sigue la regla de su tipo",
  append_only_version: "Versión distinta de 1 en un tipo que solo se agrega",
  append_only_deleted: "Borrado en un tipo que solo se agrega",
  unsafe_json: "Datos que la nube no guarda",
};

// Acciones de la bitácora del panel.
export const actionLabels: Record<string, string> = {
  "user.create": "Usuario del panel creado (terminal)",
  "password.change": "Contraseña cambiada",
  "2fa.reset": "Segundo factor restablecido (terminal)",
  "2fa.enable": "Segundo factor activado",
  "login.password": "Contraseña correcta",
  "login.success": "Entrada al panel",
  logout: "Salida del panel",
  "access.failure": "Intento fallido",
  "access.lockout": "Bloqueo por intentos fallidos",
  "backup_codes.regenerate": "Códigos de respaldo nuevos",
  "device.forget": "Dispositivo olvidado",
  "device.forget_all": "Todos los dispositivos olvidados",
  "account.create": "Cuenta creada",
  "account.suspend": "Cuenta suspendida",
  "account.reactivate": "Cuenta reactivada",
  "branch.create": "Sucursal creada",
  "branch.set_license": "Licencia de la sucursal cambiada",
  "branch.link_code": "Clave de conexión generada",
  "branch.unlink": "Instalación desvinculada",
  "branch.set_auto_link": "Conexión automática cambiada",
  "link_replacement.approve": "Reemplazo aprobado",
  "link_replacement.reject": "Reemplazo rechazado",
  "alert.attend": "Alerta atendida",
  "view.overview": "Consulta: inicio",
  "view.accounts": "Consulta: cuentas",
  "view.account": "Consulta: cuenta",
  "view.branches": "Consulta: sucursales",
  "view.branch": "Consulta: sucursal",
  "view.alerts": "Consulta: alertas",
  "view.security": "Consulta: seguridad",
  "view.audit": "Consulta: bitácora",
};

// label busca el texto de un código, o devuelve el código si no lo conoce.
export function label(labels: Record<string, string>, code: string): string {
  return labels[code] ?? code;
}

// groupSecret separa el secreto en grupos de cuatro para escribirlo a mano.
export function groupSecret(secret: string): string {
  return secret.replace(/(.{4})/g, "$1 ").trim();
}
