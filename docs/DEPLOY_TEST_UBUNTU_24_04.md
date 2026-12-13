# Instalar ADEL POS Cloud, entorno `test`, en Ubuntu 24.04

Esta guía deja funcionando `https://cloud.sicrat.com`, el entorno de **pruebas** de ADEL POS Cloud, y su panel de
administración, `https://cloud-admin.sicrat.com`, en el VPS que ya tiene AIDEX, MySQL y el servidor de licencias
(`licensing.sicrat.com`).

**La ejecuta el propietario.** Nadie más toca el VPS.

## Cómo leer esta guía

- Cada paso trae sus comandos completos, para copiar y pegar, y después un **«Debes ver»** con lo que debe
  aparecer. **Si no ves eso, detente ahí**: no sigas con el paso siguiente. El anexo B tiene los problemas más
  comunes.
- Antes de cada bloque dice dónde se corre: **En la Mac** o **En el VPS**.
- Donde dice `USUARIO@IP_DEL_VPS`, pon el usuario y la dirección con los que entras al VPS por SSH.
- Los comandos con `sudo` piden tu contraseña del VPS.
- Ningún comando de esta guía toca AIDEX, MySQL ni el servidor de licencias. El paso 6 solo **lee** las llaves
  públicas del servidor de licencias.

**Aviso.** Esta guía y los archivos de `deploy/` se escribieron sin acceso al VPS. Se probó en una Mac todo lo
que se podía probar fuera de Linux (`deploy/README.md` dice qué y cómo); las unidades de systemd no se pudieron
ejecutar. Por eso importa respetar cada «Debes ver».

