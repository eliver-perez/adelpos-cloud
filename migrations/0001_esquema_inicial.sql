-- Migración 0001: esquema inicial de ADEL POS Cloud.
--
-- La aplica «adelcloud migrate» con el usuario dueño de la base, dentro de una transacción.
-- El texto {{app_role}} se sustituye por el nombre del usuario de la aplicación (el de
-- ADELCLOUD_DATABASE_URL), que solo recibe los permisos que la API necesita.
--
-- Seguridad por renglón (RLS): toda tabla con account_id tiene ENABLE y FORCE ROW LEVEL
-- SECURITY y dos políticas:
--   - «tenant»: cualquier usuario ve y modifica solo los renglones de la cuenta que está en
--     app.account_id. La API la fija con SET LOCAL al abrir cada transacción.
--   - «owner_all»: el usuario dueño ve todo. Lo usan las migraciones, los comandos de
--     administración y las funciones SECURITY DEFINER de este archivo.

-- Esquema de cuentas, sucursales, vinculaciones, claves, desafíos y licencias.
CREATE SCHEMA core;

-- Esquema de lotes, épocas y secuencias.
CREATE SCHEMA ingest;

-- Esquema de registros, cuarentena y cortes de control.
CREATE SCHEMA facts;

-- Esquema de alertas y auditoría. Lo crea «adelcloud migrate» antes que esta migración,
-- porque ahí guarda la lista de migraciones aplicadas.
CREATE SCHEMA IF NOT EXISTS ops;

-- ---------------------------------------------------------------------------------------
-- core.accounts: una cuenta es un cliente (un dueño con una o varias sucursales).
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.accounts (
    id            uuid PRIMARY KEY,
    name          text NOT NULL,
    email         text NOT NULL DEFAULT '',
    -- «active» o «suspended». Con la cuenta suspendida la API rechaza a sus instalaciones.
    status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    suspended_at  timestamptz
);

