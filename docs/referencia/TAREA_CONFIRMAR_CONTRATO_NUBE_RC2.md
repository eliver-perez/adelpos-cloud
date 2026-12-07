# AD-EL POS — TAREA: CONFIRMAR LA CANDIDATA 2 DEL CONTRATO DE ADEL POS CLOUD

Tarea **solo de revisión**, en la Mac. **No se implementa nada.**

**Entregable:** `~/Documents/ADEL-POS-Cloud/RESPUESTA_CONTRATO_NUBE_RC2.md`, que el propietario llevará a la conversación de la nube.

---

## 0. REGLAS DE ESTA TAREA

Las mismas de `docs/etapas/TAREA_RESPUESTAS_CONTRATO_NUBE_v3.md` §0:

- **No cambies nada** del repositorio de AD-EL POS ni del de la nube.
- Lee el código de AD-EL POS desde un **árbol de trabajo aparte de `main`** (sin ramas) y bórralo al terminar.
- Clona `https://github.com/eliver-perez/adelpos-cloud` **fuera** del repositorio de AD-EL POS, en la etiqueta **`v1.0.0-rc.2`**. `docs/` ya viene versionada.
- **Un solo agente**, sin emuladores.
- **Pruebas solo en el clúster aislado** (55499), nunca en la instalación real.
- **Cada respuesta con su fuente** (archivo y línea, o migración). Lo que no se pueda comprobar dice **«No comprobado»**.
- Nunca el contenido de llaves, licencias ni códigos.
- Al terminar, una respuesta breve: el veredicto, las correcciones (solo títulos) y lo «No comprobado».

---

## 1. LO QUE PIDE LA NUBE

1. **Comprueba la copia:**
   - `cd contracts/v1/reference && go test ./...`;
   - `git diff v1.0.0-rc.1 v1.0.0-rc.2 -- contracts/v1/` para ver el cambio exacto.
2. **Lee `contracts/v1/CAMBIOS.md`.** No hace falta releer el contrato completo; consulta sus secciones cuando haga falta.
3. **Sección 2 de `CAMBIOS.md`:** que cada uno de los cambios aplicados (C1 a C12 y C14 a C16 de `RESPUESTAS_CONTRATO_NUBE.md`, que está en `~/Documents/ADEL-POS-Cloud/`) quedó como se propuso, **en todas sus piezas**: contrato, esquemas, `record-types.json`, referencia, vectores y guía. C13 no se aplicó por decisión del propietario (`restaurant_accounts.notes` se sigue enviando): es correcto.
4. **Sección 4.1: las once precisiones** que agregó la nube. Confírmalas **una por una** contra el código de AD-EL POS. Las dos que más importan:
   - **La 1:** en la carga inicial, la misma versión con otro contenido no deja alerta en los tipos que cambian. Comprueba que es coherente con la carga por partes (versión `1`) y con `live` (posición + 1).
   - **La 10:** el contrato da por hecho que toda cancelación de unidades trae `event_id`, `item_id`, `version_id` y `quantity_before`. **Confírmalo en los tres caminos:**
     - cancelar unidades (`item.cancelled`);
     - reducir la cantidad al editar (`item.modified`);
     - cancelar la cuenta (`account.cancelled`).
     
     En el último caso, una cuenta con varias partidas da una unidad cancelada por partida: di de dónde sale `item_id`, `version_id` y `quantity_before` para cada una. Si algún camino no puede darlos siempre, es una corrección.
5. **Sección 4.2: las seis sugerencias de la guía** (no son parte del contrato). Di qué hará AD-EL POS con cada una en su etapa: adoptarla, adaptarla (cómo) o no (por qué).
   - **La primera toca la exactitud de la carga inicial:** el cuidado al juntar la lectura por `ctid` con el filtro del disparador (que solo escribe si cambió una columna que viaja). Analízala con cuidado. Si un renglón puede cambiar de página sin que su cambio llegue por `live` (porque el disparador lo filtró), la carga por `ctid` podría perderlo o duplicarlo. Propón la regla exacta. Por ejemplo: leer por llave en lugar de `ctid` en esas tablas, o que el disparador no filtre durante la carga. Mídelo o pruébalo si es razonable.
6. **La precisión del propietario para la `v1.0.0`:** la nube descartará sin guardar las columnas que el contrato excluye por tipo (`request`, `snapshot` y las demás), con una alerta, en lugar de guardarlas. No cambia lo que AD-EL POS envía.
   - Confírmala.
   - Confirma que el serializador de AD-EL POS **nunca** enviará una columna excluida, porque arma cada registro solo con las columnas de `record-types.json`. Así esa alerta nunca debería aparecer con AD-EL POS.

---

## 2. FORMA DE LA RESPUESTA

- **Veredicto al principio,** una de dos:
  - **«Candidata 2 confirmada»**, con la precisión de las columnas excluidas; o
  - **la lista de correcciones**, numeradas, cada una con la sección del contrato, el problema, la corrección concreta y su motivo.
- Después, una sección por cada punto de §1 (3 a 6), con sus fuentes.
- Al final, lo «No comprobado».