**Si el VPS ya tiene instalada la `1.0.0-rc.1`**, no repitas la guía: ve directo al
[paso 14](#14-actualizar-de-100-rc1-a-100-rc2), que corrige el respaldo y actualiza el programa. **Si ya tiene la
`1.0.0-rc.2`**, ve al [paso 15](#15-actualizar-de-100-rc2-a-100), que solo cambia el programa. **Si ya tiene la
`1.0.0`**, ve al [paso 16](#16-actualizar-de-100-a-110-rc1-y-poner-el-panel), que actualiza el programa y pone el
panel de administración; hazlo con el programa `1.1.1`, y en 16.3 verás `adelcloud 1.1.1` y dos migraciones
aplicadas, la `0003` y la `0004`. **Si ya tiene la `1.1.0-rc.1` o la `1.1.0-rc.2`**, ve al
[paso 17](#17-actualizar-de-110-rc2-a-110), que actualiza el programa y aplica una migración corta; hazlo con el
programa `1.1.1`, y donde dice `1.1.0` verás `1.1.1`. **Si ya tiene la `1.1.0`**, ve al
[paso 18](#18-actualizar-de-110-a-111), que solo cambia el programa.

**En una instalación nueva**, sigue los pasos 0 a 12 y después el 16, desde 16.1 (sin 16.3: el programa que
instalaste en el paso 5 ya es la versión nueva y el paso 7 ya aplicó todas las migraciones).

## Qué queda instalado

| Qué | Dónde |
| --- | --- |
| El programa | `/srv/adelpos-cloud/test/bin/adelcloud` |
| La configuración (con contraseñas; solo root) | `/srv/adelpos-cloud/test/shared/config.env` y `owner.env` |
| Las llaves públicas del servidor de licencias | `/srv/adelpos-cloud/test/shared/license-keys-test.json` |
| La página de inicio | `/srv/adelpos-cloud/test/www/index.html` |
| Los respaldos (solo el usuario `postgres`) | `/srv/adelpos-cloud/test/backup/` |
| El comando para administrar | `/usr/local/bin/adelcloud-test` (se usa con `sudo`) |
| La base de datos | PostgreSQL 18, base `adelcloud_test`, usuarios `adelcloud_test_owner` y `adelcloud_test_app` |
| Los servicios | `adelcloud-test-api.service` (la API), `adelcloud-test-panel.service` (el panel de administración), y los temporizadores `adelcloud-test-maintenance.timer` y `adelcloud-test-backup.timer` |
| Los sitios web | Nginx, sitios `cloud.sicrat.com` (la API) y `cloud-admin.sicrat.com` (el panel), cada uno con su certificado de Let's Encrypt |
| El usuario del panel | Uno solo, en la base (esquema `panel`), con contraseña y segundo factor. Se crea y se administra con `sudo adelcloud-test admin panel-…` |

La API escucha solo dentro del VPS (`127.0.0.1:8710`), y el panel también (`127.0.0.1:8711`). Lo único que se ve
desde internet es Nginx, por HTTPS: cada sitio manda solo a su dirección, así que el panel no existe en
`cloud.sicrat.com` y la API no existe en `cloud-admin.sicrat.com`.

---

## 0. Antes de empezar

Necesitas:

- entrar al VPS por SSH con un usuario que pueda usar `sudo`;
- este repositorio en la Mac;
- poder crear un registro DNS de `sicrat.com`;
- poder entrar al panel del servidor de licencias de pruebas (`licensing.sicrat.com`), para aprobar una licencia
  de prueba en el paso 12.

Copia al VPS la carpeta `deploy/`.

**En la Mac**, desde la raíz del repositorio:

```bash
rsync -a --delete deploy/ USUARIO@IP_DEL_VPS:adelcloud-deploy/
ssh USUARIO@IP_DEL_VPS 'ls adelcloud-deploy'
```

**Debes ver:**

```
README.md
config
nginx
postgresql
scripts
systemd
```

De aquí en adelante, entra al VPS (`ssh USUARIO@IP_DEL_VPS`) y deja esa terminal abierta.

---

## 1. Comprobaciones previas

**En el VPS:**

### 1.1 El procesador

```bash
uname -m
```

**Debes ver** `x86_64` o `aarch64`. Apúntalo, porque decide cómo se compila el programa en el paso 5:

| `uname -m` | Se compila para |
| --- | --- |
| `x86_64` | `amd64` |
| `aarch64` | `arm64` |

### 1.2 El sistema

```bash
lsb_release -ds
```

**Debes ver** `Ubuntu 24.04` y algo más (por ejemplo, `Ubuntu 24.04.3 LTS`). Si es otra versión, esta guía no
aplica tal cual.

### 1.3 La memoria y el disco

```bash
free -h
df -h /
```

**Debes ver:**

- en el renglón `Mem:`, columna `available`: **1.5 GB o más**. PostgreSQL aparta 512 MB al arrancar y la API
  tiene un tope de 1 GB (normalmente usa menos de 100 MB);
- en la columna `Avail` del disco: **20 GB o más** para empezar. Cada millón de registros ocupa alrededor de
  1.2 GB en la base, y además se guardan 14 respaldos.

Si falta memoria o disco, detente y decide antes de seguir.

### 1.4 La hora

La nube decide con **su propia hora** si una licencia está vigente. Tiene que estar sincronizada.

```bash
timedatectl
```

**Debes ver**, entre otros renglones:

```
System clock synchronized: yes
              NTP service: active
```

Si dice `no` o `inactive`:

```bash
sudo timedatectl set-ntp true
```

Espera un minuto y vuelve a correr `timedatectl`.

### 1.5 Los puertos

PostgreSQL usa el puerto 5432 y la API el 8710. Los dos deben estar libres.

```bash
sudo ss -ltnp | grep -E ':(5432|8710)\b' || echo "Los puertos 5432 y 8710 están libres"
```

**Debes ver:**

```
Los puertos 5432 y 8710 están libres
```

Si aparece un renglón con `:5432`, ya hay un PostgreSQL en el VPS. **Detente.** No instales otro encima: hay que
decidir primero si se usa ese (solo si es la versión 18) o si el nuevo va en otro puerto.

Si aparece un renglón con `:8710`, otro programa usa ese puerto. Elige otro libre (por ejemplo, 8711) y úsalo en
lugar de 8710 en `config.env` (paso 4, variable `ADELCLOUD_LISTEN`) y en el sitio de Nginx (paso 9).

```bash
dpkg -l 'postgresql*' 2>/dev/null | grep '^ii' || echo "No hay ningún PostgreSQL instalado"
```

**Debes ver:**

```
No hay ningún PostgreSQL instalado
```

### 1.6 Nginx y Certbot

Ya están instalados, porque los usan AIDEX y el servidor de licencias.

```bash
nginx -v
certbot --version
```

**Debes ver** una versión de cada uno, por ejemplo:

```
nginx version: nginx/1.24.0 (Ubuntu)
certbot 2.9.0
```

---

## 2. DNS

En el proveedor de DNS de `sicrat.com`, crea un registro:

| Tipo | Nombre | Valor |
| --- | --- | --- |
| `A` | `cloud` | La dirección IPv4 del VPS (la misma de `licensing.sicrat.com`) |

No crees un registro `AAAA`, salvo que los otros sitios del VPS ya lo tengan.

**En la Mac**, después de unos minutos:

```bash
dig +short cloud.sicrat.com A
dig +short licensing.sicrat.com A
```

**Debes ver** la misma dirección en los dos renglones. Si el primero sale vacío, el registro todavía no se
propaga: espera y repite. **No sigas al paso 10 sin esto**: el certificado lo necesita.

---

## 3. PostgreSQL 18

Se instala del repositorio oficial de PostgreSQL (PGDG), con el método manual de
<https://www.postgresql.org/download/linux/ubuntu/>.

**En el VPS:**

### 3.1 La llave del repositorio

```bash
sudo apt update
sudo apt install -y curl ca-certificates gpg
sudo install -d /usr/share/postgresql-common/pgdg
sudo curl -o /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc --fail https://www.postgresql.org/media/keys/ACCC4CF8.asc
gpg --show-keys /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc
```

**Debes ver** la huella de la llave, exactamente esta:

```
pub   rsa4096 2011-10-13 [SC]
      B97B0AFCAA1A47F044F244A07FCC7D46ACCC4CF8
uid                      PostgreSQL Debian Repository
```

Lo que importa es el renglón largo. **Si no es exactamente `B97B0AFCAA1A47F044F244A07FCC7D46ACCC4CF8`, detente**
y no instales nada de ese repositorio. Es la huella que publica postgresql.org en la página de arriba.

### 3.2 El repositorio

```bash
. /etc/os-release
sudo tee /etc/apt/sources.list.d/pgdg.sources >/dev/null <<EOF
Types: deb
URIs: https://apt.postgresql.org/pub/repos/apt
Suites: ${VERSION_CODENAME}-pgdg
Architectures: $(dpkg --print-architecture)
Components: main
Signed-By: /usr/share/postgresql-common/pgdg/apt.postgresql.org.asc
EOF
cat /etc/apt/sources.list.d/pgdg.sources
```

**Debes ver** el archivo, con estos dos renglones (el segundo es `arm64` si el VPS es `aarch64`):

```
Suites: noble-pgdg
Architectures: amd64
```

### 3.3 Instalar

```bash
sudo apt update
sudo apt install -y postgresql-18
pg_lsclusters
```

**Debes ver**, al terminar:

```
Ver Cluster Port Status Owner    Data directory              Log file
18  main    5432 online postgres /var/lib/postgresql/18/main /var/log/postgresql/postgresql-18-main.log
```

Si `apt update` muestra un error con `NO_PUBKEY` o `not signed`, detente: la llave del paso 3.1 no quedó en su
lugar.

### 3.4 Los ajustes

El archivo `postgresql/adelcloud.conf` deja a PostgreSQL escuchando solo dentro del VPS y con poca memoria
(512 MB de `shared_buffers`), porque el VPS es compartido.

```bash
sudo install -o root -g root -m 0644 ~/adelcloud-deploy/postgresql/adelcloud.conf /etc/postgresql/18/main/conf.d/adelcloud.conf
sudo systemctl restart postgresql@18-main.service
cd /tmp
sudo -u postgres psql -At -c "SHOW shared_buffers" -c "SHOW work_mem" -c "SHOW listen_addresses" -c "SHOW password_encryption"
```

**Debes ver:**

```
512MB
8MB
localhost
scram-sha-256
```

(El `cd /tmp` evita un aviso sin importancia de `psql`: «could not change directory».)

```bash
sudo ss -ltnp | grep ':5432'
systemctl is-enabled postgresql
```

**Debes ver** un renglón como este (los números de `pid` y `fd` serán otros), y `enabled`:

```
LISTEN 0      200        127.0.0.1:5432       0.0.0.0:*    users:(("postgres",pid=…,fd=…))
enabled
```

Cómo leerlo:

- **Lo que importa es la columna de la dirección local**, la cuarta: debe decir `127.0.0.1:5432`. Así PostgreSQL
  solo acepta conexiones desde el propio VPS.
- La columna siguiente, la de la dirección remota, dice `0.0.0.0:*`. **Es normal**: lo dice cualquier puerto que
  está escuchando, y no significa que esté abierto a internet.
- Puede aparecer un segundo renglón con `[::1]:5432` en la columna local. Es lo mismo por IPv6, y también está
  bien. Si el VPS no usa IPv6, ese renglón no aparece.
- **Lo peligroso** sería ver `0.0.0.0:5432`, `*:5432` o `[::]:5432` **en la columna local**: PostgreSQL estaría
  escuchando hacia afuera. Si lo ves, detente: revisa que `SHOW listen_addresses` (arriba) diga `localhost`.

### 3.5 Los dos usuarios y la base

La nube usa dos usuarios de PostgreSQL:

- `adelcloud_test_owner`, el **dueño**: crea las tablas. Lo usan las migraciones, la administración y la limpieza
  diaria;
- `adelcloud_test_app`, el de la **aplicación**: el único que usa la API. No puede borrar renglones y solo ve la
  cuenta de cada petición.

Genera sus contraseñas. Quedan solo en dos variables de esta terminal:

```bash
APP_PASS="$(openssl rand -hex 24)"
OWNER_PASS="$(openssl rand -hex 24)"
echo "Contraseñas generadas: ${#APP_PASS} y ${#OWNER_PASS} caracteres"
```

**Debes ver:**

```
Contraseñas generadas: 48 y 48 caracteres
```

**No cierres esta terminal hasta terminar el paso 4**: ahí se guardan en su archivo. Si la cierras antes, las
contraseñas se pierden; el anexo C dice cómo poner otras.

Crea los usuarios y la base:

```bash
sudo -u postgres psql -v ON_ERROR_STOP=1 --quiet <<SQL
-- Si algo falla, la sentencia (que trae la contraseña) no se escribe en el registro de PostgreSQL.
SET log_min_error_statement = 'panic';
SET log_statement = 'none';
CREATE ROLE adelcloud_test_owner LOGIN PASSWORD '${OWNER_PASS}';
CREATE ROLE adelcloud_test_app LOGIN PASSWORD '${APP_PASS}';
CREATE DATABASE adelcloud_test OWNER adelcloud_test_owner TEMPLATE template0 ENCODING 'UTF8' LOCALE 'C';
REVOKE ALL ON DATABASE adelcloud_test FROM PUBLIC;
GRANT CONNECT ON DATABASE adelcloud_test TO adelcloud_test_app;
\connect adelcloud_test
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
SQL
```

**Debes ver:** nada. Sin mensajes es que salió bien. Si dice `ERROR`, detente.

Comprueba:

```bash
sudo -u postgres psql -At \
    -c "SELECT rolname, rolsuper, rolcreatedb, rolcreaterole, rolbypassrls FROM pg_roles WHERE rolname LIKE 'adelcloud_test_%' ORDER BY 1" \
    -c "SELECT datname, pg_get_userbyid(datdba), pg_encoding_to_char(encoding), datcollate FROM pg_database WHERE datname = 'adelcloud_test'"
```

**Debes ver** (las `f` dicen que ninguno de los dos usuarios tiene privilegios especiales):

```
adelcloud_test_app|f|f|f|f
adelcloud_test_owner|f|f|f|f
adelcloud_test|adelcloud_test_owner|UTF8|C
```

Y que cada usuario entra con su contraseña:

```bash
PGPASSWORD="$APP_PASS" psql "host=127.0.0.1 port=5432 dbname=adelcloud_test user=adelcloud_test_app sslmode=disable" -At -c "SELECT current_user"
PGPASSWORD="$OWNER_PASS" psql "host=127.0.0.1 port=5432 dbname=adelcloud_test user=adelcloud_test_owner sslmode=disable" -At -c "SELECT current_user"
```

**Debes ver:**

```
adelcloud_test_app
adelcloud_test_owner
```

---

## 4. Usuario del sistema y carpetas

**En el VPS**, en la misma terminal del paso 3:

### 4.1 El usuario del servicio

La API corre con un usuario propio, sin contraseña, sin carpeta y sin poder iniciar sesión.

```bash
sudo adduser --system --group --no-create-home --home /nonexistent --shell /usr/sbin/nologin adelcloud-test
id adelcloud-test
```

**Debes ver** algo así (los números pueden ser otros):

```
uid=112(adelcloud-test) gid=119(adelcloud-test) groups=119(adelcloud-test)
```

### 4.2 Las carpetas

```bash
sudo install -d -o root -g root -m 0755 /srv/adelpos-cloud /srv/adelpos-cloud/test /srv/adelpos-cloud/test/bin /srv/adelpos-cloud/test/www
sudo install -d -o root -g adelcloud-test -m 0750 /srv/adelpos-cloud/test/shared
sudo install -d -o postgres -g postgres -m 0700 /srv/adelpos-cloud/test/backup
sudo stat -c '%A %U:%G %n' /srv/adelpos-cloud/test/backup /srv/adelpos-cloud/test/bin /srv/adelpos-cloud/test/shared /srv/adelpos-cloud/test/www
```

**Debes ver:**

```
drwx------ postgres:postgres /srv/adelpos-cloud/test/backup
drwxr-xr-x root:root /srv/adelpos-cloud/test/bin
drwxr-x--- root:adelcloud-test /srv/adelpos-cloud/test/shared
drwxr-xr-x root:root /srv/adelpos-cloud/test/www
```

Todo es de `root`: el usuario del servicio no puede cambiar el programa ni su configuración. La excepción es la
carpeta de respaldos, que es del usuario `postgres` (lo creó el paso 3): es quien hace el respaldo (paso 11), y ya
tiene acceso a todos los datos de la base. El usuario del servicio no puede leerla.

### 4.3 La configuración

Son dos archivos, los dos solo de `root`:

- `config.env`: la configuración de la nube y la conexión del usuario de la aplicación;
- `owner.env`: la conexión del usuario dueño. **La API nunca la recibe.**

Las variables están explicadas en `deploy/config/test.env.example`.

```bash
sudo install -o root -g root -m 0600 /dev/null /srv/adelpos-cloud/test/shared/config.env
sudo install -o root -g root -m 0600 /dev/null /srv/adelpos-cloud/test/shared/owner.env
sudo tee /srv/adelpos-cloud/test/shared/config.env >/dev/null <<EOF
ADELCLOUD_ENVIRONMENT=test
ADELCLOUD_PUBLIC_HOST=cloud.sicrat.com
ADELCLOUD_LISTEN=127.0.0.1:8710
ADELCLOUD_DATABASE_URL=postgres://adelcloud_test_app:${APP_PASS}@127.0.0.1:5432/adelcloud_test?sslmode=disable
ADELCLOUD_LICENSE_KEYS_FILE=/srv/adelpos-cloud/test/shared/license-keys-test.json
ADELCLOUD_TRUSTED_PROXIES=127.0.0.1
EOF
sudo tee /srv/adelpos-cloud/test/shared/owner.env >/dev/null <<EOF
ADELCLOUD_DATABASE_OWNER_URL=postgres://adelcloud_test_owner:${OWNER_PASS}@127.0.0.1:5432/adelcloud_test?sslmode=disable
EOF
```

Comprueba los permisos y el contenido. El segundo comando muestra los archivos **con las contraseñas tapadas**:

```bash
sudo stat -c '%A %U:%G %n' /srv/adelpos-cloud/test/shared/config.env /srv/adelpos-cloud/test/shared/owner.env
sudo sed -E 's#(://[^:]+:)[^@]+@#\1********@#' /srv/adelpos-cloud/test/shared/config.env /srv/adelpos-cloud/test/shared/owner.env
```

**Debes ver:**

```
-rw------- root:root /srv/adelpos-cloud/test/shared/config.env
-rw------- root:root /srv/adelpos-cloud/test/shared/owner.env
ADELCLOUD_ENVIRONMENT=test
ADELCLOUD_PUBLIC_HOST=cloud.sicrat.com
ADELCLOUD_LISTEN=127.0.0.1:8710
ADELCLOUD_DATABASE_URL=postgres://adelcloud_test_app:********@127.0.0.1:5432/adelcloud_test?sslmode=disable
ADELCLOUD_LICENSE_KEYS_FILE=/srv/adelpos-cloud/test/shared/license-keys-test.json
ADELCLOUD_TRUSTED_PROXIES=127.0.0.1
ADELCLOUD_DATABASE_OWNER_URL=postgres://adelcloud_test_owner:********@127.0.0.1:5432/adelcloud_test?sslmode=disable
```

Las contraseñas ya están guardadas. Bórralas de la terminal:

```bash
unset APP_PASS OWNER_PASS
```

---

## 5. Compilar en la Mac y copiar el programa

### 5.1 Compilar

**En la Mac**, desde la raíz del repositorio:

```bash
go version
```

**Debes ver** `go version go1.27.3` y la plataforma de la Mac (por ejemplo, `darwin/arm64`). Go baja solo esa
versión la primera vez.

Compila para el procesador del VPS (paso 1.1). Si era `x86_64`:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
```

Si era `aarch64`:

```bash
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
```

**Debes ver:** nada. Después:

```bash
file dist/adelcloud-linux
shasum -a 256 dist/adelcloud-linux
```

**Debes ver** `ELF 64-bit LSB executable`, con `x86-64` o `ARM aarch64` según el caso y `statically linked`; y
la huella SHA-256 del programa: 64 letras y números. **Apúntala.**

El programa no depende de nada del VPS: lleva dentro las migraciones y las zonas horarias.

### 5.2 Copiar

**En la Mac:**

```bash
scp dist/adelcloud-linux USUARIO@IP_DEL_VPS:adelcloud-nuevo
```

**En el VPS:**

```bash
sha256sum ~/adelcloud-nuevo
```

**Debes ver** la misma huella que en la Mac, letra por letra. Si no coincide, el archivo se dañó al copiarse:
cópialo otra vez.

### 5.3 Instalar

**En el VPS:**

```bash
sudo install -o root -g root -m 0755 ~/adelcloud-nuevo /srv/adelpos-cloud/test/bin/adelcloud
sudo install -o root -g root -m 0755 ~/adelcloud-deploy/scripts/adelcloud-test-backup /srv/adelpos-cloud/test/bin/adelcloud-test-backup
sudo install -o root -g root -m 0755 ~/adelcloud-deploy/scripts/adelcloud-test /usr/local/bin/adelcloud-test
rm ~/adelcloud-nuevo
adelcloud-test version
```

**Debes ver:**

```
adelcloud 1.0.0
```

`adelcloud-test` es el comando para administrar la nube: corre el programa con los dos archivos de configuración.
Como esos archivos son solo de `root`, se usa con `sudo` (menos `version` y `ayuda`). Para ver qué hay:

```bash
adelcloud-test ayuda
adelcloud-test admin ayuda
```

---

## 6. Llaves públicas del servidor de licencias

La nube acepta solo las licencias firmadas por el servidor de licencias **de su mismo entorno**. Para eso necesita
sus llaves públicas. El servidor de licencias de pruebas está en este mismo VPS.

**En el VPS.** Este es el comando de la sección 2 de `INTEGRACION_CLOUD.md`, del servidor de licencias:

```bash
cd /srv/adelpos-license/app
sudo -u adelpos-license env ADELPOS_LICENSE_CONFIG=/srv/adelpos-license/shared/config.php \
    php8.3 bin/signing-key.php --action=export | sudo tee /srv/adelpos-license/shared/llaves-publicas-test.json
cd ~
```

**Debes ver** el contenido del archivo, parecido a esto:

```json
{
    "environment": "test",
    "keys": [
        { "kid": "adelpos-test-202611-1", "environment": "test", "public_key": "…" }
    ]
}
```

Cópialo a la carpeta de la nube y revísalo:

```bash
sudo install -o root -g adelcloud-test -m 0640 /srv/adelpos-license/shared/llaves-publicas-test.json /srv/adelpos-cloud/test/shared/license-keys-test.json
sudo grep -o '"environment": *"[a-z]*"' /srv/adelpos-cloud/test/shared/license-keys-test.json | sort | uniq -c
sudo grep -c '"kid"' /srv/adelpos-cloud/test/shared/license-keys-test.json
```

**Debes ver** que **todos** los renglones dicen `"test"`, y cuántas llaves hay (una o más):

```
      2 "environment": "test"
1
```

**Si aparece `"production"`, detente**: ese archivo no es del servidor de pruebas. La nube tampoco arrancaría con
él.

Este paso se repite **cada vez que el servidor de licencias estrene una llave**: primero se exporta y se copia
aquí, se reinicia la API (`sudo systemctl restart adelcloud-test-api.service`) y hasta después se activa la llave
nueva en el servidor de licencias. Si no, la nube rechazaría las licencias firmadas con ella.

---

## 7. Migraciones

Las migraciones crean las tablas y le dan sus permisos al usuario de la aplicación.

**En el VPS:**

```bash
sudo adelcloud-test migrate
```

**Debes ver:**

```
Migraciones aplicadas: 2
  0001_esquema_inicial.sql
  0002_historial_reemplazado.sql
Permisos dados al usuario de la aplicación: adelcloud_test_app
```

Si lo corres otra vez, dice `La base de datos ya estaba al día: no había migraciones pendientes.`

```bash
sudo adelcloud-test admin listar
```

**Debes ver:**

```
Todavía no hay cuentas. Para crear una: adelcloud admin cuenta-crear --nombre "…" --correo …
```

---

## 8. systemd: la API y la limpieza diaria

**En el VPS:**

### 8.1 Instalar las unidades

```bash
sudo install -o root -g root -m 0644 \
    ~/adelcloud-deploy/systemd/adelcloud-test-api.service \
    ~/adelcloud-deploy/systemd/adelcloud-test-maintenance.service \
    ~/adelcloud-deploy/systemd/adelcloud-test-maintenance.timer \
    /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemd-analyze verify \
    /etc/systemd/system/adelcloud-test-api.service \
    /etc/systemd/system/adelcloud-test-maintenance.service \
    /etc/systemd/system/adelcloud-test-maintenance.timer 2>&1 | grep adelcloud-test || echo "Las unidades no tienen errores"
```

**Debes ver:**

```
Las unidades no tienen errores
```

Si aparece algún renglón con `adelcloud-test`, es un error en ese archivo: detente y revísalo.

### 8.2 Arrancar la API

```bash
sudo systemctl enable --now adelcloud-test-api.service
sleep 2
systemctl is-active adelcloud-test-api.service
sudo journalctl -u adelcloud-test-api.service -n 3 --no-pager
```

**Debes ver** `active`, y en el diario un renglón como este (el número de llaves puede ser otro):

```
level=INFO msg="ADEL POS Cloud escuchando" version=1.0.0 address=127.0.0.1:8710 environment=test public_host=cloud.sicrat.com license_keys=1
```

Si dice `activating` o `failed`, el diario explica por qué. Los motivos más comunes están en el anexo B.

```bash
curl -s http://127.0.0.1:8710/api/health; echo
```

**Debes ver:**

```
{"status":"ok","environment":"test"}
```

La API arranca sola al encender el VPS. Su servicio no tiene permisos de más: no puede escribir en el disco, no
sale a internet y no conoce la contraseña del usuario dueño. Para ver la calificación que le da systemd (es solo
informativo; debe decir `OK`):

```bash
sudo systemd-analyze security adelcloud-test-api.service --no-pager | tail -n 1
```

### 8.3 La limpieza diaria

Cada madrugada borra los desafíos vencidos, quita el cuerpo original de los lotes de más de 30 días y cierra las
claves de conexión vencidas.

```bash
sudo systemctl enable --now adelcloud-test-maintenance.timer
sudo systemctl start adelcloud-test-maintenance.service
sudo journalctl -u adelcloud-test-maintenance.service -n 6 --no-pager
```

**Debes ver**, en el diario:

```
Mantenimiento terminado.
  Desafíos vencidos borrados: 0
  Lotes originales depurados (más de 30 días): 0
  Claves de conexión vencidas cerradas: 0
```

(El primer número puede no ser cero, si ya pasaron unos minutos desde el paso 8.2.)

```bash
systemctl list-timers 'adelcloud-test-*' --no-pager
```

**Debes ver** un renglón con `adelcloud-test-maintenance.timer` y su próxima hora: alrededor de las 10:40 UTC
(4:40 de la mañana en el centro de México).

---

## 9. Nginx

**En el VPS:**

```bash
sudo install -o root -g root -m 0644 ~/adelcloud-deploy/nginx/index.html /srv/adelpos-cloud/test/www/index.html
sudo install -o root -g root -m 0644 ~/adelcloud-deploy/nginx/cloud.sicrat.com.conf /etc/nginx/sites-available/cloud.sicrat.com
sudo ln -s /etc/nginx/sites-available/cloud.sicrat.com /etc/nginx/sites-enabled/cloud.sicrat.com
sudo nginx -t
```

**Debes ver:**

```
nginx: the configuration file /etc/nginx/nginx.conf syntax is ok
nginx: configuration file /etc/nginx/nginx.conf test is successful
```

**Si `nginx -t` marca un error, no recargues Nginx**: los otros sitios del VPS siguen funcionando con la
configuración anterior mientras no se recargue. Quita el enlace
(`sudo rm /etc/nginx/sites-enabled/cloud.sicrat.com`) y revisa el anexo B.

```bash
sudo systemctl reload nginx
curl -s -H 'Host: cloud.sicrat.com' http://127.0.0.1/api/health; echo
curl -s -H 'Host: cloud.sicrat.com' http://127.0.0.1/ | grep '<title>'
```

**Debes ver:**

```
{"status":"ok","environment":"test"}
	<title>ADEL POS Cloud — entorno de pruebas</title>
```

El sitio publica dos cosas: la página de inicio en `/` y la API en `/api/`. Todo lo demás responde `404`.

---

## 10. Certificado

Igual que en AIDEX y en el servidor de licencias: Certbot pide el certificado a Let's Encrypt, lo instala en el
sitio de Nginx y manda a HTTPS todo lo que llegue por HTTP. Necesita el DNS del paso 2.

**En el VPS:**

```bash
sudo certbot --nginx -d cloud.sicrat.com
```

Si pregunta si redirige HTTP a HTTPS, contesta que **sí**.

**Debes ver**, al final:

```
Successfully received certificate.
…
Successfully deployed certificate for cloud.sicrat.com to /etc/nginx/sites-enabled/cloud.sicrat.com
Congratulations! You have successfully enabled HTTPS on https://cloud.sicrat.com
```

Comprueba, **en la Mac**:

```bash
curl -s https://cloud.sicrat.com/api/health; echo
curl -s -o /dev/null -w '%{http_code}\n' http://cloud.sicrat.com/api/health
```

**Debes ver:**

```
{"status":"ok","environment":"test"}
301
```

Y **en el VPS**, que la renovación automática funciona:

```bash
sudo certbot renew --dry-run
```

**Debes ver** `Congratulations, all simulated renewals succeeded`.

**Ojo:** Certbot escribió sus renglones dentro de `/etc/nginx/sites-available/cloud.sicrat.com`. Si algún día
vuelves a copiar encima el archivo del repositorio, esos renglones se pierden: corre otra vez
`sudo certbot --nginx -d cloud.sicrat.com` (vuelve a instalar el certificado que ya tiene).

---

## 11. Respaldo diario

Cada madrugada se guarda la base completa en `/srv/adelpos-cloud/test/backup`, con `pg_dump` en formato
personalizado, y se borran los respaldos de más de 14 días.

El respaldo lo hace el usuario `postgres` del sistema, que es quien puede leer toda la base por su conexión local.
Por eso la carpeta de respaldos es suya (paso 4.2). El servicio corre sin ningún privilegio: no es `root` ni
cambia de usuario.

> **AVISO: estos respaldos se quedan en el mismo VPS.** Si el VPS se pierde, los respaldos se pierden con él. Los
> requisitos piden además **una copia fuera del VPS**, y **está pendiente de decidir dónde**. Mientras no exista,
> una falla del VPS significa volver a subir todo desde cada punto de venta.

**En el VPS:**

### 11.1 Instalar y probar

```bash
sudo install -o root -g root -m 0644 \
    ~/adelcloud-deploy/systemd/adelcloud-test-backup.service \
    ~/adelcloud-deploy/systemd/adelcloud-test-backup.timer \
    /etc/systemd/system/
sudo systemctl daemon-reload
systemctl show adelcloud-test-backup.service -p User -p Group
sudo stat -c '%A %U:%G %n' /srv/adelpos-cloud/test/backup
```

**Debes ver:**

```
User=postgres
Group=postgres
drwx------ postgres:postgres /srv/adelpos-cloud/test/backup
```

Ahora un respaldo de prueba:

```bash
sudo systemctl start adelcloud-test-backup.service
sudo journalctl -u adelcloud-test-backup.service -n 6 --no-pager
```

**Debes ver**, en el diario (la fecha y los números serán otros):

```
Respaldando la base en /srv/adelpos-cloud/test/backup/adelcloud_test-20261204T101000Z.dump
Respaldo terminado: 61234 bytes, 172 objetos.
Respaldos guardados: 1 (se conservan 14 días).
AVISO: estos respaldos están en el mismo VPS. Falta una copia fuera del VPS.
```

Si `systemctl start` termina con un error, el diario dice por qué en un renglón que empieza con `ERROR:`. Los
motivos más comunes están en el anexo B («El respaldo falla»).

```bash
sudo ls -l /srv/adelpos-cloud/test/backup
```

**Debes ver** un archivo `adelcloud_test-….dump`, de `postgres` y con permisos `-rw-------`.

### 11.2 Programarlo

```bash
sudo systemctl enable --now adelcloud-test-backup.timer
systemctl list-timers 'adelcloud-test-*' --no-pager
```

**Debes ver** dos renglones: `adelcloud-test-backup.timer` (alrededor de las 10:10 UTC) y
`adelcloud-test-maintenance.timer` (alrededor de las 10:40 UTC).

Para saber si el respaldo de anoche salió bien:

```bash
systemctl status adelcloud-test-backup.service --no-pager | head -n 5
```

Si falló, dice `failed`, y no borró ningún respaldo anterior.

### 11.3 Probar que un respaldo sirve

Un respaldo que nunca se ha restaurado no es un respaldo. Esta prueba lo restaura en **otra** base, lo compara con
la de verdad y borra la copia. No toca la base de la nube.

```bash
sudo -v
ULTIMO="$(sudo find /srv/adelpos-cloud/test/backup -maxdepth 1 -name 'adelcloud_test-*.dump' | sort | tail -n 1)"
echo "$ULTIMO"
cd /tmp
sudo -u postgres createdb --owner=adelcloud_test_owner --template=template0 --encoding=UTF8 --locale=C adelcloud_restore_prueba
sudo -u postgres pg_restore --dbname=adelcloud_restore_prueba --exit-on-error "$ULTIMO"
for base in adelcloud_test adelcloud_restore_prueba; do
    sudo -u postgres psql -At -d "$base" -c "SELECT '$base', (SELECT count(*) FROM core.accounts), (SELECT count(*) FROM core.branches), (SELECT count(*) FROM ingest.batches), (SELECT count(*) FROM facts.records)"
done
```

**Debes ver** el nombre del último respaldo y dos renglones con **los mismos números** (cuentas, sucursales, lotes
y registros). En `adelcloud_test` pueden ser mayores, si llegaron datos después del respaldo:

```
/srv/adelpos-cloud/test/backup/adelcloud_test-20261204T101000Z.dump
adelcloud_test|1|1|9|11735
adelcloud_restore_prueba|1|1|9|11735
```

Borra la copia:

```bash
sudo -u postgres dropdb adelcloud_restore_prueba
cd ~
```

Conviene repetir esta prueba de vez en cuando, y siempre antes de actualizar (paso 13).

### 11.4 Restaurar de verdad

Solo si la base de la nube se dañó o hay que regresar a un respaldo. **Se pierde todo lo que la nube recibió
después de ese respaldo.**

```bash
sudo -v
ULTIMO="$(sudo find /srv/adelpos-cloud/test/backup -maxdepth 1 -name 'adelcloud_test-*.dump' | sort | tail -n 1)"
echo "$ULTIMO"
sudo systemctl stop adelcloud-test-api.service
cd /tmp
sudo -u postgres psql -c "ALTER DATABASE adelcloud_test RENAME TO adelcloud_test_anterior"
sudo -u postgres createdb --owner=adelcloud_test_owner --template=template0 --encoding=UTF8 --locale=C adelcloud_test
sudo -u postgres psql -c "REVOKE ALL ON DATABASE adelcloud_test FROM PUBLIC" -c "GRANT CONNECT ON DATABASE adelcloud_test TO adelcloud_test_app"
sudo -u postgres pg_restore --dbname=adelcloud_test --exit-on-error "$ULTIMO"
sudo systemctl start adelcloud-test-api.service
cd ~
sudo adelcloud-test admin listar
```

**Debes ver** las cuentas y las sucursales, como estaban el día del respaldo. Para usar otro respaldo, pon su ruta
en `ULTIMO`.

Qué pasa con los puntos de venta: los lotes que la nube había confirmado después del respaldo ya no están en la
nube. Cada punto de venta lo nota en su siguiente envío (`sequence_gap`), y lo resuelve como dice el contrato
(secciones 8.4 y 11.2): reenvía los lotes que conserve o empieza una época nueva a propósito y sube su carga
inicial otra vez. No se pierden datos del restaurante.

La base dañada queda como `adelcloud_test_anterior`. Cuando ya no haga falta:
`sudo -u postgres dropdb adelcloud_test_anterior`.

---

## 12. Prueba final

### 12.1 La nube responde

**En la Mac:**

```bash
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver:**

```
{"status":"ok","environment":"test"}
```

### 12.2 Una instalación de mentira, con una licencia de verdad

El simulador (`tools/pos-simulator`) se comporta como AD-EL POS. Aquí usa una licencia **de prueba** emitida por
`licensing.sicrat.com`: es el recorrido completo, con las llaves de verdad.

> **La licencia de esta prueba es de un restaurante ficticio.** Créala en el panel para un cliente inventado.
> **Nunca uses la licencia de un restaurante real:** al activarla queda atada a la identidad del simulador (su
> `server_id` y su llave), y ese restaurante ya no podría activarla en su computadora sin pedir una
> transferencia.
>
> **Su plan debe incluir la función `cloud` desde que se crea.** A una licencia de prueba cuyo plan no trae
> `cloud` no se le puede agregar después.

**En la Mac**, desde la raíz del repositorio. La carpeta del simulador queda fuera del repositorio:

```bash
go build -o dist/pos-simulator ./tools/pos-simulator
SIM="$HOME/adelcloud-sim-prueba"
dist/pos-simulator identidad crear --carpeta "$SIM"
```

**Debes ver** `Identidad creada.`, con su `server_id` y su llave pública.

**a) La solicitud de licencia.** En el panel de `licensing.sicrat.com`, crea la licencia de prueba del restaurante
ficticio, **con un plan que incluya la función `cloud`**, y copia su código comercial. Después:

```bash
dist/pos-simulator licreq --carpeta "$SIM" --codigo-comercial EL-CODIGO-COMERCIAL
```

**Debes ver:**

```
Solicitud «activate» guardada en …/adelcloud-sim-prueba/solicitud-activate.licreq
Lo que sigue lo hace el propietario:
  1. Sube el archivo en el panel del servidor de licencias y apruébalo.
  2. Descarga la licencia (.lic) que resulta.
  3. pos-simulator licencia-importar --carpeta … --archivo <respuesta.lic>
```

**b) Aprobar.** Sube ese archivo `.licreq` en el panel de `licensing.sicrat.com`, apruébalo y descarga la licencia
(`.lic`).

**c) Importar la licencia:**

```bash
dist/pos-simulator licencia-importar --carpeta "$SIM" --archivo ~/Downloads/LA-LICENCIA.lic
```

**Debes ver** estos renglones. **Apunta el `license_id`:**

```
Licencia guardada. El simulador no verifica su firma: la verifica la nube al vincular.
  license_id:     …
  Revisión:       1
  Entorno:        test
  Estado:         active
  Vence:          …
  Función cloud:  sí, hasta … (más … días de tolerancia)
```

Si dice `Función cloud:  no`, la licencia no incluye `cloud`: la nube vinculará la instalación, pero no recibirá
sus datos. Corrige la licencia en el panel y repite desde el inciso a (con `--accion renew` y sin código
comercial). Si el panel no deja agregarle `cloud` (pasa con una licencia de prueba cuyo plan no la trae), crea
otra licencia de prueba con un plan que sí la incluya, y otra carpeta del simulador para ella.

**Si se te pasó apuntar el `license_id`**, corre otra vez el mismo comando `licencia-importar`, con el mismo
archivo. No hace daño: guarda la misma licencia y vuelve a mostrar sus datos.

**d) La cuenta, la sucursal y la clave.** **En el VPS:**

```bash
sudo adelcloud-test admin cuenta-crear --nombre "Restaurante de prueba" --correo dueno@example.com
```

**Debes ver** `Cuenta creada.` y su `Identificador`. Con él:

```bash
sudo adelcloud-test admin sucursal-crear --cuenta EL-IDENTIFICADOR-DE-LA-CUENTA --nombre "Centro" --licencia EL-LICENSE-ID
```

**Debes ver** `Sucursal creada.` y su `Identificador`. Con él:

```bash
sudo adelcloud-test admin clave-generar --sucursal EL-IDENTIFICADOR-DE-LA-SUCURSAL
```

**Debes ver:**

```
Clave de conexión:  CLD-XXXX-XXXX-XXXX

  Sucursal:  Centro (Restaurante de prueba)
  Vence:     … , hora de UTC (la sucursal todavía no envía su zona horaria)

Es de un solo uso. Esta es la única vez que se muestra: la nube no la guarda,
solo su huella. Entrégala al dueño por un medio seguro; se captura en AD-EL POS.
```

**Si se te pasó apuntar un identificador, no vuelvas a crear la cuenta ni la sucursal.** Este comando muestra
todas las cuentas con sus sucursales, y de cada una su `Identificador` y su `Licencia (license_id)`:

```bash
sudo adelcloud-test admin listar
```

**e) Vincular.** **En la Mac:**

