// El tema del panel: Automático (sigue al sistema, la opción inicial), Claro u Oscuro (D-135).
//
// La elección se guarda en el navegador (localStorage). public/theme.js la aplica antes de
// pintar la página; este módulo la aplica otra vez al cargar (por si theme.js no corrió), la
// cambia cuando se escoge otra, y en Automático sigue al sistema mientras el panel está
// abierto. También se entera si se cambia en otra pestaña del mismo panel.
//
// El tema en uso queda en el atributo data-theme de <html> («light» o «dark»); los colores de
// cada tema están en styles.css.

import { useSyncExternalStore } from "react";

// ThemeChoice es lo que se escoge en el selector.
export type ThemeChoice = "auto" | "light" | "dark";

// Theme es el tema en uso: el escogido o, en Automático, el del sistema.
export type Theme = "light" | "dark";

// ThemeState es la elección y el tema que resulta de ella.
export interface ThemeState {
  choice: ThemeChoice;
  theme: Theme;
}

// Las tres opciones, en el orden en que se muestran.
export const themeChoices: { value: ThemeChoice; label: string }[] = [
  { value: "auto", label: "Automático" },
  { value: "light", label: "Claro" },
  { value: "dark", label: "Oscuro" },
];

// themeLabel da el nombre de una opción, para los botones y los avisos.
export function themeLabel(choice: ThemeChoice): string {
  return themeChoices.find((item) => item.value === choice)?.label ?? "Automático";
}

// La llave en localStorage. Tiene que ser la misma que en public/theme.js.
const storageKey = "adelcloud.panel.tema";

// darkQuery dice si el sistema está en modo oscuro (null si el navegador no lo sabe decir).
const darkQuery: MediaQueryList | null =
  typeof window.matchMedia === "function" ? window.matchMedia("(prefers-color-scheme: dark)") : null;

// readChoice lee la elección guardada. Si no hay, o si localStorage falla, es Automático.
function readChoice(): ThemeChoice {
  try {
    const saved = window.localStorage.getItem(storageKey);
    if (saved === "light" || saved === "dark") {
      return saved;
    }
  } catch {
    // localStorage bloqueado: Automático, sin error.
  }
  return "auto";
}

// saveChoice guarda la elección. Si localStorage falla, el tema cambia igual, solo que no se
// recuerda al recargar.
function saveChoice(choice: ThemeChoice) {
  try {
    window.localStorage.setItem(storageKey, choice);
  } catch {
    // Sin localStorage: no se guarda.
  }
}

// resolve calcula el tema en uso para una elección.
function resolve(choice: ThemeChoice): ThemeState {
  if (choice === "auto") {
    return { choice, theme: darkQuery !== null && darkQuery.matches ? "dark" : "light" };
  }
  return { choice, theme: choice };
}

// El estado actual y quién quiere enterarse cuando cambie.
let current: ThemeState = resolve(readChoice());
const listeners = new Set<() => void>();

// setMeta pone el contenido de una etiqueta <meta> de <head>, y la crea si no existe.
function setMeta(name: string, content: string) {
  let meta = document.head.querySelector<HTMLMetaElement>(`meta[name="${name}"]`);
  if (meta === null) {
    meta = document.createElement("meta");
    meta.name = name;
    document.head.appendChild(meta);
  }
  meta.content = content;
}

// apply pone un estado en la página y avisa a los componentes.
function apply(next: ThemeState) {
  current = next;
  const root = document.documentElement;
  root.setAttribute("data-theme", next.theme);
  // Controles del navegador del mismo tema.
  setMeta("color-scheme", next.theme);
  // La barra del navegador del teléfono, del color de la barra superior del panel. El color
  // sale de styles.css (--surface), para no repetirlo aquí.
  const surface = getComputedStyle(root).getPropertyValue("--surface").trim();
  if (surface !== "") {
    setMeta("theme-color", surface);
  }
  listeners.forEach((listener) => listener());
}

// setThemeChoice guarda una elección nueva y la aplica.
export function setThemeChoice(choice: ThemeChoice) {
  saveChoice(choice);
  apply(resolve(choice));
}

// subscribe es para useSyncExternalStore: registra quién quiere enterarse de los cambios.
function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

// useTheme da la elección y el tema en uso, y vuelve a pintar el componente cuando cambian.
export function useTheme(): ThemeState {
  return useSyncExternalStore(subscribe, () => current);
}

// Al cargar el módulo: aplica la elección guardada (theme.js ya lo hizo, pero si no corrió,
// aquí se corrige) y empieza a escuchar.
apply(current);

// En Automático, si el sistema cambia de claro a oscuro, el panel cambia también.
darkQuery?.addEventListener("change", () => {
  if (current.choice === "auto") {
    apply(resolve("auto"));
  }
});

// Si se escoge otro tema en otra pestaña del panel, esta también cambia.
window.addEventListener("storage", (event) => {
  if (event.key === storageKey || event.key === null) {
    apply(resolve(readChoice()));
  }
});
