# ADEL POS Cloud — Etapa 2: contrato v1.0.0 (candidata 2) y correcciones de la instalación

Prompt para Claude Code. Es la **segunda etapa** del repositorio `adelpos-cloud`. La etapa 1 está terminada, etiquetada como `v1.0.0-rc.1` e instalada en el VPS (`cloud.sicrat.com`).

Léelo completo antes de empezar.

---

## 0. Cómo trabajas

Siguen vigentes todas las reglas de la etapa 1 (`docs/ETAPAS/ETAPA_1_CONTRATO_V1_Y_ENTORNO_PRUEBA_v2.md`, sección 0) y las de `CLAUDE.md`. Las más importantes:

- **Autonomía:** si un cambio es correcto y las pruebas pasan, sigues sin esperar. Te detienes solo ante `sudo`, servicios externos, riesgos irreversibles o cambios en el VPS (esos los hace el propietario con la guía que escribes).
- **No hagas commits, etiquetas ni envíos al repositorio.**
- **Código legible:** sin ofuscar ni minimizar, con `gofmt` y comentarios en español en cada función.
- **Nunca toques los clústeres de PostgreSQL de AD-EL POS** que hay en la Mac.
- **`docs/REANUDAR.md`:** esta es una etapa nueva. En la primera sesión **reescríbelo** para esta etapa (prompt vigente, plan nuevo con sus pasos) y actualízalo después de cada paso.
- **Agentes:** como dice `CLAUDE.md`, trabaja solo por omisión; máximo 2 a la vez y solo si ahorran trabajo.
- Cada decisión que tomes por tu cuenta va en `docs/DECISIONS.md`, siguiendo la numeración (la última es D-086).

---

## 1. Contexto

1. **La etapa 1 está instalada y probada en el VPS.** El propietario siguió `docs/DEPLOY_TEST_UBUNTU_24_04.md`: los pasos 0 a 10 y 12 salieron como dice la guía, incluida la prueba final con el simulador y una licencia real de `licensing.sicrat.com`. **El paso 11 (respaldo) falló** (sección 6).
2. **AD-EL POS revisó el contrato `v1.0.0-rc.1`** contra su código (`main`, esquema 32) y entregó **`docs/referencia/RESPUESTAS_CONTRATO_NUBE.md`**. Léelo completo: es la fuente de esta etapa. Contesta las 8 preguntas, confirma que las columnas coinciden al 100 % y propone **16 cambios (C1 a C16)** en su sección 4.
3. **El propietario decidió** sobre esos cambios (sección 2).

Al terminar esta etapa, la conversación de AD-EL POS revisará la candidata 2 y, si está bien, el propietario etiquetará la misma versión como `v1.0.0`. Después AD-EL POS copiará `contracts/v1/` sin cambios para su propia implementación.

---

## 2. Decisiones del propietario (04/12/2026)

Regístralas en `docs/DECISIONS.md` (D-087 en adelante), cada una con su motivo:

1. **Se aceptan C1 a C12 y C14 a C16** de `RESPUESTAS_CONTRATO_NUBE.md`, tal como están propuestos.
2. **C13 no se aplica.** `restaurant_accounts.notes` **sí se envía**, junto con el nombre y el teléfono del cliente. Motivo: quien accede a la nube es el mismo dueño del negocio, que ya ve esos datos en su punto de venta. Queda como **idea para después** (no en esta versión): un ajuste en AD-EL POS para que el dueño decida si se envían los datos de clientes, aplicado solo de ese momento en adelante.
3. **Aviso de privacidad:** no se hace un documento formal en esta versión. AD-EL POS muestra un aviso en su pantalla «Reportes en línea» antes de conectar la sucursal (qué datos se guardan en la nube, quién los ve y que se puede desconectar), y el dueño lo acepta. **La nube no hace nada por esto.** Actualiza `docs/SECURITY.md` §5.4.
4. **La carpeta `docs/` se versiona:** quítala del `.gitignore`. Antes, revisa que ningún archivo de `docs/` tenga secretos (contraseñas, llaves privadas, cadenas de conexión reales).
5. **La pantalla de AD-EL POS se llama «Reportes en línea»**, no «Configuración › ADEL POS Cloud». Corrige la guía y el contrato donde la nombren.
6. **El panel de administración de la nube** irá en `cloud-admin.sicrat.com`, en una etapa posterior. Solo anótalo; no se construye en esta etapa.
7. **Versión de esta etapa: `1.0.0-rc.2`** (servicio y contrato). Cuando AD-EL POS confirme, el propietario pondrá la etiqueta `v1.0.0` en el mismo commit; el contrato y el servicio deben poder quedarse así, por lo que la versión dentro de los archivos se cambiará a `1.0.0` en un commit mínimo aparte (sección 8.3).