```bash
dist/pos-simulator vincular --carpeta "$SIM" --url https://cloud.sicrat.com --clave CLD-XXXX-XXXX-XXXX
```

**Debes ver:**

```
Instalación vinculada con la sucursal «Centro» de la cuenta «Restaurante de prueba».
  Función cloud:      activa (active)
  …
```

**f) Subir la carga inicial, operar y cuadrar:**

```bash
dist/pos-simulator historial --carpeta "$SIM"
dist/pos-simulator operar --carpeta "$SIM"
dist/pos-simulator corte-control --carpeta "$SIM"
dist/pos-simulator estado --carpeta "$SIM"
```

**Debes ver**, en ese orden:

- de `historial`: un renglón por lote, un `corte de control …: cuadra`, `Carga inicial completa: … lotes en …`
  y, al final, `El corte de control posterior a la carga inicial cuadra: la nube tiene lo mismo que esta base.`
  (es el corte que el punto de venta manda solo al terminar la carga; viaja en el lote `live #1`);
- de `operar`: `Operación simulada: 50 cuentas, …` y sus lotes `live`, a partir del `#2`;
- de `corte-control`: a qué hora mandaría AD-EL POS ese corte, y
  `El corte de control cuadra: la nube tiene lo mismo que esta base.`;
- de `estado`: `Función cloud:      activa (active)`, `Carga inicial:      completa, …` y
  `En cuarentena:      0 registros`.

