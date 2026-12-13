# Avance de ADEL POS Cloud

Registro para el propietario: qué se hizo en cada etapa y qué falta. El estado corto para retomar el trabajo está
en `docs/REANUDAR.md`; las decisiones, en `docs/DECISIONS.md`.

---

## Etapa 1 — Contrato v1 con AD-EL POS y entorno de prueba

**Estado: terminada** el 3 de diciembre de 2026. Versión `1.0.0-rc.1`. Lo que falta ya no es de programación:
es lo que le toca al propietario («Lo que le toca al propietario», más abajo).

**Prompt:** `docs/ETAPAS/ETAPA_1_CONTRATO_V1_Y_ENTORNO_PRUEBA_v2.md`.

### Qué se hizo

| Parte | Dónde |
| --- | --- |
| Contrato de licencias v1.1.1, copiado sin cambios | `third_party/adelpos-license-contract-v1.1.1/` |
| Verificador de licencias como paquete, con prueba de equivalencia | `internal/licensing/` |
| El contrato v1 con AD-EL POS, en español (candidata 1) | `contracts/v1/CONTRATO_NUBE_ADEL_POS.md` |
| OpenAPI 3.1 y los esquemas del sobre, de los errores y de las respuestas | `contracts/v1/openapi.yaml`, `contracts/v1/schemas/` |
| Un JSON Schema por tipo de registro (53), generados del anexo A | `contracts/v1/schemas/records/`, `tools/contract-schemas/` |
| Código de referencia del contrato (solo biblioteca estándar), con un cliente | `contracts/v1/reference/` |
| Vectores de prueba deterministas | `contracts/v1/fixtures/vectors.json`, `contracts/v1/generate-fixtures/` |
| El servicio: API, migraciones, mantenimiento y administración | `cmd/adelcloud/`, `internal/`, `migrations/` |
| Clúster local de PostgreSQL 18 para pruebas | `scripts/dev-db.sh` |
| Pruebas de integración: los escenarios de los vectores, seguridad por renglón, concurrencia y límites | `internal/integration/` |
| Simulador del punto de venta | `tools/pos-simulator/` |
| Prueba de punta a punta con los programas reales (20 pasos) | `scripts/e2e-local.sh` |
| Prueba de volumen | `internal/integration/simulator_test.go` (`TestVolume`) |
| Validación del contrato con herramientas de npm | `scripts/validate-contract.sh` |
| Lo que se instala en el VPS: systemd, Nginx, PostgreSQL, respaldo y ejemplos de configuración | `deploy/` |
| La guía de instalación, paso a paso, con lo que se debe ver en cada paso | `docs/DEPLOY_TEST_UBUNTU_24_04.md` |
| La guía de integración para AD-EL POS | `docs/INTEGRACION_ADEL_POS.md` |
| Arquitectura, seguridad y privacidad, y las 86 decisiones con su motivo | `docs/ARQUITECTURA.md`, `docs/SECURITY.md`, `docs/DECISIONS.md` |

### Revisión de cierre

La lista de la sección 11 del prompt, corrida completa el 3 de diciembre de 2026, ya con el último cambio del
código:

| Qué | Resultado |
| --- | --- |
| `gofmt -l .` y `go vet ./...` (los tres módulos) | Sin nada que reportar |
| `ADELCLOUD_REQUIRE_DB=1 go test ./...`, contra el clúster local de PostgreSQL 18.6 | Pasan los 21 paquetes con pruebas |
| `cd contracts/v1/reference && go test ./...` | Pasa |
| Regenerar `vectors.json` dos veces | Idéntico las dos veces, e idéntico al guardado |
| `openapi.yaml` es OpenAPI 3.1 válido y sus ejemplos cumplen los esquemas | Válido, con **Redocly CLI 2.87.0** por `npx` |
| Los esquemas contra los vectores y contra el servicio | Con **ajv 8.20.0** por `npx`: 58 esquemas válidos, y 1,062 respuestas reales del servicio los cumplen |
| Un esquema por tipo, igual a las columnas del anexo A | `go run ./tools/contract-schemas -check`: 56 archivos generados al día; su prueba compara con el anexo |
| `internal/licensing` da lo mismo que el verificador original | Pasa con todos sus vectores, y sus tres archivos son los del original: solo cambia la línea `package` |
| `scripts/e2e-local.sh` | Todo bien: 20 pasos en 10 segundos |
| La prueba de volumen | Hecha y repetida al cierre: 2 min 21 s (abajo) |
| Secretos en el repositorio | Ninguno. Se buscaron llaves privadas, archivos `.env` reales, cadenas de conexión y las contraseñas de la base local |
| Los documentos | Existen los nueve que pide el prompt |
| Código legible y comentado en español | 845 funciones de Go y las de los guiones, cada una con su comentario |

### Prueba de volumen

**Qué se midió.** Una carga inicial del tamaño del historial del primer restaurante: unos 2 millones de registros
en lotes de 5000. La prueba usa el simulador del punto de venta, que arma un historial del sistema anterior con
datos realistas (325,000 ventas con sus renglones y sus pagos), lo manda por HTTP con gzip a la API
levantada en la misma prueba, y pasa por todo el camino real: desafío, firma, validación de cada registro,
guardado y cierre de la carga inicial. Al final manda un corte de control, y la prueba exige que cuadre.

**Dónde.** Mac con Apple M1 Max (10 núcleos, 32 GB), macOS 26.5, Go 1.27.3 y PostgreSQL 18.6 de Homebrew con su
configuración de fábrica. Fecha: 3 de diciembre de 2026.

**Cómo repetirla** (tarda unos 2.5 minutos y ocupa 2.4 GB en la base de pruebas, que se limpia en la siguiente
corrida de pruebas):

```
scripts/dev-db.sh start
ADELCLOUD_REQUIRE_DB=1 ADELCLOUD_VOLUME=1 go test -timeout 60m -run TestVolume -v ./internal/integration/
```

**Resultado.**

| Medida | Valor |
| --- | --- |
| Registros de la carga inicial | 2,000,931 |
| Lotes | 401 (de hasta 5000 registros) |
| Tiempo total, de punta a punta | 2 min 21 s |
| Velocidad | 14,149 registros por segundo |
| Tiempo de la nube por lote, promedio | 280 ms |
| Primeros 20 lotes (tabla vacía) | 245 ms por lote |
| Últimos 20 lotes (tabla con 2 millones) | 469 ms por lote |
| Lote más lento | 4.2 s (un caso aislado, según el promedio; no se investigó la causa) |
| Tamaño de `facts.records` con sus índices | 2,305 MB |
| Tamaño de la base completa | 2,425 MB (incluye los lotes originales comprimidos) |

Con la tabla ya llena:

| Operación | Tiempo |
| --- | --- |
| Un lote normal del día (40 cuentas con sus pagos y renglones) | 47 ms (26 ms en la nube) |
| Un corte de control de 6 tablas (cuenta y suma sobre la tabla de 2 millones) | 530 ms |
| Restaurar un respaldo y cerrar la carga inicial nueva (marca lo que se perdió) | 1.4 s |

**Conclusión: no hizo falta optimizar.** La nube ya guarda cada lote con una sola sentencia
(`INSERT … SELECT FROM unnest(…) ON CONFLICT`, en `internal/records/records.go`), que es equivalente a la que
sugiere el prompt (`COPY` a una tabla temporal y un `INSERT … ON CONFLICT`). El tiempo por lote crece poco al
llenarse la tabla (de 245 a 469 ms).

**Lo que hay que saber para el restaurante real:**

- **El límite de peticiones es el que manda, no la base.** La medición se hizo con los límites apagados. Con los
  límites de la sección 6.5 del prompt (60 desafíos por minuto por dirección IP), una instalación manda 60 lotes
  seguidos y después uno por segundo. La misma carga de 401 lotes tardaría unos **5 min 45 s** en lugar de
  2 min 21 s. Se comprobó con los programas reales: `scripts/e2e-local.sh` con 80,000 ventas del sistema anterior
  (495,099 registros) recibió 50 respuestas `429`, el simulador esperó lo que la nube le pidió cada vez, y la
  prueba terminó bien. Si se quiere una carga inicial más rápida, el número a subir es ese límite.
- **El espacio en disco.** Unos 1.2 GB por cada millón de registros, con índices y con el lote original guardado.
  Los lotes originales se borran a los 30 días (`adelcloud maintenance`; `ADELCLOUD_RAW_BATCH_RETENTION_DAYS`).
- **El VPS será más lento que esta Mac.** La medición sirve para saber que el diseño aguanta; el tiempo real en
  `cloud.sicrat.com` se verá en la prueba final con el simulador (guía de instalación).

### Otras mediciones

- `scripts/e2e-local.sh` con sus tamaños por omisión (11,526 registros en la carga inicial): 20 pasos en 9 a 10 s.
- Todas las pruebas (`ADELCLOUD_REQUIRE_DB=1 go test ./...`): menos de un minuto.
- La prueba de volumen se repitió al cierre, ya con el último cambio del código (D-086): el mismo tiempo total,
  2 min 21 s. Esa vez el lote más lento tardó 6.3 s; sigue siendo un caso aislado, con el mismo promedio.

### Pruebas de la instalación

Los archivos de `deploy/` y la guía se escribieron **sin acceso al VPS**. Esto es lo que se pudo comprobar en la
Mac, y lo que no:

| Qué | Cómo se probó | Resultado |
| --- | --- | --- |
| El sitio de Nginx | Con Nginx de Homebrew, cambiando solo puertos y rutas, y el simulador pasando por él | Las firmas siguen siendo válidas a través del proxy, también con gzip. Un lote de 4.5 MB lo rechaza la API con su error; uno de 6 MB lo rechaza Nginx. La dirección que el cliente pone en `X-Forwarded-For` se descarta |
| El respaldo | El guion contra el clúster local, y el respaldo restaurado en otra base | Respalda, comprueba, borra los viejos, y no borra nada si falla. Lo restaurado trae los mismos renglones, las 28 políticas de seguridad y los permisos: el usuario de la aplicación puede insertar y no puede borrar |
| Los dos archivos de configuración | La nube arrancada con cada uno | La API funciona solo con el suyo; la administración necesita los dos, y lo dice si falta uno |
| El SQL de la guía (usuarios y base) | En el clúster local, con otros nombres | Migración, API, simulador, limpieza diaria y respaldo, sobre una base creada con los pasos de la guía |
| El ajuste de PostgreSQL | Con un clúster temporal | Arranca y aplica los once ajustes |
| Compilar para Linux | `amd64` y `arm64` | El programa queda estático, sale idéntico al compilar dos veces y no lleva rutas de la Mac |
| La memoria de la API | Recibiendo lotes de 5000 registros | Unos 80 MB. El tope del servicio es de 1 GB |
| El guion de administración | Con una copia que apunta a una carpeta temporal | Pide `sudo`, se niega a arrancar la API y avisa si falta un archivo |
| **Las unidades de systemd** | **No se pudieron ejecutar:** no hay systemd en macOS | Revisadas a mano. La guía las comprueba en el VPS (`systemd-analyze verify`) |
| **Certbot, la instalación de PostgreSQL en Ubuntu y la exportación de llaves del servidor de licencias** | **No se pudieron probar** | La guía dice qué se debe ver en cada paso; si no se ve, hay que detenerse ahí |

### Lo que se encontró y se corrigió al escribir los documentos

- **Una contraseña enviada por error podía quedar guardada 30 días (D-086).** Si un punto de venta mandaba una
  columna prohibida, la nube no guardaba ese registro, pero sí el cuerpo original del lote, y de ahí pasaba a
  los respaldos. Ahora el cuerpo de un lote así no se guarda. Hay una prueba que busca el valor en todas las
  tablas (`TestForbiddenColumnIsNotKeptAnywhere`).
- **La API ya no recibe la contraseña del usuario dueño de la base (D-079).** El prompt pedía un solo archivo de
  configuración. Son dos: el de la API y otro, solo con la conexión del dueño, que la API nunca carga.

### Decisiones tomadas sin consultar

Están todas en `docs/DECISIONS.md`, de la D-021 a la D-086, cada una con su motivo. Las que más conviene que el
propietario conozca:

| Decisión | Qué |
| --- | --- |
| D-041 a D-049 | Detalles que el prompt dejaba abiertos en el contrato: cuándo nace una época, qué trae cada respuesta, los códigos `not_found` y `method_not_allowed` |
| D-057 | Un segundo límite de desafíos, por instalación (120 por minuto), además del de 60 por dirección |
| D-059, D-060, D-079 | Dos usuarios de la base y dos archivos de configuración; la API no arranca con una conexión insegura |
| D-069 | Las llaves de prueba del repositorio solo sirven en una nube local |
| D-080 a D-085 | La instalación: el respaldo, cómo se crea la base, lo que PostgreSQL no anota, Nginx, el tope de memoria |
| D-086 | El cuerpo de un lote con una columna prohibida no se guarda |

### Lo que le toca al propietario

1. **Revisar y subir el código.** Mensaje de commit y etiqueta propuestos: en la entrega de la etapa. La etiqueta
   es `v1.0.0-rc.1`.
2. **El DNS:** un registro A de `cloud.sicrat.com` hacia el VPS (paso 2 de la guía).
3. **Instalar el entorno de pruebas** con `docs/DEPLOY_TEST_UBUNTU_24_04.md`: 13 pasos, cada uno con lo que se
   debe ver.
4. **La prueba final con el simulador** contra `https://cloud.sicrat.com` (paso 12 de la guía), con una licencia
   de prueba de `licensing.sicrat.com`.
5. **Llevar a la conversación de AD-EL POS** la carpeta `contracts/v1/`, la guía de integración y las preguntas
   de abajo.
6. **Decidir, antes de recibir restaurantes reales:**
   - el **aviso de privacidad**, que debe mencionar los datos de los clientes de los restaurantes (nombre,
     teléfono y notas) y los nombres de usuario de los empleados (`docs/SECURITY.md`, sección 5);
   - una **copia de los respaldos fuera del VPS**: hoy quedan en el mismo disco;
   - el **límite de 60 desafíos por minuto**, si se quiere una carga inicial más rápida (arriba, en la prueba de
     volumen).

### Preguntas para la conversación de AD-EL POS

Antes de publicar el contrato `v1.0.0`. **AD-EL POS las contestó todas en la etapa 2:** cómo quedó cada una está
en `docs/INTEGRACION_ADEL_POS.md`, sección 16.1.

1. ¿Es viable la **tabla de salida**, escrita en la misma transacción de cada operación y con su posición bajo
   el candado `7820148305`? ¿Qué módulos no toman hoy ese candado?
2. ¿La **fórmula de la época** sirve tal cual? ¿Hace falta un contador propio para empezar una época nueva a
   propósito?
3. ¿Se pueden calcular **`unit_cancellation`** y **`open_accounts`** con lo que AD-EL POS ya tiene?
4. ¿Alguna **columna** de los tipos del contrato cambió después del esquema 31?
5. El catálogo: ¿usa `catalog_change_log` o la tabla de salida?
6. ¿Hace falta enviar `table_unions` y `table_groups`? Hoy no están en el contrato.
7. Si se restaura un respaldo **anterior a la importación del historial** y el historial se importa otra vez,
   la nube tendría dos lotes de importación. ¿Qué debe pasar?
8. ¿Pesa calcular los cortes de control cada hora en un restaurante con años de datos?

---

## Etapa 2 — Contrato v1.0.0 (candidata 2) y correcciones de la instalación

**Estado: terminada** el 4 de diciembre de 2026. Versión `1.0.0-rc.2`. Lo que falta ya no es de programación: es
lo que le toca al propietario y la confirmación de AD-EL POS («Lo que le toca al propietario», más abajo).

> **El 7 de diciembre de 2026 AD-EL POS confirmó la candidata 2, y la etapa se cerró con la versión `1.0.0`:** ver
> «Cierre de la etapa 2 — El contrato `1.0.0`», más abajo.

**Prompt:** `docs/ETAPAS/ETAPA_2_CONTRATO_V1_0_0_Y_CORRECCIONES.md`.

