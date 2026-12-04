# ADEL POS Cloud — Requisitos del servicio de reportes en línea

Documento para arrancar el proyecto del servicio en la nube, en su propia conversación y su propio repositorio, igual que el servidor de licencias. Lo escribió quien coordina AD-EL POS a partir de las decisiones del propietario (30/11/2026; versión 3 del 02/12/2026, con el servidor de licencias v1.1.1 ya instalado). En el servidor de licencias la función se llama **ADEL POS Cloud**.

**Este cambio toca tres sistemas:**

- el **servicio en la nube** (este proyecto, nuevo);
- el **servidor de licencias**, para cobrar la función (§7);
- **AD-EL POS**, para el envío.

**Responsabilidades:**

- **El servicio en la nube** se construye en ese proyecto, junto con el **contrato** entre la nube y AD-EL POS.
- **El envío desde el punto de venta** se hace después, en una etapa de AD-EL POS, siguiendo ese contrato.

---

## 1. Qué es

- **Para qué sirve:** el dueño de un restaurante consulta sus reportes desde el teléfono o la computadora, desde cualquier lugar.
- **Cómo llegan los datos:** el servidor del restaurante (AD-EL POS, en la red local) **envía** sus datos cada 5 minutos a un servicio en la nube, en el VPS de `sicrat.com`.
- **Qué consulta el dueño:** solo la nube. **Nunca el servidor del restaurante**, que no se abre a internet.
- **Solo para ver:** desde la nube no se modifica nada, ni en la nube ni en el restaurante.
- **Varios restaurantes:** un mismo servicio recibe los datos de todos los restaurantes registrados (multi-cliente).
- **Se cobra aparte:** el restaurante lo tiene o no lo tiene (§7).

---

## 2. Contexto de AD-EL POS

Lo que el proyecto de la nube necesita saber del punto de venta:

- **Servidor del restaurante:** Go + PostgreSQL, en una Mac o una PC Windows dentro del restaurante. Las terminales de escritorio, las tabletas de meseros y las pantallas de cocina se conectan a él por la red local.
- **Identidad de cada instalación:**
  - un `server_id`;
  - una **llave Ed25519 de licencias** en `identity/`, creada al instalar, que nunca sale de la computadora.
  - Con esa llave, la instalación ya prueba su identidad ante el servidor de licencias (contrato de licencias V1.0, prueba de posesión).
- **Licencia:** cada instalación tiene una licencia firmada (JWS EdDSA) emitida por `licensing.sicrat.com`, con su plan, sus cupos, su vencimiento y su destinatario (`server_id`). El punto de venta la verifica sin internet con las llaves públicas del entorno.
- **Contrato de licencias vigente: v1.1.1**, en el repositorio `https://github.com/eliver-perez/adelpos-license-server`, etiqueta `v1.1.1` (contrato con su Anexo B, `contracts/v1/` con el verificador de referencia en Go y sus casos de prueba, y `docs/INTEGRACION_ADEL_POS.md`). **La nube debe leer ese contrato**: verifica licencias con él.
- **El servidor de licencias corre en el mismo VPS** (Ubuntu 24.04, PHP 8.3, MySQL; ver su `DEPLOY_UBUNTU_24_04.md`). La nube es un servicio aparte con su propia base, aunque comparta el VPS.
- **Puede pasar días sin internet.** El envío debe aguantar cortes largos sin perder ni duplicar datos.
- **Día comercial y zona horaria:**
  - cada restaurante tiene su zona horaria (el primero, `America/Matamoros`);
  - el día comercial cierra a las **05:00**: las ventas de la madrugada cuentan para el día anterior.
  - Los reportes de la nube deben respetar las dos cosas.
- **Lo que ya sabe calcular el punto de venta** (sirve de referencia para que las cifras coincidan):
  - ventas reconocidas por cuenta, con mesa (o unión de mesas, «Mesa 5 + 6») y mesero;
  - cobros por forma de pago;
  - turnos y cortes de caja con su diferencia;
  - cancelaciones y descuentos;
  - inventario y compras.
  - **Las cifras de la nube deben coincidir con las del punto de venta.**

