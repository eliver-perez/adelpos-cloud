// El selector de tema (D-135): Automático, Claro u Oscuro.
//
// ThemeMenu es el botón con ícono de la barra superior (teléfono) y del menú lateral
// (computadora), que abre las tres opciones. ThemeOptions son las mismas tres opciones como
// botones, para Más → Apariencia.

import { useEffect, useId, useRef, useState, type ReactNode } from "react";

import { setThemeChoice, themeChoices, themeLabel, useTheme, type ThemeChoice } from "../theme";
import { AutoIcon, CheckIcon, MoonIcon, SunIcon } from "./Icons";

// choiceIcon da el ícono de cada opción.
function choiceIcon(choice: ThemeChoice): ReactNode {
  switch (choice) {
    case "light":
      return <SunIcon />;
    case "dark":
      return <MoonIcon />;
    case "auto":
      return <AutoIcon />;
  }
}

// ThemeMenu es el botón que abre las tres opciones. «up» abre la lista hacia arriba (abajo del
// menú lateral) y «down», hacia abajo (en la barra superior). Con withLabel, el botón dice
// además cuál está escogida.
export function ThemeMenu(props: { placement: "up" | "down"; withLabel?: boolean }) {
  const { choice } = useTheme();
  const [open, setOpen] = useState(false);
  const wrapper = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const listId = useId();

  // Con la lista abierta: se cierra al tocar fuera de ella o con Escape (y el foco regresa al
  // botón).
  useEffect(() => {
    if (!open) {
      return undefined;
    }
    const onPointerDown = (event: PointerEvent) => {
      if (wrapper.current !== null && !wrapper.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setOpen(false);
        button.current?.focus();
      }
    };
    document.addEventListener("pointerdown", onPointerDown);
    document.addEventListener("keydown", onKeyDown);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      document.removeEventListener("keydown", onKeyDown);
    };
  }, [open]);

  // choose aplica una opción, cierra la lista y regresa el foco al botón.
  const choose = (value: ThemeChoice) => {
    setThemeChoice(value);
    setOpen(false);
    button.current?.focus();
  };

  return (
    <div
      ref={wrapper}
      className={"theme-picker theme-picker-" + props.placement}
      onBlur={(event) => {
        // Si el foco pasa a otro elemento fuera del selector (con Tab), la lista se cierra. Si no
        // pasa a ningún elemento (Safari no enfoca los botones al hacerles clic), no se cierra
        // aquí: un toque fuera ya la cierra con pointerdown, y así un clic en una opción no se
        // pierde.
        const next = event.relatedTarget as Node | null;
        if (next !== null && wrapper.current !== null && !wrapper.current.contains(next)) {
          setOpen(false);
        }
      }}
    >
      <button
        ref={button}
        type="button"
        className="theme-button"
        aria-expanded={open}
        aria-controls={listId}
        aria-label={"Tema: " + themeLabel(choice)}
        title={"Tema: " + themeLabel(choice)}
        onClick={() => setOpen(!open)}
      >
        {choiceIcon(choice)}
        {props.withLabel === true ? <span className="theme-button-label">Tema: {themeLabel(choice)}</span> : null}
      </button>
      {open ? (
        <div id={listId} className="theme-menu" role="group" aria-label="Tema del panel">
          {themeChoices.map((item) => (
            <button
              key={item.value}
              type="button"
              className="theme-option"
              aria-pressed={item.value === choice}
              onClick={() => choose(item.value)}
            >
              {choiceIcon(item.value)}
              <span>{item.label}</span>
              {item.value === choice ? (
                <span className="theme-option-check">
                  <CheckIcon />
                </span>
              ) : null}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

// ThemeOptions son las tres opciones como botones, una junto a otra (Más → Apariencia).
export function ThemeOptions() {
  const { choice } = useTheme();
  return (
    <div className="segmented theme-options" role="group" aria-label="Tema del panel">
      {themeChoices.map((item) => (
        <button
          key={item.value}
          type="button"
          className={item.value === choice ? "segment segment-active" : "segment"}
          aria-pressed={item.value === choice}
          onClick={() => setThemeChoice(item.value)}
        >
          {choiceIcon(item.value)}
          <span>{item.label}</span>
        </button>
      ))}
    </div>
  );
}
