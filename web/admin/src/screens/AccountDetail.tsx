// El detalle de una cuenta: sus datos, suspender o reactivar, y sus sucursales.

import { useState } from "react";

import { get, post } from "../api";
import { Button, ConfirmDialog, Facts, Loading, Message, PageHeader, Section } from "../components/Ui";
import { usePanel } from "../context";
import { formatInstant } from "../format";
import { useAction, useResource } from "../hooks";
import type { AccountView } from "../types";
import { AccountStatus } from "./Accounts";
import { BranchList, CreateBranch } from "./Branches";

// AccountDetailScreen es la pantalla de una cuenta.
export function AccountDetailScreen(props: { id: string }) {
  const { session } = usePanel();
  const account = useResource("account:" + props.id, () => get<AccountView>("/api/admin/accounts/" + props.id));
  const [confirming, setConfirming] = useState(false);
  const [creating, setCreating] = useState(false);
  const action = useAction();
  const data = account.data;

  // suspend suspende la cuenta (acción peligrosa: pide su nombre).
  const suspend = async (typed: string) => {
    const updated = await action.run(() => post<AccountView>(`/api/admin/accounts/${props.id}/suspend`, { confirm_name: typed }));
    if (updated !== null) {
      account.replace(updated);
      setConfirming(false);
    }
  };
  // reactivate reactiva la cuenta.
  const reactivate = async () => {
    const updated = await action.run(() => post<AccountView>(`/api/admin/accounts/${props.id}/reactivate`, {}));
    if (updated !== null) {
      account.replace(updated);
    }
  };

  if (data === null) {
    return (
      <>
        <PageHeader title="Cuenta" back={{ to: "/cuentas", label: "Cuentas" }} />
        {account.loading ? <Loading /> : <Message kind="error">{account.error}</Message>}
      </>
    );
  }
  return (
    <>
      <PageHeader
        title={data.name}
        subtitle={<AccountStatus status={data.status} />}
        back={{ to: "/cuentas", label: "Cuentas" }}
        actions={
          data.status === "suspended" ? (
            <Button onClick={reactivate} variant="primary" busy={action.busy}>
              Reactivar
            </Button>
          ) : (
            <Button onClick={() => setConfirming(true)} variant="danger">
              Suspender
            </Button>
          )
        }
      />
      {!confirming ? <Message kind="error">{action.error}</Message> : null}
      <Section title="Datos">
        <Facts
          items={[
            ["Correo del dueño", data.email],
            ["Creada", `${formatInstant(data.created_at, session.timezone)} (${session.timezone})`],
            ["Sucursales", String(data.branches)],
          ]}
        />
      </Section>
      <Section
        title="Sucursales"
        actions={
          creating ? null : (
            <Button onClick={() => setCreating(true)} variant="primary">
              Nueva sucursal
            </Button>
          )
        }
      >
        {creating ? <CreateBranch accountId={data.id} onClose={() => setCreating(false)} /> : null}
        <BranchList branches={data.branch_list} showAccount={false} />
      </Section>
      {confirming ? (
        <ConfirmDialog
          title="Suspender la cuenta"
          description={
            <p>
              Mientras esté suspendida, ninguna sucursal de <strong>{data.name}</strong> podrá enviar datos ni conectarse.
              Se puede reactivar después.
            </p>
          }
          confirmLabel="Suspender cuenta"
          expected={data.name}
          what="la cuenta"
          busy={action.busy}
          error={action.error}
          onConfirm={suspend}
          onClose={() => {
            setConfirming(false);
            action.clear();
          }}
        />
      ) : null}
    </>
  );
}
