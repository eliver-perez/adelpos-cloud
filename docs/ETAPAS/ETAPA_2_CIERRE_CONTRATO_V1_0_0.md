# ADEL POS Cloud — Cierre del contrato v1.0.0

Prompt para Claude Code. Es una sesión corta que cierra la etapa 2: convierte la candidata 2 (`1.0.0-rc.2`) en la versión definitiva **`1.0.0`**, con las correcciones que pidió AD-EL POS y una precisión del propietario.

Léelo completo antes de empezar.

---

## 0. Cómo trabajas

Siguen vigentes las reglas de las etapas anteriores (sección 0 de `docs/ETAPAS/ETAPA_1_CONTRATO_V1_Y_ENTORNO_PRUEBA_v2.md`) y de `CLAUDE.md`:

- Autonomía: si un cambio es correcto y las pruebas pasan, sigues. Te detienes solo ante `sudo`, servicios externos, riesgos irreversibles o cambios en el VPS.
- **No hagas commits, etiquetas ni envíos al repositorio.**
- Código legible y comentado en español.
- **`docs/REANUDAR.md`:** reescríbelo al empezar para esta sesión (prompt vigente y plan) y actualízalo después de cada paso.
- Decisiones nuevas en `docs/DECISIONS.md`, siguiendo la numeración (la última es D-105).

**Fuera de lo que pide este documento, los archivos se quedan como en la candidata 2.** No hagas mejoras, limpiezas ni cambios de redacción que no estén aquí.

---

## 1. Contexto

- La candidata 2 está publicada (etiqueta `v1.0.0-rc.2`) e instalada en el VPS (paso 14 de la guía, completo).
- AD-EL POS la revisó contra su código y entregó **`docs/referencia/RESPUESTA_CONTRATO_NUBE_RC2.md`**. Léelo completo: es la fuente de esta sesión. **Confirma todo lo demás de la candidata 2** y pide:
  - **dos correcciones de texto** (su sección «Veredicto»);
  - **cinco detalles de redacción** para la precisión del propietario (su sección 5);
  - **la regla exacta del `ctid`** y su decisión sobre las seis sugerencias de la guía (su sección 4).

---

## 2. Decisiones del propietario (07/12/2026)

Regístralas en `docs/DECISIONS.md` (D-106 en adelante), cada una con su motivo:

1. **Corrección 1 (`quantity_before` por versión, contrato §10.1):** se acepta tal como la propone AD-EL POS.
2. **Corrección 2 (`quote_line` trae las indicaciones de preparación, contrato §9.5):** se acepta su **primera opción**. Las indicaciones (`notes` y `quick_notes`) **sí viajan** dentro de `quote_line`, igual que las notas de las cuentas (C13, D-088): el dueño ya ve esos textos en su punto de venta. Solo se corrige el texto del contrato y de la guía (1.4, 4.3 y 14). `request` sigue sin viajar.
3. **La precisión de las columnas excluidas:** la nube descarta sin guardar las columnas que el contrato excluye de cada tipo, con una alerta, en lugar de guardarlas. Con los cinco detalles de la respuesta §5 (sección 4 de este documento).
4. **No hay candidata 3.** Las dos correcciones y la precisión entran en esta misma pasada, que publica la **`1.0.0`**.
5. **La regla del `ctid` y las seis sugerencias de la guía** quedan como las propone AD-EL POS en la respuesta §4.

---

## 3. Las dos correcciones de texto

### 3.1 `quantity_before` por versión (contrato §10.1 y guía 12.1)

Aplica el texto de la respuesta, «Corrección 1», «Corrección concreta»:

- `item_id` y `version_id`: la partida (`restaurant_items`) y la versión de esa partida con que se canceló la unidad.
- `quantity_before`: las unidades activas **de esa versión** (`version_id`) que tenía la cuenta antes del cambio, tal como muestra AD-EL POS el renglón de la cuenta.
- Al párrafo final: una cancelación se reporta con **un renglón por cada `event_id` y `version_id`**; sus unidades canceladas son las que traen ese par, y la cantidad nueva es `quantity_before` menos ese número.

En la guía 12.1, las fuentes de cada campo en los tres caminos, con la tabla de la respuesta §3 («Precisión 10, en detalle»).

Revisa los vectores de `unit_cancellation`: si algún ejemplo contradice la regla por versión (por ejemplo, dos unidades de la misma cancelación con el mismo `version_id` y distinto `quantity_before`), corrígelo. Si no, no los toques.

