# Seguridad y privacidad de ADEL POS Cloud

Este documento explica qué puede salir mal, qué hace el servicio para evitarlo y qué riesgos se aceptan a
sabiendas en esta etapa. Cada medida lleva su motivo.

**Alcance.** Son las etapas 1 a 3 (contrato `1.1.0`): la nube **recibe** datos de los puntos de venta, que
se conectan con una clave o con la **conexión automática** (2.10), y el propietario de AD-EL POS la administra
desde la terminal o desde el **panel de administración** (2.11). Todavía no hay portal ni usuarios que consulten
reportes. `cloud.sicrat.com` es el entorno `test`, y su panel, `cloud-admin.sicrat.com`.

**Dónde está el detalle.** Las reglas exactas están en el contrato
([`contracts/v1/CONTRATO_NUBE_ADEL_POS.md`](../contracts/v1/CONTRATO_NUBE_ADEL_POS.md)); el porqué de cada una, en
[`docs/DECISIONS.md`](DECISIONS.md) (se citan como D-000); y la instalación, en
[`docs/DEPLOY_TEST_UBUNTU_24_04.md`](DEPLOY_TEST_UBUNTU_24_04.md). Aquí se cuenta el conjunto.

---

## 1. Qué se protege y con qué

### 1.1 Lo que hay que proteger

- **Los datos de cada restaurante:** ventas, pagos, cortes de caja, catálogos, inventario y usuarios. Son de su
  cuenta: ninguna otra debe verlos ni cambiarlos.
- **Los datos personales** que vienen dentro de esos datos (sección 5).
- **Que lo recibido sea verdadero:** que venga de la instalación que dice enviarlo, completo, sin cambios y sin
  repetirse.
- **El servicio mismo:** que siga respondiendo, en un VPS que comparte con otros sistemas.

### 1.2 Quién participa

| Quién | Qué hace | Qué tiene |
| --- | --- | --- |
| La instalación de AD-EL POS | Firma y envía sus datos | Su par (`server_id` y llave pública), su llave privada y su licencia firmada |
| El servidor de licencias | Firma las licencias | La nube tiene solo sus **llaves públicas**. Nunca lo consulta |
| La API de la nube | Verifica y guarda | Un usuario de la base sin permiso de borrar. Ninguna llave privada |
| PostgreSQL | Guarda los datos, separados por cuenta | Escucha solo en la propia máquina |
| El panel de administración | Lo mismo que los comandos de administración, desde un navegador | El mismo usuario de la base que la API. Su propio proceso y su propia dirección (`127.0.0.1:8711`) |
| Nginx | Publica la API con HTTPS en `cloud.sicrat.com`, y el panel en `cloud-admin.sicrat.com` | Los certificados |
| El personal de AD-EL POS | Crea cuentas, sucursales y claves; desvincula; aprueba cambios de computadora | `sudo` en el VPS, y el único usuario del panel (contraseña y segundo factor) |

### 1.3 Los secretos que existen

| Secreto | Dónde vive | Quién lo puede ver |
| --- | --- | --- |
| La llave privada de cada instalación | En la computadora del restaurante, dentro del módulo de licencias de AD-EL POS | Nadie más. **La nube nunca la recibe** |
| La clave de conexión (`CLD-…`) | Se muestra una vez, al generarla | Quien la genera y quien la captura. La nube guarda solo su SHA-256 |
| La contraseña del usuario de la aplicación | `/srv/adelpos-cloud/test/shared/config.env` | Solo `root` (`0600`) |
| La contraseña del usuario dueño de la base | `/srv/adelpos-cloud/test/shared/owner.env` | Solo `root` (`0600`). La API nunca la recibe |
| La llave del certificado HTTPS | `/etc/letsencrypt`, la maneja Certbot | Solo `root` |
| La contraseña del usuario del panel | La sabe el propietario. La base guarda solo su hash argon2id (D-122) | Nadie: el hash no se puede revertir |
| El secreto del segundo factor (TOTP) | En la aplicación de códigos del propietario, y en la base (`panel.users`), tal cual: hace falta para revisar cada código | Quien lea la base con el usuario dueño, o un respaldo (4.4) |
| Los códigos de respaldo del panel | Los guarda el propietario; se muestran una sola vez. La base guarda solo su hash argon2id | Nadie |
| Las sesiones y los dispositivos recordados del panel | En cookies del navegador (`HttpOnly`, `Secure`). La base guarda solo su SHA-256 (D-123) | El navegador que las recibió |
| La elección del tema del panel (Automático, Claro u Oscuro) | En `localStorage` del navegador (D-135). No es un secreto ni un dato del negocio: es lo único que el frontend guarda en el navegador | Cualquier script de la misma página, que la CSP limita a los del propio panel |

**La nube no tiene ninguna llave privada propia:** no firma nada, solo verifica. Quien se llevara todo lo que hay
en el VPS no podría hacerse pasar por una instalación ni por el servidor de licencias.

No son secretos: las llaves públicas del servidor de licencias, ni el par de una instalación (viaja en cada
petición y está dentro de su licencia).

---

## 2. Amenazas y cómo se mitigan

| # | Amenaza | Qué la detiene, en una línea |
| --- | --- | --- |
| 2.1 | Clave de conexión robada | La clave sola no vincula: hacen falta la licencia y la llave de la instalación. Dura 24 horas y sirve una vez |
| 2.2 | Repetición de peticiones | Un desafío de un solo uso dentro de cada firma |
| 2.3 | Firma reutilizada en otro sistema o entorno | Cada mensaje firmado lleva un prefijo propio, el entorno y el host |
| 2.4 | Copia del equipo o máquina virtual restaurada | Las secuencias y las épocas descubren a dos bases enviando con la misma identidad |
| 2.5 | Respaldo restaurado | La época cambia; lo perdido se marca, nunca se borra |
| 2.6 | Licencia ajena | La licencia nombra a su instalación, y la sucursal acepta solo el `license_id` que se le registró |
| 2.7 | Una cuenta que ve datos de otra | La sucursal sale de la vinculación, no de la petición; y PostgreSQL separa las cuentas renglón por renglón |
| 2.8 | Bombas de descompresión | Se descomprime con tope, y solo después de verificar la firma |
| 2.9 | Abuso de peticiones | Límites por dirección y por instalación, tamaños y tiempos máximos, y la API sin salida directa a internet |
| 2.10 | Una computadora que se conecta sola a una sucursal ajena | Dos candados: la licencia firmada para esa computadora y la sucursal que el propietario creó con ese `license_id`. Nunca reemplaza sola a otra computadora |
| 2.11 | Alguien que entra al panel | Contraseña y segundo factor obligatorio, límite de intentos, cookies estrictas, CSRF, CSP, y cada acción en la bitácora con su IP |