---

## 3. Alcance

**Entra:**

1. Aplicar C1 a C12 y C14 a C16 en **todas** las piezas del contrato, siguiendo `contracts/v1/README.md`, «Cómo se cambia»: el documento, `openapi.yaml`, los esquemas (generados y escritos a mano), `reference/`, el generador de vectores y `vectors.json`.
2. Los cambios del servicio que esos puntos requieren (sección 5), con su migración y sus pruebas.
3. Actualizar el simulador para que se comporte como el AD-EL POS que describe el contrato nuevo (sección 5.6).
4. Corregir el respaldo y la guía de instalación (sección 6), con los pasos para actualizar el VPS que ya tiene la `rc.1`.
5. Versionar `docs/` y actualizar la guía de integración, la arquitectura, la seguridad y las decisiones.
6. Un documento de cambios para que AD-EL POS revise rápido la candidata 2 (sección 7).

**No entra:** el panel de administración, el portal, los reportes, las tablas tipadas para reportes, el correo y la regla de revinculación semanal.

---

## 4. Cambios al contrato

Para cada uno, la fuente exacta es su texto en `RESPUESTAS_CONTRATO_NUBE.md` §4 y la sección de §2 o §3 que cita. Aquí va lo que hay que hacer en este repositorio. Usa la numeración real del contrato (`CONTRATO_NUBE_ADEL_POS.md`) y de la guía (`docs/INTEGRACION_ADEL_POS.md`), que es la que citan las respuestas.

**C1. La tabla de salida sin candado** (respuestas §3.1).
- Guía §4.2: reescribirla con el diseño de diferencia de instantáneas (secuencia, `xid8`, disparador mínimo que solo escribe tipo, `id` y borrado si cambió una columna que viaja, lectura `REPEATABLE READ READ ONLY` de lo visible ahora y no en la instantánea anterior). Incluir el porqué y la prueba que hizo AD-EL POS (0 perdidos y 0 duplicados en 27,837 renglones; el cursor por posición sin candado perdió alrededor del 60 %).
- Guía §4.3: el armado de cada registro es fuera de la transacción de la venta, en el trabajo de envío, leyendo en la misma instantánea, con un solo serializador en Go.
- Guía §4.4 y §4.5: ajustar lo que dependía del candado.
- Contrato §8.5: quitar «que sigue el orden de confirmación».
- Contrato §17.3.1: darlo por confirmado con este diseño.
- Incluir lo que AD-EL POS debe cuidar: el pool propio del trabajo de envío y el aviso si una transacción queda abierta mucho tiempo.

**C2. La versión de los tipos que cambian.**
- Contrato §8.5: «su `version` crece cada vez que **ese** registro cambia».
- Contrato §8.2: un registro puede llegar por los dos flujos, con contenido igual o con versión menor, y no es un error.
- Guía: en `live`, versión = posición + 1; en la carga inicial, los tipos que cambian llevan `1`.
- **Revisa que el servicio ya lo cumpla** (D-030, D-063, D-064) y agrega a los vectores un escenario: un registro que llega primero por `live` con versión 7 y después por `history` con versión 1 en la misma época, y queda la 7.

**C3. Cortes de control: una vez al día y sin candado.**
- Contrato §12.3 y guía §11: el texto de las respuestas (calculado en la misma instantánea con que se arma el envío, después de los registros de esa instantánea; uno al día con el retraso por `server_id`; uno al terminar la carga inicial; uno al arrancar si el último tiene más de 24 horas).
- Agregar: si los registros de una instantánea ocupan varios lotes, el corte va **al final del último**; y el corte posterior a la carga inicial se envía por `live` solo **después** de recibir el `200` del lote `history` con `complete: true`.
- **Revisa que la comparación del servicio** (D-034, D-062) siga siendo correcta con estas reglas, también con los registros que llegan dos veces por C4. Ajústala si no y agrégalo a los vectores.

