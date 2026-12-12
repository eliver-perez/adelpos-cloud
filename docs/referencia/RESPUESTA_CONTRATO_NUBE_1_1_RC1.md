# Respuesta de AD-EL POS a la candidata `1.1.0-rc.1` del contrato de ADEL POS Cloud

11/12/2026. Revisión hecha contra:

- **AD-EL POS:** `origin/main` `7fedabe6` (fusión de la etapa N2: servidor 0.21.0, esquema 34). Se leyó en un árbol de
  trabajo aparte, sin rama. Ahí se hicieron cambios de prueba que nunca se confirmaron, y el árbol se borró al terminar.
- **ADEL POS Cloud:** etiqueta `v1.1.0-rc.1`, clonada fuera del repositorio de AD-EL POS. Commit
  `1ada2798d5972f9f2cfd7aa0abe8a02cd557b9db`. SHA-256 del contrato:
  `70fe346edac5271877bd48d458d88639cc0708f6d28c2a8316918d4edf2518f8`. Los dos coinciden con la tarea.

Un solo agente y sin emuladores. Las pruebas que necesitan base corrieron en un clúster aislado (puerto 55499) que se
borró al terminar. No se llamó a `cloud.sicrat.com` ni a `licensing.sicrat.com`, y no se cambió ninguno de los dos
repositorios.

Las fuentes de AD-EL POS son rutas de `backend/internal/` si no se indica otra carpeta. Las de la nube se citan como
«nube:» más la ruta del repositorio. «Contrato §N» y «guía §N» son los de la `v1.1.0-rc.1`.

**Una nota antes de empezar.** En el repositorio de la nube ya existe la etiqueta `v1.1.0-rc.2` (`65f69d7`). Comparada
con la `rc.1`, no cambia `contracts/v1/` ni `docs/INTEGRACION_ADEL_POS.md`: solo trae logos, colores y el selector de
tema del panel. Por eso esta revisión vale igual para las dos.

---

## Veredicto: seis correcciones

Ninguna corrección cambia los mensajes firmados ni los vectores: lo que firma AD-EL POS (sección 3) sigue igual. Solo
la 1 toca un esquema. Las demás son textos del contrato, de la guía o de la referencia.

**Del contrato**

### Corrección 1. La consulta con `replacement_pending_approval`: el destino, el texto y el estado de la solicitud

- **Dónde:**
  - contrato 5 bis.6: el campo `link` (línea 648) y el párrafo «La consulta no escribe nada»;
  - contrato 7.2: el renglón de `replacement_pending_approval` (línea 910);
  - `schemas/responses.schema.json`: `AutoLinkCheckResponse`, el `if`/`then`/`else` (líneas 314-400), y el ejemplo
    `autoLinkCheckReplacementPending` de `openapi.yaml`;
  - guía 1 bis.3 (renglones de `already_linked` y de `replacement_pending_approval`, líneas 228 y 231), 1 bis.4 (línea
    256) y 1 bis.5.
- **Problema.** Son tres partes:
  1. **«Pedir el cambio» puede vincular en el acto.** Ese botón llama a `POST /api/v1/links/auto`. Si entre la
     consulta y el botón la otra computadora se desconectó, la comprobación 9 pasa y la llamada vincula, sin
     aprobación (nube: `internal/linking/auto.go:308-347`). **Lo comprobé contra la nube local** con una prueba
     desechable: B vinculada; A consulta (`rejected`, `replacement_pending_approval`); B se desconecta sola; A
     presiona «Pedir el cambio» y queda vinculada a «Restaurante de Pruebas, S.A. de C.V. — Centro». Pero con
     `rejected` la consulta trae `link: null` (nube: `auto.go:325-333`). Así, la pantalla no puede mostrar «Vas a
     conectar esta computadora a *Cuenta — Sucursal*» (guía 1 bis.4) antes de ese botón: la persona aceptaría sin ver
     a dónde irán sus datos. El renglón de 1 bis.3 tampoco pide el aviso para ese botón; solo lo dice 1 bis.5, en el
     paso 2. Tampoco se cumpliría lo que promete el contrato 5 bis.1 (línea 515): «muestra a qué cuenta y a qué
     sucursal quedaría conectado».
  2. **El texto de la consulta dice algo que no pasó.** Con `rejected`, la consulta trae «el mismo objeto `error` que
     respondería la vinculación». Por eso dice «**Pedimos** la aprobación del administrador…», aunque la consulta no
     guarda ninguna solicitud (5 bis.8, línea 711). Comprobado en la misma prueba: cero solicitudes y ese texto. La
     guía lo evita con otro texto en 1 bis.3, pero eso contradice su regla «Mostrar siempre `message`» (guía 9, línea
     907).
  3. **La consulta no dice en qué va la solicitud de este par.** No distingue entre «nunca la pidió», «está
     pendiente» y «el propietario la rechazó». AD-EL POS tendría que anotar su propia fecha (pregunta 2 de la guía
     16.4). Después de un rechazo, la pantalla seguiría diciendo «Pediste el cambio el …», porque solo la nube sabe
     que la rechazaron.
