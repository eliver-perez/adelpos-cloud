package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/wire"
)

// Las pantallas del panel: inicio, cuentas, sucursales y alertas. Todo pasa por
// internal/admin, el mismo código de la terminal, con el usuario de la aplicación y la
// seguridad por renglón (D-118). Cada acción queda en panel.audit y, si toca una cuenta,
// también en ops.audit con el autor «panel:<correo>» y la IP (D-120).

// admin prepara el administrador para esta petición: con el usuario de la aplicación, el
// autor «panel:<correo>» y la IP en cada renglón de ops.audit.
func (call *call) admin() *admin.Admin {
	options := call.server.options
	return &admin.Admin{
		Pool:                   options.Pool,
		Clock:                  options.Clock,
		Actor:                  "panel:" + call.session.Email,
		Trust:                  options.Trust,
		LinkCodeTTL:            options.LinkCodeTTL,
		ReplacementApprovalTTL: options.ReplacementApprovalTTL,
		AuditDetail:            map[string]any{"ip": call.ip},
		SkipReadAudit:          true,
	}
}

// done escribe la acción en la bitácora del panel y responde. Si la bitácora falla, responde
// el error.
func (call *call) done(action string, accountID string, branchID string, detail map[string]any, value any) {
	if err := call.audit(action, accountID, branchID, detail); err != nil {
		call.unexpected(err)
		return
	}
	call.writeJSON(http.StatusOK, value)
}

// confirmed revisa la confirmación de una acción peligrosa: hay que escribir el nombre de la
// sucursal o de la cuenta (prompt, sección 4.4). Si no coincide responde y devuelve falso.
func (call *call) confirmed(typed string, expected string, what string) bool {
	if strings.TrimSpace(typed) == strings.TrimSpace(expected) && expected != "" {
		return true
	}
	call.fail(http.StatusBadRequest, "confirm_mismatch", "Para confirmar, escribe el nombre exacto de "+what+".")
	return false
}

// branchItem es una sucursal en una lista.
type branchItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	LicenseID   string `json:"license_id"`
	// Status es el estado del panel (StatusUpToDate…) y Reasons, los problemas si es
	// StatusTrouble.
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
	// BranchStatus es el estado guardado de la sucursal: «active» o «suspended».
	BranchStatus string `json:"branch_status"`
	AutoLink     bool   `json:"auto_link"`
	// Timezone es la zona horaria del restaurante (de su último «establishment»), o vacío.
	Timezone            string  `json:"timezone"`
	CreatedAt           string  `json:"created_at"`
	Linked              bool    `json:"linked"`
	LastContactAt       *string `json:"last_contact_at"`
	AppVersion          string  `json:"app_version"`
	QuarantinedRecords  int64   `json:"quarantined_records"`
	PendingReplacements int64   `json:"pending_replacements"`
	CloudActive         *bool   `json:"cloud_active"`
	CloudReason         string  `json:"cloud_reason"`
}

// newBranchItem arma una sucursal para una lista, con su estado.
func (server *Server) newBranchItem(account *admin.AccountSummary, branch *admin.BranchSummary, now time.Time) branchItem {
	status, reasons := branchStatus(account, branch, now, server.options.StaleAfter)
	item := branchItem{
		ID:                  branch.ID,
		Name:                branch.Name,
		AccountID:           account.ID,
		AccountName:         account.Name,
		LicenseID:           branch.LicenseID,
		Status:              status,
		Reasons:             reasons,
		BranchStatus:        branch.Status,
		AutoLink:            branch.AutoLink,
		Timezone:            branch.Timezone,
		CreatedAt:           instant(branch.CreatedAt),
		PendingReplacements: branch.PendingReplacements,
		AppVersion:          branch.AppVersion,
	}
	if branch.Link != nil {
		item.Linked = true
		item.LastContactAt = optionalInstant(branch.Link.LastContactAt)
		item.QuarantinedRecords = branch.Link.Data.QuarantinedRecords
		active := branch.Link.Cloud.Active
		item.CloudActive = &active
		item.CloudReason = branch.Link.Cloud.Reason
		if branch.Link.AppVersion != "" {
			item.AppVersion = branch.Link.AppVersion
		}
	}
	return item
}