### 2.1 Clave de conexión robada

**Qué podría pasar.** Alguien ve la clave que el personal de AD-EL POS le dio al restaurante y la usa para
vincular otra computadora a esa sucursal.

**Qué lo detiene.**

1. **La clave sola no basta.** Para vincular hacen falta además: una licencia firmada por el servidor de
   licencias, hecha para el par que la presenta; que el `license_id` de esa licencia sea el que se registró en
   esa sucursal; y una firma hecha con la llave privada de ese par sobre un desafío nuevo (contrato, sección 5.4).
   Quien robe la clave tendría que tener también la instalación del restaurante.
2. **Dura poco y sirve una vez.** Vence a las 24 horas (`ADELCLOUD_LINK_CODE_TTL_HOURS`) y se consume al
   vincular.
3. **No se puede adivinar.** Son 60 bits al azar, del generador seguro del sistema. Además hay límites por
   dirección IP (10 intentos de vinculación por hora, 5 rechazados por hora), y un solo código de error,
   `link_code_invalid`, que no dice si la clave no existe, venció o ya se usó.
4. **No se puede sacar de la nube.** La base guarda solo el SHA-256 de la clave, y la bitácora, solo su
   identificador. Ni un respaldo robado trae claves que sirvan.
5. **Si aun así se usara, se nota.** Cada vinculación crea la alerta `link_created`. La computadora anterior
   recibe `installation_unlinked` con el motivo `replaced`, y si sigue encendida se crea la alerta
   `replaced_installation_active`.

**Motivo.** La clave viaja por medios que la nube no controla: una llamada, un mensaje, un papel. Por eso la
seguridad no depende de ella: la clave solo dice a qué sucursal se quiere entrar. Quién puede entrar lo deciden
la licencia y la llave de la instalación.

**Límite.** En esta etapa no hay un comando para cancelar una clave ya generada: vence sola. Deja de servir
también si se suspende la cuenta.

### 2.2 Repetición de peticiones

**Qué podría pasar.** Alguien captura una petición válida, por ejemplo un lote, y la manda otra vez, igual o
cambiada.

**Qué lo detiene.**

- **Un desafío de un solo uso** (contrato, sección 4). Antes de cada petición firmada, la instalación pide un
  número al azar de 32 bytes, que entra en lo que firma. El desafío vence a los 5 minutos, sirve solo para ese
  par y ese propósito, y **se consume en el primer intento**, salga bien o mal. Consumirlo es una sola sentencia
  en la base: de dos peticiones simultáneas con el mismo desafío, pasa una.
- **La firma cubre todo lo que importa** (sección 6.2): el método, la ruta exacta, la codificación, el desafío,
  el par, la hora y el SHA-256 del cuerpo tal como viaja. Una petición capturada no se puede cambiar ni mandar a
  otra ruta.
- **Repetir un lote no hace daño.** El mismo `batch_id` con el mismo contenido responde `duplicate: true` y no
  se aplica otra vez; y cada registro lleva su versión, así que uno igual o más viejo no cambia nada.
- **HTTPS**, además de la firma. La firma protege que el contenido sea auténtico; HTTPS, que nadie lo lea en el
  camino.

**Motivo.** La protección usual contra repeticiones es una ventana de tiempo, y depende de que el reloj del
cliente esté bien. En un restaurante el reloj de la computadora puede estar mal por días: se rechazarían envíos
legítimos. Con el desafío no se depende del reloj (D-008).

### 2.3 Firma reutilizada entre sistemas o entornos

**Qué podría pasar.** La instalación firma con la misma llave ante el servidor de licencias y ante la nube.
Alguien podría presentar en un sistema una firma hecha para el otro; o en la nube de producción, una hecha para
la de pruebas.

**Qué lo detiene.**

- **Un primer renglón propio y fijo** en cada mensaje: `ADELPOS-CLOUD-V1-LINK` para vincular y
  `ADELPOS-CLOUD-V1-REQ` para las peticiones. Son distintos de los del contrato de licencias, así que ninguna
  firma sirve en el otro sistema, ni una prueba de vinculación sirve como petición (sección 3.4).
- **El entorno y el host van dentro de lo firmado.** La nube compara con **su** entorno y **su** nombre, que
  salen de su configuración (`ADELCLOUD_ENVIRONMENT`, `ADELCLOUD_PUBLIC_HOST`), nunca del encabezado `Host` de
  la petición.
- **Cada nube confía solo en las llaves de licencias de su entorno.** El servicio no arranca con un archivo de
  llaves de otro entorno. Las llaves de prueba que vienen en este repositorio, cuya parte privada es pública,
  solo se aceptan en una nube que corre en `localhost`, y nunca en `production` (D-069).
- **El mensaje no admite dobles lecturas:** son renglones en un orden fijo, y ningún valor puede traer un salto
  de línea (los formatos se validan antes de armar el mensaje).

Desde la candidata 2, el punto de venta consulta el entorno de la nube (`GET /api/health`) antes de vincularse
(sección 3.2). **Es una comodidad, no una defensa:** evita gastar un intento y permite mostrar «Esta dirección es
de otro entorno». Esa respuesta no va firmada, y lo que impide vincularse con una nube de otro entorno sigue
siendo la firma.

**Motivo.** Usar una sola llave evita poner secretos nuevos en el punto de venta (D-004), pero obliga a que cada
firma diga para qué sistema, qué entorno y qué servidor se hizo.

### 2.4 Copia del equipo o máquina virtual restaurada

**Qué podría pasar.** Se copia el disco de la computadora del restaurante, o se regresa una máquina virtual a un
punto anterior, y quedan dos bases con la misma identidad enviando a la misma sucursal. Sus datos se mezclarían.

**Qué lo descubre.**

- **Las secuencias** (sección 8.4). Cada lote lleva un número consecutivo por vinculación, época y flujo. Dos
  bases iguales usan los mismos números: cuando llega un número ya recibido con otro contenido, la respuesta es
  `409 sequence_conflict` y se crea una alerta. Un `batch_id` ya recibido con otra secuencia responde
  `409 batch_id_conflict`, también con alerta. El punto de venta detiene ese flujo y muestra «Contacta a
  soporte».
