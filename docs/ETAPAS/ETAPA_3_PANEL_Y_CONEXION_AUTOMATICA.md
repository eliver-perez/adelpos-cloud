# Etapa 3 — Panel de administración y conexión automática

**Versión que deja esta etapa:** `1.1.0-rc.1` (el programa y el contrato).
**Guarda este archivo en:** `docs/ETAPAS/ETAPA_3_PANEL_Y_CONEXION_AUTOMATICA.md`.

---

## 1. Qué se hace en esta etapa

Dos cosas que van juntas:

1. **El panel de administración** en `https://cloud-admin.sicrat.com`: una aplicación web para el propietario que
   hace todo lo que hoy hace `adelcloud admin` por terminal, y algunas cosas más.
2. **La conexión automática**: un punto de venta cuya licencia trae `cloud`, y cuya sucursal ya está creada en la
   nube con ese `license_id`, se conecta sin clave de conexión. La clave CLD se queda como el camino manual.
   Esto es la versión **1.1.0** del contrato: solo agrega cosas, nada de lo que ya existe cambia.

La parte de AD-EL POS (detectar `cloud`, el botón y las llamadas nuevas) **no** es de esta etapa: la hará AD-EL POS
con la guía de integración que dejes actualizada.

## 2. Antes de empezar

- Sigue `CLAUDE.md`. Reescribe `docs/REANUDAR.md` con el plan de esta etapa antes de tocar código, y actualízalo
  después de cada paso.
- Línea base: compila y pasan todas las pruebas, como dice `docs/REANUDAR.md`, sección 5.
- Reutiliza el paquete `internal/admin` para todo lo que el panel comparte con la terminal. La terminal
  (`adelcloud admin …`) **sigue funcionando igual**: el panel no la reemplaza.
- Anota cada decisión tuya en `docs/DECISIONS.md` (a partir de D-116), con su motivo.

---

## 3. Conexión automática (contrato 1.1.0)

### 3.1 La idea

La licencia que tiene la instalación va firmada por el servidor de licencias y dice su `license_id`, su par
(`server_id` + `installation_public_key`) y si trae `cloud`. Si la instalación firma su petición con su llave y
presenta su licencia, la nube sabe qué instalación es y qué licencia tiene. El propietario ya hizo el amarre al
crear la sucursal con ese `license_id`. Por eso la clave no hace falta en el caso normal.

### 3.2 Dos rutas nuevas

Las dos van **sin** encabezados de firma, con la prueba en el cuerpo, igual que `POST /api/v1/links` (contrato,
sección 5). Usan un desafío con `purpose: "link"` (sección 4).

**`POST /api/v1/links/auto/check` — consultar, sin vincular.** El punto de venta la llama para saber qué mostrar
en su pantalla «Reportes en línea» antes de que el usuario acepte el aviso. No escribe nada más que consumir el
desafío.

**`POST /api/v1/links/auto` — vincular.** Se llama cuando el usuario ya aceptó el aviso de privacidad en el punto
de venta. El aviso **siempre** lo acepta una persona: la conexión es automática, el consentimiento no.

**Cuerpo de las dos:** los mismos campos que `POST /api/v1/links`, **sin** `link_code`.

**Mensaje firmado:** como el de la sección 5.3 pero **sin el renglón de la clave**, y con su propio prefijo, para
que una firma de una ruta nunca sirva en otra:

- `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` para la consulta;
- `ADELPOS-CLOUD-V1-AUTOLINK` para vincular.

### 3.3 Comprobaciones, en este orden

| # | Qué comprueba | Si falla |
| --- | --- | --- |
| 1 | El formato de los campos | `400 invalid_request` |
| 2 | El desafío (se consume) | `401 challenge_invalid` |
| 3 | La prueba de posesión | `401 signature_invalid` |
| 4 | La licencia es válida para este par, con las reglas de la sección 15 | `422 license_invalid`, con `details.reason` |
| 5 | La función `cloud` está activa (`active` o `grace`). **A diferencia de la vinculación manual, aquí sí se exige** | `403 cloud_inactive`, con el objeto `cloud` |
| 6 | Existe una sucursal con ese `license_id`, y ella y su cuenta están activas | `404 branch_not_ready`: «Tu servicio está contratado; tu cuenta aún se está preparando» |
| 7 | La conexión automática está permitida en esa sucursal (sección 3.5) | `409 auto_link_disabled`: debe usar una clave de conexión |
| 8 | El par no tiene una vinculación activa en otra sucursal | `409 installation_linked_elsewhere` |
| 9 | La sucursal no tiene vinculada **otra** instalación, o el propietario ya aprobó el reemplazo por **este** par (sección 3.4) | `409 replacement_pending_approval` |

