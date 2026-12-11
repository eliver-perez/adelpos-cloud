package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	cloudcontract "adelpos.example/cloud-contract"

	"github.com/eliver-perez/adelpos-cloud/internal/admin"
	"github.com/eliver-perez/adelpos-cloud/internal/alerts"
	"github.com/eliver-perez/adelpos-cloud/internal/audit"
	"github.com/eliver-perez/adelpos-cloud/internal/config"
	"github.com/eliver-perez/adelpos-cloud/internal/db"
	"github.com/eliver-perez/adelpos-cloud/internal/state"
)

// adminUsage es la ayuda de los comandos de administración.
const adminUsage = `adelcloud admin: administración de ADEL POS Cloud. Cada comando queda en la bitácora.

Cuentas y sucursales:
  adelcloud admin cuenta-crear      --nombre "Restaurante X" --correo dueno@ejemplo.com
  adelcloud admin cuenta-suspender  --cuenta <id>
  adelcloud admin cuenta-reactivar  --cuenta <id>
  adelcloud admin sucursal-crear    --cuenta <id> --nombre "Centro" --licencia <license_id>
  adelcloud admin sucursal-licencia --sucursal <id> --licencia <license_id>

Vinculación:
  adelcloud admin clave-generar     --sucursal <id>      Genera una clave de conexión. Se muestra una sola vez.
  adelcloud admin desvincular       --sucursal <id>      Cierra la vinculación y apaga la conexión automática.
  adelcloud admin sucursal-auto     --sucursal <id> --estado encendida|apagada
                                                         Enciende o apaga la conexión automática de la sucursal.

Consultas:
  adelcloud admin listar                                 Cuentas, sucursales, vinculaciones y su estado.
  adelcloud admin alertas           [--todas] [--atender <id>] [--limite 50]
  adelcloud admin cuarentena        --sucursal <id> [--limite 50]
  adelcloud admin registros         --sucursal <id> [--tipo <tipo>]
                                                         Registros por tipo y lotes del historial anterior, con su estado.

Usuario del panel de administración (cloud-admin):
  adelcloud admin panel-usuario-crear --correo admin@ejemplo.com
                                                         Crea el único usuario del panel. Pide la contraseña sin mostrarla.
  adelcloud admin panel-contrasena                       Cambia su contraseña sin la anterior. Cierra sus sesiones.
  adelcloud admin panel-2fa-restablecer                  Borra su segundo factor, códigos de respaldo, sesiones y
                                                         dispositivos recordados. Al entrar lo activa otra vez.

Las horas se muestran en la zona horaria de cada sucursal (la de su último «establishment»).
Si la sucursal todavía no la envía, se muestran en UTC y se indica.
`

// defaultListLimit es cuántos renglones muestran las consultas si no se indica --limite.
const defaultListLimit = 50