**De dónde sale.** AD-EL POS revisó la candidata 1 contra su código y propuso 16 cambios
(`docs/referencia/RESPUESTAS_CONTRATO_NUBE.md`, sección 4). El propietario aceptó 15 y decidió no aplicar uno: las
notas de las cuentas se siguen enviando (D-087 y D-088). Además, el respaldo diario falló en el VPS y había que
corregirlo.

### Qué cambia, en corto

- **Ninguna venta espera por la nube.** La tabla de salida de AD-EL POS ya no usa el candado de las ventas. Por
  eso la versión de un registro solo tiene que crecer por registro, y el mismo registro puede llegar dos veces
  (en la carga inicial y como cambio) sin que sea un error.
- **Los cortes de control son uno al día,** y ya no cada hora ni al cerrar cada turno.
- **El historial importado dos veces ya no se cuenta doble.** La nube lleva el estado de cada lote de importación:
  un lote reemplazado conserva sus filas, pero deja de contar.
- **Tres reportes que no se podían reproducir ya se pueden:** «Modificaciones de cantidades», «Complementos
  seleccionados» y los cortes parciales de «Turnos de caja». Para eso hay ocho campos nuevos en las cancelaciones
  y dos tipos de registro nuevos (son 55).
- **Antes de vincularse, AD-EL POS pregunta a la nube de qué entorno es,** y avisa si no es el de su licencia, sin
  gastar la clave de conexión.
- **El punto de venta puede empezar una época nueva a propósito:** es la salida segura cuando ya no sabe qué
  recibió la nube.
- **El respaldo del VPS quedó corregido:** corre completo como el usuario `postgres`, sin cambiar de usuario.

El detalle, cambio por cambio, está en `contracts/v1/CAMBIOS.md`.

### Qué se hizo

| Parte | Dónde |
| --- | --- |
| Las 7 decisiones del propietario y las 12 que se tomaron al programar | `docs/DECISIONS.md`, de D-087 a D-105 |
| `docs/` entra al repositorio, después de buscar secretos | `.gitignore` |
| El contrato, candidata 2: los 15 cambios en el documento, el OpenAPI, los esquemas, la referencia y los vectores | `contracts/v1/` |
| Dos tipos de registro nuevos (55 en total) y campos nuevos en otros dos | `contracts/v1/schemas/`, `tools/contract-schemas/` |
| **El documento de cambios para AD-EL POS** | `contracts/v1/CAMBIOS.md` |
| El servicio: el historial importado dos veces (el estado de cada lote y la alerta `legacy_batch_replaced`) | `migrations/0002_historial_reemplazado.sql`, `internal/ingest/legacy.go` |
| El servicio: sin alerta falsa cuando la carga inicial por partes repite un registro | `internal/records/` |
| 7 escenarios y 9 casos nuevos en los vectores, todos recorridos por HTTP en las pruebas | `contracts/v1/fixtures/vectors.json`, `internal/integration/` |
| La referencia y el simulador consultan el entorno de la nube antes de vincular | `contracts/v1/reference/client.go`, `tools/pos-simulator/` |
| El simulador se comporta como el AD-EL POS del contrato nuevo, con dos comandos nuevos (`epoca-nueva` y `legacy-importar`) | `tools/pos-simulator/` |
| La prueba de punta a punta, con tres recorridos nuevos (23 pasos) | `scripts/e2e-local.sh` |
| El respaldo corregido: guion y unidad de systemd | `deploy/` |
| La guía de instalación, con el paso nuevo 14 para actualizar el VPS | `docs/DEPLOY_TEST_UBUNTU_24_04.md` |
| La guía de integración, reescrita con los cambios | `docs/INTEGRACION_ADEL_POS.md` |
| Arquitectura y seguridad, al día | `docs/ARQUITECTURA.md`, `docs/SECURITY.md` |

### Revisión de cierre

La lista de la sección 8.1 del prompt, corrida completa el 4 de diciembre de 2026:

| Qué | Resultado |
| --- | --- |
| `gofmt -l .` y `go vet ./...` (los tres módulos) | Sin nada que reportar |
| `ADELCLOUD_REQUIRE_DB=1 go test ./...`, contra el clúster local | Pasan los 21 paquetes con pruebas |
| Lo mismo con `-race` en `internal/integration` | Pasa |
| `cd contracts/v1/reference && go test ./...` | Pasa |
| Regenerar `vectors.json` dos veces | Idéntico las dos veces, e idéntico al guardado |
| `scripts/validate-contract.sh --with-service` | Válido. Con **Redocly CLI 2.87.0**: `openapi.yaml` y sus ejemplos. Con **ajv 8.20.0**: 60 esquemas válidos, y 1,255 respuestas reales del servicio los cumplen |
| `go run ./tools/contract-schemas -check` | 58 archivos generados al día, con los dos tipos nuevos |
| `scripts/e2e-local.sh` | Todo bien: 23 pasos en 23 segundos |
| La prueba de volumen | Pasa: 2 min 28 s (abajo). La primera corrida falló por un error de la propia prueba, que se corrigió |
| `docs/` fuera de `.gitignore` y sin secretos | Se revisaron los 281 archivos que entran al repositorio: ninguna llave privada, ningún `.env` real y ninguna contraseña de la base local. Las cadenas de conexión que hay son ejemplos (`CAMBIA_ESTA_CONTRASENA`), variables, salidas enmascaradas o datos de prueba |
| Los enlaces del contrato y de la guía | 86 enlaces entre archivos, en todos los documentos: ninguno roto en el contrato, en la guía ni en los demás documentos propios. Hay uno roto en la copia del contrato de licencias (abajo) |
| Cada cambio, aplicado en todas sus piezas | `contracts/v1/CAMBIOS.md`, sección 2: se armó con la diferencia real contra la etiqueta `v1.0.0-rc.1` |
| Los documentos | Al día: `AVANCE.md`, `README.md`, `docs/DECISIONS.md`, `docs/ARQUITECTURA.md`, `docs/SECURITY.md`, `docs/INTEGRACION_ADEL_POS.md` y la guía de instalación |

Después de corregir la prueba de volumen se repitieron el formato, la compilación, `go vet` y todas las pruebas
(también con `-race`): pasan. Lo demás de la lista no depende de ese archivo.

### Prueba de volumen

La misma prueba de la etapa 1, en la misma Mac, el 4 de diciembre de 2026 (qué mide y cómo repetirla: «Prueba de
volumen» de la etapa 1). Con el simulador nuevo cambia una cosa: después de cada carga inicial manda un lote más,
por `live`, con su corte de control (D-102). La prueba ahora cuenta y mide ese lote aparte.

| Medida | Etapa 1 | Etapa 2 |
| --- | --- | --- |
| Registros de la carga inicial | 2,000,931 | 2,000,931 |
| Lotes de la carga inicial | 401 | 401 |
| Tiempo total, de punta a punta | 2 min 21 s | 2 min 28 s (incluye el lote nuevo del corte) |
| Velocidad | 14,149 registros por segundo | 13,534 registros por segundo |
| Tiempo de la nube por lote, promedio | 280 ms | 291 ms |
| Primeros 20 lotes (tabla vacía) | 245 ms por lote | 251 ms por lote |
| Últimos 20 lotes (tabla con 2 millones) | 469 ms por lote | 510 ms por lote |
| Lote más lento | 4.2 s | 5.1 s |
| El lote del corte de control posterior a la carga inicial | No existía | 598 ms |
| Tamaño de `facts.records` con sus índices | 2,305 MB | 2,305 MB |
| Tamaño de la base completa | 2,425 MB | 2,426 MB |

Con la tabla ya llena:

| Operación | Etapa 1 | Etapa 2 |
| --- | --- | --- |
| Un lote normal del día (40 cuentas con sus pagos y renglones) | 47 ms (26 ms en la nube) | 48 ms (30 ms en la nube) |
| Un corte de control de 6 tablas | 530 ms | 607 ms (590 ms en la nube) |
| Restaurar un respaldo y cerrar la carga inicial nueva | 1.4 s | 2.06 s: 1.4 s del lote que cierra la carga, igual que antes, y 625 ms del lote nuevo con su corte |

**Conclusión: sigue sin hacer falta optimizar.** Lo que la candidata 2 agrega es un corte de control al terminar
cada carga inicial, de unos 0.6 s con 2 millones de registros.

**Lo que se midió de más, y lo que no se investigó:**

- **El corte de control tarda un poco más, y se sabe por qué.** Al comparar el historial anterior, la nube ahora
  toma solo los lotes vigentes, en lugar de un lote. Se midió con `EXPLAIN ANALYZE` sobre la tabla ya cargada, en
  una de las tablas del historial (`legacy_sales_recognitions`, 682,435 filas): 319 ms con el filtro nuevo, 255 ms
  con el de la candidata 1 y 244 ms sin filtro. El plan es el esperado (un recorrido en paralelo y una unión por
  hash).
- **Toda la corrida fue un 5% más lenta que en la etapa 1.** Las dos corridas de hoy dieron lo mismo (2 min 29 s
  y 2 min 28 s), contra 2 min 21 s de las dos de la etapa 1. No se investigó si es la Mac o el código nuevo. No
  cambia la conclusión.
- **En la primera corrida, dos operaciones tardaron el doble:** el corte de control con la tabla llena (1.4 s) y
  el lote que cierra la restauración (2.1 s). En la segunda no se repitió (607 ms y 1.4 s). Tampoco se investigó;
  lo probable, sin comprobar, es el mantenimiento automático de PostgreSQL sobre una tabla recién cargada. Un
  corte de control puede tardar entonces entre 0.6 y 1.4 s en esta Mac.
- **No se repitió la medición con los límites de peticiones encendidos** (la de 5 min 45 s de la etapa 1). Los
  límites no cambiaron; la carga inicial manda un lote más.

### Lo que se encontró y se corrigió al cerrar

- **La prueba de volumen no se había puesto al día con el simulador nuevo, y falló en la primera corrida.** Solo
  corre cuando se pide, así que nadie la había corrido desde que el simulador manda, después de cada carga
  inicial, un lote más con su corte de control. La prueba comparaba 401 lotes guardados contra 402 enviados. El
  error era de la prueba, no del servicio: ahora cuenta y mide ese lote aparte.
- **La guía de integración enlazaba dos veces un archivo que todavía no existía** (`contracts/v1/CAMBIOS.md`). Ya
  existe, y también lo enlazan el contrato y los dos `README.md`.
- **Dos reglas del contrato que no estaban en la lista de lo que AD-EL POS debe revisar:** que los campos nuevos
  de las cancelaciones se envían «siempre que se tengan», y que el contrato no define el contenido de
  `quote_line`. Se agregaron a `contracts/v1/CAMBIOS.md` (sección 4.1) y a la guía de integración (sección 16.2).

### Decisiones tomadas sin consultar

Están en `docs/DECISIONS.md`, de la D-094 a la D-105, cada una con su motivo:

| Decisión | Qué |
| --- | --- |
| D-094 | Al versionar `docs/` entra también la copia del contrato de licencias (`third_party/…/docs/`), que la misma regla del `.gitignore` dejaba fuera |
| D-095 | El contrato dice «esquema 32», y el anexo del modelo de datos (extraído del 31) no se vuelve a extraer: AD-EL POS ya comprobó que no hay diferencias |
| D-096 | Los dos tipos nuevos. El contrato no define el contenido de `quote_line`: viaja tal cual, y el de los vectores es solo un ejemplo |
| D-097 | En la carga inicial, la misma versión con otro contenido no deja alerta en los tipos que cambian. **Falta que AD-EL POS lo confirme** |
| D-098 | Cuatro precisiones que el contrato agrega a las propuestas de AD-EL POS, para que nada quede implícito |
| D-099 | El historial reemplazado en el servicio: el estado de cada lote, y cómo filtrarán los reportes |
| D-100 | Los cortes de control nuevos no cambian la comparación del servicio, y por qué |
| D-101 a D-103 | El simulador: versiones, época con semilla, qué corte manda cada comando, y lo que no recorre |
| D-104 | El respaldo queda sin ninguna capacidad, y su guion se niega a correr como `root` |
| D-105 | La referencia y el simulador consultan el entorno antes de vincular |

### Lo que conviene que el propietario sepa

- **Al subir esta etapa, `docs/` se hace público por primera vez** (el repositorio es público). No trae secretos,
  pero sí el modelo de datos de AD-EL POS, los requisitos, las respuestas de AD-EL POS y los prompts de las dos
  etapas. Si algo de eso no debe ser público, hay que decidirlo antes de subir.
- **La unidad nueva del respaldo solo se revisó por lectura,** porque no hay systemd en la Mac. El guion sí se
  corrió contra el clúster local. Se comprueba en el VPS con el paso 14.2 de la guía.
- **Los motivos de D-089 y D-092** (el aviso de privacidad y la dirección del panel) los redactó Claude Code a
  partir de lo que decidió el propietario. Conviene leerlos.
- **La alerta `data_restored` también sale cuando el punto de venta empieza una época a propósito.** La nube no
  distingue los dos casos.
- **La migración `0002` no aplica hacia atrás la regla de «el lote no llegó en la época».** Deja como
  reemplazados solo los lotes que el punto de venta ya había marcado así. La regla se aplica en el siguiente
  cierre de carga inicial (D-099).
- **La nube no rechaza lo que el contrato excluye, salvo las columnas prohibidas.** Si AD-EL POS enviara por error
  las indicaciones de una partida (`request`) o el documento de un corte de caja (`snapshot`), la nube los
  guardaría: acepta cualquier columna que no conozca, para no romper la sincronización cuando AD-EL POS agregue
  columnas (`docs/SECURITY.md`, sección 3.4). **Queda como pregunta para el propietario:** ¿debe la nube mandar a
  cuarentena esas dos columnas, como hace con una contraseña? Sería un cambio al contrato, y por eso no se hizo.
  *Resuelto en el cierre (D-108): desde la `1.0.0` la nube descarta sin guardar toda columna excluida.*
- **Hay un enlace roto que no se puede corregir aquí:** la guía de la copia del contrato de licencias
  (`third_party/adelpos-license-contract-v1.1.1/docs/INTEGRACION_CLOUD.md`) apunta a un archivo del proyecto de
  licencias que no se copió. La copia va sin cambios y una prueba vigila su SHA-256.
- **Al inicio de la etapa se corrió por error un `git stash`,** que se deshizo enseguida con
  `git stash pop --index`. No se perdió nada.

### Lo que le toca al propietario

1. **Revisar y subir el código.** El mensaje de commit propuesto está abajo, en «Textos de la entrega». La
   etiqueta es `v1.0.0-rc.2`.
2. **Actualizar el VPS** con el paso 14 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`, «Actualizar de 1.0.0-rc.1 a
   1.0.0-rc.2». Son cinco partes, en este orden: copiar `deploy/` otra vez, corregir el respaldo, programarlo,
   actualizar el programa (con su respaldo previo y la migración `0002`) y comprobar con el simulador.
3. **Llevar a la conversación de AD-EL POS** el mensaje de abajo, para que confirme la candidata 2 con
   `contracts/v1/CAMBIOS.md`. Va después de subir la etiqueta: el mensaje la cita.
4. **Cuando AD-EL POS confirme,** una sesión corta cambia `1.0.0-rc.2` por `1.0.0`, sin ningún otro cambio, y se
   etiqueta `v1.0.0` (los pasos están en `docs/REANUDAR.md`). Si pide correcciones, se hace una candidata 3.
5. **Sigue pendiente de la etapa 1,** antes de recibir restaurantes reales: una copia de los respaldos fuera del
   VPS, y el límite de 60 desafíos por minuto si se quiere una carga inicial más rápida. El aviso de privacidad
   ya está decidido (D-089): lo muestra AD-EL POS antes de conectar, y su redacción final es del propietario.

### Textos de la entrega

**El mensaje de commit propuesto** (la etiqueta es `v1.0.0-rc.2`):

```text
Etapa 2: contrato v1 candidata 2 y correcciones de la instalación (1.0.0-rc.2)

- Contrato v1 (candidata 2): 15 de los 16 cambios que propuso AD-EL POS (C1 a C12 y C14 a C16),
  en el documento, el OpenAPI, los esquemas, la referencia y los vectores. C13 no se aplicó.
  El detalle está en contracts/v1/CAMBIOS.md.
