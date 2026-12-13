#!/usr/bin/env bash
#
# Prueba de punta a punta de ADEL POS Cloud, en esta máquina.
#
# Levanta una nube local de verdad (el programa «adelcloud» contra el clúster local de
# PostgreSQL, con las llaves de prueba) y la usa con el simulador de punto de venta, igual
# que lo hará AD-EL POS:
#
#   1. crea una cuenta y una sucursal;
#   2. genera una clave de conexión;
#   3. vincula una instalación simulada, que antes comprueba el entorno de la nube;
#   4. sube la carga inicial, que termina con su corte de control, y opera un rato;
#   5. manda el corte de control diario, que debe cuadrar;
#   6. prueba la repetición de un lote, la copia del equipo, quedarse sin internet, la hora
#      mal puesta, una licencia nueva, la restauración de un respaldo (con registros
#      marcados), la desvinculación y la transferencia a otra computadora;
#   7. con otra instalación, sin operación propia: importa otra vez el historial del sistema
#      anterior (el lote nuevo reemplaza al anterior) y empieza una época nueva a propósito;
#   8. levanta también el panel de administración en su propio escucha: crea su usuario desde
#      la terminal, entra con el segundo factor, crea una cuenta y una sucursal desde la API
#      del panel, y una instalación simulada se conecta sola (conexión automática); después
#      otra computadora pide reemplazarla y el propietario lo aprueba en el panel;
#   9. imprime un resumen.
#
# Termina con código 0 solo si todo salió como debe. No necesita sudo ni internet.
#
# Qué usa y qué deja:
#   - La base «adelcloud_e2e» del clúster local, que borra y vuelve a crear en cada corrida.
#     No toca la base de desarrollo (adelcloud_dev) ni la de «go test» (adelcloud_test).
#   - La carpeta ./.local/e2e, que también se vacía en cada corrida: los programas
#     compilados, la configuración de la nube, su registro y las carpetas del simulador.
#   - La API escucha en 127.0.0.1:8719 solo mientras dura la prueba.
#
# Al terminar, la base y la carpeta se quedan para poder revisarlas:
#   scripts/dev-db.sh psql e2e
#   .local/e2e/bin/adelcloud --config .local/e2e/nube.env admin listar
#
# Uso:
#   scripts/e2e-local.sh
#
# Variables opcionales:
#   ADELCLOUD_E2E_PORT=8719            puerto de la API
#   ADELCLOUD_E2E_PANEL_PORT=8720      puerto del panel de administración
#   ADELCLOUD_E2E_CUENTAS=300          cuentas cerradas de la carga inicial
#   ADELCLOUD_E2E_LEGACY_VENTAS=1500   ventas del sistema anterior
#   ADELCLOUD_E2E_POR_LOTE=2000        registros por lote de la carga inicial

set -euo pipefail

# --- Dónde vive todo -----------------------------------------------------------------------

REPO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK_DIR="$REPO_DIR/.local/e2e"
BIN_DIR="$WORK_DIR/bin"
ADELCLOUD="$BIN_DIR/adelcloud"
SIMULATOR="$BIN_DIR/pos-simulator"
CONFIG_FILE="$WORK_DIR/nube.env"
KEYS_FILE="$WORK_DIR/llaves-dev.json"
API_LOG="$WORK_DIR/api.log"
PANEL_LOG="$WORK_DIR/panel.log"
PANEL_CLIENT="$BIN_DIR/panel-client"
PANEL_SESSION="$WORK_DIR/panel-sesion.json"
OUTPUT_FILE="$WORK_DIR/salida.txt"
SIM_A="$WORK_DIR/sim-a"
SIM_B="$WORK_DIR/sim-b"
SIM_C="$WORK_DIR/sim-c"
SIM_D="$WORK_DIR/sim-d"
SIM_E="$WORK_DIR/sim-e"

API_PORT="${ADELCLOUD_E2E_PORT:-8719}"
API_HOST="127.0.0.1:$API_PORT"
API_URL="http://$API_HOST"

PANEL_PORT="${ADELCLOUD_E2E_PANEL_PORT:-8720}"
PANEL_HOST="127.0.0.1:$PANEL_PORT"
PANEL_URL="http://$PANEL_HOST"
# El usuario del panel de la prueba. La contraseña solo sirve en esta nube local.
PANEL_EMAIL="admin@example.com"
PANEL_PASSWORD="contraseña de la prueba de punta a punta"

ACCOUNTS="${ADELCLOUD_E2E_CUENTAS:-300}"
LEGACY_SALES="${ADELCLOUD_E2E_LEGACY_VENTAS:-1500}"
BATCH_SIZE="${ADELCLOUD_E2E_POR_LOTE:-2000}"

# Lo que la prueba va llenando.
API_PID=""
PANEL_PID=""
STEP=0
LAST_OUTPUT=""
STARTED_AT="$(date +%s)"

