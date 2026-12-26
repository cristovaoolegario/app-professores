export class ApiError extends Error {}

// api faz um pedido JSON. Sem sessão, manda entrar.
export async function api(method, path, body) {
  let response;
  try {
    response = await fetch("/api" + path, {
      method,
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
  if (!response.ok) throw new ApiError("Não deu certo. Tente de novo.");
  return response.status === 204 ? null : response.json();
}
