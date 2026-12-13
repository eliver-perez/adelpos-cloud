# Guía de integración para AD-EL POS

Para quien va a programar, dentro de AD-EL POS, la conexión con ADEL POS Cloud.

**Esta guía no sustituye al contrato.** Las reglas exactas (formatos, mensajes firmados, códigos, límites) están
en [`contracts/v1/CONTRATO_NUBE_ADEL_POS.md`](../contracts/v1/CONTRATO_NUBE_ADEL_POS.md). Aquí, «sección N» a
secas es una sección **del contrato**; las de esta guía se citan como «sección N de esta guía» o por su número con
punto («4.2»). Esta guía dice **cómo cumplir el contrato dentro de AD-EL POS**, con sus nombres reales, que salen
de tres documentos:

- [`docs/referencia/MODELO_DATOS_PARA_NUBE.md`](referencia/MODELO_DATOS_PARA_NUBE.md): el modelo de datos de
  AD-EL POS. Se cita como «MODELO §N».
- [`docs/referencia/RESPUESTAS_CONTRATO_NUBE.md`](referencia/RESPUESTAS_CONTRATO_NUBE.md): la revisión que
  AD-EL POS hizo de la candidata 1 contra su código (`main`, esquema 32), con sus pruebas y sus mediciones. Se cita
  como «RESPUESTAS §N».
- [`docs/referencia/RESPUESTA_CONTRATO_NUBE_RC2.md`](referencia/RESPUESTA_CONTRATO_NUBE_RC2.md): la revisión que
  hizo de la candidata 2, con sus dos correcciones y su decisión sobre cada sugerencia de esta guía. Se cita como
  «RESPUESTA RC2 §N».
- [`docs/referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md`](referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md): la
  revisión que hizo de la candidata `1.1.0-rc.1` (la conexión automática), con sus seis correcciones y sus
  respuestas a las preguntas de esta guía. Se cita como «RESPUESTA 1.1 §N».

**Qué se le entrega a AD-EL POS:** la carpeta [`contracts/v1/`](../contracts/v1/README.md) completa, que se copia
sin cambios. Trae el contrato, `openapi.yaml`, los esquemas, los vectores de prueba y una implementación de
referencia en Go, con un cliente que ya hace todo el recorrido.

**El contrato es la versión `1.1.1`:** la `1.0.0` más la **conexión automática** (sección 1 bis de esta guía), que
solo agrega y es opcional, con el identificador de la sucursal que pidió AD-EL POS en la `1.1.1` (16.5). AD-EL POS
revisó las dos candidatas de la `1.0.0` y la candidata de la `1.1.0` contra su código, y esta guía ya trae lo que
salió de ahí. Lo más importante: **la tabla de salida no usa ningún candado** (4.2) y, en la carga inicial,
**las tablas que cambian se leen por su llave primaria** (sección 5 de esta guía). La sección 16 de esta guía dice
cómo quedó cada punto y qué falta por comprobar al programar. El resumen de lo que cambió de una candidata a otra,
de la candidata 2 a la `1.0.0`, de la `1.0.0` a la `1.1.0-rc.1`, de ahí a la `1.1.0` y a la `1.1.1`, está en
[`contracts/v1/CAMBIOS.md`](../contracts/v1/CAMBIOS.md).

Donde esta guía agregó un cuidado que no venía de las respuestas de AD-EL POS, lo marca como **«Sugerencia de la
nube»**. Era de AD-EL POS decidir si lo tomaba, y ya decidió sobre las seis (RESPUESTA RC2 §4): cada una trae
debajo su **«Decisión de AD-EL POS»**.

---

## 0. El recorrido, en corto

1. El dueño pega una **clave de conexión** en la pantalla «Reportes en línea». AD-EL POS comprueba que la nube sea
   de su entorno y se **vincula**: prueba que tiene su llave y entrega su licencia. Si su licencia trae la función
   `cloud` y el propietario ya creó la sucursal en la nube, no hace falta la clave: el dueño acepta el aviso y se
   vincula con la **conexión automática** (sección 1 bis de esta guía).
2. Cada cambio en una tabla del contrato deja, en su misma transacción, un renglón pequeño en una **tabla de
   salida**: qué registro cambió, sin su contenido.
3. En segundo plano, el servidor principal lee lo nuevo de esa tabla, arma **lotes** con esos registros, los
   **firma** y los envía en orden (el flujo `live`).
4. Lo que ya existía al vincularse viaja aparte y **por partes**, como **carga inicial** (el flujo `history`).
5. La nube responde a cada lote. AD-EL POS **nunca borra un lote hasta recibir `200`**.
6. Una vez al día manda un **corte de control**, y la nube comprueba que tiene lo mismo.

Nada de esto detiene ni hace más lenta una venta: dentro de la venta solo se inserta ese renglón pequeño, sin
candados (RESPUESTAS §3.11).

---

## 1. La pantalla «Reportes en línea»

Está en Configuración › Reportes en línea. Es el nombre que AD-EL POS ya usa para la función desde su etapa L2.

### 1.1 Lo que captura el usuario

| Campo | Regla |
| --- | --- |
| **Dirección** | La de la nube. Las rutas cuelgan de `/api/v1`. Por omisión es la de la compilación: `https://cloud.sicrat.com` en la de desarrollo, y vacía en la de producción mientras esa nube no exista (RESPUESTAS §3.6) |
| **Clave de conexión** | La clave de conexión de la sucursal: `CLD-XXXX-XXXX-XXXX`. Con la conexión automática no se captura (sección 1 bis de esta guía) |

De la dirección salen dos cosas: la dirección base de las peticiones y el **host** que entra en cada firma
(sección 3.3; en la referencia, `HostFromBaseURL`).

**El entorno** (`test` o `production`) no se pregunta: es el campo `environment` de la licencia de la instalación
(sección 3.2). Antes de vincular se comprueba que la nube sea de ese entorno (1.2, paso 2).

**La clave** la genera la nube: desde su panel de administración o, cuando exista, desde el portal del dueño
(sección 5.1). AD-EL POS no depende de quién la genera: solo la recibe. Antes de firmarla la normaliza
(`NormalizeLinkCode`): mayúsculas, sin espacios ni guiones, y con `O`, `I` y `L` corregidas. Si la clave no tiene
la forma correcta, se puede decir sin llamar a la nube.

### 1.2 Vincular

1. Mostrar el aviso de 1.4, si el dueño todavía no lo acepta.
2. **Consultar el entorno de la nube:** `GET /api/health`, sin firma (secciones 3.2 y 6.4). Está fuera de
   `/api/v1`: con la dirección `https://cloud.sicrat.com` es `https://cloud.sicrat.com/api/health`. Si el
   `environment` que responde no es el de la licencia, AD-EL POS no sigue y muestra **«Esta dirección es de otro
   entorno»**. En la referencia: `Client.Health` y `Client.EnvironmentMatches`.
3. Pedir un desafío con `purpose: "link"` (sección 4).
4. Firmar el mensaje `ADELPOS-CLOUD-V1-LINK` (sección 5.3).
5. `POST /api/v1/links` con la clave, el par, **la licencia vigente del gestor de la licencia** tal como la entregó
   el servidor de licencias, la versión de AD-EL POS y la hora.
6. Con la respuesta `200`, guardar el nombre de la cuenta y de la sucursal, y comparar `data` con lo que
   AD-EL POS tiene anotado como enviado (sección 5.7): casi siempre será una vinculación nueva, que empieza las
   secuencias en 1 y manda la carga inicial.

**Motivo del paso 2.** Una nube solo confía en las llaves de licencias de su entorno, y el entorno va dentro de
cada firma. Contra una nube de otro entorno, vincular solo puede terminar en `401 signature_invalid`, que no
explica la causa y cuenta como un intento fallido. La consulta lo dice antes, sin presentar la clave.

**La licencia se le pide al gestor de la licencia** (el paquete `licensing`). No se lee de
`licencia/vigente.lic`: desde la L2, lo que confirma la licencia vigente es `estado.json`, y `vigente.lic` es una
copia para soporte (`licensing/store.go:16-27`; RESPUESTAS §3.10).

Se puede vincular **sin la función `cloud`**: queda conectado, pero los lotes esperan hasta tener una licencia
que la incluya (sección 5.4).

**Guardar la dirección de la nube también fuera de la base.** Sirve para un caso: restaurar un respaldo
**anterior a la vinculación**. La base restaurada no sabe que estaba vinculada, pero el par (que vive en
`identity/` y no viaja en el respaldo) sigue vinculado en la nube. Con la dirección a la mano, AD-EL POS llama a
`GET /api/v1/status`: si responde `200`, recupera la vinculación sin pedir otra clave y sigue como en cualquier
restauración (sección 6 de esta guía). El contrato ya lo permite; es interno de AD-EL POS (RESPUESTAS §3.12).

### 1.3 Lo que muestra la pantalla

| Qué | De dónde sale |
| --- | --- |
| **Estado:** «Conectado a *Cuenta — Sucursal*» | `link.account_name` y `link.branch_name` de la respuesta de vincular o del estado |
| **Función activa o no,** y hasta cuándo | El objeto `cloud` (sección 15.3): `active`, `reason`, `until`, `grace_ends_at` |
| **Última sincronización** | La hora del último lote que recibió `200` |
| **Avance del historial:** «Cargando historial: 45 %» | `sent_records` entre `total_records` de la carga inicial; terminó cuando `complete` es `true` |
| **Aviso de hora** | `clock.warning` en cualquier respuesta: «La fecha u hora de esta computadora está mal. Corrígela para que tus reportes en línea sean correctos.» (sección 14) |
| **Registros que la nube no pudo leer** | `data.quarantined_records` mayor que cero. Es un error del programa, no del usuario: conviene registrarlo y avisar a soporte |
| **El mensaje de cada error** | El campo `message` de la respuesta: ya viene en español y listo para mostrarse (sección 7.2) |
| **«Esta dirección es de otro entorno»** | La consulta de 1.2, paso 2 |
| **Sin vincular: la conexión automática** | La consulta de la conexión automática, con su texto y sus botones (1 bis.3) |
| **Envío detenido por la identidad** | La función de firma se negó (sección 3 de esta guía). Es el mismo estado que ya impide usar la licencia |
| **Aviso de envío retrasado** | Una transacción lleva mucho tiempo abierta en la base (4.2, «Qué debe cuidar AD-EL POS») |
| **Botón «Desconectar»** | `POST /api/v1/unlink`. La nube conserva los datos |

`GET /api/v1/status` devuelve casi todo esto de una vez (sección 13). Sirve al abrir la pantalla, al arrancar y
mientras los envíos estén en pausa.

**En «Función activa o no» manda lo que diga la nube.** AD-EL POS también evalúa la función `cloud` con su propia
licencia y su hora confiable (`license/status`, con la misma regla y los mismos 8 motivos de la sección 15.3). Las
dos evaluaciones pueden diferir unos minutos, o más si la nube no tiene la última revisión. En esta pantalla se
muestra el objeto `cloud` de la nube, y la diferencia se corrige entregando la licencia (sección 10 de esta guía).

### 1.4 El aviso antes de conectar

En esta versión no hay un documento formal de privacidad. Lo decidió el propietario: **AD-EL POS muestra un aviso
en esta pantalla antes de conectar la sucursal, y el dueño lo acepta ahí.** El aviso dice tres cosas:

1. **Qué datos se guardan en la nube:** las ventas, los cobros, la caja, el catálogo, las existencias y el
   historial del sistema anterior. También los datos de los clientes que haya en las cuentas (nombre, teléfono y
   notas), los textos libres que escribe el personal (motivos, referencias, comentarios y las indicaciones de
   preparación de los productos) y los nombres de usuario de los empleados. Nunca contraseñas ni PIN. El detalle
   está en [`docs/SECURITY.md`](SECURITY.md), sección 5.
2. **Quién los ve:** el dueño del negocio, y el personal que administra el servicio.
3. **Que se puede desconectar** cuando quiera, con el botón «Desconectar», y que la nube conserva lo ya enviado.

La redacción final es del propietario. **La nube no hace nada por este aviso:** no guarda ni comprueba la
aceptación. Con la conexión automática, el aviso lleva una frase más y el botón que acepta también conecta
(1 bis.4).

---

## 1 bis. La conexión automática

Agregada en el contrato **`1.1.0`** (sección 5 bis), con las seis correcciones de la revisión de su candidata
(16.4) y, desde la **`1.1.1`**, con el identificador de la sucursal para confirmar el destino (16.5). Es
**opcional**: un punto de venta que solo usa la clave
de conexión sigue funcionando igual. Lo que cambia para el dueño: si su licencia trae la función `cloud` y el
propietario ya creó su sucursal en la nube, la pantalla «Reportes en línea» le ofrece conectarse **sin pegar
ninguna clave**. Solo tiene que leer el aviso y aceptar.

Se conecta sola solo cuando se cumplen **dos candados**, y cada uno lo pone alguien distinto (sección 5 bis.1):

1. **La licencia**, que pone el servidor de licencias: la licencia vigente, firmada para **este** par, con la
   función `cloud` activa o en su gracia. La prueba de posesión demuestra que la presenta quien tiene la llave
   privada del par, igual que al vincular con clave.
2. **La sucursal**, que pone el propietario: la sucursal ya existe en la nube con el `license_id` de esa licencia.

Si falta cualquiera de los dos, o la nube responde cualquier error, el punto de venta **ofrece la clave de
conexión**: el camino de 1.2, que no cambia. Salvo con tres códigos, con los que la clave lleva al mismo rechazo:
`installation_linked_elsewhere`, `license_invalid` y `account_suspended` (1 bis.3).

### 1 bis.1 Cuándo consultar

La consulta (`POST /api/v1/links/auto/check`) dice qué pasaría al vincular, **sin vincular**. No escribe nada en
la nube: solo usa su desafío. AD-EL POS la llama solo si se cumplen las tres cosas siguientes:

- la instalación **no está vinculada**;
- la licencia vigente del gestor de la licencia **trae `cloud` activa o en su gracia**, con la evaluación que
  AD-EL POS ya hace (`license/status`, 1.3). Sin `cloud`, la conexión automática siempre respondería
  `cloud_inactive`: no se consulta y se muestra solo la clave;
- hay una **dirección de la nube**, y la consulta de entorno (1.2, paso 2) respondió el entorno de la licencia.

Y la llama en estos momentos:

| Momento | Por qué |
| --- | --- |
| **Al detectar `cloud` en su licencia:** cuando el gestor de la licencia recibe una licencia nueva (activación, renovación, cambio de plan o transferencia) que la trae, y antes no la traía o la instalación no estaba vinculada | Es cuando el dueño acaba de contratar el servicio. Con `ready`, conviene avisar en la pantalla principal, solo a quien puede conectar (en AD-EL POS, el permiso «Administrar Reportes en línea»): «Tu sucursal ya puede conectarse a Reportes en línea» (el aviso lleva a la pantalla; **no** vincula) |
| **Al abrir la pantalla «Reportes en línea»** sin estar vinculada | Lo que muestra la pantalla sale de esa respuesta (1 bis.3) |
| **Con el botón «Volver a revisar»** | Después de `branch_not_ready` o de pedir un cambio de computadora (1 bis.5): el propietario pudo haber creado la sucursal o aprobado el cambio |

**No se consulta en un ciclo.** Cada consulta pide su propio desafío, y la nube admite **60 consultas por hora
por dirección IP** (sección 16.2), compartidas con cualquier otra instalación que salga a internet por la misma
dirección. Fuera de esos tres momentos, a lo más una vez por hora, y solo mientras la pantalla esté abierta.