**C4. La carga inicial por partes** (respuestas §3.4).
- Guía §5: reescribirla con los seis pasos (instantánea `S0`, páginas en transacciones cortas con llave en orden físico, versión `1`, `complete: true` en la última página, cortes solo después de la última página, historial omitido si ya está completo), con el porqué de cada uno y las mediciones.

**C5. La época con semilla propia.**
- Contrato §11.2: la fórmula solo como ejemplo; quitar «32 caracteres hexadecimales»; agregar que restaurar la carpeta de datos completa (copia, Time Machine, instantánea de máquina virtual) no cambia la época, que la nube lo nota con `sequence_conflict` y que la salida es empezar una época nueva a propósito.
- Guía §6: `md5(semilla ‖ ':' ‖ OID ‖ ':' ‖ system_identifier)` con la semilla en la tabla de estado de AD-EL POS; época nueva a propósito = semilla nueva; cuándo se usa (respuestas §2.3).

**C6. El historial importado dos veces.** Es el único cambio con lógica nueva en el servicio (sección 5.2).
- Contrato §9.7 y §11.5:
  1. al cerrar la carga inicial de una época nueva, un lote de `legacy_import_batches` que **no** llegó en esa época queda como **reemplazado**;
  2. la nube respeta el `status` que envía AD-EL POS en cualquier época: con `status: "replaced"` el lote queda reemplazado;
  3. un lote reemplazado **conserva sus filas `legacy_*`**, que dejan de contar en los reportes; y sale de `legacy_batches_complete`, que solo lista lotes completos y no reemplazados;
  4. `legacy_import_batches` agrega la columna `replaced_by`.
- Guía: AD-EL POS empieza una época nueva (semilla nueva) después de importar o reemplazar el historial estando vinculado.

**C7. `unit_cancellation`: campos nuevos, todos opcionales:** `event_id` (uuid), `item_id` (uuid), `version_id` (uuid), `quantity_before` (integer), `table_id` (uuid), `table_name` (text), `table_union_id` (uuid), `table_union_name` (text).
- Contrato §10.1 y su esquema.
- Guía §12.1: las fuentes correctas de código, variante y categoría (`restaurant_orders.pricing_snapshot`, con la receta de `payments/recognition.go:157-182`), y de dónde sale cada campo nuevo.

**C8. Tipo nuevo `restaurant_item_versions`:** solo `id`, `item_id`, `version`, `quote_line` y `created_at`; **solo se agrega**; `id` = su UUID. **No** se envía `request`.
- Toma los tipos y la nulidad de las columnas del anexo A de `docs/referencia/MODELO_DATOS_PARA_NUBE.md`. Si la tabla no está completa en el anexo, usa lo que dicen las respuestas y anótalo como decisión.
- Quitar `restaurant_item_versions` de la lista de «lo que nunca se envía» (contrato §9.8 y guía §14), aclarando que viaja solo con esas columnas.
- La columna `version` de esta tabla es un dato del registro (`data.version`). No tiene relación con la `version` del sobre del registro: dilo en el contrato para que nadie las confunda.

**C9. Tipo nuevo `cash_shift_reports`:** solo `id`, `shift_id`, `kind`, `sequence`, `previous_report_id`, `covered_from`, `covered_to`, `created_by`, `device_id`, `operation_id` y `created_at`; **solo se agrega**; sin `snapshot`.

**C10. Entorno y dirección.**
- Contrato §3.2: «El entorno de una nube lo dice `GET /api/health`. Cada entorno tiene su propio nombre; hoy, `cloud.sicrat.com` es `test`».
- Contrato §3.2 o guía §1: AD-EL POS consulta `GET /api/health` antes de vincular y, si el entorno no es el de su licencia, lo dice sin gastar la clave.
- Comprueba que `/api/health` ya devuelve `environment`, y que esa ruta esté en `openapi.yaml` con su esquema.

**C11. Quién genera la clave.** Contrato §5.1: «La genera la nube, desde el panel de administración o, cuando exista, desde el portal del dueño». Guía §1.1: «La clave de conexión de la sucursal».

**C12. Lo que nunca se envía y el esquema de origen.**
- Contrato §9.1: «esquema 32 (sin cambios en las tablas del contrato desde el 31)».
- Contrato §9.8: agregar `license_used_unlocks`.
- Contrato §9.4: `users` y `roles` no incluyen la identidad reservada de soporte (`users.support`) ni el rol reservado (`roles.reserved`). Es una regla de AD-EL POS; la nube no la verifica (no recibe esas columnas). Dilo así.
- `tools/contract-schemas` y sus pruebas: que el origen diga esquema 32.