- Tabla de salida sin candado: la versión crece por registro, y el mismo registro puede llegar
  por los dos flujos. Cortes de control una vez al día. Época con semilla propia y a propósito.
- 55 tipos de registro: se agregan restaurant_item_versions y cash_shift_reports, ocho campos en
  las cancelaciones de unidades y replaced_by en legacy_import_batches.
- Servicio: el estado de cada lote del historial anterior (migración 0002) y la alerta
  legacy_batch_replaced; sin alerta falsa cuando la carga inicial por partes repite un registro.
- Consulta de entorno (GET /api/health) antes de vincular, en la referencia y el simulador.
- Simulador con epoca-nueva y legacy-importar; prueba de punta a punta de 23 pasos.
- deploy/: el respaldo corre como el usuario postgres. Guía de instalación con el paso 14, para
  actualizar el VPS de la 1.0.0-rc.1 a la 1.0.0-rc.2.
- docs/ entra al repositorio: guía de integración reescrita, arquitectura, seguridad y
  decisiones D-087 a D-105.
```

**El mensaje para la conversación de AD-EL POS,** listo para pegar:

```text
La nube publicó la candidata 2 del contrato v1: versión `1.0.0-rc.2`, etiqueta `v1.0.0-rc.2` del
repositorio de ADEL POS Cloud, carpeta `contracts/v1/`.

De los 16 cambios que propusiste se aplicaron 15: C1 a C12 y C14 a C16. C13 no se aplicó, por decisión
del propietario: `restaurant_accounts.notes` se sigue enviando.

Lee `contracts/v1/CAMBIOS.md`; no hace falta releer el contrato completo. Revisa contra tu código:

1. **Sección 2:** que cada cambio quedó como lo propusiste, en todas sus piezas.
2. **Sección 4.1:** once precisiones que la nube agregó al contrato. Confírmalas una por una. Las dos
   que más importan:
   - la 1: en la carga inicial, la misma versión con otro contenido no deja alerta en los tipos que
     cambian;
   - la 10: el contrato da por hecho que toda cancelación de unidades trae `event_id`, `item_id`,
     `version_id` y `quantity_before`. Confirma que es así en tus tres caminos de cancelación.
3. **Sección 4.2:** seis sugerencias de la guía de integración (`docs/INTEGRACION_ADEL_POS.md`), que
   no son parte del contrato. Di qué harás con cada una. La primera toca la exactitud de la carga
   inicial: el cuidado al juntar la lectura por `ctid` con el filtro del disparador.

Para comprobar la copia: `cd contracts/v1/reference && go test ./...`. El cambio exacto contra la
candidata 1: `git diff v1.0.0-rc.1 v1.0.0-rc.2 -- contracts/v1/`.

Contesta una de dos cosas: **«candidata 2 confirmada»**, o la lista de correcciones, cada una con la
sección del contrato y el motivo. Si confirmas, la `v1.0.0` serán estos mismos archivos con solo el
número de versión cambiado. Si hay correcciones, saldrá una candidata 3.
```

---

## Cierre de la etapa 2 — El contrato `1.0.0`

**Estado: terminada** el 7 de diciembre de 2026. Versión **`1.0.0`**, etiqueta propuesta `v1.0.0`. Lo que falta
es lo que le toca al propietario («Lo que le toca al propietario», más abajo).

**Prompt:** `docs/ETAPAS/ETAPA_2_CIERRE_CONTRATO_V1_0_0.md`.

**De dónde sale.** AD-EL POS revisó la candidata 2 contra su código
(`docs/referencia/RESPUESTA_CONTRATO_NUBE_RC2.md`) y la confirmó, con dos correcciones de texto. El propietario
las aceptó, decidió que la nube descarte las columnas que el contrato excluye, y que no haya candidata 3 (D-106 a
D-110).

### Qué cambia, en corto

- **Nada cambia en lo que envía AD-EL POS.** Ni rutas, ni firmas, ni tipos de registro, ni columnas.
- **Dos textos del contrato quedaron exactos:** `quantity_before` cuenta las unidades de **una versión** de la
  partida, no de toda la partida; y `quote_line` **sí trae** las indicaciones de preparación que escribe el
  personal.
- **La nube ya no guarda lo que el contrato dice que no viaja.** Si por un error llega una columna excluida (por
  ejemplo, `request` o `snapshot`), la nube la descarta: no queda en el registro, ni en la cuarentena, ni en el
  cuerpo del lote, ni en los respaldos. Deja una alerta por lote y lo dice en la respuesta. Era la pregunta que
  quedó abierta al cerrar la candidata 2.
- **La guía de integración trae la regla exacta de la carga inicial:** las tablas que cambian se leen por su
  llave primaria. AD-EL POS probó que leerlas por `ctid` perdía renglones (517 y 539 de 48,000).
- **El VPS se actualiza cambiando solo el programa:** no hay migración nueva ni cambia nada de `deploy/`.

El detalle, pieza por pieza, está en `contracts/v1/CAMBIOS.md`, sección 7.

### Qué se hizo

| Parte | Dónde |
| --- | --- |
| Las 5 decisiones del propietario y las 5 que se tomaron al programar | `docs/DECISIONS.md`, de D-106 a D-115 |
| Corrección 1, `quantity_before` por versión | Contrato §10.1; guía 12.1 |
| Corrección 2, `quote_line` trae las indicaciones de preparación | Contrato §9.5 y §9.8; guía 1.4, 4.3 y 14; `docs/SECURITY.md` §3.4 y §5.1 |
| La regla de las columnas excluidas, en el contrato | Contrato §8.6, §8.7, §9.1 y anexo A; `schemas/responses.schema.json`; `openapi.yaml` |
| La regla, en el código de referencia del contrato | `contracts/v1/reference/records.go` (`CheckRecord`, `Checked.Dropped`) y `client.go` |
| La regla, en el servicio: descartar, contar, la alerta `excluded_columns_dropped` y no guardar el cuerpo del lote | `internal/records/`, `internal/ingest/ingest.go`, `internal/alerts/`, `internal/wire/` |
| Seis casos nuevos en los vectores (`record_cases`: de 94 a 100), recorridos por HTTP | `contracts/v1/fixtures/vectors.json`, `contracts/v1/generate-fixtures/cases.go`, `internal/integration/records_test.go` |
| La prueba que busca el valor de una columna excluida en todas las tablas | `TestExcludedColumnIsNotKeptAnywhere`, en `internal/integration/limits_test.go` |
| El simulador nunca manda una columna excluida: lo vigilan sus pruebas y la de punta a punta | `tools/pos-simulator/sim/sim_test.go`, `internal/integration/simulator_test.go`, `scripts/e2e-local.sh` |
| La guía de integración: la regla del `ctid`, la decisión de AD-EL POS en cada sugerencia, y la sección 16 | `docs/INTEGRACION_ADEL_POS.md` |
| La guía de instalación: el inciso d del paso 12 y el paso 15 nuevo | `docs/DEPLOY_TEST_UBUNTU_24_04.md` |
| La versión `1.0.0` en todas las piezas, y el documento de cambios | `contracts/v1/` (contrato, `README.md`, `openapi.yaml`, `record-types.json`, `reference/doc.go`, vectores), `internal/cli/cli.go`, `contracts/v1/CAMBIOS.md` §7 |
| Arquitectura, seguridad y `README.md`, al día | `docs/ARQUITECTURA.md`, `docs/SECURITY.md`, `README.md` |

### Revisión de cierre

La lista de la sección 8 del prompt, corrida completa el 7 de diciembre de 2026:

| Qué | Resultado |
| --- | --- |
| `gofmt -l .` y `go vet ./...` (los tres módulos) | Sin nada que reportar |
| `ADELCLOUD_REQUIRE_DB=1 go test ./...`, contra el clúster local | Pasan los 21 paquetes con pruebas |
| Lo mismo con `-race` en `internal/integration` | Pasa |
| `cd contracts/v1/reference && go test ./...` | Pasa |
| Regenerar `vectors.json` | Idéntico tres veces seguidas, e idéntico al guardado |
| `scripts/validate-contract.sh --with-service` | Válido. Con Redocly CLI 2.87.0: `openapi.yaml` y sus ejemplos. Con ajv 8.20.0: 60 esquemas válidos, los 100 casos de registros, y 1,295 respuestas reales del servicio los cumplen |
| `go run ./tools/contract-schemas -check` | 58 archivos generados al día |
| `scripts/e2e-local.sh` | Todo bien: 23 pasos en 22 segundos, sin ninguna alerta `excluded_columns_dropped` |
| La prueba de volumen (cambió `internal/records`) | Pasa: 2 min 25 s (abajo) |
| Sin secretos | Se revisaron los 41 archivos que cambian o entran: ninguna llave privada ni contraseña. Las cadenas de conexión de la guía de instalación son variables o salidas enmascaradas, y ya estaban |
| Sin enlaces rotos | 89 enlaces entre archivos, 3 con ancla: ninguno roto en los documentos propios. Sigue el de la copia del contrato de licencias, que no se modifica |
| `grep -rn "1.0.0-rc" contracts/ internal/ cmd/` | Solo menciones históricas: `CAMBIOS.md`, la sección 17.3 del contrato (cómo quedó cada candidata) y la prueba de la migración `0002` |
| `git diff --stat v1.0.0-rc.2` | 38 archivos cambian y 3 entran. Cada uno está explicado abajo |

Las pruebas nuevas se comprobaron también al revés: con tres cambios temporales en el código (guardar el
contenido en la cuarentena, guardar el cuerpo del lote, y no quitar las columnas en la referencia), las pruebas
fallaron como debían. Los tres cambios se deshicieron.

Un repaso final del cambio, ya con todo escrito, encontró dos detalles, y se corrigieron: el aviso de
`admin cuarentena` no nombraba la columna excluida como motivo para no guardar el contenido de un registro; y el
contrato (§18), la guía (15.1) y `CAMBIOS.md` decían que los seis casos nuevos traen `dropped_columns`, cuando la
clave viene solo en los cuatro donde la nube descarta algo. Después se repitió la lista completa, menos la
prueba de volumen (lo corregido no toca lo que mide): pasa igual. La huella del contrato de «Textos de la
entrega» es la del archivo ya corregido.

### Prueba de volumen

La misma prueba de las etapas anteriores, en la misma Mac. Se repitió porque cambió `internal/records`.

| Medida | Etapa 2 (4 de diciembre) | Cierre, `1.0.0` (7 de diciembre) |
| --- | --- | --- |
| Registros de la carga inicial | 2,000,931 | 2,000,931 |
| Lotes de la carga inicial | 401 | 401 |
| Tiempo total | 2 min 28 s | 2 min 25 s |
| Velocidad | 13,534 registros por segundo | 13,800 registros por segundo |
| Tiempo de la nube por lote, promedio | 291 ms | 287 ms |
| Primeros 20 lotes (tabla vacía) | 251 ms por lote | 246 ms por lote |
| Últimos 20 lotes (tabla con 2 millones) | 510 ms por lote | 537 ms por lote |
| Lote más lento | 5.1 s | 5.4 s |
| El lote del corte de control posterior a la carga inicial | 598 ms | 604 ms |
| Tamaño de `facts.records` con sus índices | 2,305 MB | 2,305 MB |
| Un lote normal del día, con la tabla llena | 48 ms (30 ms en la nube) | 51 ms (32 ms en la nube) |
| Un corte de control de 6 tablas, con la tabla llena | 607 ms | 633 ms |
| Restaurar un respaldo y cerrar la carga inicial nueva | 2.06 s | 2.12 s |

**Conclusión: descartar las columnas excluidas no cuesta nada que se pueda medir.**

**Hubo cuatro corridas, y tres salieron más lentas.** La tabla de arriba es la cuarta:

| Corrida | Código | Carga inicial |
| --- | --- | --- |
| 1 | `1.0.0` | 2 min 46 s |
| 2 | `1.0.0` | 2 min 59 s |
| 3 | La candidata 2, extraída de su etiqueta a una carpeta temporal | 3 min 10 s |
| 4 | `1.0.0` | **2 min 25 s** |

La corrida 3 se hizo para separar el cambio del ruido de la máquina: en ese mismo momento, el código de la
candidata 2 tardó **más** que el de la `1.0.0`. Así que la lentitud de las tres primeras no viene del cambio. La
causa no se investigó; lo probable, sin comprobar, es otra actividad de la Mac en esos minutos (la carga promedio
del sistema venía bajando cuando terminó la cuarta corrida).

### Cada archivo que cambió

Contra la etiqueta `v1.0.0-rc.2` (`git diff --stat v1.0.0-rc.2`). Fuera de lo que pide el prompt no se tocó nada.

| Archivo | Por qué cambió |
| --- | --- |
| `contracts/v1/CONTRATO_NUBE_ADEL_POS.md` | Las dos correcciones (§10.1, §9.5, §9.8), la regla de las columnas excluidas (§8.6, §8.7, un renglón en §9.1 y el anexo A) y la versión (encabezado, §17.3 y el renglón de `record_cases` en §18) |
| `contracts/v1/CAMBIOS.md` | La sección 7 nueva, el aviso del principio y la nota de la precisión 11. Las secciones 1 a 6 quedan igual |
| `contracts/v1/README.md` | La versión y el renglón que describe `CAMBIOS.md` |
| `contracts/v1/openapi.yaml` | `info.version`, un renglón en la descripción de `POST /api/v1/batches` y el conteo nuevo en sus tres ejemplos de respuesta |
| `contracts/v1/schemas/responses.schema.json` | `records.excluded_columns_dropped` |
| `contracts/v1/schemas/record-types.json` | Solo `contract_version` (se genera) |
| `contracts/v1/reference/records.go`, `client.go`, `doc.go` | La regla en `CheckRecord`, el campo nuevo de la respuesta y la versión |
| `contracts/v1/reference/vectors_test.go` | Las pruebas de la regla contra los vectores |
| `contracts/v1/generate-fixtures/cases.go` | Los seis casos nuevos y la clave `dropped_columns` |
| `contracts/v1/generate-fixtures/examples.go` | Un comentario (corrección 1) |
| `contracts/v1/fixtures/vectors.json` | Se genera: los seis casos nuevos y la versión. Los 94 casos anteriores, idénticos |
| `tools/contract-schemas/main.go`, `spec.go` | La versión, y dos comentarios (las dos correcciones). Lo que genera no cambia |
| `internal/records/records.go`, `records_test.go` | La regla en el servicio, y sus pruebas |
| `internal/ingest/ingest.go` | Contar, la alerta, la respuesta y no guardar el cuerpo del lote |
| `internal/alerts/alerts.go`, `alerts_test.go` | El tipo de alerta nuevo |
| `internal/wire/wire.go` | El campo nuevo de la respuesta |
| `internal/cli/cli.go` | La versión del servicio |
| `internal/cli/admin.go`, `internal/admin/reports.go` | El aviso de `admin cuarentena` cuando no se guardó el contenido de un registro: decía «traía una columna prohibida o era demasiado grande», y desde este cambio también pasa con una columna excluida. Una frase y un comentario |
| `internal/integration/records_test.go`, `limits_test.go`, `harness_test.go` | Los casos nuevos por HTTP, el mismo registro con y sin columna excluida, y la búsqueda del valor en todas las tablas |
| `internal/integration/simulator_test.go`, `tools/pos-simulator/sim/sim_test.go`, `scripts/e2e-local.sh` | Vigilan que el simulador nunca mande una columna excluida. El código del simulador no cambió |
| `docs/INTEGRACION_ADEL_POS.md` | Las dos correcciones, la regla del `ctid`, la decisión de AD-EL POS en cada sugerencia, la sección 16 y un párrafo sobre las columnas excluidas (4.3) |
| `docs/DEPLOY_TEST_UBUNTU_24_04.md` | El inciso d del paso 12, el paso 15 nuevo y la versión en los ejemplos de una instalación nueva |
| `docs/SECURITY.md` | §3.4 (ya sin el «Límite» de `request` y `snapshot`), §4.4, §5.1 y la versión |
| `docs/ARQUITECTURA.md` | Dos renglones de cómo se recibe un lote, la versión y el número de casos de las pruebas |
| `docs/DECISIONS.md` | D-106 a D-115, y las notas que enlazan las decisiones que amplían |
| `README.md`, `AVANCE.md`, `docs/REANUDAR.md` | El estado |
| `docs/ETAPAS/ETAPA_2_CIERRE_CONTRATO_V1_0_0.md` (nuevo) | El prompt de este cierre, del propietario |
| `docs/referencia/RESPUESTA_CONTRATO_NUBE_RC2.md` (nuevo) | La respuesta de AD-EL POS, copiada sin cambios (abajo) |
| `docs/referencia/TAREA_CONFIRMAR_CONTRATO_NUBE_RC2.md` (nuevo) | La tarea que el propietario le dio a AD-EL POS. Ya estaba en la carpeta; no se tocó |

No cambiaron: `migrations/`, `deploy/`, el código del simulador, los 55 esquemas por tipo ni los vectores de
`unit_cancellation` (no contradicen la corrección 1: en ellos cada partida tiene una sola versión).

### Decisiones tomadas sin consultar

Están en `docs/DECISIONS.md`, de la D-111 a la D-115, cada una con su motivo. En todas se escogió lo que guarda
menos:

| Decisión | Qué |
| --- | --- |
| D-111 | Dónde se descartan las columnas excluidas (en la referencia del contrato, después de las prohibidas) y qué se cuenta: el nombre exacto, con cualquier valor. Un registro que va a cuarentena por otro motivo y traía una no conserva su contenido |
| D-112 | El cuerpo original de un lote tampoco se guarda si trae una columna excluida (amplía D-086) |
| D-113 | La respuesta trae `records.excluded_columns_dropped`. No se guarda en la base: en un lote repetido se vuelve a calcular. Por eso **no hay migración nueva** |
| D-114 | La alerta `excluded_columns_dropped`: una por lote, con los tipos y las columnas, nunca los valores |
| D-115 | Los vectores: la clave `dropped_columns`, y los seis casos al final para no mover los 94 que ya había |

### Lo que conviene que el propietario sepa

- **La respuesta de AD-EL POS no estaba en el proyecto.** En `docs/referencia/` estaba la tarea
  (`TAREA_CONFIRMAR_CONTRATO_NUBE_RC2.md`), no la respuesta. Se copió sin cambios desde
  `~/Documents/ADEL-POS-Cloud/RESPUESTA_CONTRATO_NUBE_RC2.md`. Las dos entran al repositorio, que es público, junto
  con el prompt del cierre: si alguna no debe ser pública, hay que decidirlo antes de subir.
- **La respuesta de un lote tiene un campo nuevo**, y el esquema de respuestas lo marca como obligatorio, igual
  que los otros conteos. Un punto de venta hecho con la candidata 2 lo ignora. Solo importaría a quien validara
  con el esquema nuevo las respuestas de una nube que siga en la candidata 2: por eso conviene actualizar el VPS
  antes de que AD-EL POS empiece a probar.
- **Lo que una nube con la candidata 2 ya hubiera guardado no se limpia.** En el VPS no hay nada que limpiar: solo
  ha enviado el simulador, que nunca manda una columna excluida.
- **Si una versión posterior decide que una columna hoy excluida empiece a viajar,** la nube tiene que
  actualizarse antes que AD-EL POS: mientras no, la descartaría con su alerta (D-111).
- **Sigue en pie un límite:** la nube guarda una columna que el contrato no conoce (ni enviada ni excluida), para
  que AD-EL POS pueda agregar columnas sin romper la sincronización (`docs/SECURITY.md`, sección 3.4).
- **Lo que AD-EL POS dejó como «No comprobado»** está en la guía de integración, sección 16.3: su serializador
  todavía no existe, no se consultaron los datos de la instalación real, y faltan mediciones en una computadora de
  restaurante. Sale en su etapa de implementación.
- **El paso 15 de la guía de instalación no se pudo probar aquí,** como el resto de la guía: no hay acceso al VPS.
  Sus comandos son los del paso 13.1, que ya se usaron para la candidata 2.

### Lo que le toca al propietario

1. **Revisar y subir el código**, con la etiqueta `v1.0.0`. El mensaje de commit propuesto está abajo.
2. **Sacar el commit de la etiqueta** (`git rev-parse v1.0.0`) y ponerlo en el mensaje para AD-EL POS.
3. **Actualizar el VPS** con el paso 15 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`, «Actualizar de 1.0.0-rc.2 a 1.0.0»:
   compilar, copiar, respaldo, instalar, `migrate` (debe decir que la base ya estaba al día), arrancar, y la
   comprobación corta con el simulador.