### 1 bis.2 Los pasos

1. **Consultar el entorno**, como en 1.2, paso 2. Si es de otro entorno, no se sigue: **«Esta dirección es de otro
   entorno»**.
2. **Consultar:** pedir un desafío con `purpose: "link"` (sección 4), firmar el mensaje
   `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` (sección 5 bis.4) y llamar a `POST /api/v1/links/auto/check`. El cuerpo es el
   de `POST /api/v1/links` **sin** `link_code`: el par, la licencia vigente del gestor de la licencia, la versión
   de AD-EL POS, la hora, el desafío y la prueba (sección 5 bis.3). En la referencia: `Client.AutoLinkCheck`.
3. **Mostrar lo que diga la consulta** (1 bis.3). Con `ready` o `already_linked`, la pantalla muestra a qué cuenta y
   a qué sucursal quedaría conectada, el aviso de 1.4 y el botón **«Aceptar y conectar»** (1 bis.4). Con
   `replacement_pending_approval`, también el destino y el aviso, con **«Pedir el cambio»**. **Guardar
   `link.branch_id`** junto con lo que se muestra: es el destino que la persona va a aceptar (1 bis.4).
4. **Vincular, solo cuando la persona presiona el botón:** pedir **otro** desafío `link` (el de la consulta ya se
   usó), firmar `ADELPOS-CLOUD-V1-AUTOLINK` y llamar a `POST /api/v1/links/auto`, con el mismo cuerpo **y
   `expected_branch_id`**: el `link.branch_id` guardado en el paso 3. No entra en el mensaje firmado. En la
   referencia: `Client.AutoLink(ctx, licencia, versión, branchID)`.
5. **Con `200`**, todo sigue igual que con la clave: es la misma respuesta (sección 5.6), con `link.branch_id`
   además, que es el que se mandó. Guardar el nombre de la cuenta y el de la sucursal, y seguir como en 1.2, paso 6
   (sección 5.7 del contrato).
6. **Con un error**, mostrar su `message` y lo que dice 1 bis.5.

La vinculación **vuelve a hacer todas las comprobaciones**: entre la consulta y el botón, el propietario pudo
cambiar algo. Que la consulta dijera `ready` no garantiza el `200`. Con `expected_branch_id`, además, la nube nunca
vincula a otra sucursal que la que se mostró: si el propietario movió la licencia, responde `409 branch_mismatch`
sin escribir nada (1 bis.5).

**La firma de la consulta no sirve para vincular**, ni al revés, ni la de una vinculación con clave: cada una lleva
su primer renglón (sección 5 bis.4). Los vectores lo prueban en la sección `auto_link_proofs`.

### 1 bis.3 Qué mostrar con cada respuesta de la consulta

La consulta responde `200` desde la comprobación 4 en adelante, y en `result` dice qué pasaría (sección 5 bis.6).
Los textos son **sugeridos**: la redacción final es de AD-EL POS. *Cuenta* y *Sucursal* salen de
`link.account_name` y `link.branch_name`; el destino se identifica por `link.branch_id` (1 bis.4), por ejemplo
`"b7e3c1a2-5d4f-4e6a-9b8c-0d1e2f3a4b5c"`.

| Respuesta | Texto sugerido | Botones |
| --- | --- | --- |
| `ready`, con `replaces_installation: false` | «Tu sucursal está lista para conectarse a Reportes en línea: ***Cuenta — Sucursal***.» Y debajo, el aviso de 1.4 | **«Aceptar y conectar»** y **«Usar una clave de conexión»** |
| `ready`, con `replaces_installation: true` | «El administrador aprobó conectar esta computadora a ***Cuenta — Sucursal*** en lugar de la que estaba conectada. Esa computadora dejará de enviar datos.» Y el aviso | **«Aceptar y conectar»** y **«Usar una clave de conexión»** |
| `already_linked` | «Esta computadora ya está conectada a ***Cuenta — Sucursal*** en la nube.» Pasa, por ejemplo, después de restaurar un respaldo anterior a la vinculación. Y el aviso (1 bis.4) | **«Recuperar la conexión»**: llama a `POST /api/v1/links/auto`, que responde `200` y **conserva** la vinculación, con su época y sus secuencias |
| `rejected`, con `branch_not_ready` | `error.message`: «Tu servicio está contratado; tu cuenta aún se está preparando. Intenta más tarde o usa una clave de conexión.» No existe todavía una sucursal con ese `license_id` | **«Volver a revisar»** y **«Usar una clave de conexión»** |
| `rejected`, con `account_suspended` | `error.message`: «Tu cuenta de ADEL POS Cloud está suspendida. Los datos se guardan en el restaurante y se enviarán cuando se reactive.» La sucursal existe, pero ella o su cuenta están suspendidas | **Ninguno que vincule**, ni la clave: con la sucursal suspendida, la clave tampoco vincula (sección 5 bis.5) |
| `rejected`, con `auto_link_disabled` | `error.message`: «Esta sucursal no admite la conexión automática. Pide una clave de conexión.» | **«Usar una clave de conexión»** |
| `rejected`, con `replacement_pending_approval` | `error.message`, que en la consulta no habla en pasado (sección 5 bis.6): sin solicitud pendiente, «Esta sucursal ya está conectada desde otra computadora. Puedes pedirle al administrador que conecte esta en su lugar, o usar una clave de conexión.»; con una pendiente, «Ya pediste conectar esta computadora en lugar de la otra. Espera la aprobación del administrador o usa una clave de conexión.» Y el destino, ***Cuenta — Sucursal***, con el aviso (1 bis.4). Con `replacement`: `pending`, «Pediste el cambio el *fecha*» (`requested_at`); `rejected`, que el administrador lo rechazó (`decided_at`); `expired`, que la aprobación venció. Conviene mostrar el `server_id` de esta computadora: el panel lo muestra completo, y así el propietario aprueba la correcta | Sin solicitud pendiente: **«Pedir el cambio»** (1 bis.5) y **«Usar una clave de conexión»**. Con una pendiente: **«Volver a revisar»** y **«Usar una clave de conexión»** |
| `rejected`, con `cloud_inactive` | `error.message`. La consulta ya presenta la licencia vigente del gestor. Si AD-EL POS ve `cloud` activa y la nube no, la diferencia está en la hora de una de las dos, o en una revisión que el gestor todavía no recibe: buscar actualización de la licencia en el servidor de licencias y volver a revisar | **«Usar una clave de conexión»**: se puede vincular sin `cloud`, y los lotes esperan (sección 5.4) |
| `rejected`, con `installation_linked_elsewhere` | `error.message`. Esta computadora ya está vinculada a otra sucursal: recuperar esa vinculación con `GET /api/v1/status`, que va firmado y responde a cualquier par vinculado, y mostrarla | **«Desconectar»**. No la clave: con clave, la nube hace la misma comprobación |
| `rejected`, con `license_invalid` | `error.message`. Registrar `details.reason` | Buscar actualización de la licencia. No la clave: con clave, la nube hace la misma comprobación |
| `rejected`, con cualquier otro código (uno que no conozca) | `error.message`, tal como viene | **«Usar una clave de conexión»** |

Con `rejected`, `link` es `null`, salvo con `replacement_pending_approval`: en los demás casos, el texto no puede
nombrar la cuenta ni la sucursal.

**Si la consulta misma falla** (no llega a responder `200`):

| Qué pasó | Qué hacer |
| --- | --- |
| `challenge_invalid` | Pedir otro desafío y repetir la consulta una vez |
| `signature_invalid` | Casi siempre el host de la dirección (1.2, «Motivo del paso 2»). Registrarlo y ofrecer la clave |
| `rate_limited` | Esperar `Retry-After`. Mientras, «Volver a revisar» queda apagado |
| Sin conexión, `unavailable`, `internal_error` o un 5xx | «No se pudo consultar la nube. Revisa la conexión a internet.» Con **«Volver a revisar»** y **«Usar una clave de conexión»** |
| Cualquier otro error (`invalid_request`, `not_found`…) | Es un error del programa, o una nube anterior a la `1.1.0` (`404 not_found`): registrarlo y mostrar solo la clave |

**La clave casi siempre está a la mano.** La pantalla deja ir al camino de 1.2 con **«Usar una clave de
conexión»**, salvo con `installation_linked_elsewhere`, `license_invalid` y `account_suspended`: con esos tres, la
vinculación con clave hace las mismas comprobaciones, termina en un rechazo y gasta uno de los 5 intentos rechazados
por hora (sección 16.2). Con la clave, el cambio de computadora funciona como siempre: tener la clave ya es la
autorización del propietario.

### 1 bis.4 El botón y el aviso

- **Nunca se vincula sin que una persona lo acepte** (sección 5 bis.1). `POST /api/v1/links/auto` se llama solo al
  presionar «Aceptar y conectar», «Recuperar la conexión» o «Pedir el cambio». Nunca en segundo plano, ni al
  arrancar, ni porque llegó una licencia nueva.
- **Todo botón que llama a `POST /api/v1/links/auto`** («Aceptar y conectar», «Recuperar la conexión» y «Pedir el
  cambio») **lleva el aviso con *Cuenta — Sucursal***, porque cualquiera de los tres puede vincular. «Pedir el
  cambio» también: si la otra computadora se desconectó entre la consulta y el botón, la vinculación ya no tiene a
  quién reemplazar y vincula en el acto (sección 5 bis.8).
- **El aviso es el de 1.4**, con una frase más arriba: «Vas a conectar esta computadora a ***Cuenta — Sucursal***.»
  Así el dueño ve a dónde irán sus datos antes de aceptar.
- **Aceptar el aviso y conectar es un solo botón.** AD-EL POS pide el aviso **en cada intento**: los tres botones
  mandan la aceptación con su versión, y se audita (RESPUESTA 1.1 §4, pregunta 2).
- **El destino se confirma por el identificador, no por el nombre** (contrato 1.1.1). Los tres botones mandan como
  `expected_branch_id` el `link.branch_id` de la consulta cuyo destino se mostró con el aviso.
  - Si una consulta posterior («Volver a revisar», o la de abrir la pantalla otra vez) trae **el mismo
    `branch_id` con otro nombre**, es la misma sucursal, renombrada por el propietario: mostrar el nombre nuevo y
    seguir. No se cancela nada.
  - Si trae **otro `branch_id`**, es otro destino: mostrar el nuevo con su aviso y pedir que la persona acepte otra
    vez. La aceptación de antes era para otra sucursal.
- Mientras la vinculación está en curso, el botón se apaga y dice «Conectando…».

### 1 bis.5 Qué hacer con la respuesta de vincular

| Respuesta de `POST /api/v1/links/auto` | Qué hacer y qué mostrar |
| --- | --- |
| `200` | Igual que con la clave (1.2, paso 6). La pantalla pasa a «Conectado a *Cuenta — Sucursal*» (1.3), con los nombres de esta respuesta: si el propietario renombró la sucursal, ya vienen los nuevos. `link.branch_id` es el que se mandó |
| `409 branch_mismatch` | La sucursal de la licencia **ya no es la que se mostró**: el propietario movió la licencia a otra sucursal entre la consulta y el botón. La nube **no escribió nada**: ni vinculación, ni solicitud de reemplazo, ni alerta. Mostrar `error.message`: «La sucursal cambió desde que revisaste. Vuelve a revisar antes de conectar.», **volver a consultar** y mostrar el destino nuevo con su aviso, como en 1 bis.3. **Nunca vincular sin que la persona vuelva a aceptar**: no se reintenta solo con el `branch_id` nuevo. `details` viene vacío: el destino nuevo lo dice la consulta. Cuenta para los 5 rechazos por hora |
| `409 replacement_pending_approval` | La nube **guardó la solicitud** y avisó al propietario (sección 5 bis.8). Mostrar `error.message`: «Esta sucursal ya está conectada desde otra computadora. Pedimos la aprobación del administrador para cambiarla; intenta de nuevo cuando la apruebe o usa una clave de conexión.» No hace falta anotar nada: la siguiente consulta trae la solicitud en `replacement` (`pending`, con `requested_at`), y de ahí sale «Pediste el cambio el *fecha*». «Pedir el cambio» se apaga: cada intento cuenta para los 5 rechazos por hora. Botones: **«Volver a revisar»** y **«Usar una clave de conexión»** |
| `challenge_invalid` | Pedir otro desafío y repetir una vez. La persona no vuelve a presionar |
| `rate_limited` | Esperar `Retry-After` y decirlo: «Demasiados intentos. Espera unos minutos.» |
| Cualquier otro error (`branch_not_ready`, `account_suspended`, `auto_link_disabled`, `cloud_inactive`, `license_invalid`, `installation_linked_elsewhere`, uno desconocido…) | Mostrar `error.message` y **«Usar una clave de conexión»**, salvo con `installation_linked_elsewhere`, `license_invalid` y `account_suspended`, que no ofrecen la clave (1 bis.3). Si es de los que la consulta conoce, la pantalla vuelve al renglón que le toca de 1 bis.3 |

**El cambio de computadora, completo:**

1. La consulta responde `rejected` con `replacement_pending_approval`, el destino en `link` y `replacement: null`.
   La consulta **no guarda** la solicitud.
2. La persona presiona «Pedir el cambio» (con el destino y el aviso). La vinculación responde
   `409 replacement_pending_approval`:
   ahora sí queda la solicitud, y el propietario la ve en su panel. Presionar otra vez no crea otra: solo anota el
   intento.
3. El propietario la aprueba. Desde ese momento, y durante **7 días**, la consulta de **esta** computadora
   responde `ready` con `replaces_installation: true`.
4. «Volver a revisar» muestra el segundo renglón de 1 bis.3, y «Aceptar y conectar» hace el cambio. La otra
   computadora recibe `403 installation_unlinked` en su siguiente petición (sección 9 de esta guía).
5. Si el propietario la rechaza, o pasan los 7 días sin conectar, la consulta vuelve a responder
   `replacement_pending_approval`, con `replacement.status` en `rejected` o `expired`, y se puede pedir otra vez.

Mientras el propietario decide, la otra computadora sigue conectada y enviando como siempre.

### 1 bis.6 Desconectar y volver a conectar

- **Si el dueño presiona «Desconectar»** en el punto de venta (`POST /api/v1/unlink`, motivo `by_installation`),
  la conexión automática de la sucursal **sigue encendida**. Para volver, la consulta responde `ready` otra vez y
  el aviso se pide de nuevo.
- **Si la nube desconecta la sucursal** (el propietario, motivos `by_admin` y `by_owner`), la conexión automática de
  esa sucursal **se apaga** (sección 5 bis.9): la computadora que se desconectó a propósito no vuelve a entrar sola.
  La consulta responderá `auto_link_disabled`. Para volver hace falta una clave, o que el propietario la encienda
  otra vez en su panel.
- **Con `403 installation_unlinked`** mientras envía (la nube la desconectó, o la reemplazó otra computadora), la
  pantalla dice «Esta sucursal ya no está conectada» (sección 9 de esta guía) y, si la licencia trae `cloud`,
  consulta otra vez al abrir la pantalla. Lo normal será `auto_link_disabled` o `replacement_pending_approval`.

### 1 bis.7 Cómo probarla

Contra una nube local, el simulador ya lo hace (15.2): `vincular-auto --solo-consultar` consulta sin vincular, y
`vincular-auto` hace los pasos de 1 bis.2, con el `branch_id` de la consulta en `expected_branch_id`. `scripts/e2e-local.sh` recorre el caso completo, con un cambio de
computadora aprobado en el panel. Lo que conviene probar desde AD-EL POS está en 15.3.

---

## 2. Quién envía y cuándo