// adminCommand es un comando de administración: lee sus opciones y hace su trabajo.
type adminCommand func(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error

// adminCommands son los comandos de administración, por nombre.
var adminCommands = map[string]adminCommand{
	"cuenta-crear":      accountCreate,
	"cuenta-suspender":  accountSuspend,
	"cuenta-reactivar":  accountReactivate,
	"sucursal-crear":    branchCreate,
	"sucursal-licencia": branchLicense,
	"clave-generar":     linkCodeGenerate,
	"desvincular":       unlink,
	"sucursal-auto":     branchAutoLink,
	"listar":            list,
	"alertas":           alertsCommand,
	"cuarentena":        quarantine,
	"registros":         records,
}

// runAdmin ejecuta un comando de administración con el usuario dueño de la base.
func runAdmin(ctx context.Context, environment Environment, settings *config.Config, arguments []string) error {
	name, rest := arguments[0], arguments[1:]
	if panelCommand, found := panelUserCommands[name]; found {
		return runPanelUserCommand(ctx, environment, settings, panelCommand, rest)
	}
	command, found := adminCommands[name]
	if !found {
		return &usageError{message: fmt.Sprintf("El comando de administración «%s» no existe.\n\n%s", name, adminUsage)}
	}
	if err := settings.RequireOwner(); err != nil {
		return err
	}
	pool, err := db.Open(ctx, settings.DatabaseOwnerURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	service := &admin.Admin{
		Pool:        pool,
		Clock:       environment.Clock,
		Actor:       audit.AdminActor(environment.Username),
		LinkCodeTTL: settings.LinkCodeTTL,
	}
	// Las llaves de licencias solo hacen falta para mostrar el estado de «cloud» en «listar».
	// Si no están configuradas, ese dato sale como «licencia no disponible» y lo demás funciona.
	if name == "listar" && settings.LicenseKeysFile != "" {
		keys, err := settings.LoadKeys()
		if err != nil {
			return err
		}
		service.Trust = state.Trust{Environment: settings.Environment, Keys: keys}
	}
	return command(ctx, service, environment.Stdout, rest)
}

// options junta las opciones de un comando de administración.
type options struct {
	set *flag.FlagSet
}

// newOptions prepara las opciones de un comando.
func newOptions(command string) *options {
	set := flag.NewFlagSet(command, flag.ContinueOnError)
	// Los mensajes de error los escribe parse, en español.
	set.SetOutput(io.Discard)
	return &options{set: set}
}

// parse lee los argumentos. Devuelve un error de uso, en español, si alguno no corresponde.
func (current *options) parse(arguments []string) error {
	err := current.set.Parse(arguments)
	command := current.set.Name()
	const hint = "\nPara ver cómo se usa: adelcloud admin ayuda"
	switch {
	case err == nil:
	case errors.Is(err, flag.ErrHelp):
		return &usageError{message: adminUsage}
	case strings.HasPrefix(err.Error(), "flag provided but not defined: "):
		option := strings.TrimPrefix(err.Error(), "flag provided but not defined: ")
		return &usageError{message: fmt.Sprintf("«%s» no tiene la opción %s.%s", command, option, hint)}
	case strings.HasPrefix(err.Error(), "flag needs an argument: "):
		option := strings.TrimPrefix(err.Error(), "flag needs an argument: ")
		return &usageError{message: fmt.Sprintf("A la opción %s de «%s» le falta su valor.%s", option, command, hint)}
	default:
		return &usageError{message: fmt.Sprintf("Las opciones de «%s» no son válidas: %v.%s", command, err, hint)}
	}
	if extra := current.set.Args(); len(extra) > 0 {
		return &usageError{message: fmt.Sprintf("«%s» no entiende «%s». Los nombres con espacios van entre comillas.%s", command, extra[0], hint)}
	}
	return nil
}

// require comprueba que una opción obligatoria venga con valor.
func (current *options) require(name string, value string) error {
	if strings.TrimSpace(value) == "" {
		return &usageError{message: fmt.Sprintf("A «%s» le falta la opción --%s.\nPara ver cómo se usa: adelcloud admin ayuda", current.set.Name(), name)}
	}
	return nil
}

// accountCreate crea una cuenta.
func accountCreate(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("cuenta-crear")
	name := flags.set.String("nombre", "", "nombre de la cuenta")
	email := flags.set.String("correo", "", "correo del dueño")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := errors.Join(flags.require("nombre", *name), flags.require("correo", *email)); err != nil {
		return firstUsage(err)
	}
	account, err := service.CreateAccount(ctx, *name, *email)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Cuenta creada.")
	fmt.Fprintf(out, "  Nombre:         %s\n", account.Name)
	fmt.Fprintf(out, "  Correo:         %s\n", account.Email)
	fmt.Fprintf(out, "  Identificador:  %s\n", account.ID)
	fmt.Fprintf(out, "\nSiguiente paso: adelcloud admin sucursal-crear --cuenta %s --nombre \"…\" --licencia <license_id>\n", account.ID)
	return nil
}

// firstUsage devuelve el primer error de uso de un grupo de errores.
func firstUsage(err error) error {
	var problem *usageError
	if errors.As(err, &problem) {
		return problem
	}
	return err
}

// accountSuspend suspende una cuenta.
func accountSuspend(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	return accountStatus(ctx, service, out, arguments, "cuenta-suspender", true)
}

// accountReactivate reactiva una cuenta suspendida.
func accountReactivate(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	return accountStatus(ctx, service, out, arguments, "cuenta-reactivar", false)
}

// accountStatus suspende o reactiva una cuenta.
func accountStatus(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string, command string, suspend bool) error {
	flags := newOptions(command)
	accountID := flags.set.String("cuenta", "", "identificador de la cuenta")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("cuenta", *accountID); err != nil {
		return err
	}
	changed, name, err := service.SetAccountStatus(ctx, *accountID, suspend)
	if err != nil {
		return err
	}
	switch {
	case suspend && changed:
		fmt.Fprintf(out, "Cuenta «%s» suspendida.\n", name)
		fmt.Fprintln(out, "Sus puntos de venta reciben «account_suspended» y guardan sus envíos: no se pierde nada.")
		fmt.Fprintln(out, "Al reactivarla, siguen donde iban.")
	case suspend:
		fmt.Fprintf(out, "La cuenta «%s» ya estaba suspendida. No se cambió nada.\n", name)
	case changed:
		fmt.Fprintf(out, "Cuenta «%s» reactivada. Sus puntos de venta vuelven a enviar en su siguiente intento.\n", name)
	default:
		fmt.Fprintf(out, "La cuenta «%s» ya estaba activa. No se cambió nada.\n", name)
	}
	return nil
}

// branchCreate crea una sucursal en una cuenta.
func branchCreate(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("sucursal-crear")
	accountID := flags.set.String("cuenta", "", "identificador de la cuenta")
	name := flags.set.String("nombre", "", "nombre de la sucursal")
	licenseID := flags.set.String("licencia", "", "license_id de la licencia de AD-EL POS")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	err := errors.Join(flags.require("cuenta", *accountID), flags.require("nombre", *name), flags.require("licencia", *licenseID))
	if err != nil {
		return firstUsage(err)
	}
	branch, err := service.CreateBranch(ctx, *accountID, *name, *licenseID)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Sucursal creada.")
	fmt.Fprintf(out, "  Nombre:                 %s\n", branch.Name)
	fmt.Fprintf(out, "  Identificador:          %s\n", branch.ID)
	fmt.Fprintf(out, "  Licencia (license_id):  %s\n", branch.LicenseID)
	fmt.Fprintln(out, "Solo una instalación de AD-EL POS con esa licencia podrá vincularse a esta sucursal.")
	fmt.Fprintf(out, "\nSiguiente paso: adelcloud admin clave-generar --sucursal %s\n", branch.ID)
	return nil
}

// branchLicense cambia la licencia registrada en una sucursal.
func branchLicense(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("sucursal-licencia")
	branchID := flags.set.String("sucursal", "", "identificador de la sucursal")
	licenseID := flags.set.String("licencia", "", "license_id nuevo")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := errors.Join(flags.require("sucursal", *branchID), flags.require("licencia", *licenseID)); err != nil {
		return firstUsage(err)
	}
	previous, linked, err := service.SetBranchLicense(ctx, *branchID, *licenseID)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, "Licencia de la sucursal cambiada.")
	fmt.Fprintf(out, "  Antes:  %s\n", previous)
	fmt.Fprintf(out, "  Ahora:  %s\n", strings.ToLower(strings.TrimSpace(*licenseID)))
	if linked {
		fmt.Fprintln(out, "La sucursal tiene una instalación vinculada. Sus envíos quedan en pausa («cloud_inactive»)")
		fmt.Fprintln(out, "hasta que entregue una licencia con el license_id nuevo. No se pierde nada.")
	}
	return nil
}

// linkCodeGenerate genera una clave de conexión y la muestra, por única vez.
func linkCodeGenerate(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("clave-generar")
	branchID := flags.set.String("sucursal", "", "identificador de la sucursal")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("sucursal", *branchID); err != nil {
		return err
	}
	code, err := service.GenerateLinkCode(ctx, *branchID)
	if err != nil {
		return err
	}
	local := zoneOf(code.Timezone)
	fmt.Fprintf(out, "Clave de conexión:  %s\n\n", code.Code)
	fmt.Fprintf(out, "  Sucursal:  %s (%s)\n", code.BranchName, code.AccountName)
	fmt.Fprintf(out, "  Vence:     %s, hora de %s\n", local.format(code.ExpiresAt), local.describe())
	fmt.Fprintln(out, "\nEs de un solo uso. Esta es la única vez que se muestra: la nube no la guarda,")
	fmt.Fprintln(out, "solo su huella. Entrégala al dueño por un medio seguro; se captura en AD-EL POS.")
	return nil
}

// unlink cierra la vinculación de una sucursal, con el motivo «by_admin».
func unlink(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("desvincular")
	branchID := flags.set.String("sucursal", "", "identificador de la sucursal")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("sucursal", *branchID); err != nil {
		return err
	}
	serverID, err := service.Unlink(ctx, *branchID, cloudcontract.UnlinkByAdmin)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Sucursal desvinculada. La instalación %s ya no puede enviar datos.\n", serverID)
	fmt.Fprintln(out, "Lo que ya envió se conserva. Para vincular de nuevo se necesita una clave nueva.")
	fmt.Fprintln(out, "La conexión automática de la sucursal quedó apagada: esa computadora no puede volver a entrar sola.")
	fmt.Fprintf(out, "Para encenderla otra vez: adelcloud admin sucursal-auto --sucursal %s --estado encendida\n",
		strings.ToLower(strings.TrimSpace(*branchID)))
	return nil
}

// branchAutoLink enciende o apaga la conexión automática de una sucursal.
func branchAutoLink(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("sucursal-auto")
	branchID := flags.set.String("sucursal", "", "identificador de la sucursal")
	wanted := flags.set.String("estado", "", "encendida o apagada")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := errors.Join(flags.require("sucursal", *branchID), flags.require("estado", *wanted)); err != nil {
		return firstUsage(err)
	}
	var enabled bool
	switch strings.ToLower(strings.TrimSpace(*wanted)) {
	case "encendida":
		enabled = true
	case "apagada":
		enabled = false
	default:
		return &usageError{message: "La opción --estado de «sucursal-auto» debe ser «encendida» o «apagada».\nPara ver cómo se usa: adelcloud admin ayuda"}
	}
	changed, err := service.SetAutoLink(ctx, *branchID, enabled)
	if err != nil {
		return err
	}
	state := "apagada"
	if enabled {
		state = "encendida"
	}
	if !changed {
		fmt.Fprintf(out, "La conexión automática ya estaba %s. No se cambió nada.\n", state)
		return nil
	}
	fmt.Fprintf(out, "Conexión automática %s.\n", state)
	if enabled {
		fmt.Fprintln(out, "Una computadora con la licencia de la sucursal puede conectarse sin clave (si la sucursal")
		fmt.Fprintln(out, "ya tiene otra vinculada, se pide tu aprobación en el panel).")
	} else {
		fmt.Fprintln(out, "Para conectar una computadora a esta sucursal se necesita una clave de conexión.")
	}
	return nil
}

// list muestra todas las cuentas con sus sucursales y el estado de cada vinculación.
func list(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("listar")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	accounts, err := service.List(ctx)
	if err != nil {
		return err
	}
	if len(accounts) == 0 {
		fmt.Fprintln(out, "Todavía no hay cuentas. Para crear una: adelcloud admin cuenta-crear --nombre \"…\" --correo …")
		return nil
	}
	for position, account := range accounts {
		if position > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "Cuenta: %s  [%s]\n", account.Name, statusText(account.Status))
		fmt.Fprintf(out, "  Identificador:  %s\n", account.ID)
		fmt.Fprintf(out, "  Correo:         %s\n", account.Email)
		fmt.Fprintf(out, "  Creada:         %s\n", formatUTC(account.CreatedAt))
		if len(account.Branches) == 0 {
			fmt.Fprintln(out, "  Sin sucursales.")
		}
		for _, branch := range account.Branches {
			writeBranch(out, service, branch)
		}
	}
	return nil
}