// accountItem es una cuenta en la lista de cuentas.
type accountItem struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	// Branches cuenta sus sucursales, y Statuses cuántas hay en cada estado.
	Branches int            `json:"branches"`
	Statuses map[string]int `json:"statuses"`
}

// newAccountItem arma una cuenta para la lista.
func (server *Server) newAccountItem(account *admin.AccountSummary, now time.Time) accountItem {
	item := accountItem{
		ID:        account.ID,
		Name:      account.Name,
		Email:     account.Email,
		Status:    account.Status,
		CreatedAt: instant(account.CreatedAt),
		Branches:  len(account.Branches),
		Statuses:  map[string]int{},
	}
	for index := range account.Branches {
		status, _ := branchStatus(account, &account.Branches[index], now, server.options.StaleAfter)
		item.Statuses[status]++
	}
	return item
}

// listAccounts devuelve todas las cuentas con sus sucursales.
func (call *call) listAccounts() ([]admin.AccountSummary, bool) {
	accounts, err := call.admin().List(call.ctx)
	if err != nil {
		call.unexpected(err)
		return nil, false
	}
	return accounts, true
}

// overviewView es la pantalla de inicio: los números de las tarjetas.
type overviewView struct {
	// Branches cuenta las sucursales por estado, y Total todas.
	Branches            map[string]int `json:"branches"`
	Total               int            `json:"total"`
	Accounts            int            `json:"accounts"`
	OpenAlerts          int            `json:"open_alerts"`
	QuarantinedRecords  int64          `json:"quarantined_records"`
	PendingReplacements int64          `json:"pending_replacements"`
	GeneratedAt         string         `json:"generated_at"`
}

// handleOverview arma la pantalla de inicio.
func (server *Server) handleOverview(call *call) {
	accounts, ok := call.listAccounts()
	if !ok {
		return
	}
	result := overviewView{
		Branches: map[string]int{StatusUpToDate: 0, StatusNoContact: 0, StatusWaiting: 0, StatusTrouble: 0, StatusSuspended: 0},
		Accounts: len(accounts),
	}
	for accountIndex := range accounts {
		account := &accounts[accountIndex]
		for branchIndex := range account.Branches {
			branch := &account.Branches[branchIndex]
			status, _ := branchStatus(account, branch, call.now, server.options.StaleAfter)
			result.Branches[status]++
			result.Total++
			result.PendingReplacements += branch.PendingReplacements
			if branch.Link != nil {
				result.QuarantinedRecords += branch.Link.Data.QuarantinedRecords
			}
		}
	}
	open, err := call.admin().FindAlerts(call.ctx, admin.AlertFilter{Limit: 100000})
	if err != nil {
		call.unexpected(err)
		return
	}
	var panelOpen int
	if err := server.options.Pool.QueryRow(call.ctx,
		"SELECT count(*) FROM panel.alerts WHERE attended_at IS NULL").Scan(&panelOpen); err != nil {
		call.unexpected(err)
		return
	}
	result.OpenAlerts = len(open) + panelOpen
	result.GeneratedAt = instant(call.now)
	call.done("view.overview", "", "", nil, result)
}

// handleAccounts lista las cuentas. «q» busca en el nombre y el correo de la cuenta, y en el
// nombre y el license_id de sus sucursales.
func (server *Server) handleAccounts(call *call) {
	accounts, ok := call.listAccounts()
	if !ok {
		return
	}
	search := strings.ToLower(strings.TrimSpace(call.request.URL.Query().Get("q")))
	list := []accountItem{}
	for index := range accounts {
		account := &accounts[index]
		if search != "" && !accountMatches(account, search) {
			continue
		}
		list = append(list, server.newAccountItem(account, call.now))
	}
	call.done("view.accounts", "", "", map[string]any{"q": search, "shown": len(list)}, map[string]any{"accounts": list})
}

// accountMatches dice si una cuenta tiene el texto buscado (ya en minúsculas).
func accountMatches(account *admin.AccountSummary, search string) bool {
	if strings.Contains(strings.ToLower(account.Name), search) || strings.Contains(strings.ToLower(account.Email), search) {
		return true
	}
	for _, branch := range account.Branches {
		if strings.Contains(strings.ToLower(branch.Name), search) || strings.Contains(branch.LicenseID, search) {
			return true
		}
	}
	return false
}