- **Corrección concreta:**
  - **5 bis.6, campo `link`:** «Con `ready` y `already_linked`, y también con `rejected` por
    `replacement_pending_approval`: el nombre de la cuenta y el de la sucursal. En ese último caso,
    `replaces_installation` es `true`. Con los demás `rejected`, `null`.» El esquema se ajusta igual: con `rejected`,
    `link` puede ser objeto solo si `error.code` es `replacement_pending_approval`.
  - **Un campo nuevo y opcional en la respuesta de la consulta** (17.1 lo permite), `replacement`, solo con
    `replacement_pending_approval`. Trae la última solicitud de **este** par en esa sucursal:
    `{ "status": "pending" | "rejected" | "expired", "requested_at": instante, "decided_at": instante o null }`, o
    `null` si nunca la pidió.
  - **El texto de la consulta para ese código**, sin hablar en pasado. En 5 bis.6 y 7.2 basta una frase: «En la
    consulta, `replacement_pending_approval` trae este otro texto, porque la consulta no guarda la solicitud». Textos
    propuestos:
    - sin solicitud pendiente: «Esta sucursal ya está conectada desde otra computadora. Puedes pedirle al
      administrador que conecte esta en su lugar, o usar una clave de conexión.»;
    - con una pendiente: «Ya pediste conectar esta computadora en lugar de la otra. Espera la aprobación del
      administrador o usa una clave de conexión.»
  - **Guía 1 bis.4,** como regla: «Todo botón que llama a `POST /api/v1/links/auto` («Aceptar y conectar», «Recuperar
    la conexión» y «Pedir el cambio») lleva el aviso con *Cuenta — Sucursal*, porque cualquiera de los tres puede
    vincular.» En 1 bis.3, el renglón de `replacement_pending_approval` muestra *Cuenta — Sucursal* y el aviso. El
    de `already_linked` quita «El aviso solo si no está aceptado en esta base».
- **Motivo.** Así se cumple la garantía de 5 bis.1 en los tres botones. Y con la nube como fuente del estado de la
  solicitud, la pantalla no puede quedar mintiendo después de un rechazo. Dar los nombres en ese caso no expone nada
  nuevo: la consulta solo llega a la comprobación 9 si la licencia es de ese par y su `license_id` es el de la
  sucursal (comprobaciones 4 a 6). Es la misma información que ya da `ready`.

### Corrección 2. `branch_not_ready` también sale con la cuenta o la sucursal suspendidas, y su texto dice «se está preparando»

- **Dónde:** contrato 5 bis.5, comprobación 6 (línea 599), y 7.2 (línea 901). También la guía 1 bis.3 (línea 229),
  `reference/errors.go` y el ejemplo `errorBranchNotReady` de `openapi.yaml`.
- **Problema.** La comprobación 6 junta dos casos distintos: «la sucursal no existe» y «existe, pero ella o su cuenta
  están suspendidas». La nube lo hace así (nube: `auto.go:278`, con `state.go:69-71`) y lo prueba
  (`internal/integration/autolink_test.go:263-272`). Pero el texto, «Tu servicio está contratado; tu cuenta aún se
  está preparando», solo es cierto en el primer caso. Con la cuenta suspendida, la pantalla diría que se está
  preparando y ofrecería «Volver a revisar», que nunca va a cambiar.
- **Corrección concreta:** un texto que sirva en los dos casos: «Tu sucursal todavía no está lista en ADEL POS Cloud.
  Intenta más tarde o usa una clave de conexión.» Hay otra opción, que decide el propietario: cuando la sucursal
  existe con ese `license_id` pero ella o su cuenta están suspendidas, responder el `403 account_suspended` que ya
  existe. Quien llega a esa comprobación ya probó que tiene una licencia de ese `license_id`. Con clave, la nube
  esconde la suspensión con `link_code_invalid` (nube: `internal/linking/linking.go:171`).
- **Motivo.** El texto de la tabla 7.2 es el que AD-EL POS muestra tal cual (guía 9: «Mostrar siempre `message`»).

**De la guía y de la referencia (solo texto)**

### Corrección 3. La guía pide «entregar la licencia» antes de estar vinculada

- **Dónde:** guía 1 bis.3, renglón de `cloud_inactive` (línea 232).
- **Problema.** La guía dice «Entregar la licencia más reciente del gestor y volver a revisar». Sin vinculación eso es
  imposible: `PUT /api/v1/license` va firmada (contrato 15.2, línea 1889), y toda petición firmada exige una
  vinculación activa (contrato 6.3, comprobación 4, línea 804). Además, la consulta ya presenta la licencia vigente
  del gestor (guía 1 bis.2, paso 2).