# --- Funciones -----------------------------------------------------------------------------

# Escribe un mensaje, muestra el final del registro de la API (ahí suele estar la causa) y
# termina con error.
fail() {
    echo >&2
    echo "ERROR: $*" >&2
    if [[ -s "$API_LOG" ]]; then
        echo >&2
        echo "Últimos renglones del registro de la API ($API_LOG):" >&2
        tail -n 25 "$API_LOG" | sed 's/^/    /' >&2
    fi
    if [[ -s "$PANEL_LOG" ]]; then
        echo >&2
        echo "Últimos renglones del registro del panel ($PANEL_LOG):" >&2
        tail -n 10 "$PANEL_LOG" | sed 's/^/    /' >&2
    fi
    echo >&2
    echo "LA PRUEBA DE PUNTA A PUNTA FALLÓ en el paso $STEP." >&2
    exit 1
}

# Detiene la API y el panel al salir, termine la prueba bien o mal. Los dos terminan sus
# peticiones en curso y cierran solos al recibir la señal.
stop_api() {
    if [[ -n "$PANEL_PID" ]] && kill -0 "$PANEL_PID" 2>/dev/null; then
        kill "$PANEL_PID" 2>/dev/null || true
        wait "$PANEL_PID" 2>/dev/null || true
    fi
    PANEL_PID=""
    if [[ -n "$API_PID" ]] && kill -0 "$API_PID" 2>/dev/null; then
        kill "$API_PID" 2>/dev/null || true
        wait "$API_PID" 2>/dev/null || true
    fi
    API_PID=""
}

# Escribe el título de un paso.
step() {
    STEP=$((STEP + 1))
    echo
    echo "== Paso $STEP: $1"
}

# Escribe una nota dentro de un paso.
note() {
    echo "-- $1"
}

# Ejecuta un comando que debe terminar bien. Muestra su salida con sangría y la deja en
# LAST_OUTPUT para revisarla con «expect» o «field».
run() {
    local status=0
    "$@" >"$OUTPUT_FILE" 2>&1 || status=$?
    LAST_OUTPUT="$(cat "$OUTPUT_FILE")"
    sed 's/^/    /' "$OUTPUT_FILE"
    if [[ "$status" -ne 0 ]]; then
        fail "Terminó con código $status: $(basename "$1") ${*:2}"
    fi
}

# Ejecuta un comando que DEBE fallar (código distinto de cero). Si termina bien, la prueba
# falla. Su salida queda en LAST_OUTPUT, para comprobar que explica el motivo.
run_must_fail() {
    local status=0
    "$@" >"$OUTPUT_FILE" 2>&1 || status=$?
    LAST_OUTPUT="$(cat "$OUTPUT_FILE")"
    sed 's/^/    /' "$OUTPUT_FILE"
    if [[ "$status" -eq 0 ]]; then
        fail "Debía fallar y terminó bien: $(basename "$1") ${*:2}"
    fi
}

# Atajos para los dos programas.
cloud() {
    run "$ADELCLOUD" --config "$CONFIG_FILE" "$@"
}

# Corre un comando del simulador de punto de venta y guarda su salida.
sim() {
    run "$SIMULATOR" "$@"
}

# Llama a la API del panel con la sesión de la prueba (tools/panel-client).
panel() {
    run "$PANEL_CLIENT" llamar --sesion "$PANEL_SESSION" "$@"
}

# Escribe el código HTTP con que responde una dirección a un GET.
http_status() {
    curl --silent --output /dev/null --max-time 5 --write-out '%{http_code}' "$1" || true
}

# Comprueba que la salida del último comando contenga un texto.
expect() {
    if ! grep -qF -- "$1" <<<"$LAST_OUTPUT"; then
        fail "La salida del último comando debía decir «$1»."
    fi
}

# Comprueba que la salida del último comando NO contenga un texto.
expect_not() {
    if grep -qF -- "$1" <<<"$LAST_OUTPUT"; then
        fail "La salida del último comando no debía decir «$1»."
    fi
}

# Escribe el valor de un renglón «Etiqueta:  valor» de la salida del último comando.
field() {
    local label="$1" value
    value="$(sed -n "s/^ *$label: *//p" <<<"$LAST_OUTPUT" | head -n 1)"
    if [[ -z "$value" ]]; then
        echo "ERROR: la salida del último comando no trae «$label:»." >&2
        return 1
    fi
    printf '%s\n' "$value"
}

# Comprueba que el renglón «Etiqueta:  valor» de la salida del último comando empiece con
# cierto valor. No depende de cuántos espacios separan la etiqueta del valor.
expect_field() {
    local label="$1" wanted="$2" value
    value="$(field "$label")" || fail "La salida del último comando debía traer «$label:»."
    if [[ "$value" != "$wanted"* ]]; then
        fail "«${label}» debía ser «${wanted}» y es «${value}»."
    fi
}

