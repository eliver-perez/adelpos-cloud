# Contrato v1 entre AD-EL POS y ADEL POS Cloud

Esta carpeta es **todo lo que AD-EL POS necesita** para enviar sus datos a ADEL POS Cloud: qué manda, cómo lo firma
y qué responde la nube. AD-EL POS la copia **sin cambios**.

**Versión `1.1.1`.** Etiqueta del repositorio: `v1.1.1`. A la `1.0.0` solo le agrega la conexión automática
(secciones 5 bis y 17.4 del contrato, desde la `1.1.0`) y, en la `1.1.1`, el identificador de la sucursal para
confirmar su destino (sección 17.5). Un punto de venta hecho para la `1.0.0` o para la `1.1.0` sigue funcionando
igual.

## Qué hay aquí

| Archivo | Qué es | Cómo se mantiene |
| --- | --- | --- |
| [`CONTRATO_NUBE_ADEL_POS.md`](CONTRATO_NUBE_ADEL_POS.md) | **El contrato**, en español. Si otro archivo difiere, **manda este** | A mano |
| [`CAMBIOS.md`](CAMBIOS.md) | Lo que cambió de una versión a la siguiente, cambio por cambio: qué secciones del contrato, qué esquemas, qué parte de la referencia y qué vectores. De la candidata 1 a la candidata 2 (secciones 1 a 6), de la candidata 2 a la `1.0.0` (sección 7), de la `1.0.0` a la `1.1.0-rc.1` (sección 8), de la `1.1.0-rc.1` a la `1.1.0` (sección 9) y de la `1.1.0` a la `1.1.1` (sección 10) | A mano |
| [`openapi.yaml`](openapi.yaml) | OpenAPI 3.1: las rutas, los encabezados, los cuerpos, las respuestas y los errores, con ejemplos | A mano |
| [`schemas/batch.schema.json`](schemas/batch.schema.json) | El sobre de un lote y la envoltura de cada registro | A mano |
| [`schemas/record.schema.json`](schemas/record.schema.json) | La envoltura de un registro suelto. Apunta a la definición que está en el esquema del lote | A mano |
| [`schemas/requests.schema.json`](schemas/requests.schema.json) | Los cuerpos de pedir un desafío, vincular (con clave o con la conexión automática), entregar una licencia y desvincularse, y los formatos de texto (UUID, llave, firma, instante, clave de conexión) | A mano |
| [`schemas/responses.schema.json`](schemas/responses.schema.json) | Las respuestas `200` de cada ruta | A mano |
| [`schemas/error.schema.json`](schemas/error.schema.json) | La forma de un error y lo que trae `details` con cada código | A mano |
| [`schemas/records/`](schemas/records/) | **Un esquema por tipo de registro** (55): las columnas de `data` | Generado |
| [`schemas/record-types.json`](schemas/record-types.json) | La lista de los tipos de registro, legible por un programa: su regla de `id`, sus columnas, si cambian o solo se agregan, y las columnas prohibidas | Generado |
| [`schemas/annex-columns.json`](schemas/annex-columns.json) | Las columnas de cada tabla de AD-EL POS de las que salieron los esquemas (extraídas del esquema 31; las tablas del contrato no cambian en el 32). Sirve para probarlos | Generado |
| [`reference/`](reference/) | Código de referencia en Go, **solo con la biblioteca estándar** (módulo `adelpos.example/cloud-contract`, Go 1.22) | A mano, salvo `recordtypes_gen.go` |
| [`fixtures/vectors.json`](fixtures/vectors.json) | Los vectores de prueba: casos con su resultado esperado | Generado |
| [`generate-fixtures/`](generate-fixtures/) | El programa que genera los vectores, de forma determinista | A mano |

Todos los esquemas son JSON Schema 2020-12.

## Cómo se usa desde AD-EL POS

1. **Lee el contrato.** Empieza por la sección 1.2, «El recorrido completo».
2. **Copia o adapta `reference/`.** Trae, ya probado contra los vectores:
   - los cuatro mensajes firmados y su verificación (`messages.go`): vincular con clave, consultar y vincular con la
     conexión automática, y firmar una petición;
   - la normalización de la clave de conexión (`linkcode.go`);
   - los formatos: base64url canónico, UUID e instantes (`encoding.go`);
   - el texto decimal exacto (`decimal.go`);
   - la validación del sobre de un lote (`batch.go`) y de cada registro contra su tipo (`records.go`,
     `recordtypes_gen.go`);
   - la comparación de la hora (`clock.go`);
   - el catálogo de errores, con lo que debe hacer el punto de venta en cada uno (`errors.go`);
   - un cliente de ejemplo, que pide el desafío, firma y envía cada petición, y obtiene de la dirección base el
     host que se firma (`client.go`). También consulta el entorno de la nube antes de vincular (`Health` y
     `EnvironmentMatches`; contrato, sección 3.2), y hace la conexión automática (`AutoLinkCheck` y `AutoLink`;
     contrato, sección 5 bis). En AD-EL POS la firma debe pasar por su módulo de licencias:
     la llave privada no sale de ahí.
