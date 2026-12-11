// Cuentas: la lista con búsqueda y el formulario para crear una cuenta. En el teléfono son
// tarjetas; en la computadora, una tabla.

import { useEffect, useState, type FormEvent } from "react";

import { get, post, query } from "../api";
import { ChevronIcon } from "../components/Icons";
import { Button, Empty, Field, Loading, Message, PageHeader, Segmented, ZoneNote } from "../components/Ui";
import { usePanel } from "../context";
import { formatInstant, statusLabels, statusOrder } from "../format";
import { useAction, useResource, useWide } from "../hooks";
import { Link, navigate } from "../router";
import type { AccountItem } from "../types";

// AccountsTabs cambia entre la lista de cuentas y la de sucursales.
export function AccountsTabs(props: { current: "accounts" | "branches" }) {
  return (
    <Segmented
      label="Ver"
      value={props.current}
      onChange={(value) => navigate(value === "accounts" ? "/cuentas" : "/sucursales")}
      options={[
        { value: "accounts", label: "Cuentas" },
        { value: "branches", label: "Sucursales" },
      ]}
    />
  );
}

// AccountStatus muestra si la cuenta está activa o suspendida, con color y texto.
export function AccountStatus(props: { status: string }) {
  return props.status === "suspended" ? (
    <span className="badge badge-suspended">Suspendida</span>
  ) : (
    <span className="badge badge-active">Activa</span>
  );
}

// StatusCounts resume cuántas sucursales hay en cada estado.
function StatusCounts(props: { account: AccountItem }) {
  const parts = statusOrder
    .filter((status) => (props.account.statuses[status] ?? 0) > 0)
    .map((status) => (
      <span key={status} className={"count count-" + status}>
        {props.account.statuses[status]} {statusLabels[status].toLowerCase()}
      </span>
    ));
  if (parts.length === 0) {
    return <span className="muted">Sin sucursales</span>;
  }
  return <span className="counts">{parts}</span>;
}

// CreateAccount es el formulario para crear una cuenta.
function CreateAccount(props: { onClose: () => void }) {
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const action = useAction();
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const created = await action.run(() => post<{ id: string }>("/api/admin/accounts", { name, email }));
    if (created !== null) {
      navigate("/cuentas/" + created.id);
    }
  };
  return (
    <form className="panel-form stack" onSubmit={submit}>
      <h2>Nueva cuenta</h2>
      <Field label="Nombre del cliente" required value={name} onChange={(event) => setName(event.target.value)} />
      <Field label="Correo del dueño" type="email" required value={email} onChange={(event) => setEmail(event.target.value)} />
      <Message kind="error">{action.error}</Message>
      <div className="form-actions">
        <Button onClick={props.onClose} variant="ghost">
          Cancelar
        </Button>
        <Button type="submit" variant="primary" busy={action.busy}>
          Crear cuenta
        </Button>
      </div>
    </form>
  );
}

// AccountsScreen es la lista de cuentas.
export function AccountsScreen(props: { search: string }) {
  const { session } = usePanel();
  const wide = useWide();
  const [text, setText] = useState(props.search);
  const [creating, setCreating] = useState(false);
  const accounts = useResource("accounts:" + props.search, () =>
    get<{ accounts: AccountItem[] }>("/api/admin/accounts" + query({ q: props.search })),
  );

  // La búsqueda se aplica medio segundo después de dejar de escribir.
  useEffect(() => {
    if (text === props.search) {
      return undefined;
    }
    const timer = window.setTimeout(() => navigate("/cuentas" + query({ q: text }), true), 500);
    return () => window.clearTimeout(timer);
  }, [text, props.search]);

  const list = accounts.data?.accounts ?? [];
  return (
    <>
      <PageHeader
        title="Cuentas"
        actions={
          creating ? null : (
            <Button onClick={() => setCreating(true)} variant="primary">
              Nueva cuenta
            </Button>
          )
        }
      />
      <AccountsTabs current="accounts" />
      {creating ? <CreateAccount onClose={() => setCreating(false)} /> : null}
      <div className="field search">
        <label htmlFor="account-search">Buscar</label>
        <input
          id="account-search"
          type="search"
          placeholder="Nombre, correo, sucursal o license_id"
          value={text}
          onChange={(event) => setText(event.target.value)}
        />
      </div>
      <Message kind="error">{accounts.error}</Message>
      {accounts.loading && accounts.data === null ? <Loading /> : null}
      {accounts.data !== null && list.length === 0 ? (
        <Empty>{props.search !== "" ? "Ninguna cuenta coincide con la búsqueda." : "Todavía no hay cuentas."}</Empty>
      ) : null}
      {list.length > 0 && wide ? (
        <table className="table">
          <thead>
            <tr>
              <th>Cuenta</th>
              <th>Correo</th>
              <th>Estado</th>
              <th>Sucursales</th>
              <th>Creada</th>
            </tr>
          </thead>
          <tbody>
            {list.map((account) => (
              <tr key={account.id}>
                <td>
                  <Link to={"/cuentas/" + account.id}>{account.name}</Link>
                </td>
                <td>{account.email}</td>
                <td>
                  <AccountStatus status={account.status} />
                </td>
                <td>
                  <StatusCounts account={account} />
                </td>
                <td>{formatInstant(account.created_at, session.timezone)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      ) : null}
      {list.length > 0 && !wide ? (
        <ul className="list">
          {list.map((account) => (
            <li key={account.id}>
              <Link to={"/cuentas/" + account.id} className="list-card">
                <span className="list-card-body">
                  <span className="list-card-title">{account.name}</span>
                  <span className="list-card-line">{account.email}</span>
                  <span className="list-card-line">
                    <AccountStatus status={account.status} /> <StatusCounts account={account} />
                  </span>
                </span>
                <ChevronIcon />
              </Link>
            </li>
          ))}
        </ul>
      ) : null}
      {wide && list.length > 0 ? <ZoneNote>Horas en zona {session.timezone}.</ZoneNote> : null}
    </>
  );
}
