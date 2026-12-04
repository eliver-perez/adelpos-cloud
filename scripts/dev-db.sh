#!/usr/bin/env bash
#
# Clúster local de PostgreSQL 18 para desarrollar y probar ADEL POS Cloud.
#
# Crea un clúster PROPIO en ./.local/pgdata, que escucha solo en 127.0.0.1, puerto 55710.
# No usa ni toca ningún otro clúster de la máquina (en particular, ninguno de AD-EL POS):
# todas las órdenes van contra la carpeta ./.local/pgdata de este repositorio.
#
# No necesita sudo. Usa el PostgreSQL 18 de Homebrew (postgresql@18).
#
# Uso:
#   scripts/dev-db.sh start      crea el clúster si no existe y lo arranca
#   scripts/dev-db.sh stop       lo detiene
#   scripts/dev-db.sh status     dice si está corriendo
#   scripts/dev-db.sh psql [dev|test|e2e]   abre psql como usuario dueño (por omisión, dev)
#   scripts/dev-db.sh url <dev|test|e2e> <app|owner>   escribe una cadena de conexión
#   scripts/dev-db.sh e2e-reset  borra y vuelve a crear, vacía, la base adelcloud_e2e
#   scripts/dev-db.sh destroy --yes     lo detiene y BORRA ./.local/pgdata
#
# Al crearlo deja en ./.local/dev-db.env las cadenas de conexión, con contraseñas al azar.
# Ese archivo no entra al repositorio (.local/ está en .gitignore).
#
# Las bases: adelcloud_dev (para probar a mano), adelcloud_test (la de «go test», que la
# vacía en cada corrida) y adelcloud_e2e (la de scripts/e2e-local.sh, que la vuelve a crear
# en cada corrida). Las tres usan los mismos dos usuarios.

set -euo pipefail

# --- Dónde vive todo -----------------------------------------------------------------------

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL_DIR="$REPO_DIR/.local"
PGDATA_DIR="$LOCAL_DIR/pgdata"
ENV_FILE="$LOCAL_DIR/dev-db.env"
LOG_FILE="$LOCAL_DIR/postgres.log"

PG_HOST="127.0.0.1"
PG_PORT="55710"
PG_SUPERUSER="postgres"
OWNER_ROLE="adelcloud_dev_owner"
APP_ROLE="adelcloud_dev_app"
DATABASES=("adelcloud_dev" "adelcloud_test")
# La base de la prueba de punta a punta. No se crea con el clúster: la crea «e2e-reset».
E2E_DATABASE="adelcloud_e2e"

# --- Funciones -----------------------------------------------------------------------------

# Escribe un mensaje y termina con error.
fail() {
    echo "ERROR: $*" >&2
    exit 1
}

# Busca la carpeta bin de PostgreSQL 18. Si no está instalado, intenta instalarlo con
# Homebrew. Deja el resultado en la variable PG_BIN.
find_postgres() {
    if [[ -n "${ADELCLOUD_PG_BIN:-}" ]]; then
        PG_BIN="$ADELCLOUD_PG_BIN"
    elif command -v brew >/dev/null 2>&1; then
        local prefix
        prefix="$(brew --prefix postgresql@18 2>/dev/null || true)"
        if [[ -z "$prefix" || ! -x "$prefix/bin/initdb" ]]; then
            echo "PostgreSQL 18 no está instalado. Se intenta: brew install postgresql@18"
            # La entrada se cierra a propósito: si Homebrew pidiera una contraseña de
            # administrador, la instalación falla en lugar de quedarse esperando.
            if ! brew install postgresql@18 </dev/null; then
                fail "No se pudo instalar postgresql@18 sin intervención. Si Homebrew pidió una contraseña de administrador, DETENTE y avisa al propietario."
            fi
            prefix="$(brew --prefix postgresql@18)"
        fi
        PG_BIN="$prefix/bin"
    elif command -v pg_config >/dev/null 2>&1; then
        PG_BIN="$(pg_config --bindir)"
    else
        fail "No se encontró PostgreSQL 18. Instálalo (brew install postgresql@18) o indica su carpeta bin en ADELCLOUD_PG_BIN."
    fi

    [[ -x "$PG_BIN/initdb" && -x "$PG_BIN/pg_ctl" && -x "$PG_BIN/psql" ]] \
        || fail "En $PG_BIN no están initdb, pg_ctl y psql."

    local version
    version="$("$PG_BIN/postgres" --version | sed -E 's/[^0-9]*([0-9]+).*/\1/')"
    [[ "$version" == "18" ]] || fail "Se necesita PostgreSQL 18 y en $PG_BIN hay la versión $version."
}

