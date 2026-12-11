// Punto de entrada del panel de administración de ADEL POS Cloud.

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import { App } from "./App";
import "./styles.css";
// El tema se aplica al cargar este módulo, antes de pintar el panel (D-135).
import "./theme";

const root = document.getElementById("root");
if (root !== null) {
  createRoot(root).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}
