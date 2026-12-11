// Cliente de la API del panel. Todas las llamadas van al mismo sitio (cloud-admin.sicrat.com),
// con la cookie de sesión (la pone y la lee el navegador; JavaScript no la ve) y, en lo que
// cambia algo, con el token contra CSRF en el encabezado X-CSRF-Token.

// ApiError es un error que respondió el panel, con su código estable y su texto en español.
export class ApiError extends Error {
  status: number;
  code: string;
  retryAfter: number;

  constructor(status: number, code: string, message: string, retryAfter: number) {
    super(message);
    this.status = status;
    this.code = code;
    this.retryAfter = retryAfter;
  }
}

// csrfToken es el token contra CSRF de la sesión actual. Lo fija App con cada respuesta de
// sesión.
let csrfToken = "";

// sessionLost se llama cuando el panel responde que la sesión terminó, para volver a la
// pantalla de entrada.
let sessionLost: () => void = () => {};

// setCsrfToken guarda el token contra CSRF de la sesión.
export function setCsrfToken(token: string | undefined): void {
  csrfToken = token ?? "";
}

// onSessionLost registra qué hacer cuando la sesión termina.
export function onSessionLost(handler: () => void): void {
  sessionLost = handler;
}

// request hace una llamada y devuelve su respuesta JSON, o lanza ApiError.
async function request<T>(method: "GET" | "POST", path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: "application/json" };
  let payload: string | undefined;
  if (method === "POST") {
    headers["Content-Type"] = "application/json";
    if (csrfToken !== "") {
      headers["X-CSRF-Token"] = csrfToken;
    }
    payload = JSON.stringify(body ?? {});
  }

  let response: Response;
  try {
    response = await fetch(path, {
      method,
      headers,
      body: payload,
      credentials: "same-origin",
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, "network", "No hay conexión con el panel. Revisa tu internet e intenta de nuevo.", 0);
  }

  let data: unknown = null;
  const text = await response.text();
  if (text !== "") {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }
  if (!response.ok) {
    const problem = (data as { error?: { code?: string; message?: string; retry_after?: number } } | null)?.error;
    const error = new ApiError(
      response.status,
      problem?.code ?? "unexpected",
      problem?.message ?? "El panel respondió algo inesperado. Intenta de nuevo.",
      problem?.retry_after ?? 0,
    );
    // La sesión terminó (venció, se cerró en otro lado o cambió la contraseña).
    if (response.status === 401 && error.code === "unauthorized") {
      sessionLost();
    }
    throw error;
  }
  return data as T;
}

// get hace una consulta.
export function get<T>(path: string): Promise<T> {
  return request<T>("GET", path);
}

// post hace una acción.
export function post<T>(path: string, body?: unknown): Promise<T> {
  return request<T>("POST", path, body);
}

// query arma la parte «?a=1&b=2» de una ruta, sin los valores vacíos.
export function query(values: Record<string, string | undefined>): string {
  const parameters = new URLSearchParams();
  for (const [name, value] of Object.entries(values)) {
    if (value !== undefined && value !== "") {
      parameters.set(name, value);
    }
  }
  const text = parameters.toString();
  return text === "" ? "" : "?" + text;
}

// messageOf devuelve el texto para la persona de cualquier error.
export function messageOf(error: unknown): string {
  if (error instanceof ApiError) {
    return error.message;
  }
  return "Algo salió mal. Intenta de nuevo.";
}