- La consulta (`check`) hace las mismas comprobaciones y responde `200` con lo que pasaría: `ready` (con
  `account_name` y `branch_name`), `already_linked` (este mismo par ya está vinculado a esa sucursal), o el error
  que tocaría. Decide tú la forma exacta y déjala en el contrato.
- Si este mismo par ya está vinculado a la sucursal, vincular responde `200` y **conserva** la vinculación, con su
  época y sus secuencias, igual que la sección 5.5.
- Si todo cuadra, vincular hace lo mismo que la sección 5.5 (guardar la licencia, crear la vinculación, bitácora,
  alerta `link_created`) y responde igual que la sección 5.6. La bitácora y la alerta dicen que fue automática.
- Un rechazo cuenta para el límite de intentos fallidos por IP, igual que la vinculación manual.

### 3.4 Reemplazo de computadora: con aprobación

La conexión automática **nunca reemplaza sola** a otra instalación. Si la sucursal ya tiene vinculada otra
instalación:

- la nube responde `409 replacement_pending_approval`, guarda la solicitud (el par nuevo, cuándo, su
  `app_version`) y crea la alerta `link_replacement_requested`, una por par y por sucursal mientras siga pendiente;
- en el panel, el propietario ve la solicitud y puede **aprobarla** o **rechazarla**;
- una aprobación vale para **ese par**, durante **7 días** (configurable). Cuando ese par vuelve a llamar a
  vincular, se hace el reemplazo como en la sección 5.5 (la vinculación anterior se cierra con `replaced`);
- con la clave manual, el reemplazo sigue funcionando como hoy: tener la clave ya es la autorización.

### 3.5 Permitir o no la conexión automática

Cada sucursal tiene **«Conexión automática»**, encendida al crearla.

- **Desvincular desde el panel** (o desde la terminal) la **apaga**, porque si el propietario desconectó una
  computadora, esa computadora no debe poder volver a entrar sola. Al desvincular, el panel lo dice y deja
  volver a encenderla.
- Cuando la instalación se desvincula a sí misma (`POST /api/v1/unlink`, motivo `by_installation`) **no** se
  apaga: en ese caso el usuario del punto de venta decidió, y para volver tendrá que aceptar el aviso otra vez.

### 3.6 Lo que hay que dejar

- Contrato: sección nueva de conexión automática, los códigos nuevos en la sección 7, la sección 17 con la versión
  `1.1.0-rc.1`, y `contracts/v1/CAMBIOS.md`. `openapi.yaml`, esquemas, la referencia en Go y vectores de prueba de
  los mensajes firmados nuevos con las instalaciones de prueba `a` y `b`, como los que ya hay.
- `docs/INTEGRACION_ADEL_POS.md`: qué hace el punto de venta, paso a paso. Cuándo llama a la consulta (al detectar
  `cloud` en su licencia y al abrir la pantalla), qué muestra con cada respuesta, el botón con el aviso, y cuándo
  ofrece la clave manual (en `branch_not_ready`, `auto_link_disabled`, `replacement_pending_approval` y cualquier
  otro error). Con los textos sugeridos para la pantalla.
- El simulador (`tools/pos-simulator`) aprende a vincularse en automático, para la prueba de punta a punta.
- Migración nueva para lo que haga falta (la bandera de la sucursal, las solicitudes de reemplazo).

---

## 4. El panel de administración

### 4.1 Cómo se sirve

- **Otra dirección local**, por ejemplo `127.0.0.1:8711`, distinta de la API pública. Nginx manda
  `cloud-admin.sicrat.com` solo a esa dirección. **Ninguna ruta del panel existe en `cloud.sicrat.com`**, y
  ninguna ruta de la API pública existe en `cloud-admin.sicrat.com`.
- Puede ser el mismo programa (`adelcloud`) con un servicio o un escucha aparte; decide tú y anótalo.
- El frontend es **React con TypeScript, con Vite** y `minify: false`, en una carpeta propia (por ejemplo
  `web/admin/`). Se compila en la Mac. **El VPS no debe necesitar Node**: lo compilado va dentro del programa o se
  copia como archivos; decide tú y anótalo.
