# ADEL POS Cloud — instrucciones para Claude Code

Servicio en la nube que recibe los datos de los restaurantes que usan AD-EL POS, para sus reportes en línea.

## Reglas permanentes

- Responde y documenta en español de México.
- **Código legible:** sin ofuscar ni minimizar; saltos de línea, tabuladores e indentación; comentarios en español que expliquen cada función. Detalle en la sección 0.2 del prompt de la etapa vigente.
- **No hagas commits, etiquetas ni envíos al repositorio.** El propietario se encarga.
- Detente y pregunta solo ante: `sudo`, servicios externos, riesgos irreversibles o cambios en el VPS.
- Nunca toques las bases ni los clústeres de PostgreSQL de AD-EL POS.

## Cómo empezar cada sesión (ahorra uso)

Cada sesión es nueva: no traes nada de la anterior. **No leas todo otra vez.**

1. Lee **`docs/REANUDAR.md`**. Si no existe, es la primera sesión: lee el prompt de la etapa vigente completo y crea `docs/REANUDAR.md`.
2. Lee **solo** lo que `docs/REANUDAR.md` indique para el siguiente paso: secciones concretas del prompt y archivos concretos del código.
3. **No leas completo `docs/referencia/MODELO_DATOS_PARA_NUBE.md`** (es muy grande). Busca solo la tabla o la sección que necesites (por ejemplo, con `grep -n "CREATE TABLE app.payments"`), y lee esas líneas.
4. Antes de seguir, comprueba que el proyecto compila y que las pruebas pasan (el comando está en `docs/REANUDAR.md`).

## Agentes (subagentes): úsalos poco

Cada agente arranca con su propio contexto y lo tiene que leer completo. Varios agentes a la vez multiplican el uso, y al reanudar una sesión cada uno vuelve a leer todo lo suyo.

- **Por omisión, trabaja tú solo**, paso a paso. Es lo normal en este proyecto.
- Usa un agente **solo** cuando ahorre trabajo de verdad. Por ejemplo, una búsqueda amplia cuyo resultado sea una respuesta corta, o una revisión independiente al final de la etapa.
- **Máximo 2 agentes a la vez.** Nunca lances varios para tareas que puedes hacer tú en secuencia.
- A cada agente le das **solo** lo que necesita: el objetivo, los archivos concretos y lo que debe devolver, en pocas líneas. No le pidas que lea el prompt completo ni el modelo de datos completo.
- **Ningún agente queda abierto al cerrar un paso.** Su resultado se incorpora al código o a `docs/REANUDAR.md`, y el agente termina.

## `docs/REANUDAR.md`: el estado para la siguiente sesión

Es el único documento que la siguiente sesión necesita para continuar. Máximo unas 150 líneas, sin repetir lo que ya está en otros documentos.

**Actualízalo al terminar cada paso del plan, no solo al final.** La sesión se puede cortar en cualquier momento por el límite de uso. Si no lo actualizaste, el trabajo hecho se pierde para la siguiente sesión.

Contenido, en este orden:

1. **Etapa y prompt vigente:** nombre y ruta del archivo.
2. **Plan:** los pasos de la etapa, numerados, cada uno marcado `[x]` hecho, `[~]` en curso o `[ ]` pendiente. Créalo en la primera sesión a partir del prompt.
3. **En curso:** qué paso, qué archivos se estaban tocando y qué falta exactamente para terminarlo.
4. **Siguiente:** el siguiente paso, con las secciones del prompt y los archivos que hay que leer para hacerlo (y nada más).
5. **Comandos:** cómo arrancar la base local, compilar y correr las pruebas.
6. **Decisiones:** solo su número (`D-001`…, detalle en `docs/DECISIONS.md`).
7. **Problemas abiertos:** pruebas que fallan, dudas para el propietario, lo que quedó a medias.

Además:

- Deja el proyecto **compilando y con las pruebas pasando** al cerrar cada paso. Si algo queda roto, dilo en «En curso».
- `AVANCE.md` es el registro largo para el propietario. `docs/REANUDAR.md` es el corto para la siguiente sesión. No los mezcles.
- Al terminar la etapa, `docs/REANUDAR.md` dice «Etapa terminada» y qué sigue.
