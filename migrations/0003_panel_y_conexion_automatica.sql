-- Migración 0003: conexión automática (contrato 1.1.0) y panel de administración.
--
-- Conexión automática:
--   - core.branches.auto_link: la bandera «Conexión automática» de cada sucursal (D-129).
--   - core.link_replacements: las solicitudes de reemplazo de computadora que aprueba o
--     rechaza el propietario (D-128).
--   - core.find_branch_by_license: de qué sucursal es un license_id, antes de conocer la cuenta.
--
-- Panel (D-116 a D-125):
--   - el esquema «panel»: usuario, códigos de respaldo, sesiones, dispositivos recordados,
--     bitácora y alertas del panel. No lleva account_id ni seguridad por renglón: es del
--     administrador, no de un cliente.
--   - funciones SECURITY DEFINER para que el panel, con el usuario de la aplicación, sepa de
--     qué cuenta es cada cosa antes de abrir la transacción de esa cuenta (D-118).
--
-- Como en la 0001, {{app_role}} se sustituye por el usuario de la aplicación, que no puede
-- borrar renglones: las sesiones se cierran y los dispositivos se olvidan marcándolos, y el
-- mantenimiento (usuario dueño) borra los viejos.

-- ---------------------------------------------------------------------------------------
-- core.branches.auto_link: «Conexión automática». Encendida al crear la sucursal y en las
-- que ya existen. Desvincular desde el panel o la terminal la apaga.
-- ---------------------------------------------------------------------------------------
ALTER TABLE core.branches ADD COLUMN auto_link boolean NOT NULL DEFAULT true;

-- ---------------------------------------------------------------------------------------
-- core.link_replacements: una instalación con la licencia de una sucursal que ya tiene otra
-- computadora vinculada pide reemplazarla. La conexión automática nunca reemplaza sola: el
-- propietario aprueba (para ese par, por unos días) o rechaza.
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.link_replacements (
    id                       uuid PRIMARY KEY,
    account_id               uuid NOT NULL REFERENCES core.accounts (id),
    branch_id                uuid NOT NULL REFERENCES core.branches (id),
    -- El par que pide entrar.
    server_id                uuid NOT NULL,
    installation_public_key  text NOT NULL,
    -- La versión de AD-EL POS de su última petición.
    app_version              text NOT NULL,
    -- La vinculación que tenía la sucursal la primera vez que lo pidió (la que se reemplazaría).
    replaced_link_id         uuid REFERENCES core.links (id),
    -- «pending»: espera la decisión del propietario.
    -- «approved»: aprobada hasta approval_expires_at; el par puede volver a vincular.
    -- «rejected»: rechazada. «used»: el par ya quedó vinculado. «expired»: venció la aprobación.
    status                   text NOT NULL CHECK (status IN ('pending', 'approved', 'rejected', 'used', 'expired')),
    requested_at             timestamptz NOT NULL,
    last_requested_at        timestamptz NOT NULL,
    -- Cuántas veces llamó el par mientras la solicitud estuvo abierta.
    requests                 integer NOT NULL DEFAULT 1,
    -- Quién decidió y cuándo: «panel:<correo>» o «admin:<usuario>».
    decided_at               timestamptz,
    decided_by               text,
    approval_expires_at      timestamptz,
    -- Cuándo quedó cerrada como «used» o «expired».
    closed_at                timestamptz,
    CHECK (status <> 'approved' OR approval_expires_at IS NOT NULL)
);

-- Una sola solicitud abierta (pendiente o aprobada) por sucursal y par.
CREATE UNIQUE INDEX link_replacements_open_key ON core.link_replacements (branch_id, server_id, installation_public_key)
    WHERE status IN ('pending', 'approved');

CREATE INDEX link_replacements_pending_idx ON core.link_replacements (branch_id) WHERE status = 'pending';

ALTER TABLE core.link_replacements ENABLE ROW LEVEL SECURITY;

ALTER TABLE core.link_replacements FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant ON core.link_replacements
    USING (account_id = nullif(current_setting('app.account_id', true), '')::uuid)
    WITH CHECK (account_id = nullif(current_setting('app.account_id', true), '')::uuid);

CREATE POLICY owner_all ON core.link_replacements TO CURRENT_USER USING (true) WITH CHECK (true);

-- ---------------------------------------------------------------------------------------
-- Funciones SECURITY DEFINER nuevas. Como las de la 0001, devuelven solo identificadores.
-- ---------------------------------------------------------------------------------------