# Lista las alertas de la nube (también las atendidas) y deja el listado en LAST_OUTPUT. No lo
# muestra: es largo, y al final va en el resumen.
load_alerts() {
    LAST_OUTPUT="$("$ADELCLOUD" --config "$CONFIG_FILE" admin alertas --todas --limite 1000 2>&1)" \
        || fail "No se pudieron consultar las alertas: $LAST_OUTPUT"
}

# Comprueba que la nube haya dejado una alerta de cierto tipo.
expect_alert() {
    load_alerts
    if ! grep -qF -- "] $1 —" <<<"$LAST_OUTPUT"; then
        fail "La nube debía dejar una alerta «$1» y no la hay."
    fi
    note "La nube dejó la alerta «$1»."
}

# Comprueba que la nube NO haya dejado ninguna alerta de cierto tipo.
expect_no_alert() {
    load_alerts
    if grep -qF -- "] $1 —" <<<"$LAST_OUTPUT"; then
        fail "La nube dejó una alerta «$1», y en esta prueba no debía haber ninguna."
    fi
}

# Consulta el estado de una instalación y escribe cuántos registros tiene la nube marcados
# como «ya no están en el punto de venta».
missing_records() {
    local folder="$1" output value
    output="$("$SIMULATOR" estado --carpeta "$folder" 2>&1)" || {
        echo "ERROR: no se pudo consultar el estado de $folder: $output" >&2
        return 1
    }
    value="$(sed -n 's/^ *Faltan al restaurar: *\([0-9][0-9]*\) registros.*/\1/p' <<<"$output" | head -n 1)"
    if [[ -z "$value" ]]; then
        echo "ERROR: el estado de $folder no dice cuántos registros faltan al restaurar." >&2
        return 1
    fi
    printf '%s\n' "$value"
}

# Dice si algo está escuchando en una dirección (la de la API si no se indica otra). curl
# termina con 7 cuando nadie acepta la conexión; cualquier otro resultado es que hay alguien.
port_in_use() {
    local status=0
    curl --silent --output /dev/null --max-time 2 "${1:-$API_URL}/" || status=$?
    [[ "$status" -ne 7 ]]
}

# Genera una clave de conexión para una sucursal y la deja en LINK_CODE.
new_link_code() {
    cloud admin clave-generar --sucursal "$1"
    LINK_CODE="$(field "Clave de conexión")" || fail "No se pudo leer la clave de conexión."
}

# --- Preparación ---------------------------------------------------------------------------

command -v go >/dev/null 2>&1 || { echo "ERROR: no se encontró «go» en el PATH." >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "ERROR: no se encontró «curl» en el PATH." >&2; exit 1; }

# La configuración de la nube sale solo del archivo que escribe este script. Se quitan las
# variables ADELCLOUD_… que traiga la terminal: tendrían preferencia sobre el archivo, y la
# prueba podría terminar usando otra base de datos.
for name in $(compgen -v ADELCLOUD_ || true); do
    case "$name" in
        ADELCLOUD_E2E_* | ADELCLOUD_PG_BIN) ;;
        *) unset "$name" ;;
    esac
done

# Pase lo que pase, la API no se queda corriendo: tampoco si se interrumpe con Control-C.
trap stop_api EXIT
trap 'exit 130' INT TERM

echo "Prueba de punta a punta de ADEL POS Cloud"
echo "  Carpeta de trabajo: $WORK_DIR"
echo "  Nube local:         $API_URL (base adelcloud_e2e)"
echo "  Panel local:        $PANEL_URL"

# La carpeta de trabajo empieza vacía. Solo se borra esa carpeta de este repositorio.
[[ "$WORK_DIR" == "$REPO_DIR/.local/e2e" ]] || { echo "ERROR: ruta inesperada: $WORK_DIR" >&2; exit 1; }
rm -rf "$WORK_DIR"
mkdir -p "$BIN_DIR"
chmod 700 "$REPO_DIR/.local" "$WORK_DIR"

step "compilar la nube y el simulador"
(cd "$REPO_DIR" && go build -o "$ADELCLOUD" ./cmd/adelcloud) || fail "No se pudo compilar «adelcloud»."
(cd "$REPO_DIR" && go build -o "$SIMULATOR" ./tools/pos-simulator) || fail "No se pudo compilar «pos-simulator»."
(cd "$REPO_DIR" && go build -o "$PANEL_CLIENT" ./tools/panel-client) || fail "No se pudo compilar «panel-client»."
run "$ADELCLOUD" version

step "preparar la base de datos local"
run "$REPO_DIR/scripts/dev-db.sh" start
run "$REPO_DIR/scripts/dev-db.sh" e2e-reset
APP_URL="$("$REPO_DIR/scripts/dev-db.sh" url e2e app)" || fail "No se pudo obtener la conexión del usuario de la aplicación."
OWNER_URL="$("$REPO_DIR/scripts/dev-db.sh" url e2e owner)" || fail "No se pudo obtener la conexión del usuario dueño."