// handleCreateAccount crea una cuenta.
func (server *Server) handleCreateAccount(call *call) {
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if !call.readJSON(&body) {
		return
	}
	created, err := call.admin().CreateAccount(call.ctx, body.Name, body.Email)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.done("account.create", created.ID, "", map[string]any{"name": created.Name}, map[string]any{
		"id": created.ID, "name": created.Name, "email": created.Email,
	})
}

// accountView es el detalle de una cuenta, con sus sucursales.
type accountView struct {
	accountItem
	BranchList []branchItem `json:"branch_list"`
}

// loadAccount carga una cuenta por el identificador de la ruta. Si no existe responde 404 y
// devuelve nil.
func (call *call) loadAccount() *admin.AccountSummary {
	accountID := call.request.PathValue("id")
	if !cloudcontract.IsUUID(accountID) {
		call.fail(http.StatusNotFound, "not_found", "Esa cuenta no existe.")
		return nil
	}
	account, err := call.admin().AccountSummary(call.ctx, accountID)
	if err != nil {
		call.unexpected(err)
		return nil
	}
	if account == nil {
		call.fail(http.StatusNotFound, "not_found", "Esa cuenta no existe.")
		return nil
	}
	return account
}

// newAccountView arma el detalle de una cuenta.
func (server *Server) newAccountView(account *admin.AccountSummary, now time.Time) accountView {
	result := accountView{accountItem: server.newAccountItem(account, now), BranchList: []branchItem{}}
	for index := range account.Branches {
		result.BranchList = append(result.BranchList, server.newBranchItem(account, &account.Branches[index], now))
	}
	return result
}

// handleAccount muestra una cuenta con sus sucursales.
func (server *Server) handleAccount(call *call) {
	account := call.loadAccount()
	if account == nil {
		return
	}
	call.done("view.account", account.ID, "", nil, server.newAccountView(account, call.now))
}

// handleSuspendAccount suspende una cuenta. Es una acción peligrosa: pide escribir su nombre.
func (server *Server) handleSuspendAccount(call *call) {
	server.setAccountStatus(call, true)
}

// handleReactivateAccount reactiva una cuenta suspendida.
func (server *Server) handleReactivateAccount(call *call) {
	server.setAccountStatus(call, false)
}

// setAccountStatus suspende o reactiva una cuenta.
func (server *Server) setAccountStatus(call *call, suspend bool) {
	var body struct {
		ConfirmName string `json:"confirm_name"`
	}
	if !call.readJSON(&body) {
		return
	}
	account := call.loadAccount()
	if account == nil {
		return
	}
	if suspend && !call.confirmed(body.ConfirmName, account.Name, "la cuenta") {
		return
	}
	changed, _, err := call.admin().SetAccountStatus(call.ctx, account.ID, suspend)
	if err != nil {
		call.unexpected(err)
		return
	}
	updated, err := call.admin().AccountSummary(call.ctx, account.ID)
	if err != nil || updated == nil {
		call.unexpected(errors.Join(err, errors.New("la cuenta desapareció")))
		return
	}
	action := "account.reactivate"
	if suspend {
		action = "account.suspend"
	}
	call.done(action, account.ID, "", map[string]any{"changed": changed}, server.newAccountView(updated, call.now))
}

// handleBranches lista todas las sucursales con su estado. «status» deja solo las de un estado.
func (server *Server) handleBranches(call *call) {
	accounts, ok := call.listAccounts()
	if !ok {
		return
	}
	wanted := call.request.URL.Query().Get("status")
	list := []branchItem{}
	for accountIndex := range accounts {
		account := &accounts[accountIndex]
		for branchIndex := range account.Branches {
			item := server.newBranchItem(account, &account.Branches[branchIndex], call.now)
			if wanted != "" && item.Status != wanted {
				continue
			}
			list = append(list, item)
		}
	}
	call.done("view.branches", "", "", map[string]any{"status": wanted, "shown": len(list)}, map[string]any{"branches": list})
}

