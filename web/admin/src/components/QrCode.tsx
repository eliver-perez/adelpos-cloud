// Código QR del segundo factor, dibujado como SVG con qrcode-generator. Se dibujan los módulos
// oscuros como un solo trazo, sin imágenes ni estilos en línea.

import qrcode from "qrcode-generator";

// QrCode dibuja el código QR de un texto (la dirección otpauth://).
export function QrCode(props: { text: string; label: string }) {
  const code = qrcode(0, "M");
  code.addData(props.text);
  code.make();
  const count = code.getModuleCount();
  // Margen de cuatro módulos alrededor, como pide la norma, para que las cámaras lo lean.
  const margin = 4;
  const size = count + margin * 2;
  let path = "";
  for (let row = 0; row < count; row++) {
    for (let column = 0; column < count; column++) {
      if (code.isDark(row, column)) {
        path += `M${column + margin} ${row + margin}h1v1h-1z`;
      }
    }
  }
  return (
    <svg className="qr" viewBox={`0 0 ${size} ${size}`} role="img" aria-label={props.label} shapeRendering="crispEdges">
      <rect width={size} height={size} className="qr-background" />
      <path d={path} className="qr-modules" />
    </svg>
  );
}
