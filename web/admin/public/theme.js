/*
 * Tema del panel de ADEL POS Cloud, aplicado antes de pintar la página (D-135).
 *
 * index.html carga este archivo en <head>, como script normal (no módulo), para que corra
 * antes de que el navegador pinte nada: así no parpadea el tema equivocado al cargar. Es un
 * archivo aparte, y no un script en línea, porque la política de contenido del panel no deja
 * correr scripts en línea (script-src 'self', sin 'unsafe-inline').
 *
 * Lo único que hace es leer la elección guardada en el navegador y poner el tema en uso en el
 * atributo data-theme de <html>: «light» o «dark». Después, src/theme.ts se encarga de lo
 * demás (cambiar de tema, guardar la elección y seguir al sistema en Automático).
 *
 * La llave y los valores tienen que ser los mismos que en src/theme.ts.
 */
(function () {
  "use strict";

  // Llave en localStorage. Valores: «auto», «light» o «dark».
  var storageKey = "adelcloud.panel.tema";
  var choice = "auto";

  // Si localStorage falla (bloqueado por el navegador, por ejemplo), se queda en Automático.
  try {
    var saved = window.localStorage.getItem(storageKey);
    if (saved === "light" || saved === "dark") {
      choice = saved;
    }
  } catch (error) {
    choice = "auto";
  }

  // En Automático, el tema es el del sistema.
  var systemDark =
    typeof window.matchMedia === "function" && window.matchMedia("(prefers-color-scheme: dark)").matches;
  var theme = choice === "dark" || (choice === "auto" && systemDark) ? "dark" : "light";

  document.documentElement.setAttribute("data-theme", theme);

  // Los controles del navegador (barras de desplazamiento, campos) y el fondo inicial también
  // siguen el tema escogido, no el del sistema.
  var colorScheme = document.querySelector('meta[name="color-scheme"]');
  if (colorScheme !== null) {
    colorScheme.setAttribute("content", theme);
  }
})();