- **Corrección concreta:** «La consulta ya presenta la licencia vigente del gestor. Si AD-EL POS ve `cloud` activa y la
  nube no, la diferencia está en la hora de una de las dos, o en una revisión que el gestor todavía no recibe: buscar
  actualización de la licencia en el servidor de licencias y volver a revisar.»
- **Motivo.** AD-EL POS solo consulta cuando su propia evaluación dice activa o en gracia (guía 1 bis.1;
  `licensing/status.go:93-96`). Por eso este renglón solo aparece por esa diferencia.

### Corrección 4. Con `installation_linked_elsewhere` y `license_invalid`, la clave no sirve

- **Dónde:** contrato 5 bis.5, la viñeta «Con esos tres, y con cualquier otro error, el punto de venta ofrece la
  clave» (líneas 611-613). También la guía 1 bis.3 (línea 233), 1 bis.5 (línea 270) y 9 (línea 902).
- **Problema.** La vinculación con clave hace esas mismas dos comprobaciones (nube: `linking.go:177-193`). Ofrecer la
  clave lleva al mismo error, y además gasta uno de los 5 intentos rechazados por hora.
- **Corrección concreta:** «…ofrece la clave de conexión, salvo con dos códigos:
  - con `installation_linked_elsewhere`, el punto de venta recupera esa vinculación con `GET /api/v1/status`, que va
    firmado y responde a cualquier par vinculado, y ofrece «Desconectar»;
  - con `license_invalid`, ofrece buscar actualización de la licencia.»
- **Motivo.** No mandar a la persona por un camino que termina en el mismo error.

### Corrección 5. Cuándo consultar y quién ve el aviso de la pantalla principal

- **Dónde:** guía 1 bis.1 (líneas 187 y 192) y 16.4, pregunta 1 (línea 1383).
- **Problema y corrección concreta:**
  - **Línea 192:** «compartidas con las demás computadoras del restaurante». En AD-EL POS solo el servidor principal
    habla con la nube; las terminales nunca (`cmd/ad-el-pos-server/cloud.go:16-18`). Texto: «compartidas con cualquier
    otra instalación que salga a internet por la misma dirección».
  - **Línea 1383:** «basta con consultar al abrir la pantalla y al arrancar». El gestor sí avisa (sección 4,
    pregunta 1). Consultar en cada arranque no hace falta, y cada reinicio del servidor gastaría una consulta. Texto:
    quitar «y al arrancar». Si se deja, que diga: «al arrancar el servidor principal, solo una vez por cada revisión de
    la licencia».
  - **Línea 187:** el aviso «Tu sucursal ya puede conectarse a Reportes en línea». Agregar: «solo a quien puede
    conectar (en AD-EL POS, el permiso «Administrar Reportes en línea»)».
- **Motivo.** La regla de 16.2 se cumple mejor si la guía no sugiere consultas que no hacen falta (sección 5.2).

### Corrección 6. Errata en la referencia

- **Dónde:** `reference/messages.go:3`.
- **Problema:** dice «contrato, secciones 5, 6 y **7 bis**». La sección es la 5 bis.
- **Corrección concreta:** «secciones 5, 5 bis y 6».

---

## 1. La copia

| Comprobación | Resultado |
| --- | --- |
| Commit de la etiqueta | `1ada2798d5972f9f2cfd7aa0abe8a02cd557b9db`: **coincide** |
| SHA-256 de `contracts/v1/CONTRATO_NUBE_ADEL_POS.md` | `70fe346e…edf2518f8`: **coincide** |
| `cd contracts/v1/reference && go test ./...` (Go 1.27.3) | `ok` |
| `git diff v1.0.0 v1.1.0-rc.1 -- contracts/v1/` | 17 archivos, +1463 −61. Las piezas son las de la tabla de `CAMBIOS.md` 8.2. Los 55 esquemas por tipo no cambian, y de `record-types.json` solo cambia `contract_version` |
| La copia nueva dentro de AD-EL POS (en el árbol desechable, sobre `contracts/nube/v1/`) | Los 9 `TestVectors*` y las 2 pruebas de firma que AD-EL POS ya tiene (`cloudsync/contract`) **pasan sin cambios** contra los vectores nuevos. Solo fallaron, como debían, los dos candados de versión: `ContractVersion` (`cloudsync/contract/doc.go:22`) y la copia embebida de `record-types.json`. Con los dos al día, todo pasa. `licensing` y el resto de `cloudsync` pasan igual |

---

## 2. Lo leído

