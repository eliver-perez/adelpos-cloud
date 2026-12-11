// Lo que todas las pantallas saben del panel: la sesión (zona horaria, versión, entorno) y cómo
// salir. Lo pone App cuando ya se entró.

import { createContext, useContext } from "react";

import type { SessionView } from "./types";

// PanelState es lo que comparten las pantallas.
export interface PanelState {
  session: SessionView;
  // refreshSession vuelve a preguntar la sesión (por ejemplo, después de cambiar la contraseña).
  refreshSession: () => void;
  // logout cierra la sesión.
  logout: () => void;
}

export const PanelContext = createContext<PanelState | null>(null);

// usePanel devuelve lo que comparten las pantallas. Solo se usa dentro del panel ya abierto.
export function usePanel(): PanelState {
  const state = useContext(PanelContext);
  if (state === null) {
    throw new Error("usePanel se usó fuera del panel");
  }
  return state;
}