### 3.2 `quote_line` y las indicaciones de preparación (contrato §9.5 y §9.8; guía 1.4, 4.3 y 14)

- Contrato §9.5: el texto de la respuesta, «Corrección 2», «Corrección concreta»: `request` no viaja porque lo que necesitan los reportes ya está en `quote_line`, y `quote_line` trae, además de la cotización, **las indicaciones de preparación** que escribió el personal (`notes` y `quick_notes`, en la partida y en cada componente).
- Contrato §9.8: quita cualquier frase que diga o dé a entender que las indicaciones no viajan.
- Guía 1.4 (el aviso antes de conectar): agrega «las indicaciones de preparación de los productos» a los textos libres que se guardan en la nube.
- Guía 4.3 y 14: el mismo ajuste.
- `docs/SECURITY.md` §3.4 y §5.1: corrige lo que dice que las indicaciones no viajan, y agrégalas a la tabla de datos personales (textos libres del personal).
- `contracts/v1/CAMBIOS.md` §4.1, precisión 11: corrígela igual.

---

## 4. La precisión de las columnas excluidas

Es el único cambio con lógica en el servicio.

### 4.1 La regla

La nube **descarta sin guardar** las columnas que el contrato excluye de cada tipo, y deja una alerta. Con los cinco detalles de la respuesta §5:

1. **La lista es `excluded` de `schemas/record-types.json`.** Una columna que no está en `columns` ni en `excluded` sigue siendo **desconocida** y se guarda, como dice la sección 8.6 del contrato.
2. **Una columna prohibida sigue mandando el registro a cuarentena** (sección 9.2), aunque también esté en `excluded`. Pasa con `users.password_hash`, `users.pin_hash`, `users.initial_password` y `devices.secret_hash`. La regla de las prohibidas va **primero**.
3. **Solo cuentan las claves de primer nivel de `data`**, nunca las de dentro de un valor `jsonb` (`quote_line`, `counts`, `accounts`).
4. **El registro se aplica sin esas columnas,** y la comparación de contenido (`record_changed_same_version`) se hace ya sin ellas.
5. **Una alerta por lote**, como `record_quarantined`, no una por registro: tipo nuevo, por ejemplo `excluded_columns_dropped`, con el detalle de qué tipos y qué columnas, y su llave de agrupación (D-061). Agrégalo al anexo A del contrato.

### 4.2 Lo que además debe cumplir

- **El cuerpo original del lote no se guarda** si algún registro traía una columna excluida, con el mismo trato que D-086 da a las columnas prohibidas. Si no, la columna descartada quedaría guardada 30 días en el lote original y de ahí pasaría a los respaldos. Escríbelo como decisión nueva o como ampliación de D-086.
- **La respuesta del lote** dice cuántas columnas se descartaron, si la forma de `records` en la respuesta lo permite sin romper compatibilidad (los esquemas de respuesta son abiertos, D-051). Si no, basta la alerta: anótalo como decisión.
- **Contrato:** la sección 8.6 (o donde corresponda) con la regla y los cinco detalles. Quita de `docs/SECURITY.md` §3.4 el «Límite» que decía que la nube guardaría `request` o `snapshot`, y actualiza la tabla de 4.4.

### 4.3 Vectores y pruebas

Agrega a `record_cases` (y recórrelos por HTTP en las pruebas de integración):

- `restaurant_item_versions` con `request`: se aplica sin `request`, con la alerta;
- `cash_shift_reports` con `snapshot`: igual;
- `users` con `password_hash` y otra columna excluida: **cuarentena** (gana la prohibida);
- una columna desconocida junto a una excluida: la desconocida se guarda y la excluida no;
- un `quote_line` con una clave interna que se llame como una columna excluida: no se toca;
- el mismo registro que llega dos veces con la misma versión, una con columna excluida y otra sin ella: sin `record_changed_same_version`.

Y una prueba como `TestForbiddenColumnIsNotKeptAnywhere` que busque el valor de una columna excluida en todas las tablas, incluido el cuerpo de los lotes.

---

## 5. La guía de integración

1. **§5, paso 2:** reemplaza «o rangos de páginas (`ctid`)» por la regla exacta de la respuesta §4, sugerencia 1:
   - los tipos que cambian (27) se leen **siempre por su llave primaria**, por páginas, cada página en su transacción corta; las llaves compuestas se comparan como fila;
   - los tipos que solo se agregan (25), por su llave de orden o por rangos de `ctid`;
   - el disparador conserva su filtro;
   - el corte posterior a la carga inicial trae el conteo de cada tabla leída en más de una página.

   Quita el párrafo que da por exacta la lectura por `ctid` de una tabla que cambia, y agrega el motivo con la prueba de AD-EL POS (517 y 539 renglones perdidos con `ctid` y filtro; 0 por llave primaria).
