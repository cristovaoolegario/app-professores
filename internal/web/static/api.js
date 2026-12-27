import { recall, remember, withWaiting } from "./guardado.js";
import { place } from "./lugar.js";

export class ApiError extends Error {
  constructor(message, status = 0) {
    super(message);
    this.status = status; // 0 = não chegou ao servidor
  }
}

const patience = 8000; // com sinal fraco e uma cópia guardada, não vale a pena esperar mais
const limit = 30_000;
const pause = 10_000; // depois de falhar, as leituras seguintes usam logo a cópia

let downUntil = 0;
let offline = false;
export const isOffline = () => offline;

function setOffline(value) {
  downUntil = value ? performance.now() + pause : 0;
  if (value === offline) return;
  offline = value;
  dispatchEvent(new Event("rede"));
}
addEventListener("online", () => { downUntil = 0; });

// api faz um pedido JSON. Sem sessão, manda entrar. Sem internet, uma leitura
// devolve a última cópia guardada, se houver.
export async function api(method, path, body, { wait, ...options } = {}) {
  const copy = method === "GET" ? await recall(path) : undefined;
  if (copy !== undefined && performance.now() < downUntil) return withWaiting(path, copy);
  let response;
  let data = null;
  try {
    response = await fetch("/api" + path, {
      method,
      signal: AbortSignal.timeout(wait ?? (copy === undefined ? limit : patience)),
      ...options,
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (response.status >= 502 && response.status <= 504) throw new Error("servidor em baixo");
    if (response.ok && response.status !== 204) data = await response.json();
  } catch {
    setOffline(true);
    if (copy !== undefined) return withWaiting(path, copy);
    throw new ApiError("Sem conexão. Verifique a internet.");
  }
  setOffline(false);
  if (response.status === 401) {
    place.replace("/entrar");
    return new Promise(() => {}); // a página vai mudar
  }
  if (!response.ok) throw new ApiError("Não deu certo. Tente de novo.", response.status);
  if (method === "GET") {
    await remember(path, data);
    return withWaiting(path, data);
  }
  return data;
}

export async function signOut() {
  if (!(await fetch("/auth/logout", { method: "POST" })).ok) throw new Error();
}
