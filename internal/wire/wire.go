// Package wire tiene las formas JSON de las respuestas de la API, tal como las define el
// contrato v1 (contracts/v1/CONTRATO_NUBE_ADEL_POS.md y openapi.yaml).
//
// Todos los instantes son texto, ya con el formato del contrato (cloudcontract.FormatInstant).
// Un puntero nulo viaja como null.
package wire

import "encoding/json"

// Health es la respuesta de GET /api/health.
type Health struct {
	Status      string `json:"status"`
	Environment string `json:"environment"`
}

// Challenge es la respuesta de POST /api/v1/challenges.
type Challenge struct {
	ChallengeID string `json:"challenge_id"`
	Nonce       string `json:"nonce"`
	ExpiresAt   string `json:"expires_at"`
	ServerTime  string `json:"server_time"`
}

// Link es el objeto «link»: la vinculación de la instalación.
type Link struct {
	LinkID      string `json:"link_id"`
	BranchName  string `json:"branch_name"`
	AccountName string `json:"account_name"`
	LinkedAt    string `json:"linked_at"`
}

// Cloud es el objeto «cloud»: si la función ADEL POS Cloud está activa, según la licencia
// guardada y la hora de la nube.
type Cloud struct {
	Active bool `json:"active"`
	// Reason es el motivo de EvaluateFeature, o «license_missing» si no hay licencia.
	Reason    string `json:"reason"`
	LicenseID string `json:"license_id"`
	// LicenseRevision es null si no hay licencia guardada.
	LicenseRevision *int64 `json:"license_revision"`
	// Until y GraceEndsAt son null si la licencia no trae una condición bien formada.
	Until       *string `json:"until"`
	GraceEndsAt *string `json:"grace_ends_at"`
	EvaluatedAt string  `json:"evaluated_at"`
}

// LiveStream es el estado del flujo «live» en la época vigente.
type LiveStream struct {
	LastSequence int64   `json:"last_sequence"`
	LastBatchAt  *string `json:"last_batch_at"`
}

// HistoryStream es el estado del flujo «history» en la época vigente, con el avance de la
// carga inicial.
type HistoryStream struct {
	LastSequence int64   `json:"last_sequence"`
	LastBatchAt  *string `json:"last_batch_at"`
	Complete     bool    `json:"complete"`
	SentRecords  int64   `json:"sent_records"`
	TotalRecords int64   `json:"total_records"`
}

// Streams reúne los dos flujos.
type Streams struct {
	Live    LiveStream    `json:"live"`
	History HistoryStream `json:"history"`
}

// Data es el objeto «data»: lo que la nube ha recibido de la sucursal.
type Data struct {
	// Epoch es la época vigente, o null antes del primer lote.
	Epoch   *string `json:"epoch"`
	Streams Streams `json:"streams"`
	// LegacyBatchesComplete son los lotes del historial anterior que la nube ya tiene completos.
	LegacyBatchesComplete []string `json:"legacy_batches_complete"`
	// QuarantinedRecords son los registros en cuarentena sin resolver.
	QuarantinedRecords int64 `json:"quarantined_records"`
	// MissingAfterRestore son los registros marcados «ya no está en el punto de venta».
	MissingAfterRestore int64 `json:"missing_after_restore"`
}

// Clock es el objeto «clock»: la comparación de la hora del punto de venta con la de la nube.
type Clock struct {
	POSTime     string `json:"pos_time"`
	ServerTime  string `json:"server_time"`
	SkewSeconds int64  `json:"skew_seconds"`
	Warning     bool   `json:"warning"`
}

// LinkResponse es la respuesta de POST /api/v1/links.
type LinkResponse struct {
	Link       Link   `json:"link"`
	Cloud      Cloud  `json:"cloud"`
	Data       Data   `json:"data"`
	Clock      Clock  `json:"clock"`
	ServerTime string `json:"server_time"`
}