# Las llaves de prueba y la configuración de la nube. El archivo de configuración trae las
# contraseñas de la base local: solo lo puede leer su dueño.
sim llaves-dev --salida "$KEYS_FILE"
(
    umask 077
    cat >"$CONFIG_FILE" <<EOF
# Generado por scripts/e2e-local.sh: la nube local de la prueba de punta a punta.
ADELCLOUD_ENVIRONMENT=test
ADELCLOUD_PUBLIC_HOST=$API_HOST
ADELCLOUD_LISTEN=$API_HOST
ADELCLOUD_PANEL_LISTEN=$PANEL_HOST
ADELCLOUD_DATABASE_URL=$APP_URL
ADELCLOUD_DATABASE_OWNER_URL=$OWNER_URL
ADELCLOUD_LICENSE_KEYS_FILE=$KEYS_FILE
ADELCLOUD_TRUSTED_PROXIES=127.0.0.1
EOF
)
cloud migrate
expect "Migraciones aplicadas"

step "levantar la API con las llaves de prueba"
if port_in_use; then
    fail "El puerto $API_PORT ya está en uso. Si quedó una nube de una corrida anterior, deténla; o elige otro con ADELCLOUD_E2E_PORT."
fi
"$ADELCLOUD" --config "$CONFIG_FILE" api >"$API_LOG" 2>&1 &
API_PID=$!
# Se espera a que responda, hasta 20 segundos. Si el programa se detiene antes, falló al
# arrancar y su registro dice por qué.
HEALTH=""
for _ in $(seq 1 100); do
    kill -0 "$API_PID" 2>/dev/null || fail "La API se detuvo al arrancar."
    HEALTH="$(curl --silent --max-time 2 "$API_URL/api/health" || true)"
    [[ -n "$HEALTH" ]] && break
    sleep 0.2
done
[[ "$HEALTH" == '{"status":"ok","environment":"test"}' ]] || fail "La API no respondió bien en /api/health: «${HEALTH}»"
note "La API responde: $HEALTH"

step "levantar el panel de administración, en su propio escucha"
if port_in_use "$PANEL_URL"; then
    fail "El puerto $PANEL_PORT ya está en uso. Si quedó un panel de una corrida anterior, deténlo; o elige otro con ADELCLOUD_E2E_PANEL_PORT."
fi
"$ADELCLOUD" --config "$CONFIG_FILE" panel >"$PANEL_LOG" 2>&1 &
PANEL_PID=$!
PANEL_HEALTH=""
for _ in $(seq 1 100); do
    kill -0 "$PANEL_PID" 2>/dev/null || fail "El panel se detuvo al arrancar."
    PANEL_HEALTH="$(curl --silent --max-time 2 "$PANEL_URL/api/health" || true)"
    [[ -n "$PANEL_HEALTH" ]] && break
    sleep 0.2
done
[[ "$PANEL_HEALTH" == '{"service":"panel","status":"ok"}' ]] || fail "El panel no respondió bien en /api/health: «${PANEL_HEALTH}»"
note "El panel responde: $PANEL_HEALTH"

# --- 1 a 3: cuenta, sucursal, clave y vinculación --------------------------------------------

step "crear la instalación simulada y su licencia de desarrollo"
sim identidad crear --carpeta "$SIM_A"
sim licencia-dev --carpeta "$SIM_A" --cloud-dias 30
LICENSE_ID="$(field "license_id")" || fail "No se pudo leer el license_id de la licencia."

step "crear una cuenta y una sucursal"
cloud admin cuenta-crear --nombre "Restaurante de punta a punta" --correo "dueno@example.com"
ACCOUNT_ID="$(field "Identificador")" || fail "No se pudo leer el identificador de la cuenta."
cloud admin sucursal-crear --cuenta "$ACCOUNT_ID" --nombre "Centro" --licencia "$LICENSE_ID"
BRANCH_ID="$(field "Identificador")" || fail "No se pudo leer el identificador de la sucursal."

step "generar una clave de conexión"
new_link_code "$BRANCH_ID"

step "vincular la instalación con la sucursal"
note "Antes de vincular, el punto de venta consulta el entorno de la nube. Si es otro, no presenta la clave."
run_must_fail "$SIMULATOR" vincular --carpeta "$SIM_A" --url "$API_URL" --clave "$LINK_CODE" --entorno production
expect "esta dirección es de otro entorno"

note "Con el entorno correcto, la misma clave sirve: no se gastó."
sim vincular --carpeta "$SIM_A" --url "$API_URL" --clave "$LINK_CODE"
expect "Instalación vinculada con la sucursal «Centro»"
expect_field "Función cloud" "activa"
expect_alert "link_created"

note "Una clave ya usada no sirve otra vez."
run_must_fail "$SIMULATOR" vincular --carpeta "$SIM_A" --url "$API_URL" --clave "$LINK_CODE"
expect "link_code_invalid"

