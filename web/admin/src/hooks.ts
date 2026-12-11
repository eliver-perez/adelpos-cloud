// Ganchos de React del panel: cargar datos de la API y saber si la pantalla es ancha.

import { useCallback, useEffect, useRef, useState } from "react";

import { messageOf } from "./api";

// Resource es el estado de una consulta: los datos, si está cargando y el error.
export interface Resource<T> {
  data: T | null;
  loading: boolean;
  error: string;
  // reload vuelve a consultar.
  reload: () => void;
  // replace cambia los datos sin consultar (con la respuesta de una acción).
  replace: (value: T) => void;
}

// useResource carga datos con loader cada vez que cambia key. Si llegan dos respuestas, solo
// cuenta la de la última consulta.
export function useResource<T>(key: string, loader: () => Promise<T>): Resource<T> {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [round, setRound] = useState(0);
  const latest = useRef(0);
  const loaderRef = useRef(loader);
  loaderRef.current = loader;

  useEffect(() => {
    const ticket = ++latest.current;
    setLoading(true);
    setError("");
    loaderRef.current().then(
      (value) => {
        if (ticket === latest.current) {
          setData(value);
          setLoading(false);
        }
      },
      (problem: unknown) => {
        if (ticket === latest.current) {
          setError(messageOf(problem));
          setLoading(false);
        }
      },
    );
  }, [key, round]);

  const reload = useCallback(() => setRound((value) => value + 1), []);
  const replace = useCallback((value: T) => {
    latest.current++;
    setData(value);
    setLoading(false);
    setError("");
  }, []);
  return { data, loading, error, reload, replace };
}

// wideQuery es a partir de qué ancho el panel usa menú lateral y tablas.
const wideQuery = "(min-width: 900px)";

// useWide dice si la pantalla es ancha (computadora) o angosta (teléfono).
export function useWide(): boolean {
  const [wide, setWide] = useState(() => window.matchMedia(wideQuery).matches);
  useEffect(() => {
    const media = window.matchMedia(wideQuery);
    const update = () => setWide(media.matches);
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);
  return wide;
}

// useAction ejecuta una acción con su estado: si está corriendo y su error.
export function useAction(): {
  busy: boolean;
  error: string;
  run: <T>(action: () => Promise<T>) => Promise<T | null>;
  clear: () => void;
} {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const run = useCallback(async <T,>(action: () => Promise<T>): Promise<T | null> => {
    setBusy(true);
    setError("");
    try {
      return await action();
    } catch (problem) {
      setError(messageOf(problem));
      return null;
    } finally {
      setBusy(false);
    }
  }, []);
  const clear = useCallback(() => setError(""), []);
  return { busy, error, run, clear };
}