- **Las épocas** (sección 11.3). Si la copia salió de un respaldo, su época es otra. La nube lleva cuál es la
  vigente: un lote de una época anterior responde `409 epoch_superseded`, con alerta, y una época que dejó de
  ser la vigente no vuelve a serlo.
- **Una sola instalación por sucursal**, y una sola sucursal por instalación: lo exigen dos índices únicos de la
  base, no solo el programa. Vincular otra computadora reemplaza a la anterior (D-012).
- En el punto de venta, la llave privada no sale del módulo de licencias, que comprueba la identidad del equipo
  antes de firmar. Eso lo hace AD-EL POS; la nube no puede comprobarlo, y por eso tiene su propia detección.

**Motivo.** La nube no puede impedir que alguien copie un disco. Lo que sí puede es negarse a mezclar: en cuanto
ve dos historias distintas con la misma identidad, rechaza, avisa y deja de aceptar ese flujo.

**Límite.** La nube sabe que hay dos, no cuál es la buena. Lo aceptado antes del conflicto se queda, y una
persona tiene que revisarlo (`adelcloud admin alertas`).

**El mismo aviso, sin una copia.** Restaurar la **carpeta de datos completa** del punto de venta (una copia de la
carpeta, Time Machine o una instantánea de máquina virtual) regresa la base al pasado sin cambiar su época: para
la nube se ve igual que una copia, y responde `409 sequence_conflict` (sección 11.2). Si soporte confirma con el
restaurante que fue eso, la salida no es desvincular: el punto de venta empieza una época nueva a propósito, y
lo demás sigue como en 2.5.

### 2.5 Respaldo restaurado

**Qué podría pasar.** En el restaurante se restaura un respaldo. La base regresa al pasado: desaparece lo
capturado después, y sus contadores retroceden. Sin una señal, la nube rechazaría los lotes nuevos como
repetidos, o conservaría sin saberlo datos que el restaurante ya no tiene.

**Qué se hace** (sección 11; D-017, D-030, D-066).

- Cada lote lleva la **época** de la base del punto de venta, que cambia sola al restaurar un respaldo. El punto
  de venta también puede empezar una época nueva **a propósito** (sección 11.2): para la nube es lo mismo.
- Con una época nueva, la nube abre secuencias nuevas y crea la alerta `data_restored`, sea cual sea el motivo.
- Las versiones de los registros se comparan solo dentro de una época: lo que llega en la época nueva reemplaza
  a lo guardado.
- Al cerrar la carga inicial de la época nueva, lo que la nube tenía y no volvió a llegar queda marcado como
  «ya no está en el punto de venta», con la alerta `records_missing_after_restore`. **Nunca se borra solo.**
- **El historial del sistema anterior se lleva por lote** (sección 11.5; D-099). Un lote de importación que no
  llegó en la época nueva, o que el punto de venta envía como reemplazado, queda **reemplazado**, con la alerta
  `legacy_batch_replaced`. Sus filas se conservan y dejan de contar en los reportes. **Tampoco se borran.**
- Los cortes de control (sección 12) comparan los totales del punto de venta con los de la nube. Una
  diferencia crea la alerta `control_mismatch`. Desde la candidata 2 el punto de venta manda uno al día, y uno
  después de cada carga inicial.

**Motivo.** Restaurar un respaldo es legítimo y también es la forma más simple de hacer desaparecer ventas. La
nube no decide cuál de las dos cosas pasó: conserva todo, marca la diferencia y avisa. La época a propósito y el
lote reemplazado no le dan al punto de venta nada que una restauración no le diera ya: en los tres casos lo
guardado se queda, y queda una alerta.

Lo mismo, al revés: si se restaura un respaldo **de la nube**, los puntos de venta reciben `sequence_gap` y
reenvían lo que falta (guía de instalación, paso 11).

### 2.6 Licencia ajena

**Qué podría pasar.** Un restaurante sin la función `cloud` presenta la licencia de otro que sí la tiene; o una
versión vieja de la suya, de cuando la tenía.

**Qué lo detiene** (sección 15).

- **La firma del servidor de licencias**, verificada con las llaves del entorno. El verificador es el del
  contrato de licencias, copiado sin tocar y probado con sus mismos vectores (D-023).
- **La licencia nombra a su instalación.** Si el par de la licencia no es el de quien la presenta, se rechaza
  (`other_installation`).
- **La sucursal acepta solo su `license_id`**, el que se le registró al crearla (D-005, D-037). Con otro, la
  respuesta es `license_not_assigned`. Un `license_id` solo puede estar registrado en una sucursal.
- **No se puede regresar a una revisión anterior.** La nube guarda la revisión más alta de cada `license_id`, y
  rechaza una menor o la misma con otro contenido (`stale_revision`).
- **La vigencia se calcula en cada petición, con la hora de la nube** (D-007). Atrasar el reloj del punto de
  venta no alarga la función.
- Una licencia de otro producto o de otro entorno se rechaza (`other_product`, `environment_mismatch`).

**Motivo.** La nube nunca consulta al servidor de licencias: decide solo con lo que está firmado. Así no depende
de que ese servidor responda, y una licencia no vale más de lo que dice su firma.

### 2.7 Una cuenta que ve datos de otra

**Qué podría pasar.** Por un error del programa, o por una petición armada a propósito, una instalación escribe
en la sucursal de otro restaurante o lee datos de otra cuenta.

**Qué lo detiene.**

- **La sucursal no se escoge en la petición.** Un lote no trae cuenta ni sucursal. La nube las toma de la
  vinculación activa del par que firmó, y solo después de verificar la firma.
- **En esta etapa la API no entrega datos de los restaurantes.** Solo recibe. El estado (`GET /status`) devuelve
  conteos de la propia sucursal.
- **Seguridad por renglón en PostgreSQL** (D-038). Toda tabla con datos de una cuenta tiene una política que
  deja ver y cambiar solo los renglones de la cuenta fijada en la transacción. La API la fija al empezar cada
  transacción; sin fijarla, no ve ningún renglón. Lo único que puede averiguar antes de conocer la cuenta son
  dos búsquedas exactas, que devuelven solo identificadores: la vinculación de un par y la sucursal de una clave.
- **El usuario de la API no puede saltarse esa regla.** No es dueño de las tablas ni superusuario, y no tiene
  `BYPASSRLS`. Si lo fuera, la API se niega a arrancar (D-060).