- **Solo el servidor principal envía:** el servidor Go de la computadora principal, la misma regla que para
  hablar con el servidor de licencias (MODELO §13.3). Las terminales no tienen base de datos ni llave.
- **En segundo plano, cada 5 minutos.** Un ciclo: manda lo pendiente de `live`, avanza la carga inicial si la
  hay, y duerme. Mientras haya lotes pendientes puede seguir sin esperar los 5 minutos.
- **Sin afectar la operación.** Dentro de la transacción de una venta solo pasa una cosa: un disparador inserta un
  renglón pequeño por cada registro que cambió (unos 36 µs cada uno), sin candados, sin formatos y sin búsquedas
  que puedan fallar. Leer, armar, comprimir, firmar, hablar con la nube y reintentar ocurre aparte, en el trabajo
  de fondo. Si la nube no responde, el restaurante no se entera: los renglones y los lotes esperan.
- **Con su propio pool de conexiones** (dos bastan), como el gestor de la licencia desde la L2 (`L2-D18`). Así el
  envío nunca le quita una conexión a la venta.
- **No pasa por la puerta de la licencia ni ocupa un cupo de caja:** es un trabajo del servidor, no una petición
  de una terminal (RESPUESTAS §3.10).
- **De uno en uno.** Los lotes de un flujo se envían en orden, y el siguiente sale cuando el anterior recibió
  `200`. No conviene enviar en paralelo (sección 16.2).
- **Tiempos de espera:** al menos 60 segundos por respuesta (sección 16.1). Sin conexión, reintentar a los
  30 segundos y alargar la espera hasta 30 minutos.
- **La hora de la nube no se usa para nada más.** El envío firma `pos_time` con el reloj local. Si está mal, la
  nube avisa (`clock.warning`). AD-EL POS no toma el `server_time` de la nube como hora confiable (sección 14).

---

## 3. Firmar

AD-EL POS firma con **la misma llave Ed25519 de licencias** (`identity/license-key.pem`). No hay llaves ni
secretos nuevos.

**Hace falta una función nueva** en el paquete `licensing`, porque hoy no existe una de «firmar cualquier cosa»
(MODELO §13.2). Por ejemplo, `(*Manager).SignCloud(message []byte)`. Esa función:

1. **Pide la llave a `licensing.(*Manager).signingIdentity()`** (`licensing/manager.go:1020-1032`; la L2 la movió
   desde la línea 1001 que cita el modelo de datos). Esa función entrega la llave solo si la identidad está bien,
   y se niega con `ErrIdentityUnavailable`, `ErrCopiedInstallation` o `ErrMachineUnverified`. Así una instalación
   copiada, o sin la huella del equipo comprobada, no puede firmar para la nube.
2. **Firma solo mensajes de la nube.** Comprueba que el primer renglón sea **exactamente**
   `ADELPOS-CLOUD-V1-LINK` y el mensaje tenga 10 renglones, o que sea **exactamente** `ADELPOS-CLOUD-V1-REQ` y
   tenga 12 (secciones 5.3 y 6.2), sin salto de línea al final. Es más estricto que «empieza con
   `ADELPOS-CLOUD-V1-`», y los prefijos del contrato de licencias (`ADELPOS-LIC-V1`, `ADELPOS-LICREQ-V1`) nunca
   pasan: nadie puede usar esta función para firmar un mensaje del servidor de licencias.
3. **Firma con `licensing.SignProof`** (`licensing/protocol.go:34-36`): Ed25519, sin hash previo, sobre los bytes
   exactos del mensaje, con la firma en base64url sin relleno.
4. **Devuelve la firma y el par** (`server_id` y llave pública) de la misma identidad con que firmó. Así los
   encabezados de la petición siempre corresponden a la llave que firmó.

La llave privada nunca sale de `licensing`.

Los dos mensajes están en la referencia (`LinkMessage` y `RequestMessage`, en `reference/messages.go`): renglones
unidos con `\n`, sin salto al final. Las secciones `link_proofs` y `request_signatures` de los vectores traen
mensajes completos con su firma, para comprobar la función byte por byte. AD-EL POS ya lo comprobó con
`licensing.SignProof`: 3 de 3 pruebas de vinculación válidas y 5 de 5 peticiones firmadas, iguales byte por byte
(RESPUESTAS §3.7).

**Si la función se niega,** AD-EL POS no envía nada y lo muestra en la pantalla: es el mismo estado que ya impide
usar la licencia.

---

## 4. La tabla de salida

### 4.1 Por qué hace falta

Ningún mecanismo que ya existe en AD-EL POS dice, completo y en orden, «qué cambió desde el último envío»
(MODELO §16.1):

| Mecanismo | Por qué no basta |
| --- | --- |
| `sales_recognitions.sequence` | Sirve, pero solo para el libro de ventas |
| `realtime_events` | Dice que algo cambió, sin datos y muchas veces sin identificador. Sirve para despertar un envío |
| `restaurant_events` | No pasan por ahí los cobros, las devoluciones, los ajustes ni los cierres |
| `revision` y `updated_at` | `restaurant_item_units` no tiene marca; un pago no cambia la revisión de la cuenta |
| `created_at` como cursor | **Pierde renglones** (ver 4.4) |
| `catalog_change_log` | Solo cubre el catálogo, y no tiene una entrada por variante (ver 4.6) |

### 4.2 Cómo debe ser

**La tabla de salida no usa ningún candado.** La posición de cada renglón la da una secuencia, y el envío lee
**por diferencia de instantáneas**: lo que es visible ahora y no lo era en el envío anterior. Es el diseño que
propuso y probó AD-EL POS (RESPUESTAS §3.1), y el contrato lo da por confirmado (sección 17.3).

Un ejemplo (los nombres los decide AD-EL POS):

```sql
CREATE TABLE app.cloud_outbox (
    position    bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    xid         xid8 NOT NULL DEFAULT pg_current_xact_id(),   -- la transacción que lo escribió
    record_type text NOT NULL,                                -- el tipo del contrato: 'payments'…
    record_id   text NOT NULL,                                -- el id del registro, con la regla de su tipo
    deleted     boolean NOT NULL DEFAULT false
);
CREATE INDEX ON app.cloud_outbox (xid);
```

El renglón **no trae el contenido del registro**: solo dice cuál cambió.

**Los cuatro pasos:**

1. **Escribir.** Un disparador `AFTER INSERT OR UPDATE OR DELETE … FOR EACH ROW` en cada tabla del contrato inserta
   un renglón. Hace lo mínimo, para que nunca pueda hacer fallar una venta: sin candados, sin dar formato a nada y
   sin búsquedas. **Solo escribe si cambió alguna columna que viaja:** las terminales cambian
   `devices.last_seen_at` en cada petición, y esa columna no se envía. Las columnas que viajan de cada tipo están
   en `schemas/record-types.json`.
2. **Leer.** El trabajo de envío abre una transacción `REPEATABLE READ READ ONLY`, anota su instantánea
   (`S = pg_current_snapshot()`) y lee los renglones de salida visibles en `S` que no lo eran en la instantánea
   del envío anterior:

   ```sql
   SELECT position, record_type, record_id, deleted
     FROM app.cloud_outbox
    WHERE xid >= pg_snapshot_xmin($1::pg_snapshot)        -- $1: la instantánea anterior
      AND NOT pg_visible_in_snapshot(xid, $1::pg_snapshot)
    ORDER BY position;
   ```

   Con esos renglones arma los lotes, leyendo cada registro **en esa misma transacción** (4.3).
3. **Guardar.** En otra transacción guarda, juntos, los lotes armados (para reenviarlos idénticos) y `S` como la
   nueva «instantánea anterior». Si el programa se detiene antes de guardar, no se pierde nada: el siguiente
   ciclo vuelve a leer desde la misma instantánea anterior.
4. **Borrar.** Con el `200` de un lote, borra **los renglones de salida de ese lote**. No «hasta su posición»: con
   este método puede haber posiciones menores todavía pendientes (sección 8 de esta guía).

**Por qué es exacto.** Una instantánea posterior ve todo lo que veía la anterior, y más. Cada transacción
confirmada se vuelve visible en exactamente una de las instantáneas sucesivas, así que sus renglones salen
exactamente una vez. Una transacción deshecha nunca es visible. `xid8` es de 64 bits: no da la vuelta.

**Por qué no el candado.** La candidata 1 pedía asignar la posición con el candado `7820148305` tomado, el mismo
que ordena los cobros. Todo el que escribe datos del contrato habría tenido que tomarlo: el catálogo, la
configuración, los usuarios, las terminales, las cajas, el inventario y sus trabajadores esperando a las ventas, y
las ventas esperándolos, con interbloqueos nuevos (RESPUESTAS §2.1 trae la lista de quince módulos que hoy escriben
sin ese candado). Sin candado y sin este método tampoco sirve: ver 4.4.

**La prueba de AD-EL POS** (RESPUESTAS §3.1): 12 escritores durante 20 segundos, de 1 a 3 renglones por
transacción, con pausas de hasta 14 ms entre inserciones (para que confirmaran en desorden) y el 10 % de las
transacciones deshechas; un lector cada 5 ms.

| Lector | Confirmados | Leídos | Perdidos | Duplicados |
| --- | --- | --- | --- | --- |
| **Diferencia de instantáneas** | 27,837 | 27,837 | **0** | **0** |
| Cursor «posición mayor que la última», sin candado | — | — | Alrededor del 60 % | 0 |

En esa misma prueba, el conteo completo de la tabla coincidió con lo enviado acumulado en cada una de las 2,942
lecturas: por eso el corte de control se puede calcular en la instantánea del envío (sección 11 de esta guía).

**El costo dentro de la venta:** unos 36 µs por renglón. Una transacción de tres inserciones pasó de 0.340 ms a
0.449 ms; una venta que cambia unos 20 registros paga menos de 1 ms, contra los 54 ms que tarda un cobro completo
(RESPUESTAS §2.1).

**Qué debe cuidar AD-EL POS:**

- **Un pool de conexiones propio** para el trabajo de envío (sección 2 de esta guía).
- **Una transacción abierta mucho tiempo solo retrasa sus propios renglones**, no los de las demás. Aun así
  conviene avisar en la pantalla: hoy el pool principal no tiene `idle_in_transaction_session_timeout` ni
  `statement_timeout` (`database/database.go:17-22`).
- **El disparador de un registro que no viaja no escribe:** el usuario reservado de soporte (`users.support`) y el
  rol reservado (`roles.reserved`) no se envían (sección 9.4). La nube no puede verificarlo, porque no recibe esas
  columnas.

**Sugerencia de la nube: que la tabla de salida no crezca sola.** Mientras la instalación no está vinculada nadie
lee la tabla de salida. Conviene que el disparador no escriba en ese estado, o que un trabajo la vacíe. Y al
empezar una época (sección 6 de esta guía), conviene borrar todo lo que ve la instantánea inicial: ya lo cubre la
carga inicial.

> **Decisión de AD-EL POS: adaptada** (RESPUESTA RC2 §4, sugerencia 2). Toma la segunda forma: mientras la
> instalación no está vinculada, el trabajo de fondo **vacía la tabla de salida en cada ciclo**; al vincularse, el
> paso que fija `S0` borra lo que quede (sección 6 de esta guía). **No** impide que el disparador escriba: cada
> disparador tendría que leer el estado de la vinculación, una búsqueda dentro de cada venta; y activar y
> desactivar los disparadores con `ALTER TABLE` toma candados sobre unas 50 tablas en plena operación.

### 4.3 Dónde se arma cada registro, y con qué formato

**El registro se arma fuera de la transacción de la venta:** en el trabajo de envío, leyendo la tabla en la misma
instantánea con que leyó la tabla de salida (4.2, paso 2), y con **un solo serializador en Go** para todos los
tipos. El disparador no da formato a nada: formatear dentro de la venta puede fallar y deshacerla.

El serializador toma de `schemas/record-types.json` las columnas de cada tipo, y escribe cada una con la tabla de
la sección 2.4. Las formas más directas **no cumplen el contrato** (RESPUESTAS §3.8):

| Dato | Forma que **no** sirve | Forma correcta |
| --- | --- | --- |
| `numeric(p,s)` | `to_jsonb` o `row_to_json`: lo escriben como número JSON (`12.50`) | Texto. Leído como `::text` sale siempre con `s` decimales (`"12.50"`); `-0.00` sale `0.00` y nunca trae exponente |
| `decimal.Decimal` de Go | El resultado de una división, con 16 decimales (`0.3333333333333333`) | Redondeado a la escala de su columna (`StringFixed`) |
| `timestamptz` | `to_jsonb` o `::text`: `2026-12-01T18:00:00.123+00:00` o `2026-12-01 18:00:00.123+00` | Terminado en `Z` |
| `timestamptz` leído con `pgx` | `json.Marshal`: sale en la zona local del proceso (`2026-12-01T12:00:00.12-06:00`), aunque la sesión esté en UTC | `.UTC().Format("2006-01-02T15:04:05.000000Z")`: `2026-12-01T18:00:00.120000Z` |

Un registro con un número JSON donde va un importe, o con un instante que no termina en `Z`, va a cuarentena con
el motivo `invalid_value`. Los vectores traen un ejemplo inválido de cada forma (`decimal_cases` y `record_cases`).

**La versión de cada registro:**

| Clase de tipo | En `live` | En la carga inicial | Ejemplos |
| --- | --- | --- | --- |
| **Solo se agrega** | Siempre `1` | Siempre `1` | `payments`, `sales_recognitions`, `cash_movements`, `restaurant_item_versions`, los tipos `legacy_*` |
| **Cambia** | **La posición** de su renglón de salida **más 1** | `1` | `restaurant_accounts`, `cash_shifts`, `users`, el catálogo |

- **Por qué funciona sin candado.** Dos cambios del mismo registro se ordenan solos por el candado de su renglón:
  el segundo espera a que el primero confirme, y su disparador, que corre después de modificar el renglón, toma
  una posición mayor. Así la versión crece con cada cambio **de ese registro**, aunque las posiciones de registros
  distintos no sigan el orden de confirmación. Es lo único que pide el contrato (sección 8.5).
- **Por qué «más 1» y `1`.** La carga inicial manda `1` y `live` manda 2 o más: cualquier cambio gana sobre la
  carga inicial, llegue antes o después (sección 5 de esta guía). La carga inicial no necesita conocer ninguna
  posición.
- **Varios renglones de salida del mismo registro en una lectura:** el registro viaja una sola vez, con su
  contenido en esa instantánea y la versión de su renglón de mayor posición.
- **Un registro que ya no existe en la instantánea** viaja con `deleted: true`, sin `data`, con esa misma regla de
  versión.

La lista completa de tipos, con la clase de cada uno y la regla de su `id`, está en `schemas/record-types.json`.

**Qué se borra de verdad.** En los tipos del contrato, solo productos, variantes y categorías («Quitar datos de
prueba»: `maintenance/apply.go:92-99`) y los mínimos de inventario (`inventory/stock_levels.go:197`). Ningún tipo
que solo se agrega se borra, con una excepción que **no se envía**: al reemplazar el historial del sistema
anterior, AD-EL POS borra las filas `legacy_*` del lote anterior. Esos tipos no admiten `deleted: true` (irían a
cuarentena con `append_only_deleted`): basta el `status` del lote (sección 9.7, y sección 6 de esta guía).

**Sugerencia de la nube:** las once tablas `legacy_*` que solo se agregan no necesitan disparador. Sus filas
viajan solo en la carga inicial, y por eso se empieza una época nueva después de importar (sección 6 de esta
guía). Sin disparador, la importación de millones de filas no llena la tabla de salida, y sus borrados nunca
llegan al envío.