**g) Verlo desde la nube.** **En el VPS:**

```bash
sudo adelcloud-test admin listar
sudo adelcloud-test admin alertas
```

**Debes ver** la cuenta con su sucursal, con `ADEL POS Cloud:       activa` y `Carga inicial:        completa`; y
en las alertas, una de tipo `link_created`.

Con esto el entorno de pruebas está listo para que AD-EL POS se conecte.

La cuenta de prueba puede quedarse. Para dejar libre la sucursal:
`sudo adelcloud-test admin desvincular --sucursal EL-IDENTIFICADOR-DE-LA-SUCURSAL` (la nube conserva los datos).

---

## 13. Actualizar a una versión nueva, y volver atrás

### 13.1 Actualizar

1. **En la Mac:** compila la versión nueva y cópiala, como en los pasos 5.1 y 5.2. Compara la huella SHA-256.
2. **En el VPS:** haz un respaldo y comprueba que salió bien.

   ```bash
   sudo systemctl start adelcloud-test-backup.service
   sudo journalctl -u adelcloud-test-backup.service -n 4 --no-pager
   ```

   **Debes ver** `Respaldo terminado`.

3. Guarda el programa actual, instala el nuevo, migra y arranca:

   ```bash
   sudo cp -p /srv/adelpos-cloud/test/bin/adelcloud /srv/adelpos-cloud/test/bin/adelcloud.anterior
   sudo systemctl stop adelcloud-test-api.service
   sudo install -o root -g root -m 0755 ~/adelcloud-nuevo /srv/adelpos-cloud/test/bin/adelcloud
   rm ~/adelcloud-nuevo
   adelcloud-test version
   sudo adelcloud-test migrate
   sudo systemctl start adelcloud-test-api.service
   sleep 2
   systemctl is-active adelcloud-test-api.service
   curl -s https://cloud.sicrat.com/api/health; echo
   ```

   **Debes ver** la versión nueva, lo que hizo `migrate` (**apunta si aplicó migraciones o si dijo «ya estaba al
   día»**), `active` y `{"status":"ok","environment":"test"}`.

4. Si cambiaron archivos de `deploy/` (la entrega de la versión lo dice), cópialos como en el paso 0 y vuelve a
   instalar los que cambiaron, con el mismo comando `install` de su paso. Después de cambiar una unidad de
   systemd: `sudo systemctl daemon-reload` y reiniciar el servicio.

Si la versión nueva trae pasos propios, tiene su apartado: el de la `1.0.0-rc.2` es el paso 14, el de la
`1.0.0`, el paso 15, el de la `1.1.0-rc.1`, el paso 16, el de la `1.1.0`, el paso 17, y el de la `1.1.1`, el
paso 18.

**Desde la `1.1.0-rc.1` hay dos servicios.** Al actualizar, el panel también se detiene y se arranca con el
programa nuevo: `sudo systemctl restart adelcloud-test-panel.service` después de arrancar la API, y
`systemctl is-active adelcloud-test-panel.service` debe decir `active`.

Mientras la API está detenida (unos segundos), los puntos de venta reciben un error `502` de Nginx. No pierden
nada: guardan sus lotes y los envían después.

### 13.2 Volver atrás

**Si `migrate` dijo «ya estaba al día»** (la versión nueva no cambió la base), basta con regresar el programa:

```bash
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 /srv/adelpos-cloud/test/bin/adelcloud.anterior /srv/adelpos-cloud/test/bin/adelcloud
sudo systemctl start adelcloud-test-api.service
adelcloud-test version
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver** la versión anterior y `{"status":"ok","environment":"test"}`.

**Si `migrate` aplicó migraciones**, el programa anterior puede no entender la base nueva. Hay que regresar las dos
cosas: primero la base, al respaldo que hiciste en el punto 2 (paso 11.4, poniendo en `ULTIMO` ese respaldo), y
después el programa, con los comandos de arriba. Se pierde lo que la nube recibió entre la actualización y el
regreso; los puntos de venta lo vuelven a subir (paso 11.4).

---

## 14. Actualizar de 1.0.0-rc.1 a 1.0.0-rc.2

Para el VPS que ya tiene instalada la `1.0.0-rc.1`. Son cinco partes, **en este orden**: primero se arregla el
respaldo, porque la actualización empieza con uno.

Qué cambia en el VPS:

- **el respaldo**, que fallaba (`setpriv: setresuid failed`): ahora corre como el usuario `postgres`, y la carpeta
  de respaldos pasa a ser suya;
- **el programa**, que pasa a la `1.0.0-rc.2`;
- **la base**, con la migración `0002_historial_reemplazado.sql`.

No cambian: la configuración (`config.env` y `owner.env`), las llaves de licencias, Nginx, el certificado, ni las
unidades de la API y de la limpieza.

### 14.1 Copiar `deploy/` otra vez

**En la Mac**, desde la raíz del repositorio, ya con la versión nueva:

```bash
rsync -a --delete deploy/ USUARIO@IP_DEL_VPS:adelcloud-deploy/
ssh USUARIO@IP_DEL_VPS 'grep -c setpriv adelcloud-deploy/scripts/adelcloud-test-backup; grep "^User=" adelcloud-deploy/systemd/adelcloud-test-backup.service'
```

**Debes ver** que el guion nuevo ya no usa `setpriv`, y el usuario de la unidad nueva:

```
0
User=postgres
```

### 14.2 Corregir el respaldo

**En el VPS.** La carpeta de respaldos pasa a ser del usuario `postgres`, y se instalan el guion y la unidad
nuevos:

```bash
sudo chown -R postgres:postgres /srv/adelpos-cloud/test/backup
sudo chmod 0700 /srv/adelpos-cloud/test/backup
sudo install -o root -g root -m 0755 ~/adelcloud-deploy/scripts/adelcloud-test-backup /srv/adelpos-cloud/test/bin/adelcloud-test-backup
sudo install -o root -g root -m 0644 \
    ~/adelcloud-deploy/systemd/adelcloud-test-backup.service \
    ~/adelcloud-deploy/systemd/adelcloud-test-backup.timer \
    /etc/systemd/system/