- La API del panel es JSON, para el frontend, con usuario de base `app` y las mismas reglas de seguridad por
  renglón que ya existen (el panel es el administrador, decide tú cómo se aplica y anótalo).

### 4.2 Quién entra

**Solo el propietario.** Un solo usuario administrador; no hay roles en esta etapa.

- Se crea desde la terminal: `adelcloud admin panel-usuario-crear --correo …`. La contraseña se escribe en la
  terminal sin que se vea (mínimo 12 caracteres). Se guarda con **argon2id**.
- `adelcloud admin panel-contrasena` la cambia, y `adelcloud admin panel-2fa-restablecer` borra el segundo factor
  y los dispositivos recordados (para cuando pierde el teléfono y los códigos). Las dos, solo desde la terminal.

### 4.3 Seguridad del acceso

- **Segundo factor obligatorio, TOTP** (RFC 6238, 6 dígitos, 30 s, con tolerancia de un paso). La primera vez que
  entra, el panel le muestra el código QR para su aplicación de autenticación y no lo deja pasar hasta confirmarlo.
  Un código ya usado no se acepta otra vez dentro de su ventana.
- **10 códigos de respaldo**, de un solo uso, que se muestran una sola vez y se guardan solo como hash. Se pueden
  regenerar desde el panel.
- **«Recordar este dispositivo 30 días»**: una casilla al poner el código. Con ella, durante 30 días ese navegador
  solo pide la contraseña. Se guarda en el servidor (con hash del token), y en el panel hay una lista de
  dispositivos recordados (navegador, último uso, IP) con un botón para quitar cada uno o todos.
- **La sesión** vence a las 12 horas sin uso. Al vencer, pide la contraseña (y el código, si el dispositivo no está
  recordado). Botón para cerrar sesión. Cambiar la contraseña o restablecer el 2FA cierra todas las sesiones y
  olvida todos los dispositivos.
- Cookies `HttpOnly`, `Secure`, `SameSite=Strict`, y protección contra CSRF en todo lo que cambia algo.
- **Límite de intentos:** tras 5 fallos (de contraseña o de código) en 15 minutos, por IP y por usuario, espera
  de 15 minutos. Los fallos y los bloqueos quedan en la bitácora y crean una alerta.
- **Sin restricción por IP**: el propietario no tiene IP fija.
- Encabezados de seguridad (CSP estricta sin `unsafe-inline` para scripts, `X-Frame-Options: DENY`,
  `Referrer-Policy`, HSTS ya lo pone Nginx). El panel no se indexa (`noindex` y `robots.txt`).
- Todo lo que el propietario hace en el panel queda en la bitácora con su IP, como lo que hace la terminal.

### 4.4 Lo que hace el panel

**Inicio.** Tarjetas con números que llevan a su lista: sucursales al día, sin contacto, esperando conexión, con
problema; alertas sin atender; registros en cuarentena; solicitudes de reemplazo pendientes.

**Cuentas.** Lista con búsqueda. Crear, suspender y reactivar. El detalle de una cuenta muestra sus sucursales.

**Sucursales.** Crear (con su nombre y el `license_id`, escrito a mano), cambiar su licencia, y su detalle:

- su estado (tabla de abajo) y el de la función `cloud`, con sus fechas;
- la instalación vinculada (desde cuándo, versión de AD-EL POS, último contacto, último lote, diferencia de hora);
- el avance del historial y los lotes del historial anterior;
- el conteo de registros por tipo (lo mismo que `admin registros`) y la cuarentena (lo mismo que
  `admin cuarentena`);
- «Conexión automática»: encendida o apagada, con su interruptor;
- **generar clave de conexión** (se muestra una vez, con botón para copiarla y su vencimiento);
- **desvincular**;
- la solicitud de reemplazo pendiente, si hay, con **aprobar** y **rechazar**.

| Estado | Cuándo |
| --- | --- |
| Suspendida | La sucursal o su cuenta están suspendidas |
| Esperando conexión | No tiene ninguna instalación vinculada |
| Con problema | `cloud` inactiva, registros en cuarentena, un `control_mismatch` sin atender o un reemplazo pendiente |
| Sin contacto | Su última comunicación fue hace más de 24 horas (configurable) |
| Al día | Todo lo demás |

Si una sucursal cumple varios, se muestra el primero de la tabla.

**Alertas.** Lista con filtros (sin atender / todas, por tipo, por sucursal) y el botón **atender** (lo mismo que
la terminal).

