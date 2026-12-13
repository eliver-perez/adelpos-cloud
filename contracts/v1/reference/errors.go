package cloudcontract

// El catálogo de códigos de error del contrato (sección 7). El servicio arma sus respuestas
// de error con esta tabla, y el punto de venta puede usarla para decidir qué hacer.

// ErrorCode describe un código de error del contrato.
type ErrorCode struct {
	// Code es el código estable: «cloud_inactive», «sequence_gap»…
	Code string
	// Status es el estado HTTP con el que viaja.
	Status int
	// Retryable dice si el punto de venta puede reintentar la misma petición sin cambiar
	// nada, con una espera. Es el campo «retryable» de la respuesta.
	Retryable bool
	// Message es el texto sugerido para mostrar en el punto de venta, en español de México
	// y sin términos técnicos. La nube lo envía en «message».
	Message string
	// Action es lo que debe hacer el punto de venta al recibirlo.
	Action string
}

// Códigos de error, como constantes para no repetir los textos.
const (
	CodeInvalidRequest              = "invalid_request"
	CodeChallengeInvalid            = "challenge_invalid"
	CodeSignatureInvalid            = "signature_invalid"
	CodeInstallationNotLinked       = "installation_not_linked"
	CodeInstallationUnlinked        = "installation_unlinked"
	CodeCloudInactive               = "cloud_inactive"
	CodeAccountSuspended            = "account_suspended"
	CodeNotFound                    = "not_found"
	CodeMethodNotAllowed            = "method_not_allowed"
	CodeSequenceGap                 = "sequence_gap"
	CodeSequenceConflict            = "sequence_conflict"
	CodeBatchIDConflict             = "batch_id_conflict"
	CodeEpochSuperseded             = "epoch_superseded"
	CodeInstallationLinkedElsewhere = "installation_linked_elsewhere"
	CodeRelinkTooSoon               = "relink_too_soon"
	CodePayloadTooLarge             = "payload_too_large"
	CodeUnsupportedMediaType        = "unsupported_media_type"
	CodeInvalidBatch                = "invalid_batch"
	CodeLicenseRejected             = "license_rejected"
	CodeLinkCodeInvalid             = "link_code_invalid"
	CodeLicenseInvalid              = "license_invalid"
	CodeLicenseNotAssigned          = "license_not_assigned"
	CodeBranchNotReady              = "branch_not_ready"
	CodeAutoLinkDisabled            = "auto_link_disabled"
	CodeReplacementPendingApproval  = "replacement_pending_approval"
	CodeBranchMismatch              = "branch_mismatch"
	CodeRateLimited                 = "rate_limited"
	CodeInternalError               = "internal_error"
	CodeUnavailable                 = "unavailable"
)