> **Decisión de AD-EL POS: adoptada** (RESPUESTA RC2 §4, sugerencia 3). Una importación con la sucursal vinculada
> empieza una época nueva en su misma transacción (sección 6 de esta guía), así que esas filas solo viajan en la
> carga inicial. **`legacy_import_batches` sí lleva disparador:** es un tipo que cambia.

**Las columnas prohibidas no se leen nunca:** `users.password_hash`, `users.pin_hash`, `devices.secret_hash` ni
nada parecido (sección 9.2). Como el serializador solo lee las columnas de `record-types.json`, no hay forma de
que una viaje por descuido. Si la nube recibe una, manda el registro a cuarentena y no guarda su contenido.

**Dos tablas viajan solo en parte** (sección 9.5):

| Tipo | Qué viaja | Qué no | Clase |
| --- | --- | --- | --- |
| `restaurant_item_versions` | `id`, `item_id`, `version`, `quote_line`, `created_at` | `request`, la petición con que se capturó la partida: lo que necesitan los reportes ya está en `quote_line` | Solo se agrega (la tabla solo recibe `INSERT`: `operations/confirmations.go:112`) |
| `cash_shift_reports` | `id`, `shift_id`, `kind`, `sequence`, `previous_report_id`, `covered_from`, `covered_to`, `created_by`, `device_id`, `operation_id`, `created_at` | `snapshot`, el documento completo del corte de caja | Solo se agrega (solo `INSERT`: `payments/cash_reports.go:362`) |

En `restaurant_item_versions` hay **dos `version` distintas**: la columna de la tabla viaja dentro de `data`
(`data.version`: 1, 2, 3…), y la `version` de la envoltura del registro es siempre `1`, porque el tipo solo se
agrega. `quote_line` viaja tal cual está en la base.

**`quote_line` trae también las indicaciones de preparación** que escribió el personal (corrección 2 de la
`1.0.0`; RESPUESTA RC2, «Corrección 2»). Cada nivel del desglose, la partida y cada componente, lleva `notes` (el
texto libre de preparación, hasta 500 caracteres) y `quick_notes` (las indicaciones rápidas, con su `text`):
`catalog/quote_models.go:151,154` y `:109-113`. `request` trae esa misma personalización: dejarlo fuera evita
mandar los datos dos veces, pero el texto viaja. **AD-EL POS no las quita antes de enviar.** Lo decidió el
propietario, con el mismo criterio que las notas de las cuentas: el dueño ya ve esos textos en su punto de venta.
Por eso el aviso de 1.4 las menciona.

**Las columnas excluidas tampoco se leen.** `record-types.json` dice, tipo por tipo, qué columnas de su tabla no
viajan: la lista `excluded` (`request`, `snapshot` y las demás; la traen 17 tipos). Desde la `1.0.0`, si la nube
recibe una, **la descarta sin guardarla**: aplica el registro sin esa columna, la cuenta en
`records.excluded_columns_dropped` de la respuesta del lote y deja una alerta por lote (sección 8.6). No es una
cuarentena, pero sí un error del programa: conviene registrarlo cuando ese número no sea cero. Con el
serializador de arriba no puede pasar, y AD-EL POS lo fija con una prueba: para cada tipo, las claves de `data`
que produce el serializador son exactamente las de `columns`, y los `record_cases` válidos de los vectores pasan
sin cambios (RESPUESTA RC2 §5).

### 4.4 Por qué no sirven como cursor `created_at`, `updated_at` ni la posición

**Las fechas.** Casi todas las fechas de AD-EL POS son `DEFAULT now()`, que es la hora en que **empezó** la
transacción, no la hora en que confirmó (MODELO §16.1):

1. Una transacción empieza a las 10:00:00.000 y tarda.
2. Otra empieza a las 10:00:00.010 y confirma primero.
3. La primera confirma después, con una hora **anterior**.

Un cursor «`created_at` mayor que el último enviado» ya pasó de las 10:00:00.010 y nunca verá a la primera. Con
`updated_at` pasa lo mismo, y además hay escrituras que lo cambian sin cambiar `revision`, y tablas que se
modifican sin ninguna marca.

**La posición.** Tiene el mismo problema: la secuencia da la posición al insertar, no al confirmar. Una
transacción con la posición 6 puede confirmar después de otra con la 7, y un cursor «posición mayor que la última
enviada» se salta la 6. En la prueba de AD-EL POS, ese cursor perdió alrededor del 60 % de los renglones (4.2).
Por eso el envío no usa un cursor: usa la diferencia de instantáneas.

### 4.5 `restaurant_item_units`

Se modifica en su lugar y sin marca (al editar una partida, al dividir, al cancelar), y **la nube no la recibe**
(sección 9.8). Lo que la nube necesita de ella llega en tres registros:

| Lo que pasó con la unidad | Dónde llega |
| --- | --- |
| Se vendió | `sales_recognitions`, al cerrarse su cuenta |
| Se canceló | `unit_cancellation` (sección 12 de esta guía) |
| Sigue en una cuenta abierta | `open_accounts`, en el total y el saldo de su cuenta |

Con la tabla de salida de 4.2, una cancelación deja un renglón de salida del tipo `unit_cancellation`, con el `id`
de la unidad. Lo puede escribir un disparador en `restaurant_item_units`, cuando una unidad pasa a `cancelled`, o
el código de las tres operaciones que cancelan (12.1). Una unidad cancelada no vuelve a cambiar, así que ese
renglón se escribe una sola vez.

### 4.6 El catálogo

**El catálogo va por la tabla de salida, como todo lo demás** (el «camino B» de la candidata 1). Sus tablas
(`catalog_categories`, `catalog_products`, `catalog_variants`, `catalog_price_lists`) llevan el mismo disparador
de 4.2. Como la tabla de salida ya no pide ningún candado, desapareció el costo que tenía ese camino.

`catalog_change_log` y `catalog_epoch` **se quedan como están**: siguen sirviendo para que las terminales
descarguen el catálogo (`catalog/sync.go`). No son la fuente de las versiones que viajan a la nube.

Por qué no se usó `catalog_change_log` como fuente (RESPUESTAS §2.2):

- **Las variantes no tienen entrada propia en esa bitácora.** El disparador de `catalog_variants` anota al
  producto, y una variante borrada queda como «producto cambiado», sin su `id`. No se podría mandar el
  `deleted: true` de una variante, y «Quitar datos de prueba» sí las borra.
- **La bitácora junta en «producto» cambios que no son del producto** (presentaciones, ingredientes, grupos,
  combos, precios), y lleva entidades que el contrato no envía.
- **Habría dos fuentes de versiones y dos cursores.** Cada tipo debe usar una sola fuente de versiones en los dos
  flujos: si no, la nube ignoraría por «viejos» cambios que son nuevos.

### 4.7 La cola de lotes y el estado

Además de la tabla de salida hacen falta dos cosas en la base:

- **Los lotes ya armados**, hasta que la nube los confirme: un lote que se reintenta debe ser idéntico (sección
  8.4). Por cada lote: el flujo, la secuencia, el `batch_id`, la época, el cuerpo exacto y las posiciones de sus
  renglones de salida (para borrarlos con el `200`).
- **Una fila única con el estado:** la dirección, la vinculación, la semilla y la época (sección 6 de esta guía),
  la instantánea anterior de `live`, el avance de la carga inicial y la siguiente secuencia de cada flujo.

En `live`, los registros de una lectura pueden ocupar varios lotes: se guardan todos en la transacción del paso 3
de 4.2. En `history` basta tener guardado **un lote a la vez**: cada parte de la carga inicial se arma justo antes
de enviarse y se borra con su `200` (sección 5 de esta guía).

**Esto vive en la base, y está bien que así sea:** si se restaura un respaldo, vuelve el estado de entonces, y
al comparar su época con la calculada se nota la restauración (sección 6 de esta guía).

---

## 5. La carga inicial (`history`)

Es todo lo que ya existía cuando la instalación se vinculó, o cuando empezó una época nueva. **Se sube por
partes**, en transacciones cortas, mientras el restaurante sigue operando.

**Por qué no en una sola transacción.** La candidata 1 pedía leer todo en una transacción `REPEATABLE READ`.
AD-EL POS lo midió con 5.1 millones de renglones (RESPUESTAS §3.4): 52.8 segundos solo para leer y convertir a
JSON, más 149 segundos de compresión en un núcleo, sin contar el armado de los lotes; en una computadora de
restaurante, de 3 a 10 veces más. Mientras esa transacción está abierta, `VACUUM` no puede limpiar nada posterior
a ella y las tablas que más cambian se inflan; y guardar unos 1,000 lotes en la base suma cientos de MiB a la
base, al WAL y a cada respaldo.

**Los seis pasos:**

| # | Paso | Motivo |
| --- | --- | --- |
| 1 | **Al empezar, fijar la instantánea `S0`** (`pg_current_snapshot()`) y guardarla como la «instantánea anterior» de `live` (4.2). El primer envío de `live` trae los renglones de salida que `S0` todavía no veía | Parte el trabajo en dos sin hueco: lo confirmado antes de `S0` lo trae la carga inicial; lo de después, `live` |
| 2 | **Leer cada tabla por páginas**, cada página en su propia transacción corta, con la regla de abajo: las tablas que cambian, **siempre por su llave primaria**; las que solo se agregan, por su llave de orden o por rangos de `ctid`. Una página es un lote: hasta 5000 registros y 4 MiB. Se arma justo antes de enviarlo y se guarda solo hasta su `200` | Cada transacción dura menos de 0.1 s, y en la base nunca hay más de un lote de la carga |
| 3 | **Versión `1` en todo:** en los tipos que solo se agregan y también en los que cambian | `live` manda la posición más 1 (2 o más): cualquier cambio posterior gana, llegue antes o después de su página |
| 4 | **`complete: true` en el lote de la última página de la última tabla**, y solo ahí | Con ese lote la nube cierra la carga inicial (sección 8.2): empieza a comparar cortes, anota los lotes del historial y, en una época nueva, marca lo que no llegó |
| 5 | **Los cortes de control, solo después:** en una instantánea posterior a la lectura de la última página, y enviados después del `200` de `complete: true` | Antes, la nube podría tener renglones que esa instantánea no veía, y antes del cierre no compara (sección 11 de esta guía) |
| 6 | **El historial anterior se omite si la nube ya lo tiene:** las filas de los once tipos `legacy_*` de un lote que esté en `data.legacy_batches_complete`. Los renglones de `legacy_import_batches` se mandan **siempre** | Es casi todo el volumen y no cambia nunca. Los renglones de `legacy_import_batches` le dicen a la nube qué lotes siguen existiendo (sección 11.5) |

**Con qué llave se lee cada tabla (paso 2).** Es la regla exacta de AD-EL POS (RESPUESTA RC2 §4, sugerencia 1):

1. **Las 27 tablas de tipos que cambian se leen siempre por su llave primaria, nunca por `ctid`.** Por páginas
   (`WHERE (llave) > $última ORDER BY llave LIMIT n`), cada una en su propia transacción corta. Las llaves
   compuestas (`inventory_stock` e `inventory_stock_levels`) se comparan como fila. Es exacto porque las llaves
   nunca cambian (no hay `UPDATE` de `id`, `code`, `item_id` ni `warehouse_id`): un renglón que existía en `S0` se
   lee exactamente una vez, cambie o no de página.
2. **Las 25 tablas de tipos que solo se agregan,** por su llave de orden (el `sequence` de los libros, la llave
   primaria del historial) o por rangos de `ctid`. Sus renglones nunca cambian de página, porque nunca reciben un
   `UPDATE`. AD-EL POS lo fija con una prueba que falla si aparece un `UPDATE` o un `ON CONFLICT … DO UPDATE` sobre
   esas tablas.
3. **El disparador conserva su filtro** (4.2, paso 1), también durante la carga. Quitarlo obligaría a cada
   disparador a consultar el estado de la carga, una búsqueda dentro de la venta, y llenaría la tabla de salida
   con cada `devices.last_seen_at`.
4. **El corte de control posterior a la carga inicial trae el conteo de cada tabla que se leyó en más de una
   página** (sin sumas; `users` y `roles`, sin la identidad de soporte), no solo las cuatro que mueven dinero. La
   nube compara cualquier tipo del contrato (sección 12.2), contar cuesta poco, y una pérdida se vería ese mismo
   día.

**Por qué no se pierde nada.** Lo confirmado antes de `S0` sigue visible en todas las páginas. Lo que se creó,
cambió o se borró después de `S0` llega por `live`: un `INSERT` y un `DELETE` siempre dejan su renglón de salida, y
un `UPDATE`, siempre que cambie una columna que viaja.

**Por qué los repetidos no estorban.** Lo confirmado entre `S0` y la lectura de su página llega **dos veces**: en
su página y por `live`. La nube lo resuelve sola (sección 8.2): es el mismo `id` con la misma versión y el mismo
contenido (los que solo se agregan), o con una versión menor (`1` contra la posición más 1). Con la regla de
arriba, ningún renglón se lee dos veces por `history`. Si un tipo que cambia llegara dos veces con la misma versión
`1` y otro contenido, la nube conservaría el primero **sin alerta**, y el cambio llegaría por `live` con una
versión mayor: queda como tolerancia de la nube, que con AD-EL POS no hace falta.

**Por qué no por `ctid` en una tabla que cambia.** Leer por rangos de `ctid` supone que un renglón que se mueve de
página es uno que cambió después de `S0`, y que ese cambio llega por `live`. Pero el disparador no escribe cuando
solo cambian columnas que no viajan (o cuando el `UPDATE` no cambia ningún valor), y PostgreSQL crea igual una
versión nueva del renglón, que puede quedar en otra página. Si queda en un rango ya leído y la versión vieja estaba
en uno todavía sin leer, ese renglón **no llega por `history` ni por `live`**. Las 27 tablas que cambian reciben
`UPDATE`, y varias en columnas que no viajan: `devices.last_seen_at` en cada petición,
`catalog_products.availability`, `users.pin_set_at` y otras.

**La prueba de AD-EL POS** (RESPUESTA RC2 §4, sugerencia 1; clúster aislado, tabla desechable): 50,000 renglones
con llave UUID y un disparador con el filtro de 4.2, cargados en 10 partes. Entre dos partes pasa el trabajo de un
restaurante: se borran 300 renglones y corre `VACUUM` (que deja espacio libre en páginas ya leídas), 2,000
renglones cambian **solo** una columna que no viaja, 200 cambian una que viaja y entran 100 nuevos. Perdido es un
renglón que existe al final y no llegó por ninguno de los dos flujos.

| Lectura de la carga | Disparador | Perdidos (de 48,000) | Leídos dos veces por `history` |
| --- | --- | --- | --- |
| Rangos de `ctid` | Con filtro | **517** y **539** (dos corridas) | 220 y 202 |
| Rangos de `ctid` | Sin filtro | 0 | 191 |
| **Llave primaria** | Con filtro | **0** y **0** | **0** y **0** |

**Sugerencia de la nube: cuidado al juntar la lectura por `ctid` con el filtro del disparador.** Con la
candidata 2, esta guía avisaba de ese riesgo y daba dos salidas: que el disparador escribiera en todo `UPDATE` de
las tablas leídas por `ctid`, o leer por `ctid` solo las tablas que nunca reciben `UPDATE`.

> **Decisión de AD-EL POS: adaptada, con la regla exacta de arriba** (RESPUESTA RC2 §4, sugerencia 1). Tomó la
> segunda salida y la precisó: llave primaria en las 27 tablas que cambian, y el filtro del disparador se queda.
> También corrigió su respuesta a la candidata 1, que daba por exacta la lectura por `ctid` (RESPUESTAS §3.4): con
> el filtro del disparador no lo es. Las operaciones que reescriben una tabla (`VACUUM FULL`, `CLUSTER`,
> `pg_repack`) solo importarían en las tablas leídas por `ctid`, y AD-EL POS no corre ninguna.