3. **Pasa los vectores con tu propio código.** Las secciones 1 a 8 y 14 de `fixtures/vectors.json` no necesitan un
   servidor (contrato, sección 18). Las secciones 9 a 13 son escenarios paso a paso y sirven como ejemplos de cada
   respuesta de la nube; `scenario_format`, dentro del archivo, explica cómo se leen.
4. **Valida lo que envías mientras desarrollas.** Un lote se revisa con `schemas/batch.schema.json`, y el `data` de
   cada registro con `schemas/records/<type>.schema.json`. Dos límites de los esquemas:
   - JSON Schema acepta `1.0` como entero, y el contrato pide los enteros sin punto decimal ni exponente;
   - un esquema no puede comprobar que una fecha exista, ni que el `id` de un registro coincida con sus columnas.

   El código de `reference/` sí revisa todo eso, igual que la nube: la nube valida con ese mismo código.
5. **Prueba contra una nube.** La guía de integración
   ([`docs/INTEGRACION_ADEL_POS.md`](../../docs/INTEGRACION_ADEL_POS.md)) explica cómo levantar una nube local y
   cómo usar el entorno de prueba `cloud.sicrat.com`. La guía no es parte de esta carpeta: está en el repositorio
   de ADEL POS Cloud (`github.com/eliver-perez/adelpos-cloud`), en la misma etiqueta que este contrato, y el enlace
   solo funciona ahí.

Las semillas y las llaves de los vectores son **públicas y solo sirven para pruebas**. Una nube que confíe en esas
llaves solo debe existir en la computadora de un desarrollador.

## Cómo comprobar la carpeta

Desde esta carpeta, en cualquier lugar donde esté copiada:

```
cd reference && go test ./...
```

Esas pruebas ejecutan los vectores contra el código de referencia y comparan el contrato en español con el código:
la tabla de errores, las tablas de tipos de registro, los ejemplos de mensajes firmados y los límites. También
prueban, contra un servidor de mentira, la consulta de entorno del cliente de ejemplo.

Las demás comprobaciones se hacen en el repositorio de ADEL POS Cloud, desde su raíz:

| Comando | Qué comprueba |
| --- | --- |
| `scripts/validate-contract.sh` | Que `openapi.yaml` es OpenAPI 3.1 válido y sus ejemplos cumplen sus esquemas; que los esquemas son JSON Schema 2020-12 válidos y dicen lo mismo que los vectores; y que los ejemplos de error traen el estado y el texto de la tabla del contrato |
| `scripts/validate-contract.sh --with-service` | Lo anterior y, además, que **las respuestas reales del servicio** cumplen los esquemas: corre las pruebas de integración guardando cada respuesta de la API y las valida. También comprueba que cada error que el servicio devuelve en una ruta esté documentado en esa ruta de `openapi.yaml`. Necesita el clúster local de pruebas |
| `go run ./tools/contract-schemas -check` | Que los archivos generados de `schemas/` y `reference/recordtypes_gen.go` están al día |
| `cd contracts/v1/generate-fixtures && go run .` | Regenera `fixtures/vectors.json`. Debe dejar el archivo idéntico |
| `ADELCLOUD_REQUIRE_DB=1 go test ./...` | Que el servicio cumple el contrato: ejecuta contra una nube real las secciones 9 a 13 de los vectores, y comprueba que los campos de sus respuestas son los de `schemas/responses.schema.json` y `schemas/error.schema.json`. Necesita el clúster local de pruebas |

`scripts/validate-contract.sh` usa dos validadores de npm, que trae con `npx` (necesita Node.js):

- **Redocly CLI** (`@redocly/cli` 2.87.0), con sus reglas recomendadas en modo estricto, para el OpenAPI y sus
  ejemplos;
- **ajv** (8.20.0), para los esquemas y los vectores.

## Cómo se cambia

- **Lo generado no se edita a mano.** Los esquemas de `schemas/records/`, `record-types.json`,
  `annex-columns.json` y `reference/recordtypes_gen.go` salen de `tools/contract-schemas` (en el repositorio de
  ADEL POS Cloud), que lee las tablas de AD-EL POS y la lista de tipos del contrato. `fixtures/vectors.json` sale de
  `generate-fixtures/`.
- **Un cambio al contrato se hace en todos los archivos a la vez:** el documento, el OpenAPI, los esquemas, el
  código de referencia y los vectores. Las comprobaciones de arriba fallan si alguno se queda atrás.
- **Dentro de la versión 1 solo se agregan cosas opcionales** (contrato, sección 17): campos, tipos de registro,
  columnas, códigos de error y valores de `reason`. Un cambio incompatible sería la versión 2, en otra carpeta
  (`contracts/v2/`), con otra ruta (`/api/v2`) y otros prefijos de firma.