**C14. Borrar de la tabla de salida solo lo confirmado.** Guía §8: «Después del `200` se borran los renglones de ese lote», con el porqué.

**C15. La firma y la licencia.**
- Guía §3: la función de firma comprueba que el primer renglón sea exactamente `ADELPOS-CLOUD-V1-LINK` o `ADELPOS-CLOUD-V1-REQ`, con 10 u 12 renglones respectivamente, y devuelve el par con que firmó.
- Guía §1.2: «la licencia vigente del gestor de la licencia» (no `vigente.lic`).
- Guía §10: la entrega a la nube se encola y la hace el trabajo de fondo, nunca dentro de la aceptación de la licencia.

**C16. Formatos.** Contrato §2.4 (nota) y guía §4.3: no usar `to_jsonb` ni `row_to_json` para armar `data` (dan números JSON y `+00:00`); en Go, los instantes con `.UTC()` y seis decimales, y los importes redondeados a la escala de su columna. Agrega a `decimal_cases` y a los casos de instantes de los vectores un ejemplo inválido de cada forma (`12.50` como número JSON, `…+00:00`).

**C13 no se aplica** (sección 2). Asegúrate de que el contrato siga diciendo que `restaurant_accounts` va con todas sus columnas, incluida `notes`.

**Además, las correcciones menores de las respuestas §3.12:** los enlaces del contrato a `docs/` (que ahora sí viaja en el repositorio), la línea de `signingIdentity()` que cambió con la L2 (`licensing/manager.go:1020-1032`) y la recuperación de la vinculación con `GET /status` después de restaurar un respaldo anterior a vincularse (guía, una nota).

---

## 5. Cambios en el servicio

### 5.1 Lo que no cambia

Las rutas, las firmas, los desafíos, los errores, los límites y la validación por tipo siguen igual. Los tipos nuevos (C8 y C9) y los campos nuevos de `unit_cancellation` (C7) entran por el mismo camino genérico de `facts.records`.

### 5.2 El historial reemplazado (C6)

Una migración nueva (`0002_…`) y la lógica para:

1. **Estado de cada lote del historial** por sucursal: completo, reemplazado y por qué (`replaced_by_pos`, cuando AD-EL POS lo envía con `status: "replaced"`; `not_in_epoch`, cuando no llegó en la carga inicial de una época nueva), con su fecha.
2. **Al cerrar la carga inicial de una época nueva** (`complete: true`): los lotes de `legacy_import_batches` que no llegaron en esa época pasan a reemplazados (`not_in_epoch`). Sus filas `legacy_*` **se conservan**. Esto sustituye, para el historial, la excepción de D-031: actualiza D-031 o escribe una decisión nueva que diga cómo quedan las dos reglas.
3. **En cualquier época:** un registro de `legacy_import_batches` con `status: "replaced"` deja ese lote reemplazado (`replaced_by_pos`).
4. **`data.legacy_batches_complete`** lista solo lotes completos y **no** reemplazados.
5. **Los cortes de control del historial** (D-062) se comparan solo contra las filas de lotes no reemplazados, o contra las de un `batch_id` si el corte lo indica.
6. **Una alerta** cuando un lote queda reemplazado, con el motivo.
7. **`adelcloud admin registros`** muestra los lotes del historial con su estado.
8. En los vectores (`epoch_scenarios` o una sección nueva), los cuatro casos reales de las respuestas §2.7: reemplazo sin restaurar, restaurar antes de la importación, restaurar entre la importación A y su reemplazo B, y la época nueva que AD-EL POS empieza después de importar estando vinculado.

Deja escrito cómo filtrarán los reportes las filas de un lote reemplazado (por ejemplo, una vista o una condición sobre el estado del lote), aunque los reportes sean de una etapa posterior.

### 5.3 Los cortes de control (C3)

Si al revisar C3 encuentras que la comparación necesita cambiar, cámbiala con su decisión y sus vectores. Si no, deja escrito en la decisión por qué ya cumple.

### 5.4 Versión

`1.0.0-rc.2` en el servicio (`adelcloud version`), en el contrato y en `openapi.yaml`.

### 5.5 Pruebas

Las mismas de la etapa 1, todas pasando, más:

- los escenarios nuevos de los vectores (C2, C3, C6, C7, C8, C9, C16) recorridos por HTTP en las pruebas de integración;
- la prueba que compara los esquemas con el anexo A, incluidos los tipos nuevos;
- la prueba de equivalencia entre el contrato y el código (`contract_doc_test.go`), actualizada.

### 5.6 El simulador

Que se comporte como el AD-EL POS que describe el contrato nuevo:

- **carga inicial:** los tipos que cambian con versión `1`; en `live`, versión = posición + 1;
- **cortes de control:** un comando para el corte diario y el corte al terminar la carga inicial, con las reglas de C3 (al final del último lote de la instantánea; el posterior a la carga, solo después del `200` de `complete: true`);
- **época con semilla:** un comando para empezar una época nueva a propósito;
- **historial reemplazado:** un comando que simule importar el historial otra vez (lote nuevo, el anterior con `status: "replaced"`) y la época nueva que lo acompaña;
- **tipos nuevos:** genera `restaurant_item_versions` (con `quote_line` coherente con las ventas) y `cash_shift_reports` (cortes parciales de algún turno), y `unit_cancellation` con los campos de C7;
- **datos de clientes:** algunas cuentas con `notes`.

Actualiza `scripts/e2e-local.sh` para que recorra también el historial reemplazado, la época a propósito y el corte posterior a la carga inicial.

---

## 6. La instalación

### 6.1 El respaldo falla en el VPS

Al correr `sudo systemctl start adelcloud-test-backup.service`, el diario mostró:

```
adelcloud-test-backup[…]: Respaldando la base en /srv/adelpos-cloud/test/backup/adelcloud_test-20261204T055809Z.dump
adelcloud-test-backup[…]: setpriv: setresuid failed: Operation not permitted
adelcloud-test-backup[…]: ERROR: pg_dump no pudo respaldar la base. No se borró ningún respaldo anterior.
```

Diagnóstico que hizo el propietario:

- `systemctl show` dice que la unidad conserva `cap_setuid` y `cap_setgid` en `CapabilityBoundingSet`, con `User=root` y `NoNewPrivileges=yes`.
- Con `systemd-run`, el mismo `setpriv --reuid postgres --regid postgres --init-groups id -un` **funciona** sin protecciones y con **cada una** de estas por separado: `NoNewPrivileges`, `RestrictSUIDSGID`, `SystemCallArchitectures=native`, `LockPersonality`, `RestrictNamespaces`, `RestrictRealtime`, `PrivateDevices`, `ProtectClock`, `ProtectKernelTunables`, `ProtectKernelModules`, `ProtectKernelLogs`, `ProtectControlGroups`, `ProtectHostname`, `ProtectSystem=strict`, `PrivateTmp`, `ProtectHome` y `RestrictAddressFamilies=AF_UNIX`.
- No se probaron la combinación completa ni `IPAddressDeny=any`, `ReadWritePaths`, `UMask`, `Nice` ni `IOScheduling*`.

**Lo que se pide: eliminar el cambio de usuario** en lugar de perseguir qué protección lo bloquea, porque no se puede probar systemd en la Mac.

- **El servicio de respaldo corre directamente como `User=postgres`** (`Group=postgres`), que es quien puede respaldar toda la base por su conexión local. Nada de `setpriv`.
- **La carpeta de respaldos pasa a ser de `postgres:postgres`, `0700`.** Motivo para la decisión: el usuario `postgres` ya tiene acceso a todos los datos de la base, así que ser dueño de los respaldos no le da nada nuevo; y así ningún proceso necesita cambiar de usuario.
- Conserva todo lo demás del guion (archivo temporal, comprobación con `pg_restore --list`, nombre definitivo, borrar los de más de 14 días solo si el respaldo salió bien, el aviso de la copia fuera del VPS) y las protecciones de la unidad que sigan teniendo sentido.
- Actualiza D-080 (o escribe una decisión nueva que lo sustituya) y `docs/SECURITY.md` §3.5.

### 6.2 La guía de instalación