# --- 4 y 5: carga inicial, operación y corte de control --------------------------------------

step "subir la carga inicial, que termina con su corte de control"
sim historial --carpeta "$SIM_A" --cuentas "$ACCOUNTS" --legacy-ventas "$LEGACY_SALES" --por-lote "$BATCH_SIZE"
expect "Carga inicial completa"
expect "El corte de control posterior a la carga inicial cuadra"

step "operar un rato"
sim operar --carpeta "$SIM_A" --cuentas 40 --gzip
expect "Operación simulada: 40 cuentas"
# El lote «live» número 1 fue el del corte de control posterior a la carga inicial.
expect "lote live #2"

step "mandar el corte de control diario, que debe cuadrar"
sim corte-control --carpeta "$SIM_A"
expect "El corte de control cuadra"
expect "AD-EL POS manda este corte una vez al día"

# --- 6: los casos difíciles ------------------------------------------------------------------

step "repetición: el mismo lote llega dos veces"
sim repetir --carpeta "$SIM_A"
expect "la nube lo reconoció como repetido"

step "copia del equipo: la misma secuencia con otro contenido"
sim copia --carpeta "$SIM_A"
expect "sequence_conflict"
expect_alert "sequence_conflict"

step "sin internet: los lotes se acumulan y después se envían en orden"
sim sin-internet --carpeta "$SIM_A" --lotes 5 --cuentas 2
expect "5 lotes armados y guardados, sin enviar"

step "la hora del punto de venta está mal"
sim reloj --carpeta "$SIM_A" --desfase 48h
expect "CON AVISO"
expect_alert "clock_skew"
sim reloj --carpeta "$SIM_A" --desfase 0
expect "sin aviso"

step "llega una revisión nueva de la licencia"
sim licencia-dev --carpeta "$SIM_A" --cloud-dias 60
expect_field "Revisión" "2"
sim licencia-entregar --carpeta "$SIM_A"
expect "revisión 2 (la nube la guardó)"
sim licencia-entregar --carpeta "$SIM_A"
expect "revisión 2 (la nube ya la tenía)"

step "cerrar los turnos y volver a cuadrar"
sim operar --carpeta "$SIM_A" --cuentas 10 --cerrar-turno
sim corte-control --carpeta "$SIM_A"
expect "El corte de control cuadra"

step "restauración de un respaldo: se pierden las últimas 5 cuentas"
MISSING_BEFORE="$(missing_records "$SIM_A")" || fail "No se pudo consultar el estado antes de restaurar."
[[ "$MISSING_BEFORE" == "0" ]] || fail "Antes de restaurar no debía faltar ningún registro, y faltan $MISSING_BEFORE."
sim restaurar --carpeta "$SIM_A" --perder 5 --por-lote "$BATCH_SIZE" --gzip
expect "Época nueva"
expect "Carga inicial completa"
expect "La nube ya tiene completo el historial del sistema anterior"
expect "El corte de control posterior a la carga inicial cuadra"
MISSING_RESTORED="$(missing_records "$SIM_A")" || fail "No se pudo consultar el estado después de restaurar."
[[ "$MISSING_RESTORED" -gt 0 ]] || fail "Después de restaurar debía haber registros marcados como perdidos, y no hay."
note "La nube conserva, marcados, $MISSING_RESTORED registros que ya no están en el punto de venta."
expect_alert "data_restored"
expect_alert "records_missing_after_restore"

note "La operación sigue después de restaurar, y el corte de control vuelve a cuadrar."
sim operar --carpeta "$SIM_A" --cuentas 8
sim corte-control --carpeta "$SIM_A"
expect "El corte de control cuadra"

step "desvinculación, y volver a vincular la misma instalación"
sim desvincular --carpeta "$SIM_A"
expect "Instalación desvinculada"
sim estado --carpeta "$SIM_A"
expect "installation_unlinked, motivo: by_installation"
note "Desvinculada, la operación sigue y los cambios se quedan en el punto de venta."
sim operar --carpeta "$SIM_A" --cuentas 3
expect "La instalación no está vinculada: los cambios quedan guardados aquí."
new_link_code "$BRANCH_ID"
sim vincular --carpeta "$SIM_A" --url "$API_URL" --clave "$LINK_CODE"
expect "Instalación vinculada con la sucursal «Centro»"
sim historial --carpeta "$SIM_A" --por-lote "$BATCH_SIZE"
expect "Carga inicial completa"
sim corte-control --carpeta "$SIM_A"
expect "El corte de control cuadra"
MISSING_RELINKED="$(missing_records "$SIM_A")" || fail "No se pudo consultar el estado después de volver a vincular."
[[ "$MISSING_RELINKED" == "$MISSING_RESTORED" ]] \
    || fail "Volver a vincular la misma base no debía marcar más registros: había $MISSING_RESTORED y hay $MISSING_RELINKED."