// errorCodes es la tabla completa, en el orden del contrato.
var errorCodes = []ErrorCode{
	{
		Code: CodeInvalidRequest, Status: 400, Retryable: false,
		Message: "La solicitud a ADEL POS Cloud no tiene el formato correcto. Actualiza AD-EL POS o contacta a soporte.",
		Action:  "No reintenta: es un error del programa. Lo registra.",
	},
	{
		Code: CodeChallengeInvalid, Status: 401, Retryable: true,
		Message: "No se pudo comprobar la conexión con ADEL POS Cloud. Se intentará de nuevo.",
		Action:  "Pide un desafío nuevo y reintenta una vez.",
	},
	{
		Code: CodeSignatureInvalid, Status: 401, Retryable: false,
		Message: "ADEL POS Cloud no reconoció la firma de esta computadora. Contacta a soporte.",
		Action:  "No reintenta. Lo registra y lo muestra.",
	},
	{
		Code: CodeInstallationNotLinked, Status: 403, Retryable: false,
		Message: "Esta sucursal no está conectada a ADEL POS Cloud.",
		Action:  "Deja de enviar y muestra «Esta sucursal ya no está conectada a ADEL POS Cloud».",
	},
	{
		Code: CodeInstallationUnlinked, Status: 403, Retryable: false,
		Message: "Esta sucursal ya no está conectada a ADEL POS Cloud.",
		Action:  "Deja de enviar y muestra «Esta sucursal ya no está conectada a ADEL POS Cloud».",
	},
	{
		Code: CodeCloudInactive, Status: 403, Retryable: false,
		Message: "Tu licencia no incluye ADEL POS Cloud o ya venció. Los datos se guardan en el restaurante y se enviarán cuando se active.",
		Action:  "Pausa sin perder nada. Reintenta cada hora y entrega su licencia cuando cambie.",
	},
	{
		Code: CodeAccountSuspended, Status: 403, Retryable: false,
		Message: "Tu cuenta de ADEL POS Cloud está suspendida. Los datos se guardan en el restaurante y se enviarán cuando se reactive.",
		Action:  "Pausa; reintenta cada hora.",
	},
	{
		Code: CodeNotFound, Status: 404, Retryable: false,
		Message: "La dirección de ADEL POS Cloud no es correcta. Revísala en Configuración.",
		Action:  "No reintenta: la dirección o la ruta están mal. Lo registra.",
	},
	{
		Code: CodeBranchNotReady, Status: 404, Retryable: false,
		Message: "Tu servicio está contratado; tu cuenta aún se está preparando. Intenta más tarde o usa una clave de conexión.",
		Action:  "Solo en la conexión automática, cuando no existe una sucursal con ese license_id. Muestra el motivo y ofrece la clave de conexión.",
	},
	{
		Code: CodeMethodNotAllowed, Status: 405, Retryable: false,
		Message: "La solicitud a ADEL POS Cloud no tiene el formato correcto. Actualiza AD-EL POS o contacta a soporte.",
		Action:  "No reintenta: es un error del programa. Lo registra.",
	},
	{
		Code: CodeSequenceGap, Status: 409, Retryable: false,
		Message: "ADEL POS Cloud espera un envío anterior. Se reenviará en orden.",
		Action:  "Reenvía desde details.expected_sequence.",
	},
	{
		Code: CodeSequenceConflict, Status: 409, Retryable: false,
		Message: "ADEL POS Cloud ya recibió un envío distinto con este número. Puede haber una copia de esta computadora enviando datos. Contacta a soporte.",
		Action:  "Detiene ese flujo y muestra «Contacta a soporte».",
	},
	{
		Code: CodeBatchIDConflict, Status: 409, Retryable: false,
		Message: "ADEL POS Cloud ya recibió este envío con otro número. Contacta a soporte.",
		Action:  "Igual que sequence_conflict: detiene ese flujo y muestra «Contacta a soporte».",
	},
	{
		Code: CodeEpochSuperseded, Status: 409, Retryable: false,
		Message: "ADEL POS Cloud ya recibe datos de una base más reciente de esta sucursal. Contacta a soporte.",
		Action:  "Deja de enviar y muestra «Contacta a soporte».",
	},
	{
		Code: CodeInstallationLinkedElsewhere, Status: 409, Retryable: false,
		Message: "Esta computadora ya está conectada a otra sucursal de ADEL POS Cloud. Desconéctala primero.",
		Action:  "Muestra el motivo.",
	},
	{
		Code: CodeRelinkTooSoon, Status: 409, Retryable: false,
		Message: "Esta sucursal cambió de computadora hace poco. Intenta más tarde o contacta a soporte.",
		Action:  "Muestra el motivo y cuándo puede intentarlo otra vez (details.retry_after, en segundos).",
	},
	{
		Code: CodeAutoLinkDisabled, Status: 409, Retryable: false,
		Message: "Esta sucursal no admite la conexión automática. Pide una clave de conexión.",
		Action:  "Solo en la conexión automática. Muestra el motivo y ofrece la clave de conexión.",
	},
	{
		Code: CodeReplacementPendingApproval, Status: 409, Retryable: false,
		Message: "Esta sucursal ya está conectada desde otra computadora. Pedimos la aprobación del administrador para cambiarla; intenta de nuevo cuando la apruebe o usa una clave de conexión.",
		Action:  "Solo en la conexión automática. Muestra el motivo, ofrece la clave de conexión y deja volver a intentar. En la consulta trae otro texto, porque la consulta no guarda la solicitud (sección 5 bis.6).",
	},
	{
		Code: CodeBranchMismatch, Status: 409, Retryable: false,
		Message: "La sucursal cambió desde que revisaste. Vuelve a revisar antes de conectar.",
		Action:  "Solo en la vinculación automática con expected_branch_id (versión 1.1.1). Vuelve a consultar y muestra el destino nuevo con su aviso; nunca vincula sin que la persona vuelva a aceptar.",
	},
	{
		Code: CodePayloadTooLarge, Status: 413, Retryable: false,
		Message: "El envío a ADEL POS Cloud es demasiado grande. Se dividirá y se enviará de nuevo.",
		Action:  "Divide el lote.",
	},
	{
		Code: CodeUnsupportedMediaType, Status: 415, Retryable: false,
		Message: "La solicitud a ADEL POS Cloud no tiene el formato correcto. Actualiza AD-EL POS o contacta a soporte.",
		Action:  "No reintenta.",
	},
	{
		Code: CodeInvalidBatch, Status: 422, Retryable: false,
		Message: "ADEL POS Cloud no pudo leer el envío. Actualiza AD-EL POS o contacta a soporte.",
		Action:  "No reintenta: es un error del programa.",
	},
	{
		Code: CodeLicenseRejected, Status: 422, Retryable: false,
		Message: "ADEL POS Cloud no aceptó la licencia de esta computadora. Tu licencia sigue funcionando aquí.",
		Action:  "Conserva su licencia y lo registra.",
	},
	{
		Code: CodeLinkCodeInvalid, Status: 422, Retryable: false,
		Message: "La clave de conexión no es válida o ya venció. Pide una nueva.",
		Action:  "Muestra el motivo en la pantalla «Reportes en línea».",
	},
	{
		Code: CodeLicenseInvalid, Status: 422, Retryable: false,
		Message: "ADEL POS Cloud no pudo comprobar la licencia de esta computadora. Actualiza tu licencia e intenta de nuevo.",
		Action:  "Muestra el motivo en la pantalla «Reportes en línea».",
	},
	{
		Code: CodeLicenseNotAssigned, Status: 422, Retryable: false,
		Message: "La licencia de esta computadora no corresponde a la sucursal de esta clave de conexión.",
		Action:  "Muestra el motivo en la pantalla «Reportes en línea».",
	},
	{
		Code: CodeRateLimited, Status: 429, Retryable: true,
		Message: "Se hicieron demasiados intentos. Espera un momento.",
		Action:  "Espera lo que diga Retry-After.",
	},
	{
		Code: CodeInternalError, Status: 500, Retryable: true,
		Message: "ADEL POS Cloud tuvo un problema. Tus datos están a salvo en el restaurante y se enviarán más tarde.",
		Action:  "Reintenta con espera creciente, de 30 s a 30 min.",
	},
	{
		Code: CodeUnavailable, Status: 503, Retryable: true,
		Message: "ADEL POS Cloud no está disponible en este momento. Tus datos están a salvo en el restaurante y se enviarán más tarde.",
		Action:  "Reintenta con espera creciente, de 30 s a 30 min.",
	},
}