4. **Llevar a la conversación de AD-EL POS** el mensaje de abajo, después de subir la etiqueta.
5. **Sigue pendiente de la etapa 1,** antes de recibir restaurantes reales: una copia de los respaldos fuera del
   VPS, y el límite de 60 desafíos por minuto si se quiere una carga inicial más rápida.

### Textos de la entrega

**El SHA-256 del contrato** (`shasum -a 256 contracts/v1/CONTRATO_NUBE_ADEL_POS.md`):

```text
ea3f29541c81f5d70553d312bf70275ad1138119495ef0164a5c599473ac4417
```

**El mensaje de commit propuesto** (la etiqueta es `v1.0.0`):

```text
Etapa 2, cierre: contrato v1 definitivo (1.0.0)

- Contrato v1, versión 1.0.0: AD-EL POS confirmó la candidata 2 con dos correcciones de texto.
  El detalle está en contracts/v1/CAMBIOS.md, sección 7.
- Corrección 1: quantity_before de unit_cancellation se cuenta por versión de la partida.
- Corrección 2: quote_line trae también las indicaciones de preparación.
- Columnas excluidas: la nube las descarta sin guardarlas (ni en el registro, ni en la cuarentena,
  ni en el cuerpo del lote), con la alerta excluded_columns_dropped y el conteo
  records.excluded_columns_dropped en la respuesta. Sin migración nueva.
- Vectores: seis casos nuevos en record_cases (100) y la clave dropped_columns, que viene
  cuando la nube descarta alguna columna.
- Guía de integración: en la carga inicial, las tablas que cambian se leen por su llave primaria;
  la decisión de AD-EL POS en cada sugerencia. Guía de instalación: el paso 15, para actualizar
  el VPS de la 1.0.0-rc.2 a la 1.0.0.
- Decisiones D-106 a D-115.
```

**El mensaje para la conversación de AD-EL POS,** listo para pegar (falta poner el commit):

```text
La nube publicó la versión definitiva del contrato v1: `1.0.0`, etiqueta `v1.0.0` del repositorio
de ADEL POS Cloud, carpeta `contracts/v1/`.

- Commit de la etiqueta: <pegar aquí el resultado de `git rev-parse v1.0.0`>
- SHA-256 de `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`:
  ea3f29541c81f5d70553d312bf70275ad1138119495ef0164a5c599473ac4417

Qué cambió respecto a la candidata 2 (el detalle está en `contracts/v1/CAMBIOS.md`, sección 7):

1. **Corrección 1** (sección 10.1): `quantity_before` son las unidades activas de esa versión
   (`version_id`), y una cancelación se reporta con un renglón por cada `event_id` y `version_id`.
2. **Corrección 2** (secciones 9.5 y 9.8): `quote_line` trae también las indicaciones de preparación
   (`notes` y `quick_notes`). El propietario eligió tu primera opción: viajan, y no las quitas.
3. **Las columnas excluidas** (secciones 8.6 y 8.7, anexo A): la nube las descarta sin guardarlas,
   con tus cinco detalles. Deja la alerta `excluded_columns_dropped`, una por lote, y la respuesta
   del lote trae un conteo nuevo, `records.excluded_columns_dropped`, que contigo debe ser siempre 0.
   Los vectores traen seis casos nuevos al final de `record_cases`, y la clave nueva
   `dropped_columns` en los casos donde la nube descarta alguna columna (un caso sin ella no
   descarta ninguna).
4. **La guía de integración** (`docs/INTEGRACION_ADEL_POS.md`): la sección 5 trae tu regla exacta de
   la carga inicial (llave primaria en las 27 tablas que cambian), cada sugerencia trae tu decisión,
   y la sección 16.3 lista lo que dejaste como «No comprobado».

No cambió nada de lo que envías: ni rutas, ni firmas, ni tipos de registro, ni columnas. Los 55
esquemas por tipo y `record-types.json` son los mismos (salvo `contract_version`), y los 94 casos de
`record_cases` de la candidata 2 siguen idénticos y en su lugar.

Ya puedes copiar `contracts/v1/` sin cambios, en la etiqueta `v1.0.0`, para tu etapa de
implementación. Para comprobar la copia: `cd contracts/v1/reference && go test ./...`. El cambio
exacto contra la candidata 2: `git diff v1.0.0-rc.2 v1.0.0 -- contracts/v1/`.
```

---

## Etapa 3 — Panel de administración y conexión automática (`1.1.0-rc.1`)

**Estado: terminada** el 11 de diciembre de 2026. Versión **`1.1.0-rc.1`** del programa y del contrato, etiqueta
propuesta `v1.1.0-rc.1`. Lo que falta es lo que le toca al propietario («Lo que le toca al propietario», más abajo).

**Prompt:** `docs/ETAPAS/ETAPA_3_PANEL_Y_CONEXION_AUTOMATICA.md`. La etapa empieza sobre el commit `1c2b66f`
(etiqueta `v1.0.0`).

### Qué cambia, en corto

- **Un punto de venta se puede conectar sin clave.** Si su licencia trae `cloud` y el propietario ya creó su
  sucursal en la nube con ese `license_id`, el punto de venta consulta a la nube, muestra un aviso y, con «Aceptar
  y conectar», queda vinculado. La clave CLD sigue igual, como el camino manual. Es la versión 1.1.0 del contrato:
  solo agrega, y un punto de venta hecho para la `1.0.0` sigue funcionando sin tocar nada.
- **Nunca reemplaza sola a otra computadora.** Si la sucursal ya tiene otra, el punto de venta pide el cambio y el
  propietario lo aprueba o lo rechaza en el panel; la aprobación sirve 7 días y solo para esa computadora. Cada
  sucursal tiene un interruptor «Conexión automática», y desvincular desde la nube lo apaga.
- **El panel de administración**, en `https://cloud-admin.sicrat.com`, hace lo que hacía `adelcloud admin` por
  terminal (cuentas, sucursales, claves, desvincular, licencia, alertas) y además: el estado de cada sucursal de un
  vistazo, las solicitudes de cambio de computadora, el interruptor, la seguridad del acceso y la bitácora. Está
  pensado primero para el teléfono. La terminal sigue funcionando igual.
- **Un solo usuario, creado desde la terminal,** con contraseña y segundo factor obligatorio (una aplicación de
  códigos, TOTP), 10 códigos de respaldo y «Recordar este dispositivo 30 días». Las sesiones duran 12 horas, cinco
  fallos en 15 minutos bloquean 15 minutos, y todo queda en la bitácora con la IP.
- **El panel es el mismo programa** (`adelcloud panel`) en otro proceso y otro puerto local (`127.0.0.1:8711`),
  detrás de su propio sitio de Nginx. `cloud.sicrat.com` no responde ninguna ruta del panel. Lo del navegador va
  ya compilado dentro del programa: el VPS no necesita Node.
- **El VPS se actualiza con el paso 16** de la guía de instalación: el registro DNS, una migración nueva (`0003`),
  un servicio, un sitio de Nginx con su certificado y el usuario del panel.

El detalle del contrato, pieza por pieza, está en `contracts/v1/CAMBIOS.md`, sección 8.

### Qué se hizo

| Parte | Dónde |
| --- | --- |
| 17 decisiones tomadas al programar, cada una con su motivo | `docs/DECISIONS.md`, de D-116 a D-132 |
| La conexión automática en el contrato: la sección 5 bis, los tres códigos nuevos (§7.2), el límite de las consultas (§16.2) y la versión (§17.4) | `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`, `CAMBIOS.md` §8, `openapi.yaml`, `schemas/` |
| La referencia del contrato: los dos mensajes firmados, `AutoLinkCheck`, `AutoLink` y los códigos | `contracts/v1/reference/` (`messages.go`, `client.go`, `errors.go`, sus pruebas) |
| Los vectores: la sección nueva `auto_link_proofs`, con tres firmas buenas y cinco que deben fallar | `contracts/v1/fixtures/vectors.json`, `contracts/v1/generate-fixtures/signatures.go` |
| Las dos rutas en el servicio, las comprobaciones en orden, el reemplazo con aprobación y la bandera | `internal/linking/auto.go` y `linking.go`, `internal/httpapi/public.go`, `internal/state/` |
| La migración: la bandera, las solicitudes de reemplazo, el esquema `panel` y sus permisos | `migrations/0003_panel_y_conexion_automatica.sql` |
| El simulador se conecta en automático (`vincular-auto`, y `--solo-consultar` para solo consultar) | `tools/pos-simulator/sim/commands.go` |
| El servidor del panel: acceso, sesiones, CSRF, límite de intentos, encabezados, la API JSON y la bitácora | `internal/panel/`, `internal/panelauth/` (contraseña, TOTP y códigos), `internal/cli/panel.go` |
| Lo que el panel comparte con la terminal: las mismas funciones para las dos | `internal/admin/` |
| Los comandos del usuario del panel: `panel-usuario-crear`, `panel-contrasena` y `panel-2fa-restablecer` | `internal/cli/admin.go` y `panel.go` |
| El navegador: React, TypeScript y Vite, sin minimizar, compilado dentro del programa | `web/admin/` (`src/` y `dist/`), `scripts/build-panel.sh` |
| Un cliente de terminal de la API del panel, para la prueba de punta a punta | `tools/panel-client/` |
| La prueba de punta a punta: la sucursal se crea desde la API del panel, el simulador se conecta en automático y hay un cambio de computadora aprobado en el panel | `scripts/e2e-local.sh` |
| La guía de integración: la sección 1 bis (siete partes), la 16.4 y ajustes | `docs/INTEGRACION_ADEL_POS.md` |
| La instalación: el servicio del panel, el sitio de Nginx, las variables y el paso 16 | `deploy/`, `docs/DEPLOY_TEST_UBUNTU_24_04.md` |
| Seguridad, arquitectura y `README.md`, al día | `docs/SECURITY.md` (2.10 y 2.11 nuevas), `docs/ARQUITECTURA.md` (2.1 nueva), `README.md` |

### Las pruebas que pide el prompt (§6)

| Qué | Dónde |
| --- | --- |
| Conexión automática: cada fila de la tabla 3.3 y la consulta en cada caso | `TestAutoLinkChecks`, en `internal/integration/autolink_test.go` |
| Vincular, y el reemplazo: sin aprobación, aprobado, rechazado, aprobación vencida y aprobación de otro par | `TestAutoLinkSuccess` y `TestAutoLinkReplacement` |
| La bandera: se apaga al desvincular desde el panel y no con `by_installation` | `TestAutoLinkFlag` |
| Una firma de consulta no sirve para vincular, ni al revés, ni la de la clave manual | `TestAutoLinkSignaturesDoNotCross`, y `TestAutoLinkProofs` en la referencia, contra los vectores |
| El límite de las consultas | `TestAutoLinkLimits` |
| Panel: contraseña y TOTP (código repetido, fuera de ventana) | `TestPanelLoginAndSecondFactor`, en `internal/integration/panel_test.go`, y `internal/panelauth/` |
| Códigos de respaldo de un solo uso, dispositivo recordado (vence a los 30 días, se puede quitar), sesión que vence | `TestPanelBackupCodes`, `TestPanelRememberedDevice`, `TestPanelSessionExpiry` |
| Límite de intentos, CSRF, que sin sesión nada responde | `TestPanelLockout`, `TestPanelCSRFAndOrigin`, `TestPanelRequiresSession` |
| Cada acción queda en la bitácora; cambiar la contraseña | `TestPanelActions`, `TestPanelPasswordChange` |
| El escucha público no tiene rutas del panel, ni el del panel las de la API | `TestPanelAndAPICommandsKeepTheirRoutes`, en `panel_cli_test.go` |
| Los comandos del usuario del panel | `TestPanelUserCommands` |
| El navegador: compila sin errores de TypeScript y lo compilado no trae nada en línea | `scripts/build-panel.sh` y `TestCompiledPanel`, en `web/admin/embed_test.go` |
| Las pantallas, a 375 px y a 1280 px | La revisión visual (abajo) |
| Punta a punta | `scripts/e2e-local.sh` |