sudo systemctl daemon-reload
systemctl show adelcloud-test-backup.service -p User -p Group
sudo stat -c '%A %U:%G %n' /srv/adelpos-cloud/test/backup
```

**Debes ver:**

```
User=postgres
Group=postgres
drwx------ postgres:postgres /srv/adelpos-cloud/test/backup
```

**Comprueba que un respaldo manual sale bien:**

```bash
sudo systemctl start adelcloud-test-backup.service
sudo journalctl -u adelcloud-test-backup.service -n 6 --no-pager
sudo ls -l /srv/adelpos-cloud/test/backup
```

**Debes ver**, en el diario (la fecha y los números serán otros), los cuatro renglones de un respaldo que salió
bien, y en la carpeta un archivo `adelcloud_test-….dump`, de `postgres` y con permisos `-rw-------`:

```
Respaldando la base en /srv/adelpos-cloud/test/backup/adelcloud_test-20261205T170000Z.dump
Respaldo terminado: 7642316 bytes, 171 objetos.
Respaldos guardados: 1 (se conservan 14 días).
AVISO: estos respaldos están en el mismo VPS. Falta una copia fuera del VPS.
```

**Si no ves `Respaldo terminado`, detente aquí:** no actualices el programa sin un respaldo. El renglón que
empieza con `ERROR:` dice qué pasó (anexo B, «El respaldo falla»). Si el error no está en esa tabla, copia los
últimos 20 renglones del diario y el resultado de este comando, y pásalos para revisarlos:

```bash
sudo systemctl status adelcloud-test-backup.service --no-pager | head -n 12
```

Con el respaldo ya hecho, conviene probar que sirve: el paso 11.3 lo restaura en otra base y lo compara.

### 14.3 Programar el respaldo

Es el paso 11.2, que quedó pendiente:

```bash
sudo systemctl enable --now adelcloud-test-backup.timer
systemctl list-timers 'adelcloud-test-*' --no-pager
```

**Debes ver** dos renglones: `adelcloud-test-backup.timer` (alrededor de las 10:10 UTC) y
`adelcloud-test-maintenance.timer` (alrededor de las 10:40 UTC).

### 14.4 Actualizar el programa

Es el paso 13.1, completo: compilar en la Mac y copiar (pasos 5.1 y 5.2), hacer un respaldo, guardar el programa
actual, instalar el nuevo, migrar y arrancar. Lo que debes ver esta vez:

- de `adelcloud-test version`:

  ```
  adelcloud 1.0.0-rc.2
  ```

- de `sudo adelcloud-test migrate`. **Aplicó una migración: apúntalo**, porque cambia cómo se vuelve atrás (paso
  13.2):

  ```
  Migraciones aplicadas: 1
    0002_historial_reemplazado.sql
  Permisos dados al usuario de la aplicación: adelcloud_test_app
  ```

- `active` y `{"status":"ok","environment":"test"}`.

Qué hace la migración `0002`: le da a la nube el **estado de cada lote del historial del sistema anterior**
(vigente, reemplazado o en carga). No borra ni cambia ningún registro de los restaurantes. Los lotes que la nube
ya tenía completos quedan vigentes, y solo quedaría reemplazado uno que el punto de venta ya hubiera enviado con
`status: "replaced"`. Tarda menos de un segundo.

El paso 13.1 termina aquí: su punto 4 (los archivos de `deploy/`) ya quedó hecho en el paso 14.2.

### 14.5 Comprobar con el simulador

Con la misma carpeta del simulador que se vinculó en el paso 12 (`$HOME/adelcloud-sim-prueba`). No hace falta
vincularla otra vez ni tocar su licencia.

**En la Mac**, desde la raíz del repositorio. Primero se compila el simulador nuevo:

```bash
go build -o dist/pos-simulator ./tools/pos-simulator
SIM="$HOME/adelcloud-sim-prueba"
dist/pos-simulator estado --carpeta "$SIM"
```

**Debes ver**, entre otros renglones: `Vinculada:          sí, con la sucursal «Centro» …`,
`Función cloud:      activa (active)`, `Carga inicial:      completa, …`, `Historial anterior: completo (lote …)` y
`En cuarentena:      0 registros`.

```bash
dist/pos-simulator historial --carpeta "$SIM"
dist/pos-simulator operar --carpeta "$SIM" --cuentas 20
dist/pos-simulator corte-control --carpeta "$SIM"
```

**Debes ver**, en ese orden:

- de `historial`: `La carga inicial de esta época ya está completa en la nube.` y después
  `El corte de control posterior a la carga inicial cuadra: la nube tiene lo mismo que esta base.` (la carpeta
  viene de la versión anterior del simulador, que no mandaba ese corte: lo manda ahora, una sola vez);
- de `operar`: `Operación simulada: 20 cuentas, …` y un lote `live` con `en cuarentena 0`;
- de `corte-control`: `El corte de control cuadra: la nube tiene lo mismo que esta base.`

**En el VPS:**

```bash
sudo adelcloud-test admin registros --sucursal EL-IDENTIFICADOR-DE-LA-SUCURSAL
sudo adelcloud-test admin alertas
```

**Debes ver**, al final del primer comando, el lote del historial anterior con el estado `vigente`; y en las
alertas, **ninguna** de tipo `control_mismatch`, `record_quarantined` ni `legacy_batch_replaced`. (El identificador
de la sucursal lo muestra `sudo adelcloud-test admin listar`.)

Con esto el VPS queda en la `1.0.0-rc.2`.

**Para volver atrás** es el paso 13.2 en su segundo caso: como `migrate` aplicó una migración, hay que regresar
primero la base al respaldo que hizo el paso 14.4 y después el programa. El respaldo corregido (el guion y la
unidad nuevos) se queda: no depende de la versión del programa.

---

## 15. Actualizar de 1.0.0-rc.2 a 1.0.0

Para el VPS que ya tiene instalada la `1.0.0-rc.2` (el paso 14). Es el paso 13.1 y una comprobación corta.

Qué cambia en el VPS: **solo el programa**, que pasa a la `1.0.0`.

No cambian:

- **la base:** esta versión no trae ninguna migración nueva, y `migrate` debe decir que ya estaba al día;
- **los archivos de `deploy/`:** ninguno cambió. No hay que copiar la carpeta otra vez ni volver a instalar el
  guion del respaldo, las unidades de systemd o la configuración de Nginx;
- la configuración (`config.env` y `owner.env`), las llaves de licencias y el certificado.

Qué hace distinto el programa nuevo: si un punto de venta manda una columna que el contrato excluye de su tipo,
la nube ya no la guarda. La descarta, tampoco guarda el cuerpo de ese lote y deja una alerta
`excluded_columns_dropped`. Lo que la nube ya tenía guardado no cambia. A este VPS solo le ha enviado datos el
simulador, que nunca manda una de esas columnas.

### 15.1 Actualizar el programa

**En la Mac**, desde la raíz del repositorio, ya con la versión `1.0.0` (la etiqueta `v1.0.0`). Compila para el
procesador del VPS y copia, como en los pasos 5.1 y 5.2. Si el procesador era `x86_64` (si era `aarch64`, con
`GOARCH=arm64`):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
shasum -a 256 dist/adelcloud-linux
scp dist/adelcloud-linux USUARIO@IP_DEL_VPS:adelcloud-nuevo
```

**Debes ver** la huella SHA-256 del programa. **Apúntala.**

**En el VPS.** Compara la huella y haz un respaldo:

```bash
sha256sum ~/adelcloud-nuevo
sudo systemctl start adelcloud-test-backup.service
sudo journalctl -u adelcloud-test-backup.service -n 4 --no-pager
```

**Debes ver** la misma huella que en la Mac, letra por letra, y los cuatro renglones de un respaldo que salió
bien, con `Respaldo terminado`. **Si no ves `Respaldo terminado`, detente aquí** (paso 14.2).

Guarda el programa actual, instala el nuevo, migra y arranca:

```bash
sudo cp -p /srv/adelpos-cloud/test/bin/adelcloud /srv/adelpos-cloud/test/bin/adelcloud.anterior
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 ~/adelcloud-nuevo /srv/adelpos-cloud/test/bin/adelcloud
rm ~/adelcloud-nuevo
adelcloud-test version
sudo adelcloud-test migrate
sudo systemctl start adelcloud-test-api.service
sleep 2
systemctl is-active adelcloud-test-api.service
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver**, en ese orden:

```
adelcloud 1.0.0
La base de datos ya estaba al día: no había migraciones pendientes.
active
{"status":"ok","environment":"test"}
```

**`migrate` debe decir que la base ya estaba al día.** Si en su lugar aplica alguna migración, el VPS no tenía la
`1.0.0-rc.2`: apúntalo, porque cambia cómo se vuelve atrás (paso 13.2), y revisa el paso 14, que además corrige
el respaldo.

El punto 4 del paso 13.1 (los archivos de `deploy/`) no aplica esta vez: ninguno cambió.

### 15.2 Comprobar con el simulador

Con la misma carpeta del simulador que ya está vinculada (`$HOME/adelcloud-sim-prueba`). No hace falta vincularla
otra vez ni tocar su licencia.

**En la Mac**, desde la raíz del repositorio:

```bash
go build -o dist/pos-simulator ./tools/pos-simulator
SIM="$HOME/adelcloud-sim-prueba"
dist/pos-simulator estado --carpeta "$SIM"
dist/pos-simulator operar --carpeta "$SIM" --cuentas 5
dist/pos-simulator corte-control --carpeta "$SIM"
```

**Debes ver**, en ese orden:

- de `estado`: `Vinculada:          sí, con la sucursal «Centro» …`, `Función cloud:      activa (active)`,
  `Carga inicial:      completa, …` y `En cuarentena:      0 registros`;
- de `operar`: `Operación simulada: 5 cuentas, …` y un lote `live` con `en cuarentena 0`;
- de `corte-control`: `El corte de control cuadra: la nube tiene lo mismo que esta base.`

**En el VPS:**

```bash
sudo adelcloud-test admin alertas
```

**Debes ver** las mismas alertas que había antes de actualizar: **ninguna nueva**, y ninguna de tipo
`excluded_columns_dropped`, `control_mismatch` ni `record_quarantined`.

Con esto el VPS queda en la `1.0.0`.

**Para volver atrás** es el paso 13.2 en su primer caso: como `migrate` dijo que la base ya estaba al día, basta
con regresar el programa.

---

## 16. Actualizar de 1.0.0 a 1.1.0-rc.1 y poner el panel

Para el VPS que ya tiene instalada la `1.0.0` (el paso 15). La `1.1.0-rc.1` trae dos cosas:

- **la conexión automática** (contrato `1.1.0-rc.1`): un punto de venta cuya licencia trae `cloud`, y cuya
  sucursal ya existe en la nube con su `license_id`, se conecta sin clave de conexión;
- **el panel de administración** en `https://cloud-admin.sicrat.com`: lo mismo que `adelcloud-test admin`, desde
  el teléfono o la computadora, con contraseña y segundo factor.

Qué cambia en el VPS:

| Qué | Cómo |
| --- | --- |
| El programa | Pasa a la `1.1.0-rc.1` (16.3). Trae el panel dentro: el VPS no necesita Node |
| La base | La migración `0003` (16.3) |
| Un servicio nuevo | `adelcloud-test-panel.service`: el panel, en `127.0.0.1:8711` (16.4) |
| Un sitio nuevo de Nginx | `cloud-admin.sicrat.com`, con su certificado (16.5 y 16.6) |
| El registro DNS | `cloud-admin` (16.1) |
| El guion `adelcloud-test` | Ahora también se niega a arrancar el panel a mano (16.2) |

No cambian: el sitio `cloud.sicrat.com`, la unidad de la API, la limpieza, el respaldo, las llaves de licencias,
el certificado de `cloud.sicrat.com` y la configuración. **`config.env` no necesita variables nuevas**: las del
panel tienen valores por omisión que ya sirven (dirección `127.0.0.1:8711`, horas en `America/Monterrey`, «Sin
contacto» a las 24 horas, aprobaciones de 7 días). Si quieres cambiar alguno, están documentadas al final de
`~/adelcloud-deploy/config/test.env.example`.

### 16.1 El registro DNS

En el proveedor de DNS de `sicrat.com`, crea un registro:

| Tipo | Nombre | Valor |
| --- | --- | --- |
| `A` | `cloud-admin` | La dirección IPv4 del VPS (la misma de `cloud.sicrat.com`) |

**En la Mac**, después de unos minutos:

```bash
dig +short cloud-admin.sicrat.com A
dig +short cloud.sicrat.com A
```

**Debes ver** la misma dirección en los dos renglones. Si el primero sale vacío, espera y repite. **No sigas al
paso 16.6 sin esto**: el certificado lo necesita. Los pasos 16.2 a 16.5 sí se pueden hacer mientras.

### 16.2 Copiar `deploy/` otra vez

**En la Mac**, desde la raíz del repositorio, ya con la versión `1.1.0-rc.1` (la etiqueta `v1.1.0-rc.1`):

```bash
rsync -a --delete deploy/ USUARIO@IP_DEL_VPS:adelcloud-deploy/
ssh USUARIO@IP_DEL_VPS 'ls adelcloud-deploy/nginx adelcloud-deploy/systemd'
```

**Debes ver**, entre otros, `cloud-admin.sicrat.com.conf` en la primera lista y `adelcloud-test-panel.service`
en la segunda.

**En el VPS**, instala el guion nuevo:

```bash
sudo install -o root -g root -m 0755 ~/adelcloud-deploy/scripts/adelcloud-test /usr/local/bin/adelcloud-test
adelcloud-test panel
```

**Debes ver:**

```
El panel de administración no se arranca a mano: lo maneja systemd.
  sudo systemctl restart adelcloud-test-panel.service
```

### 16.3 Actualizar el programa y migrar

Es el paso 13.1. **En la Mac**, compila para el procesador del VPS y copia (si era `aarch64`, con
`GOARCH=arm64`):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
shasum -a 256 dist/adelcloud-linux
scp dist/adelcloud-linux USUARIO@IP_DEL_VPS:adelcloud-nuevo
```

**Debes ver** la huella SHA-256 del programa. **Apúntala.** Las pantallas del panel ya están compiladas en el
repositorio (`web/admin/dist/`) y quedan dentro del programa: no hace falta Node ni en la Mac ni en el VPS.

**En el VPS.** Compara la huella y haz un respaldo:

```bash
sha256sum ~/adelcloud-nuevo
sudo systemctl start adelcloud-test-backup.service
sudo journalctl -u adelcloud-test-backup.service -n 4 --no-pager
```

**Debes ver** la misma huella que en la Mac y `Respaldo terminado`. **Si no ves `Respaldo terminado`, detente
aquí** (anexo B). **Apunta el nombre de ese respaldo**: es al que se regresaría en 16.11.

Guarda el programa actual, instala el nuevo, migra y arranca la API:

```bash
sudo cp -p /srv/adelpos-cloud/test/bin/adelcloud /srv/adelpos-cloud/test/bin/adelcloud.anterior
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 ~/adelcloud-nuevo /srv/adelpos-cloud/test/bin/adelcloud
rm ~/adelcloud-nuevo
adelcloud-test version
sudo adelcloud-test migrate
sudo systemctl start adelcloud-test-api.service
sleep 2
systemctl is-active adelcloud-test-api.service
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver**, en ese orden:

```
adelcloud 1.1.0-rc.1
Migraciones aplicadas: 1
  0003_panel_y_conexion_automatica.sql
Permisos dados al usuario de la aplicación: adelcloud_test_app
active
{"status":"ok","environment":"test"}
```

