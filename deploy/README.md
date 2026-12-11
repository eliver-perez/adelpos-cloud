# Archivos de instalación de ADEL POS Cloud

Lo que se copia al VPS para instalar el entorno `test` (`cloud.sicrat.com`, y su panel de administración en
`cloud-admin.sicrat.com`). **La guía, paso a paso, es
[`docs/DEPLOY_TEST_UBUNTU_24_04.md`](../docs/DEPLOY_TEST_UBUNTU_24_04.md).** Esta carpeta solo trae los archivos
que la guía instala.

Aquí no hay ningún secreto: los archivos de `config/` son ejemplos, sin contraseñas.

## Qué hay aquí

| Archivo | Dónde queda en el VPS | Paso de la guía |
| --- | --- | --- |
| [`config/test.env.example`](config/test.env.example) | `/srv/adelpos-cloud/test/shared/config.env` (root, `0600`). Documenta todas las variables | 4 |
| [`config/test.owner.env.example`](config/test.owner.env.example) | `/srv/adelpos-cloud/test/shared/owner.env` (root, `0600`). La conexión del usuario dueño de la base | 4 |
| [`postgresql/adelcloud.conf`](postgresql/adelcloud.conf) | `/etc/postgresql/18/main/conf.d/adelcloud.conf` | 3 |
| [`scripts/adelcloud-test`](scripts/adelcloud-test) | `/usr/local/bin/adelcloud-test`. Corre un comando de `adelcloud` con la configuración del entorno: `sudo adelcloud-test admin listar` | 5 y 16.2 |
| [`scripts/adelcloud-test-backup`](scripts/adelcloud-test-backup) | `/srv/adelpos-cloud/test/bin/adelcloud-test-backup`. El respaldo diario; corre como el usuario `postgres` | 5 y 11 |
| [`systemd/adelcloud-test-api.service`](systemd/adelcloud-test-api.service) | `/etc/systemd/system/`. La API | 8 |
| [`systemd/adelcloud-test-panel.service`](systemd/adelcloud-test-panel.service) | `/etc/systemd/system/`. El panel de administración, en `127.0.0.1:8711` | 16.4 |
| [`systemd/adelcloud-test-maintenance.service`](systemd/adelcloud-test-maintenance.service) y [`.timer`](systemd/adelcloud-test-maintenance.timer) | `/etc/systemd/system/`. La limpieza diaria | 8 |
| [`systemd/adelcloud-test-backup.service`](systemd/adelcloud-test-backup.service) y [`.timer`](systemd/adelcloud-test-backup.timer) | `/etc/systemd/system/`. El respaldo diario, en `/srv/adelpos-cloud/test/backup` (`postgres:postgres`, `0700`) | 11 |
| [`nginx/cloud.sicrat.com.conf`](nginx/cloud.sicrat.com.conf) | `/etc/nginx/sites-available/cloud.sicrat.com` | 9 |
| [`nginx/cloud-admin.sicrat.com.conf`](nginx/cloud-admin.sicrat.com.conf) | `/etc/nginx/sites-available/cloud-admin.sicrat.com`. Todo va al panel | 16.5 |
| [`nginx/index.html`](nginx/index.html) | `/srv/adelpos-cloud/test/www/index.html`. La página de inicio | 9 |

El programa (`adelcloud`) no está aquí: se compila en la Mac y se copia al VPS (paso 5 de la guía). Trae dentro
las pantallas del panel, ya compiladas (`web/admin/dist/`): el VPS no necesita Node.

## Cómo se probaron

Estos archivos se escribieron sin acceso al VPS. Lo que se pudo comprobar en una Mac, el 3 de diciembre de 2026
(el respaldo, otra vez el 4 de diciembre, con el guion que ya no cambia de usuario):

| Archivo | Cómo se probó |
| --- | --- |
| `postgresql/adelcloud.conf` | Con un clúster temporal de PostgreSQL 18.6: arranca y aplica los once ajustes sin errores |
| `nginx/cloud.sicrat.com.conf` e `index.html` | Con Nginx de Homebrew, cambiando solo puertos y rutas: la página, la API, las firmas, los lotes con gzip y los límites de tamaño, con el simulador pasando por Nginx |
| `scripts/adelcloud-test-backup` | Contra el clúster local, con su superusuario: respalda, comprueba, borra los viejos, y no borra nada ni deja archivos a medias si falla; se niega a correr como `root` y avisa si no puede escribir en la carpeta. El respaldo se restauró en otra base y trae los mismos renglones y las mismas políticas |
| `config/*.example` | La nube arranca y se administra con los dos archivos por separado (`--config`, dos veces) |
| El SQL del paso 3 de la guía | En el clúster local, con otros nombres: usuarios, base, migración, API y simulador |
| `scripts/adelcloud-test` | Con una copia que apunta a una carpeta temporal: pasa los dos archivos, pide `sudo`, se niega a arrancar la API y avisa si falta un archivo. El 11 de diciembre de 2026, su sintaxis (`bash -n`) y que se niega a arrancar el panel |
| `nginx/cloud-admin.sicrat.com.conf` | El 11 de diciembre de 2026, con Nginx de Homebrew junto con el sitio de la API, cambiando solo puertos, rutas y `Host $host` por `Host $http_host` (en la Mac el puerto no es el 443): el panel responde sus pantallas, su `robots.txt` y sus encabezados (CSP, `X-Frame-Options`, `X-Robots-Tag`, HSTS); responde 404 a `/api/v1/…`; el sitio de la API responde 404 a `/api/admin/…`, a `/robots.txt` y a `/assets/…`; un `POST` desde otro origen recibe `403 csrf_failed` y uno de 200 KiB, `413`; y se entra al panel con contraseña y segundo factor pasando por Nginx |
| `systemd/*` | **No se pudieron ejecutar**: systemd no existe en macOS. La del panel es la de la API con otro comando (`panel`), otro tope de memoria y menos archivos abiertos. Se revisaron a mano, opción por opción. En el VPS la API quedó funcionando; el respaldo falló al cambiar de usuario, y por eso ahora corre directamente como `postgres` (D-104). Ese cambio falta comprobarlo en el VPS: lo hace el paso 14 de la guía |

Por eso la guía tiene un «Debes ver» después de cada comando: si un paso no muestra lo que dice, hay que detenerse
ahí.

## Para producción

Estos archivos son del entorno `test`. El de producción (otra máquina, otra base, otras llaves, otro dominio) se
define en una etapa posterior. Lo que cambiaría: los nombres (`adelcloud-test` → `adelcloud-prod`), las rutas
(`/srv/adelpos-cloud/test` → `/srv/adelpos-cloud/production`), `ADELCLOUD_ENVIRONMENT=production`, el archivo de
llaves del servidor de licencias de producción, y la copia de los respaldos fuera del VPS.