---

## 3. Dominios

| Subdominio (propuesta) | Para quién | Qué es |
| --- | --- | --- |
| `pos.sicrat.com` | Los restaurantes | El portal donde el dueño y sus usuarios ven los reportes. |
| `admin-pos.sicrat.com` | El propietario de AD-EL POS | El panel de administración: cuentas, sucursales, sincronizaciones, respaldos. |
| La API de envío | Los servidores de los restaurantes | Por ejemplo `pos.sicrat.com/api`; lo decide el proyecto. |

- **Todo con TLS.**
- **El panel de administración:** con segundo factor desde el principio, y de preferencia restringido por IP.

---

## 4. Cuentas

### 4.1 Alta

1. **El propietario de AD-EL POS crea la cuenta** en el panel de administración, con el **correo electrónico** del dueño del restaurante. Por ahora solo correo; el número de teléfono queda para después.
2. **El sistema manda un correo de confirmación** con un enlace. La cuenta no se puede usar hasta confirmarla.
3. **Contraseña:** **nunca se manda una contraseña por correo.** El enlace de confirmación lleva a **crear su contraseña**; con eso la cuenta queda lista. El enlace es de un solo uso y vence; se puede reenviar desde el panel.
4. Recuperar la contraseña por correo, con un enlace de un solo uso que vence.

### 4.2 Usuarios de una cuenta

- **La cuenta principal** (el dueño) ve todo y administra lo de su cuenta: sucursales, claves de conexión y usuarios.
- **Hasta 2 usuarios adicionales** por cuenta, dados de alta por el dueño con su correo (mismo proceso de confirmación).
- **Permisos sencillos** por usuario adicional:
  - **qué sucursales ve** (todas o algunas);
  - **qué secciones ve**: Ventas (siempre), **Finanzas** (cortes, formas de pago, diferencias), **Inventario**, **Cancelaciones y descuentos**.
- Sin más niveles de permisos en esta versión.

### 4.3 Seguridad de las cuentas

- Contraseñas con hash fuerte (Argon2id o bcrypt).
- Límite de intentos y bloqueo temporal.
- Sesiones que vencen.
- Aviso por correo de un acceso nuevo.
- Registro de accesos visible para el dueño.

---

## 5. Conexión segura entre el punto de venta y la nube

### 5.1 Clave de conexión

- **En el portal**, el dueño agrega una sucursal y obtiene una **clave de conexión** para copiar, por ejemplo `RPT-XXXX-XXXX-XXXX`.
- La clave es **de un solo uso** y **vence** (propuesta: 24 horas).
- **En el punto de venta**, el administrador la pega en Configuración › Reportes en línea.

### 5.2 Vinculación (una sola vez)

El servidor del restaurante manda a la nube:

- la clave de conexión;
- su `server_id`;
- la **llave pública** de su llave Ed25519 de licencias;
- su **licencia firmada vigente** (el JWS);
- una **prueba de posesión** de la llave: firma de un desafío de la nube, como en el contrato de licencias.

La nube comprueba:

1. la clave es válida, no se usó y no venció;
2. la firma de la licencia (la nube confía en las llaves públicas del servidor de licencias de su entorno);
3. que el destinatario de la licencia es ese `server_id`;
4. que la licencia incluye **Reportes en línea** (§7);
5. la prueba de posesión;
6. que esa instalación no está ligada ya a otra sucursal.

Si todo cuadra, **liga la instalación a esa sucursal** y guarda su llave pública. **La clave de conexión ya no sirve para nada.**

### 5.3 Cada envío

- **Firmado con la llave de la instalación:** la firma cubre el cuerpo, la hora y un número de un solo uso. La nube la verifica con la llave pública guardada y rechaza las repetidas o con la hora fuera de margen.
- **Ningún secreto nuevo** se guarda en el punto de venta: la llave ya existe y nunca sale de la computadora. Copiar la carpeta de datos a otra computadora no sirve, porque AD-EL POS ya detecta la copia por la huella del equipo.
- **TLS siempre**, con certificado válido.