step "transferencia de la licencia a otra computadora"
note "La computadora nueva: otra identidad, la misma licencia en su revisión siguiente y el respaldo de la anterior."
sim identidad crear --carpeta "$SIM_B"
SERVER_B="$(field "server_id")" || fail "No se pudo leer el server_id de la computadora nueva."
sim licencia-dev --carpeta "$SIM_B" --licencia "$LICENSE_ID" --revision 3 --cloud-dias 60
expect_field "license_id" "$LICENSE_ID"
expect_field "Revisión" "3"
sim restaurar --carpeta "$SIM_B" --desde "$SIM_A"
expect "La instalación no está vinculada"
note "La computadora anterior sigue vendiendo después del respaldo: esas cuentas no llegan a la nueva."
sim operar --carpeta "$SIM_A" --cuentas 4
expect "lote live #"
new_link_code "$BRANCH_ID"
sim vincular --carpeta "$SIM_B" --url "$API_URL" --clave "$LINK_CODE"
expect "Instalación vinculada con la sucursal «Centro»"
expect "revisión 3"
sim historial --carpeta "$SIM_B" --por-lote "$BATCH_SIZE"
expect "Carga inicial completa"
expect "La nube ya tiene completo el historial del sistema anterior"
MISSING_TRANSFERRED="$(missing_records "$SIM_B")" || fail "No se pudo consultar el estado de la computadora nueva."
[[ "$MISSING_TRANSFERRED" -gt "$MISSING_RELINKED" ]] \
    || fail "Las cuentas que la computadora anterior vendió después del respaldo debían quedar marcadas: había $MISSING_RELINKED y hay $MISSING_TRANSFERRED."
note "Quedaron marcados $((MISSING_TRANSFERRED - MISSING_RELINKED)) registros más: lo que vendió la computadora anterior después del respaldo."
sim operar --carpeta "$SIM_B" --cuentas 6 --cerrar-turno
sim corte-control --carpeta "$SIM_B"
expect "El corte de control cuadra"

note "La computadora anterior quedó reemplazada: si intenta enviar, la nube la rechaza y deja una alerta."
run_must_fail "$SIMULATOR" operar --carpeta "$SIM_A" --cuentas 2
expect "installation_unlinked, motivo: replaced"
expect_alert "replaced_installation_active"
sim estado --carpeta "$SIM_A"
expect "installation_unlinked, motivo: replaced"

# --- 7: el historial importado otra vez y la época a propósito --------------------------------

step "otra sucursal: una instalación sin operación propia, con el historial del sistema anterior"
note "AD-EL POS solo deja importar el historial en una instalación limpia: por eso va en otra sucursal."
sim identidad crear --carpeta "$SIM_C"
sim licencia-dev --carpeta "$SIM_C" --cloud-dias 30
LICENSE_C="$(field "license_id")" || fail "No se pudo leer el license_id de la licencia de la segunda sucursal."
cloud admin sucursal-crear --cuenta "$ACCOUNT_ID" --nombre "Norte" --licencia "$LICENSE_C"
BRANCH_C="$(field "Identificador")" || fail "No se pudo leer el identificador de la segunda sucursal."
new_link_code "$BRANCH_C"
sim vincular --carpeta "$SIM_C" --url "$API_URL" --clave "$LINK_CODE"
expect "Instalación vinculada con la sucursal «Norte»"
sim historial --carpeta "$SIM_C" --cuentas 0 --legacy-ventas "$LEGACY_SALES" --por-lote "$BATCH_SIZE"
expect "Carga inicial completa"
expect "El corte de control posterior a la carga inicial cuadra"

step "historial reemplazado: el restaurante importa el historial otra vez"
sim legacy-importar --carpeta "$SIM_C" --legacy-ventas "$((LEGACY_SALES + 200))" --por-lote "$BATCH_SIZE" --gzip
expect "Reemplaza al lote"
expect "Época nueva a propósito"
expect "Carga inicial completa"
expect "El corte de control posterior a la carga inicial cuadra"
expect_alert "legacy_batch_replaced"
note "La nube conserva las filas del lote reemplazado, pero ya no cuentan."
cloud admin registros --sucursal "$BRANCH_C"
expect "Historial del sistema anterior: 2 lote(s)"
expect "REEMPLAZADO: lo indicó el punto de venta"
expect "vigente"
MISSING_IMPORTED="$(missing_records "$SIM_C")" || fail "No se pudo consultar el estado después de importar el historial."
[[ "$MISSING_IMPORTED" == "0" ]] || fail "Importar el historial otra vez no debía marcar registros como perdidos, y hay $MISSING_IMPORTED."

note "Empieza la operación. El corte diario cuenta todo el historial: las filas del lote reemplazado no deben contar."
sim operar --carpeta "$SIM_C" --cuentas 15
sim corte-control --carpeta "$SIM_C"
expect "El corte de control cuadra"