# Dice si el clúster de este repositorio está corriendo.
is_running() {
    [[ -f "$PGDATA_DIR/PG_VERSION" ]] && "$PG_BIN/pg_ctl" -D "$PGDATA_DIR" status >/dev/null 2>&1
}

# Genera una contraseña al azar, solo con letras y números (sirve dentro de una URL).
random_password() {
    openssl rand -hex 24
}

# Ejecuta SQL como superusuario del clúster local. La contraseña viaja por PGPASSWORD, que
# solo ve este proceso.
super_sql() {
    local database="$1"
    shift
    PGPASSWORD="$SUPER_PASSWORD" "$PG_BIN/psql" --no-psqlrc --quiet --set ON_ERROR_STOP=1 \
        --host "$PG_HOST" --port "$PG_PORT" --username "$PG_SUPERUSER" --dbname "$database" "$@"
}

# Crea el clúster: initdb, configuración, usuarios y bases. Solo corre la primera vez.
create_cluster() {
    echo "Creando el clúster local en $PGDATA_DIR ..."
    mkdir -p "$LOCAL_DIR"
    chmod 700 "$LOCAL_DIR"

    SUPER_PASSWORD="$(random_password)"
    local owner_password app_password password_file
    owner_password="$(random_password)"
    app_password="$(random_password)"

    # initdb lee la contraseña del superusuario de un archivo, que se borra enseguida.
    password_file="$(mktemp "$LOCAL_DIR/pw.XXXXXX")"
    chmod 600 "$password_file"
    printf '%s\n' "$SUPER_PASSWORD" >"$password_file"
    "$PG_BIN/initdb" --pgdata "$PGDATA_DIR" --username "$PG_SUPERUSER" --pwfile "$password_file" \
        --auth scram-sha-256 --encoding UTF8 --locale C >/dev/null
    rm -f "$password_file"

    # Solo escucha en la propia máquina, en su puerto, y sin sockets de Unix: toda conexión
    # entra por 127.0.0.1 con contraseña.
    cat >>"$PGDATA_DIR/postgresql.conf" <<EOF

# --- ADEL POS Cloud: clúster local de desarrollo (scripts/dev-db.sh) ---
listen_addresses = '$PG_HOST'
port = $PG_PORT
unix_socket_directories = ''
password_encryption = 'scram-sha-256'
shared_buffers = 256MB
max_wal_size = 2GB
timezone = 'UTC'
log_timezone = 'UTC'
EOF
    cat >"$PGDATA_DIR/pg_hba.conf" <<EOF
# ADEL POS Cloud: clúster local de desarrollo. Solo la propia máquina, con contraseña.
host    all    all    127.0.0.1/32    scram-sha-256
EOF

    "$PG_BIN/pg_ctl" -D "$PGDATA_DIR" -l "$LOG_FILE" -w start >/dev/null

    # Los dos usuarios: el dueño (migraciones y administración) y el de la aplicación, que no
    # es dueño de nada. El dueño puede crear bases, para las pruebas.
    super_sql postgres --set owner_password="$owner_password" --set app_password="$app_password" <<EOF
CREATE ROLE $OWNER_ROLE LOGIN CREATEDB PASSWORD :'owner_password';
CREATE ROLE $APP_ROLE LOGIN PASSWORD :'app_password';
EOF
    local database
    for database in "${DATABASES[@]}"; do
        super_sql postgres --command "CREATE DATABASE $database OWNER $OWNER_ROLE ENCODING 'UTF8' TEMPLATE template0"
        # Nadie más que el dueño crea objetos en el esquema public.
        super_sql "$database" --command "REVOKE CREATE ON SCHEMA public FROM PUBLIC"
    done

    # Las cadenas de conexión quedan en un archivo que solo lee el usuario.
    umask 077
    cat >"$ENV_FILE" <<EOF
# Generado por scripts/dev-db.sh. Contraseñas al azar de un clúster local de desarrollo.
# No entra al repositorio.
ADELCLOUD_LOCAL_SUPERUSER_PASSWORD=$SUPER_PASSWORD
ADELCLOUD_DEV_DATABASE_URL=postgres://$APP_ROLE:$app_password@$PG_HOST:$PG_PORT/adelcloud_dev
ADELCLOUD_DEV_DATABASE_OWNER_URL=postgres://$OWNER_ROLE:$owner_password@$PG_HOST:$PG_PORT/adelcloud_dev
ADELCLOUD_TEST_DATABASE_URL=postgres://$APP_ROLE:$app_password@$PG_HOST:$PG_PORT/adelcloud_test
ADELCLOUD_TEST_DATABASE_OWNER_URL=postgres://$OWNER_ROLE:$owner_password@$PG_HOST:$PG_PORT/adelcloud_test
EOF
    chmod 600 "$ENV_FILE"
    echo "Clúster creado. Cadenas de conexión en $ENV_FILE"
}