### Revisión de cierre

Corrida completa el 11 de diciembre de 2026:

| Qué | Resultado |
| --- | --- |
| `gofmt -l .` y `go vet ./...` (los tres módulos) | Sin nada que reportar |
| `go mod tidy` | Pasó `golang.org/x/crypto` (argon2id) y `golang.org/x/term` (leer la contraseña sin mostrarla) a las dependencias directas, y quitó 4 renglones sobrantes de `go.sum`. Las versiones no cambian. Después se repitieron las pruebas |
| `ADELCLOUD_REQUIRE_DB=1 go test ./...`, contra el clúster local | Pasan los 24 paquetes con pruebas (eran 21) |
| Lo mismo con `-race` en `internal/integration` | Pasa (2 min 1 s) |
| `cd contracts/v1/reference && go test ./...` | Pasa, con `TestAutoLinkProofs` |
| Regenerar `vectors.json` | Idéntico al guardado |
| `go run ./tools/contract-schemas -check` | 58 archivos generados al día |
| `scripts/validate-contract.sh --with-service` | Válido: 60 esquemas, y 1,491 respuestas reales del servicio y 112 ejemplos de error los cumplen |
| `scripts/build-panel.sh` (con `npm ci`) y `go test ./web/admin/` | Compila sin errores de TypeScript, el JavaScript sale idéntico al guardado en `web/admin/dist/`, y la prueba pasa |
| `scripts/e2e-local.sh` | Todo bien: 31 pasos en 53 segundos (eran 23). Las alertas que deja son las que provoca a propósito: 6 `link_created`, 3 `data_restored`, 3 `records_missing_after_restore`, 2 `legacy_batch_replaced`, 2 `replaced_installation_active`, 1 `link_replacement_requested`, 1 `clock_skew` y 1 `sequence_conflict` |
| Compilar para el VPS (Linux, sin cgo) | Compila |
| Los dos sitios de Nginx | Probados con Nginx de Homebrew en la Mac: cada sitio responde solo lo suyo, los encabezados llegan, el CSRF pasa a través del proxy, y un cuerpo grande recibe `413` |
| Volver a la `1.0.0` | La `1.0.0`, compilada desde su etiqueta, funciona sobre la base ya migrada con la `0003` (D-132) |
| La versión | `1.1.0-rc.1` en el programa, la referencia, `record-types.json`, `openapi.yaml` y los vectores. Ningún `"1.0.0"` en el código |
| Sin secretos ni datos personales | Se revisaron los 122 archivos que cambian o entran: ninguna llave privada, contraseña, correo ni IP. Las cadenas de conexión son las de ejemplo o enmascaradas, y ya estaban |
| Sin enlaces rotos | 97 enlaces entre documentos, 4 con ancla: ninguno roto en los documentos propios. Sigue el de la copia del contrato de licencias, que no se modifica |
| La prueba de volumen | No se repitió: `internal/records` no cambió, y en `internal/ingest` solo cambió dónde se arma la respuesta `cloud_inactive` (la misma respuesta, fuera del camino de cada registro) |

### La revisión visual

Se tomaron capturas con Chrome sin ventana: las tres pantallas de acceso (entrar, activar el segundo factor y los
códigos de respaldo), las diez pantallas del panel a 375 px y a 1280 px, un diálogo de confirmación, y el modo
oscuro de tres pantallas a los dos anchos. Son 31 capturas por ronda, y hubo tres rondas. Lo que se corrigió:

- **El filtro de estado de las sucursales se salía de la pantalla del teléfono.** Abajo de 900 px ahora es una
  lista desplegable; arriba, botones de 44 px de alto, el tamaño de un dedo.
- **La tabla de registros por tipo no cabía en el teléfono.** Ahí es una lista, y en los dos anchos queda plegada
  bajo «Ver N tipos · N registros».
- **Los conteos decían «1 sucursales».** Ahora el singular y el plural salen bien en todo el panel.
- **Las alertas, en el teléfono:** el título y su estado se acomodan sin encimarse, y el detalle y el botón
  «Atender» van al pie de cada alerta.
- **La bitácora:** el navegador se muestra solo cuando se conoce, un programa que no es navegador dice «Otro
  programa», y la hora no se parte en dos renglones.
- Una falla del propio script de capturas (las barras fijas aparecían a media página) se corrigió en el script; no
  era del panel.

El script de capturas reporta cualquier error de la consola del navegador: no reportó ninguno.

### Cada archivo que cambió

Contra la etiqueta `v1.0.0` (`git diff --stat v1.0.0`): 64 archivos cambian y 58 entran, 35 de ellos en `web/admin/`. Fuera de lo que pide el prompt no se tocó nada.

| Archivos | Por qué cambiaron |
| --- | --- |
| `contracts/v1/` (contrato, `CAMBIOS.md`, `README.md`, `openapi.yaml`, `schemas/`, `reference/`, `generate-fixtures/`, vectores) | La conexión automática y la versión. Los 55 esquemas por tipo no cambian |
| `migrations/0003_panel_y_conexion_automatica.sql` (nuevo), `internal/db/upgrade_test.go` | La migración y su prueba de actualización |
| `internal/linking/` (`auto.go` nuevo), `internal/httpapi/`, `internal/state/`, `internal/wire/`, `internal/alerts/`, `internal/ingest/ingest.go` | Las dos rutas, el reemplazo con aprobación, la bandera, la alerta `link_replacement_requested` y su límite. En `ingest.go` la respuesta `cloud_inactive` se arma ahora en `internal/state`, para usarla también aquí |
| `internal/panel/` y `internal/panelauth/` (nuevos), `internal/cli/panel.go` (nuevo), `cmd/adelcloud/main.go` | El servidor del panel |
| `internal/admin/`, `internal/cli/admin.go`, `cli.go`, `service.go`, `internal/maintenance/` | Lo que el panel comparte con la terminal, los comandos del usuario del panel, la versión, y el mantenimiento diario cierra las sesiones vencidas del panel y borra las viejas |
| `internal/config/` | Las variables del panel |
| `internal/integration/` (`autolink_test.go`, `panel_test.go` y `panel_cli_test.go` nuevos), `internal/testdb/` | Las pruebas del §6 |
| `tools/pos-simulator/sim/` | `vincular-auto` y sus pruebas |
| `tools/panel-client/` (nuevo), `scripts/e2e-local.sh` | La prueba de punta a punta |
| `web/admin/` (nuevo), `scripts/build-panel.sh` (nuevo) | El navegador, compilado y embebido |
| `scripts/validate-contract.cjs`, `tools/contract-schemas/main.go` | Validar las rutas nuevas, y la versión |
| `go.mod`, `go.sum` | argon2id y la lectura de la contraseña (`golang.org/x/crypto` y `golang.org/x/term`) |
| `deploy/` (`adelcloud-test-panel.service` y `cloud-admin.sicrat.com.conf` nuevos, `test.env.example`, `adelcloud-test`, `README.md`) | La instalación del panel |
| `docs/INTEGRACION_ADEL_POS.md`, `docs/DEPLOY_TEST_UBUNTU_24_04.md`, `docs/SECURITY.md`, `docs/ARQUITECTURA.md`, `docs/DECISIONS.md` | Las guías, la seguridad, la arquitectura y D-116 a D-132 |
| `README.md`, `AVANCE.md`, `docs/REANUDAR.md` | El estado |
| `docs/ETAPAS/ETAPA_3_PANEL_Y_CONEXION_AUTOMATICA.md` (nuevo) | El prompt de esta etapa, del propietario |

### Decisiones tomadas sin consultar

Están en `docs/DECISIONS.md`, de la D-116 a la D-132, cada una con su motivo:

| Decisión | Qué |
| --- | --- |
| D-116 | El panel es otro comando del mismo programa (`adelcloud panel`), en su propio servicio y en `127.0.0.1:8711` |
| D-117 | Lo compilado del navegador va dentro del programa, y `web/admin/dist/` entra al repositorio: el VPS no necesita Node |
| D-118 | El panel entra a la base como el usuario `app`, con la seguridad por renglón |
| D-119 | Las tablas del panel van en un esquema propio, `panel` |
| D-120 | La bitácora del panel es `panel.audit`; lo que cambia una cuenta va además a `ops.audit` |
| D-121 | Los fallos y bloqueos de acceso dejan alertas en `panel.alerts` |
| D-122 | La contraseña con argon2id, el TOTP estándar (SHA-1, 30 segundos, 6 dígitos) y los códigos de respaldo con argon2id |
| D-123 | Sesiones, dispositivos recordados y CSRF: la base guarda solo el SHA-256 de cada token |
| D-124 | El límite de intentos se guarda en la base, por IP y por correo |
| D-125 | Qué se hace desde el panel y qué solo desde la terminal (recuperar el acceso, por ejemplo) |
| D-126 | La forma de la respuesta de la consulta `POST /api/v1/links/auto/check` |
| D-127 | Dos precisiones al orden de las comprobaciones de la conexión automática |
| D-128 | Las solicitudes de reemplazo: una tabla, sus estados y su vencimiento |
| D-129 | La bandera «Conexión automática»: encendida al crear la sucursal y en las que ya existen al migrar |
| D-130 | La API del panel: sus rutas, los pasos del ingreso y qué consultas van a la bitácora |
| D-131 | El navegador: pocas dependencias, versiones exactas, nada en línea, nada guardado en el navegador |
| D-132 | La instalación del panel: su servicio, su sitio de Nginx y cómo volver atrás sin restaurar la base |

### Lo que conviene que el propietario sepa

- **Hay un archivo suelto de 17 MB en la raíz del proyecto,** sin seguimiento en git. Su nombre es un usuario y la
  IP del VPS, separados por `@`: parece un `scp` al que le faltó el `:`, que copió el programa a un archivo local
  en vez de al VPS. No se tocó. **No debe entrar al repositorio, que es público:** su nombre publicaría la IP del
  VPS. Conviene borrarlo antes del commit, y no usar `git add .` mientras siga ahí.
- **El logo del panel es un marcador de texto** («AD» sobre un cuadro azul petróleo, más «AD-EL POS»), porque no
  hay un archivo del logo en el proyecto. Cambiarlo es reemplazar el componente `Logo` de
  `web/admin/src/components/Layout.tsx` y `web/admin/public/favicon.svg`, y volver a compilar (D-131).
- **Cambiar el navegador del panel necesita Node en la Mac** (`scripts/build-panel.sh`), y el resultado
  (`web/admin/dist/`) se sube al repositorio. El VPS solo recibe el programa. Lo compilado pesa 736 KB porque no se
  minimiza, como pide la regla del proyecto.
- **El secreto del segundo factor se guarda tal cual en la base,** porque el panel lo necesita para revisar cada
  código. Quien tuviera un respaldo de la base podría generar códigos, pero le faltaría la contraseña, que solo se
  guarda como argon2id (`docs/SECURITY.md`, 1.3).
- **Si pierdes el teléfono:** entra con uno de los 10 códigos de respaldo, o restablece el segundo factor desde el
  VPS con `sudo adelcloud-test admin panel-2fa-restablecer` (guía de instalación, anexo B). Guarda los códigos
  fuera del teléfono.
- **Las sucursales que ya existen quedan con la conexión automática encendida al migrar** (D-129). En el VPS solo
  hay las del simulador. Si alguna no debe conectarse sola, se apaga en el panel.
- **Tu correo no está en ningún archivo del repositorio.** Lo escribes tú al crear el usuario (paso 16.8).
- **No se pudo probar aquí** lo que solo existe en el VPS: las unidades de systemd (la Mac no tiene systemd), el
  certificado y el paso 16 completo, igual que los pasos anteriores de la guía. El panel sí corrió en la Mac, en
  la prueba de punta a punta y en las capturas, y los sitios de Nginx se probaron con Nginx de Homebrew.
- **La conexión automática solo se ha probado con el simulador.** Lo que AD-EL POS debe revisar contra su código
  está en la guía de integración, 16.4; de esa revisión sale la `1.1.0` definitiva.
- **El prompt de esta etapa entra al repositorio público** (`docs/ETAPAS/`), como los anteriores.

### Lo que le toca al propietario

1. **Borrar el archivo suelto de la raíz** (el de 17 MB, cuyo nombre lleva la IP del VPS), o moverlo fuera del
   proyecto, para que no entre en el commit.
2. **Revisar y subir el código**, con la etiqueta `v1.1.0-rc.1`. El mensaje de commit propuesto está abajo.
3. **Sacar el commit de la etiqueta** (`git rev-parse v1.1.0-rc.1`) y ponerlo en el mensaje para AD-EL POS.
4. **Poner el registro DNS** en el proveedor del dominio: tipo `A`, nombre `cloud-admin`, apuntando a la IP del VPS
   (la misma de `cloud`). Es el paso 16.1, y tiene que estar antes del certificado.
5. **Actualizar el VPS** con el paso 16 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`, «Actualizar de 1.0.0 a 1.1.0-rc.1
   y poner el panel»: copiar `deploy/` (16.2); compilar, respaldo, instalar y migrar (16.3); el servicio del panel
   (16.4); el sitio de Nginx (16.5) y su certificado (16.6); comprobar que cada sitio responde solo lo suyo (16.7);
   crear tu usuario (16.8), entrar, activar el segundo factor y guardar los códigos (16.9); y la prueba con el
   simulador (16.10). Si algo sale mal, 16.11 dice cómo volver atrás.
6. **Llevar a la conversación de AD-EL POS** el mensaje de abajo, después de subir la etiqueta y, de preferencia,
   de actualizar el VPS, para que puedan probar contra `cloud.sicrat.com`.
7. **Sigue pendiente de la etapa 1,** antes de recibir restaurantes reales: una copia de los respaldos fuera del
   VPS, y el límite de 60 desafíos por minuto si se quiere una carga inicial más rápida.

### Textos de la entrega

**El SHA-256 del contrato** (`shasum -a 256 contracts/v1/CONTRATO_NUBE_ADEL_POS.md`):

```text
70fe346edac5271877bd48d458d88639cc0708f6d28c2a8316918d4edf2518f8
```

**El mensaje de commit propuesto** (la etiqueta es `v1.1.0-rc.1`):

```text
Etapa 3: panel de administración y conexión automática (1.1.0-rc.1)

- Contrato v1, versión 1.1.0-rc.1: la conexión automática. Un punto de venta cuya licencia trae
  cloud, y cuya sucursal ya está creada en la nube con su license_id, se vincula sin clave de
  conexión. Solo agrega: un punto de venta de la 1.0.0 sigue igual. El detalle está en
  contracts/v1/CAMBIOS.md, sección 8.
- Servicio: POST /api/v1/links/auto/check y POST /api/v1/links/auto, el reemplazo de
  computadora con aprobación del propietario y la bandera «Conexión automática» por sucursal.
  Vectores: la sección auto_link_proofs.
- Panel de administración (adelcloud panel, para cloud-admin.sicrat.com): React, TypeScript y
  Vite, compilado dentro del programa; un usuario con contraseña argon2id, segundo factor TOTP
  obligatorio, códigos de respaldo y dispositivo recordado; sesiones de 12 horas, CSRF, límite
  de intentos y bitácora con la IP.
- Migración 0003: la bandera, las solicitudes de reemplazo y el esquema panel.
- Simulador: vincular-auto. Punta a punta: la sucursal se crea desde el panel y el simulador
  se conecta en automático.
- Guía de integración: la sección 1 bis y la 16.4. Guía de instalación: el paso 16, para
  actualizar el VPS de la 1.0.0 a la 1.1.0-rc.1 y poner el panel.
- Decisiones D-116 a D-132.
```

**El mensaje para la conversación de AD-EL POS,** listo para pegar (falta poner el commit):

```text
La nube publicó la candidata 1 de la versión 1.1.0 del contrato v1: `1.1.0-rc.1`, etiqueta
`v1.1.0-rc.1` del repositorio de ADEL POS Cloud, carpeta `contracts/v1/`.