step "época nueva a propósito, con la misma base"
sim epoca-nueva --carpeta "$SIM_C" --por-lote "$BATCH_SIZE"
expect "Época nueva a propósito"
expect "La nube ya tiene completo el historial del sistema anterior"
expect "Carga inicial completa"
expect "El corte de control posterior a la carga inicial cuadra"
MISSING_PURPOSE="$(missing_records "$SIM_C")" || fail "No se pudo consultar el estado después de la época nueva."
[[ "$MISSING_PURPOSE" == "0" ]] || fail "Una época a propósito no pierde nada, y hay $MISSING_PURPOSE registros marcados."
note "La operación sigue en la época nueva, y el corte diario vuelve a cuadrar."
sim operar --carpeta "$SIM_C" --cuentas 6 --cerrar-turno
sim corte-control --carpeta "$SIM_C"
expect "El corte de control cuadra"

# --- 8: el panel de administración y la conexión automática ----------------------------------

step "cada escucha con sus rutas: la API no tiene las del panel, ni el panel las de la API"
for route in /api/admin/session /api/admin/overview /robots.txt /index.html; do
    [[ "$(http_status "$API_URL$route")" == "404" ]] || fail "La API pública responde $route, que es del panel."
done
for route in /api/v1/status /api/v1/links/auto/check; do
    [[ "$(http_status "$PANEL_URL$route")" == "404" ]] || fail "El panel responde $route, que es de la API pública."
done
[[ "$(http_status "$PANEL_URL/api/admin/overview")" == "401" ]] || fail "Sin sesión, el panel no debía responder datos."
curl --silent --max-time 5 "$PANEL_URL/robots.txt" | grep -qF "Disallow: /" || fail "El panel debía pedir a los buscadores que no indexen nada."
note "La API pública responde 404 a las rutas del panel; el panel, 404 a las de la API y 401 sin sesión."

step "panel: crear su usuario desde la terminal (la contraseña llega por la entrada)"
cloud admin panel-usuario-crear --correo "$PANEL_EMAIL" <<<"$PANEL_PASSWORD"
expect "Usuario del panel creado."
expect_not "$PANEL_PASSWORD"

step "panel: primera entrada, con la activación del segundo factor"
run "$PANEL_CLIENT" entrar --url "$PANEL_URL" --correo "$PANEL_EMAIL" --sesion "$PANEL_SESSION" <<<"$PANEL_PASSWORD"
expect "Segundo factor activado. Códigos de respaldo recibidos: 10"
expect "Adentro del panel"

step "panel: crear una cuenta y una sucursal desde la API del panel"
sim identidad crear --carpeta "$SIM_D"
SERVER_D="$(field "server_id")" || fail "No se pudo leer el server_id de la instalación de la sucursal Sur."
sim licencia-dev --carpeta "$SIM_D" --cloud-dias 30
LICENSE_D="$(field "license_id")" || fail "No se pudo leer el license_id de la sucursal Sur."
panel --campo id POST /api/admin/accounts '{"name": "Restaurante del panel", "email": "panel@example.com"}'
PANEL_ACCOUNT="$LAST_OUTPUT"
panel --campo id POST /api/admin/branches "{\"account_id\": \"$PANEL_ACCOUNT\", \"name\": \"Sur\", \"license_id\": \"$LICENSE_D\"}"
PANEL_BRANCH="$LAST_OUTPUT"
panel --campo status GET "/api/admin/branches/$PANEL_BRANCH"
expect "waiting"
panel --campo auto_link GET "/api/admin/branches/$PANEL_BRANCH"
expect "true"
note "La sucursal «Sur» está esperando conexión, con la conexión automática encendida."

step "conexión automática: la instalación se conecta sola, sin clave"
sim vincular-auto --carpeta "$SIM_D" --url "$API_URL" --solo-consultar
expect "La nube encontró la sucursal «Sur» de la cuenta «Restaurante del panel»"
expect "Identificador de la sucursal (branch_id): $PANEL_BRANCH."
expect "Solo se consultó"
note "La consulta trae el branch_id de «Sur»; el simulador lo manda como expected_branch_id al vincular (contrato 1.1.1)."
sim vincular-auto --carpeta "$SIM_D" --url "$API_URL"
expect "Instalación vinculada con la sucursal «Sur»"
sim historial --carpeta "$SIM_D" --cuentas 40 --por-lote "$BATCH_SIZE"
expect "Carga inicial completa"
sim operar --carpeta "$SIM_D" --cuentas 5
sim corte-control --carpeta "$SIM_D"
expect "El corte de control cuadra"
panel --campo link.server_id GET "/api/admin/branches/$PANEL_BRANCH"
expect "$SERVER_D"
panel --campo status GET "/api/admin/branches/$PANEL_BRANCH"
expect "up_to_date"
note "El panel muestra la sucursal «Sur» al día, con la instalación que se conectó sola."