| Qué | Cómo quedó |
| --- | --- |
| `CAMBIOS.md` §8 | Cada pieza de la tabla 8.2 está donde dice: `messages.go`, `errors.go`, `client.go`, los dos esquemas, `error.schema.json` (los tres códigos en el orden de la tabla), los 8 vectores y los ejemplos de `openapi.yaml` |
| Contrato 5 bis | El orden de las nueve comprobaciones es el que aplica la nube (nube: `auto.go:145-348`). La consulta revierte su transacción siempre (`auto.go:216-217`): no escribe nada; el desafío se consume antes, aparte. Un rechazo solo deja escrito algo cuando guarda la solicitud de reemplazo (`auto.go:218-220`). El mismo par ya vinculado pasa las comprobaciones 7 y 9 (`auto.go:292-298` y 308). Las seis pruebas `TestAutoLink*` de la nube **pasan** contra el clúster aislado |
| Contrato 7.2 | Los tres códigos, con `details` vacío (7.3). El texto de `branch_not_ready` va en la corrección 2, y el de `replacement_pending_approval` en la consulta, en la corrección 1 |
| Contrato 16.2 | 60 consultas por hora por dirección, con su propio límite (nube: `public.go:137-141`). `POST /links/auto` comparte los dos límites de las vinculaciones y **todo** rechazo cuenta para las 5 por hora, también `replacement_pending_approval` (nube: `public.go:181-214`) |
| Contrato 17.4 | Correcto: es solo agregar. Un punto de venta `1.1` ante una nube `1.0.0` recibe `404 not_found`. El cliente de AD-EL POS decide por `code`, nunca por el estado HTTP (`cloudsync/client/errors.go:3-11`), así que distingue `404 branch_not_ready` de `404 not_found` |
| Guía §0, 1.1, 1.3, 1.4, 9, 15.2 y 15.3 | Solo agregan la conexión automática. Lo demás de N1 y N2 no cambia. Lo de 1 bis va en las secciones 4 y 5 |

---

## 3. Los vectores `auto_link_proofs`

**Resultado: el código de AD-EL POS los reproduce byte por byte, los 8 casos.** Lo comprobé con dos pruebas
desechables en el árbol aparte:

| Prueba | Resultado |
| --- | --- |
| Los mensajes, armados por `cloudsync/contract` (funciones nuevas de prueba `AutoLinkCheckMessage` y `AutoLinkMessage`) | **8 de 8** iguales al vector, con su `message_sha256` |
| La firma con `licensing.SignProof`, reconstruyendo lo que se firmó en cada caso (como `generate-fixtures/signatures.go`, `autoLinkProofCases`) | **8 de 8** iguales byte por byte, **incluidas las cinco que deben fallar**: `check_signature_used_to_link`, `link_signature_used_to_check`, `manual_link_signature_used`, `signed_by_another_key` y `signed_for_another_license` |
| La verificación de cada firma del vector contra el mensaje presentado | **8 de 8** dan su `valid` (3 válidas y 5 inválidas) |
| `(*Manager).SignCloud` con el cambio de abajo, con las identidades de prueba `installation-fixture-a` y `-b` cargadas como una instalación real | Firma las **3 válidas** byte por byte y devuelve el par que firmó |
| `signed_by_another_key` con `SignCloud` | La instalación B **se niega** a firmar el mensaje con el par de A (`ErrCloudPairMismatch`, `licensing/cloudsign.go:74-76`). Ese caso ni siquiera se puede producir con el código de AD-EL POS |
| Sin la huella del equipo comprobada | `SignCloud` se niega también con los mensajes nuevos |
| 19 variantes que deben rechazarse | Las 19 dan `ErrNotCloudMessage`: los dos prefijos nuevos con 8 o 10 renglones, con salto final, con un renglón vacío o con `\r`; `…-AUTOLINK-CHECKX`, `…-AUTOLINKX`, `…-AUTO`, `…-AUTOLINK-`, en minúsculas, `V2`; y con 9 renglones, `ADELPOS-CLOUD-V1-LINK`, `-REQ`, `ADELPOS-LIC-V1` y `ADELPOS-LICREQ-V1` |
| Las pruebas de `SignCloud` que ya existían | Pasan sin cambios. «Vinculación con 9 renglones» sigue rechazada: el número de renglones va atado a cada prefijo |

**Lo que hay que cambiarle a `SignCloud`** (`licensing/cloudsign.go`). Hoy acepta solo `ADELPOS-CLOUD-V1-LINK` con 10
renglones y `-REQ` con 12 (líneas 26-32 y 96-102). Con dos casos más basta:

- **Prefijos nuevos:** `ADELPOS-CLOUD-V1-AUTOLINK-CHECK` y `ADELPOS-CLOUD-V1-AUTOLINK`, comparados **completos** con
  `==`, como hoy. Así uno nunca pasa por el otro (contrato 3.4).
- **Renglones:** **9** en los dos.
- **El par:** en los renglones **6 y 7**, igual que en `-LINK`. `cloudMessagePair` los devuelve, y la regla N1-A-D1
  sigue igual: el par del mensaje debe ser el de la identidad que firma.
- **Lo demás no cambia:** sin salto final, sin renglones vacíos y sin `\r`. La llave sigue saliendo de
  `signingIdentity()`.
- **El texto de `ErrNotCloudMessage`** nombra los cuatro mensajes.

El cambio que probé:

```go
	cloudAutoLinkCheckPrefix = "ADELPOS-CLOUD-V1-AUTOLINK-CHECK"
	cloudAutoLinkPrefix      = "ADELPOS-CLOUD-V1-AUTOLINK"
	cloudAutoLinkLines       = 9
	…
	case (string(lines[0]) == cloudAutoLinkCheckPrefix || string(lines[0]) == cloudAutoLinkPrefix) &&
		len(lines) == cloudAutoLinkLines:
		return string(lines[5]), string(lines[6]), nil
```

Con eso la firma sigue cerrada: no acepta «cualquier cosa que empiece con `ADELPOS-CLOUD-V1-`», y ningún mensaje del
servidor de licencias pasa. En `cloudsync/contract/messages.go` van `AutoLinkProof` y los dos armadores, con el mismo
`joinMessageLines` de hoy (líneas 129-140), que ya rechaza renglones vacíos o con saltos.

---

## 4. Las cuatro preguntas de la guía 16.4

**1. ¿El gestor de la licencia avisa cuando llega una licencia nueva?**
Sí. `licensing.(*Manager).OnLicenseAccepted` (`licensing/cloudlicense.go:55-66`) avisa de cada revisión nueva que el
gestor acepta, en línea o con un archivo `.lic`. El aviso se llama dentro de `Accept`, con el candado del gestor
tomado, así que no puede bloquear. La N1 ya lo usa para despertar al trabajo de envío (`cloudsync/service.go:181-184`),
que entrega la licencia en su ciclo (`cloudsync/worker.go:214-246`).

En la N3 la consulta irá en ese mismo ciclo, nunca dentro de `Accept`, y solo si se cumple todo esto:

- la instalación no está vinculada;
- `Status.Cloud` está activa o en gracia (`licensing/status.go:93-96`);
- hay dirección;
- el entorno coincide.

Se hace **una vez por revisión**: la N3 guarda el SHA-256 de la licencia que ya consultó. **No se consulta al
arrancar.**

**2. ¿Dónde se guardan la aceptación del aviso y la hora de «Pedir el cambio»?**
- **La aceptación del aviso hoy no es un estado guardado.** Es la casilla «Entendido» de cada intento
  (`desktop/src/pages/cloud/CloudLinkForm.tsx:36`). Go exige `notice_accepted` y `notice_version` en cada vinculación
  (`administration/cloud.go:97-102`) y la audita con quién y cuándo (`cloud.linked` o `cloud.link_failed`, con
  `notice_version`; `administration/cloud.go:158-175`). La N3 hará lo mismo en la conexión automática: los tres
  botones mandan la aceptación con su versión, y se audita.
  - El aviso se pide en cada intento, nunca «queda aceptado en esta base». Es más estricto que la sugerencia de 1
    bis.4, y la guía deja esa decisión a AD-EL POS.
  - Si el aviso agrega la frase «Vas a conectar esta computadora a…», `notice_version` pasa a `2`
    (`desktop/src/services/cloud.ts:29`).
- **La hora de «Pedir el cambio»:**
  - si la nube adopta la corrección 1 (el campo `replacement`), AD-EL POS **no guarda nada**: la muestra de la
    consulta;
  - si no, va en una columna nueva de `app.cloud_state` (migración 0035), con la acción de auditoría
    `cloud.replacement_requested`.

  Ese estado vive en la base, como el resto del estado del envío (`cloudsync/store.go:1-7`), así que vuelve con un
  respaldo.

**3. ¿Quién puede presionar «Aceptar y conectar»?**
Quien tiene «Administrar Reportes en línea» (`cloud.manage`), igual que para pegar la clave:

- de fábrica, solo el rol Administrador (`administration/setup.go:115-116`, `administration/permissions.go:47`);
- Go lo exige en cada ruta `cloud/*` (`administration/cloud.go:81`), y las rutas nuevas de la N3 van bajo el mismo
  prefijo;
- la pantalla solo aparece con ese permiso y con un servidor que anuncia la capacidad
  (`desktop/src/navigation/sections.ts:304-310`).

La persona puede estar en una terminal, pero la terminal solo llama a la ruta de Go: quien habla con la nube es
siempre el servidor principal. Las apps de meseros y de cocina no tienen ese permiso. El aviso de la pantalla
principal también se muestra solo a quien tiene el permiso (corrección 5).

**4. ¿Alcanzan los datos de la consulta?**
Alcanzan para `ready`, `already_linked`, `branch_not_ready` y `auto_link_disabled`. Con
`replacement_pending_approval` faltan dos cosas: el destino y el estado de la solicitud (corrección 1).

**No** hace falta «cuándo envió por última vez la otra computadora»:

- sirve al propietario en el panel, que es donde decide;
- no conviene darle a la computadora que pide entrar datos de la otra.