-- ---------------------------------------------------------------------------------------
-- core.branches: una sucursal. Su license_id es el de la licencia de AD-EL POS que el
-- propietario registró para ella: solo se vincula una instalación con esa licencia.
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.branches (
    id                  uuid PRIMARY KEY,
    account_id          uuid NOT NULL REFERENCES core.accounts (id),
    name                text NOT NULL,
    license_id          uuid NOT NULL,
    status              text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    -- Lo último que informó el punto de venta. Es informativo.
    pos_schema_version  integer,
    app_version         text,
    -- Zona horaria del último registro «establishment» recibido. Con ella se muestran las horas.
    timezone            text,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

-- Una licencia pertenece a una sola sucursal, en toda la nube.
CREATE UNIQUE INDEX branches_license_id_key ON core.branches (license_id);

CREATE INDEX branches_account_idx ON core.branches (account_id);

-- ---------------------------------------------------------------------------------------
-- core.link_codes: claves de conexión. Solo se guarda su SHA-256; la clave se muestra una
-- sola vez al generarla.
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.link_codes (
    id            uuid PRIMARY KEY,
    account_id    uuid NOT NULL REFERENCES core.accounts (id),
    branch_id     uuid NOT NULL REFERENCES core.branches (id),
    code_sha256   text NOT NULL CHECK (code_sha256 ~ '^[0-9a-f]{64}$'),
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    -- Cuándo se usó para vincular. Una clave usada no sirve otra vez.
    used_at       timestamptz,
    -- Cuándo la cerró la tarea de mantenimiento por haber vencido sin usarse.
    closed_at     timestamptz
);

CREATE UNIQUE INDEX link_codes_sha256_key ON core.link_codes (code_sha256);

-- ---------------------------------------------------------------------------------------
-- core.challenges: desafíos de un solo uso. No llevan account_id: se piden antes de saber
-- a qué cuenta pertenece la instalación.
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.challenges (
    id                       uuid PRIMARY KEY,
    -- «link» para vincular, «request» para una petición firmada.
    purpose                  text NOT NULL CHECK (purpose IN ('link', 'request')),
    server_id                uuid NOT NULL,
    installation_public_key  text NOT NULL,
    nonce                    text NOT NULL,
    created_at               timestamptz NOT NULL,
    expires_at               timestamptz NOT NULL,
    -- Se llena en el primer intento de uso, salga bien o mal la verificación.
    used_at                  timestamptz
);

CREATE INDEX challenges_expires_idx ON core.challenges (expires_at);

-- ---------------------------------------------------------------------------------------
-- core.links: vinculaciones entre una instalación (su par server_id + llave pública) y una
-- sucursal. Una vinculación cerrada se conserva, con su motivo.
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.links (
    id                       uuid PRIMARY KEY,
    account_id               uuid NOT NULL REFERENCES core.accounts (id),
    branch_id                uuid NOT NULL REFERENCES core.branches (id),
    server_id                uuid NOT NULL,
    installation_public_key  text NOT NULL,
    linked_at                timestamptz NOT NULL,
    unlinked_at              timestamptz,
    -- «by_owner», «by_admin», «by_installation» o «replaced».
    unlink_reason            text CHECK (unlink_reason IN ('by_owner', 'by_admin', 'by_installation', 'replaced')),
    app_version              text,
    pos_schema_version       integer,
    -- Última petición firmada válida, la hora del punto de venta que traía y la diferencia.
    last_contact_at          timestamptz,
    last_pos_time            timestamptz,
    last_skew_seconds        bigint,
    -- La época vigente (ingest.epochs). Nula hasta el primer lote.
    current_epoch_id         uuid,
    CHECK ((unlinked_at IS NULL) = (unlink_reason IS NULL))
);

-- Una instalación vinculada por sucursal...
CREATE UNIQUE INDEX links_active_branch_key ON core.links (branch_id) WHERE unlinked_at IS NULL;

-- ...y una sucursal por instalación.
CREATE UNIQUE INDEX links_active_pair_key ON core.links (server_id, installation_public_key) WHERE unlinked_at IS NULL;

CREATE INDEX links_pair_idx ON core.links (server_id, installation_public_key);

-- ---------------------------------------------------------------------------------------
-- core.licenses: por license_id, la licencia firmada con la revisión más alta que entregó
-- el punto de venta. Con ella, y con la hora de la nube, se decide si «cloud» está activa.
-- ---------------------------------------------------------------------------------------
CREATE TABLE core.licenses (
    license_id               uuid PRIMARY KEY,
    account_id               uuid NOT NULL REFERENCES core.accounts (id),
    branch_id                uuid NOT NULL REFERENCES core.branches (id),
    -- El JWS original, tal como lo entregó la instalación.
    jws                      text NOT NULL,
    revision                 integer NOT NULL,
    sha256                   text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    -- El par para el que se emitió esta revisión.
    server_id                uuid NOT NULL,
    installation_public_key  text NOT NULL,
    -- El estado de «cloud» la última vez que se evaluó. Es informativo: la decisión se
    -- vuelve a tomar en cada petición con la hora de la nube.
    cloud_active             boolean NOT NULL,
    cloud_reason             text NOT NULL,
    cloud_until              timestamptz,
    cloud_grace_ends_at      timestamptz,
    evaluated_at             timestamptz NOT NULL,
    accepted_at              timestamptz NOT NULL
);

-- ---------------------------------------------------------------------------------------
-- ingest.epochs: épocas de datos por vinculación. Una época nueva aparece cuando se
-- restaura la base del punto de venta.
-- ---------------------------------------------------------------------------------------
CREATE TABLE ingest.epochs (
    id                     uuid PRIMARY KEY,
    account_id             uuid NOT NULL REFERENCES core.accounts (id),
    branch_id              uuid NOT NULL REFERENCES core.branches (id),
    link_id                uuid NOT NULL REFERENCES core.links (id),
    data_epoch             text NOT NULL,
    -- 1 para la primera época de la vinculación, 2 para la siguiente…
    ordinal                integer NOT NULL,
    first_seen_at          timestamptz NOT NULL,
    -- El avance de la carga inicial (flujo «history») de esta época.
    history_complete       boolean NOT NULL DEFAULT false,
    history_completed_at   timestamptz,
    history_total_records  bigint NOT NULL DEFAULT 0,
    history_sent_records   bigint NOT NULL DEFAULT 0,
    UNIQUE (link_id, data_epoch)
);

CREATE INDEX epochs_branch_idx ON ingest.epochs (branch_id);

-- ---------------------------------------------------------------------------------------
-- ingest.streams: la última secuencia aceptada de cada flujo («live», «history») en cada
-- época.
-- ---------------------------------------------------------------------------------------
CREATE TABLE ingest.streams (
    epoch_id       uuid NOT NULL REFERENCES ingest.epochs (id),
    stream         text NOT NULL CHECK (stream IN ('live', 'history')),
    account_id     uuid NOT NULL REFERENCES core.accounts (id),
    last_sequence  bigint NOT NULL,
    last_batch_at  timestamptz NOT NULL,
    PRIMARY KEY (epoch_id, stream)
);

-- ---------------------------------------------------------------------------------------
-- ingest.batches: cada lote aceptado. El renglón se conserva siempre (las reglas de
-- repetición necesitan su hash); el cuerpo original (raw) lo borra el mantenimiento.
-- ---------------------------------------------------------------------------------------
CREATE TABLE ingest.batches (
    id                   uuid PRIMARY KEY,
    account_id           uuid NOT NULL REFERENCES core.accounts (id),
    branch_id            uuid NOT NULL REFERENCES core.branches (id),
    link_id              uuid NOT NULL REFERENCES core.links (id),
    epoch_id             uuid NOT NULL REFERENCES ingest.epochs (id),
    stream               text NOT NULL CHECK (stream IN ('live', 'history')),
    sequence             bigint NOT NULL,
    -- El batch_id que generó el punto de venta.
    batch_id             uuid NOT NULL,
    -- SHA-256 del cuerpo ya descomprimido: el «contenido» del lote.
    content_sha256       text NOT NULL CHECK (content_sha256 ~ '^[0-9a-f]{64}$'),
    created_at_pos       timestamptz NOT NULL,
    received_at          timestamptz NOT NULL,
    app_version          text NOT NULL,
    pos_schema_version   integer NOT NULL,
    records_total        integer NOT NULL,
    records_applied      integer NOT NULL,
    records_unchanged    integer NOT NULL,
    records_quarantined  integer NOT NULL,
    -- Resultados de los cortes de control del lote: [{"id": …, "result": …}].
    checkpoints          jsonb NOT NULL DEFAULT '[]',
    -- El cuerpo original, comprimido con gzip. Nulo después de la depuración.
    raw                  bytea,
    raw_purged_at        timestamptz,
    UNIQUE (epoch_id, stream, sequence),
    UNIQUE (epoch_id, batch_id)
);

CREATE INDEX batches_received_idx ON ingest.batches (received_at) WHERE raw IS NOT NULL;

-- ---------------------------------------------------------------------------------------
-- ingest.legacy_batches: lotes del historial del sistema anterior (legacy_import_batches)
-- que la nube ya tiene completos. El punto de venta no tiene que reenviar sus filas.
-- ---------------------------------------------------------------------------------------
CREATE TABLE ingest.legacy_batches (
    branch_id        uuid NOT NULL REFERENCES core.branches (id),
    legacy_batch_id  uuid NOT NULL,
    account_id       uuid NOT NULL REFERENCES core.accounts (id),
    epoch_id         uuid NOT NULL REFERENCES ingest.epochs (id),
    completed_at     timestamptz NOT NULL,
    PRIMARY KEY (branch_id, legacy_batch_id)
);

-- ---------------------------------------------------------------------------------------
-- facts.records: los registros de cada sucursal, uno por tipo e identificador, con su
-- última versión. En esta etapa se guardan como jsonb ya validado contra su esquema; las
-- tablas con columnas propias se crean en la etapa de reportes a partir de esta.
-- ---------------------------------------------------------------------------------------
CREATE TABLE facts.records (
    account_id      uuid NOT NULL REFERENCES core.accounts (id),
    branch_id       uuid NOT NULL REFERENCES core.branches (id),
    type            text NOT NULL,
    record_id       text NOT NULL,
    version         bigint NOT NULL,
    deleted         boolean NOT NULL DEFAULT false,
    -- El contenido en su forma canónica. Un registro borrado conserva el último contenido.
    data            jsonb NOT NULL,
    content_sha256  text NOT NULL,
    -- Falso si el tipo no está en el contrato: se guardó sin validar.
    known_type      boolean NOT NULL,
    -- La primera y la última época que enviaron el registro.
    first_epoch_id  uuid NOT NULL REFERENCES ingest.epochs (id),
    last_epoch_id   uuid NOT NULL REFERENCES ingest.epochs (id),
    -- «Ya no está en el punto de venta»: la nube lo tiene, pero no llegó en la carga inicial
    -- de la época vigente. Se conserva siempre.
    missing_in_pos  boolean NOT NULL DEFAULT false,
    missing_since   timestamptz,
    -- El batch_id del lote que lo dejó así.
    batch_id        uuid NOT NULL,
    first_seen_at   timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    PRIMARY KEY (branch_id, type, record_id)
);

CREATE INDEX records_missing_idx ON facts.records (branch_id) WHERE missing_in_pos;

-- ---------------------------------------------------------------------------------------
-- facts.quarantine: registros que no cumplieron su esquema. No detienen el lote. El
-- contenido de un registro con una columna prohibida no se guarda (raw nulo).
-- ---------------------------------------------------------------------------------------
CREATE TABLE facts.quarantine (
    id           uuid PRIMARY KEY,
    account_id   uuid NOT NULL REFERENCES core.accounts (id),
    branch_id    uuid NOT NULL REFERENCES core.branches (id),
    link_id      uuid NOT NULL REFERENCES core.links (id),
    epoch_id     uuid NOT NULL REFERENCES ingest.epochs (id),
    batch_id     uuid NOT NULL,
    type         text NOT NULL,
    record_id    text NOT NULL,
    version      bigint NOT NULL,
    problem      text NOT NULL,
    column_name  text,
    message      text NOT NULL,
    raw          text,
    received_at  timestamptz NOT NULL,
    -- Se llena cuando llega después una versión válida del mismo registro.
    resolved_at  timestamptz,
    resolution   text
);

CREATE INDEX quarantine_open_idx ON facts.quarantine (branch_id, type, record_id) WHERE resolved_at IS NULL;

-- ---------------------------------------------------------------------------------------
-- facts.checkpoints: el resultado de comparar cada corte de control con lo que la nube tiene.
-- ---------------------------------------------------------------------------------------
CREATE TABLE facts.checkpoints (
    id             uuid PRIMARY KEY,
    account_id     uuid NOT NULL REFERENCES core.accounts (id),
    branch_id      uuid NOT NULL REFERENCES core.branches (id),
    link_id        uuid NOT NULL REFERENCES core.links (id),
    epoch_id       uuid NOT NULL REFERENCES ingest.epochs (id),
    -- El id del registro ledger_checkpoint.
    checkpoint_id  text NOT NULL,
    batch_id       uuid NOT NULL,
    taken_at       timestamptz NOT NULL,
    -- «match», «mismatch» o «not_compared».
    result         text NOT NULL CHECK (result IN ('match', 'mismatch', 'not_compared')),
    -- Por tabla: lo que dijo el punto de venta y lo que tiene la nube.
    detail         jsonb NOT NULL,
    compared_at    timestamptz NOT NULL,
    UNIQUE (epoch_id, checkpoint_id)
);

-- ---------------------------------------------------------------------------------------
-- ops.alerts: avisos para el personal de AD-EL POS (y, después, para el dueño). Los avisos
-- repetidos se agrupan con dedupe_key: sube occurrences en lugar de crear otro renglón.
-- ---------------------------------------------------------------------------------------
CREATE TABLE ops.alerts (
    id             uuid PRIMARY KEY,
    account_id     uuid NOT NULL REFERENCES core.accounts (id),
    branch_id      uuid REFERENCES core.branches (id),
    link_id        uuid REFERENCES core.links (id),
    type           text NOT NULL,
    detail         jsonb NOT NULL DEFAULT '{}',
    dedupe_key     text NOT NULL,
    occurrences    integer NOT NULL DEFAULT 1,
    first_seen_at  timestamptz NOT NULL,
    last_seen_at   timestamptz NOT NULL,
    -- Cuándo la marcó como atendida un administrador.
    attended_at    timestamptz,
    UNIQUE (account_id, dedupe_key)
);

CREATE INDEX alerts_open_idx ON ops.alerts (first_seen_at) WHERE attended_at IS NULL;

-- ---------------------------------------------------------------------------------------
-- ops.audit: toda acción de administración y los cambios de vinculación.
-- ---------------------------------------------------------------------------------------
CREATE TABLE ops.audit (
    id          uuid PRIMARY KEY,
    -- Nulo en las acciones que no son de una cuenta (por ejemplo, listar).
    account_id  uuid REFERENCES core.accounts (id),
    branch_id   uuid REFERENCES core.branches (id),
    -- Quién: «admin:<usuario del sistema>», «installation:<server_id>» o «system».
    actor       text NOT NULL,
    action      text NOT NULL,
    detail      jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL
);

CREATE INDEX audit_created_idx ON ops.audit (created_at);

-- ---------------------------------------------------------------------------------------
-- Seguridad por renglón. Un bloque DO aplica lo mismo a cada tabla con account_id, para no
-- repetir cuatro sentencias por tabla ni olvidar alguna.
-- ---------------------------------------------------------------------------------------
DO $$
DECLARE
    target record;
    account_column text;
BEGIN
    FOR target IN
        SELECT c.table_schema, c.table_name
        FROM information_schema.columns c
        WHERE c.table_schema IN ('core', 'ingest', 'facts', 'ops')
          AND (c.column_name = 'account_id' OR (c.table_schema = 'core' AND c.table_name = 'accounts' AND c.column_name = 'id'))
        GROUP BY c.table_schema, c.table_name
    LOOP
        -- En core.accounts la cuenta es la columna id; en las demás, account_id.
        account_column := CASE WHEN target.table_schema = 'core' AND target.table_name = 'accounts'
                               THEN 'id' ELSE 'account_id' END;

        EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY', target.table_schema, target.table_name);

        EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY', target.table_schema, target.table_name);

        EXECUTE format(
            'CREATE POLICY tenant ON %I.%I
                 USING (%I = nullif(current_setting(''app.account_id'', true), '''')::uuid)
                 WITH CHECK (%I = nullif(current_setting(''app.account_id'', true), '''')::uuid)',
            target.table_schema, target.table_name, account_column, account_column);

        EXECUTE format(
            'CREATE POLICY owner_all ON %I.%I TO CURRENT_USER USING (true) WITH CHECK (true)',
            target.table_schema, target.table_name);
    END LOOP;
END
$$;

-- ---------------------------------------------------------------------------------------
-- Funciones SECURITY DEFINER: lo único que la API puede averiguar antes de conocer la
-- cuenta. Se ejecutan como el usuario dueño y devuelven solo identificadores.
-- ---------------------------------------------------------------------------------------

-- core.find_link: la vinculación de un par. Devuelve la activa; si no hay, la última cerrada
-- (para poder responder «installation_unlinked» con su motivo).
CREATE FUNCTION core.find_link(p_server_id uuid, p_public_key text)
RETURNS TABLE (link_id uuid, account_id uuid, branch_id uuid, unlinked_at timestamptz, unlink_reason text)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT l.id, l.account_id, l.branch_id, l.unlinked_at, l.unlink_reason
    FROM core.links l
    WHERE l.server_id = p_server_id
      AND l.installation_public_key = p_public_key
    ORDER BY (l.unlinked_at IS NULL) DESC, l.unlinked_at DESC
    LIMIT 1
$$;

-- core.find_link_code: a qué cuenta y sucursal pertenece una clave de conexión, por su
-- SHA-256. No dice si la clave sigue vigente: eso lo comprueba la API ya dentro de la cuenta.
CREATE FUNCTION core.find_link_code(p_code_sha256 text)
RETURNS TABLE (code_id uuid, account_id uuid, branch_id uuid)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
    SELECT c.id, c.account_id, c.branch_id
    FROM core.link_codes c
    WHERE c.code_sha256 = p_code_sha256
$$;

REVOKE ALL ON FUNCTION core.find_link(uuid, text) FROM PUBLIC;

REVOKE ALL ON FUNCTION core.find_link_code(text) FROM PUBLIC;

-- ---------------------------------------------------------------------------------------
-- Permisos del usuario de la aplicación: solo lo que la API necesita. No es dueño de nada
-- y no puede borrar renglones.
-- ---------------------------------------------------------------------------------------
GRANT USAGE ON SCHEMA core, ingest, facts, ops TO {{app_role}};

GRANT EXECUTE ON FUNCTION core.find_link(uuid, text) TO {{app_role}};

GRANT EXECUTE ON FUNCTION core.find_link_code(text) TO {{app_role}};

GRANT SELECT ON core.accounts TO {{app_role}};

GRANT SELECT, UPDATE ON core.branches, core.link_codes TO {{app_role}};

GRANT SELECT, INSERT, UPDATE ON core.challenges, core.links, core.licenses TO {{app_role}};

GRANT SELECT, INSERT, UPDATE ON ingest.epochs, ingest.streams TO {{app_role}};

GRANT SELECT, INSERT ON ingest.batches, ingest.legacy_batches TO {{app_role}};

GRANT SELECT, INSERT, UPDATE ON facts.records, facts.quarantine TO {{app_role}};

GRANT SELECT, INSERT ON facts.checkpoints TO {{app_role}};

GRANT SELECT, INSERT, UPDATE ON ops.alerts TO {{app_role}};

GRANT INSERT ON ops.audit TO {{app_role}};