// writeBranch muestra una sucursal y su vinculación.
func writeBranch(out io.Writer, service *admin.Admin, branch admin.BranchSummary) {
	local := zoneOf(branch.Timezone)
	fmt.Fprintf(out, "\n  Sucursal: %s  [%s]\n", branch.Name, statusText(branch.Status))
	fmt.Fprintf(out, "    Identificador:          %s\n", branch.ID)
	fmt.Fprintf(out, "    Licencia (license_id):  %s\n", branch.LicenseID)
	fmt.Fprintf(out, "    Horas mostradas en:     %s\n", local.describe())
	fmt.Fprintf(out, "    Conexión automática:    %s\n", onOff(branch.AutoLink))
	if branch.PendingReplacements > 0 {
		fmt.Fprintf(out, "    Reemplazo pendiente:    %d solicitud(es); se aprueban o rechazan en el panel\n", branch.PendingReplacements)
	}
	if branch.AppVersion != "" {
		schema := "sin dato"
		if branch.POSSchemaVersion != nil {
			schema = fmt.Sprint(*branch.POSSchemaVersion)
		}
		fmt.Fprintf(out, "    AD-EL POS:              versión %s, esquema %s\n", branch.AppVersion, schema)
	}
	link := branch.Link
	if link == nil {
		fmt.Fprintln(out, "    Vinculación:            ninguna")
		return
	}
	fmt.Fprintf(out, "    Vinculación:            instalación %s, desde %s\n", link.ServerID, local.format(link.LinkedAt))
	fmt.Fprintf(out, "      Última comunicación:  %s\n", local.formatOptional(link.LastContactAt))
	fmt.Fprintf(out, "      Diferencia de hora:   %s\n", skewText(link.SkewSeconds))

	if len(service.Trust.Keys) == 0 {
		fmt.Fprintln(out, "      ADEL POS Cloud:       sin dato (falta ADELCLOUD_LICENSE_KEYS_FILE para evaluar la licencia)")
	} else {
		fmt.Fprintf(out, "      ADEL POS Cloud:       %s\n", cloudText(link.Cloud))
		if link.Cloud.LicenseRevision != nil {
			fmt.Fprintf(out, "        Licencia guardada:  revisión %d\n", *link.Cloud.LicenseRevision)
		}
		if link.Cloud.Until != nil {
			fmt.Fprintf(out, "        Vigencia:           hasta %s; con tolerancia, hasta %s\n",
				local.formatText(link.Cloud.Until), local.formatText(link.Cloud.GraceEndsAt))
		}
	}

	data := link.Data
	if data.Epoch == nil {
		fmt.Fprintln(out, "      Datos:                todavía no ha enviado ningún lote")
		return
	}
	fmt.Fprintf(out, "      Época vigente:        %s\n", *data.Epoch)
	fmt.Fprintf(out, "      Carga inicial:        %s; último lote %d (%s)\n", historyText(data.Streams.History),
		data.Streams.History.LastSequence, local.formatText(data.Streams.History.LastBatchAt))
	fmt.Fprintf(out, "      Cambios (live):       último lote %d (%s)\n",
		data.Streams.Live.LastSequence, local.formatText(data.Streams.Live.LastBatchAt))
	fmt.Fprintf(out, "      Historial anterior:   %d lote(s) completo(s)\n", len(data.LegacyBatchesComplete))
	fmt.Fprintf(out, "      En cuarentena:        %s registro(s)\n", thousands(data.QuarantinedRecords))
	fmt.Fprintf(out, "      Ya no están en el punto de venta (tras restaurar): %s registro(s)\n", thousands(data.MissingAfterRestore))
}