**Lo que midió AD-EL POS** (cada página con su conversión a JSON, sin paralelismo):

| Página | Tiempo |
| --- | --- |
| 5000 renglones del libro de ventas, por `sequence` | 84 a 96 ms |
| 5000 renglones del libro del sistema anterior, por `sequence` | 45 ms |
| De 5000 a 8,764 renglones por rango de `ctid` | 38 a 76 ms |
| 5000 renglones de una tabla que cambia, por su llave primaria (UUID al azar): 400,000 renglones con las 21 columnas de `restaurant_accounts`, después de reiniciar PostgreSQL | 28 a 46 ms (RESPUESTA RC2 §4) |
| 5000 renglones del libro por un UUID al azar: 5 millones de renglones, sin orden físico | Alrededor de 0.5 s: no conviene. Los libros se leen por `sequence` |

A un lote por segundo (sección 7 de esta guía), 2 millones de registros son unos 400 lotes: unos 7 minutos.

Detalles:

- **El campo `history`** va en cada lote de este flujo (sección 8.2): `total_records` (puede ser aproximado y
  cambiar de un lote a otro), `sent_records` y `complete`.
- **`complete: true` solo si de verdad se mandó todo.** Lo que no llegó en una época nueva queda marcado como «ya
  no está en el punto de venta» (sección 11.4).
- **Antes de armar la carga inicial, consultar el estado** (`GET /api/v1/status`): de ahí sale
  `data.legacy_batches_complete` para el paso 6. Esa lista trae solo los lotes completos y **no reemplazados**.
- **Tamaño de los lotes:** hasta 5000 registros y hasta 4 MiB tal como viajan. Con gzip caben de sobra; sin gzip,
  5000 renglones del libro de ventas no caben (sección 16.1).

---

## 6. La época

La época (`data_epoch`) identifica a la base de datos del punto de venta. **Cambia sola cuando esa base se
restaura** de un respaldo, y AD-EL POS **la puede cambiar a propósito** (sección 11).

**Cómo calcularla:**

```
md5(semilla ‖ ':' ‖ OID de la base ‖ ':' ‖ system_identifier del clúster)
```

- **La semilla** es un UUID propio, que AD-EL POS guarda en su tabla de estado de la nube (4.7). No es
  `catalog_epoch.epoch`: cambiar ese valor obligaría a todas las terminales a descargar el catálogo completo otra
  vez, y mezcla dos cosas distintas.
- Es la misma receta que AD-EL POS ya usa para su catálogo (`catalog/sync.go:48-56`), con la semilla en lugar de
  `catalog_epoch`. Con `::uuid::text` el resultado sale con forma de UUID: 36 caracteres, con guiones.
- **Para la nube es un texto opaco** de 1 a 128 caracteres de `[A-Za-z0-9._:-]`: solo lo compara con los que ya
  vio. El contrato da la fórmula como ejemplo, no la fija (sección 11.2).

**Qué cambia en cada caso** (lo comprobó AD-EL POS: RESPUESTAS §2.3):

| Caso | OID de la base | `system_identifier` | Semilla | ¿Cambia la época? |
| --- | --- | --- | --- | --- |
| Restaurar un respaldo con el procedimiento de AD-EL POS, en el mismo clúster | Otro (16385 → 23042 en la prueba) | El mismo | La del respaldo | **Sí** |
| Reinstalar PostgreSQL y restaurar el respaldo | Puede repetirse (16385 otra vez) | Otro | La del respaldo | **Sí** |
| Empezar una época nueva a propósito | El mismo | El mismo | **Otra** | **Sí** |
| Restaurar **la carpeta de datos completa** (una copia de `postgres/`, Time Machine o una instantánea de máquina virtual) | El mismo | El mismo | La misma | **No** |

- El segundo caso es la razón de que la fórmula lleve los dos valores de PostgreSQL: el OID solo no basta.
- Un respaldo que devuelve una semilla vieja no importa: la época cambia igual, porque cambia el OID.
- **El último caso es el único en que la época no cambia sola.** Los datos retrocedieron y las secuencias
  también, así que la nube responde `409 sequence_conflict` (sección 8.4). La salida es empezar una época nueva a
  propósito, por indicación de soporte.
- La carpeta `identity/` no viaja en el respaldo: el par no cambia, la época sí.

**Cuándo revisarla.** Al arrancar y antes de armar cada lote: se calcula y se compara con la guardada en el
estado.

**Qué hacer cuando cambió** (por una restauración o a propósito):

1. descartar los lotes pendientes de la época anterior (ya no se envían);
2. regresar a 1 las dos secuencias;
3. fijar una `S0` nueva y volver a mandar la **carga inicial completa** (sección 5 de esta guía), con la época
   nueva y sin las filas `legacy_*` de los lotes que la nube ya tiene completos;
4. seguir con `live` desde esa `S0`.

Los identificadores de los registros son los mismos, así que nada se duplica: el primer envío de cada registro en
la época nueva reemplaza al guardado, sea cual sea su versión (sección 11.4). Lo que la nube tenía y la base ya no
trae queda marcado, nunca borrado.

**Sugerencia de la nube:** fijar `S0` en una transacción `REPEATABLE READ` y, en esa misma transacción, borrar
de la tabla de salida todo lo que ve. Son renglones que la carga inicial ya cubre: los que quedaron pendientes de
la época anterior y, después de una restauración, los que volvieron con el respaldo. Estos últimos traen en su
columna `xid` un número de transacción de la base anterior, que en la base restaurada ya no significa nada. Los
renglones de las transacciones que todavía no confirman no se ven, no se borran, y salen después por `live`.

> **Decisión de AD-EL POS: adoptada, y es más que limpieza** (RESPUESTA RC2 §4, sugerencia 4). Después de
> restaurar, esos renglones no sirven: en el mismo clúster su `xid` queda por debajo de `pg_snapshot_xmin(S0)`,
> nunca se leerían y se acumularían para siempre; con PostgreSQL reinstalado (otro clúster, el contador empieza
> de nuevo) pueden quedar **por encima** del contador, y se leerían en cada ciclo hasta borrarse con su `200`. Se
> hace como dice la sugerencia, junto con reemplazar la «instantánea anterior» guardada, que también es de la
> base anterior (el paso 3 de arriba). Una consecuencia aceptada: si al importar con la sucursal vinculada se
> retiran productos del lote anterior (`legacyimport/write_live.go:169`), sus borrados no viajan como
> `deleted: true`; quedan marcados «ya no está en el punto de venta» al cerrar la carga (sección 11.4), igual que
> en una restauración. Solo pasa en una instalación sin operación propia.

**Empezar una época nueva a propósito** es cambiar la semilla por otra. Es la salida segura cuando AD-EL POS ya no
sabe qué recibió la nube, o cuando lo que debe viajar por `history` cambió. Se usa en cuatro casos:

| Caso | Por qué |
| --- | --- |
| `sequence_gap`, y AD-EL POS ya no tiene los lotes que faltan | No puede reenviarlos (sección 8.4) |
| `sequence_conflict` después de restaurar la carpeta de datos, **por indicación de soporte** | La época no cambió sola (la tabla de arriba). Sin esa indicación no: el mismo código avisa de una copia del equipo |
| Al vincular, `data.epoch` es la época de la base pero las secuencias no coinciden | No debería pasar; es la salida segura (sección 5.7) |
| **Después de importar o de reemplazar el historial del sistema anterior con la sucursal ya vinculada** | Abajo |

Para la nube, una época nueva a propósito y una restauración son lo mismo: crea la misma alerta (`data_restored`).

**El historial importado otra vez.** AD-EL POS solo permite importar o reemplazar el historial en una instalación
sin operación propia (`legacyimport/clean.go:12-15`). Un reemplazo deja el renglón del lote anterior en
`legacy_import_batches` con `status: "replaced"`, `replaced_at` y `replaced_by`, y borra sus filas `legacy_*` en la
misma transacción. Si la sucursal ya está vinculada, **al terminar la importación AD-EL POS empieza una época
nueva**. En su carga inicial:

- viajan **todos** los renglones de `legacy_import_batches`, también el reemplazado, con su `status` y su
  `replaced_by` (sección 9.7);
- viajan las filas `legacy_*` del lote nuevo, que todavía no está en `data.legacy_batches_complete`;
- los borrados de las filas del lote anterior **no se envían** (4.3).

La nube deja el lote anterior como **reemplazado** en cuanto llega su renglón, conserva sus filas (dejan de contar
en los reportes) y lo saca de `data.legacy_batches_complete`. El lote nuevo queda completo al cerrarse esa carga
inicial. Como la instalación no tiene operación propia, esa carga es casi solo el historial.

**Sugerencia de la nube:** cambiar la semilla **en la misma transacción de la importación**. El envío revisa la
época antes de armar cada lote, así que ningún lote de la época anterior puede salir con el historial a medias:
por ejemplo, un corte de control que ya cuente las filas del lote nuevo cuando la nube todavía no las tiene.

> **Decisión de AD-EL POS: adoptada** (RESPUESTA RC2 §4, sugerencia 5). La importación ya es una sola
> transacción, con los candados de operación (`legacyimport/write.go:272`): cambiar ahí la semilla hace que el
> historial nuevo y la época nueva se vean juntos. Lo hace **siempre, esté o no vinculada la instalación:** sin
> vinculación no tiene efecto, y así la importación no consulta el estado. Los lotes ya armados de la época
> anterior se descartan (el paso 1 de arriba); uno que esté en camino en ese momento se armó con una instantánea
> anterior a la importación, y no trae nada del historial nuevo.

La nube también deja como reemplazado un lote que **no llega** en la carga inicial de una época nueva: es lo que
pasa al restaurar un respaldo anterior a la importación. Los cuatro casos reales están en la sección 11.5 y en
los vectores (`epoch_scenarios`, escenarios `legacy_…`).

---

## 7. El orden de los flujos

- **`live` tiene prioridad.** En cada ciclo se manda primero todo lo pendiente de `live`.
- **`history` avanza entre envíos:** cuando `live` está al día, sale el siguiente lote de la carga inicial.
- Cada flujo lleva su propia secuencia, así que se pueden intercalar como convenga.
- **El primer corte de control** sale por `live` cuando el lote `history` con `complete: true` ya recibió su `200`
  (sección 11 de esta guía).

**Motivo.** El dueño quiere ver las ventas de hoy aunque el historial de tres años siga subiendo.

Una carga inicial larga avanza a **un lote por segundo**: cada lote necesita un desafío, y hay un límite de 60
desafíos por minuto. Es normal recibir `429` durante la carga: se espera lo que diga `Retry-After` y se continúa.

---

## 8. Firmar al enviar, y no borrar hasta el `200`

- **El lote se arma una sola vez** y se guarda. Su `batch_id` y su contenido no cambian nunca.
- **La firma se hace en cada intento,** justo antes de enviar: lleva un desafío nuevo y la hora de ese momento.
  La compresión también se hace al enviar, y puede cambiar de un intento a otro: la nube reconoce el lote por su
  contenido ya descomprimido.
- **Un lote sale de la cola solo con un `200`.** También si trae `duplicate: true`: quiere decir que la nube ya
  lo tenía, porque la respuesta anterior se perdió.
- **Ningún error borra un lote.** En el peor caso el envío se pausa y los lotes esperan.

**Después del `200` se borran los renglones de salida de ese lote**, y nada más.

**Motivo.** Con la lectura por diferencia de instantáneas (4.2) puede haber renglones con una posición **menor**
todavía pendientes: los de una transacción que tomó su posición antes y confirmó después. Borrar «hasta la
posición de ese lote» los perdería. Por eso cada lote guarda las posiciones de sus renglones (4.7).

---

## 9. Cómo reaccionar a cada código

La tabla completa, con el texto de cada mensaje, está en el contrato (sección 7.2). Agrupados por lo que hay que
hacer:

| Qué hacer | Códigos |
| --- | --- |
| **Reintentar enseguida** | `challenge_invalid`: pedir otro desafío y reintentar una vez. `rate_limited`: esperar `Retry-After` |
| **Reintentar con espera creciente** (30 s a 30 min) | `internal_error`, `unavailable`, sin conexión, y cualquier respuesta 5xx sin la forma del contrato |
| **Pausar y reintentar cada hora** | `cloud_inactive` (y entregar la licencia en cuanto cambie), `account_suspended` |
| **Corregir y seguir** | `sequence_gap`: reenviar desde `details.expected_sequence`; si ya no se tienen esos lotes, época nueva. `payload_too_large`: dividir el lote |
| **Detener ese flujo** y mostrar «Contacta a soporte» | `sequence_conflict`, `batch_id_conflict`: hay otra base enviando con la misma identidad, o se restauró la carpeta de datos completa. En ese segundo caso, y solo si soporte lo confirma, época nueva (sección 6 de esta guía) |
| **Dejar de enviar** y mostrar «Contacta a soporte» | `epoch_superseded` |
| **Dejar de enviar** y mostrar «Esta sucursal ya no está conectada» | `installation_not_linked`, `installation_unlinked`. Para volver hace falta una clave nueva, o la conexión automática si la sucursal la admite (1 bis.6) |
| **No reintentar: es un error del programa.** Registrarlo | `invalid_request`, `invalid_batch`, `unsupported_media_type`, `method_not_allowed`, `not_found`, `signature_invalid` |
| **Al vincular: mostrar el motivo** | `link_code_invalid`, `license_invalid`, `license_not_assigned`, `installation_linked_elsewhere`, `relink_too_soon` |
| **En la conexión automática: mostrar el motivo y ofrecer la clave** | `branch_not_ready`, `auto_link_disabled`, `replacement_pending_approval` (solo los responde la conexión automática), y cualquier otro error de esas dos rutas, salvo tres: con `installation_linked_elsewhere`, recuperar la vinculación con `GET /api/v1/status` y ofrecer «Desconectar»; con `license_invalid`, buscar actualización de la licencia; con `account_suspended`, el `message` y nada que vincule. Qué mostrar con cada uno: 1 bis.3 y 1 bis.5 |
| **En la conexión automática: volver a consultar y pedir otra vez el aviso** | `branch_mismatch` (solo lo responde la vinculación automática con `expected_branch_id`): el destino cambió desde la consulta. Nunca se vincula sin que la persona vuelva a aceptar (1 bis.5) |
| **Conservar la licencia y registrarlo** | `license_rejected` |

Reglas generales:

- **Mostrar siempre `message`.** Ya viene redactado para el usuario.
- **Un código desconocido** (de una versión posterior): si `retryable` es `true`, espera creciente; si no,
  registrarlo y no reintentar.
- **Una respuesta sin la forma del contrato** viene del servidor web, no del servicio. Con 5xx se trata como
  `unavailable`; con `413`, como `payload_too_large`; con cualquier otra, se registra y no se reintenta.
- **Dividir un lote** rechazado con `413`: ese lote nunca se aceptó, así que su secuencia sigue libre. Se arman
  dos lotes nuevos, cada uno con su `batch_id`, con esa secuencia y la siguiente.
- **`signature_invalid` al vincular** casi siempre es el entorno o el host. La consulta de 1.2 (paso 2) evita el
  primero; el segundo se revisa en la dirección configurada.

---

## 10. Entregar la licencia

`PUT /api/v1/license`, firmada, con la licencia tal como llegó (sección 15.2). Se entrega:

- **cada vez que AD-EL POS acepta una revisión nueva** del servidor de licencias, en línea o con archivo;
- al arrancar, si el estado dice que la nube tiene una revisión menor (`cloud.license_revision`).

Se acepta aunque `cloud` esté inactiva: es justo la forma de activarla.

**La entrega se encola y la hace el trabajo de fondo. Nunca va dentro de la aceptación de la licencia.**

**Motivo.** Si la entrega fuera parte de aceptar la licencia, una nube lenta o caída retrasaría la licencia del
restaurante. Aceptar la licencia solo deja anotado «hay que entregarla»; el trabajo de envío la manda en su
siguiente ciclo y reintenta como con cualquier lote.

**Por qué hace falta entregarla.** La nube nunca consulta al servidor de licencias: solo sabe lo que la instalación
le entregó. Si no recibe una revisión nueva, sigue decidiendo con la vieja (sección 15.5).

Si responde `license_rejected`, AD-EL POS **conserva su licencia** y lo registra. Su licencia sigue funcionando
en el restaurante; lo único que no cambia es lo que la nube tiene.

---

## 11. Cortes de control

Un corte (`ledger_checkpoint`) dice, por tabla, cuántos renglones tiene AD-EL POS y cuánto suman algunas
columnas. La nube calcula lo mismo y avisa si no coincide (sección 12).

**Cómo calcularlo.**

- **En la misma instantánea con que se arma el envío en que viaja** (la transacción `REPEATABLE READ` del paso 2
  de 4.2), **sin ningún candado**. Va **después de los registros de esa instantánea**. Así refleja exactamente lo
  enviado hasta ese punto: ni un renglón más, ni uno menos.
- Si los registros de esa instantánea ocupan varios lotes, el corte va **al final del último**.
- Cuenta y suma **todos** los renglones de cada tabla en esa instantánea, no solo los nuevos.
- **Cuenta solo lo que viaja.** Si de una tabla no se envían todos sus renglones (el usuario y el rol reservados
  de soporte), el corte no los cuenta. Las cuatro tablas sugeridas viajan completas.
- Las sumas van como texto decimal exacto.

**Qué tablas.** Las que mueven dinero. El contrato sugiere:

| `table` | `sums` | Además |
| --- | --- | --- |
| `sales_recognitions` | `net`, `tax` | `max_sequence`: el mayor `sequence` del libro |
| `payments` | `amount`, `tip` | |
| `payment_refunds` | `amount` | |
| `cash_movements` | `net_amount` | |

**Cuándo.** Uno al día, y dos más para cuando el diario no basta. Ya no cada hora ni al cerrar cada turno:

| Corte | Cuándo |
| --- | --- |
| **El diario** | En el primer ciclo de envío después de la hora de inicio del día del restaurante (`inventory_settings.operating_day_cutoff`, 05:00 por omisión, en la zona `establishment.timezone`), **más un retraso fijo por instalación** de 0 a 119 minutos |
| **El de la carga inicial** | Al terminar la carga inicial de cada época, con las dos condiciones de abajo |
| **El de arranque** | Al arrancar, si el último corte tiene más de 24 horas: la computadora estaba apagada a la hora del diario |

**El retraso fijo** se calcula con el `server_id`. Por ejemplo: los primeros 4 bytes del SHA-256 del `server_id`,
como entero, módulo 120 (así lo hace el simulador). Cada restaurante manda su corte siempre a la misma hora, y los
de todos quedan repartidos en dos horas. La nube no comprueba la fórmula.

**El corte posterior a la carga inicial** tiene dos condiciones (sección 12.3):

1. se calcula en una instantánea **posterior a la lectura de la última página** de la carga inicial. Si no, la
   nube podría tener renglones que esa instantánea todavía no veía, y el corte no cuadraría;
2. se envía por `live` **solo después de recibir el `200`** del lote `history` con `complete: true`. Antes de ese
   cierre la nube no compara, y un corte se compara una sola vez: enviado antes, se pierde como control.

Ese corte trae, además de las tablas de arriba, **el conteo de cada tabla que la carga leyó en más de una página**
(sin sumas; `users` y `roles`, sin la identidad de soporte). Es la comprobación de la carga por partes (sección 5
de esta guía): una pérdida se vería ese mismo día.

Mientras la carga inicial no termina, no se calcula ningún otro corte.

**El historial anterior.** El último lote de la carga inicial puede traer, después de sus registros, un corte de
`legacy_sales_recognitions` y de `legacy_payments`: ese viaja por `history`. Sin `batch_id`, la nube lo compara
contra las filas de los lotes **vigentes** (los que llegaron en esa época con `status: "completed"`), aunque sus
filas no se hayan reenviado; con `batch_id`, contra las filas de ese lote. Las filas de un lote reemplazado no
cuentan (sección 12.4).

**El resultado** viene en `checkpoints` de la respuesta del lote: `match`, `mismatch` o `not_compared`. Con
`mismatch`, AD-EL POS lo registra y **sigue enviando**: lo revisa el personal de soporte, que ve la alerta en la
nube. `not_compared` es normal mientras la carga inicial no termina.

**El costo** (RESPUESTAS §2.8). Con 2.85 millones de renglones en las cuatro tablas (unos 10 años del primer
restaurante), el corte completo tardó de 0.25 a 0.64 segundos, en una transacción `REPEATABLE READ READ ONLY` y
sin ningún candado. Con cortes corriendo sin parar, la latencia media de una escritura pasó de 0.200 ms a
0.218 ms, y ninguna esperó. En una computadora de restaurante más lenta o con disco mecánico puede tardar varios
segundos (no se comprobó): una vez al día y sin candado, no afecta la operación.

---

## 12. `unit_cancellation` y `open_accounts`

Son dos de los tres registros que no copian una tabla: los arma AD-EL POS (sección 10). AD-EL POS confirmó que
los dos se pueden armar con lo que ya tiene (RESPUESTAS §2.4).

### 12.1 `unit_cancellation`: una por cada unidad cancelada

Sirve a dos reportes: «Productos cancelados» (`reports/products.go:237-278`) y «Modificaciones de cantidades»
(`reports/cancellations.go:371-440`). Solo se agrega; su `id` es el de la unidad.

**Solo tres escrituras ponen una unidad en `cancelled`:**

| Camino | Evento (`event_kind`) | Dónde vienen las unidades | Motivo |
| --- | --- | --- | --- |
| Cancelar unidades de una partida | `item.cancelled` | `after.unit_ids` | Obligatorio, de 5 a 500 caracteres |
| Reducir la cantidad al editar | `item.modified` | `after.cancelled_unit_ids` | Obligatorio, de 5 a 500 caracteres |
| Cancelar la cuenta | `account.cancelled` | `after.unit_ids` | Obligatorio: un motivo del catálogo. Viaja también en `account_cancellations` |

No hay otros caminos: combinar, dividir y transferir solo mueven unidades activas; las uniones de mesas no tocan
unidades; la cola sin conexión no cancela; y ninguna escritura vuelve a activar una unidad cancelada.

**De dónde sale cada campo:**

| Campo | De dónde sale en AD-EL POS |
| --- | --- |
| `unit_id` | `restaurant_item_units.id` de la unidad que pasó a `state = 'cancelled'` |
| `account_id`, `account_folio` | La cuenta de la unidad y su `restaurant_accounts.folio` |
| `product_id` | `restaurant_items`, la partida de la unidad |
| `product_name`, `variant_id`, `category_id` | `restaurant_item_versions.quote_line`, de la versión de la unidad al cancelarse |
| `product_code`, `variant_name`, `category_name` | **`restaurant_orders.pricing_snapshot`** del pedido de esa versión. Es la misma receta del libro de ventas: `payments/recognition.go:157-182` |
| `subtotal`, `discount`, `total` | Los importes de la unidad |
| `cancelled_at` | `restaurant_item_units.cancelled_at` |
| `event_kind`, `event_id` | El tipo y el `id` del evento de `restaurant_events` que la canceló. Todas las unidades de una misma cancelación llevan el mismo `event_id` |
| `reason` | El motivo de ese evento (`payload->'after'->>'reason'`), como lo toma el reporte |
| `author_id`, `device_id` | `restaurant_events.author_id` y `device_id`. Están siempre: son `NOT NULL` y salen de la sesión |
| `authorized_by` | Solo en `account.cancelled` con supervisor (y en eventos antiguos). `item.cancelled` e `item.modified` ya no lo llevan |
| `released_to_kitchen` | `EXISTS (SELECT FROM app.kitchen_unit_releases k WHERE k.unit_id = u.id)` |
| `item_id`, `version_id` | La partida de la unidad (`restaurant_items`) y la versión de esa partida **con que se canceló la unidad**: el `id` de su `restaurant_item_versions`, que también viaja (4.3) |
| `quantity_before` | Las unidades activas **de esa versión** (`version_id`) que tenía la cuenta **antes** del cambio: el renglón de la cuenta tal como lo muestra AD-EL POS. Se cuenta por versión, no por partida (abajo) |
| `table_id`, `table_name` | La mesa de la cuenta **en el momento de la cancelación** |
| `table_union_id`, `table_union_name` | La unión de mesas **en ese momento** (`tableunions.UnionNameAtSQL`), como ya la guarda `account_cancellations` |

Los ocho últimos campos (de `event_id` a `table_union_name`) son los de la candidata 2. El contrato los declara
opcionales para que un registro sin ellos siga siendo válido, pero AD-EL POS **los envía siempre que los tenga**:
`event_id`, `item_id`, `version_id` y `quantity_before`, en toda cancelación; los de la mesa y la unión, solo si
la cuenta estaba en una. Con ellos la nube no necesita las tablas de uniones (`table_unions`, `table_groups`), que
no se envían.

**`quantity_before` se cuenta por versión, no por partida** (corrección 1 de la `1.0.0`; RESPUESTA RC2,
«Corrección 1»). AD-EL POS cuenta por versión en todos lados: el renglón de la cuenta se agrupa por versión
(`operations/accounts_read.go:236-243`), cancelar y editar toman las unidades activas de esa versión
(`operations/amendments.go:38-40`), cancelar la cuenta agrupa por versión
(`operations/account_cancellation.go:113-131`), y «Modificaciones de cantidades» da un renglón por versión
(`reports/cancellations.go:386-410`). Y una cuenta puede tener **la misma partida en dos versiones activas**: se
divide la cuenta, se edita la partida en una de las dos (sus unidades pasan a la versión nueva) y después se
vuelven a juntar; dividir y combinar mueven las unidades sin cambiarles la versión (`operations/transfers.go:163`,
`operations/merges.go:61`). Por eso la nube reporta una cancelación con **un renglón por cada `event_id` y
`version_id`**: sus unidades canceladas son las que traen ese par, y la cantidad nueva es `quantity_before` menos
ese número. Si agrupara por `event_id` e `item_id`, la cantidad nueva saldría mal, incluso negativa.

**De dónde salen esos cuatro campos en cada camino** (RESPUESTA RC2 §3, «Precisión 10, en detalle»). En los
tres, AD-EL POS los tiene dentro de la transacción de la cancelación:

| Campo | `item.cancelled` (cancelar unidades) | `item.modified` (reducir al editar) | `account.cancelled` (cancelar la cuenta) |
| --- | --- | --- | --- |
| `event_id` | El `id` del evento lo genera Go (`newID()`) y lo inserta en la misma transacción (`operations/queries.go:66-72`). Una cancelación es un solo evento | Igual | Igual: **un evento para todas las partidas** (`account_cancellation.go:243-250`). Todas las unidades de la cuenta llevan el mismo `event_id` |
| `item_id` | `restaurant_item_units.item_id`, `NOT NULL` (`0004_restaurant_operations.sql:130`) | Igual | Igual, para cada unidad |
| `version_id` | `restaurant_item_units.version_id`, `NOT NULL` (`0004:131`). Es la versión de la partida pedida (`input.VersionID`), porque solo se cancelan unidades de esa versión (`cancellations.go:44`, `amendments.go:38-40`) | La versión **anterior**. Las unidades canceladas conservan su `version_id`; solo las que siguen pasan a la versión nueva (`amendment_persistence.go:41-48` contra `:56-57`). Es `before.version_id` del evento (`amendments.go:313-314`) | Su propia `version_id`. Las unidades se agrupan por versión (`account_cancellation.go:113-131`), y cada grupo va en `before.lines[]` con su `version_id` |
| `quantity_before` | Las unidades activas de esa versión en la cuenta antes: `len(units)` de `heldUnits` (`cancellations.go:44`). Ya escrito: `restaurant_operations.response` (la cuenta como quedó, `NOT NULL`, `0004:89`), sumando el renglón activo de esa versión más las canceladas. Es la receta del reporte (`reports/cancellations.go:410-417`) | `len(before.units)` del evento: todas las activas de esa versión (`amendments.go:197`, `:317`) | `len(before.lines[i].units)` del grupo de esa versión. **Para cada partida:** el renglón de `before.lines` cuyo `version_id` es el de la unidad da `item_id` (en su registro de versión), `version_id` y `quantity_before` |

En la carga inicial, las cancelaciones anteriores a la etapa de la nube los sacan de lo que ya quedó escrito, con
esas mismas fuentes: la forma de los eventos no cambia desde la etapa 5 de AD-EL POS, `account.cancelled` existe
desde la 9D, y ningún código borra `restaurant_events` ni `restaurant_operations`.

**Sugerencia de la nube: los datos «del momento» no se leen de las tablas vivas.** El registro se arma en el
envío, que puede ocurrir minutos después de la cancelación, o días si no había internet. Para entonces la cuenta
pudo cambiar de mesa o salir de una unión. La mesa, la unión y la cantidad anterior hay que tomarlas de lo que
quedó escrito en la cancelación (el evento y la historia de las uniones), o guardarlas en esa misma transacción,
como hace `account_cancellations`. Lo demás no cambia después: una unidad cancelada no se vuelve a tocar, y las
versiones de una partida y el `pricing_snapshot` de un pedido no se modifican.

> **Decisión de AD-EL POS: adaptada** (RESPUESTA RC2 §4, sugerencia 6).
>
> - **Las cancelaciones nuevas:** los tres caminos guardan, en la misma transacción, una fila pequeña por unidad
>   cancelada (o por cancelación, con sus unidades), con `event_id`, `quantity_before`, la mesa y su nombre, y la
>   unión y su nombre de ese momento. `account_cancellations` ya lo hace con la unión
>   (`account_cancellation.go:207-218`). `item_id` y `version_id` no hace falta guardarlos: una unidad cancelada
>   ya no cambia.
> - **Las anteriores a la etapa de la nube** (en la carga inicial): `event_id` y `quantity_before` salen de los
>   eventos, con la receta del reporte (la tabla de arriba). La mesa es **la mesa actual de la cuenta**, y la unión
>   sale de `tableunions.UnionNameAtSQL` a la hora de la cancelación. Es lo mismo que muestra hoy «Modificaciones
>   de cantidades» (`reports/cancellations.go:63-66`), así que los dos reportes coinciden. No hay historia de mesas
>   por cuenta: la cambian tres escrituras, y una de ellas (quitar una mesa de una unión, `table_unions.go:860`) no
>   deja evento por cuenta.
> - En esa misma etapa, «Modificaciones de cantidades» de AD-EL POS puede leer la mesa de esa fila nueva, para que
>   el punto de venta y la nube sigan mostrando lo mismo.

### 12.2 `open_accounts`: la foto de las cuentas abiertas

Es el reporte «En curso» (`sales.in_progress`, `reports/sales_progress.go`) en un solo registro. Su `id` es
siempre `"current"`, y cada foto reemplaza a la anterior.