// AutoLinkResponse es la respuesta 200 de POST /api/v1/links/auto: la de POST /api/v1/links,
// con el branch_id de la sucursal en «link» (contrato 1.1.1, D-146).
type AutoLinkResponse struct {
	Link       AutoLink `json:"link"`
	Cloud      Cloud    `json:"cloud"`
	Data       Data     `json:"data"`
	Clock      Clock    `json:"clock"`
	ServerTime string   `json:"server_time"`
}

// AutoLink es el objeto «link» de la vinculación automática: el de Link y, además, el
// identificador de la sucursal, para que el punto de venta confirme el destino por él y no
// por el nombre (contrato 1.1.1).
type AutoLink struct {
	LinkID      string `json:"link_id"`
	BranchID    string `json:"branch_id"`
	BranchName  string `json:"branch_name"`
	AccountName string `json:"account_name"`
	LinkedAt    string `json:"linked_at"`
}

// AutoLinkResponseFrom arma la respuesta de la vinculación automática a partir de la de
// vincular con clave, que es la misma salvo por el branch_id.
func AutoLinkResponseFrom(response *LinkResponse, branchID string) *AutoLinkResponse {
	return &AutoLinkResponse{
		Link: AutoLink{
			LinkID:      response.Link.LinkID,
			BranchID:    branchID,
			BranchName:  response.Link.BranchName,
			AccountName: response.Link.AccountName,
			LinkedAt:    response.Link.LinkedAt,
		},
		Cloud:      response.Cloud,
		Data:       response.Data,
		Clock:      response.Clock,
		ServerTime: response.ServerTime,
	}
}

// AutoLinkTarget es la sucursal a la que quedaría (o ya está) vinculada la instalación, en la
// consulta de conexión automática (contrato 1.1.0).
type AutoLinkTarget struct {
	// BranchID es el identificador de la sucursal (contrato 1.1.1): el punto de venta lo manda
	// como expected_branch_id al vincular, y confirma el destino por él, no por el nombre.
	BranchID    string `json:"branch_id"`
	AccountName string `json:"account_name"`
	BranchName  string `json:"branch_name"`
	// ReplacesInstallation es verdadero si vincular reemplazaría a otra computadora: con
	// «ready», solo con una aprobación vigente del propietario para este par; con
	// «replacement_pending_approval», siempre.
	ReplacesInstallation bool `json:"replaces_installation"`
}

// AutoLinkReplacement es la última solicitud de reemplazo de un par en una sucursal, en la
// consulta con «replacement_pending_approval» (contrato 1.1.0, sección 5 bis.6; D-142).
type AutoLinkReplacement struct {
	// Status es «pending», «rejected» o «expired».
	Status string `json:"status"`
	// RequestedAt es cuándo la pidió (la primera llamada de esa solicitud).
	RequestedAt string `json:"requested_at"`
	// DecidedAt es cuándo la aprobó o la rechazó el propietario; null si sigue pendiente.
	DecidedAt *string `json:"decided_at"`
}

// ReplacementField es el campo «replacement» de la consulta. Un puntero nulo a este tipo hace
// que el campo no viaje (con cualquier resultado que no sea «replacement_pending_approval»);
// con Request nulo viaja como null: el par nunca pidió el cambio.
type ReplacementField struct {
	Request *AutoLinkReplacement
}

// MarshalJSON escribe la solicitud, o null si no hay.
func (field ReplacementField) MarshalJSON() ([]byte, error) {
	return json.Marshal(field.Request)
}