Del lado de AD-EL POS, la N3 mostrará el `server_id` de la computadora mientras espera la aprobación. El panel lo
muestra completo (nube: `web/admin/src/screens/BranchDetail.tsx:118`), así el propietario puede confirmar que aprueba
la computadora correcta. Hoy el escritorio no lo muestra en ningún lado.

---

## 5. La candidata contra el código

### 5.1 Seguridad: que otra instalación no se apodere de la sucursal

| Defensa | Cómo se cumple | Fuente |
| --- | --- | --- |
| **La licencia va firmada para el par** | La licencia lleva `server_id` e `installation_public_key`, los dos obligatorios. La nube la verifica contra el par que se presenta: la de A presentada por B da `license_invalid`, con el motivo `other_installation` | `contracts/licencias/v1/license.schema.json` (`required`); nube: `internal/licensing/cloud.go:36-44`, `autolink_test.go:224-229` |
| **La prueba de posesión** | Desafío de un solo uso, de ese par y con propósito `link`. El mensaje lleva el entorno, el host y el SHA-256 de la licencia, y su primer renglón depende de la ruta. Ninguna de las 5 firmas cruzadas de los vectores sirve | Sección 3; nube: `auto.go:147-171` |
| **Nunca reemplaza sola** | Si la sucursal tiene otra instalación, la vinculación guarda una solicitud y responde 409. La aprobación vale para **ese** par por 7 días; la de otro par no sirve | nube: `auto.go:308-323`; `autolink_test.go:376-440` |
| **La bandera** | Apagada, responde `auto_link_disabled`. El mismo par ya vinculado conserva su vinculación. Desvincular desde la nube la apaga; «Desconectar» desde el punto de venta no | nube: `auto.go:296-298`; contrato 5 bis.9 |
| **Instalación copiada** | `signingIdentity()` se niega con la instalación copiada, sin identidad o sin la huella comprobada (`licensing/manager.go:1033-1045`). Además, `CloudLicense` no entrega licencia en esos estados (`licensing/cloudlicense.go:36-44`): una copia no tiene ni licencia que presentar ni firma | Sección 3: sin huella, `SignCloud` se niega con los mensajes nuevos |

**Riesgo que queda (no es nuevo).** Una copia que la huella no detecta podría pasar por la original:

- en Windows, un disco clonado sin `sysprep` conserva `MachineGuid` (`licensing/machine_windows.go`);
- en macOS la huella es el `IOPlatformUUID` del equipo.

Esa copia tendría el mismo par. Si la copia es anterior a la vinculación, la consulta le respondería `already_linked`,
y «Recuperar la conexión» la dejaría enviando junto con la original. Lo detectan las reglas que ya existen:
`sequence_conflict` y `batch_id_conflict` (contrato 8.4) o `epoch_superseded` (11.3). El riesgo ya existía con la clave
(un par ya vinculado puede volver con una clave nueva, contrato 5.5); la diferencia es que antes hacía falta una clave
del propietario.

**Para apoderarse de la sucursal, alguien necesita las dos cosas:**

1. una licencia de ese `license_id` para **su** par, que solo da el servidor de licencias con una transferencia. La
   transferencia cierra la licencia de la computadora del restaurante, que lo nota;
2. la aprobación del propietario en el panel.

**Una sugerencia para el panel (no es del contrato).** Hoy el panel muestra el `server_id`, la versión, cuándo lo pidió
y cuántas veces (nube: `BranchDetail.tsx:109-125`). Ayudaría mostrar también:

- la revisión y el `activation_id` de la licencia presentada: una revisión mayor delata una transferencia;
- la dirección IP de la solicitud, que `core.link_replacements` no guarda (nube:
  `migrations/0003_panel_y_conexion_automatica.sql:31-57`).

### 5.2 Cuándo consultar y el límite de 16.2

**Hoy N2 no consulta nada sin vincular.** La pantalla relee el estado cada 30 s (`desktop/src/services/cloud.ts:22`),
pero `Status` vuelve antes de llamar a la nube si no hay vinculación (`cloudsync/view.go:189-193`).

Lo que hará la N3:

- **Solo el servidor principal consulta.** Las terminales llaman a la ruta de Go (`cmd/ad-el-pos-server/cloud.go:16-18`).
- **Tres momentos, nada más:**
  - la licencia nueva con `cloud` (pregunta 1), una vez por revisión;
  - al abrir la pantalla sin vincular;
  - «Volver a revisar».

  **Nunca** en la relectura de 30 s ni al arrancar.
- **Una consulta a la vez, y reutilizada 2 minutos.** El patrón ya existe en `cloudsync/remotestatus.go:1-16`
  (N1-Y-D1): las llamadas que llegan mientras otra consulta está en curso esperan su respuesta, y la respuesta se
  reutiliza un rato. Así varias terminales con la pantalla abierta no suman consultas, y «Volver a revisar» queda
  apagado mientras se reutiliza la respuesta y mientras dure un `Retry-After`. En el peor caso, alguien presionando sin
  parar durante una hora: **30 consultas por hora**, la mitad del límite.