| Campo | De dónde sale en AD-EL POS |
| --- | --- |
| `taken_at` | La hora de la foto |
| `account_id`, `folio`, `mode`, `origin`, `name`, `customer_name`, `phone`, `opened_at`, `assigned_user_id` | `restaurant_accounts`, de las cuentas con `state = 'open'`. Todos son `NOT NULL`; `customer_name` y `phone` valen `''` si no hay |
| `table_id`, `table_name`, `area_id`, `area_name` | La mesa de la cuenta y su área |
| `table_union_id`, `table_union_name` | La unión de mesas, si la cuenta está en una (`tableunions.UnionNameSQL`, `reports/sales_progress.go:70`) |
| `reopened` | «Reabierta»: la cuenta ya se había cerrado alguna vez. La regla está en `reports/sales_progress.go:60-78` |
| `paid_not_delivered` | «Pagada sin entregar»: para llevar, cobrada y todavía abierta. La misma fuente |
| `units` | Las unidades activas de la cuenta |
| `total`, `paid`, `balance` | **Con `payments.AccountStandingSQL`** (`payments/standing.go:30-59`), la fórmula del reporte «En curso» y de lo que ve el cajero. No se recalculan de otra forma |

**Cuándo.** En cada ciclo de envío, si alguna cuenta abierta cambió desde la foto anterior. Se toma en la misma
instantánea del envío. Sin cuentas abiertas, `accounts` va vacía.

**Su versión debe crecer con cada foto** (sección 10.2). La foto no tiene un renglón propio en la tabla de
salida, así que no hay una posición de la cual tomarla: sirve un contador propio en la tabla de estado (4.7).

---

## 13. Transferencia de licencia

Cuando el restaurante cambia de computadora (MODELO §13.4):

1. La computadora nueva tiene **su propia identidad:** otro `server_id` y otra llave. Activa su licencia con el
   servidor de licencias, por transferencia. El `license_id` es el mismo.
2. Se genera **una clave de conexión nueva** para la sucursal, en la nube (1.1).
3. La computadora nueva **se vincula** con esa clave. Como la sucursal ya tenía otra instalación, la reemplaza.
4. La computadora anterior recibe `installation_unlinked` con el motivo `replaced`, y deja de enviar.
5. La base llegó a la computadora nueva al restaurar un respaldo, así que **su época es nueva** (otro clúster, y
   casi siempre otro OID): manda la carga inicial completa.

No se duplica nada: los identificadores de los registros son los mismos, y cada uno reemplaza al que la nube ya
tenía. Lo que la computadora anterior había enviado después de ese respaldo queda marcado como «ya no está en el
punto de venta». El historial del sistema anterior no se sube otra vez: `data.legacy_batches_complete` es de la
sucursal, y sirve también para la vinculación nueva.

---

## 14. Qué no se envía nunca

- **Secretos:** contraseñas, PIN, hashes, llaves y tokens (`users.password_hash`, `users.pin_hash`,
  `devices.secret_hash`). La regla exacta de nombres está en el contrato, sección 9.2.
- **La identidad y la licencia:** nada de `identity/`, ni `license_revisions`, `license_seats`,
  `license_trusted_time` o `license_used_unlocks` (los desbloqueos ya usados, de la L2). La licencia viaja solo en
  su lugar: al vincular y en `PUT /license`.
- **La identidad reservada de soporte:** el usuario marcado con `users.support` y el rol marcado con
  `roles.reserved`, que AD-EL POS crea en toda instalación (sección 9.4). Otros registros pueden citar a ese
  usuario (por ejemplo, en `created_by`): la nube los acepta.
- **Sesiones y permisos:** `sessions`, `login_attempts`, `pin_attempts`, `permissions`, `role_permissions`,
  `user_permissions`.
- **El emparejamiento de terminales:** `device_pairing_requests`, `enrollments`,
  `offline_order_credentials`.
- **Las colas de impresión y de cocina,** los documentos y sus plantillas.
- **La auditoría interna** (`audit_events`) y los eventos (`restaurant_events`, `realtime_events`,
  `restaurant_operations`).
- **Los detalles internos de la captura:** `restaurant_orders`, `restaurant_items`, `restaurant_item_units`, los
  borradores y las asignaciones.
- **Las tablas de uniones de mesas** (`table_unions`, `table_union_members`, `table_union_events` y
  `table_groups`): el libro de ventas, `account_cancellations`, `unit_cancellation` y `open_accounts` ya llevan el
  nombre de la unión.
- **Dos columnas de tablas que sí viajan** (4.3): `restaurant_item_versions.request` y
  `cash_shift_reports.snapshot`.
- **Los borrados de las filas `legacy_*`** de un lote reemplazado (4.3).

La lista completa está en el contrato (sección 9.8) y en MODELO §16.2.

**Sí se envían** los datos de los clientes de las cuentas (nombre, teléfono y **notas**: `restaurant_accounts`
viaja con todas sus columnas), **las indicaciones de preparación** de los productos (`notes` y `quick_notes`,
dentro de `quote_line`: 4.3) y los nombres de usuario de los empleados. Lo decidió el propietario: quien entra a
la nube es el mismo dueño del negocio, que ya ve esos datos en su punto de venta. Están en
[`docs/SECURITY.md`](SECURITY.md), sección 5, y el aviso de 1.4 los menciona.

---

## 15. Cómo probar

### 15.1 Primero, sin nube: los vectores

`contracts/v1/fixtures/vectors.json` trae casos con su resultado exacto. Antes de hablar con una nube, las
pruebas de AD-EL POS deben reproducir, byte por byte, las secciones que no necesitan un servidor:

| Sección de los vectores | Qué comprueba |
| --- | --- |
| `link_code_normalization` | La normalización de la clave |
| `link_proofs`, `request_signatures` | Los mensajes firmados y sus firmas |
| `signature_negative` | Lo que **no** debe verificar |
| `decimal_cases` | Los importes como texto. Entre los inválidos, el número JSON que escriben `to_jsonb` y `row_to_json` |
| `batch_envelopes` | Los sobres de los lotes, válidos e inválidos |
| `record_cases` | Un ejemplo válido de cada tipo de registro, y los que van a cuarentena con su motivo: entre ellos, el instante que termina en `+00:00`. También, `unit_cancellation` sin sus campos nuevos y en una unión de mesas. Y desde la `1.0.0`, seis casos de las columnas excluidas: `dropped_columns` dice las que la nube descarta, y un caso sin esa clave no descarta ninguna |
| `clock_cases` | La diferencia de hora |

Las otras secciones (`sequence_scenarios`, `version_scenarios`, `epoch_scenarios`, `checkpoint_scenarios` y
`link_scenarios`) son recorridos paso a paso contra una nube. Sirven como ejemplo de cada respuesta: el mismo
registro por los dos flujos, el corte posterior a la carga inicial y los cuatro casos del historial reemplazado
están ahí (sección 18).

La implementación de referencia (`contracts/v1/reference`) pasa todos. Es Go con solo la biblioteca estándar:
AD-EL POS puede usarla tal cual o tomarla como modelo.

### 15.2 Contra una nube local

En una computadora con Go y PostgreSQL 18, desde este repositorio:

```
scripts/dev-db.sh start        # un clúster propio en 127.0.0.1:55710; no toca el de AD-EL POS
scripts/e2e-local.sh           # compila todo y corre el recorrido completo con el simulador
```

La segunda orden deja en `.local/e2e/` el programa compilado, la configuración de la nube (`nube.env`) y la
salida de cada paso. Es el ejemplo completo de cómo se levanta una nube y cómo se le habla.

Para que **AD-EL POS** se conecte a una nube local hacen falta tres cosas:

1. **Que la nube confíe en la licencia de esa instalación.** Lo más simple es usar las licencias de prueba de
   siempre y darle a la nube local las llaves públicas `test` del servidor de licencias
   (`ADELCLOUD_LICENSE_KEYS_FILE`): es el mismo archivo que usa `cloud.sicrat.com`, y solo trae llaves públicas.
2. **Que el host coincida.** `ADELCLOUD_PUBLIC_HOST` debe ser el host que AD-EL POS saca de su dirección: con
   `http://localhost:8710`, es `localhost:8710`.
3. **Una cuenta, una sucursal con el `license_id` de esa licencia, y una clave** (la clave no hace falta para la
   conexión automática). Con la terminal, o con el panel de administración de la nube local (`adelcloud panel`):

```
adelcloud --config nube.env admin cuenta-crear --nombre "Pruebas" --correo pruebas@example.com
adelcloud --config nube.env admin sucursal-crear --cuenta <id> --nombre "Centro" --licencia <license_id>
adelcloud --config nube.env admin clave-generar --sucursal <id>
```

Para ver qué recibió la nube: `admin listar`, `admin registros --sucursal <id>` (cuenta los registros por tipo y
muestra los lotes del historial anterior con su estado), `admin cuarentena --sucursal <id>` y `admin alertas`.

**El simulador** (`go run ./tools/pos-simulator ayuda`) hace lo que hará AD-EL POS y sirve de comparación. Sus
licencias de desarrollo (`licencia-dev`) solo las acepta una nube local.

| Comando | Qué recorre |
| --- | --- |
| `vincular` | La consulta de entorno y la vinculación con clave |
| `vincular-auto` | La conexión automática (1 bis.2): la consulta de entorno, la consulta y la vinculación. Con `--solo-consultar`, solo consulta y muestra qué respondería |
| `historial` | La carga inicial, con versión `1` en todo, y al terminar el corte de control posterior a la carga |
| `operar` | Cambios por `live`, con la versión de su posición más 1 |
| `corte-control` | El corte diario. Dice a qué hora lo mandaría esa instalación (su retraso fijo) |
| `repetir`, `sin-internet`, `copia`, `reloj` | Un lote repetido, lotes acumulados sin conexión, una copia del equipo y la hora mal puesta |
| `restaurar` | Un respaldo restaurado: cambia el OID de la base, y con `--desde` también el clúster |
| `epoca-nueva` | Una época nueva a propósito: cambia la semilla |
| `legacy-importar` | El historial importado otra vez: el lote nuevo reemplaza al anterior y, si está vinculada, empieza una época nueva |

El simulador guarda la semilla, el OID y el identificador del clúster de su base de mentira, y calcula la época
con la fórmula de la sección 6 de esta guía (`estado` muestra las tres partes).

### 15.3 Contra `cloud.sicrat.com`

Hoy es el entorno `test`: acepta solo licencias firmadas con las llaves `test` del servidor de licencias. Qué
nombre usará cada entorno cuando exista producción lo decide el propietario (sección 3.2).

1. La instalación de AD-EL POS activa una licencia de prueba, con la función `cloud`.
2. En la nube, el propietario crea la cuenta y la sucursal con el `license_id` de esa licencia y, para el camino
   manual, genera la clave. Lo hace en el panel de administración (`https://cloud-admin.sicrat.com`, que AD-EL POS
   nunca llama) o en el VPS, con `sudo adelcloud-test admin …`.
3. En AD-EL POS: dirección `https://cloud.sicrat.com`. Con la conexión automática, la pantalla ya muestra la
   sucursal y basta con aceptar; si no, pegar la clave y vincular.

Lo que conviene probar, además del camino normal: apagar el internet a media carga, reenviar un lote, restaurar
un respaldo, empezar una época nueva a propósito, importar el historial con la sucursal ya vinculada, vincular sin
`cloud` y después entregar una licencia que la tenga, apuntar a una nube de otro entorno, y desvincular desde la
nube.

De la conexión automática: una licencia con `cloud` antes de que exista la sucursal (`branch_not_ready`, y
«Volver a revisar» después de crearla), la cuenta suspendida en el panel (`account_suspended`, sin nada que
vincule), la conexión automática apagada en el panel (`auto_link_disabled`), una segunda computadora con la misma
licencia (pedir el cambio, ver «Pediste el cambio el…», aprobarlo en el panel y conectar; la primera recibe
`installation_unlinked`), un cambio rechazado en el panel (`replacement.status` en `rejected`), pedir el cambio
después de que la otra computadora se desconectó (vincula en el acto, al destino que mostró la consulta),
desvincular desde el panel y comprobar que ya no entra sola, «Desconectar» desde el punto de venta y volver a
conectar, y una licencia sin `cloud` (no se consulta).

---

## 16. Lo que ya se confirmó, y lo que falta por comprobar

### 16.1 Las ocho preguntas de la candidata 1

AD-EL POS las contestó todas (RESPUESTAS §2). Cómo quedó cada una:

| # | Pregunta | Respuesta de AD-EL POS | Dónde quedó |
| --- | --- | --- | --- |
| 1 | **La tabla de salida:** ¿es viable escribirla en la misma transacción, con su posición bajo el candado `7820148305`? | Escribirla sí (36 µs por renglón). Con el candado no conviene: quince módulos tendrían que esperar a las ventas. En su lugar, una secuencia y la lectura por diferencia de instantáneas | 4.2 a 4.4; contrato, secciones 8.5 y 17.3 |
| 2 | **El catálogo:** ¿`catalog_change_log` o la tabla de salida? | La tabla de salida | 4.6 |
| 3 | **La época:** ¿sirve la fórmula, hace falta un contador propio? | Sirve, con una semilla propia. No da 32 caracteres hexadecimales, y no cambia al restaurar la carpeta de datos | Sección 6 de esta guía; contrato, sección 11.2 |
| 4 | **`unit_cancellation` y `open_accounts`:** ¿se pueden armar? | Sí. `unit_cancellation` ganó ocho campos | Sección 12 de esta guía; contrato, sección 10.1 |
| 5 | **Las columnas:** ¿cambió alguna después del esquema 31? | Cero diferencias con el esquema 32 en los 50 tipos que copian una tabla | Contrato, sección 9.1 |
| 6 | **Las uniones de mesas:** ¿hacen falta sus tablas? | No: `unit_cancellation` lleva la mesa y la unión del momento | 12.1; contrato, sección 10.1 |
| 7 | **El historial importado dos veces** | Los lotes reemplazados: la nube respeta el `status` que envía AD-EL POS, marca el lote que no llega en una época nueva, y AD-EL POS empieza una época nueva después de importar estando vinculado | Sección 6 de esta guía; contrato, secciones 9.7 y 11.5 |
| 8 | **El costo de los cortes de control** | No pesa si no se toma el candado (0.25 a 0.64 s con 2.85 millones de renglones). Pasan a uno al día | Sección 11 de esta guía; contrato, sección 12.3 |

Además, de los 27 reportes que leen también el historial anterior, 24 se reproducían completos con la candidata 1
y 3 no. Para esos 3 son los campos nuevos de `unit_cancellation` y los dos tipos nuevos
(`restaurant_item_versions` y `cash_shift_reports`).

### 16.2 La candidata 2: confirmada, y la `1.0.0`

AD-EL POS revisó la candidata 2 contra su código y la confirmó (RESPUESTA RC2), con dos correcciones de texto y
una precisión del propietario. Las tres entraron a la **`1.0.0`**, sin una candidata 3.
[`contracts/v1/CAMBIOS.md`](../contracts/v1/CAMBIOS.md) lista cada cambio y dónde quedó.

| Qué | Cómo quedó | Dónde |
| --- | --- | --- |
| **Corrección 1** | `quantity_before` se cuenta **por versión**, no por partida. Una cancelación se reporta con un renglón por cada `event_id` y `version_id` | Contrato, sección 10.1; 12.1 |
| **Corrección 2** | `quote_line` trae también **las indicaciones de preparación** (`notes` y `quick_notes`). AD-EL POS no las quita | Contrato, secciones 9.5 y 9.8; 1.4, 4.3 y sección 14 de esta guía |
| **Las columnas excluidas** | Si llega una columna que su tipo excluye, la nube la **descarta sin guardarla**, con una alerta. No cambia nada de lo que envía AD-EL POS | Contrato, secciones 8.6 y 8.7; 4.3 |