// AutoLinkCheckResponse es la respuesta de POST /api/v1/links/auto/check.
type AutoLinkCheckResponse struct {
	// Result es «ready», «already_linked» o «rejected».
	Result string `json:"result"`
	// Link viene con «ready» y «already_linked», y también con «rejected» por
	// «replacement_pending_approval»; null con los demás «rejected».
	Link *AutoLinkTarget `json:"link"`
	// Error es el error que respondería POST /api/v1/links/auto; null si no es «rejected».
	Error *ErrorDetail `json:"error"`
	// Cloud es el estado de «cloud» con la licencia presentada; null si la licencia no es
	// válida para el par.
	Cloud *Cloud `json:"cloud"`
	// Replacement solo viaja con «replacement_pending_approval» (contrato 1.1.0).
	Replacement *ReplacementField `json:"replacement,omitempty"`
	ServerTime  string            `json:"server_time"`
}

// StatusResponse es la respuesta de GET /api/v1/status.
type StatusResponse struct {
	Link  Link  `json:"link"`
	Cloud Cloud `json:"cloud"`
	Data  Data  `json:"data"`
	// LastContactAt es la petición firmada anterior a esta, o null si es la primera.
	LastContactAt *string `json:"last_contact_at"`
	Clock         Clock   `json:"clock"`
	ServerTime    string  `json:"server_time"`
}

// LicenseResult dice qué pasó con la licencia entregada.
type LicenseResult struct {
	LicenseID       string `json:"license_id"`
	LicenseRevision int64  `json:"license_revision"`
	// Changed es falso si la nube ya tenía exactamente esa revisión.
	Changed bool `json:"changed"`
}

// LicenseResponse es la respuesta de PUT /api/v1/license.
type LicenseResponse struct {
	License    LicenseResult `json:"license"`
	Cloud      Cloud         `json:"cloud"`
	Clock      Clock         `json:"clock"`
	ServerTime string        `json:"server_time"`
}

// RecordCounts cuenta lo que pasó con los registros de un lote.
type RecordCounts struct {
	// Applied son los registros nuevos o que reemplazaron al guardado.
	Applied int64 `json:"applied"`
	// Unchanged son los que la nube ya tenía igual o con una versión mayor.
	Unchanged int64 `json:"unchanged"`
	// Quarantined son los que no cumplieron su esquema.
	Quarantined int64 `json:"quarantined"`
	// ExcludedColumnsDropped son las columnas excluidas por el contrato que traían los
	// registros del lote y que la nube descartó sin guardar. No cuenta registros: un registro
	// con dos columnas excluidas suma dos.
	ExcludedColumnsDropped int64 `json:"excluded_columns_dropped"`
}

// CheckpointResult es el resultado de un corte de control del lote.
type CheckpointResult struct {
	ID string `json:"id"`
	// Result es «match», «mismatch» o «not_compared».
	Result string `json:"result"`
}

// BatchResponse es la respuesta de POST /api/v1/batches.
type BatchResponse struct {
	Stream           string             `json:"stream"`
	AcceptedSequence int64              `json:"accepted_sequence"`
	Duplicate        bool               `json:"duplicate"`
	Records          RecordCounts       `json:"records"`
	Checkpoints      []CheckpointResult `json:"checkpoints"`
	Cloud            Cloud              `json:"cloud"`
	Data             Data               `json:"data"`
	Clock            Clock              `json:"clock"`
	ServerTime       string             `json:"server_time"`
}

// UnlinkResponse es la respuesta de POST /api/v1/unlink.
type UnlinkResponse struct {
	Unlinked   bool   `json:"unlinked"`
	UnlinkedAt string `json:"unlinked_at"`
	ServerTime string `json:"server_time"`
}

// ErrorDetail es el contenido de «error» en una respuesta de error.
type ErrorDetail struct {
	Code string `json:"code"`
	// Message va en español de México, sin términos técnicos: el punto de venta puede mostrarlo.
	Message   string         `json:"message"`
	Retryable bool           `json:"retryable"`
	Details   map[string]any `json:"details"`
}

// ErrorResponse es la respuesta de cualquier error.
type ErrorResponse struct {
	Error      ErrorDetail `json:"error"`
	ServerTime string      `json:"server_time"`
}
