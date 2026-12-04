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

Antes de publicar el contrato `v1.0.0` (están explicadas en `docs/INTEGRACION_ADEL_POS.md`, sección 16):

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

## Lo que sigue

| Etapa | Qué |
| --- | --- |
| En AD-EL POS | La tabla de salida, el envío en segundo plano y la pantalla de configuración. Con sus respuestas se cierra el contrato `v1.0.0` |
| Portal | Cuentas con contraseña; que el dueño vincule y desvincule sus sucursales; avisos por correo |
| Reportes | Los reportes en línea, con el día comercial de cada restaurante |
| Producción | Otro entorno, con las llaves de licencias de producción y respaldos fuera del servidor |
