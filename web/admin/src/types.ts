// Tipos de las respuestas de la API del panel (internal/panel en Go). Los nombres de los
// campos son los del JSON; los instantes son texto RFC 3339 en UTC («…T18:00:00.000000Z»).

// Paso del acceso en que está el navegador.
export type Step = "login" | "code" | "enroll" | "ready";

// Lo que el panel dice de la sesión (GET /api/admin/session).
export interface SessionView {
  step: Step;
  email?: string;
  csrf_token?: string;
  // Zona horaria en que el panel muestra sus horas (America/Monterrey por omisión).
  timezone: string;
  environment: string;
  public_host: string;
  version: string;
  contract_version: string;
  // Horas sin comunicación a partir de las cuales una sucursal está «Sin contacto».
  stale_hours: number;
  backup_codes_left?: number;
}

// Respuesta de activar el segundo factor: la sesión y los diez códigos de respaldo.
export interface EnrollResult {
  session: SessionView;
  backup_codes: string[];
}

// Datos para el código QR del segundo factor.
export interface SetupView {
  secret: string;
  otpauth_uri: string;
  issuer: string;
  account: string;
}

// Estados de una sucursal en el panel, en el orden de la tabla del prompt.
export type BranchStatus = "suspended" | "waiting" | "trouble" | "no_contact" | "up_to_date";

// Una sucursal en una lista.
export interface BranchItem {
  id: string;
  name: string;
  account_id: string;
  account_name: string;
  license_id: string;
  status: BranchStatus;
  reasons: string[];
  branch_status: string;
  auto_link: boolean;
  // Zona horaria del restaurante, o vacío si todavía no la envía.
  timezone: string;
  created_at: string;
  linked: boolean;
  last_contact_at: string | null;
  app_version: string;
  quarantined_records: number;
  pending_replacements: number;
  cloud_active: boolean | null;
  cloud_reason: string;
}

// Una cuenta en la lista de cuentas.
export interface AccountItem {
  id: string;
  name: string;
  email: string;
  status: string;
  created_at: string;
  branches: number;
  statuses: Partial<Record<BranchStatus, number>>;
}

// El detalle de una cuenta: la cuenta y sus sucursales.
export interface AccountView extends AccountItem {
  branch_list: BranchItem[];
}

// La pantalla de inicio.
export interface Overview {
  branches: Record<BranchStatus, number>;
  total: number;
  accounts: number;
  open_alerts: number;
  quarantined_records: number;
  pending_replacements: number;
  generated_at: string;
}

// El estado de la función «cloud» de la licencia.
export interface CloudState {
  active: boolean;
  reason: string;
  license_id: string;
  license_revision: number | null;
  until: string | null;
  grace_ends_at: string | null;
  evaluated_at: string;
}

// La instalación vinculada a una sucursal.
export interface LinkView {
  id: string;
  server_id: string;
  app_version: string;
  linked_at: string;
  last_contact_at: string | null;
  last_batch_at: string | null;
  // Diferencia entre la hora del punto de venta y la de la nube; positiva si va adelantado.
  skew_seconds: number | null;
}

// Lo que la nube ha recibido de la sucursal.
export interface DataState {
  epoch: string | null;
  streams: {
    live: { last_sequence: number; last_batch_at: string | null };
    history: {
      last_sequence: number;
      last_batch_at: string | null;
      complete: boolean;
      sent_records: number;
      total_records: number;
    };
  };
  legacy_batches_complete: string[];
  quarantined_records: number;
  missing_after_restore: number;
}

// Registros de un tipo.
export interface RecordCount {
  type: string;
  known: boolean;
  legacy: boolean;
  total: number;
  deleted: number;
  missing: number;
  last_updated: string;
}

// Un lote del historial anterior.
export interface LegacyLot {
  id: string;
  first_seen_at: string;
  completed_at: string | null;
  replaced_at: string | null;
  replaced_reason: string;
  rows: number;
  current: boolean;
}

// Un registro en cuarentena.
export interface QuarantineRow {
  id: string;
  type: string;
  record_id: string;
  version: number;
  problem: string;
  column: string;
  message: string;
  batch_id: string;
  received_at: string;
}

// Una solicitud de reemplazo de computadora.
export interface Replacement {
  id: string;
  server_id: string;
  app_version: string;
  status: "pending" | "approved";
  requested_at: string;
  last_requested_at: string;
  requests: number;
  approval_expires_at: string | null;
  // La revisión y el activation_id de la licencia presentada, y la IP de la última petición.
  // null en las solicitudes anteriores a la migración 0004: se muestran como «sin dato».
  license_revision: number | null;
  activation_id: string | null;
  ip: string | null;
}

// El detalle de una sucursal.
export interface BranchDetail extends BranchItem {
  account_status: string;
  cloud: CloudState | null;
  link: LinkView | null;
  data: DataState | null;
  records: RecordCount[];
  legacy_lots: LegacyLot[];
  quarantine: { total: number; rows: QuarantineRow[]; shown: number };
  replacements: Replacement[];
  link_code_hours: number;
  replacement_approval_days: number;
}

// Una clave de conexión recién generada. Se muestra una sola vez.
export interface LinkCode {
  code: string;
  expires_at: string;
  branch_name: string;
  account_name: string;
  timezone: string;
}

// Una alerta, de la nube o del panel.
export interface AlertItem {
  id: string;
  source: "cloud" | "panel";
  type: string;
  description: string;
  account_id: string;
  account_name: string;
  branch_id: string;
  branch_name: string;
  timezone: string;
  occurrences: number;
  first_seen_at: string;
  last_seen_at: string;
  attended_at: string | null;
  detail: Record<string, unknown>;
}

// La lista de alertas, con los tipos que existen.
export interface AlertList {
  alerts: AlertItem[];
  types: { type: string; description: string }[];
}

// Un dispositivo recordado.
export interface DeviceView {
  id: string;
  browser: string;
  user_agent: string;
  created_at: string;
  expires_at: string;
  last_used_at: string;
  last_ip: string;
  current: boolean;
}

// La pantalla de seguridad.
export interface SecurityView {
  email: string;
  password_changed_at: string;
  second_factor_since: string | null;
  backup_codes_left: number;
  devices: DeviceView[];
}

// Un renglón de la bitácora del panel.
export interface AuditEntry {
  id: string;
  created_at: string;
  actor: string;
  email: string;
  ip: string;
  browser: string;
  action: string;
  account_id?: string;
  branch_id?: string;
  detail: Record<string, unknown>;
}