- Commit de la etiqueta: <pegar aquí el resultado de `git rev-parse v1.1.0-rc.1`>
- SHA-256 de `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`:
  70fe346edac5271877bd48d458d88639cc0708f6d28c2a8316918d4edf2518f8

Qué cambió: la conexión automática. Si la licencia de la instalación trae `cloud` y el
propietario ya creó la sucursal en la nube con ese `license_id`, el punto de venta se puede
vincular sin clave de conexión, después de que una persona acepta un aviso. Es opcional y solo
agrega: lo que hiciste con la `1.0.0` sigue funcionando igual, y la clave de conexión sigue
siendo el camino manual.

Dónde leerlo (aquí no se repite):

1. **Qué cambió, pieza por pieza:** `contracts/v1/CAMBIOS.md`, sección 8 (8.1 en corto, 8.2 cada
   cambio y dónde está, 8.3 qué te toca).
2. **En el contrato:** la sección nueva 5 bis (las dos rutas, los dos mensajes firmados, las
   comprobaciones, el cambio de computadora con aprobación y la bandera), 7.2 (tres códigos
   nuevos), 16.2 (el límite de las consultas) y 17.4.
3. **Cómo hacerlo en AD-EL POS:** `docs/INTEGRACION_ADEL_POS.md`, sección 1 bis: cuándo consultar
   (1 bis.1), los pasos (1 bis.2), qué mostrar con cada respuesta, con textos sugeridos
   (1 bis.3), el botón y el aviso (1 bis.4), la respuesta de vincular y el cambio de computadora
   (1 bis.5), desconectar (1 bis.6) y cómo probarla (1 bis.7). Hay ajustes en 0, 1.1, 1.3, 1.4,
   9, 15.2 y 15.3.

Qué te toca en tu etapa N3:

1. Copiar `contracts/v1/` sin cambios, en la etiqueta `v1.1.0-rc.1`. El cambio exacto se ve con
   `git diff v1.0.0 v1.1.0-rc.1 -- contracts/v1/`.
2. Correr `cd contracts/v1/reference && go test ./...`. Tu código debe pasar también la sección
   `auto_link_proofs` de los vectores, incluidas las cinco firmas que deben fallar.
3. Hacer la conexión automática siguiendo la guía 1 bis. Con `branch_not_ready`,
   `auto_link_disabled`, `replacement_pending_approval` o cualquier otro error, ofrece la clave
   de conexión.
4. Contestar las cuatro preguntas de la guía 16.4.
5. Revisar esta candidata contra tu código, como hiciste con la `1.0.0`, y decir qué cambiarías.
   De esa revisión sale la versión definitiva `1.1.0`.

Para probar contra la nube de prueba (`cloud.sicrat.com`), pide al propietario que cree la
sucursal con el `license_id` de tu instalación de prueba.
```

---

## Etapa 3, cambio — Logos, colores y selector de tema del panel (`1.1.0-rc.2`)

**Estado: terminado** el 11 de diciembre de 2026. Programa **`1.1.0-rc.2`**; el contrato **no cambia** (sigue en
`1.1.0-rc.1`: desde aquí las dos versiones van aparte, D-137). Etiqueta propuesta `v1.1.0-rc.2`.

**Prompt:** `docs/ETAPAS/ETAPA_3_LOGOS_COLORES_Y_TEMA.md`. Empieza sobre el commit `1ada279` (`1.1.0-rc.1`).

### Qué cambia, en corto

- **El logo de AD-EL POS** con «Cloud» a su derecha, en texto y del color del acento: en la barra del teléfono, en
  el menú lateral y, más grande y centrado, en la entrada. Se ve el logo para fondo claro u oscuro según el tema
  en uso. Ya no está el marcador «AD».
- **Los colores salen del logo** (D-134): el acento es el azul del recuadro de «POS» (`#0242c4`) y el apoyo, el
  azul claro del símbolo (`#008bfb`). En el tema oscuro, el azul del logo (`#0472fc`) no alcanza el contraste: los
  botones usan `#0369e9` y el texto, `#4094fd`, del mismo tono. Los colores de estado no cambian.
- **Selector de tema:** Automático (sigue al sistema; es la opción inicial), Claro u Oscuro. Está en la barra
  superior (teléfono), al pie del menú lateral (computadora) y en Más → Apariencia. Se guarda en el navegador y
  se aplica antes de pintar.
- **Íconos** desde el isotipo: el de la pestaña, el de iOS y los de 192 y 512 px, con un `manifest` sencillo.
- Solo cambia el frontend del panel y la versión del programa. **No hay migración** ni cambios en la API, el
  contrato, `deploy/` o Nginx.

### Las comprobaciones (§6 del prompt)

| Comprobación | Resultado |
| --- | --- |
| TypeScript | Sin errores (`npx tsc --noEmit`, y `scripts/build-panel.sh` con `npm ci`) |
| Las pruebas | Pasan todas: los 24 paquetes con pruebas (`ADELCLOUD_REQUIRE_DB=1 go test ./...`), con `gofmt` y `go vet` limpios. Nuevas en `web/admin`: `TestColorContrast` (31 combinaciones de color en los dos temas) y `TestThemeAndIcons` |
| Las capturas | 20, con Chrome sin ventana, del programa compilado sobre los datos de punta a punta: la entrada (contraseña y código), Inicio y el detalle de una sucursal, a 375 y 1280 px, en claro y en oscuro; el selector abierto en los dos anchos y Más → Apariencia. En cada una, el logo del tema en uso (medido: una sola imagen visible, la correcta, cargada); nítido (la imagen de 384 px se muestra a entre 120 y 190 px, al doble o más); «Cloud» con el mismo centro vertical que el logo; y los colores sin confundirse con los estados |
| Lo que se corrigió con las capturas | En el teléfono, las tres opciones de Apariencia no cabían y «Oscuro» quedaba cortado: ahora el ícono va arriba del texto. «Cloud» se veía un poco más grande que «ADEL»: bajó de 0.6 a 0.57 veces el alto del logo |
| El selector | 34 comprobaciones automáticas, todas bien: las tres opciones desde la barra, el menú lateral y Más; la elección sobrevive a recargar (Oscuro con el sistema en claro, y Claro con el sistema en oscuro); en Automático, el panel cambia si el sistema cambia con el panel abierto; si `localStorage` falla, queda en Automático sin error |
| Sin parpadeo | El tema escogido queda puesto antes de que exista `<body>` y antes de cargar la hoja de estilos, y nunca toma el otro valor. Con el código del panel bloqueado a propósito, la página ya se pinta del tema escogido solo con `theme.js` |
| Sin errores de CSP | La página se sirvió con la CSP del panel (`script-src 'self'`, sin `unsafe-inline`). Cero errores y cero advertencias en la consola en toda la corrida; el `manifest` carga sin errores |
| Punta a punta | `scripts/e2e-local.sh`: todo bien, 31 pasos en 51 segundos, con el panel final |
| Compilar para el VPS | Compila |
| Los originales | `assets/marca/` sin cambios (las huellas, abajo, son las mismas antes y después) |
| Fuera de `web/admin/` | Solo la versión en `internal/cli/cli.go`. `contracts/`, `deploy/` y `migrations/` no cambian |

Las capturas, su informe (`informe.json`) y el script que las tomó (`capturas.mjs`) quedaron en
`.local/capturas-tema/`, fuera del repositorio.

### Cada archivo que cambió

| Archivo | Qué |
| --- | --- |
| `assets/marca/` (nuevo, lo dejó el propietario) | Los originales: los dos logos y el isotipo. No se modifican |
| `scripts/brand-assets.sh` (nuevo) | Genera con `sips` los logos y los íconos del panel desde `assets/marca/` (D-133) |
| `web/admin/src/assets/logo-fondo-claro.png`, `logo-fondo-oscuro.png` (nuevos) | Los logos recortados, de 384 px y 33 KB |
| `web/admin/public/` | Nuevos: `favicon-32.png`, `apple-touch-icon.png`, `icon-192.png`, `icon-512.png`, `manifest.json` y `theme.js` (el tema antes de pintar). Se quitó `favicon.svg` |
| `web/admin/index.html` | Carga `theme.js` antes de los estilos, y cita los íconos y el `manifest` |
| `web/admin/src/styles.css` | Los colores en dos bloques (claro y oscuro, por `data-theme`), sin colores sueltos; estilos del logo y del selector |
| `web/admin/src/theme.ts` (nuevo) | La elección del tema: guardarla, aplicarla y seguir al sistema (D-135) |
| `web/admin/src/components/Theme.tsx` (nuevo) | El selector: el botón con sus tres opciones, y las tres opciones de Más → Apariencia |
| `web/admin/src/components/Layout.tsx`, `Icons.tsx`, `src/main.tsx` | El logo con «Cloud»; el selector en la barra y en el menú lateral; los íconos de sol, luna, automático y palomita |
| `web/admin/src/screens/Access.tsx`, `More.tsx` | El logo grande en la entrada; la sección Apariencia |
| `web/admin/contrast_test.go` (nuevo), `embed_test.go` | Las pruebas del contraste, del orden de `theme.js` y de los íconos y el `manifest` |
| `web/admin/dist/` | Lo compilado, que va dentro del programa |
| `web/admin/package.json`, `package-lock.json`, `internal/cli/cli.go` | La versión `1.1.0-rc.2` |
| `docs/DECISIONS.md` | D-133 a D-137; D-131 dice qué cambió |
| `docs/SECURITY.md`, `docs/ARQUITECTURA.md`, `README.md` | Lo que guarda el navegador, las pruebas del panel, el estado y los comandos |
| `docs/ETAPAS/ETAPA_3_LOGOS_COLORES_Y_TEMA.md` (nuevo) | El prompt de este cambio |

### Lo que conviene que el propietario sepa

- **El isotipo mide 128 × 128 px.** Los íconos de 180, 192 y 512 px salen ampliados; el de 512 (el que Android usa
  al abrir el panel desde la pantalla de inicio) se ve un poco suave. Si tienes el isotipo de 512 px o más (el de
  la tienda de Android suele serlo), ponlo en `assets/marca/isotipo.png` y corre `scripts/brand-assets.sh` y
  `scripts/build-panel.sh`.
- **Los logos entran al repositorio, que es público:** los originales en `assets/marca/` y las copias en
  `web/admin/`. De todos modos el panel los sirve a quien abra su página de entrada.
- **La elección del tema es por navegador:** se guarda en ese navegador y no viaja a la nube.
- **Desde la pantalla de inicio del teléfono,** el panel abre sin la barra del navegador. En el iPhone, ese acceso
  tiene sus propias cookies: la primera vez pide entrar otra vez, y «Recordar este dispositivo» se marca aparte.
- **Para cambiar un color a mano:** los dos primeros bloques de `web/admin/src/styles.css`; después,
  `go test ./web/admin/` dice si el contraste sigue bien, y `scripts/build-panel.sh` compila.

### Lo que le toca al propietario

1. **Revisar y subir el código,** con la etiqueta `v1.1.0-rc.2`. Entran también `assets/marca/` y el prompt
   (`docs/ETAPAS/ETAPA_3_LOGOS_COLORES_Y_TEMA.md`), que hoy están sin seguimiento. El mensaje de commit está
   abajo.
2. **Actualizar el VPS.** Es el paso 13.1 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`, sin migración, sin archivos
   nuevos de `deploy/` y sin cambios en Nginx, reiniciando **los dos** servicios. Supone que el VPS ya tiene la
   `1.1.0-rc.1` (el paso 16 hecho). Si todavía tiene la `1.0.0`, haz el paso 16 con este programa: en 16.3 verás
   `adelcloud 1.1.0-rc.2`.

   **En la Mac,** compila y copia (si el VPS es `aarch64`, con `GOARCH=arm64`):

   ```bash
   GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -o dist/adelcloud-linux ./cmd/adelcloud
   shasum -a 256 dist/adelcloud-linux
   scp dist/adelcloud-linux USUARIO@IP_DEL_VPS:adelcloud-nuevo
   ```

   **Debes ver** la huella SHA-256 del programa. Apúntala.

   **En el VPS,** compara la huella y haz un respaldo:

   ```bash
   sha256sum ~/adelcloud-nuevo
   sudo systemctl start adelcloud-test-backup.service
   sudo journalctl -u adelcloud-test-backup.service -n 4 --no-pager
   ```

   **Debes ver** la misma huella que en la Mac y `Respaldo terminado`. Si no ves `Respaldo terminado`, detente
   (anexo B).

   Guarda el programa actual, instala el nuevo y reinicia la API y el panel:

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

   ```text
   adelcloud 1.1.0-rc.2
   La base de datos ya estaba al día: no había migraciones pendientes.
   active
   active
   {"status":"ok","environment":"test"}
   {"service":"panel","status":"ok"}
   time=… level=INFO msg="panel de ADEL POS Cloud escuchando" version=1.1.0-rc.2 address=127.0.0.1:8711 environment=test timezone=America/Monterrey license_keys=…
   ```

   Después, **en el navegador**, abre `https://cloud-admin.sicrat.com`: la entrada muestra el logo con «Cloud». Ya
   adentro, Más → Versión dice «adelcloud 1.1.0-rc.2» y, en «Contrato con AD-EL POS», `1.1.0-rc.1`. Prueba el
   selector de tema. Si ves el panel anterior, recarga la página.

   **Para volver atrás** (paso 13.2; como `migrate` no cambió la base, basta regresar el programa):

   ```bash
   sudo systemctl stop adelcloud-test-api.service
   sudo install -o root -g root -m 0755 /srv/adelpos-cloud/test/bin/adelcloud.anterior /srv/adelpos-cloud/test/bin/adelcloud
   sudo systemctl start adelcloud-test-api.service
   sudo systemctl restart adelcloud-test-panel.service
   adelcloud-test version
   ```

   **Debes ver** `adelcloud 1.1.0-rc.1`.

3. **No hace falta mensaje para AD-EL POS:** este cambio no le afecta, y el contrato sigue en `1.1.0-rc.1`.
4. **Sigue pendiente de la etapa 1,** antes de recibir restaurantes reales: una copia de los respaldos fuera del
   VPS, y el límite de 60 desafíos por minuto si se quiere una carga inicial más rápida.

### Textos de la entrega

**Las huellas de los originales** (`shasum -a 256 assets/marca/*.png`), iguales antes y después del cambio:

```text
86482a6b1ae429f1a72b3781a702cd18eb5dbde099c3e4e1fcbfac74271ea470  assets/marca/isotipo.png
fece00410137a618703c5921d2ce2aac5ef06227836b75505201e58125e05434  assets/marca/logo-fondo-claro.png
82e1a563a24ebe59fa3676fbb8cae430da4ddc263034583a0f40bbd985e29116  assets/marca/logo-fondo-oscuro.png
```

**El mensaje de commit propuesto** (la etiqueta es `v1.1.0-rc.2`):

```text
Etapa 3: logos, colores y selector de tema del panel (1.1.0-rc.2)

- El panel usa el logo de AD-EL POS (el de fondo claro u oscuro, según el tema en uso) con
  «Cloud» en texto, en la barra, el menú lateral y la pantalla de entrada. Íconos de la
  pestaña, de iOS y de 192 y 512 px con un manifest sencillo. Todo se genera desde
  assets/marca/ con scripts/brand-assets.sh (sips); los originales no se tocan.
- Los colores salen del logo, todos en variables de styles.css, con contraste WCAG AA en los
  dos temas (prueba TestColorContrast). Los colores de estado no cambian.
- Selector de tema: Automático (sigue al sistema), Claro u Oscuro, en la barra, el menú lateral
  y Más → Apariencia. Se guarda en localStorage y se aplica antes de pintar con
  public/theme.js, sin scripts en línea.
- Versión del programa 1.1.0-rc.2. El contrato no cambia (1.1.0-rc.1): desde aquí las dos
  versiones van aparte.
- Decisiones D-133 a D-137.
```

---

## Etapa 3, cierre — Contrato `1.1.0` definitivo (`1.1.0`)

