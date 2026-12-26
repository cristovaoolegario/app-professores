export class ApiError extends Error {
  constructor(message, status = 0) {
    super(message);
    this.status = status; // 0 = não chegou ao servidor
  }
}

// api faz um pedido JSON. Sem sessão, manda entrar.
export async function api(method, path, body, options) {
  let response;
  try {
    response = await fetch("/api" + path, {
      method,
      ...options,
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError("Sem conexão. Verifique a internet.");
  }
  if (response.status === 401) {
    location.replace("/entrar");
    return new Promise(() => {}); // a página vai mudar
  }
  if (!response.ok) throw new ApiError("Não deu certo. Tente de novo.", response.status);
  return response.status === 204 ? null : response.json();
}
