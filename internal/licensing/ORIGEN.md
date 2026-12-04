# Origen de `internal/licensing`

Este paquete es el **verificador de referencia del contrato de licencias v1.1.1**, adaptado como paquete para que
el servicio lo pueda usar. Las reglas no cambian.

## De dónde viene cada archivo

Origen: `third_party/adelpos-license-contract-v1.1.1/contracts/v1/verify/` (repositorio
`https://github.com/eliver-perez/adelpos-license-server`, etiqueta `v1.1.1`, commit
`52537a23a533b8ea4f7f87ae0d203f39a9e5eb41`).

| Archivo de este paquete | Origen | Qué cambió |
| --- | --- | --- |
| `license.go` | `verify/license.go` | Solo la línea 1: `package main` → `package licensing` |
| `features.go` | `verify/features.go` | Solo la línea 1: `package main` → `package licensing` |
| `state.go` | `verify/state.go` | Solo la línea 1: `package main` → `package licensing` |
| `cloud.go` | Propio de este proyecto | Funciones que envuelven a las originales: `VerifyForCloud`, `CloudStatus`, `CloudTerms`, `ReasonOf`, `AcceptedOf` |
| `keys.go` | Propio de este proyecto | Lectura de la exportación de llaves públicas y detección de las llaves de los archivos de prueba |

## Qué no se copió

- `verify/main.go`: el programa que ejecuta los archivos de prueba. Su trabajo lo hace `vectors_test.go`.
- `verify/unlock.go`: la verificación de desbloqueos de hora. La nube no acepta desbloqueos (contrato de licencias,
  §10.1 e `INTEGRACION_CLOUD.md` §3).
- `verify/protocol.go`: la prueba de posesión y las solicitudes `.licreq` del servidor de licencias. La nube tiene
  sus propios mensajes firmados (`contracts/v1/reference`).

`license.go` conserva el método `describe`, que solo usaba `main.go`. Se dejó para que el archivo siga siendo
idéntico al original salvo por la línea del paquete.

## Cómo se comprueba

`vectors_test.go` lo comprueba en cada `go test`:

1. **Los tres archivos copiados son idénticos al original**, salvo la línea `package` (`TestCopiedFilesMatchOrigin`).
2. **La copia de `third_party/` está intacta:** vuelve a calcular el SHA-256 de cada archivo listado en su
   `ORIGEN.md` (`TestThirdPartyCopyIsIntact`).
3. **Da los mismos resultados que el verificador original** con `fixtures/vectors.json`: `licenses`,
   `negative_licenses`, `revision_cases`, `temporal_states`, `feature_licenses`, `feature_edge_licenses`,
   `feature_negative_licenses` y `feature_cases` dan exactamente el resultado esperado, y cada desbloqueo de
   `unlock_cases` presentado como licencia se rechaza.
4. **Las funciones de `cloud.go` no cambian ningún resultado:** los mismos casos se repiten a través de
   `VerifyForCloud` y `CloudStatus`.

## Si cambia el contrato de licencias

1. Copiar la etiqueta nueva a otra carpeta de `third_party/` (la actual no se toca).
2. Volver a copiar los tres archivos con el único cambio de la línea `package`.
3. Actualizar las rutas de `vectors_test.go` y este documento.
4. Registrar el cambio en `docs/DECISIONS.md`.