**Estado: terminado** el 12 de diciembre de 2026. Versión **`1.1.0`** del programa y del contrato, sin otra
candidata; etiqueta propuesta `v1.1.0`. Lo que falta es lo que le toca al propietario («Lo que le toca al
propietario», más abajo).

**Prompt:** `docs/ETAPAS/ETAPA_3_CIERRE_CONTRATO_V1_1_0.md`. Fuente: la respuesta de AD-EL POS a la candidata,
`docs/referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md`. Empieza sobre el commit `65f69d7` (`1.1.0-rc.2`).

### Qué cambia, en corto

- **Las seis correcciones de AD-EL POS entraron todas,** la 2 con la segunda opción, como decidió el propietario
  (D-138 a D-141). Ninguna cambia los mensajes firmados ni los vectores: **`auto_link_proofs` quedó idéntica, byte
  por byte**, y en `vectors.json` solo cambiaron `fixture_version` y `contract`.
- **La consulta con `replacement_pending_approval`** trae el destino (`link`, con `replaces_installation: true`),
  el campo nuevo `replacement` con la última solicitud de reemplazo de ese par (`pending`, `rejected` o `expired`,
  con sus horas) y un texto que no habla como si ya se hubiera pedido el cambio (uno sin solicitud pendiente y otro
  con una pendiente). La vinculación conserva su texto.
- **La sucursal suspendida** (ella o su cuenta) da `403 account_suspended` en la consulta y en la vinculación, con
  su texto de siempre. `404 branch_not_ready` queda solo para la sucursal que no existe.
- **Con `installation_linked_elsewhere`, `license_invalid` y `account_suspended` no se ofrece la clave,** porque
  tampoco serviría.
- **El panel** muestra en cada solicitud de cambio de computadora la revisión de la licencia presentada (y la de la
  computadora vinculada, para notar una transferencia), su `activation_id` y la dirección IP. Las anteriores dicen
  «sin dato». La IP también va en la bitácora y en el detalle de la alerta `link_replacement_requested`. Migración
  nueva: `0004`.
- **El VPS se actualiza con el paso 17** de la guía de instalación: respaldo, programa, migración `0004` y
  reiniciar la API y el panel. Para volver atrás basta con regresar el programa.

El detalle del contrato, pieza por pieza, está en `contracts/v1/CAMBIOS.md`, sección 9.

### Qué se hizo

| Parte | Dónde |
| --- | --- |
| Las decisiones del propietario (D-138 a D-141) y las de este cierre (D-142 a D-145), cada una con su motivo | `docs/DECISIONS.md` |
| Corrección 2: la comprobación 6 separa la sucursal que no existe de la suspendida | `internal/linking/auto.go` |
| Corrección 1: el destino, `replacement` y los dos textos de la consulta | `internal/linking/auto.go` (`lastReplacement`), `internal/wire/wire.go`, `internal/httpapi/public.go` y `server.go`, `internal/apierr/apierr.go` |
| Los datos nuevos de la solicitud: guardarlos, la bitácora y la alerta | `migrations/0004_datos_de_las_solicitudes_de_reemplazo.sql` (nueva), `internal/linking/auto.go` (`recordReplacement`) |
| El panel: «Licencia presentada», «Activación» y «Dirección IP» | `internal/admin/reports.go`, `internal/panel/data.go`, `web/admin/src/types.ts` y `screens/BranchDetail.tsx`, `web/admin/dist/` |
| El contrato: 5 bis.5, 5 bis.6 (con su ejemplo y la tabla de los dos textos), 5 bis.8, 7.2, el encabezado y 17.4 | `contracts/v1/CONTRATO_NUBE_ADEL_POS.md` |
| Esquema y OpenAPI: `AutoLinkReplacement` y las reglas de cuándo vienen `link` y `replacement`; cuatro ejemplos nuevos de la consulta y el `403` de `POST /api/v1/links/auto` | `contracts/v1/schemas/responses.schema.json`, `contracts/v1/openapi.yaml` |
| La referencia: `AutoLinkReplacement`, los tres estados, los dos textos y `ReplacementCheckText`; la errata | `contracts/v1/reference/` (`client.go`, `errors.go`, `messages.go`, `contract_doc_test.go`, `doc.go`) |
| Lo que cambió desde la candidata | `contracts/v1/CAMBIOS.md`, sección 9 |
| La guía: 1 bis.1, 1 bis.3, 1 bis.4, 1 bis.5, 9, 15.3 y 16.4 (las correcciones y las respuestas a las cuatro preguntas) | `docs/INTEGRACION_ADEL_POS.md` |
| El simulador muestra el destino y en qué va la solicitud; la prueba de punta a punta lo revisa antes y después de pedir el cambio | `tools/pos-simulator/sim/commands.go`, `scripts/e2e-local.sh` (paso 29) |
| La versión `1.1.0` | `internal/cli/cli.go`, `web/admin/package.json`, `contracts/v1/reference/doc.go`, `tools/contract-schemas/main.go`, `record-types.json`, `openapi.yaml`, vectores |
| El paso 17: actualizar el VPS de la `1.1.0-rc.2` a la `1.1.0` | `docs/DEPLOY_TEST_UBUNTU_24_04.md` |

### Cómo se probó

| Qué | Prueba |
| --- | --- |
| Sucursal suspendida y cuenta suspendida dan `account_suspended`, en la consulta y en la vinculación; la que no existe, `branch_not_ready` | `TestAutoLinkChecks`, en `internal/integration/autolink_test.go` |
| `replacement` en cada caso: nunca pedida (`null`), pendiente (con la hora de la primera petición), rechazada, una nueva pendiente después de un rechazo, aprobada (`ready`, sin el campo), aprobación vencida (`expired`, con la hora de la aprobación) y ya usada (`null`); los dos textos; el destino | `TestAutoLinkReplacement` y `TestAutoLinkReplacementCheckShowsTarget` |
| `link` y `replacement` vienen solo cuando corresponde (y `replacement` es `null` y no falta) | `expectCheck` y `checkFields`, en las mismas pruebas, sobre el JSON tal como llega |
| La revisión, el `activation_id` y la IP se guardan, y van en la bitácora y en la alerta | `TestAutoLinkReplacement` y `TestPanelActions` |
| La `0004` sobre datos de la `1.1.0-rc.2`: la solicitud vieja queda sin datos, y el usuario de la aplicación tiene permiso en las columnas nuevas | `internal/db/upgrade_test.go` |
| Los dos textos están tal cual en el contrato, y `ReplacementCheckText` escoge bien | `TestContractReplacementCheckTexts`, en `contracts/v1/reference/` |
| El esquema acepta lo correcto y rechaza lo demás (14 casos: `replacement` con otro código, `link` nulo con el reemplazo, `decided_at` con `pending`…) | Prueba suelta con ajv, durante el paso 6; después, las respuestas reales del servicio con `validate-contract.sh --with-service` |
| Las pantallas, a 375 px y a 1280 px, en tema claro y oscuro | La revisión visual (abajo) |

### Revisión de cierre

Corrida completa el 12 de diciembre de 2026:

| Qué | Resultado |
| --- | --- |
| `gofmt -l .`, `go build ./...` y `go vet ./...` | Sin nada que reportar |
| `ADELCLOUD_REQUIRE_DB=1 go test ./...`, contra el clúster local | Pasan los 24 paquetes con pruebas |
| Lo mismo con `-race` en `internal/integration` | Pasa (2 min 4 s) |
| `cd contracts/v1/reference && go test ./...` | Pasa: 32 pruebas |
| Regenerar `vectors.json` y `record-types.json` | Solo cambian la versión (`fixture_version`, `contract` y `contract_version`). `auto_link_proofs`, idéntica byte por byte |
| `go run ./tools/contract-schemas -check` | 58 archivos generados al día |
| `scripts/validate-contract.sh --with-service` | Válido: Redocly sin errores; 60 esquemas; 41 sobres, 100 envolturas y 86 contenidos de registro, y 57 formatos de los vectores; 113 ejemplos de error comparados con la tabla del contrato; 1,523 respuestas reales del servicio (59 combinaciones de ruta, estado y código) cumplen su esquema |
| `scripts/build-panel.sh` y `go test ./web/admin/` | Compila sin errores de TypeScript y la prueba pasa |
| `scripts/e2e-local.sh` | Todo bien: 31 pasos en 56 segundos, con `adelcloud 1.1.0`. Las alertas son las mismas que en la etapa 3 |
| Compilar para el VPS (Linux, sin cgo) | Compila |
| Volver a la `1.1.0-rc.2` | Las pruebas de integración del commit `65f69d7`, corridas sobre una base con la `0004`, pasan todas (D-145) |
| Sin secretos ni datos personales | Ninguna llave privada, contraseña, correo ni IP en lo que cambia o entra, incluidos el prompt y la respuesta de AD-EL POS |
| Sin enlaces rotos | 77 enlaces entre los documentos que cambiaron, con sus anclas: ninguno roto |

### La revisión visual

Capturas con Chrome sin ventana del detalle de una sucursal con una solicitud pendiente nueva (con sus tres datos)
y otra anterior a la migración («sin dato»), a 375 px y a 1280 px, en tema claro y oscuro: cuatro capturas, 25
comprobaciones de la página, todas bien, sin errores en la consola y con la política de seguridad de contenido
activa. En el teléfono, los tres datos nuevos van uno debajo de otro y el `activation_id` se parte sin salirse de
la pantalla. No hubo nada que corregir.

### Cada archivo que cambió

Contra la etiqueta `v1.1.0-rc.2` (`git status`): 39 archivos cambian, 4 entran y 1 sale.

| Archivos | Por qué cambiaron |
| --- | --- |
| `contracts/v1/` (contrato, `CAMBIOS.md`, `README.md`, `openapi.yaml`, `schemas/responses.schema.json`, `schemas/record-types.json`, `reference/`, vectores) | Las correcciones 1, 2, 4 y 6, y la versión |
| `migrations/0004_datos_de_las_solicitudes_de_reemplazo.sql` (nuevo), `internal/db/upgrade_test.go` | La migración y su prueba sobre datos de la `rc.2` |
| `internal/linking/auto.go`, `internal/httpapi/public.go` y `server.go`, `internal/apierr/apierr.go`, `internal/wire/wire.go` | Las correcciones 1 y 2 y los datos de la solicitud |
| `internal/admin/reports.go`, `internal/panel/data.go`, `web/admin/src/` | El panel |
| `web/admin/dist/` (sale `index-Dprv-il4.js`, entra `index-BeHrvM-r.js`) | El panel compilado |
| `internal/integration/autolink_test.go` y `panel_test.go` | Las pruebas |
| `tools/pos-simulator/sim/commands.go`, `scripts/e2e-local.sh` | El simulador y la prueba de punta a punta |
| `internal/cli/cli.go`, `web/admin/package.json`, `package-lock.json`, `tools/contract-schemas/main.go` | La versión |
| `docs/INTEGRACION_ADEL_POS.md`, `docs/DEPLOY_TEST_UBUNTU_24_04.md`, `docs/SECURITY.md`, `docs/ARQUITECTURA.md`, `docs/DECISIONS.md` | Las guías, la seguridad (2.10), la arquitectura (6) y D-138 a D-145 |
| `README.md`, `AVANCE.md`, `docs/REANUDAR.md` | El estado |
| `docs/ETAPAS/ETAPA_3_CIERRE_CONTRATO_V1_1_0.md` y `docs/referencia/RESPUESTA_CONTRATO_NUBE_1_1_RC1.md` (nuevos) | El prompt de este cierre y la respuesta de AD-EL POS, que dejó el propietario |

Fuera de lo que pide el prompt no se tocó nada.

### Decisiones tomadas sin consultar

Están en `docs/DECISIONS.md`, cada una con su motivo:

| Decisión | Qué |
| --- | --- |
| D-142 | Cómo responde la consulta con `replacement_pending_approval`: `replacement` viene solo con ese código (objeto o `null`); cuál es la «última» solicitud; cómo se traducen los estados internos; `requested_at` es la primera petición; los dos textos van en la referencia |
| D-143 | Con `account_suspended` en la conexión automática no se ofrece la clave: es la tercera excepción de 5 bis.5 |
| D-144 | Los datos nuevos de la solicitud son los de su última petición; la bitácora y la alerta, los de la primera |
| D-145 | El programa y el contrato vuelven a la misma versión, `1.1.0`, y para volver atrás en el VPS basta con regresar el programa |

### Lo que conviene que el propietario sepa

- **Dos precisiones del contrato que AD-EL POS no revisó** (el prompt pide anotarlas aquí). Salieron al aplicar
  las correcciones 1 y 2, y no cambian nada de lo que envía el punto de venta. Van también en `CAMBIOS.md` 9.3, en
  la guía 16.4 y en el mensaje para AD-EL POS, para que las confirme o pida otra cosa:
  1. **Qué solicitud trae `replacement`** (contrato 5 bis.6, D-142): la que sigue abierta, si hay, y si no, la más
     reciente. Una aprobación vencida sin usarse es `expired`, con la hora de la aprobación en `decided_at`. Una
     solicitud que ya sirvió para vincular cuenta como si no existiera (`null`). La respuesta de AD-EL POS solo
     pedía «la última» y los estados `pending`, `rejected` y `expired`.
  2. **`account_suspended` no ofrece la clave** (contrato 5 bis.5, D-143): es lo que decidiste para la guía («el
     `message` y nada que vincule»). Para que el contrato no dijera lo contrario, la viñeta de la corrección 4
     quedó con tres excepciones en lugar de dos.
- **No hizo falta ningún otro cambio del contrato** fuera de las seis correcciones y esas dos precisiones.
- **El texto de `account_suspended` no cambió** (D-140): dice «Tu cuenta está suspendida…» también cuando la
  suspendida es solo la sucursal.
- **La consulta ahora le dice el destino** (cuenta y sucursal) a la computadora que pide entrar en lugar de otra.
  Ya se lo decía con `ready`: requiere la misma licencia firmada para ese `license_id` (`docs/SECURITY.md`, 2.10).
- **Las solicitudes de cambio de computadora que ya existan en el VPS** quedan con «sin dato» en los tres datos
  nuevos. Si no hay ninguna pendiente o aprobada, el panel no muestra ninguna, como antes.
- **No se pudo probar aquí** lo que solo existe en el VPS: el paso 17 completo. El programa, la migración y el
  panel sí corrieron en la Mac, en las pruebas, en la prueba de punta a punta y en las capturas.
- **El prompt y la respuesta de AD-EL POS entran al repositorio público** (`docs/ETAPAS/` y `docs/referencia/`),
  como los anteriores. Se revisaron: no traen datos personales ni direcciones.

### Lo que le toca al propietario

1. **Revisar y subir el código,** con la etiqueta **anotada** `v1.1.0`. Entran también los cuatro archivos nuevos
   (la migración `0004`, el prompt, la respuesta de AD-EL POS y el JavaScript nuevo del panel), y sale
   `web/admin/dist/assets/index-Dprv-il4.js`. El mensaje de commit está abajo. Por ejemplo:

   ```bash
   git add -A
   git status
   git commit -F mensaje.txt
   git tag -a v1.1.0 -m "Contrato v1 y programa 1.1.0"
   git push origin main v1.1.0
   ```

   (`mensaje.txt` es el mensaje de abajo, guardado fuera del proyecto o borrado antes del `git add`.)
2. **Sacar el commit de la etiqueta** y ponerlo en el mensaje para AD-EL POS. Como la etiqueta es anotada, el
   comando es:

   ```bash
   git rev-parse v1.1.0^{commit}
   ```

   (Sin `^{commit}` da el identificador de la etiqueta, no el del commit.)