**Motivo.** La seguridad por renglón es una segunda barrera que no depende de que cada consulta del programa
lleve su condición de cuenta. Si a una consulta se le olvida, la base no entrega renglones ajenos.

**Cómo se prueba** (`internal/integration/isolation_test.go`): que toda tabla con datos de cuenta tenga la
política activada y forzada; que con una cuenta fijada no se vea ni se cambie nada de otra, en ninguna tabla; que
dos restaurantes con registros del mismo identificador no se pisen; y que la cuenta no pase de una transacción a
la siguiente.

### 2.8 Bombas de descompresión

**Qué podría pasar.** Alguien manda unos kilobytes de gzip que, al descomprimirse, ocupan gigabytes y agotan la
memoria del servidor.

**Qué lo detiene** (secciones 6.3 y 16.1).

- **Primero el tamaño tal como viaja:** 4 MiB en los lotes y 64 KiB en lo demás. Se lee con ese tope, diga lo
  que diga la petición sobre su tamaño.
- **Nada se descomprime antes de verificar la firma.** Hay que tener una instalación vinculada y activa para que
  la nube descomprima un solo byte.
- **Se descomprime con tope:** como máximo 32 MiB. Al pasarse, la nube deja de leer y responde
  `413 payload_too_large`.
- **Un solo nivel y una sola ruta:** solo los lotes admiten `gzip`. Otra codificación responde `415`.
- **El contenido también tiene tope:** de 1 a 5000 registros por lote, y 32 niveles de objetos y listas.
- Por fuera: Nginx no deja pasar más de 5 MB, y el servicio tiene un tope de memoria (1 GB) que protege a los
  demás sistemas del VPS (D-084).

**Motivo.** El tope de 32 MiB es ocho veces el tamaño comprimido: suficiente para un lote real de 5000 registros
y poco para hacer daño. Se prueba con una bomba de verdad (`TestDecompressionBomb`).

### 2.9 Abuso de peticiones

**Qué podría pasar.** Alguien llena el servicio de peticiones para tumbarlo, para adivinar claves o para dejar
sin turno a una instalación.

**Qué lo detiene** (sección 16.2; D-056, D-057, D-058).

| Qué | Límite |
| --- | --- |
| Desafíos, por dirección IP | 60 por minuto |
| Desafíos, por instalación | 120 por minuto |
| Vinculaciones, por dirección IP | 10 por hora |
| Vinculaciones rechazadas, por dirección IP | 5 por hora |
| Peticiones firmadas, por instalación | 120 por minuto |

- Al pasarse, la respuesta es `429 rate_limited` con `Retry-After`. Para un punto de venta no es un error:
  espera y continúa.
- **El límite por instalación se cuenta después de verificar la firma.** Quien no tiene la llave no puede
  gastarle sus peticiones a una instalación.
- **La dirección del cliente no se puede falsear.** La API solo escucha en la propia máquina; toma la dirección
  de `X-Forwarded-For` únicamente si la petición viene de Nginx (`ADELCLOUD_TRUSTED_PROXIES`), y Nginx escribe
  ahí la dirección real, descartando lo que el cliente haya puesto (D-083).
- **Lo que no lleva firma cuesta poco.** Pedir un desafío es un renglón pequeño, que la limpieza diaria borra
  cuando ya venció. Al vincular, el formato, el desafío y la firma se revisan antes de buscar la clave o de
  verificar la licencia.
- **Tiempos y tamaños máximos:** encabezados de 16 KiB, 10 segundos para recibirlos, 2 minutos para el cuerpo y
  150 segundos de trabajo por petición. En la base, 30 segundos de espera por un candado.
- **Todo dato va a la base como parámetro,** nunca dentro del texto de una sentencia.

**Motivo.** Los límites son amplios para una instalación real (una carga inicial avanza a un lote por segundo) y
estrechos para quien quiere probar claves: con 5 rechazos por hora y 60 bits de azar, adivinar una no es viable.

**Límites aceptados.**

- **Los desafíos de una instalación los puede gastar otro.** Pedir un desafío no lleva firma. Quien conozca el
  par de una instalación podría pedir sus 120 por minuto y dejarla sin desafíos. El efecto es un retraso: sus
  lotes se quedan en su cola y no se pierde nada. Se nota porque esa instalación recibe `429`, y se corta
  bloqueando la dirección en Nginx o en el cortafuegos.
- **Los límites viven en la memoria del servicio** y son por dirección. Se reinician al reiniciar la API, y no
  detienen un ataque desde miles de direcciones: para eso haría falta una protección de red por delante.
- **Quien conozca el par de una instalación puede saber si está vinculada:** al pedir un desafío, la respuesta
  distingue entre nunca vinculada, vinculada y desvinculada (con su fecha y su motivo). No revela ningún dato
  del restaurante.

### 2.10 La conexión automática: entrar sin clave

**Qué podría pasar.** Una computadora se conecta, sin clave de conexión, a una sucursal que no es la suya; o
reemplaza a la computadora que ya envía los datos de una sucursal.

**Qué lo detiene** (contrato, sección 5 bis; D-126 a D-129 y D-138 a D-144).

1. **Dos candados, que pone gente distinta.** La conexión automática exige las dos cosas a la vez:
   - **la licencia**, que firma el servidor de licencias: vigente, hecha para **el par que la presenta**, con la
     función `cloud` activa o en su gracia. Quien la presenta prueba, con una firma sobre un desafío nuevo, que
     tiene la llave privada de ese par. Una licencia copiada de otra computadora no sirve: nombra a su par;
   - **la sucursal**, que crea el propietario de AD-EL POS con **ese** `license_id`. Sin esa sucursal, la nube
     responde `branch_not_ready` y no vincula. Si existe, pero ella o su cuenta están suspendidas, responde
     `account_suspended` (D-139): quien llega a esa comprobación ya probó que tiene una licencia de ese
     `license_id` para su par, así que decírselo no le enseña nada a un desconocido. Con clave, la suspensión se
     sigue escondiendo detrás de `link_code_invalid`.

   Es la misma prueba que pide la vinculación con clave (2.1, punto 1), sin la clave. La clave solo decía a qué
   sucursal se quería entrar; aquí lo dice el `license_id`, que el propietario registró.
