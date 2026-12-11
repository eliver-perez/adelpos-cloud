// Sucursales: la lista con filtro por estado (y por motivo, desde las tarjetas de inicio), el
// formulario para crear una sucursal y la lista que usa también el detalle de una cuenta.

import { useState, type FormEvent } from "react";

import { get, post } from "../api";
import { ChevronIcon } from "../components/Icons";
import { Button, Empty, Field, Loading, Message, Mono, PageHeader, Reasons, Segmented, StatusBadge, ZoneNote } from "../components/Ui";
import { usePanel } from "../context";
import { formatRelative, label, reasonLabels, statusFilterOrder, statusLabels } from "../format";
import { useAction, useResource, useWide } from "../hooks";
import { Link, navigate } from "../router";
import type { AccountItem, BranchItem } from "../types";
import { AccountsTabs } from "./Accounts";

// BranchList muestra sucursales: tarjetas en el teléfono, tabla en la computadora.
export function BranchList(props: { branches: BranchItem[]; showAccount: boolean }) {
  const wide = useWide();
  if (props.branches.length === 0) {
    return <Empty>No hay sucursales que mostrar.</Empty>;
  }
  if (wide) {
    return (
      <table className="table">
        <thead>
          <tr>
            <th>Sucursal</th>
            {props.showAccount ? <th>Cuenta</th> : null}
            <th>Estado</th>
            <th>Último contacto</th>
            <th>license_id</th>
          </tr>
        </thead>
        <tbody>
          {props.branches.map((branch) => (
            <tr key={branch.id}>
              <td>
                <Link to={"/sucursales/" + branch.id}>{branch.name}</Link>
              </td>
              {props.showAccount ? (
                <td>
                  <Link to={"/cuentas/" + branch.account_id}>{branch.account_name}</Link>
                </td>
              ) : null}
              <td>
                <StatusBadge status={branch.status} /> <Reasons reasons={branch.reasons} />
              </td>
              <td>{branch.linked ? formatRelative(branch.last_contact_at) : "—"}</td>
              <td>
                <Mono>{branch.license_id}</Mono>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    );
  }
  return (
    <ul className="list">
      {props.branches.map((branch) => (
        <li key={branch.id}>
          <Link to={"/sucursales/" + branch.id} className="list-card">
            <span className="list-card-body">
              <span className="list-card-title">{branch.name}</span>
              {props.showAccount ? <span className="list-card-line">{branch.account_name}</span> : null}
              <span className="list-card-line">
                <StatusBadge status={branch.status} /> <Reasons reasons={branch.reasons} />
              </span>
              <span className="list-card-line muted">
                {branch.linked ? "Último contacto " + formatRelative(branch.last_contact_at) : "Sin computadora vinculada"}
              </span>
            </span>
            <ChevronIcon />
          </Link>
        </li>
      ))}
    </ul>
  );
}

// CreateBranch es el formulario para crear una sucursal. Si no se da la cuenta, se elige.
export function CreateBranch(props: { accountId?: string; onClose: () => void }) {
  const [accountId, setAccountId] = useState(props.accountId ?? "");
  const [name, setName] = useState("");
  const [licenseId, setLicenseId] = useState("");
  const action = useAction();
  const accounts = useResource(props.accountId ? "none" : "accounts-for-branch", () =>
    props.accountId ? Promise.resolve({ accounts: [] as AccountItem[] }) : get<{ accounts: AccountItem[] }>("/api/admin/accounts"),
  );
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const created = await action.run(() =>
      post<BranchItem>("/api/admin/branches", { account_id: accountId, name, license_id: licenseId }),
    );
    if (created !== null) {
      navigate("/sucursales/" + created.id);
    }
  };
  return (
    <form className="panel-form stack" onSubmit={submit}>
      <h2>Nueva sucursal</h2>
      {props.accountId ? null : (
        <div className="field">
          <label htmlFor="branch-account">Cuenta</label>
          <select id="branch-account" required value={accountId} onChange={(event) => setAccountId(event.target.value)}>
            <option value="">Elige la cuenta…</option>
            {(accounts.data?.accounts ?? []).map((account) => (
              <option key={account.id} value={account.id}>
                {account.name}
              </option>
            ))}
          </select>
        </div>
      )}
      <Field label="Nombre de la sucursal" required value={name} onChange={(event) => setName(event.target.value)} />
      <Field
        label="license_id"
        hint="El identificador de la licencia de AD-EL POS de esta sucursal, tal como aparece en el servidor de licencias."
        required
        spellCheck={false}
        autoCapitalize="off"
        autoComplete="off"
        className="mono-input"
        value={licenseId}
        onChange={(event) => setLicenseId(event.target.value)}
      />
      <Message kind="error">{action.error}</Message>
      <div className="form-actions">
        <Button onClick={props.onClose} variant="ghost">
          Cancelar
        </Button>
        <Button type="submit" variant="primary" busy={action.busy}>
          Crear sucursal
        </Button>
      </div>
    </form>
  );
}

// BranchesScreen es la lista de sucursales.
export function BranchesScreen(props: { status: string; reason: string }) {
  const [creating, setCreating] = useState(false);
  const { session } = usePanel();
  const branches = useResource("branches", () => get<{ branches: BranchItem[] }>("/api/admin/branches"));
  const all = branches.data?.branches ?? [];
  const shown = all.filter(
    (branch) => (props.status === "" || branch.status === props.status) && (props.reason === "" || branch.reasons.includes(props.reason)),
  );
  const filter = (status: string) => navigate(status === "" ? "/sucursales" : "/sucursales?estado=" + status, true);
  // En la computadora caben como botones; en el teléfono no, y van en una lista desplegable.
  const wide = useWide();
  const options = [
    { value: "", label: "Todas" },
    ...statusFilterOrder.map((status) => ({ value: status, label: statusLabels[status] })),
  ];
  return (
    <>
      <PageHeader
        title="Sucursales"
        actions={
          creating ? null : (
            <Button onClick={() => setCreating(true)} variant="primary">
              Nueva sucursal
            </Button>
          )
        }
      />
      <AccountsTabs current="branches" />
      {creating ? <CreateBranch onClose={() => setCreating(false)} /> : null}
      <div className="filters">
        {wide ? (
          <Segmented label="Estado" value={props.status} onChange={filter} options={options} />
        ) : (
          <div className="field">
            <label htmlFor="branch-status">Estado</label>
            <select id="branch-status" value={props.status} onChange={(event) => filter(event.target.value)}>
              {options.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>
      {props.reason !== "" ? (
        <Message kind="info">
          Solo las que tienen: {label(reasonLabels, props.reason)}. <Link to="/sucursales?estado=trouble">Ver todas las que tienen problema</Link>
        </Message>
      ) : null}
      <Message kind="error">{branches.error}</Message>
      {branches.loading && branches.data === null ? <Loading /> : null}
      {branches.data !== null ? <BranchList branches={shown} showAccount /> : null}
      <ZoneNote>«Sin contacto»: más de {session.stale_hours} horas sin comunicación.</ZoneNote>
    </>
  );
}