// alertsCommand muestra las alertas o marca una como atendida.
func alertsCommand(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("alertas")
	all := flags.set.Bool("todas", false, "incluir las atendidas")
	attend := flags.set.String("atender", "", "identificador de la alerta que se marca como atendida")
	limit := flags.set.Int("limite", defaultListLimit, "máximo de alertas")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if *limit < 1 || *limit > 10000 {
		return &usageError{message: "La opción --limite debe estar entre 1 y 10000."}
	}

	if *attend != "" {
		alert, changed, err := service.AttendAlert(ctx, *attend)
		if err != nil {
			return err
		}
		if changed {
			fmt.Fprintln(out, "Alerta marcada como atendida:")
		} else {
			fmt.Fprintln(out, "La alerta ya estaba atendida. No se cambió nada:")
		}
		writeAlert(out, *alert)
		return nil
	}

	list, err := service.Alerts(ctx, *all, *limit)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		if *all {
			fmt.Fprintln(out, "No hay alertas.")
		} else {
			fmt.Fprintln(out, "No hay alertas sin atender.")
		}
		return nil
	}
	title := "Alertas sin atender"
	if *all {
		title = "Alertas (incluidas las atendidas)"
	}
	fmt.Fprintf(out, "%s: %d\n", title, len(list))
	if len(list) == *limit {
		fmt.Fprintf(out, "Se muestran las %d más recientes. Para ver más: --limite <número>\n", *limit)
	}
	for _, alert := range list {
		fmt.Fprintln(out)
		writeAlert(out, alert)
	}
	fmt.Fprintln(out, "\nPara marcar una como atendida: adelcloud admin alertas --atender <identificador>")
	return nil
}