# Lee un valor del archivo de cadenas de conexión.
env_value() {
    local name="$1"
    [[ -f "$ENV_FILE" ]] || fail "No existe $ENV_FILE. Corre primero: scripts/dev-db.sh start"
    sed -n "s/^$name=//p" "$ENV_FILE" | head -n 1
}

# Escribe la cadena de conexión de una base (dev, test o e2e) para un usuario (app u owner).
# La de e2e sale de la de dev cambiando el nombre de la base: usa los mismos usuarios.
database_url() {
    local which="$1" user="$2" suffix url
    case "$user" in
        app) suffix="DATABASE_URL" ;;
        owner) suffix="DATABASE_OWNER_URL" ;;
        *) fail "Usuario desconocido: $user. Usa app u owner." ;;
    esac
    case "$which" in
        dev) url="$(env_value "ADELCLOUD_DEV_$suffix")" ;;
        test) url="$(env_value "ADELCLOUD_TEST_$suffix")" ;;
        e2e)
            url="$(env_value "ADELCLOUD_DEV_$suffix")"
            [[ "$url" == */adelcloud_dev ]] || fail "La cadena de conexión de desarrollo de $ENV_FILE no termina en /adelcloud_dev."
            url="${url%/adelcloud_dev}/$E2E_DATABASE"
            ;;
        *) fail "Base desconocida: $which. Usa dev, test o e2e." ;;
    esac
    [[ -n "$url" ]] || fail "En $ENV_FILE falta la cadena de conexión de la base $which."
    printf '%s\n' "$url"
}

# --- Órdenes -------------------------------------------------------------------------------

# start: arranca el clúster local. La primera vez lo crea, con sus usuarios y sus bases.
command_start() {
    find_postgres
    if [[ ! -f "$PGDATA_DIR/PG_VERSION" ]]; then
        create_cluster
    elif is_running; then
        echo "El clúster local ya está corriendo en $PG_HOST:$PG_PORT."
        return
    else
        "$PG_BIN/pg_ctl" -D "$PGDATA_DIR" -l "$LOG_FILE" -w start >/dev/null
    fi
    echo "Clúster local corriendo en $PG_HOST:$PG_PORT (datos en $PGDATA_DIR)."
}