// handleCreateBranch crea una sucursal con su nombre y el license_id de su licencia.
func (server *Server) handleCreateBranch(call *call) {
	var body struct {
		AccountID string `json:"account_id"`
		Name      string `json:"name"`
		LicenseID string `json:"license_id"`
	}
	if !call.readJSON(&body) {
		return
	}
	created, err := call.admin().CreateBranch(call.ctx, body.AccountID, body.Name, body.LicenseID)
	if err != nil {
		call.unexpected(err)
		return
	}
	account, branch, err := call.admin().BranchWithAccount(call.ctx, created.ID)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.done("branch.create", account.ID, branch.ID, map[string]any{"name": branch.Name, "license_id": branch.LicenseID},
		server.newBranchItem(account, branch, call.now))
}

// linkView es la instalación vinculada a una sucursal.
type linkView struct {
	ID            string  `json:"id"`
	ServerID      string  `json:"server_id"`
	AppVersion    string  `json:"app_version"`
	LinkedAt      string  `json:"linked_at"`
	LastContactAt *string `json:"last_contact_at"`
	// LastBatchAt es el último lote recibido, de cualquiera de los dos flujos.
	LastBatchAt *string `json:"last_batch_at"`
	SkewSeconds *int64  `json:"skew_seconds"`
}

// recordView es el conteo de un tipo de registro (lo mismo que «admin registros»).
type recordView struct {
	Type        string `json:"type"`
	Known       bool   `json:"known"`
	Legacy      bool   `json:"legacy"`
	Total       int64  `json:"total"`
	Deleted     int64  `json:"deleted"`
	Missing     int64  `json:"missing"`
	LastUpdated string `json:"last_updated"`
}

// legacyLotView es un lote del historial del sistema anterior.
type legacyLotView struct {
	ID             string  `json:"id"`
	FirstSeenAt    string  `json:"first_seen_at"`
	CompletedAt    *string `json:"completed_at"`
	ReplacedAt     *string `json:"replaced_at"`
	ReplacedReason string  `json:"replaced_reason"`
	Rows           int64   `json:"rows"`
	Current        bool    `json:"current"`
}

// quarantineView es la cuarentena de una sucursal (lo mismo que «admin cuarentena»).
type quarantineView struct {
	// Total son todos los registros en cuarentena sin resolver; Rows, los más recientes.
	Total int64               `json:"total"`
	Rows  []quarantineRowView `json:"rows"`
	Shown int                 `json:"shown"`
}

// quarantineRowView es un registro en cuarentena.
type quarantineRowView struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	RecordID   string `json:"record_id"`
	Version    int64  `json:"version"`
	Problem    string `json:"problem"`
	Column     string `json:"column"`
	Message    string `json:"message"`
	BatchID    string `json:"batch_id"`
	ReceivedAt string `json:"received_at"`
}

// replacementView es una solicitud de reemplazo abierta.
type replacementView struct {
	ID                string  `json:"id"`
	ServerID          string  `json:"server_id"`
	AppVersion        string  `json:"app_version"`
	Status            string  `json:"status"`
	RequestedAt       string  `json:"requested_at"`
	LastRequestedAt   string  `json:"last_requested_at"`
	Requests          int     `json:"requests"`
	ApprovalExpiresAt *string `json:"approval_expires_at"`
	// LicenseRevision, ActivationID e IP son de la última petición (D-141); null en las
	// solicitudes anteriores a la migración 0004, y el panel muestra «sin dato».
	LicenseRevision *int64  `json:"license_revision"`
	ActivationID    *string `json:"activation_id"`
	IP              *string `json:"ip"`
}

// branchDetail es el detalle de una sucursal.
type branchDetail struct {
	branchItem
	AccountStatus string            `json:"account_status"`
	Cloud         *wire.Cloud       `json:"cloud"`
	Link          *linkView         `json:"link"`
	Data          *wire.Data        `json:"data"`
	Records       []recordView      `json:"records"`
	LegacyLots    []legacyLotView   `json:"legacy_lots"`
	Quarantine    quarantineView    `json:"quarantine"`
	Replacements  []replacementView `json:"replacements"`
	// LinkCodeHours es cuánto dura una clave de conexión, para decirlo antes de generarla.
	LinkCodeHours int `json:"link_code_hours"`
	// ReplacementApprovalDays es cuánto vale la aprobación de un reemplazo.
	ReplacementApprovalDays int `json:"replacement_approval_days"`
}

// quarantineShown es cuántos registros en cuarentena trae el detalle de una sucursal.
const quarantineShown = 50