2. **Las seis sugerencias:** marca cada una con la decisión de AD-EL POS (respuesta §4): la 1, adaptada con la regla de arriba; la 2, adaptada (vaciar la tabla de salida, no impedir que el disparador escriba); la 3, 4 y 5, adoptadas, con lo que agregó AD-EL POS (en la 4, por qué es más que limpieza; en la 5, siempre, esté o no vinculada); la 6, adaptada (una fila por cancelación en la misma transacción, y la receta para las anteriores a la nube).
3. **§16:** marca como resuelto lo que la respuesta resolvió (entre ello, que `account.void` nunca canceló unidades) y deja abierto lo que sigue «No comprobado» (respuesta §6).

---

## 6. La guía de instalación

1. **Paso 12, inciso d:** el bloque «**Debes ver:** Clave de conexión: CLD-…» quedó después del comando `admin listar`, pero es la salida de `clave-generar`. Acomódalo justo después de `clave-generar`, y deja el párrafo de «Si se te pasó apuntar un identificador» después.
2. **Un paso nuevo, «Actualizar de 1.0.0-rc.2 a 1.0.0»**, con el procedimiento del paso 13: compilar, copiar, respaldo, instalar, `migrate` (di si hay migración nueva o si debe decir «ya estaba al día»), arrancar, y una comprobación corta con el simulador ya vinculado (`estado`, `operar --cuentas 5`, `corte-control`, y `admin alertas` sin alertas nuevas). Si no cambia nada de `deploy/`, dilo.

---

## 7. La versión `1.0.0`

- Cambia `1.0.0-rc.2` por **`1.0.0`** en el contrato, `README.md` de la carpeta, `openapi.yaml` (`info.version`), `schemas/record-types.json` (`contract_version`), `reference/doc.go` (`ContractVersion`), `fixtures/vectors.json` (`fixture_version`), el servicio (`adelcloud version`) y donde más aparezca. Regenera lo que se genera.
- **Contrato §17:** la `1.0.0` ya no es candidata; las reglas de cambio de la versión 1.x quedan como están.
- **`contracts/v1/CAMBIOS.md`:** agrega una sección «De la candidata 2 a la `1.0.0`», con la misma forma de tabla: las dos correcciones, la precisión de las columnas excluidas y el texto de la guía, cada uno con las piezas que cambiaron. Deja la sección de rc.1 a rc.2 como está.
- `AVANCE.md`: cierra la etapa 2 con la `1.0.0`.

---

## 8. Cuándo está terminado

- [ ] Las comprobaciones de la sección 8.1 del prompt de la etapa 2, todas pasando (formato, `go vet`, todas las pruebas con el clúster local y con `-race`, la referencia, los vectores idénticos al regenerar, `validate-contract.sh --with-service`, `contract-schemas -check`, `e2e-local.sh`, sin secretos, sin enlaces rotos). La prueba de volumen no hace falta repetirla salvo que cambies `internal/records`; si la cambias, repítela y anota el tiempo.
- [ ] `grep -rn "1.0.0-rc" contracts/ internal/ cmd/` solo encuentra menciones históricas (`CAMBIOS.md`, las decisiones), ninguna versión vigente.
- [ ] Ningún otro cambio fuera de este documento: revísalo con `git diff --stat v1.0.0-rc.2` y explica cada archivo tocado.

## 9. Entrega al propietario

1. Un resumen corto y las decisiones nuevas.
2. **El mensaje de commit propuesto y la etiqueta `v1.0.0`.**
3. **El SHA-256 de `contracts/v1/CONTRATO_NUBE_ADEL_POS.md`** ya en su versión final (`shasum -a 256`), y el comando para que el propietario saque el commit después de hacerlo (`git rev-parse v1.0.0`).
4. Un mensaje corto, listo para pegar en la conversación de AD-EL POS: la `v1.0.0` está publicada (etiqueta, y el lugar para el commit y el SHA-256 del contrato), qué cambió respecto a la candidata 2 (las dos correcciones, la precisión y la guía) y que ya puede copiar `contracts/v1/` sin cambios para su etapa de implementación.
5. Los pasos del VPS (el paso nuevo de la guía).