-- core.find_branch_by_license: la sucursal que tiene registrado un license_id, y su cuenta.
-- La usa la conexión automática (comprobación 6) y el panel al registrar una licencia.
CREATE FUNCTION core.find_branch_by_license(p_license_id uuid)
RETURNS TABLE (branch_id uuid, account_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT b.id, b.account_id
    FROM core.branches b
    WHERE b.license_id = p_license_id
$$;

-- core.find_branch: la cuenta de una sucursal.
CREATE FUNCTION core.find_branch(p_branch_id uuid)
RETURNS TABLE (account_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT b.account_id
    FROM core.branches b
    WHERE b.id = p_branch_id
$$;

-- core.account_ids: todas las cuentas, de la más antigua a la más nueva. El panel las recorre
-- una por una, cada una en su propia transacción.
CREATE FUNCTION core.account_ids()
RETURNS TABLE (account_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT a.id
    FROM core.accounts a
    ORDER BY a.created_at, a.id
$$;

-- ops.find_alert: la cuenta de una alerta.
CREATE FUNCTION ops.find_alert(p_alert_id uuid)
RETURNS TABLE (account_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT a.account_id
    FROM ops.alerts a
    WHERE a.id = p_alert_id
$$;

-- core.rehome_license: pasa la licencia guardada de un license_id a la sucursal que lo tiene
-- registrado (y a su cuenta). Es el único movimiento entre cuentas que hace el panel: cuando
-- un license_id que estuvo en otra sucursal se registra en una nueva, su revisión más alta la
-- sigue (así nadie puede presentar después una revisión vieja). Si la sucursal no tiene ese
-- license_id registrado no hace nada.
CREATE FUNCTION core.rehome_license(p_license_id uuid, p_branch_id uuid)
RETURNS void
LANGUAGE sql
VOLATILE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    UPDATE core.licenses l
    SET account_id = b.account_id,
        branch_id = b.id
    FROM core.branches b
    WHERE b.id = p_branch_id
      AND b.license_id = p_license_id
      AND l.license_id = p_license_id
$$;

REVOKE ALL ON FUNCTION core.find_branch_by_license(uuid) FROM PUBLIC;

REVOKE ALL ON FUNCTION core.find_branch(uuid) FROM PUBLIC;

REVOKE ALL ON FUNCTION core.account_ids() FROM PUBLIC;

REVOKE ALL ON FUNCTION ops.find_alert(uuid) FROM PUBLIC;

REVOKE ALL ON FUNCTION core.rehome_license(uuid, uuid) FROM PUBLIC;

-- ---------------------------------------------------------------------------------------
-- Esquema del panel de administración.
-- ---------------------------------------------------------------------------------------
CREATE SCHEMA panel;

-- panel.users: el administrador del panel. Solo puede haber uno (índice users_single_key).
CREATE TABLE panel.users (
    id                   uuid PRIMARY KEY,
    -- En minúsculas.
    email                text NOT NULL,
    -- argon2id en el formato PHC: «$argon2id$v=19$m=65536,t=3,p=2$<sal>$<hash>».
    password_hash        text NOT NULL,
    -- El secreto TOTP en base32, ya confirmado. Nulo mientras no active el segundo factor.
    totp_secret          text,
    totp_confirmed_at    timestamptz,
    -- El número del último paso de 30 s aceptado: un código no sirve dos veces.
    totp_last_step       bigint NOT NULL DEFAULT 0,
    created_at           timestamptz NOT NULL,
    password_changed_at  timestamptz NOT NULL,
    CHECK ((totp_secret IS NULL) = (totp_confirmed_at IS NULL))
);

CREATE UNIQUE INDEX users_email_key ON panel.users (email);

CREATE UNIQUE INDEX users_single_key ON panel.users ((true));

-- panel.backup_codes: los 10 códigos de respaldo. Solo su hash argon2id.
CREATE TABLE panel.backup_codes (
    id          uuid PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES panel.users (id) ON DELETE CASCADE,
    code_hash   text NOT NULL,
    created_at  timestamptz NOT NULL,
    -- Cuándo se usó. Un código usado no sirve otra vez.
    used_at     timestamptz,
    -- Cuándo dejó de servir porque se generaron otros o se restableció el segundo factor.
    revoked_at  timestamptz
);

CREATE INDEX backup_codes_open_idx ON panel.backup_codes (user_id) WHERE used_at IS NULL AND revoked_at IS NULL;

-- panel.sessions: las sesiones del navegador. Solo el SHA-256 del token de la cookie.
CREATE TABLE panel.sessions (
    id                   uuid PRIMARY KEY,
    user_id              uuid NOT NULL REFERENCES panel.users (id) ON DELETE CASCADE,
    token_sha256         text NOT NULL CHECK (token_sha256 ~ '^[0-9a-f]{64}$'),
    -- El token contra CSRF: el frontend lo manda en X-CSRF-Token.
    csrf_token           text NOT NULL,
    -- «password»: falta el código. «enroll»: falta activar el segundo factor. «full»: adentro.
    state                text NOT NULL CHECK (state IN ('password', 'enroll', 'full')),
    -- El secreto TOTP que se está activando (solo en «enroll»).
    totp_pending_secret  text,
    created_at           timestamptz NOT NULL,
    last_seen_at         timestamptz NOT NULL,
    ip                   text NOT NULL,
    user_agent           text NOT NULL,
    -- Cuándo y por qué terminó: «logout», «expired», «replaced», «password_changed», «2fa_reset».
    ended_at             timestamptz,
    end_reason           text
);

CREATE UNIQUE INDEX sessions_token_key ON panel.sessions (token_sha256);

-- panel.devices: los navegadores recordados 30 días. Solo el SHA-256 del token de la cookie.
CREATE TABLE panel.devices (
    id            uuid PRIMARY KEY,
    user_id       uuid NOT NULL REFERENCES panel.users (id) ON DELETE CASCADE,
    token_sha256  text NOT NULL CHECK (token_sha256 ~ '^[0-9a-f]{64}$'),
    user_agent    text NOT NULL,
    created_at    timestamptz NOT NULL,
    expires_at    timestamptz NOT NULL,
    last_used_at  timestamptz NOT NULL,
    last_ip       text NOT NULL,
    -- Cuándo se quitó desde el panel, o al cambiar la contraseña o el segundo factor.
    revoked_at    timestamptz
);

CREATE UNIQUE INDEX devices_token_key ON panel.devices (token_sha256);

-- panel.audit: todo lo que pasa en el panel, con la IP. También los comandos de la terminal
-- que tocan al usuario del panel.
CREATE TABLE panel.audit (
    id          uuid PRIMARY KEY,
    created_at  timestamptz NOT NULL,
    -- «panel:<correo>», «anonymous» (antes de entrar) o «admin:<usuario del sistema>».
    actor       text NOT NULL,
    -- El correo con el que se intentó entrar, o el del usuario.
    email       text NOT NULL DEFAULT '',
    ip          text NOT NULL DEFAULT '',
    user_agent  text NOT NULL DEFAULT '',
    action      text NOT NULL,
    -- La cuenta y la sucursal que tocó la acción, si tocó alguna.
    account_id  uuid,
    branch_id   uuid,
    detail      jsonb NOT NULL DEFAULT '{}'
);

CREATE INDEX audit_created_idx ON panel.audit (created_at);

-- Para el límite de intentos: los fallos y los bloqueos recientes.
CREATE INDEX audit_access_idx ON panel.audit (action, created_at) WHERE action IN ('access.failure', 'access.lockout');

-- panel.alerts: alertas que no son de una cuenta (fallos de acceso y bloqueos del panel).
-- Misma forma que ops.alerts.
CREATE TABLE panel.alerts (
    id             uuid PRIMARY KEY,
    type           text NOT NULL,
    detail         jsonb NOT NULL DEFAULT '{}',
    dedupe_key     text NOT NULL,
    occurrences    integer NOT NULL DEFAULT 1,
    first_seen_at  timestamptz NOT NULL,
    last_seen_at   timestamptz NOT NULL,
    attended_at    timestamptz,
    UNIQUE (dedupe_key)
);

CREATE INDEX alerts_open_idx ON panel.alerts (first_seen_at) WHERE attended_at IS NULL;

-- ---------------------------------------------------------------------------------------
-- Permisos del usuario de la aplicación. La API pública sigue usando solo lo de la 0001 más
-- core.find_branch_by_license y core.link_replacements; el resto es del panel (D-118).
-- ---------------------------------------------------------------------------------------
GRANT EXECUTE ON FUNCTION core.find_branch_by_license(uuid) TO {{app_role}};

GRANT EXECUTE ON FUNCTION core.find_branch(uuid) TO {{app_role}};

GRANT EXECUTE ON FUNCTION core.account_ids() TO {{app_role}};

GRANT EXECUTE ON FUNCTION ops.find_alert(uuid) TO {{app_role}};

GRANT EXECUTE ON FUNCTION core.rehome_license(uuid, uuid) TO {{app_role}};

GRANT INSERT, UPDATE ON core.accounts TO {{app_role}};

GRANT INSERT ON core.branches, core.link_codes TO {{app_role}};

GRANT SELECT, INSERT, UPDATE ON core.link_replacements TO {{app_role}};

GRANT USAGE ON SCHEMA panel TO {{app_role}};

GRANT SELECT, UPDATE ON panel.users TO {{app_role}};

GRANT SELECT, INSERT, UPDATE ON panel.backup_codes, panel.sessions, panel.devices, panel.alerts TO {{app_role}};

GRANT SELECT, INSERT ON panel.audit TO {{app_role}};