// loadBranch carga una sucursal por el identificador de la ruta. Si no existe responde 404.
func (call *call) loadBranch() (*admin.AccountSummary, *admin.BranchSummary) {
	branchID := call.request.PathValue("id")
	if !cloudcontract.IsUUID(branchID) {
		call.fail(http.StatusNotFound, "not_found", "Esa sucursal no existe.")
		return nil, nil
	}
	account, branch, err := call.admin().BranchWithAccount(call.ctx, branchID)
	var userProblem *admin.UserError
	if errors.As(err, &userProblem) {
		call.fail(http.StatusNotFound, "not_found", "Esa sucursal no existe.")
		return nil, nil
	}
	if err != nil {
		call.unexpected(err)
		return nil, nil
	}
	return account, branch
}

// handleBranch muestra el detalle de una sucursal.
func (server *Server) handleBranch(call *call) {
	account, branch := call.loadBranch()
	if branch == nil {
		return
	}
	detail, ok := server.branchDetail(call, account, branch)
	if !ok {
		return
	}
	call.done("view.branch", account.ID, branch.ID, nil, detail)
}

// branchDetail arma el detalle de una sucursal: su estado, la instalación vinculada, lo
// recibido, la cuarentena y las solicitudes de reemplazo.
func (server *Server) branchDetail(call *call, account *admin.AccountSummary, branch *admin.BranchSummary) (*branchDetail, bool) {
	service := call.admin()
	result := &branchDetail{
		branchItem:              server.newBranchItem(account, branch, call.now),
		AccountStatus:           account.Status,
		Records:                 []recordView{},
		LegacyLots:              []legacyLotView{},
		Replacements:            []replacementView{},
		Quarantine:              quarantineView{Rows: []quarantineRowView{}},
		LinkCodeHours:           int(server.options.LinkCodeTTL / time.Hour),
		ReplacementApprovalDays: int(server.options.ReplacementApprovalTTL / (24 * time.Hour)),
	}
	if branch.Link != nil {
		cloud := branch.Link.Cloud
		data := branch.Link.Data
		result.Cloud = &cloud
		result.Data = &data
		lastBatch := data.Streams.Live.LastBatchAt
		if history := data.Streams.History.LastBatchAt; history != nil && (lastBatch == nil || *history > *lastBatch) {
			lastBatch = history
		}
		result.Link = &linkView{
			ID:            branch.Link.ID,
			ServerID:      branch.Link.ServerID,
			AppVersion:    branch.Link.AppVersion,
			LinkedAt:      instant(branch.Link.LinkedAt),
			LastContactAt: optionalInstant(branch.Link.LastContactAt),
			LastBatchAt:   lastBatch,
			SkewSeconds:   branch.Link.SkewSeconds,
		}
	}

	_, counts, lots, err := service.Records(call.ctx, branch.ID, "")
	if err != nil {
		call.unexpected(err)
		return nil, false
	}
	for _, count := range counts {
		result.Records = append(result.Records, recordView{
			Type: count.Type, Known: count.Known, Legacy: admin.IsLegacyType(count.Type), Total: count.Total,
			Deleted: count.Deleted, Missing: count.Missing, LastUpdated: instant(count.LastUpdated),
		})
	}
	for _, lot := range lots {
		result.LegacyLots = append(result.LegacyLots, legacyLotView{
			ID: lot.ID, FirstSeenAt: instant(lot.FirstSeenAt), CompletedAt: optionalInstant(lot.CompletedAt),
			ReplacedAt: optionalInstant(lot.ReplacedAt), ReplacedReason: lot.ReplacedReason, Rows: lot.Rows,
			Current: lot.Current(),
		})
	}

	_, quarantined, total, err := service.Quarantine(call.ctx, branch.ID, quarantineShown)
	if err != nil {
		call.unexpected(err)
		return nil, false
	}
	result.Quarantine.Total = total
	for _, row := range quarantined {
		result.Quarantine.Rows = append(result.Quarantine.Rows, quarantineRowView{
			ID: row.ID, Type: row.Type, RecordID: row.RecordID, Version: row.Version, Problem: row.Problem,
			Column: row.Column, Message: row.Message, BatchID: row.BatchID, ReceivedAt: instant(row.ReceivedAt),
		})
	}
	result.Quarantine.Shown = len(result.Quarantine.Rows)

	replacements, err := service.Replacements(call.ctx, branch.ID)
	if err != nil {
		call.unexpected(err)
		return nil, false
	}
	for _, item := range replacements {
		result.Replacements = append(result.Replacements, replacementView{
			ID: item.ID, ServerID: item.ServerID, AppVersion: item.AppVersion, Status: item.Status,
			RequestedAt: instant(item.RequestedAt), LastRequestedAt: instant(item.LastRequestedAt), Requests: item.Requests,
			ApprovalExpiresAt: optionalInstant(item.ApprovalExpiresAt),
			LicenseRevision:   item.LicenseRevision, ActivationID: item.ActivationID, IP: item.IP,
		})
	}
	return result, true
}