// ErrorCodes devuelve la tabla completa de códigos de error, en el orden del contrato.
func ErrorCodes() []ErrorCode {
	return append([]ErrorCode(nil), errorCodes...)
}

// LookupErrorCode busca un código de error. El segundo valor es falso si no existe.
func LookupErrorCode(code string) (ErrorCode, bool) {
	for _, entry := range errorCodes {
		if entry.Code == code {
			return entry, true
		}
	}
	return ErrorCode{}, false
}

// Motivos por los que se cierra una vinculación. Viajan en «details.reason» de
// «installation_unlinked».
const (
	// UnlinkByOwner: el dueño la desvinculó desde el portal.
	UnlinkByOwner = "by_owner"
	// UnlinkByAdmin: la desvinculó el personal de AD-EL POS.
	UnlinkByAdmin = "by_admin"
	// UnlinkByInstallation: la propia instalación se desvinculó.
	UnlinkByInstallation = "by_installation"
	// UnlinkReplaced: otra instalación se vinculó a la misma sucursal y la reemplazó.
	UnlinkReplaced = "replaced"
)

// Resultados de la consulta de conexión automática (POST /api/v1/links/auto/check, campo
// «result»). Desde la versión 1.1.0.
const (
	// AutoLinkReady: la conexión automática se puede hacer.
	AutoLinkReady = "ready"
	// AutoLinkAlreadyLinked: este mismo par ya está vinculado a la sucursal de su licencia.
	AutoLinkAlreadyLinked = "already_linked"
	// AutoLinkRejected: vincular respondería un error; viene en el campo «error».
	AutoLinkRejected = "rejected"
)

// Estados de la última solicitud de reemplazo de un par, en el campo «replacement» de la
// consulta de conexión automática (sección 5 bis.6). Desde la versión 1.1.0.
const (
	// ReplacementStatusPending: la solicitud espera la decisión del propietario.
	ReplacementStatusPending = "pending"
	// ReplacementStatusRejected: el propietario la rechazó.
	ReplacementStatusRejected = "rejected"
	// ReplacementStatusExpired: el propietario la aprobó, pero la aprobación venció sin usarse.
	ReplacementStatusExpired = "expired"
)

// Textos de «replacement_pending_approval» en la consulta de conexión automática (sección
// 5 bis.6). La consulta no guarda la solicitud, así que no usa el texto de la tabla de
// errores, que dice que ya se pidió la aprobación: ese lo responde la vinculación. Desde la
// versión 1.1.0.
const (
	// ReplacementCheckMessage es el texto cuando este par no tiene una solicitud pendiente en
	// la sucursal: nunca la pidió, o la última se rechazó o venció.
	ReplacementCheckMessage = "Esta sucursal ya está conectada desde otra computadora. Puedes pedirle al administrador que conecte esta en su lugar, o usar una clave de conexión."
	// ReplacementCheckPendingMessage es el texto cuando este par ya tiene una solicitud
	// pendiente en la sucursal.
	ReplacementCheckPendingMessage = "Ya pediste conectar esta computadora en lugar de la otra. Espera la aprobación del administrador o usa una clave de conexión."
)

// ReplacementCheckText devuelve el texto de «replacement_pending_approval» en la consulta,
// según el estado de la última solicitud de reemplazo del par («pending», «rejected»,
// «expired» o vacío si no hay).
func ReplacementCheckText(status string) string {
	if status == ReplacementStatusPending {
		return ReplacementCheckPendingMessage
	}
	return ReplacementCheckMessage
}

// CloudReasonLicenseMissing es el motivo de «cloud.reason» cuando la sucursal no tiene
// ninguna licencia aceptada para el par vinculado. Los demás motivos son los de la regla de
// «función activa» del contrato de licencias.
const CloudReasonLicenseMissing = "license_missing"
