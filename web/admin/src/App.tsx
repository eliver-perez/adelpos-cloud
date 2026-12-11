// App decide qué se muestra según el paso del acceso que dice el panel en Go: entrar, poner el
// código, activar el segundo factor o, ya adentro, las pantallas. No guarda nada en el
// navegador: siempre le pregunta la sesión al panel.

import { useCallback, useEffect, useMemo, useState } from "react";

import { get, messageOf, onSessionLost, post, setCsrfToken } from "./api";
import { Layout } from "./components/Layout";
import { Loading, Message } from "./components/Ui";
import { PanelContext, type PanelState } from "./context";
import { useRoute, type Route } from "./router";
import { BackupCodesScreen, CodeScreen, EnrollScreen, LoginScreen } from "./screens/Access";
import { AccountDetailScreen } from "./screens/AccountDetail";
import { AccountsScreen } from "./screens/Accounts";
import { AlertsScreen } from "./screens/Alerts";
import { AuditScreen } from "./screens/Audit";
import { BranchDetailScreen } from "./screens/BranchDetail";
import { BranchesScreen } from "./screens/Branches";
import { HomeScreen } from "./screens/Home";
import { MoreScreen } from "./screens/More";
import { SecurityScreen } from "./screens/Security";
import type { EnrollResult, SessionView } from "./types";

// Screen muestra la pantalla de la ruta actual.
function Screen(props: { route: Route }) {
  const route = props.route;
  switch (route.name) {
    case "home":
      return <HomeScreen />;
    case "accounts":
      return <AccountsScreen search={route.search} />;
    case "account":
      return <AccountDetailScreen id={route.id} />;
    case "branches":
      return <BranchesScreen status={route.status} reason={route.reason} />;
    case "branch":
      return <BranchDetailScreen id={route.id} />;
    case "alerts":
      return <AlertsScreen all={route.all} type={route.type} branch={route.branch} />;
    case "more":
      return <MoreScreen />;
    case "security":
      return <SecurityScreen />;
    case "audit":
      return <AuditScreen />;
    case "notFound":
      return <Message kind="error">Esta pantalla no existe.</Message>;
  }
}

// App es el panel completo.
export function App() {
  const route = useRoute();
  const [session, setSession] = useState<SessionView | null>(null);
  const [problem, setProblem] = useState("");
  const [notice, setNotice] = useState("");
  // Los códigos de respaldo recién generados al activar el segundo factor.
  const [freshCodes, setFreshCodes] = useState<string[] | null>(null);

  // accept guarda una sesión que respondió el panel y su token contra CSRF.
  const accept = useCallback((value: SessionView) => {
    setCsrfToken(value.csrf_token);
    setSession(value);
    setProblem("");
  }, []);

  // refreshSession pregunta al panel en qué paso estamos.
  const refreshSession = useCallback(() => {
    get<SessionView>("/api/admin/session").then(accept, (error: unknown) => setProblem(messageOf(error)));
  }, [accept]);

  useEffect(() => {
    refreshSession();
    // Si cualquier llamada responde que la sesión terminó, se vuelve a preguntar.
    onSessionLost(() => {
      setNotice("Tu sesión terminó. Entra otra vez.");
      refreshSession();
    });
  }, [refreshSession]);

  // logout cierra la sesión y vuelve a la entrada.
  const logout = useCallback(() => {
    post<SessionView>("/api/admin/logout").then(accept, () => refreshSession());
    setNotice("");
  }, [accept, refreshSession]);

  const panelState = useMemo<PanelState | null>(
    () => (session === null ? null : { session, refreshSession, logout }),
    [session, refreshSession, logout],
  );

  if (session === null) {
    return <div className="access">{problem !== "" ? <Message kind="error">{problem}</Message> : <Loading />}</div>;
  }
  if (freshCodes !== null) {
    return <BackupCodesScreen codes={freshCodes} onDone={() => setFreshCodes(null)} />;
  }
  switch (session.step) {
    case "login":
      return (
        <LoginScreen
          notice={notice}
          onSession={(value) => {
            setNotice("");
            accept(value);
          }}
        />
      );
    case "code":
      return <CodeScreen session={session} onSession={accept} onCancel={logout} />;
    case "enroll":
      return (
        <EnrollScreen
          session={session}
          onCancel={logout}
          onEnrolled={(result: EnrollResult) => {
            setFreshCodes(result.backup_codes);
            accept(result.session);
          }}
        />
      );
    case "ready":
      return (
        <PanelContext.Provider value={panelState}>
          <Layout route={route}>
            <Screen route={route} />
          </Layout>
        </PanelContext.Provider>
      );
  }
}