// writeAlert muestra una alerta.
func writeAlert(out io.Writer, alert admin.AlertRow) {
	local := zoneOf(alert.Timezone)
	state := "SIN ATENDER"
	if alert.AttendedAt != nil {
		state = "atendida el " + local.format(*alert.AttendedAt)
	}
	fmt.Fprintf(out, "[%s] %s — %s\n", state, alert.Type, alerts.Describe(alert.Type))
	fmt.Fprintf(out, "  Identificador:  %s\n", alert.ID)
	place := alert.AccountName
	if alert.BranchName != "" {
		place += " / " + alert.BranchName
	}
	fmt.Fprintf(out, "  Cuenta:         %s\n", place)
	fmt.Fprintf(out, "  Veces:          %d (primera: %s; última: %s)\n", alert.Occurrences,
		local.format(alert.FirstSeenAt), local.format(alert.LastSeenAt))
	fmt.Fprintf(out, "  Horas en:       %s\n", local.describe())
	fmt.Fprintf(out, "  Detalle:        %s\n", compactJSON(alert.Detail))
}

// compactJSON muestra un JSON en un renglón.
func compactJSON(raw []byte) string {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return string(raw)
	}
	return compact.String()
}

// quarantine muestra los registros en cuarentena sin resolver de una sucursal.
func quarantine(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("cuarentena")
	branchID := flags.set.String("sucursal", "", "identificador de la sucursal")
	limit := flags.set.Int("limite", defaultListLimit, "máximo de registros")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("sucursal", *branchID); err != nil {
		return err
	}
	if *limit < 1 || *limit > 10000 {
		return &usageError{message: "La opción --limite debe estar entre 1 y 10000."}
	}
	info, list, total, err := service.Quarantine(ctx, *branchID, *limit)
	if err != nil {
		return err
	}
	local := zoneOf(info.Timezone)
	fmt.Fprintf(out, "Cuarentena de la sucursal %s (%s)\n", info.Name, info.AccountName)
	if total == 0 {
		fmt.Fprintln(out, "No hay registros en cuarentena sin resolver.")
		return nil
	}
	fmt.Fprintf(out, "Registros sin resolver: %s. Horas en: %s\n", thousands(total), local.describe())
	if int64(len(list)) < total {
		fmt.Fprintf(out, "Se muestran los %d más recientes. Para ver más: --limite <número>\n", len(list))
	}
	for _, item := range list {
		fmt.Fprintf(out, "\n%s %s (versión %d)\n", item.Type, item.RecordID, item.Version)
		problem := item.Problem
		if item.Column != "" {
			problem += " en «" + item.Column + "»"
		}
		fmt.Fprintf(out, "  Problema:   %s\n", problem)
		fmt.Fprintf(out, "  Explicación: %s\n", item.Message)
		fmt.Fprintf(out, "  Recibido:   %s, en el lote %s\n", local.format(item.ReceivedAt), item.BatchID)
		if !item.HasRaw {
			fmt.Fprintln(out, "  El contenido original no se guardó (traía una columna prohibida o una excluida, o era demasiado grande).")
		}
	}
	fmt.Fprintln(out, "\nUn registro sale de cuarentena solo, cuando el punto de venta lo envía corregido.")
	return nil
}

