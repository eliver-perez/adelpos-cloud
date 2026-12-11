// Componentes comunes del panel: botones, campos, mensajes, secciones, estados, interruptores,
// copiar al portapapeles y la confirmación de las acciones peligrosas. El aspecto está en
// styles.css; aquí no hay estilos en línea (la política de contenido no los permite).

import { useEffect, useId, useRef, useState, type FormEvent, type InputHTMLAttributes, type ReactNode } from "react";

import { statusLabels, label, reasonLabels } from "../format";
import { Link } from "../router";
import type { BranchStatus } from "../types";
import { BackIcon } from "./Icons";

// Button es un botón de 44 px de alto como mínimo. «busy» lo desactiva y dice que trabaja.
export function Button(props: {
  children: ReactNode;
  onClick?: () => void;
  variant?: "primary" | "secondary" | "danger" | "ghost";
  type?: "button" | "submit";
  busy?: boolean;
  disabled?: boolean;
  wide?: boolean;
}) {
  const classes = ["button", "button-" + (props.variant ?? "secondary")];
  if (props.wide) {
    classes.push("button-wide");
  }
  return (
    <button
      type={props.type ?? "button"}
      className={classes.join(" ")}
      onClick={props.onClick}
      disabled={props.disabled || props.busy}
      aria-busy={props.busy ? true : undefined}
    >
      {props.busy ? "Un momento…" : props.children}
    </button>
  );
}

// Field es un campo con su etiqueta y, si hay, una ayuda debajo.
export function Field(props: { label: string; hint?: string } & InputHTMLAttributes<HTMLInputElement>) {
  const { label: text, hint, ...input } = props;
  const id = useId();
  return (
    <div className="field">
      <label htmlFor={id}>{text}</label>
      <input id={id} {...input} aria-describedby={hint ? id + "-hint" : undefined} />
      {hint ? (
        <p className="field-hint" id={id + "-hint"}>
          {hint}
        </p>
      ) : null}
    </div>
  );
}

// Checkbox es una casilla grande, cómoda para el dedo.
export function Checkbox(props: { label: string; checked: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="checkbox">
      <input type="checkbox" checked={props.checked} onChange={(event) => props.onChange(event.target.checked)} />
      <span>{props.label}</span>
    </label>
  );
}

// Message es un aviso: error (rojo), éxito (verde) o información.
export function Message(props: { kind?: "error" | "success" | "info"; children: ReactNode }) {
  if (props.children === "" || props.children === null || props.children === undefined) {
    return null;
  }
  const kind = props.kind ?? "info";
  return (
    <div className={"message message-" + kind} role={kind === "error" ? "alert" : "status"}>
      {props.children}
    </div>
  );
}

// Loading dice que algo está cargando.
export function Loading() {
  return (
    <p className="loading" role="status">
      Cargando…
    </p>
  );
}

// PageHeader es el título de una pantalla, con un enlace para regresar si hace falta.
export function PageHeader(props: { title: string; subtitle?: ReactNode; back?: { to: string; label: string }; actions?: ReactNode }) {
  return (
    <header className="page-header">
      {props.back ? (
        <Link to={props.back.to} className="back-link">
          <BackIcon />
          <span>{props.back.label}</span>
        </Link>
      ) : null}
      <div className="page-header-row">
        <div className="page-header-text">
          <h1>{props.title}</h1>
          {props.subtitle ? <div className="page-subtitle">{props.subtitle}</div> : null}
        </div>
        {props.actions ? <div className="page-actions">{props.actions}</div> : null}
      </div>
    </header>
  );
}

// Section es un bloque de una pantalla, con su título.
export function Section(props: { title: string; children: ReactNode; actions?: ReactNode; note?: ReactNode }) {
  return (
    <section className="section">
      <div className="section-head">
        <h2>{props.title}</h2>
        {props.actions ? <div className="section-actions">{props.actions}</div> : null}
      </div>
      {props.note ? <p className="section-note">{props.note}</p> : null}
      {props.children}
    </section>
  );
}