// respondBranch responde el detalle actualizado de una sucursal después de una acción, y la
// escribe en la bitácora.
func (server *Server) respondBranch(call *call, branchID string, action string, detail map[string]any, extra map[string]any) {
	account, branch, err := call.admin().BranchWithAccount(call.ctx, branchID)
	if err != nil {
		call.unexpected(err)
		return
	}
	result, ok := server.branchDetail(call, account, branch)
	if !ok {
		return
	}
	if extra == nil {
		call.done(action, account.ID, branch.ID, detail, result)
		return
	}
	extra["branch"] = result
	call.done(action, account.ID, branch.ID, detail, extra)
}

// handleBranchLicense cambia el license_id de una sucursal. Si la sucursal tiene una
// instalación vinculada es una acción peligrosa: pide escribir su nombre.
func (server *Server) handleBranchLicense(call *call) {
	var body struct {
		LicenseID   string `json:"license_id"`
		ConfirmName string `json:"confirm_name"`
	}
	if !call.readJSON(&body) {
		return
	}
	_, branch := call.loadBranch()
	if branch == nil {
		return
	}
	if branch.Link != nil && !call.confirmed(body.ConfirmName, branch.Name, "la sucursal") {
		return
	}
	previous, linked, err := call.admin().SetBranchLicense(call.ctx, branch.ID, body.LicenseID)
	if err != nil {
		call.unexpected(err)
		return
	}
	server.respondBranch(call, branch.ID, "branch.set_license",
		map[string]any{"previous": previous, "license_id": strings.ToLower(strings.TrimSpace(body.LicenseID)), "linked": linked}, nil)
}

// handleLinkCode genera una clave de conexión. Se muestra una sola vez: la nube guarda solo su
// SHA-256, y la bitácora nunca la lleva.
func (server *Server) handleLinkCode(call *call) {
	account, branch := call.loadBranch()
	if branch == nil {
		return
	}
	code, err := call.admin().GenerateLinkCode(call.ctx, branch.ID)
	if err != nil {
		call.unexpected(err)
		return
	}
	call.done("branch.link_code", account.ID, branch.ID, map[string]any{"expires_at": instant(code.ExpiresAt)}, map[string]any{
		"code":         code.Code,
		"expires_at":   instant(code.ExpiresAt),
		"branch_name":  code.BranchName,
		"account_name": code.AccountName,
		"timezone":     code.Timezone,
	})
}

// handleUnlink desvincula la instalación de una sucursal y apaga su conexión automática
// (D-129). Es una acción peligrosa: pide escribir su nombre.
func (server *Server) handleUnlink(call *call) {
	var body struct {
		ConfirmName string `json:"confirm_name"`
	}
	if !call.readJSON(&body) {
		return
	}
	_, branch := call.loadBranch()
	if branch == nil {
		return
	}
	if !call.confirmed(body.ConfirmName, branch.Name, "la sucursal") {
		return
	}
	serverID, err := call.admin().Unlink(call.ctx, branch.ID, cloudcontract.UnlinkByAdmin)
	if err != nil {
		call.unexpected(err)
		return
	}
	server.respondBranch(call, branch.ID, "branch.unlink", map[string]any{"server_id": serverID, "auto_link_disabled": true}, nil)
}