- **Cada consulta son tres llamadas:** salud, desafío y consulta. El desafío está muy por debajo de su límite (120 por
  minuto por instalación).
- **«Pedir el cambio» se apaga después del 409.** Cada uno cuenta para los 5 rechazos por hora
  (nube: `public.go:208-210`). La guía ya lo hace así en 1 bis.5: después del 409 solo quedan «Volver a revisar» y
  «Usar una clave de conexión».

### 5.3 El aviso

- **La guía ya prohíbe vincular en segundo plano** (1 bis.4: «Nunca en segundo plano, ni al arrancar, ni porque llegó
  una licencia nueva»), y AD-EL POS lo cumplirá así: la consulta del trabajo de fondo nunca llama a
  `POST /links/auto`.
- **El hueco está en dos botones:**
  - «Pedir el cambio», sin aviso ni destino, puede vincular (comprobado);
  - «Recuperar la conexión» se permite sin aviso.

  Va en la corrección 1. En AD-EL POS los tres botones exigirán la aceptación en Go, como ya la exige `cloud/link`
  (`administration/cloud.go:97-102`). Si falta, la respuesta es `CLOUD_NOTICE_REQUIRED`.
- **Una terminal sin «Administrar Reportes en línea» no puede ni consultar ni vincular:** Go responde «sin permiso»
  antes de cualquier llamada (`administration/cloud.go:81`).
- **Para que lo sepa el propietario:** la consulta de fondo presenta la licencia a la nube antes de que una persona
  acepte el aviso. La licencia trae `licensee_name`. La nube no guarda nada de la consulta (nube: `auto.go:216-217`), y
  solo se consulta si la licencia ya trae `cloud`, es decir, si el restaurante contrató el servicio.

### 5.4 La convivencia con N1 y N2

| Pieza | Con la conexión automática | Fuente |
| --- | --- | --- |
| **Vincular** | La respuesta 200 es la misma (contrato 5 bis.7). La N3 reutiliza lo que ya hace `Link` después de recibirla: el archivo `cloud-link.json`, el turno del ciclo y `adoptLink` | `cloudsync/operations.go:93-153` |
| **La época y la carga inicial** | Sin cambio. `adoptLink` empieza otra época y la carga inicial completa cuando la nube ya tenía la época de la base (contrato 5.7). Eso cubre también «Recuperar la conexión» (`already_linked`, que conserva la época y las secuencias de la nube) | `cloudsync/operations.go:156-203` |
| **Restaurar un respaldo anterior a la vinculación** | La N1 ya recupera la vinculación sola con `GET /status` y el archivo de fuera de la base, sin pedir nada a nadie. `already_linked` solo aparecerá cuando ese archivo falte. La guía 1 bis.3 lo da como ejemplo; en AD-EL POS casi siempre se resuelve antes, sin que nadie lo vea | `cloudsync/operations.go:206-249`, `worker.go:73-78` |
| **La entrega de la licencia** | Al vincular se anota como entregada la licencia presentada, así que no se repite con `PUT /license`. La consulta no la guarda en la nube, y eso no afecta nada | `cloudsync/operations.go:144`, `:194`; `worker.go:214-246` |
| **«Desconectar»** | Motivo `by_installation`: la bandera sigue encendida, se borra el archivo de la vinculación, y para volver el aviso se pide otra vez. Con «force», si la nube no responde, la nube sigue vinculada: la consulta dirá `already_linked` y se recupera con un botón. Todo es coherente | `cloudsync/operations.go:252-306` |
| **Vinculación cerrada por la nube** | Hoy se puede volver a vincular solo si la nube la cerró (`installation_unlinked` o `installation_not_linked`). La conexión automática toma «no vinculada» con esa misma regla (guía 1 bis.6, tercera viñeta) | `cloudsync/operations.go:102-112` |
| **La ruta de estado** | `GET cloud/status` no cambia. La consulta va en una ruta aparte, porque gasta un desafío; su respuesta guardada se agrega al estado de la pantalla | `administration/cloud.go:50-56`, `cloudsync/view.go:166` |
| **Capacidades y pruebas** | Hace falta una capacidad nueva, junto a `cloud-link-v1` (`httpapi/router.go:96-103`), para que un escritorio viejo con un servidor nuevo (o al revés) muestre solo la clave. La guarda de `test_mode` (solo loopback) se aplica igual | `cmd/ad-el-pos-server/cloud.go:24-27` |

### 5.5 Los tres códigos nuevos y los demás errores