# stop: detiene el clúster local. Los datos se conservan.
command_stop() {
    find_postgres
    if is_running; then
        "$PG_BIN/pg_ctl" -D "$PGDATA_DIR" -m fast -w stop >/dev/null
        echo "Clúster local detenido."
    else
        echo "El clúster local no está corriendo."
    fi
}

# status: dice si el clúster local está corriendo. Sale con 3 si no lo está.
command_status() {
    find_postgres
    if is_running; then
        echo "El clúster local está corriendo en $PG_HOST:$PG_PORT."
    else
        echo "El clúster local no está corriendo."
        exit 3
    fi
}

# psql: abre una consola de PostgreSQL en una base local (dev, test o e2e), con el usuario dueño.
command_psql() {
    find_postgres
    local url
    url="$(database_url "${1:-dev}" owner)"
    exec "$PG_BIN/psql" "$url"
}

# Escribe la cadena de conexión de una base. La usan otros scripts: trae una contraseña, así
# que no hay que dejarla en la pantalla ni en un registro.
command_url() {
    [[ $# -eq 2 ]] || fail "Uso: scripts/dev-db.sh url <dev|test|e2e> <app|owner>"
    database_url "$1" "$2"
}

# Borra y vuelve a crear la base de la prueba de punta a punta, para que cada corrida empiece
# vacía. Solo toca esa base: la de desarrollo y la de pruebas quedan como estaban.
command_e2e_reset() {
    find_postgres
    is_running || fail "El clúster local no está corriendo. Corre primero: scripts/dev-db.sh start"
    SUPER_PASSWORD="$(env_value ADELCLOUD_LOCAL_SUPERUSER_PASSWORD)"
    [[ -n "$SUPER_PASSWORD" ]] || fail "En $ENV_FILE falta ADELCLOUD_LOCAL_SUPERUSER_PASSWORD."
    # WITH (FORCE) cierra las conexiones que hayan quedado de una corrida interrumpida. El
    # primer comando calla el aviso de «la base no existe» de la primera vez.
    super_sql postgres \
        --command "SET client_min_messages = warning" \
        --command "DROP DATABASE IF EXISTS $E2E_DATABASE WITH (FORCE)"
    super_sql postgres --command "CREATE DATABASE $E2E_DATABASE OWNER $OWNER_ROLE ENCODING 'UTF8' TEMPLATE template0"
    # Igual que en las otras bases: nadie más que el dueño crea objetos en el esquema public.
    super_sql "$E2E_DATABASE" --command "REVOKE CREATE ON SCHEMA public FROM PUBLIC"
    echo "Base $E2E_DATABASE creada de nuevo, vacía."
}

# destroy: borra el clúster local completo. Pide confirmación con --yes.
command_destroy() {
    [[ "${1:-}" == "--yes" ]] || fail "Esto borra $PGDATA_DIR. Para confirmar: scripts/dev-db.sh destroy --yes"
    find_postgres
    if is_running; then
        "$PG_BIN/pg_ctl" -D "$PGDATA_DIR" -m fast -w stop >/dev/null
    fi
    # Solo se borra la carpeta del clúster de este repositorio, nunca otra.
    [[ "$PGDATA_DIR" == "$REPO_DIR/.local/pgdata" ]] || fail "Ruta inesperada: $PGDATA_DIR"
    rm -rf "$PGDATA_DIR" "$ENV_FILE" "$LOG_FILE"
    echo "Clúster local borrado."
}

case "${1:-}" in
    start) command_start ;;
    stop) command_stop ;;
    status) command_status ;;
    psql) command_psql "${2:-dev}" ;;
    url)
        shift
        command_url "$@"
        ;;
    e2e-reset) command_e2e_reset ;;
    destroy) command_destroy "${2:-}" ;;
    *)
        sed -n '2,26p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
        exit 2
        ;;
esac