step "reemplazo de computadora: otra pide conectarse y el propietario lo aprueba en el panel"
sim identidad crear --carpeta "$SIM_E"
SERVER_E="$(field "server_id")" || fail "No se pudo leer el server_id de la computadora nueva de Sur."
sim licencia-dev --carpeta "$SIM_E" --licencia "$LICENSE_D" --revision 2 --cloud-dias 30
note "La consulta ya trae el destino, para mostrarlo con el aviso antes de «Pedir el cambio» (contrato 1.1.0)."
run_must_fail "$SIMULATOR" vincular-auto --carpeta "$SIM_E" --url "$API_URL" --solo-consultar
expect "replacement_pending_approval"
expect "Destino: la sucursal «Sur» de la cuenta «Restaurante del panel»"
expect "no tiene una solicitud de reemplazo en curso"
run_must_fail "$SIMULATOR" vincular-auto --carpeta "$SIM_E" --url "$API_URL"
expect "replacement_pending_approval"
expect "La nube guardó la solicitud de reemplazo"
run_must_fail "$SIMULATOR" vincular-auto --carpeta "$SIM_E" --url "$API_URL" --solo-consultar
expect "Ya pediste conectar esta computadora en lugar de la otra"
expect "Ya pidió el cambio el"
panel --campo status GET "/api/admin/branches/$PANEL_BRANCH"
expect "trouble"
panel --campo replacements.0.id GET "/api/admin/branches/$PANEL_BRANCH"
REPLACEMENT_ID="$LAST_OUTPUT"
note "Aprobar es una acción peligrosa: sin el nombre exacto de la sucursal no se aprueba."
run_must_fail "$PANEL_CLIENT" llamar --sesion "$PANEL_SESSION" POST "/api/admin/branches/$PANEL_BRANCH/replacements/$REPLACEMENT_ID/approve" '{"confirm_name": "sur"}'
expect "confirm_mismatch"
panel --campo replacements.0.status POST "/api/admin/branches/$PANEL_BRANCH/replacements/$REPLACEMENT_ID/approve" '{"confirm_name": "Sur"}'
expect "approved"
sim vincular-auto --carpeta "$SIM_E" --url "$API_URL"
expect "reemplazará a la que está conectada ahora"
expect "Instalación vinculada con la sucursal «Sur»"
sim historial --carpeta "$SIM_E" --cuentas 10 --por-lote "$BATCH_SIZE"
expect "Carga inicial completa"
run_must_fail "$SIMULATOR" operar --carpeta "$SIM_D" --cuentas 1
expect "installation_unlinked, motivo: replaced"
panel --campo link.server_id GET "/api/admin/branches/$PANEL_BRANCH"
expect "$SERVER_E"
note "La computadora nueva quedó vinculada; la anterior, reemplazada."

step "panel: las alertas y la bitácora"
panel --campo alerts.0.type GET "/api/admin/alerts?all=1&type=link_replacement_requested"
expect "link_replacement_requested"
panel GET "/api/admin/audit?views=0&limit=500"
expect "link_replacement.approve"
expect "branch.create"
expect "account.create"
expect "2fa.enable"
run "$PANEL_CLIENT" salir --sesion "$PANEL_SESSION"
expect "Sesión cerrada."
[[ "$(http_status "$PANEL_URL/api/admin/overview")" == "401" ]] || fail "Después de salir, el panel no debía responder datos."

# --- 9: resumen ------------------------------------------------------------------------------

step "resumen"
cloud admin listar
expect "instalación $SERVER_B"
cloud admin registros --sucursal "$BRANCH_ID"
cloud admin cuarentena --sucursal "$BRANCH_ID"
expect "No hay registros en cuarentena sin resolver."

# Ningún corte dejó de cuadrar y ningún registro fue rechazado en toda la prueba. Tampoco
# llegó ninguna columna que el contrato excluye: el simulador, como AD-EL POS, arma cada
# registro solo con las columnas del contrato.
expect_no_alert "control_mismatch"
expect_no_alert "record_quarantined"
expect_no_alert "record_changed_same_version"
expect_no_alert "batch_id_conflict"
expect_no_alert "excluded_columns_dropped"

note "Alertas que dejó la prueba, por tipo:"
load_alerts
sed -n 's/^\[.*\] \([a-z_]*\) — .*$/\1/p' <<<"$LAST_OUTPUT" | sort | uniq -c | sed 's/^/    /'

stop_api
ELAPSED=$(($(date +%s) - STARTED_AT))
echo
echo "PRUEBA DE PUNTA A PUNTA: TODO BIEN ($STEP pasos, $ELAPSED segundos)."
echo "Para revisar lo que quedó:"
echo "  scripts/dev-db.sh psql e2e"
echo "  .local/e2e/bin/adelcloud --config .local/e2e/nube.env admin listar"
echo "  .local/e2e/bin/adelcloud --config .local/e2e/nube.env panel   (y abre $PANEL_URL)"
