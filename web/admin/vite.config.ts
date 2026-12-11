// Configuración de Vite para el panel de ADEL POS Cloud.
//
// Lo compilado va a dist/, que el programa en Go lleva adentro (web/admin/embed.go, D-117).
// Reglas de la etapa 3: sin minimizar (el código compilado se puede leer) y sin nada en línea
// en index.html, porque la política de contenido del panel prohíbe los scripts en línea.
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "/",
  build: {
    outDir: "dist",
    emptyOutDir: true,
    // Código legible: ni el JavaScript ni el CSS se minimizan.
    minify: false,
    cssMinify: false,
    sourcemap: false,
    // El «polyfill» de modulepreload se inyectaría como script; no hace falta en navegadores
    // actuales.
    modulePreload: { polyfill: false },
    // Ningún archivo se mete como data: dentro del código; todos salen como archivo aparte.
    assetsInlineLimit: 0,
    target: "es2022",
  },
  // Para trabajar en la Mac con «npm run dev»: las llamadas a /api van al panel local.
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8711",
    },
  },
});