2. **Nunca reemplaza sola a otra computadora.** Si la sucursal ya está conectada desde otra instalación, la nube
   responde `replacement_pending_approval`, guarda una solicitud y crea la alerta `link_replacement_requested`. El
   propietario la aprueba o la rechaza en el panel; la aprobación vale solo para **ese** par y por 7 días. Mientras
   tanto, la computadora conectada sigue enviando. Para decidir, el panel muestra en cada solicitud el `server_id`,
   la versión, la revisión y el `activation_id` de la licencia presentada (junto a la revisión de la computadora
   vinculada: una mayor delata una transferencia) y la dirección IP de la petición (D-141 y D-144).
3. **Se apaga por sucursal.** Cada sucursal tiene la bandera «Conexión automática». Desvincular desde la nube la
   apaga: una computadora que el propietario desconectó a propósito no vuelve a entrar sola. Con la bandera
   apagada solo sirve la clave.
4. **Una persona acepta en el punto de venta.** La consulta no vincula ni escribe nada; muestra la cuenta y la
   sucursal, y el punto de venta vincula solo cuando alguien acepta el aviso (contrato, sección 5 bis.1). Con
   `replacement_pending_approval` la consulta también trae el destino (D-142): «Pedir el cambio» vincula en el
   acto si la otra computadora se desconectó antes, así que la persona debe ver a dónde irán sus datos. No expone
   nada nuevo: la consulta solo llega ahí con una licencia de ese `license_id` para su par, la misma información
   que ya da `ready`.
5. **Firmas que no se mezclan.** La consulta y la vinculación firman mensajes con su propio primer renglón,
   distinto del de la vinculación con clave: una firma de una no sirve para otra (2.3).
6. **Límites.** La consulta, 60 por hora por dirección IP; la vinculación comparte los de la vinculación con clave
   (10 por hora, 5 rechazadas por hora). Se nota igual: cada vinculación crea la alerta `link_created`, que dice
   que fue automática.

**Motivo.** Sin clave, el restaurante se conecta solo al contratar, sin esperar a que alguien le dicte un código.
Lo que de verdad protege a la vinculación con clave (la licencia y la llave de la instalación) sigue igual, y lo
que la clave aportaba (a qué sucursal) lo aporta el propietario al crear la sucursal.

**Límites aceptados.**

- **El `license_id` lo escribe el propietario.** Si se equivoca y registra el de otro cliente, la instalación
  dueña de esa licencia podría conectarse a la sucursal equivocada. Antes de aceptar, su pantalla le muestra el
  nombre de la cuenta y de la sucursal; y la vinculación deja la alerta `link_created`.
- **La consulta le dice a quien tiene la licencia** el nombre de su cuenta y de su sucursal. Es lo que se le
  muestra para que acepte; quien no tiene la llave del par no recibe nada (su firma falla antes).

### 2.11 El panel de administración

**Qué podría pasar.** Alguien entra al panel y crea sucursales, genera claves, desvincula computadoras o aprueba
un cambio de computadora; o hace que el navegador del propietario lo haga por él.

**Qué lo detiene** (D-116 a D-125, D-130).