// records cuenta los registros de una sucursal por tipo y muestra los lotes del historial del
// sistema anterior con su estado.
func records(ctx context.Context, service *admin.Admin, out io.Writer, arguments []string) error {
	flags := newOptions("registros")
	branchID := flags.set.String("sucursal", "", "identificador de la sucursal")
	recordType := flags.set.String("tipo", "", "solo este tipo de registro")
	if err := flags.parse(arguments); err != nil {
		return err
	}
	if err := flags.require("sucursal", *branchID); err != nil {
		return err
	}
	if *recordType != "" && !cloudcontract.ValidRecordTypeName(*recordType) {
		return &usageError{message: "La opción --tipo debe ser el nombre de un tipo de registro, por ejemplo payments."}
	}
	info, list, lots, err := service.Records(ctx, *branchID, *recordType)
	if err != nil {
		return err
	}
	local := zoneOf(info.Timezone)
	fmt.Fprintf(out, "Registros de la sucursal %s (%s)\n", info.Name, info.AccountName)
	if len(list) == 0 && len(lots) == 0 {
		if *recordType != "" {
			fmt.Fprintf(out, "No hay registros del tipo %s.\n", *recordType)
		} else {
			fmt.Fprintln(out, "La sucursal todavía no tiene registros.")
		}
		return nil
	}
	fmt.Fprintf(out, "Horas en: %s\n\n", local.describe())
	if len(list) == 0 {
		fmt.Fprintf(out, "No hay registros del tipo %s.\n", *recordType)
	} else if err := writeRecordCounts(out, local, list); err != nil {
		return err
	}
	return writeLegacyLots(out, local, lots)
}

