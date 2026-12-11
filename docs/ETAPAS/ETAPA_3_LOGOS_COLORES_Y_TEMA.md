# Etapa 3 — Logos, colores y selector de tema del panel

**Versión que deja este cambio:** el programa pasa a `1.1.0-rc.2`. El contrato **no cambia** (sigue en
`1.1.0-rc.1`); anota en `docs/DECISIONS.md` que desde aquí la versión del programa y la del contrato pueden ser
distintas, y que `adelcloud version` dice la del programa.
**Guarda este archivo en:** `docs/ETAPAS/ETAPA_3_LOGOS_COLORES_Y_TEMA.md`.

Es un cambio **solo del frontend del panel** (`web/admin/`). No toques la API, la base, el contrato, `deploy/` ni
la conexión automática. Sigue `CLAUDE.md` y anota el plan en `docs/REANUDAR.md`.

---

## 1. Los archivos

El propietario dejó los originales en `assets/marca/`:

| Archivo | Qué es |
| --- | --- |
| `logo-fondo-claro.png` | Logo de AD-EL POS para fondo claro |
| `logo-fondo-oscuro.png` | Logo de AD-EL POS para fondo oscuro |
| `isotipo.png` | El símbolo solo, el que se hizo para las apps de Android |

- **No modifiques los originales.** Lo que el panel use se genera a partir de ellos dentro de `web/admin/`.
- Si algún archivo falta o tiene otro nombre, **detente y dilo**: no inventes un logo.
- Si un PNG es muy pesado para una página web (más de 200 KB), genera una copia más ligera con el ancho que
  realmente se muestra (al doble, para pantallas de alta densidad) y deja el original intacto.

## 2. El logo en el panel

- Arriba (en la barra superior en el teléfono, en el menú lateral en la computadora): el logo de AD-EL POS y, a su
  derecha, la palabra **«Cloud»** como **texto** (no dentro de la imagen), alineada con el logo y del color de
  acento del panel. Debe verse nítido y proporcionado en 375 px y en 1280 px.
- Se usa `logo-fondo-claro` o `logo-fondo-oscuro` según el tema que esté **en uso** en ese momento (sección 4).
- También en la pantalla de entrada (contraseña y segundo factor), más grande y centrado, con «Cloud» igual.
- Quita el marcador «AD» que hay ahora.

## 3. Colores tomados del logo

El panel deja el azul petróleo y usa **los colores del logo**:

- Saca los colores principales de los PNG (los de `logo-fondo-claro` para el tema claro y los de
  `logo-fondo-oscuro` para el oscuro) y anótalos con su valor hexadecimal en `docs/DECISIONS.md`.
- El color principal del logo es el **acento** del panel: botones principales, enlaces, la opción activa del menú,
  la palabra «Cloud». Si el logo tiene un segundo color, úsalo como apoyo (por ejemplo, en los detalles de las
  tarjetas de Inicio).
- **Contraste legible siempre**: texto normal al menos 4.5:1 y botones e íconos al menos 3:1 (WCAG AA), en los dos
  temas. Si el color del logo no lo alcanza en algún uso, usa una variante más clara u oscura del mismo tono, y
  anota cuál.
- **Los colores de estado no cambian de significado**: verde «Al día», ámbar «Sin contacto», gris «Esperando
  conexión», rojo «Con problema», gris oscuro «Suspendida». Si el color del logo se parece a alguno de ellos (por
  ejemplo, si el logo es rojo o verde), ajusta el tono de ese estado para que no se confunda con el acento.
- Todos los colores en variables de CSS en un solo lugar, para poder cambiarlos a mano después.

## 4. Selector de tema

Hoy el tema sigue al sistema y no hay forma de cambiarlo. Agrega un selector con tres opciones: **Automático**
(sigue al sistema, la opción inicial), **Claro** y **Oscuro**.

- Un botón con ícono en la barra superior (teléfono) y en el menú lateral (computadora), que abre las tres
  opciones. También en **Más → Apariencia**.
- La elección se guarda en el navegador (`localStorage`) y se aplica **antes** de pintar la página, para que no
  parpadee el tema equivocado al cargar. Si `localStorage` falla, usa Automático sin error.
- En Automático, si el sistema cambia de claro a oscuro con el panel abierto, el panel cambia también.
- El script que aplica el tema al cargar debe respetar la CSP del panel (sin `unsafe-inline`): si hace falta, que
  sea un archivo propio.

## 5. Íconos

A partir de `isotipo.png`:

- el ícono de la pestaña (`favicon`), reemplazando `web/admin/public/favicon.svg`;
- `apple-touch-icon` de 180 px;
- los íconos de 192 y 512 px, con un `manifest` sencillo (nombre «ADEL POS Cloud — Panel», colores del panel),
  para que al agregarlo a la pantalla de inicio del teléfono salga con su ícono.

Genera los tamaños con una herramienta que ya tenga la Mac (por ejemplo `sips`), sin agregar dependencias al
proyecto. El `manifest` no debe pedir nada más que eso: sin trabajador de servicio ni funcionamiento sin conexión.

## 6. Comprobaciones

- El panel compila sin errores de TypeScript, y pasan todas las pruebas del proyecto.
- Capturas a 375 px y a 1280 px, en claro y en oscuro, de la pantalla de entrada, de Inicio y del detalle de una sucursal: el logo correcto en
  cada tema, nítido, «Cloud» bien alineado, y los colores del logo con buen contraste y sin confundirse con los
  estados.
- El selector: las tres opciones funcionan, la elección sobrevive a recargar la página y no hay parpadeo.
- Sin errores de CSP en la consola del navegador.
- Punta a punta (`scripts/e2e-local.sh`) sigue pasando.

## 7. Entrega

En `AVANCE.md`, una sección corta para este cambio con el resultado de las comprobaciones y:

- **Lo que le toca al propietario:** el commit (con el mensaje listo) y la etiqueta `v1.1.0-rc.2`, y actualizar el
  VPS. Para el VPS basta cambiar el programa como en el paso 13.1 de `docs/DEPLOY_TEST_UBUNTU_24_04.md` y
  reiniciar **los dos** servicios (API y panel); dilo con los comandos exactos y qué debe ver. No hay migración ni
  cambios en Nginx. **No hagas commit, etiqueta ni push.**
- No hace falta mensaje para AD-EL POS: este cambio no le afecta.