3. **Actualizar el VPS** con el paso 17 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`, «Actualizar de 1.1.0-rc.2 a
   1.1.0»: compilar y copiar, respaldo, instalar, migrar (`0004`) y reiniciar la API y el panel (17.1); comprobar
   en el panel y con el simulador (17.2). Si algo sale mal, 17.3 dice cómo volver atrás. Si el VPS todavía tiene la
   `1.0.0`, es el paso 16 con este programa (lo dice el inicio de la guía).
4. **Llevar a la conversación de AD-EL POS** el mensaje de abajo, después de subir la etiqueta y, de preferencia,
   de actualizar el VPS.
5. **Sigue pendiente de la etapa 1,** antes de recibir restaurantes reales: una copia de los respaldos fuera del
   VPS, y el límite de 60 desafíos por minuto si se quiere una carga inicial más rápida.

### Textos de la entrega

**El SHA-256 del contrato** (`shasum -a 256 contracts/v1/CONTRATO_NUBE_ADEL_POS.md`):

```text
2404c17374c9f78f48757bbb4b6e88a7f77b4723b27e86688fa3c2d7fb502dfe
```

**El mensaje de commit propuesto** (la etiqueta es `v1.1.0`, anotada):

```text
Etapa 3, cierre: contrato v1 definitivo y programa 1.1.0

- Contrato v1, versión 1.1.0: la candidata 1.1.0-rc.1 con las seis correcciones de la
  revisión de AD-EL POS. Los mensajes firmados y auto_link_proofs no cambian. El detalle
  está en contracts/v1/CAMBIOS.md, sección 9.
- La consulta de conexión automática con replacement_pending_approval trae el destino
  (link, con replaces_installation true), el campo replacement con la última solicitud de
  reemplazo del par y un texto propio, distinto con una solicitud pendiente.
- Una sucursal suspendida, o su cuenta, da 403 account_suspended en la conexión
  automática; 404 branch_not_ready queda para la sucursal que no existe.
- Con installation_linked_elsewhere, license_invalid y account_suspended no se ofrece la
  clave de conexión. Guía de integración: 1 bis, 9, 15.3 y 16.4 con las respuestas de
  AD-EL POS.
- Panel: la revisión y el activation_id de la licencia presentada y la IP de cada
  solicitud de reemplazo («sin dato» en las anteriores). La IP también va en la bitácora y
  en la alerta link_replacement_requested. Migración 0004.
- Simulador y prueba de punta a punta: el destino y el estado de la solicitud.
- Guía de instalación: el paso 17, para actualizar el VPS de la 1.1.0-rc.2 a la 1.1.0.
- Decisiones D-138 a D-145.
```

**El mensaje para la conversación de AD-EL POS,** listo para pegar (falta poner el commit):

```text
La nube publicó la versión definitiva 1.1.0 del contrato v1: `1.1.0`, etiqueta `v1.1.0` del
repositorio de ADEL POS Cloud, carpeta `contracts/v1/`. No hubo otra candidata: tus seis
correcciones a la `1.1.0-rc.1` entraron todas.

- Commit de la etiqueta: <pegar aquí el resultado de `git rev-parse v1.1.0^{commit}`>
- SHA-256 de `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`:
  2404c17374c9f78f48757bbb4b6e88a7f77b4723b27e86688fa3c2d7fb502dfe

Los mensajes firmados no cambian: `auto_link_proofs` es idéntica, byte por byte. En
`vectors.json` solo cambian `fixture_version` y `contract`.

Cómo quedó cada corrección:

1. La consulta con `replacement_pending_approval` trae el destino (`link`, con
   `replaces_installation: true`), el campo nuevo `replacement` con la última solicitud de
   este par (`status` `pending`, `rejected` o `expired`, `requested_at` y `decided_at`, o
   `null` si nunca la pidió) y un texto propio: uno sin solicitud pendiente y otro con una
   pendiente. Contrato 5 bis.6 y 5 bis.8; guía 1 bis.3 a 1 bis.5.
2. Con la segunda opción: la sucursal que no existe da `404 branch_not_ready`; la que existe,
   pero está suspendida (ella o su cuenta), da `403 account_suspended`, con su texto de
   siempre. Igual en la consulta y en la vinculación. Contrato 5 bis.5 y 7.2.
3. `cloud_inactive`: buscar una actualización de la licencia y volver a revisar. Guía 1 bis.3.
4. Con `installation_linked_elsewhere`, recuperar la vinculación con `GET /api/v1/status` y
   ofrecer «Desconectar»; con `license_invalid`, buscar actualización de la licencia. Sin la
   clave. Contrato 5 bis.5; guía 1 bis.3, 1 bis.5 y 9.
5. No se consulta al arrancar; el límite de consultas se comparte con cualquier instalación
   que salga por la misma dirección; el aviso de la pantalla principal, solo a quien tiene
   «Administrar Reportes en línea». Guía 1 bis.1.
6. La errata: `reference/messages.go` dice «secciones 5, 5 bis y 6».

Tus respuestas a las cuatro preguntas quedaron en la guía 16.4.

Dos precisiones de la nube que no revisaste (no cambian nada de lo que envías); si alguna
no te sirve, dilo y se cambia en una `1.1.x`:

- `replacement` trae la solicitud que sigue abierta, si hay; si no, la más reciente. Una
  aprobación que venció sin usarse es `expired`, con la hora de la aprobación en
  `decided_at`. Una solicitud que ya sirvió para vincular cuenta como si nunca la hubieras
  pedido: `null`.
- `account_suspended` en la conexión automática tampoco ofrece la clave (con la sucursal
  suspendida, la clave da `link_code_invalid`): es la tercera excepción de 5 bis.5, junto a
  las dos de tu corrección 4. Se muestra el `message` y nada que vincule.

Dónde leerlo (aquí no se repite):

1. Qué cambió desde la candidata, pieza por pieza: `contracts/v1/CAMBIOS.md`, sección 9 (9.1
   en corto, 9.2 cada cambio y dónde está, 9.3 las dos precisiones, 9.4 qué te toca).
2. En el contrato: 5 bis.5, 5 bis.6, 5 bis.8, 7.2 y 17.4.
3. En la guía de integración (`docs/INTEGRACION_ADEL_POS.md`): 1 bis.1, 1 bis.3, 1 bis.4,
   1 bis.5, 9, 15.3 y 16.4.

Ya puedes hacer tu etapa N3, la conexión automática, contra la `1.1.0`:

1. Copiar `contracts/v1/` sin cambios, en la etiqueta `v1.1.0`. El cambio exacto desde la
   candidata se ve con `git diff v1.1.0-rc.1 v1.1.0 -- contracts/v1/`.
2. Correr `cd contracts/v1/reference && go test ./...`.
3. Hacer la conexión automática con la guía 1 bis y probarla con la lista de 15.3.

Para probar contra la nube de prueba (`cloud.sicrat.com`), pide al propietario que cree la
sucursal con el `license_id` de tu instalación de prueba.
```

---

## Contrato `1.1.1` — El identificador de la sucursal en la conexión automática (`1.1.1`)

**Estado: terminado** el 13 de diciembre de 2026. Programa y contrato en **`1.1.1`**, sin candidata; etiqueta
propuesta `v1.1.1`. Lo que falta es lo que le toca al propietario (abajo).

**Prompt:** `docs/ETAPAS/CONTRATO_V1_1_1_BRANCH_ID.md`. Empieza sobre el commit `01a39b7` (`1.1.0`). Decisiones:
D-146 a D-150.

### Resultado

- **Solo agrega.** La consulta de conexión automática trae `link.branch_id` (con `ready`, `already_linked` y
  `replacement_pending_approval`), y la respuesta `200` de `POST /api/v1/links/auto` también.
- **`POST /api/v1/links/auto` acepta `expected_branch_id`**, opcional. Si la sucursal de la licencia ya es otra,
  responde `409 branch_mismatch` (comprobación 6 bis, entre la 6 y la 7) sin escribir nada: ni vinculación, ni
  licencia, ni solicitud de reemplazo, ni alerta, ni bitácora. Gasta su desafío y cuenta para el límite por IP.
  `null` es lo mismo que no mandarlo; un formato inválido da `400`. La consulta lo ignora.
- **Los mensajes firmados y `auto_link_proofs` no cambian:** en `vectors.json` solo cambiaron `fixture_version` y
  `contract` (comprobado campo por campo contra el commit anterior).
- **No hay migración.** En el VPS es solo cambiar el programa y reiniciar la API y el panel (paso 18).
- `POST /api/v1/links` y `GET /api/v1/status` no cambian (D-146).
- El simulador manda `expected_branch_id` y muestra el `branch_id`; la prueba de punta a punta lo revisa.

El detalle, pieza por pieza: `contracts/v1/CAMBIOS.md`, sección 10.

### Cómo se probó

Corrida completa el 13 de diciembre de 2026, todo bien:

| Comprobación | Resultado |
| --- | --- |
| `gofmt -l .`, `go build ./...`, `go vet ./...` | Sin avisos |
| `ADELCLOUD_REQUIRE_DB=1 go test -count=1 ./...` | Pasan todas |
| Integración con `-race` | Pasa (123 s) |
| La referencia (`cd contracts/v1/reference && go test ./...`) | Pasa |
| `scripts/validate-contract.sh --with-service` | Válido: 60 esquemas, 63 formatos de peticiones, 114 ejemplos de error y 1,575 respuestas reales del servicio (60 combinaciones de ruta, estado y código) |
| El panel (`scripts/build-panel.sh` y `go test ./web/admin/`) | Compila y pasa; lo compilado no cambió |
| `scripts/e2e-local.sh` | Todo bien: 31 pasos, 58 s |

La prueba nueva, `TestAutoLinkExpectedBranch` (`internal/integration/autolink_test.go`), cubre: `branch_id` en la
consulta en los tres casos y en la respuesta de vincular; sin `expected_branch_id` (y con `null`) vincula como en la
`1.1.0`; con el correcto, vincula; con otro (de otra sucursal o inexistente), `branch_mismatch` sin escribir nada,
también ya vinculada y al pedir el cambio de computadora (no guarda la solicitud ni crea la alerta); siete formatos
inválidos dan `400` en ese campo; la sucursal renombrada con el mismo `branch_id` vincula y responde el nombre
nuevo; el orden (después de la 6, antes de la 7); y que cuenta para el límite por IP. Se comprobó que la prueba
falla si se quita la comprobación 6 bis.

### Lo que conviene que el propietario sepa

- **El cliente de referencia cambió de firma** (no el contrato): `Client.AutoLink` recibe `expectedBranchID` y
  devuelve `AutoLinkResponse`. Va en `CAMBIOS.md` y en el mensaje para AD-EL POS (D-149).
- **En los esquemas**, la consulta tiene su propio cuerpo, `AutoLinkCheckRequest`; `AutoLinkRequest` queda como el
  de la vinculación (D-147).
- Fuera de lo que pedía el prompt, solo se tocaron dos cosas necesarias para que las comprobaciones pasen:
  `scripts/validate-contract.cjs` (cada ruta automática con su esquema; la tabla 7.2 pasa de 28 a 29 códigos) y el
  número de versión en los README.

### Lo que le toca al propietario

1. **Revisar y subir el código,** con la etiqueta **anotada** `v1.1.1`. Entra también el prompt nuevo
   (`docs/ETAPAS/CONTRATO_V1_1_1_BRANCH_ID.md`). Por ejemplo:

   ```bash
   git add -A
   git status
   git commit -F mensaje.txt
   git tag -a v1.1.1 -m "Contrato v1 y programa 1.1.1"
   git push origin main v1.1.1
   ```

   (`mensaje.txt` es el mensaje de abajo, guardado fuera del proyecto.)
2. **Sacar el commit de la etiqueta** para el mensaje de AD-EL POS: `git rev-parse v1.1.1^{commit}`.
3. **Actualizar el VPS** con el paso 18 de `docs/DEPLOY_TEST_UBUNTU_24_04.md`, «Actualizar de 1.1.0 a 1.1.1»:
   compilar y copiar, respaldo, cambiar el programa y reiniciar la API y el panel (18.1); comprobar en el panel y
   con el simulador, que ya muestra el `branch_id` (18.2). Para volver atrás basta con regresar el programa (18.3).
4. **Llevar a AD-EL POS** el mensaje de abajo, después de subir la etiqueta.

### Textos de la entrega

**El SHA-256 del contrato** (`shasum -a 256 contracts/v1/CONTRATO_NUBE_ADEL_POS.md`):

```text
431519116899bde24acb97e002a16d277e62d30d7360e3d2396428be44588efb
```

**El mensaje de commit propuesto** (la etiqueta es `v1.1.1`, anotada):

```text
Contrato v1.1.1: el identificador de la sucursal en la conexión automática

- La consulta de conexión automática trae link.branch_id con ready, already_linked y
  replacement_pending_approval, y la respuesta 200 de POST /api/v1/links/auto también.
- POST /api/v1/links/auto acepta expected_branch_id, opcional y fuera del mensaje
  firmado. Si la sucursal de la licencia ya es otra, 409 branch_mismatch (comprobación
  6 bis) sin escribir nada. Los mensajes firmados y auto_link_proofs no cambian.
- Esquemas (AutoLinkCheckRequest, AutoLink, AutoLinkResponse), openapi.yaml, referencia
  (Client.AutoLink con expectedBranchID) y contracts/v1/CAMBIOS.md, sección 10.
- Simulador: manda expected_branch_id y muestra el branch_id; la prueba de punta a punta
  lo revisa.
- Guía de integración: 1 bis, 9 y 16.5. Guía de instalación: paso 18, sin migración.
- Decisiones D-146 a D-150.
```

**El mensaje para AD-EL POS,** listo para pegar (falta poner el commit):

```text
Tu petición del identificador de la sucursal entró en la versión 1.1.1 del contrato v1:
etiqueta `v1.1.1` del repositorio de ADEL POS Cloud, carpeta `contracts/v1/`.

- Commit de la etiqueta: <pegar aquí el resultado de `git rev-parse v1.1.1^{commit}`>
- SHA-256 de `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`:
  431519116899bde24acb97e002a16d277e62d30d7360e3d2396428be44588efb

Qué cambió (solo agrega; los mensajes firmados y `auto_link_proofs` no cambian):

- La consulta trae `link.branch_id` con `ready`, `already_linked` y `rejected` por
  `replacement_pending_approval`. La respuesta 200 de `POST /api/v1/links/auto`, también.
- `POST /api/v1/links/auto` acepta `expected_branch_id` (UUID en minúsculas, opcional,
  fuera de la firma; `null` es lo mismo que no mandarlo). Si la sucursal de la licencia ya
  es otra: `409 branch_mismatch`, `retryable: false`, `details` vacío, sin escribir nada.
  Es la comprobación 6 bis: después de la 6 y antes de la 7.
- `POST /api/v1/links` y `GET /api/v1/status` no cambian.

Dónde leerlo: `contracts/v1/CAMBIOS.md`, sección 10; contrato 5 bis.3, 5 bis.5, 5 bis.6,
5 bis.7, 7.2 y 17.5; guía de integración 1 bis.2 a 1 bis.5 y 16.5.

Qué ajustar en tu N3:

1. Guardar el `link.branch_id` de la consulta cuyo destino muestras.
2. Mandarlo como `expected_branch_id` en «Aceptar y conectar», «Recuperar la conexión» y
   «Pedir el cambio».
3. Confirmar el destino por el `branch_id`, no por el nombre: con el mismo `branch_id` y
   otro nombre, mostrar el nombre nuevo y seguir.
4. Con `branch_mismatch`: volver a consultar, mostrar el destino nuevo con su aviso y no
   vincular sin que la persona acepte otra vez.
5. En la referencia, `Client.AutoLink` recibe `expectedBranchID` y devuelve
   `AutoLinkResponse`.

Copia `contracts/v1/` sin cambios en `v1.1.1` y corre `cd contracts/v1/reference && go test
./...`. El cambio exacto: `git diff v1.1.0 v1.1.1 -- contracts/v1/`.
```

---

## Lo que sigue

| Etapa | Qué |
| --- | --- |
| En AD-EL POS | Su etapa N3: la conexión automática contra la `1.1.1`, con la guía 1 bis y la lista de 15.3, y su prueba contra `cloud.sicrat.com`. Además, lo que ya tenía en curso: la tabla de salida, el envío en segundo plano y la pantalla «Reportes en línea» (`docs/referencia/RESPUESTAS_CONTRATO_NUBE.md`, sección 5) |
| Portal | Cuentas con contraseña; que el dueño vincule y desvincule sus sucursales; avisos por correo |
| Reportes | Los reportes en línea, con el día comercial de cada restaurante |
| Producción | Otro entorno, con las llaves de licencias de producción y respaldos fuera del servidor |