// writeRecordCounts muestra la tabla de registros por tipo, con sus totales.
func writeRecordCounts(out io.Writer, local zone, list []admin.RecordCount) error {
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(table, "Tipo\tTotal\tBorrados\tYa no están en el POS\tÚltimo cambio\t")
	var total, deleted, missing int64
	unknown := false
	for _, item := range list {
		name := item.Type
		if !item.Known {
			name += " *"
			unknown = true
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t\n", name, thousands(item.Total), thousands(item.Deleted),
			thousands(item.Missing), local.format(item.LastUpdated))
		total += item.Total
		deleted += item.Deleted
		missing += item.Missing
	}
	if len(list) > 1 {
		fmt.Fprintf(table, "TOTAL\t%s\t%s\t%s\t\t\n", thousands(total), thousands(deleted), thousands(missing))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	if unknown {
		fmt.Fprintln(out, "\n* Tipo que el contrato no conoce: se guardó tal como llegó, sin validar.")
	}
	fmt.Fprintln(out, "\n«Ya no están en el POS»: registros que la nube tenía y que no llegaron después de")
	fmt.Fprintln(out, "restaurar un respaldo en el punto de venta. Se conservan, marcados.")
	return nil
}

// writeLegacyLots muestra los lotes del historial del sistema anterior que la nube conoce de
// la sucursal, cada uno con su estado, desde cuándo lo tiene y cuántas filas guarda.
func writeLegacyLots(out io.Writer, local zone, lots []admin.LegacyLot) error {
	if len(lots) == 0 {
		return nil
	}
	fmt.Fprintf(out, "\nHistorial del sistema anterior: %d lote(s)\n\n", len(lots))
	table := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "Lote\tEstado\tDesde\tFilas")
	for _, lot := range lots {
		status, since := describeLegacyLot(lot)
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", lot.ID, status, local.format(since), thousands(lot.Rows))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	fmt.Fprintln(out, "\nSolo las filas de los lotes vigentes cuentan en los reportes. Las de un lote reemplazado")
	fmt.Fprintln(out, "se conservan. «En carga»: la carga inicial que trae el lote todavía no se cierra.")
	return nil
}

// describeLegacyLot dice, para una persona, el estado de un lote del historial anterior y
// desde cuándo lo tiene.
func describeLegacyLot(lot admin.LegacyLot) (status string, since time.Time) {
	switch {
	case lot.ReplacedAt != nil && lot.ReplacedReason == alerts.LegacyNotInEpoch:
		return "REEMPLAZADO: no llegó en la época nueva", *lot.ReplacedAt
	case lot.ReplacedAt != nil:
		return "REEMPLAZADO: lo indicó el punto de venta", *lot.ReplacedAt
	case lot.CompletedAt != nil:
		return "vigente", *lot.CompletedAt
	default:
		return "en carga", lot.FirstSeenAt
	}
}

// onOff escribe una bandera como «encendida» o «apagada».
func onOff(enabled bool) string {
	if enabled {
		return "encendida"
	}
	return "apagada"
}