**Más.** Seguridad (cambiar contraseña, códigos de respaldo, dispositivos recordados), la bitácora del panel y la
versión del programa.

**Acciones peligrosas** (suspender cuenta, desvincular, aprobar reemplazo, cambiar la licencia de una sucursal
vinculada): confirmación donde se escribe el nombre de la sucursal o de la cuenta.

### 4.5 Aspecto

Propio, **distinto del panel de licencias**, y **pensado primero para el teléfono**:

- En el teléfono, barra de navegación abajo con Inicio, Cuentas, Alertas y Más. En la computadora se vuelve un menú
  lateral.
- En el teléfono las listas son tarjetas, sin desplazamiento de lado. En la computadora son tablas.
- Estados con color **y** texto, nunca solo color: verde «Al día», ámbar «Sin contacto», gris «Esperando
  conexión», rojo «Con problema», gris oscuro «Suspendida».
- Base gris muy clara, acento azul petróleo, logo de AD-EL POS arriba (usa un marcador de texto si no tienes el
  archivo del logo y dilo en el informe). Modo oscuro automático según el sistema.
- Botones y campos de tamaño cómodo para el dedo (44 px de alto como mínimo). Fuente del sistema.
- Las horas del panel se muestran en la zona `America/Monterrey` (configurable), diciendo la zona. Cuando una
  pantalla muestre datos de un restaurante, en la zona de ese restaurante.

Código legible, como dice `CLAUDE.md`: componentes con su indentación, nada en una sola línea, comentarios en
español. Sin librerías de componentes grandes; CSS propio.

---

## 5. Instalación en el VPS

Las cosas del VPS las hace el propietario. Agrega a `docs/DEPLOY_TEST_UBUNTU_24_04.md` el paso **16, «Actualizar
de 1.0.0 a 1.1.0-rc.1 y poner el panel»**, con el mismo estilo de los pasos 14 y 15 (cada comando con lo que debe
ver):

- el registro DNS de `cloud-admin.sicrat.com` (lo pone el propietario en su proveedor);
- la configuración nueva, el servicio o el escucha del panel, el sitio de Nginx y el certificado;
- la migración y el cambio de programa;
- crear el usuario del panel y entrar por primera vez (activar el 2FA y guardar los códigos);
- comprobar que `cloud.sicrat.com` no responde ninguna ruta del panel, y que el simulador se conecta en automático;
- cómo volver atrás.

Actualiza también «Qué queda instalado», los anexos que cambien y `docs/SECURITY.md` (el panel: acceso, 2FA,
sesiones, límites; la conexión automática: por qué es segura y sus dos candados).

---

## 6. Pruebas

Además de que todo lo anterior siga pasando:

- **Conexión automática:** cada fila de la tabla 3.3, el `check` en cada caso, el reemplazo (sin aprobación,
  aprobado, rechazado, aprobación vencida, aprobación de otro par), la bandera apagada al desvincular desde el panel
  y no apagada con `by_installation`, que una firma de `check` no sirva para vincular ni al revés, y los vectores.
- **Panel, del lado del servidor:** contraseña, TOTP (código repetido, fuera de ventana), códigos de respaldo de un
  solo uso, dispositivo recordado (vence a los 30 días, se puede quitar), sesión que vence, límite de intentos,
  CSRF, que sin sesión nada responde, que el escucha público no tiene rutas del panel y que cada acción queda en la
  bitácora.
- **Panel, del lado del navegador:** que compila sin errores de TypeScript y que las pantallas principales se ven
  bien a 375 px y a 1280 px de ancho (revísalo tú con capturas).
- **Punta a punta:** `scripts/e2e-local.sh` con una sucursal creada desde la API del panel y el simulador
  conectándose en automático.

---

## 7. Entrega

En `AVANCE.md`, una sección para esta etapa con lo que hiciste, el resultado de cada comprobación y:

- **Lo que le toca al propietario:** el commit y la etiqueta `v1.1.0-rc.1` (con el mensaje de commit listo), el
  registro DNS y el paso 16 del VPS. **No hagas commit, etiqueta ni push.**
- **El mensaje para AD-EL POS**, listo para pegar: qué cambió en el contrato `1.1.0-rc.1`, dónde está en la guía
  de integración y qué tiene que hacer en su etapa N3. Sin repetir el contrato: que lo lea en el repositorio.
- El SHA-256 del contrato.