### 5.4 Desvincular

- El dueño (en el portal) o el propietario de AD-EL POS (en el panel) pueden **desvincular** una sucursal.
- Desde ese momento los envíos de esa instalación se rechazan con un código claro, que el punto de venta muestra.

### 5.5 Transferencia de licencia

- Si la licencia se transfiere a otra computadora (contrato de licencias), la instalación nueva tiene otra llave.
- Hay que **volver a vincular** con una clave nueva, y los datos anteriores de la sucursal se conservan.
- El proyecto debe definir cómo se ve esto en el portal.

---

## 6. Sincronización

- **Cada 5 minutos**, solo el servidor principal del restaurante, en segundo plano, sin afectar la operación.
- **Lotes con número de secuencia e idempotencia:** un lote repetido no duplica nada. Si no hay internet, se acumula y se envía al volver, en orden.
- **Qué se envía:** hechos de operación, no reportes ya calculados, para poder crecer sin cambiar el punto de venta:
  - ventas reconocidas (con mesa o unión, mesero, área, productos, cantidades, importes, impuestos, descuentos);
  - cobros por forma de pago;
  - cancelaciones (de partidas y de cuentas, con motivo y quién autorizó);
  - turnos y cortes de caja (esperado, contado, diferencia);
  - una foto de las mesas abiertas en ese momento;
  - existencias de inventario.
  - El contrato define el formato exacto y su versión.
- **Qué no se envía:** contraseñas, PIN, llaves y datos de pago con tarjeta. Los datos de clientes (nombre y teléfono de pedidos para llevar) **no** se envían en esta versión.
- **Historial al vincular: se sube todo.**
  - Incluye el historial importado del sistema anterior (tablas `app.legacy_*` de AD-EL POS; en el primer restaurante, unas 226 mil ventas), marcado como histórico.
  - La carga inicial va en lotes, en segundo plano y sin afectar la operación. El portal muestra el avance («Cargando historial: 45 %»).
- **«Última sincronización»:**
  - el portal muestra, por sucursal, la hora de la última sincronización correcta, con un aviso si pasan más de 30 minutos sin recibir nada;
  - el punto de venta también muestra su última sincronización y su estado.
- **Sin licencia con Reportes en línea**, la nube rechaza el envío con un código propio y el punto de venta lo muestra.

---

## 7. Cobro: Reportes en línea como función de la licencia

- Es una **función que se tiene o no se tiene**, sin cantidades.
- Se vende de dos formas:
  - **incluida en un plan**;
  - **como agregado mensual** a cualquier plan.
- **Propuesta:** el servidor de licencias es el único lugar del cobro.
  - La licencia firmada lleva la función (por ejemplo, en una lista `features`, o una propiedad nueva) con su vigencia.
  - **Esto cambia el contrato de licencias:** sería parte de la V1.1, a coordinar con esa conversación.
  - La nube lee la función de la licencia que le manda el punto de venta en cada vinculación y la revisa al recibir cada licencia nueva (el punto de venta manda su licencia vigente cuando cambia).
- **El cobro se maneja en el servidor de licencias** (decisión del propietario), y **ya está hecho** en la v1.1.1: la licencia firmada lleva la función **`cloud`**, con su origen (`plan` o `addon`) y su vigencia, según el contrato. El panel de licencias la activa por plan o como agregado mensual.
- **La nube solo acepta envíos** de una instalación cuya licencia vigente, verificada con el contrato v1.1.1, incluya `cloud` vigente.
- **Al vencer o quitarse la función:**
  - la nube deja de aceptar envíos;
  - el portal muestra los datos hasta la fecha, con un aviso;
  - **el punto de venta sigue funcionando igual en el restaurante**: solo deja de enviar.
- **Conservación después de dejar de pagar:** la información se mantiene **unos meses** en solo lectura (propuesta inicial: 90 días, con aviso por correo antes de borrar). La regla final la decide el propietario más adelante. **Borrar solo afecta a la nube**: los datos del restaurante siguen en su servidor local.