// Facts es una lista de datos «etiqueta: valor».
export function Facts(props: { items: [string, ReactNode][] }) {
  return (
    <dl className="facts">
      {props.items.map(([name, value]) => (
        <div className="fact" key={name}>
          <dt>{name}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

// StatusBadge muestra el estado de una sucursal con color y texto.
export function StatusBadge(props: { status: BranchStatus }) {
  return <span className={"badge badge-" + props.status}>{statusLabels[props.status]}</span>;
}

// Reasons dice por qué una sucursal está «Con problema».
export function Reasons(props: { reasons: string[] }) {
  if (props.reasons.length === 0) {
    return null;
  }
  return <span className="reasons">{props.reasons.map((reason) => label(reasonLabels, reason)).join(" · ")}</span>;
}

// Mono muestra un identificador con letra de ancho fijo, que se puede seleccionar completo.
export function Mono(props: { children: ReactNode }) {
  return <span className="mono">{props.children}</span>;
}

// Toggle es un interruptor de encendido y apagado.
export function Toggle(props: { label: string; checked: boolean; busy?: boolean; onChange: (checked: boolean) => void }) {
  return (
    <label className="toggle">
      <input
        type="checkbox"
        role="switch"
        checked={props.checked}
        disabled={props.busy}
        onChange={(event) => props.onChange(event.target.checked)}
      />
      <span className="toggle-track" aria-hidden="true">
        <span className="toggle-thumb" />
      </span>
      <span className="toggle-label">{props.label}</span>
    </label>
  );
}

// Segmented es un grupo de opciones excluyentes que se ven como botones.
export function Segmented(props: { options: { value: string; label: string }[]; value: string; onChange: (value: string) => void; label: string }) {
  return (
    <div className="segmented" role="group" aria-label={props.label}>
      {props.options.map((option) => (
        <button
          key={option.value}
          type="button"
          className={option.value === props.value ? "segment segment-active" : "segment"}
          aria-pressed={option.value === props.value}
          onClick={() => props.onChange(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

// CopyButton copia un texto al portapapeles y dice que lo hizo.
export function CopyButton(props: { text: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(props.text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };
  return (
    <Button onClick={copy} variant="secondary">
      {copied ? "Copiado" : props.label ?? "Copiar"}
    </Button>
  );
}

// Empty dice que una lista no tiene nada.
export function Empty(props: { children: ReactNode }) {
  return <p className="empty">{props.children}</p>;
}

// ZoneNote dice en qué zona horaria están las horas de la pantalla.
export function ZoneNote(props: { children: ReactNode }) {
  return <p className="zone-note">{props.children}</p>;
}

// Dialog es una ventana sobre la pantalla. Se cierra con Escape o con el botón de cancelar.
export function Dialog(props: { title: string; children: ReactNode; onClose: () => void; danger?: boolean }) {
  const titleId = useId();
  useEffect(() => {
    const handleKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        props.onClose();
      }
    };
    window.addEventListener("keydown", handleKey);
    return () => window.removeEventListener("keydown", handleKey);
  }, [props.onClose]);
  return (
    <div className="dialog-backdrop">
      <div className={props.danger ? "dialog dialog-danger" : "dialog"} role="dialog" aria-modal="true" aria-labelledby={titleId}>
        <h2 id={titleId}>{props.title}</h2>
        {props.children}
      </div>
    </div>
  );
}

// ConfirmDialog pide confirmar una acción. Si es peligrosa (expected), hay que escribir el
// nombre exacto de la sucursal o de la cuenta; el panel en Go lo revisa otra vez.
export function ConfirmDialog(props: {
  title: string;
  description: ReactNode;
  confirmLabel: string;
  expected?: string;
  what?: string;
  busy?: boolean;
  error?: string;
  onConfirm: (typed: string) => void;
  onClose: () => void;
}) {
  const [typed, setTyped] = useState("");
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    input.current?.focus();
  }, []);
  const matches = props.expected === undefined || typed.trim() === props.expected.trim();
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (matches) {
      props.onConfirm(typed.trim());
    }
  };
  return (
    <Dialog title={props.title} onClose={props.onClose} danger={props.expected !== undefined}>
      <form onSubmit={submit} className="stack">
        <div className="dialog-text">{props.description}</div>
        {props.expected !== undefined ? (
          <div className="field">
            <label htmlFor="confirm-name">
              Para confirmar, escribe el nombre de {props.what}: <strong className="confirm-name">{props.expected}</strong>
            </label>
            <input
              id="confirm-name"
              ref={input}
              value={typed}
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              onChange={(event) => setTyped(event.target.value)}
            />
          </div>
        ) : null}
        <Message kind="error">{props.error}</Message>
        <div className="dialog-actions">
          <Button onClick={props.onClose} variant="ghost">
            Cancelar
          </Button>
          <Button type="submit" variant={props.expected !== undefined ? "danger" : "primary"} disabled={!matches} busy={props.busy}>
            {props.confirmLabel}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