Qué hace la migración `0003`: le agrega a cada sucursal la bandera «Conexión automática», **encendida en todas
las que ya existen**; crea la tabla de las solicitudes de cambio de computadora y el esquema `panel` (el usuario,
sus códigos de respaldo, sus sesiones, sus dispositivos recordados, su bitácora y sus alertas). No borra ni cambia
ningún registro de los restaurantes. Tarda menos de un segundo.

### 16.4 El servicio del panel

**En el VPS:**

```bash
sudo install -o root -g root -m 0644 ~/adelcloud-deploy/systemd/adelcloud-test-panel.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now adelcloud-test-panel.service
sleep 2
systemctl is-active adelcloud-test-panel.service
curl -s http://127.0.0.1:8711/api/health; echo
sudo journalctl -u adelcloud-test-panel.service -n 1 --no-pager -o cat
```

**Debes ver:**

```
Created symlink /etc/systemd/system/multi-user.target.wants/adelcloud-test-panel.service → /etc/systemd/system/adelcloud-test-panel.service.
active
{"service":"panel","status":"ok"}
time=… level=INFO msg="panel de ADEL POS Cloud escuchando" version=1.1.0-rc.1 address=127.0.0.1:8711 environment=test timezone=America/Monterrey license_keys=…
```

El panel es el mismo programa que la API, con el comando `panel`, otro usuario de systemd igual de restringido y
su propia dirección. Usa el usuario de la aplicación de la base, como la API: nunca recibe la contraseña del
dueño. Si no arranca, el anexo B dice por qué.

### 16.5 El sitio de Nginx

**En el VPS:**

```bash
sudo install -o root -g root -m 0644 ~/adelcloud-deploy/nginx/cloud-admin.sicrat.com.conf /etc/nginx/sites-available/cloud-admin.sicrat.com
sudo ln -s /etc/nginx/sites-available/cloud-admin.sicrat.com /etc/nginx/sites-enabled/cloud-admin.sicrat.com
sudo nginx -t
```

**Debes ver:**

```
nginx: the configuration file /etc/nginx/nginx.conf syntax is ok
nginx: configuration file /etc/nginx/nginx.conf test is successful
```

**Si `nginx -t` marca un error, no recargues Nginx**: quita el enlace
(`sudo rm /etc/nginx/sites-enabled/cloud-admin.sicrat.com`) y revisa el anexo B (el renglón de `[::]:80` aplica
igual a este sitio).

```bash
sudo systemctl reload nginx
curl -s -H 'Host: cloud-admin.sicrat.com' http://127.0.0.1/api/health; echo
curl -s -H 'Host: cloud-admin.sicrat.com' http://127.0.0.1/api/v1/status; echo
```

**Debes ver:**

```
{"service":"panel","status":"ok"}
{"error":{"code":"not_found","message":"Esa ruta no existe en el panel."}}
```

El segundo renglón ya muestra la separación: la API pública no existe en este sitio.

### 16.6 Certificado

Igual que en el paso 10. Necesita el DNS de 16.1.

**En el VPS:**

```bash
sudo certbot --nginx -d cloud-admin.sicrat.com
```

Si pregunta si redirige HTTP a HTTPS, contesta que **sí**.

**Debes ver**, al final:

```
Successfully received certificate.
…
Successfully deployed certificate for cloud-admin.sicrat.com to /etc/nginx/sites-enabled/cloud-admin.sicrat.com
Congratulations! You have successfully enabled HTTPS on https://cloud-admin.sicrat.com
```

Y que la renovación automática incluye los dos sitios:

```bash
sudo certbot renew --dry-run
```

**Debes ver** `Congratulations, all simulated renewals succeeded`, con `cloud.sicrat.com` y
`cloud-admin.sicrat.com` en la lista.

**Ojo**, como en el paso 10: Certbot escribió sus renglones dentro de
`/etc/nginx/sites-available/cloud-admin.sicrat.com`. Si algún día vuelves a copiar encima el archivo del
repositorio, corre otra vez `sudo certbot --nginx -d cloud-admin.sicrat.com`.

### 16.7 Comprobar que cada sitio tiene solo lo suyo

**En la Mac:**

```bash
curl -s https://cloud-admin.sicrat.com/api/health; echo
curl -s -o /dev/null -w '%{http_code}\n' http://cloud-admin.sicrat.com/
curl -s -o /dev/null -w '%{http_code}\n' https://cloud-admin.sicrat.com/api/v1/status
curl -s -o /dev/null -w '%{http_code}\n' https://cloud.sicrat.com/api/admin/session
curl -s -o /dev/null -w '%{http_code}\n' https://cloud.sicrat.com/robots.txt
curl -s https://cloud-admin.sicrat.com/robots.txt
curl -s -D - -o /dev/null https://cloud-admin.sicrat.com/ | grep -i -E 'content-security-policy|x-frame-options|x-robots-tag|strict-transport'
```

**Debes ver**, en ese orden:

```
{"service":"panel","status":"ok"}
301
404
404
404
User-agent: *
Disallow: /
content-security-policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'
x-frame-options: DENY
x-robots-tag: noindex, nofollow
strict-transport-security: max-age=31536000
```

Es decir: el panel no responde ninguna ruta de la API pública, `cloud.sicrat.com` no responde ninguna del panel,
y el panel trae sus encabezados de seguridad.

### 16.8 El usuario del panel

El panel tiene **un solo usuario**, y se crea aquí, desde la terminal. Escoge una contraseña de **12 caracteres o
más** y guárdala en tu administrador de contraseñas.

**En el VPS** (pon tu correo):

```bash
sudo adelcloud-test admin panel-usuario-crear --correo TU-CORREO
```

Te pide la contraseña dos veces, sin mostrarla:

```
Contraseña (mínimo 12 caracteres):
Repítela:
```

**Debes ver:**

```
Usuario del panel creado.
  Correo:  tu-correo

Siguiente paso: entra al panel con ese correo y esa contraseña. La primera vez te pide
activar el segundo factor con una aplicación de códigos (QR) y te da 10 códigos de respaldo.
```

Si dice que ya existe un usuario, es que ya se creó: para cambiarle la contraseña,
`sudo adelcloud-test admin panel-contrasena`.

### 16.9 Entrar por primera vez

Necesitas en el teléfono una aplicación de códigos: Google Authenticator, Microsoft Authenticator, 1Password o
cualquiera que lea un QR de «autenticación de dos pasos».

1. Abre `https://cloud-admin.sicrat.com` (en el teléfono o en la computadora) y entra con tu correo y tu
   contraseña.
2. **Debes ver** «Activa el segundo factor», con un código QR. Escanéalo con la aplicación. Aparece como «ADEL POS
   Cloud» con tu correo.
3. Escribe el código de 6 números que te muestra la aplicación y presiona **Activar**. Marca «Recordar este
   dispositivo 30 días» solo si es un equipo tuyo.
4. **Debes ver** «Guarda tus códigos de respaldo»: diez códigos. **Guárdalos en un lugar seguro**, fuera del
   teléfono (en tu administrador de contraseñas, por ejemplo): no se vuelven a mostrar. Cada uno te deja entrar una
   vez si pierdes el teléfono. Marca «Ya los guardé en un lugar seguro» y presiona **Entrar al panel**.
5. **Debes ver** la pantalla **Inicio**: las sucursales por estado (la de prueba, «Centro», en verde, «Al día») y
   la marca «Entorno: test».
6. Abre **Más › Bitácora del panel**. **Debes ver** tu entrada, «Segundo factor activado» y «Contraseña
   correcta», con **tu dirección IP pública** (la de tu casa u oficina, no `127.0.0.1`), y antes «Usuario del panel
   creado (terminal)», con tu usuario del VPS.

Si en la bitácora todas las entradas dicen `127.0.0.1`, falta `ADELCLOUD_TRUSTED_PROXIES=127.0.0.1` en
`config.env` (anexo B).

Las reglas del acceso, por si las necesitas: la sesión se cierra sola tras **12 horas sin uso**; **cinco intentos
fallidos en 15 minutos** (de contraseña o de código) bloquean ese usuario y esa dirección durante 15 minutos, y
dejan una alerta; **si pierdes el teléfono y los códigos**, en el VPS:
`sudo adelcloud-test admin panel-2fa-restablecer`, y el panel te pide activar el segundo factor otra vez.

### 16.10 Comprobar la conexión automática con el simulador

Con la carpeta del simulador del paso 12 (`$HOME/adelcloud-sim-prueba`), que está vinculada a «Centro» con una
clave. Para probar la conexión automática con su misma licencia, se desvincula desde el panel y se vuelve a
conectar sin clave. **Por el camino se prueba también el candado:** desvincular desde la nube apaga la conexión
automática de esa sucursal.

**En la Mac**, desde la raíz del repositorio, primero solo consulta:

```bash
go build -o dist/pos-simulator ./tools/pos-simulator
SIM="$HOME/adelcloud-sim-prueba"
dist/pos-simulator vincular-auto --carpeta "$SIM" --url https://cloud.sicrat.com --solo-consultar
```

**Debes ver**, al final:

```
Esta instalación ya está vinculada con la sucursal «Centro» de la cuenta «Restaurante de prueba»: vincular conserva la vinculación.
Solo se consultó: no se vinculó. …
```

**En el panel:** Cuentas › Sucursales › **Centro** › **Desvincular**. Para confirmar, escribe `Centro`. **Debes
ver** que la sección «Conectar una computadora» dice «Conexión automática apagada».

**En la Mac**, consulta otra vez:

```bash
dist/pos-simulator vincular-auto --carpeta "$SIM" --url https://cloud.sicrat.com --solo-consultar
```

**Debes ver:**

```
La nube no puede vincular en automático (auto_link_disabled): Esta sucursal no admite la conexión automática. Pide una clave de conexión.
Error: no se vinculó en automático (auto_link_disabled).
…
```

**En el panel:** en la misma sucursal, enciende **Conexión automática**.

**En la Mac**, ahora sí, vincula sin clave y sube los datos (la vinculación es nueva, así que la carga inicial
empieza otra vez):

```bash
dist/pos-simulator vincular-auto --carpeta "$SIM" --url https://cloud.sicrat.com
dist/pos-simulator historial --carpeta "$SIM"
dist/pos-simulator operar --carpeta "$SIM" --cuentas 3
dist/pos-simulator estado --carpeta "$SIM"
```

**Debes ver**:

- de `vincular-auto`: `La nube encontró la sucursal «Centro» de la cuenta «Restaurante de prueba».`, el aviso, y
  `Instalación vinculada con la sucursal «Centro» de la cuenta «Restaurante de prueba».`;
- de `historial`: `Carga inicial completa: …` y `El corte de control posterior a la carga inicial cuadra: …`;
- de `operar`: un lote `live` con `en cuarentena 0`;
- de `estado`: `Vinculada:          sí, con la sucursal «Centro» …`, `Función cloud:      activa (active)`,
  `Carga inicial:      completa, …` y `En cuarentena:      0 registros`.

**En el panel**, **Alertas** muestra «Se vinculó una instalación a la sucursal» para «Centro»; en su **Detalle**,
`"method": "auto"`. Y en Centro, «Computadora vinculada» trae el `server_id` del simulador.

Con esto el VPS queda en la `1.1.0-rc.1`, con el panel.

### 16.11 Volver atrás

**Regresar solo el programa (lo normal).** La `1.0.0` funciona con la base ya migrada: la `0003` solo agrega
tablas y una columna con valor por omisión (se comprobó en la Mac: la API `1.0.0` sobre una base con la `0003`
recibe lotes, cuadra cortes, hace la limpieza y lista alertas). No se pierde nada de lo recibido.

**En el VPS:**