| Medida | Cómo |
| --- | --- |
| **Un solo usuario** | Se crea solo desde la terminal del VPS (`panel-usuario-crear`), y no puede haber otro. No hay registro ni recuperación por correo |
| **Contraseña** | De 12 a 200 caracteres. Se guarda con argon2id (64 MiB, 3 pasadas): un respaldo robado no la revela |
| **Segundo factor obligatorio** | TOTP de 6 dígitos (RFC 6238). La primera vez, el panel no deja pasar sin activarlo. Un código ya usado no sirve otra vez |
| **10 códigos de respaldo** | De un solo uso, guardados como hash; se muestran una vez. Regenerarlos pide la contraseña |
| **«Recordar este dispositivo 30 días»** | Solo se salta el código, nunca la contraseña. Se ven en el panel (navegador, último uso, IP) y se quitan uno por uno o todos |
| **Sesiones** | Vencen a las 12 horas sin uso (a los 15 minutos si falta el código). Cambiar la contraseña o restablecer el segundo factor cierra todas y olvida todos los dispositivos |
| **Límite de intentos** | Al quinto fallo de contraseña o de código en 15 minutos, por IP o por correo, 15 minutos de espera sin revisar nada. Los fallos y los bloqueos quedan en la bitácora y crean una alerta |
| **Cookies** | `__Host-…`, `HttpOnly`, `Secure`, `SameSite=Strict`, sin dominio. Un token nuevo cada vez que la sesión avanza de paso |
| **CSRF** | Todo lo que cambia algo exige el token de la sesión en un encabezado, JSON, y el mismo origen |
| **Encabezados** | CSP estricta (`script-src 'self'` y `style-src 'self'`, sin `unsafe-inline`; `frame-ancestors 'none'`), `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `nosniff`, aislamiento de origen (`Cross-Origin-Opener-Policy` y `-Resource-Policy`), `Permissions-Policy`, HSTS (Nginx) y `noindex` (`X-Robots-Tag` y `robots.txt`) |
| **Acciones peligrosas** | Suspender una cuenta, desvincular, cambiar la licencia de una sucursal vinculada y aprobar un cambio de computadora piden escribir el nombre. Rechazarlo solo pide confirmar: no cambia nada que ya funcione |
| **Bitácora** | Todo queda en `panel.audit`, con la IP y el navegador: entradas, fallos, consultas y acciones. Lo que cambia una cuenta queda además en `ops.audit`, como `panel:<correo>` |
| **Separado de la API** | Otro proceso, otra dirección local y otro sitio de Nginx: ninguna ruta del panel existe en `cloud.sicrat.com`, ni al revés. Un problema del panel no detiene la recepción de datos |
| **La misma separación por cuenta** | Usa el usuario de la base de la API, sin permiso de borrar, y lee cada cuenta dentro de su propia transacción, con la seguridad por renglón (2.7; D-118) |

**Motivo.** El panel puede hacer lo mismo que `sudo` en el VPS con los datos de las cuentas, desde cualquier
lugar: la contraseña sola no basta, y lo que se haga queda a la vista.

**Límites aceptados.**

- **Sin restricción por IP:** el propietario no tiene una dirección fija. La defensa es el segundo factor y el
  límite de intentos.
- **Quien conozca el correo puede bloquear al propietario 15 minutos,** fallando cinco veces (D-124). Desde la
  terminal del VPS se puede seguir administrando.
- **Un solo usuario, sin roles.** Quien entra puede todo lo que hace el panel.
- **El secreto del segundo factor está en la base** (1.3): quien se llevara la base y además supiera la
  contraseña podría generar códigos. La contraseña no se puede sacar del hash.
- **El panel no ve el contenido de los registros:** muestra conteos, estados y problemas, igual que los comandos de
  administración (5.3).

---

## 3. Otras medidas del servidor

### 3.1 Dos usuarios de la base y dos archivos de configuración

La API usa un usuario que **no puede borrar** en ninguna tabla, que en la bitácora solo puede agregar renglones
(no leerlos ni cambiarlos) y que solo ve la cuenta fijada en cada transacción. Las migraciones, la limpieza diaria
y los comandos de administración usan el usuario dueño, cuya contraseña está en otro archivo que la API nunca
recibe (D-059, D-079).

**Motivo.** Si alguien lograra ejecutar una consulta con la conexión de la API, no podría borrar datos, leer los
de otra cuenta ni borrar su rastro.

### 3.2 El servicio, encerrado

En el VPS, la API corre con un usuario sin privilegios y con las protecciones de systemd: todo el disco de solo
lectura, sin acceso a `/home`, sin permisos especiales, solo las llamadas al sistema de un servicio normal y la
red limitada a la propia máquina (D-084). PostgreSQL escucha solo en `localhost`, y la API también (D-058). El
panel corre igual, en su propio servicio, con las mismas protecciones y su propio tope de memoria.

**Motivo.** La API es lo único que recibe datos de internet. Si tuviera una falla, quien la aprovechara quedaría
dentro de un proceso que no puede escribir en disco ni conectarse a otro lado.

Estas unidades de systemd **no se pudieron ejecutar** al escribirlas (no hay systemd en macOS). La guía de
instalación las comprueba paso a paso en el VPS.

### 3.3 Lo que se anota y lo que no

- **La API** anota, de cada petición: el método, la ruta, el estado, el código de error, los milisegundos, la
  dirección IP y el `server_id`. **Nunca** anota cuerpos, firmas, claves de conexión ni licencias.
- **El panel** anota, de cada petición: el método, la ruta, el estado, el código de error, los milisegundos y la
  dirección IP. **Nunca** anota contraseñas, códigos, cookies ni tokens.
- **PostgreSQL** anota las sentencias lentas, pero **nunca los valores de sus parámetros** (D-082). Como todos
  los datos viajan como parámetros, su registro no guarda datos de los restaurantes.
- **Las contraseñas de la base** se crean con una sesión que no registra las sentencias con error (D-081).

### 3.4 Lo que nunca se envía y lo que nunca se guarda

- El contrato prohíbe enviar contraseñas, PIN, hashes, llaves y tokens (sección 9.2), y lista lo que nunca sale
  del punto de venta: sesiones, permisos, la licencia y sus desbloqueos ya usados, el contenido de `identity/`
  (sección 9.8).
- **Dos tablas viajan solo en parte** (sección 9.5, desde la candidata 2): de `restaurant_item_versions` no viaja
  `request`, la petición con que se capturó cada partida; y de `cash_shift_reports` no viaja `snapshot`, el
  documento completo del corte de caja. Las indicaciones de preparación de cada partida **sí viajan**, dentro de
  `quote_line` (5.1).
- **La identidad reservada de soporte no viaja** (sección 9.4): ni el usuario marcado con `users.support` ni el
  rol marcado con `roles.reserved`.
- Si aun así llega una columna prohibida, por un error del punto de venta, **la nube no la guarda en ningún
  lado:** el registro va a cuarentena sin su contenido (D-028, D-065), y el cuerpo original de ese lote tampoco
  se guarda (D-086). Lo comprueba `TestForbiddenColumnIsNotKeptAnywhere`, que busca el valor en todas las tablas.
- Si llega una columna que el contrato **excluye** de su tipo (`request`, `snapshot` y las demás de la lista
  `excluded` de `schemas/record-types.json`), **la nube la descarta sin guardarla** (sección 8.6 del contrato,
  desde la `1.0.0`; D-108). El registro se aplica sin esa columna; si va a cuarentena por otro motivo, va sin su
  contenido (D-111); el cuerpo original de ese lote tampoco se guarda (D-112); y queda la alerta
  `excluded_columns_dropped`, con los tipos y las columnas, nunca sus valores (D-114). Lo comprueba
  `TestExcludedColumnIsNotKeptAnywhere`, que busca el valor en todas las tablas, incluido el cuerpo de los lotes.

**Límite.** La nube reconoce por su nombre las columnas prohibidas (sección 9.2) y las excluidas de cada tipo. Una
columna que el contrato **no conoce** se sigue aceptando y guardando, para que AD-EL POS pueda agregar columnas
sin romper la sincronización (sección 8.6). Y que la identidad reservada de soporte no viaje **lo cumple el punto
de venta**: la nube no guarda las columnas `support` ni `reserved`, con las que podría reconocerla. El
serializador de AD-EL POS solo lee las columnas de `schemas/record-types.json` (guía de integración, 4.3).

### 3.5 Respaldos

El respaldo diario lo hace el usuario `postgres` del sistema y queda en una carpeta que solo él (y `root`) puede
leer: `postgres:postgres`, `0700`. Se comprueba antes de darlo por bueno y se conserva 14 días (D-104, que
sustituye a D-080).
Trae todos los datos, también los personales.

**Por qué `postgres` y no `root`.** Ese usuario ya puede leer toda la base, así que ser dueño de los respaldos no
le da nada nuevo. Y así el respaldo corre sin ningún privilegio y sin cambiar de usuario: su unidad de systemd no
conserva ninguna capacidad, tiene todo el disco de solo lectura menos esa carpeta y no puede usar la red.

**Límites aceptados en el entorno `test`:** los respaldos están **en el mismo VPS** (si se pierde el disco, se
pierden con él) y **no están cifrados**. Antes de producción hace falta una copia fuera del VPS, cifrada.

### 3.6 El repositorio es público

No entra ningún secreto: solo ejemplos de configuración, sin contraseñas. `.gitignore` deja fuera los archivos
`.env` y la carpeta local de pruebas. Las llaves privadas que sí están en el repositorio son las de prueba del
contrato, públicas a propósito, y una nube real no confía en ellas (sección 2.3).

### 3.7 Bitácora y alertas

- **La bitácora** (`ops.audit`) guarda cada comando de administración con quien lo ejecutó (el usuario que llamó
  a `sudo`, o `panel:<correo>` si fue desde el panel), y cada vinculación, desvinculación y licencia entregada.
- **La bitácora del panel** (`panel.audit`) guarda todo lo que pasa en el panel, con la IP y el navegador
  (2.11). Se ve en el mismo panel (**Más › Bitácora del panel**).
- **Las alertas** (anexo A del contrato) son lo que la nube observa: una vinculación nueva, una copia del equipo,
  un respaldo restaurado, un corte que no cuadra, un reloj mal puesto, una computadora que pide reemplazar a
  otra. Se consultan en el panel (**Alertas**) o con `sudo adelcloud-test admin alertas`. Los fallos y bloqueos
  del acceso al panel son alertas del panel (`panel_access_failed`, `panel_access_locked`; D-121).

**Límite.** En esta etapa nadie recibe un aviso: las alertas hay que consultarlas. Avisar al dueño del
restaurante es trabajo de una etapa posterior.

---

## 4. Limitaciones aceptadas

Son riesgos que se conocen y que en esta etapa se decidió no resolver, con el motivo.

### 4.1 El retiro anticipado de `cloud`

La nube solo sabe de una licencia lo que su instalación le entregó. Si a una licencia se le quita la función
`cloud` **antes** de su fecha de vencimiento, la nube sigue aceptando los envíos de esa sucursal hasta que reciba
la revisión nueva o hasta que venza la que tiene (contrato, sección 15.5).

**Por qué se acepta.** La alternativa es que la nube consulte al servidor de licencias, y se decidió que no
dependa de él (D-007). El daño es acotado: la nube recibe datos de más por un tiempo; nadie ve nada que no deba.

**Cómo se reduce.** El punto de venta entrega cada revisión nueva en cuanto la recibe. Y si hace falta cortar
antes, el personal de AD-EL POS desvincula la sucursal o suspende la cuenta (sección 6).

### 4.2 La llave privada robada de una instalación

Con la llave privada de una instalación se pueden mandar datos falsos a **su** sucursal. A ninguna otra: la llave
solo abre la vinculación de su par.

**Por qué se acepta.** La nube no tiene forma de distinguir una firma legítima de otra hecha con la misma llave.
Proteger esa llave es tarea del punto de venta.

**Cómo se reduce.**

- **Se corta desvinculando:** `sudo adelcloud-test admin desvincular --sucursal <id>`. Desde ese momento el par
  recibe `installation_unlinked`, también al pedir un desafío. Para volver hace falta una clave nueva.
- **Suele notarse:** si la instalación verdadera y la falsa envían a la vez, sus secuencias chocan
  (`sequence_conflict`), y los cortes de control dejan de cuadrar (`control_mismatch`).

Lo que se haya recibido con la llave robada se queda en la nube: no hay una limpieza automática.

### 4.3 La hora del punto de venta solo genera avisos

La nube **nunca rechaza nada por la hora**. Compara la del punto de venta con la suya, y con más de 24 horas de
diferencia (`ADELCLOUD_CLOCK_WARNING_HOURS`) responde con un aviso y crea la alerta `clock_skew` (sección 14).

**Por qué se acepta.** Rechazar por la hora dejaría sin sincronizar a un restaurante con el reloj mal puesto, que
es justo el que más necesita que le avisen (D-009).

**Consecuencia.** Las fechas de los registros son las que puso el punto de venta. Con el reloj mal, sus reportes
tendrán fechas equivocadas. Lo que no depende de esa hora: la vigencia de la licencia y el vencimiento de los
desafíos y de las claves, que usan la hora de la nube.

### 4.4 Otras limitaciones de esta etapa

| Limitación | Dónde se explica |
| --- | --- |
| Los desafíos de una instalación los puede gastar quien conozca su par | 2.9 |
| Los límites de peticiones viven en memoria y son por dirección | 2.9 |
| Una clave de conexión generada no se puede cancelar: vence sola | 2.1 |
| Ante una copia del equipo, la nube avisa pero no sabe cuál es la buena | 2.4 |
| Los respaldos están en el mismo VPS y sin cifrar | 3.5 |
| Las alertas no se envían a nadie: hay que consultarlas | 3.7 |
| El límite de revinculación (`relink_too_soon`) está reservado y apagado | D-013 |
| El VPS es compartido: quien tenga `root` ahí lo tiene todo | — |
| Los datos se guardan sin cifrar dentro de la base. El cifrado del disco depende del proveedor del VPS | — |
| No hay un comando para borrar los datos de una cuenta | 5.4 |
| La nube guarda una columna que el contrato no conoce, y no reconoce la identidad reservada de soporte | 3.4 |
| La nube no guarda ni comprueba que el dueño aceptó el aviso antes de conectar | 5.4 |
| Un `license_id` mal escrito al crear una sucursal la abre a la conexión automática de otra licencia | 2.10 |
| El panel no tiene restricción por IP, y quien conozca el correo puede bloquearlo 15 minutos | 2.11 |
| El panel tiene un solo usuario, sin roles | 2.11 |
| El secreto del segundo factor está en la base | 1.3 y 2.11 |

---

## 5. Privacidad

### 5.1 Qué datos personales guarda la nube

Por decisión del propietario, el punto de venta envía los datos de las cuentas completos (D-018). Al revisar la
candidata 1, AD-EL POS propuso dejar de enviar las notas de las cuentas (el cambio C13), y el propietario
decidió que se sigan enviando (D-088): quien entra a la nube es el mismo dueño del negocio, que ya ve esos datos
en su punto de venta. La nube guarda:

| De quién | Qué | En qué registros |
| --- | --- | --- |
| **Clientes del restaurante** | Nombre, teléfono y notas de la cuenta | `restaurant_accounts` (`customer_name`, `phone`, `name`, `notes`) y `open_accounts` (la foto de las cuentas abiertas) |
| **Clientes y empleados** | Lo que el personal escriba en textos libres: motivos, referencias, comentarios e indicaciones de preparación de los productos | Entre otros: `payments.reference`, `payment_refunds.reason`, `account_adjustments.reason`, `cash_operations.notes`, `cash_closure_comments.comment`, `unit_cancellation.reason`, y `restaurant_item_versions.quote_line` (`notes` y `quick_notes`, en la partida y en cada componente) |
| **Empleados** | Nombre de usuario y nombre para mostrar | `users` (`username`, `display_name`, `short_name`). **Nunca** su contraseña ni su PIN |
| **Empleados (historial anterior)** | Nombre del cajero | `legacy_sales` y `legacy_cash_shifts` (`cashier_name`) |
| **Empleados** | Quién hizo cada operación | Los identificadores de usuario en ventas, cancelaciones, ajustes y cortes (quién autorizó, quién canceló, quién cerró, quién hizo cada corte de caja parcial) |
| **El negocio** | Teléfono, correo y domicilio | `establishment` |
| **El dueño** | El correo de contacto de la cuenta | Lo captura el personal de AD-EL POS al crear la cuenta |
| **La instalación** | Su dirección IP y su `server_id` | El registro del servicio (el diario de systemd) |

De los dos tipos que agregó la candidata 2, uno sí trae un texto libre: `restaurant_item_versions` lleva, dentro
de `quote_line`, las indicaciones de preparación que el personal escribe en cada partida. El propietario decidió
que se envíen, con el mismo criterio que las notas de las cuentas (D-107). `cash_shift_reports` viaja sin el
documento del corte (3.4). La nube no revisa el contenido de `quote_line` (la cotización de cada partida:
producto, variante, categoría y complementos, con esas indicaciones).

### 5.2 Dónde quedan y cuánto tiempo

| Dónde | Cuánto tiempo |
| --- | --- |
| Los registros (`facts.records`) | Sin límite. La nube no borra nada por su cuenta, ni lo que el punto de venta borró o perdió: lo marca |
| El cuerpo original de cada lote | 30 días (`ADELCLOUD_RAW_BATCH_RETENTION_DAYS`) |
| La cuarentena: el contenido de los registros rechazados, hasta 64 KiB cada uno | Sin límite |
| Los respaldos | 14 días |
| El registro del servicio | Lo que conserve el diario de systemd del VPS |

### 5.3 Quién puede verlos

En esta etapa, **solo el propietario de AD-EL POS**: quien tiene `sudo` en el VPS y el único usuario del panel.
No hay portal, y la API no entrega datos de los restaurantes. Los comandos de administración y el panel muestran
conteos, estados y problemas, no el contenido de los registros: para verlo hay que consultar la base con el
usuario dueño.

### 5.4 El aviso antes de conectar, y lo que queda pendiente

**El aviso ya está decidido (D-089).** En esta versión no hay un documento formal de privacidad. AD-EL POS
muestra un aviso en su pantalla «Reportes en línea», antes de conectar la sucursal, y el dueño lo acepta ahí.
Dice qué datos se guardan en la nube (los de 5.1: entre ellos, el nombre, el teléfono y las notas de los
clientes, y los nombres de usuario de los empleados), quién los ve y que se puede desconectar. Su contenido está
en la guía de integración (1.4); la redacción final es del propietario.

- **La nube no hace nada por ese aviso:** no guarda ni comprueba la aceptación. Que se muestre antes de que salga
  el primer registro depende de AD-EL POS.
- **Por qué ahí:** el dueño decide enviar sus datos en esa pantalla; es el lugar donde el aviso le sirve.

Lo que sigue pendiente del propietario:

- **En las etapas del portal habrá que decidir qué usuarios pueden verlos.** Por ejemplo, si un gerente ve los
  teléfonos de los clientes o solo los totales.
- **No hay un comando para borrar los datos de una cuenta,** ni los de una persona. Si un restaurante lo pide,
  hoy se haría a mano, con el usuario dueño de la base, y los respaldos lo conservarían hasta 14 días más. Hay
  que definir el procedimiento antes de producción.
- **Cuánto tiempo se conservan los datos** de un restaurante que deja el servicio. Hoy, sin límite.

---

## 6. Si algo pasa

Todos los comandos se corren en el VPS. Cada uno queda en la bitácora.

| Qué pasó | Qué hacer |
| --- | --- |
| Se sospecha que robaron la llave de una instalación, o que hay una copia del equipo enviando | `sudo adelcloud-test admin desvincular --sucursal <id>`. Después, una clave nueva para la computadora buena: `sudo adelcloud-test admin clave-generar --sucursal <id>` |
| Una cuenta no debe seguir enviando | `sudo adelcloud-test admin cuenta-suspender --cuenta <id>`. Todas sus peticiones firmadas responden `account_suspended` |
| Se le dio una clave de conexión a quien no era | Vence sola en 24 horas, y no sirve sin la licencia y la llave del restaurante (2.1). Revisar `admin alertas`: una vinculación inesperada aparece como `link_created` |
| Aparece `sequence_conflict`, `batch_id_conflict` o `epoch_superseded` | Hay dos bases enviando con la misma identidad (2.4). Averiguar con el restaurante cuál es la buena antes de desvincular. Si lo que pasó fue que se restauró la carpeta de datos completa, no hay dos bases: el punto de venta empieza una época nueva a propósito |
| Aparece `legacy_batch_replaced` | Un lote del historial anterior dejó de contar: el restaurante importó el historial otra vez, o restauró un respaldo anterior a esa importación (2.5). No se borró nada. `sudo adelcloud-test admin registros --sucursal <id>` muestra el estado de cada lote |
| Aparece `control_mismatch` | Lo que tiene la nube no coincide con el punto de venta. Revisar la alerta: dice qué tabla y qué totales |
| Se filtró una contraseña de la base | Cambiarla: anexo C de la guía de instalación |
| Una dirección está abusando del servicio | Bloquearla en Nginx o en el cortafuegos del VPS. La dirección está en el registro: `journalctl -u adelcloud-test-api` |
| Se perdieron o se dañaron datos de la nube | Restaurar el respaldo: paso 11 de la guía de instalación |
| Se sospecha que alguien conoce la contraseña del panel | `sudo adelcloud-test admin panel-contrasena`: cierra todas las sesiones y olvida los dispositivos. Revisar **Más › Bitácora del panel** |
| Se perdió el teléfono del segundo factor | Entrar con un código de respaldo y quitar los dispositivos recordados. Sin códigos: `sudo adelcloud-test admin panel-2fa-restablecer` |
| Hay que cerrar el panel de inmediato | `sudo systemctl stop adelcloud-test-panel.service`. La API sigue recibiendo datos |
| Llega una solicitud de cambio de computadora que nadie esperaba | Rechazarla en el panel y, si se repite, apagar la conexión automática de esa sucursal (2.10) |

Para ver qué pasó: `sudo adelcloud-test admin alertas --todas` y `sudo adelcloud-test admin listar`.