---

## 8. Portal: primera versión

**Vista general:**

- todas las sucursales juntas (**global**) o **una por una**, con un selector;
- rango de fechas por **día comercial**;
- la última sincronización de cada sucursal.

**Reportes:**

- **Ventas:** del día (casi en vivo, con el retraso de la sincronización) y por rango; por producto, por categoría, por mesero, por hora; ticket promedio y número de cuentas.
- **Finanzas:** cobros por forma de pago; cortes de caja con esperado, contado y diferencia.
- **Cancelaciones y descuentos:** quién, qué, cuándo, motivo y quién autorizó.
- **Mesas abiertas ahora:** cuántas, desde cuándo y su importe (con la última foto recibida).
- **Inventario:** existencias y productos bajo el mínimo.

**Cómo se ve:**

- Una **página web** que se vea bien en el teléfono, instalable en la pantalla de inicio (PWA), en Android y iPhone. Sin aplicación de tienda en esta versión.
- En español de México, sin textos técnicos.
- Montos en pesos.

---

## 9. Panel de administración (propietario de AD-EL POS)

- **Cuentas:**
  - crear, suspender y reactivar;
  - reenviar la confirmación;
  - ver sus usuarios, sin ver contraseñas.
- **Sucursales:**
  - ver cuáles están vinculadas, su instalación (`server_id`), su licencia y si incluye la función;
  - ver la última sincronización y los errores recientes;
  - desvincular.
- **Respaldos por cuenta** (solo el propietario de AD-EL POS):
  - **descargar** un respaldo completo de los datos de una cuenta (todas sus sucursales), por ejemplo antes de borrarla;
  - **restaurar** ese respaldo en la nube, por ejemplo si un cliente vuelve a pagar después de que se borró;
  - cada descarga y restauración queda en la auditoría.
- **Respaldos del servicio completo:** automáticos y diarios, fuera del VPS. Son aparte de los respaldos por cuenta.
- **Alertas:** sucursales sin sincronizar en más de X horas.
- **Auditoría** de todo lo que se hace en el panel.

---

## 10. Decisiones pendientes del propietario

1. **Regla final de conservación** de los datos de quien deja de pagar (por ahora: unos meses en solo lectura, propuesta de 90 días).
2. **Aviso de privacidad** del servicio (Ley Federal de Protección de Datos Personales en Posesión de los Particulares): lo redacta o revisa alguien con conocimiento legal; el proyecto deja el lugar listo.
3. Las horas sin sincronizar que disparan la alerta del panel.

## 10 bis. Orden de trabajo entre los tres sistemas

1. ~~**Servidor de licencias, V1.1:**~~ **hecho** (v1.1.1, instalada el 02/12/2026).
2. **Nube:** primero el contrato v1 y el entorno de prueba; después el portal y el panel.
3. **AD-EL POS:** una etapa con el envío, el historial, la pantalla de Configuración › Reportes en línea y la licencia V1.1.

## 11. Lo que debe entregar el proyecto de la nube

- **El contrato v1** (OpenAPI y documento) entre la nube y AD-EL POS:
  - vinculación con desafío y prueba de posesión;
  - envío de lotes firmado, con su formato, secuencias, idempotencia y códigos de error;
  - desvinculación;
  - casos de prueba (vectores de firma, lotes repetidos, fuera de orden, firma alterada, licencia sin la función).
  - Igual que `contracts/v1/` del servidor de licencias, con una etiqueta de versión para copiarlo a AD-EL POS sin cambios.
- **Un entorno de prueba** (`test`) separado de producción, con sus propias llaves y su base, para que AD-EL POS se integre sin tocar datos reales.
- **El servicio, el portal y el panel** funcionando en el VPS, con respaldos de su base.
- **Una guía de integración** para la etapa de AD-EL POS.

**Tecnología:** la decide ese proyecto. Sugerencia: Go + PostgreSQL, como el punto de venta, para compartir criterios y poder reutilizar el verificador de licencias en Go.