1. **Paso 3.4:** el texto de `ss -ltnp` confunde las columnas. La salida real fue `LISTEN 0 200 127.0.0.1:5432 0.0.0.0:* users:(("postgres",…))`, sin renglón `[::1]:5432`. Debe decir que lo que importa es la **columna de la dirección local** (`127.0.0.1:5432`); que `0.0.0.0:*` en la columna remota es normal; que lo peligroso es ver `0.0.0.0:5432` o `*:5432` en la local; y que el renglón `[::1]:5432` puede no aparecer si el VPS no usa IPv6.
2. **Paso 11:** con el respaldo nuevo (`User=postgres`, carpeta de `postgres`), con sus «Debes ver».
3. **Paso 12:** aclara dos cosas que confundieron al propietario:
   - la licencia del simulador es para **un restaurante ficticio** (nunca la de un restaurante real, porque queda atada a la identidad del simulador), y su plan debe incluir `cloud` (una prueba sin `cloud` en su plan no admite el agregado);
   - si se pierde de la pantalla el `license_id` o un identificador: volver a correr `licencia-importar` con el mismo archivo es inofensivo, y `admin listar` muestra cuentas y sucursales. No volver a crear la cuenta.
4. **Un paso nuevo, «Actualizar de 1.0.0-rc.1 a 1.0.0-rc.2»**, para el VPS que ya está instalado, en este orden:
   1. copiar `deploy/` otra vez;
   2. corregir el respaldo (carpeta a `postgres`, guion y unidad nuevos, `daemon-reload`) y **comprobar que un respaldo manual sale bien**;
   3. programar el temporizador del respaldo (el paso 11.2, que quedó pendiente);
   4. actualizar el programa con el paso 13 (que ya pide un respaldo antes), incluida la migración `0002`;
   5. comprobar con el simulador que todo sigue funcionando (estado, una operación y un corte de control).
5. Revisa el resto de la guía contra estos cambios.

---

## 7. Documento de cambios para AD-EL POS

Escribe **`contracts/v1/CAMBIOS.md`**: de `1.0.0-rc.1` a `1.0.0-rc.2`, una tabla con cada cambio (C1 a C12 y C14 a C16) y, por cada uno, qué secciones del contrato, de la guía, de los esquemas, de la referencia y de los vectores cambiaron. Agrega que C13 no se aplicó, por decisión del propietario, y por qué.

Es lo que la conversación de AD-EL POS leerá para confirmar la candidata 2 sin releer todo.

---

## 8. Cuándo está terminada la etapa

### 8.1 Revisión

- [ ] `gofmt -l .` no lista nada; `go vet ./...` sin advertencias.
- [ ] `ADELCLOUD_REQUIRE_DB=1 go test ./...` pasa (con el clúster local) y también con `-race` en `internal/integration`.
- [ ] `cd contracts/v1/reference && go test ./...` pasa.
- [ ] Regenerar `vectors.json` dos veces da exactamente el mismo archivo.
- [ ] `scripts/validate-contract.sh --with-service` pasa.
- [ ] `go run ./tools/contract-schemas -check` pasa, con los tipos nuevos.
- [ ] `scripts/e2e-local.sh` termina sin errores, con los recorridos nuevos.
- [ ] La prueba de volumen sigue pasando (anota el tiempo en `AVANCE.md`).
- [ ] `docs/` ya no está en `.gitignore` y no trae secretos; ningún enlace del contrato ni de la guía apunta a un archivo que no exista.
- [ ] Cada cambio de C1 a C12 y C14 a C16 está aplicado en todas sus piezas, y `contracts/v1/CAMBIOS.md` lo dice.
- [ ] `AVANCE.md`, `docs/DECISIONS.md`, `docs/ARQUITECTURA.md`, `docs/SECURITY.md`, `docs/INTEGRACION_ADEL_POS.md` y la guía de instalación al día.

### 8.2 Entrega al propietario

1. Un resumen corto y las decisiones que tomaste por tu cuenta.
2. El mensaje de commit propuesto y la etiqueta: **`v1.0.0-rc.2`**.
3. Los pasos que le tocan en el VPS: el paso nuevo «Actualizar de 1.0.0-rc.1 a 1.0.0-rc.2».
4. Un mensaje corto, listo para pegar en la conversación de AD-EL POS, pidiéndole que confirme la candidata 2 con `contracts/v1/CAMBIOS.md`.

### 8.3 El cierre como `v1.0.0`

Deja escrito en `docs/REANUDAR.md`, como «Siguiente», lo que hará una sesión posterior cuando AD-EL POS confirme: cambiar la versión `1.0.0-rc.2` por `1.0.0` en el contrato, `openapi.yaml`, el servicio y los vectores (sin ningún otro cambio), regenerar, correr la revisión de 8.1 y entregar la etiqueta `v1.0.0`. Si AD-EL POS pide correcciones, se hace una `rc.3` con el mismo procedimiento de esta etapa.
