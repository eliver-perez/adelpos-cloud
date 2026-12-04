# ADEL POS Cloud

El servicio en la nube que recibe los datos de los restaurantes que usan AD-EL POS, para sus reportes en línea.

**Estado: etapa 2 terminada (`1.0.0-rc.2`).** La nube ya recibe, verifica y guarda los datos de un punto de
venta, en un entorno de **pruebas** (`cloud.sicrat.com`). El contrato con AD-EL POS es la **candidata 2**: trae
los cambios que salieron de revisarlo contra el código de AD-EL POS, y falta que AD-EL POS la confirme para
publicar la `v1.0.0`. Todavía no hay portal ni reportes: son las etapas que siguen. El detalle de lo hecho y lo
que falta está en [`AVANCE.md`](AVANCE.md).

## Qué hace hoy

- **Vincula** una instalación de AD-EL POS con una sucursal, con una clave de un solo uso, la licencia de la
  instalación y una firma hecha con su llave.
- **Recibe lotes firmados** con las ventas, los cobros, los cortes de caja, los catálogos, el inventario y el
  historial del sistema anterior: 55 tipos de registro.
- **Los guarda separados por cuenta,** sin duplicar y sin borrar nada por su cuenta.
- **Detecta** un respaldo restaurado, una copia de la computadora, un reloj mal puesto, totales que no cuadran y
  un historial importado otra vez, y lo deja como alerta.
- **Decide sola** si una sucursal tiene derecho al servicio, con la licencia firmada que le entrega la
  instalación. Nunca consulta al servidor de licencias.

## Documentos

| Si quieres… | Lee |
| --- | --- |
| Saber qué se hizo y qué falta | [`AVANCE.md`](AVANCE.md) |
| **Integrar AD-EL POS con la nube** | [`docs/INTEGRACION_ADEL_POS.md`](docs/INTEGRACION_ADEL_POS.md) y el contrato |
| Las reglas exactas: mensajes, firmas, errores, límites | [`contracts/v1/CONTRATO_NUBE_ADEL_POS.md`](contracts/v1/CONTRATO_NUBE_ADEL_POS.md) (la carpeta: [`contracts/v1/`](contracts/v1/README.md)) |
| Qué cambió en el contrato de la candidata 1 a la candidata 2 | [`contracts/v1/CAMBIOS.md`](contracts/v1/CAMBIOS.md) |
| **Instalar el entorno de pruebas** en el VPS | [`docs/DEPLOY_TEST_UBUNTU_24_04.md`](docs/DEPLOY_TEST_UBUNTU_24_04.md) (los archivos: [`deploy/`](deploy/README.md)) |
| Entender cómo está hecho | [`docs/ARQUITECTURA.md`](docs/ARQUITECTURA.md) |
| Las amenazas, las limitaciones y la privacidad | [`docs/SECURITY.md`](docs/SECURITY.md) |
| El porqué de cada decisión | [`docs/DECISIONS.md`](docs/DECISIONS.md) |
| Los requisitos, el modelo de datos de AD-EL POS y sus respuestas al contrato | [`docs/requisitos/`](docs/requisitos/) y [`docs/referencia/`](docs/referencia/) |

## Qué hay en el repositorio

```
cmd/adelcloud/      el programa: un solo binario con comandos (api, migrate, maintenance, admin)
internal/           el servicio
migrations/         el esquema de la base, incluido dentro del programa
contracts/v1/       el contrato con AD-EL POS: documento, OpenAPI, esquemas, referencia en Go y vectores
third_party/        el contrato de licencias v1.1.1, copiado sin cambios
tools/              el generador de esquemas y el simulador de punto de venta
scripts/            la base local de pruebas, la prueba de punta a punta y la validación del contrato
deploy/             lo que se instala en el VPS
docs/               los documentos
```

## Probarlo en una Mac

Hace falta Go (la versión exacta se descarga sola: la fija `go.mod`) y PostgreSQL 18 (`brew install postgresql@18`).
Para validar el contrato hace falta además Node.js, por `npx`.

```
scripts/dev-db.sh start        # un clúster propio de PostgreSQL en 127.0.0.1:55710
scripts/e2e-local.sh           # compila, levanta una nube y la usa con el simulador: 23 pasos, unos 25 segundos
```

La segunda orden es la demostración completa: crea una cuenta y una sucursal, vincula un punto de venta
simulado, sube su carga inicial, simula un día de operación con su corte de control, restaura un respaldo, hace
una copia del equipo y transfiere la licencia a otra computadora. Después, con otra sucursal, importa el
historial del sistema anterior dos veces y empieza una época nueva a propósito. Deja todo en `.local/e2e/` para
revisarlo.

El clúster local es solo de este proyecto (`.local/pgdata`). **No toca la base de AD-EL POS** que pueda estar
corriendo en la misma computadora.

## Comandos para desarrollar

| Para | Comando |
| --- | --- |
| Compilar y revisar | `gofmt -l . && go build ./... && go vet ./...` |
| Todas las pruebas, con la base | `ADELCLOUD_REQUIRE_DB=1 go test ./...` |
| Las pruebas de la referencia del contrato | `cd contracts/v1/reference && go test ./...` |
| Validar el contrato (OpenAPI y esquemas) | `scripts/validate-contract.sh`; con `--with-service` valida también las respuestas reales del servicio |
| Regenerar los vectores de prueba | `cd contracts/v1/generate-fixtures && go run .` (dos veces da el mismo archivo) |
| Regenerar los esquemas de los registros | `go run ./tools/contract-schemas` (para solo comprobar: `-check`) |
| La prueba de volumen: 2 millones de registros | `ADELCLOUD_REQUIRE_DB=1 ADELCLOUD_VOLUME=1 go test -timeout 60m -run TestVolume -v ./internal/integration/` |
| El simulador de punto de venta | `go run ./tools/pos-simulator ayuda` |
| La base local | `scripts/dev-db.sh start`, `stop`, `status`, `psql [dev\|test\|e2e]` |
| Compilar para el VPS | Paso 5 de la guía de instalación |

Sin `ADELCLOUD_REQUIRE_DB=1`, las pruebas de integración se saltan si el clúster local no está corriendo.

## Reglas del repositorio

- **Es público: no entra ningún secreto.** Solo ejemplos de configuración. Las contraseñas de la base local
  quedan en `.local/`, que no se sube. Las llaves privadas que sí están aquí son las de prueba del contrato,
  públicas a propósito, y una nube real no confía en ellas.
- **El código se lee:** nombres en inglés, comentarios en español que explican cada función, sin minimizar.
- **El contrato se cambia completo o no se cambia:** el documento, `openapi.yaml`, los esquemas, la referencia y
  los vectores dicen lo mismo, y las pruebas lo vigilan. Ver «Cómo se cambia» en
  [`contracts/v1/README.md`](contracts/v1/README.md).
- Toda decisión que se aparta del plan queda en [`docs/DECISIONS.md`](docs/DECISIONS.md), con su motivo.

## Lo que sigue

1. **AD-EL POS confirma la candidata 2,** con [`contracts/v1/CAMBIOS.md`](contracts/v1/CAMBIOS.md). Con eso se
   publica la `v1.0.0`: el mismo código, con el número de versión cambiado.
2. **AD-EL POS programa su parte,** con la guía de integración y la carpeta `contracts/v1/` copiada sin cambios.
3. **El portal:** cuentas con contraseña, y que el dueño vincule y desvincule sus sucursales. El panel de
   administración irá en `cloud-admin.sicrat.com`.
4. **Los reportes en línea,** con el día comercial de cada restaurante.
5. **El entorno de producción.**