```bash
sudo systemctl disable --now adelcloud-test-panel.service
sudo rm /etc/nginx/sites-enabled/cloud-admin.sicrat.com
sudo nginx -t && sudo systemctl reload nginx
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 /srv/adelpos-cloud/test/bin/adelcloud.anterior /srv/adelpos-cloud/test/bin/adelcloud
sudo systemctl start adelcloud-test-api.service
adelcloud-test version
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver** el `syntax is ok` de Nginx, `adelcloud 1.0.0` y `{"status":"ok","environment":"test"}`.

Lo que queda y no estorba: las tablas del panel (sin usarse), la unidad del panel (deshabilitada), el sitio en
`sites-available` y el certificado. Para volver a la `1.1.0-rc.1`, se instala otra vez el programa (16.3, y
`migrate` dirá que la base ya estaba al día) y se repiten 16.4 y el enlace de 16.5.

**Regresar también la base** solo si algo la dañó: primero la base, al respaldo de 16.3 (paso 11.4, poniendo en
`ULTIMO` ese respaldo), y después el programa, con los comandos de arriba. Se pierde lo que la nube recibió entre
la actualización y el regreso; los puntos de venta lo vuelven a subir (paso 11.4).

---

## 17. Actualizar de 1.1.0-rc.2 a 1.1.0

Para el VPS que ya tiene la `1.1.0-rc.2` (o la `1.1.0-rc.1`: entre las dos no cambió la base ni `deploy/`), con
el panel puesto (el paso 16). Es el paso 13.1 con una migración y una comprobación corta.

Qué trae la `1.1.0`: el contrato definitivo `1.1.0` con AD-EL POS, con las seis correcciones de su revisión de la
candidata. Para el VPS, en concreto:

- **la consulta de conexión automática** dice a qué sucursal se conectaría la computadora que pide entrar en lugar
  de otra, y si ya pidió el cambio;
- **una sucursal suspendida** (ella o su cuenta) responde `account_suspended` en la conexión automática, en lugar
  de `branch_not_ready`;
- **el panel** muestra, en cada solicitud de cambio de computadora, la revisión de la licencia que presentó, su
  `activation_id` y la dirección IP desde donde la pidió. La dirección IP también queda en la bitácora y en el
  detalle de la alerta `link_replacement_requested` («Otra computadora con la licencia de la sucursal pide
  conectarse»).

Qué cambia en el VPS:

| Qué | Cómo |
| --- | --- |
| El programa | Pasa a la `1.1.0` (17.1). Trae el panel nuevo dentro |
| La base | La migración `0004` (17.1) |

No cambian:

- **los archivos de `deploy/`:** ninguno cambió. No hay que copiar la carpeta otra vez ni volver a instalar el
  guion del respaldo, las unidades de systemd ni la configuración de Nginx;
- la configuración (`config.env` y `owner.env`): **no hay variables nuevas**;
- las llaves de licencias, los certificados, el registro DNS y el usuario del panel.

### 17.1 Actualizar el programa y migrar

**En la Mac**, desde la raíz del repositorio, ya con la versión `1.1.0` (la etiqueta `v1.1.0`). Compila para el
procesador del VPS y copia, como en los pasos 5.1 y 5.2. Si el procesador era `x86_64` (si era `aarch64`, con
`GOARCH=arm64`):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
shasum -a 256 dist/adelcloud-linux
scp dist/adelcloud-linux USUARIO@IP_DEL_VPS:adelcloud-nuevo
```

**Debes ver** la huella SHA-256 del programa. **Apúntala.**

**En el VPS.** Compara la huella y haz un respaldo:

```bash
sha256sum ~/adelcloud-nuevo
sudo systemctl start adelcloud-test-backup.service
sudo journalctl -u adelcloud-test-backup.service -n 4 --no-pager
```

**Debes ver** la misma huella que en la Mac, letra por letra, y `Respaldo terminado`. **Si no ves `Respaldo
terminado`, detente aquí** (anexo B). **Apunta el nombre de ese respaldo**: es al que se regresaría en 17.3.

Guarda el programa actual, instala el nuevo, migra y reinicia la API y el panel:

```bash
sudo cp -p /srv/adelpos-cloud/test/bin/adelcloud /srv/adelpos-cloud/test/bin/adelcloud.anterior
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 ~/adelcloud-nuevo /srv/adelpos-cloud/test/bin/adelcloud
rm ~/adelcloud-nuevo
adelcloud-test version
sudo adelcloud-test migrate
sudo systemctl start adelcloud-test-api.service
sudo systemctl restart adelcloud-test-panel.service
sleep 2
systemctl is-active adelcloud-test-api.service adelcloud-test-panel.service
curl -s https://cloud.sicrat.com/api/health; echo
curl -s https://cloud-admin.sicrat.com/api/health; echo
sudo journalctl -u adelcloud-test-panel.service -n 1 --no-pager -o cat
```

**Debes ver**, en ese orden:

```
adelcloud 1.1.0
Migraciones aplicadas: 1
  0004_datos_de_las_solicitudes_de_reemplazo.sql
Permisos dados al usuario de la aplicación: adelcloud_test_app
active
active
{"status":"ok","environment":"test"}
{"service":"panel","status":"ok"}
time=… level=INFO msg="panel de ADEL POS Cloud escuchando" version=1.1.0 address=127.0.0.1:8711 environment=test timezone=America/Monterrey license_keys=…
```

Qué hace la migración `0004`: le agrega a la tabla de las solicitudes de cambio de computadora tres columnas
vacías, la revisión de la licencia, el `activation_id` y la dirección IP. Las solicitudes que ya existían se quedan
sin esos datos, y el panel dice «sin dato». No borra ni cambia ningún registro de los restaurantes. Tarda menos de
un segundo.

**Si `migrate` aplica también la `0003`**, el VPS no tenía la `1.1.0-rc.1` ni la `1.1.0-rc.2`: detente y haz el
paso 16 desde 16.1 (con este programa).

### 17.2 Comprobar

**En el navegador**, abre `https://cloud-admin.sicrat.com` y entra. Si ves el panel anterior, recarga la página.

1. **Más › Versión** dice «adelcloud 1.1.0» y, en «Contrato con AD-EL POS», `1.1.0`.
2. **Inicio** muestra «Centro» como antes de actualizar.
3. Si alguna sucursal tiene una solicitud de cambio de computadora pendiente o aprobada, en su pantalla la
   solicitud trae «Licencia presentada», «Activación» y «Dirección IP»: en las que ya existían, «sin dato».

**En la Mac**, desde la raíz del repositorio, con la carpeta del simulador que ya está vinculada
(`$HOME/adelcloud-sim-prueba`):

```bash
go build -o dist/pos-simulator ./tools/pos-simulator
SIM="$HOME/adelcloud-sim-prueba"
dist/pos-simulator vincular-auto --carpeta "$SIM" --url https://cloud.sicrat.com --solo-consultar
dist/pos-simulator operar --carpeta "$SIM" --cuentas 3
dist/pos-simulator corte-control --carpeta "$SIM"
dist/pos-simulator estado --carpeta "$SIM"
```

**Debes ver**, en ese orden:

- de `vincular-auto`: `Esta instalación ya está vinculada con la sucursal «Centro» de la cuenta «Restaurante de
  prueba»: vincular conserva la vinculación.` y `Solo se consultó: no se vinculó. …`;
- de `operar`: un lote `live` con `en cuarentena 0`;
- de `corte-control`: `El corte de control cuadra: la nube tiene lo mismo que esta base.`;
- de `estado`: `Vinculada:          sí, con la sucursal «Centro» …`, `Función cloud:      activa (active)`,
  `Carga inicial:      completa, …` y `En cuarentena:      0 registros`.

**En el VPS:**

```bash
sudo adelcloud-test admin alertas
```

**Debes ver** las mismas alertas que había antes de actualizar: **ninguna nueva**, y ninguna de tipo
`control_mismatch` ni `record_quarantined`.

Con esto el VPS queda en la `1.1.0`.

### 17.3 Volver atrás

**Regresar solo el programa (lo normal).** La `1.1.0-rc.2` funciona con la base ya migrada: la `0004` solo agrega
tres columnas que aceptan vacío, y el programa anterior nombra cada columna que lee y que escribe (se comprobó en
la Mac: todas las pruebas de integración de la `1.1.0-rc.2` pasan sobre una base con la `0004`). No se pierde nada
de lo recibido. Las solicitudes de cambio de computadora que lleguen mientras tanto se quedan sin esos tres
datos.

**En el VPS:**

```bash
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 /srv/adelpos-cloud/test/bin/adelcloud.anterior /srv/adelpos-cloud/test/bin/adelcloud
sudo systemctl start adelcloud-test-api.service
sudo systemctl restart adelcloud-test-panel.service
sleep 2
adelcloud-test version
systemctl is-active adelcloud-test-api.service adelcloud-test-panel.service
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver** `adelcloud 1.1.0-rc.2` (o `1.1.0-rc.1`, la que tenías), `active` dos veces y
`{"status":"ok","environment":"test"}`. Para volver a la `1.1.0`, se instala otra vez el programa (17.1), y
`migrate` dirá que la base ya estaba al día.

**Regresar también la base** solo si algo la dañó: primero la base, al respaldo de 17.1 (paso 11.4, poniendo en
`ULTIMO` ese respaldo), y después el programa, con los comandos de arriba. Se pierde lo que la nube recibió entre
la actualización y el regreso; los puntos de venta lo vuelven a subir (paso 11.4).

---

## 18. Actualizar de 1.1.0 a 1.1.1

Para el VPS que ya tiene la `1.1.0` (el paso 17), con el panel puesto. **No hay migración: es solo cambiar el
programa y reiniciar la API y el panel.**

Qué trae la `1.1.1`: el contrato `1.1.1` con AD-EL POS, que solo agrega a la conexión automática el identificador
de la sucursal, para que el punto de venta confirme el destino por él y no por el nombre:

- **la consulta y la vinculación automáticas** responden también el `branch_id` de la sucursal;
- **la vinculación automática** acepta el campo `expected_branch_id`: si la licencia ya es de otra sucursal que la
  que vio la persona, responde `409 branch_mismatch` y no escribe nada.

Un punto de venta que no manda `expected_branch_id` funciona igual que con la `1.1.0`.

Qué cambia en el VPS: **solo el programa**, que pasa a la `1.1.1`. Trae el panel dentro; a la vista solo cambia la
versión.

No cambian:

- **la base:** no hay migración. No ejecutes `migrate` (si lo ejecutas, dirá que la base ya estaba al día);
- **los archivos de `deploy/`:** ninguno cambió. No hay que copiar la carpeta otra vez ni volver a instalar el
  guion del respaldo, las unidades de systemd ni la configuración de Nginx;
- la configuración (`config.env` y `owner.env`): **no hay variables nuevas**;
- las llaves de licencias, los certificados, el registro DNS y el usuario del panel.

### 18.1 Cambiar el programa y reiniciar

**En la Mac**, desde la raíz del repositorio, ya con la versión `1.1.1` (la etiqueta `v1.1.1`). Compila para el
procesador del VPS y copia, como en los pasos 5.1 y 5.2. Si el procesador era `x86_64` (si era `aarch64`, con
`GOARCH=arm64`):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
shasum -a 256 dist/adelcloud-linux
scp dist/adelcloud-linux USUARIO@IP_DEL_VPS:adelcloud-nuevo
```

**Debes ver** la huella SHA-256 del programa. **Apúntala.**

**En el VPS.** Compara la huella y haz un respaldo, como en cada actualización:

```bash
sha256sum ~/adelcloud-nuevo
sudo systemctl start adelcloud-test-backup.service
sudo journalctl -u adelcloud-test-backup.service -n 4 --no-pager
```

**Debes ver** la misma huella que en la Mac, letra por letra, y `Respaldo terminado`. **Si no ves `Respaldo
terminado`, detente aquí** (anexo B).

Guarda el programa actual, instala el nuevo y reinicia la API y el panel:

```bash
sudo cp -p /srv/adelpos-cloud/test/bin/adelcloud /srv/adelpos-cloud/test/bin/adelcloud.anterior
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 ~/adelcloud-nuevo /srv/adelpos-cloud/test/bin/adelcloud
rm ~/adelcloud-nuevo
adelcloud-test version
sudo systemctl start adelcloud-test-api.service
sudo systemctl restart adelcloud-test-panel.service
sleep 2
systemctl is-active adelcloud-test-api.service adelcloud-test-panel.service
curl -s https://cloud.sicrat.com/api/health; echo
curl -s https://cloud-admin.sicrat.com/api/health; echo
sudo journalctl -u adelcloud-test-panel.service -n 1 --no-pager -o cat
```

**Debes ver**, en ese orden:

```
adelcloud 1.1.1
active
active
{"status":"ok","environment":"test"}
{"service":"panel","status":"ok"}
time=… level=INFO msg="panel de ADEL POS Cloud escuchando" version=1.1.1 address=127.0.0.1:8711 environment=test timezone=America/Monterrey license_keys=…
```

### 18.2 Comprobar

**En el navegador**, abre `https://cloud-admin.sicrat.com` y entra. Si ves el panel anterior, recarga la página.

1. **Más › Versión** dice «adelcloud 1.1.1» y, en «Contrato con AD-EL POS», `1.1.1`.
2. **Inicio** muestra «Centro» como antes de actualizar.

**En la Mac**, desde la raíz del repositorio, con la carpeta del simulador que ya está vinculada
(`$HOME/adelcloud-sim-prueba`):

```bash
go build -o dist/pos-simulator ./tools/pos-simulator
SIM="$HOME/adelcloud-sim-prueba"
dist/pos-simulator vincular-auto --carpeta "$SIM" --url https://cloud.sicrat.com --solo-consultar
dist/pos-simulator operar --carpeta "$SIM" --cuentas 3
dist/pos-simulator corte-control --carpeta "$SIM"
```

**Debes ver**, en ese orden:

- de `vincular-auto`: `Esta instalación ya está vinculada con la sucursal «Centro» de la cuenta «Restaurante de
  prueba»: vincular conserva la vinculación.`, después `Identificador de la sucursal (branch_id): …` con el
  identificador de «Centro» (el mismo que aparece al final de la dirección de su pantalla en el panel,
  `…/sucursales/<identificador>`) y
  `Solo se consultó: no se vinculó. …`. Si en lugar del identificador dice `La consulta no trae el identificador
  de la sucursal`, la API sigue con el programa anterior: revisa 18.1;
- de `operar`: un lote `live` con `en cuarentena 0`;
- de `corte-control`: `El corte de control cuadra: la nube tiene lo mismo que esta base.`

**En el VPS:**

```bash
sudo adelcloud-test admin alertas
```