// handleAutoLink enciende o apaga la conexión automática de una sucursal.
func (server *Server) handleAutoLink(call *call) {
	var body struct {
		Enabled *bool `json:"enabled"`
	}
	if !call.readJSON(&body) {
		return
	}
	if body.Enabled == nil {
		call.fail(http.StatusBadRequest, "invalid_request", "Falta «enabled»: true para encenderla, false para apagarla.")
		return
	}
	_, branch := call.loadBranch()
	if branch == nil {
		return
	}
	changed, err := call.admin().SetAutoLink(call.ctx, branch.ID, *body.Enabled)
	if err != nil {
		call.unexpected(err)
		return
	}
	server.respondBranch(call, branch.ID, "branch.set_auto_link", map[string]any{"enabled": *body.Enabled, "changed": changed}, nil)
}

// handleApproveReplacement aprueba una solicitud de reemplazo de computadora. Es una acción
// peligrosa: pide escribir el nombre de la sucursal.
func (server *Server) handleApproveReplacement(call *call) {
	server.decideReplacement(call, true)
}

// handleRejectReplacement rechaza una solicitud de reemplazo de computadora.
func (server *Server) handleRejectReplacement(call *call) {
	server.decideReplacement(call, false)
}

// decideReplacement aprueba o rechaza una solicitud de reemplazo.
func (server *Server) decideReplacement(call *call, approve bool) {
	var body struct {
		ConfirmName string `json:"confirm_name"`
	}
	if !call.readJSON(&body) {
		return
	}
	_, branch := call.loadBranch()
	if branch == nil {
		return
	}
	replacementID := call.request.PathValue("replacement")
	if !cloudcontract.IsUUID(replacementID) {
		call.fail(http.StatusNotFound, "not_found", "Esa solicitud de reemplazo no existe.")
		return
	}
	if approve && !call.confirmed(body.ConfirmName, branch.Name, "la sucursal") {
		return
	}
	decision, err := call.admin().DecideReplacement(call.ctx, branch.ID, replacementID, approve)
	if err != nil {
		call.unexpected(err)
		return
	}
	action := "link_replacement.reject"
	detail := map[string]any{"replacement_id": decision.ID, "server_id": decision.ServerID}
	if approve {
		action = "link_replacement.approve"
		detail["approval_expires_at"] = optionalInstant(decision.ApprovalExpiresAt)
	}
	server.respondBranch(call, branch.ID, action, detail, nil)
}