**Las once precisiones** que la nube agregó al aplicar los cambios de la candidata 1. AD-EL POS las confirmó una
por una (RESPUESTA RC2 §3):

| Precisión | Dónde | Qué respondió AD-EL POS |
| --- | --- | --- |
| En la carga inicial, un registro de un tipo que cambia que llega dos veces con la misma versión y otro contenido **no deja alerta** | Contrato, secciones 8.2 y 8.5; sección 5 de esta guía | **Confirmada.** Con la regla de la sección 5 de esta guía, a AD-EL POS no le pasa: queda como tolerancia de la nube |
| La versión de la carga inicial debe ser **menor** que la de cualquier cambio enviado por `live` (`1` y posición más 1 son la forma recomendada) | Contrato, sección 8.2 | **Confirmada.** La posición sale de una identidad que empieza en 1: `live` manda 2 o más |
| Los borrados de las filas `legacy_*` de un lote reemplazado **no se envían** | Contrato, sección 9.7; 4.3 | **Confirmada.** Sin disparador en esas tablas, nunca llegan a la tabla de salida |
| Un registro puede citar al usuario reservado de soporte, que no viaja | Contrato, sección 9.4 | **Confirmada.** Ese usuario puede operar, así que aparece en `created_by`, `author_id` y otras columnas |
| `GET /api/health` está fuera de `/api/v1`, y un rechazo al vincular no gasta la clave pero sí cuenta como intento | Contrato, secciones 3.2 y 6.4; 1.2 | **Confirmada.** La dirección que guarde AD-EL POS terminará en `/api/v1` |
| Un renglón de `legacy_import_batches` que llega **borrado** también deja su lote como reemplazado | Contrato, sección 11.5 | **Confirmada**, y con AD-EL POS nunca pasa: ningún código borra renglones de esa tabla |
| Un lote reemplazado que vuelve con `status: "completed"` queda vigente **al cerrarse** la carga inicial de esa época, no antes | Contrato, sección 11.5 | **Confirmada.** Es el caso de restaurar un respaldo tomado entre la importación y su reemplazo |
| El corte de control cuenta **solo los renglones que viajan** | Contrato, sección 12.3; sección 11 de esta guía | **Confirmada.** Si un corte incluye `users` o `roles`, se cuentan sin la identidad de soporte |
| El corte va al final del **último** lote de su instantánea, y el posterior a la carga sale después del `200` de `complete: true` | Contrato, sección 12.3; sección 11 de esta guía | **Confirmada.** Ese corte se calcula en el primer ciclo de `live` después de ese `200` |
| Los ocho campos nuevos de `unit_cancellation` son opcionales en el esquema, pero se envían **siempre que se tengan**: el contrato da por hecho que `event_id`, `item_id`, `version_id` y `quantity_before` existen en toda cancelación | Contrato, sección 10.1; 12.1 | **Confirmada en los tres caminos**, con la corrección 1. La mesa y la unión no siempre existen: por eso son opcionales |
| El contrato **no define las claves de `quote_line`**: viaja tal cual, y el de los vectores es solo ilustrativo | Contrato, sección 9.5; 4.3 | **Confirmada**, con la corrección 2. Su profundidad máxima es de 29 niveles, dentro de los 32 que admite la sección 2.4 |

**Las seis sugerencias de la nube** de esta guía. No son parte del contrato, y AD-EL POS ya decidió sobre cada
una (RESPUESTA RC2 §4):

| # | Sugerencia | Dónde | Decisión de AD-EL POS |
| --- | --- | --- | --- |
| 1 | El cuidado al juntar la lectura por `ctid` con el filtro del disparador | Sección 5 de esta guía | **Adaptada, con una regla exacta:** las tablas que cambian, siempre por su llave primaria; el disparador conserva su filtro |
| 2 | Que la tabla de salida no crezca sola mientras la instalación no está vinculada | 4.2 | **Adaptada:** el trabajo de fondo la vacía en cada ciclo; no se impide que el disparador escriba |
| 3 | Que las once tablas `legacy_*` que solo se agregan no lleven disparador | 4.3 | **Adoptada.** `legacy_import_batches` sí lo lleva |
| 4 | Vaciar la tabla de salida al empezar una época | Sección 6 de esta guía | **Adoptada, y es más que limpieza:** después de restaurar, esos renglones traen números de transacción de la base anterior |
| 5 | Cambiar la semilla en la misma transacción de la importación del historial | Sección 6 de esta guía | **Adoptada:** siempre, esté o no vinculada la instalación |
| 6 | De dónde tomar los datos «del momento» de una cancelación | 12.1 | **Adaptada:** una fila pequeña por cancelación, en su misma transacción; y una receta para las anteriores a la nube |

### 16.3 Lo que nadie ha comprobado todavía

**Resuelto con la revisión de la candidata 2:**

- **`account.void` nunca canceló unidades.** Ese evento antiguo solo anulaba cuentas sin productos activos, así
  que no hay cancelaciones de las primeras etapas que el contrato no cubra (RESPUESTA RC2 §3).
- **El costo de leer por llave primaria** una tabla que cambia: de 28 a 46 ms por página de 5000, con la caché del
  sistema caliente y una tabla sintética (sección 5 de esta guía). Falta medirlo en una computadora de restaurante
  (abajo).

**Sigue abierto.** AD-EL POS lo dejó dicho (RESPUESTAS §3.13 y RESPUESTA RC2 §6). Saldrá al implementar y al
probar en una instalación real:

- **El serializador todavía no existe.** Que nunca enviará una columna excluida es un compromiso del diseño: lo
  comprobará la prueba de 4.3 en la etapa de implementación.
- **Los datos de la instalación real**, que no se consultaron: que toda unidad cancelada tenga su evento, que toda
  `item.cancelled` tenga su respuesta de operación, y si existe alguna cuenta con la misma partida en dos versiones
  activas. El código lo garantiza desde la etapa 5 de AD-EL POS. La consulta de solo lectura para comprobarlo:
  unidades con `state = 'cancelled'` sin un evento `item.cancelled`, `item.modified` o `account.cancelled` de su
  cuenta que las nombre en `after.unit_ids` o en `after.cancelled_unit_ids`.
- **El costo en una computadora de restaurante**, con disco frío o mecánico: el de los cortes, el de la carga
  inicial y el de leer por llave primaria.
- **La prueba del `ctid` con la operación real.** Intercaló los cambios en orden, sin escritores concurrentes, y
  en una tabla sintética. El mecanismo no depende de la concurrencia, pero no se repitió con las tablas reales.
- La compresión real de los lotes (el texto de las pruebas comprime peor que el real).
- El volumen real de renglones de la tabla de salida por día.
- El efecto de `pg_upgrade` en la época (debería cambiarla; AD-EL POS no lo usa hoy).

El trabajo que le toca a AD-EL POS, en orden y con su tamaño, está en RESPUESTAS §5.

### 16.4 La `1.1.0-rc.1`: revisada, y la `1.1.0`

AD-EL POS revisó la candidata `1.1.0-rc.1` contra su código (RESPUESTA 1.1), con seis correcciones. Todas entraron
a la **`1.1.0`**, sin otra candidata. Ninguna cambia los mensajes firmados ni los vectores: el código de AD-EL POS
ya reproduce los 8 casos de `auto_link_proofs` byte por byte (RESPUESTA 1.1 §3).
[`contracts/v1/CAMBIOS.md`](../contracts/v1/CAMBIOS.md) lista cada cambio y dónde quedó.

| # | Corrección | Cómo quedó | Dónde |
| --- | --- | --- | --- |
| 1 | La consulta con `replacement_pending_approval`: el destino, el texto y el estado de la solicitud | La consulta trae el destino (`link`, con `replaces_installation: true`), el campo nuevo `replacement` con la última solicitud de este par, y un texto que no habla en pasado (uno sin solicitud pendiente y otro con una pendiente). Los tres botones que llaman a `POST /api/v1/links/auto` llevan el aviso con *Cuenta — Sucursal* | Contrato, secciones 5 bis.6, 5 bis.8 y 7.2; 1 bis.3 a 1 bis.5 |
| 2 | `branch_not_ready` también salía con la cuenta o la sucursal suspendidas | Con la **segunda opción** de la respuesta: la sucursal que no existe da `404 branch_not_ready`, con su texto; la que existe, pero está suspendida (ella o su cuenta), da `403 account_suspended`, con su texto de siempre. Igual en la consulta y en la vinculación | Contrato, secciones 5 bis.5 y 7.2; 1 bis.3 |
| 3 | `cloud_inactive` pedía entregar la licencia antes de estar vinculada | La consulta ya presenta la licencia vigente: buscar actualización de la licencia y volver a revisar | 1 bis.3 |
| 4 | Con `installation_linked_elsewhere` y `license_invalid`, la clave no sirve | Recuperar la vinculación con `GET /api/v1/status` y ofrecer «Desconectar», o buscar actualización de la licencia | Contrato, sección 5 bis.5; 1 bis.3, 1 bis.5 y sección 9 de esta guía |
| 5 | Cuándo consultar y quién ve el aviso de la pantalla principal | No se consulta al arrancar; el límite de consultas se comparte con cualquier instalación que salga por la misma dirección; el aviso, solo a quien puede conectar | 1 bis.1 y la pregunta 1, abajo |
| 6 | Errata en la referencia | `reference/messages.go`: «secciones 5, 5 bis y 6» | `contracts/v1/reference/` |

**Dos precisiones de la nube** al aplicar las correcciones 1 y 2. AD-EL POS no las revisó; no cambian nada de lo
que envía:

- **`replacement`** (contrato, sección 5 bis.6): la última solicitud es la que sigue abierta, si hay; si no, la más
  reciente. Una aprobación que venció es `expired`, y su `decided_at` es la hora de la aprobación. Una solicitud que
  ya sirvió para vincular cuenta como si nunca la hubiera pedido: `replacement` es `null`.
- **`account_suspended` en la conexión automática no ofrece la clave**: es la tercera excepción de la sección
  5 bis.5, junto a las dos de la corrección 4. Con la sucursal suspendida, la clave tampoco vincula: la nube
  responde `link_code_invalid`.

**Las cuatro preguntas** de esta guía para la candidata. AD-EL POS las contestó todas (RESPUESTA 1.1 §4):

| # | Pregunta | Respuesta de AD-EL POS | Dónde quedó |
| --- | --- | --- | --- |
| 1 | **¿El gestor de la licencia avisa cuando llega una licencia nueva?** Es el momento de consultar (1 bis.1). Si no avisa, basta con consultar al abrir la pantalla | **Sí:** `OnLicenseAccepted` avisa de cada revisión nueva que el gestor acepta, en línea o con un archivo `.lic`. La consulta irá en el ciclo del trabajo de envío, nunca dentro de `Accept`, y solo si la instalación no está vinculada, `cloud` está activa o en gracia, hay dirección y el entorno coincide. **Una vez por revisión** (guarda el SHA-256 de la licencia que ya consultó). **No se consulta al arrancar** | 1 bis.1 |
| 2 | **¿Dónde se guardan la aceptación del aviso y la hora de «Pedir el cambio»?** (1 bis.4 y 1 bis.5) | **El aviso no es un estado guardado:** se pide en cada intento. Go exige la aceptación y su versión en cada vinculación, y la audita; los tres botones la mandan. Con la frase del destino, la versión del aviso pasa a la 2. **La hora de «Pedir el cambio» no se guarda:** sale de `replacement` (corrección 1) | 1 bis.4 y 1 bis.5 |
| 3 | **¿Quién puede presionar «Aceptar y conectar»?** | Quien tiene «Administrar Reportes en línea» (`cloud.manage`), igual que para pegar la clave; de fábrica, solo el rol Administrador. Una terminal solo llama a la ruta de Go: quien habla con la nube es siempre el servidor principal. El aviso de la pantalla principal también, solo a quien tiene el permiso | 1 bis.1 |
| 4 | **¿Alcanzan los datos de la consulta** para los textos de 1 bis.3 y 1 bis.5? | Alcanzan para `ready`, `already_linked`, `branch_not_ready` y `auto_link_disabled`. Con `replacement_pending_approval` faltaban el destino y el estado de la solicitud: la corrección 1. **No** hace falta cuándo envió por última vez la otra computadora: le sirve al propietario en el panel, y no conviene darle a la computadora que pide entrar datos de la otra. AD-EL POS mostrará el `server_id` de esta computadora mientras espera la aprobación | Contrato, sección 5 bis.6; 1 bis.3 |

**Cuándo consultará AD-EL POS** (RESPUESTA 1.1 §5.2): solo el servidor principal, y solo en tres momentos (la
licencia nueva con `cloud`, una vez por revisión; al abrir la pantalla sin vincular; y «Volver a revisar»). Nunca
en la relectura periódica de la pantalla ni al arrancar. Una consulta a la vez, reutilizada 2 minutos; en el peor
caso, 30 consultas por hora, la mitad del límite.

**Sigue abierto** (RESPUESTA 1.1, «No comprobado»). Saldrá al implementar la conexión automática en AD-EL POS:

- **Nada se probó contra `cloud.sicrat.com` ni `licensing.sicrat.com`.** Es la prueba de esa etapa, con la lista de
  15.3 y una sesión del propietario en el panel (crear la sucursal, apagar la bandera, aprobar el cambio y
  desvincular).
- **Los límites por dirección IP con una NAT compartida del proveedor:** si muchos restaurantes salen por la misma
  dirección, compartirían las 60 consultas y los 5 rechazos por hora. `rate_limited` ya está tratado (1 bis.3).
- **Una copia que la huella del equipo no detecta** tendría el mismo par. La detectan las reglas que ya existen:
  `sequence_conflict` y `batch_id_conflict` (sección 8.4 del contrato) o `epoch_superseded` (sección 11.3 del
  contrato). El riesgo ya existía con la clave.

AD-EL POS ya puede hacer su etapa de la conexión automática contra la `1.1.0`.

### 16.5 La `1.1.1`: el identificador de la sucursal

A petición de AD-EL POS, la `1.1.1` agrega el identificador de la sucursal a la conexión automática, para confirmar
el destino por él y no por el nombre. Solo agrega y no tuvo candidata: un punto de venta que no lo use funciona
igual. Los mensajes firmados y `auto_link_proofs` no cambian.

| Qué | Dónde |
| --- | --- |
| La consulta trae `link.branch_id` con `ready`, `already_linked` y `replacement_pending_approval` | Contrato, sección 5 bis.6; 1 bis.2 y 1 bis.3 |
| `POST /api/v1/links/auto` acepta `expected_branch_id`, opcional y fuera de la firma; si la sucursal ya es otra, `409 branch_mismatch` sin escribir nada | Contrato, secciones 5 bis.3 y 5 bis.5 (comprobación 6 bis); 1 bis.2, 1 bis.4 y 1 bis.5 |
| La respuesta `200` de vincular trae `link.branch_id` | Contrato, sección 5 bis.7; 1 bis.5 |
| En la referencia, `Client.AutoLink` recibe `expectedBranchID` y devuelve `AutoLinkResponse` | `contracts/v1/CAMBIOS.md`, sección 10 |

Lo que cambia en la etapa N3 de AD-EL POS: guardar el `link.branch_id` de la consulta, mandarlo como
`expected_branch_id` en los tres botones, confirmar el destino por él (1 bis.4) y tratar `branch_mismatch`
(1 bis.5).