**Debes ver** las mismas alertas que había antes de actualizar: **ninguna nueva**.

Con esto el VPS queda en la `1.1.1`.

### 18.3 Volver atrás

Como no hay migración, **basta con regresar el programa**: la `1.1.0` funciona con la misma base, y no se pierde
nada de lo recibido.

```bash
sudo systemctl stop adelcloud-test-api.service
sudo install -o root -g root -m 0755 /srv/adelpos-cloud/test/bin/adelcloud.anterior /srv/adelpos-cloud/test/bin/adelcloud
sudo systemctl start adelcloud-test-api.service
sudo systemctl restart adelcloud-test-panel.service
sleep 2
adelcloud-test version
systemctl is-active adelcloud-test-api.service adelcloud-test-panel.service
curl -s https://cloud.sicrat.com/api/health; echo
```

**Debes ver** `adelcloud 1.1.0`, `active` dos veces y `{"status":"ok","environment":"test"}`. Para volver a la
`1.1.1`, se instala otra vez el programa (18.1).

---

## Anexo A. El día a día

| Para | Comando (en el VPS) |
| --- | --- |
| Ver si la API está arriba | `systemctl is-active adelcloud-test-api.service` |
| Ver su diario en vivo | `sudo journalctl -u adelcloud-test-api.service -f` |
| Ver solo los errores de hoy | `sudo journalctl -u adelcloud-test-api.service --since today -p warning --no-pager` |
| Reiniciarla | `sudo systemctl restart adelcloud-test-api.service` |
| Ver cuentas, sucursales y su estado | `sudo adelcloud-test admin listar` |
| Ver las alertas sin atender | `sudo adelcloud-test admin alertas` |
| Marcar una alerta como atendida | `sudo adelcloud-test admin alertas --atender EL-ID-DE-LA-ALERTA` |
| Ver los registros en cuarentena de una sucursal | `sudo adelcloud-test admin cuarentena --sucursal EL-ID` |
| Contar los registros de una sucursal, por tipo, y ver los lotes del historial anterior con su estado | `sudo adelcloud-test admin registros --sucursal EL-ID` |
| Todos los comandos de administración | `adelcloud-test admin ayuda` |
| Ver si el panel está arriba | `systemctl is-active adelcloud-test-panel.service` |
| Ver el diario del panel | `sudo journalctl -u adelcloud-test-panel.service -n 50 --no-pager` |
| Reiniciar el panel | `sudo systemctl restart adelcloud-test-panel.service` |
| Cambiar la contraseña del panel (cierra todas sus sesiones) | `sudo adelcloud-test admin panel-contrasena` |
| Restablecer el segundo factor (si se perdieron el teléfono y los códigos) | `sudo adelcloud-test admin panel-2fa-restablecer` |
| Ver cuándo corren la limpieza y el respaldo | `systemctl list-timers 'adelcloud-test-*' --no-pager` |
| Ver los respaldos | `sudo ls -lh /srv/adelpos-cloud/test/backup` |
| Ver el tamaño de la base | `cd /tmp && sudo -u postgres psql -At -c "SELECT pg_size_pretty(pg_database_size('adelcloud_test'))"` |

Cada renglón del diario de la API es una petición: la ruta, el estado, el código de error si lo hubo, cuánto
tardó, la dirección de quien llamó y el `server_id` de la instalación. **Nunca** trae el contenido de los lotes,
las licencias ni las firmas.

Cada comando de `admin` que cambia algo queda en la bitácora de la nube, con el usuario que llamó a `sudo`. Lo
que se hace en el panel queda en esa misma bitácora, como `panel:` y el correo, y además en la bitácora del panel
(**Más › Bitácora del panel**), con la dirección IP y el navegador.

Cada renglón del diario del panel es una petición: la ruta, el estado, el código de error si lo hubo, cuánto tardó
y la dirección de quien llamó. **Nunca** trae contraseñas, códigos ni cookies.

---

## Anexo B. Problemas frecuentes

**La API no arranca.** Mira por qué: `sudo journalctl -u adelcloud-test-api.service -n 20 --no-pager`. systemd lo
vuelve a intentar cada 5 segundos, así que el mensaje se repite.

| El diario dice | Qué pasó | Qué hacer |
| --- | --- | --- |
| `Failed to load environment files` | Falta `config.env` | Paso 4.3 |
| `Configuración inválida: ADELCLOUD_…` | Una variable de `config.env` está mal escrita | Corrígela (`sudo nano /srv/adelpos-cloud/test/shared/config.env`) y reinicia |
| `no se pudo leer el archivo de llaves públicas` | Falta el archivo de llaves, o el usuario del servicio no lo puede leer | Paso 6. Sus permisos: `root:adelcloud-test`, `0640` |
| `el archivo de llaves es del entorno "production" y el servicio es del entorno "test"` | Las llaves son de otro servidor de licencias | Paso 6, con el servidor de pruebas |
| `el archivo de llaves trae llaves de los archivos de prueba` | Se copió el archivo de llaves de una nube local | Paso 6. Esas llaves solo sirven en `localhost` |
| `PostgreSQL no responde` | PostgreSQL está detenido, o la contraseña de `config.env` no es la del usuario | `systemctl status postgresql@18-main`. Si es la contraseña: anexo C |
| `la base no tiene las tablas de ADEL POS Cloud` | Faltan las migraciones | Paso 7 |
| `es dueño de tablas de la nube` o `puede saltarse la seguridad por renglón` | En `ADELCLOUD_DATABASE_URL` está el usuario dueño, o un superusuario | Pon ahí `adelcloud_test_app` (paso 4.3) |
| `no se pudo escuchar en 127.0.0.1:8710` | Otro programa usa el puerto | Paso 1.5 |

**`sudo nginx -t` falla con `[::]:80`.** El VPS no tiene IPv6. Borra el renglón `listen [::]:80;` de
`/etc/nginx/sites-available/cloud.sicrat.com` (o de `cloud-admin.sicrat.com`, si es el panel) y repite
`sudo nginx -t`.

**El panel no arranca.** Mira por qué: `sudo journalctl -u adelcloud-test-panel.service -n 20 --no-pager`. Las
causas de la tabla de la API aplican igual, y además:

| El diario dice | Qué pasó | Qué hacer |
| --- | --- | --- |
| `la base no está lista para el panel (¿faltó «adelcloud migrate» de la 1.1.0?)` | Falta la migración `0003` | `sudo adelcloud-test migrate` (paso 16.3) |
| `ADELCLOUD_PANEL_LISTEN debe ser distinta de ADELCLOUD_LISTEN` | Las dos direcciones son la misma | Quita `ADELCLOUD_PANEL_LISTEN` de `config.env` (vale `127.0.0.1:8711`) |
| `no se pudo escuchar en 127.0.0.1:8711` | Otro programa usa el puerto | `sudo ss -ltnp 'sport = :8711'` dice cuál |

**`https://cloud-admin.sicrat.com` responde `502 Bad Gateway`.** Nginx funciona, pero el panel no: revisa
`systemctl is-active adelcloud-test-panel.service` y su diario.

**El panel dice «La petición no viene del panel.»** El panel compara el encabezado `Origin` del navegador con el
nombre del sitio, que le pasa Nginx. Pasa si el sitio de Nginx no trae `proxy_set_header Host $host;`, o si se
entra con otro nombre. Copia otra vez el archivo del sitio (paso 16.5) y corre de nuevo Certbot (16.6).

**En la bitácora del panel todas las entradas dicen `127.0.0.1`.** Falta `ADELCLOUD_TRUSTED_PROXIES=127.0.0.1` en
`config.env`. Sin eso, además, cinco errores de cualquiera bloquean a todos.

**El panel dice «Demasiados intentos».** Hubo cinco fallos de contraseña o de código en 15 minutos, desde tu
dirección o con tu usuario: espera 15 minutos. Queda una alerta en el panel. Si no fuiste tú, cambia la contraseña
(`sudo adelcloud-test admin panel-contrasena`).

**Perdiste el teléfono y los códigos de respaldo.** `sudo adelcloud-test admin panel-2fa-restablecer`. Al entrar,
el panel te pide activar el segundo factor otra vez.

**`https://cloud.sicrat.com/api/health` responde `502 Bad Gateway`.** Nginx funciona, pero la API no: revisa
`systemctl is-active adelcloud-test-api.service` y su diario.

**Certbot no puede validar el dominio.** El DNS todavía no apunta al VPS (paso 2), o el puerto 80 no está abierto
desde internet.

**Todas las instalaciones reciben `signature_invalid`.** `ADELCLOUD_PUBLIC_HOST` no es el nombre que usan los
puntos de venta. Debe ser exactamente `cloud.sicrat.com`, sin `https://`.

**Todas las instalaciones reciben `rate_limited` a la vez.** Falta `ADELCLOUD_TRUSTED_PROXIES=127.0.0.1` en
`config.env`: sin eso, la nube cree que todas las peticiones vienen de la misma dirección (la de Nginx).

**El simulador dice `license_invalid`, con `environment_mismatch` o `unknown_kid`.** La licencia no es del
servidor de pruebas, o el servidor de licencias estrenó una llave y falta repetir el paso 6.

**El simulador dice `cloud_inactive`.** La licencia no incluye la función `cloud`, o ya venció. Emite otra
revisión en el panel y entrégala: `dist/pos-simulator licencia-importar …` y después
`dist/pos-simulator licencia-entregar --carpeta "$SIM"`.

**El respaldo falla.** `sudo journalctl -u adelcloud-test-backup.service -n 20 --no-pager` dice por qué. Un
respaldo que falla no borra los anteriores.

| El diario dice | Qué pasó | Qué hacer |
| --- | --- | --- |
| `setpriv: setresuid failed: Operation not permitted` | El guion y la unidad son los de la `1.0.0-rc.1`, que cambiaban de usuario | Paso 14.2 |
| `no puede escribir en la carpeta de respaldos` | La carpeta no es del usuario `postgres` | `sudo chown -R postgres:postgres /srv/adelpos-cloud/test/backup` y `sudo chmod 0700 /srv/adelpos-cloud/test/backup` |
| `este guion no corre como root` | Se corrió el guion a mano con `sudo` | Córrelo con `sudo systemctl start adelcloud-test-backup.service` |
| `Failed to set up mount namespacing` o `No such file or directory` al arrancar | No existe la carpeta de respaldos | Paso 4.2 |
| `pg_dump: error: connection to server … failed` | PostgreSQL está detenido | `systemctl status postgresql@18-main` |

**La limpieza o el respaldo no corrieron anoche.** `systemctl list-timers 'adelcloud-test-*' --no-pager` debe
mostrar los dos temporizadores. Si falta alguno: `sudo systemctl enable --now` y su nombre.

---

## Anexo C. Cambiar las contraseñas de la base

Sirve si se perdieron antes de guardarlas (paso 3.5) o si hay que cambiarlas.

**En el VPS:**

```bash
APP_PASS="$(openssl rand -hex 24)"
OWNER_PASS="$(openssl rand -hex 24)"
cd /tmp
sudo -u postgres psql -v ON_ERROR_STOP=1 --quiet <<SQL
SET log_min_error_statement = 'panic';
SET log_statement = 'none';
ALTER ROLE adelcloud_test_owner PASSWORD '${OWNER_PASS}';
ALTER ROLE adelcloud_test_app PASSWORD '${APP_PASS}';
SQL
cd ~
```

**Debes ver:** nada. Después escribe los dos archivos otra vez, con los comandos del paso 4.3 (desde
`sudo tee …/config.env` hasta `unset APP_PASS OWNER_PASS`), y reinicia la API:

```bash
sudo systemctl restart adelcloud-test-api.service
systemctl is-active adelcloud-test-api.service
sudo adelcloud-test admin listar
```

**Debes ver** `active` y el listado de cuentas.

---

## Anexo D. Quitar el entorno de pruebas

Solo si se quiere desinstalar. **Borra la base y los respaldos de la nube de pruebas.** No toca nada más del VPS.

```bash
sudo systemctl disable --now adelcloud-test-api.service adelcloud-test-panel.service adelcloud-test-maintenance.timer adelcloud-test-backup.timer
sudo rm /etc/systemd/system/adelcloud-test-*.service /etc/systemd/system/adelcloud-test-*.timer
sudo systemctl daemon-reload
sudo rm /etc/nginx/sites-enabled/cloud.sicrat.com /etc/nginx/sites-available/cloud.sicrat.com
sudo rm /etc/nginx/sites-enabled/cloud-admin.sicrat.com /etc/nginx/sites-available/cloud-admin.sicrat.com
sudo nginx -t && sudo systemctl reload nginx
sudo certbot delete --cert-name cloud.sicrat.com
sudo certbot delete --cert-name cloud-admin.sicrat.com
cd /tmp
sudo -u postgres dropdb adelcloud_test
sudo -u postgres psql -c "DROP ROLE adelcloud_test_app" -c "DROP ROLE adelcloud_test_owner"
cd ~
sudo rm -r /srv/adelpos-cloud/test
sudo rm /usr/local/bin/adelcloud-test
sudo deluser --system adelcloud-test
```

PostgreSQL 18 se queda instalado. Los registros DNS (`cloud` y `cloud-admin`) se borran en el proveedor.