// alertView es una alerta, de la nube (ops.alerts) o del panel (panel.alerts).
type alertView struct {
	ID string `json:"id"`
	// Source es «cloud» o «panel».
	Source      string `json:"source"`
	Type        string `json:"type"`
	Description string `json:"description"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	BranchID    string `json:"branch_id"`
	BranchName  string `json:"branch_name"`
	// Timezone es la zona horaria del restaurante, o vacío.
	Timezone    string          `json:"timezone"`
	Occurrences int             `json:"occurrences"`
	FirstSeenAt string          `json:"first_seen_at"`
	LastSeenAt  string          `json:"last_seen_at"`
	AttendedAt  *string         `json:"attended_at"`
	Detail      json.RawMessage `json:"detail"`
	// lastSeen sirve para ordenar.
	lastSeen time.Time
}

// handleAlerts lista las alertas, de la más reciente a la más antigua. Filtros: «all=1» incluye
// las atendidas, «type» un tipo y «branch» una sucursal.
func (server *Server) handleAlerts(call *call) {
	query := call.request.URL.Query()
	all := query.Get("all") == "1"
	alertType := query.Get("type")
	branchID := query.Get("branch")
	limit := 200
	if text := query.Get("limit"); text != "" {
		if number, err := strconv.Atoi(text); err == nil && number >= 1 && number <= 1000 {
			limit = number
		}
	}
	if branchID != "" && !cloudcontract.IsUUID(branchID) {
		call.fail(http.StatusBadRequest, "invalid_request", "«branch» debe ser el identificador de una sucursal.")
		return
	}

	list := []alertView{}
	panelOnly := alertType == alerts.TypePanelAccessFailed || alertType == alerts.TypePanelAccessLocked
	if !panelOnly {
		found, err := call.admin().FindAlerts(call.ctx, admin.AlertFilter{All: all, Type: alertType, BranchID: branchID, Limit: limit})
		var userProblem *admin.UserError
		if errors.As(err, &userProblem) {
			call.fail(http.StatusNotFound, "not_found", "Esa sucursal no existe.")
			return
		}
		if err != nil {
			call.unexpected(err)
			return
		}
		for _, row := range found {
			list = append(list, alertView{
				ID: row.ID, Source: "cloud", Type: row.Type, Description: alerts.Describe(row.Type), AccountID: row.AccountID,
				AccountName: row.AccountName, BranchID: row.BranchID, BranchName: row.BranchName, Timezone: row.Timezone,
				Occurrences: row.Occurrences, FirstSeenAt: instant(row.FirstSeenAt), LastSeenAt: instant(row.LastSeenAt),
				AttendedAt: optionalInstant(row.AttendedAt), Detail: row.Detail, lastSeen: row.LastSeenAt,
			})
		}
	}
	if branchID == "" && (alertType == "" || panelOnly) {
		panelAlerts, err := server.panelAlerts(call, all, alertType, limit)
		if err != nil {
			call.unexpected(err)
			return
		}
		list = append(list, panelAlerts...)
	}
	sort.SliceStable(list, func(left, right int) bool {
		if !list[left].lastSeen.Equal(list[right].lastSeen) {
			return list[left].lastSeen.After(list[right].lastSeen)
		}
		return list[left].ID > list[right].ID
	})
	if len(list) > limit {
		list = list[:limit]
	}
	types := []map[string]string{}
	for _, known := range alerts.Types() {
		types = append(types, map[string]string{"type": known, "description": alerts.Describe(known)})
	}
	call.done("view.alerts", "", branchID, map[string]any{"all": all, "type": alertType, "shown": len(list)},
		map[string]any{"alerts": list, "types": types})
}

// panelAlerts lee las alertas del panel (D-121).
func (server *Server) panelAlerts(call *call, all bool, alertType string, limit int) ([]alertView, error) {
	rows, err := server.options.Pool.Query(call.ctx, `
		SELECT id::text, type, occurrences, first_seen_at, last_seen_at, attended_at, detail
		FROM panel.alerts
		WHERE ($1 OR attended_at IS NULL) AND ($2 = '' OR type = $2)
		ORDER BY last_seen_at DESC, id DESC
		LIMIT $3`, all, alertType, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []alertView
	for rows.Next() {
		var item alertView
		var first, last time.Time
		var attended *time.Time
		var detail []byte
		if err := rows.Scan(&item.ID, &item.Type, &item.Occurrences, &first, &last, &attended, &detail); err != nil {
			return nil, err
		}
		item.Source = "panel"
		item.Description = alerts.Describe(item.Type)
		item.FirstSeenAt = instant(first)
		item.LastSeenAt = instant(last)
		item.AttendedAt = optionalInstant(attended)
		item.Detail = detail
		item.lastSeen = last
		list = append(list, item)
	}
	return list, rows.Err()
}

// handleAttendAlert marca una alerta como atendida (lo mismo que la terminal). Sirve para las
// de la nube y las del panel.
func (server *Server) handleAttendAlert(call *call) {
	alertID := call.request.PathValue("id")
	if !cloudcontract.IsUUID(alertID) {
		call.fail(http.StatusNotFound, "not_found", "Esa alerta no existe.")
		return
	}
	// Primero en las del panel.
	var attended *time.Time
	err := server.options.Pool.QueryRow(call.ctx, `
		UPDATE panel.alerts SET attended_at = coalesce(attended_at, $2)
		WHERE id = $1
		RETURNING attended_at`, alertID, call.now).Scan(&attended)
	if err == nil {
		changed := attended != nil && attended.Equal(call.now)
		call.done("alert.attend", "", "", map[string]any{"alert_id": alertID, "source": "panel", "changed": changed},
			map[string]any{"attended": true, "changed": changed})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		call.unexpected(err)
		return
	}
	alert, changed, err := call.admin().AttendAlert(call.ctx, alertID)
	var userProblem *admin.UserError
	if errors.As(err, &userProblem) {
		call.fail(http.StatusNotFound, "not_found", "Esa alerta no existe.")
		return
	}
	if err != nil {
		call.unexpected(err)
		return
	}
	call.done("alert.attend", alert.AccountID, alert.BranchID,
		map[string]any{"alert_id": alertID, "source": "cloud", "type": alert.Type, "changed": changed},
		map[string]any{"attended": true, "changed": changed})
}