| Código | ¿El texto sugerido sirve tal cual? | Qué hará AD-EL POS |
| --- | --- | --- |
| `branch_not_ready` (404) | **No**: con la cuenta suspendida dice «se está preparando» (corrección 2) | `message`, «Volver a revisar» y la clave |
| `auto_link_disabled` (409) | **Sí** | `message` y solo la clave |
| `replacement_pending_approval` (409) | **En la vinculación, sí.** **En la consulta, no**: dice «Pedimos» sin haber pedido (corrección 1) | Antes de pedir: el destino, el aviso y «Pedir el cambio». Después: «Pediste el cambio el *fecha*», el `server_id` de esta computadora, «Volver a revisar» y la clave |
| `cloud_inactive` | El texto sí; **la acción de la guía no** (corrección 3) | `message`, «Buscar actualización» de la licencia y la clave (se puede vincular sin `cloud`) |
| `installation_linked_elsewhere`, `license_invalid` | El texto sí; **la clave no ayuda** (corrección 4) | Recuperar la vinculación existente y ofrecer «Desconectar», o buscar actualización de la licencia |
| `not_found` (una nube anterior a la `1.1.0`), `challenge_invalid`, `signature_invalid`, `rate_limited`, sin conexión | Sí, como dice la guía 1 bis.3 | Lo que dice la guía. `challenge_invalid`: un reintento con otro desafío |

`relink_too_soon` no aparece en las comprobaciones de 5 bis. Es correcto: con clave está reservado y apagado (nube:
`linking.go:195`), y en la conexión automática la aprobación del propietario hace ese papel. Si un día se enciende,
conviene que el contrato diga si aplica también a un reemplazo aprobado.

---

## 6. Lo que construiría la N3

| # | Pieza | Tamaño |
| --- | --- | --- |
| 1 | Copiar `contracts/v1/` de la `1.1.0` definitiva y la guía, con sus SHA-256 en `contracts/nube/ORIGEN.md`. Subir `ContractVersion` y la copia de `record-types.json` | Chico |
| 2 | `SignCloud` con los dos prefijos nuevos (sección 3), los dos mensajes en `cloudsync/contract` y las pruebas de `auto_link_proofs` | Chico |
| 3 | El cliente: `AutoLinkCheck`, `AutoLink`, sus respuestas y los tres códigos | Chico |
| 4 | El servicio: la consulta (salud, desafío y consulta), una a la vez y reutilizada 2 minutos; la que dispara la licencia nueva, una vez por revisión. La vinculación automática con `adoptLink`, el archivo de la vinculación y el turno | Mediano |
| 5 | Las rutas: `cloud/auto-check` y `cloud/auto-link`, este con la aceptación y su versión, el destino y la intención (conectar, recuperar o pedir el cambio), con `cloud.manage`. La auditoría (`cloud.linked`, con el método automático; `cloud.link_failed`; `cloud.replacement_requested`), la lista de operaciones de Rust (`desktop/src-tauri/src/api.rs:1053-1058`) y la capacidad nueva | Mediano |
| 6 | La migración 0035 (lo ya consultado y, si la nube no adopta el campo `replacement`, la hora de la solicitud) | Chico |
| 7 | La pantalla: los estados de la guía 1 bis.3 y 1 bis.5 con las correcciones; el aviso con el destino en los tres botones (`notice_version` 2); el `server_id` de esta computadora; «Volver a revisar» con su espera; el aviso de la pantalla principal para quien tiene el permiso. Con Vitest y Playwright contra la nube local | Mediano a grande |
| 8 | La guía del dueño (`docs/REPORTES_EN_LINEA.md`) | Chico |
| 9 | La prueba contra `cloud.sicrat.com` (la lista de la guía 15.3), con una sesión del propietario en el panel: crear la sucursal, apagar la bandera, aprobar el cambio y desvincular | Mediano |

En total, una etapa mediana: menos que la N2, porque la época, la carga inicial, el envío y la pantalla ya existen.

---

## Lo «No comprobado»

- **Nada contra `cloud.sicrat.com` ni `licensing.sicrat.com`:** es la prueba de la N3.
- **De la nube solo corrí** las seis `TestAutoLink*`, todas aprobadas, y mi prueba desechable de «Pedir el cambio».
  Las dos usaron el clúster aislado. No corrí:
  - la suite completa (`ADELCLOUD_REQUIRE_DB=1 go test ./...`);
  - `scripts/e2e-local.sh` ni el simulador, porque usan el puerto 55710, donde ya corre el clúster de la copia local
    del propietario, y no lo toqué;
  - el panel en un navegador: lo leí en el código.
- **La conexión automática de AD-EL POS no existe todavía.** Lo que dicen las secciones 4 y 5 sobre lo que hará es
  diseño. Lo comprobado es lo de hoy (N1 y N2) y la firma.
- **El clon que la huella no detecta** (5.1) está razonado sobre el código; no lo probé.
- **Los límites por dirección IP con NAT compartida del proveedor:** si muchos restaurantes salen por la misma
  dirección, compartirían las 60 consultas y los 5 rechazos por hora. No lo medí. La guía ya trata `rate_limited`.
- **La etiqueta `v1.1.0-rc.2`:** solo comprobé que no cambia `contracts/v1/` ni la guía. No revisé su panel.
