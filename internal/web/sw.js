// Abre as telas sem internet. Só guarda o que é igual para todos: a casca e os
// ficheiros de static. Os dados ficam com guardado.js, que sabe de quem são.
// O servidor troca VERSION e FILES; mudar um ficheiro muda este.
const cacheName = "app-VERSION";
const files = FILES;
const shell = "/casca";
const screens = /^\/(hoje|semana|turmas|cobranca|ajustes|espacos\/.+)$/;
const patience = 4000; // com sinal fraco, mais vale abrir logo o que está guardado
const pause = 15_000; // depois de falhar, não espera de novo por cada ficheiro

let downUntil = 0;

addEventListener("install", (event) => {
  skipWaiting(); // a rede vem sempre primeiro: não há telas antigas a proteger
  event.waitUntil(caches.open(cacheName).then((c) => c.addAll([shell, ...files].map((f) => new Request(f, { cache: "reload" })))));
});

addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    const old = (await caches.keys()).filter((k) => k.startsWith("app-") && k !== cacheName);
    await Promise.all(old.map((k) => caches.delete(k)));
    await clients.claim();
  })());
});

async function networkFirst(request, key) {
  const saved = async () => (await caches.open(cacheName)).match(key);
  if (Date.now() < downUntil) {
    const response = await saved();
    if (response) return response;
  }
  const network = fetch(request);
  try {
    let timer;
    const late = new Promise((_, reject) => { timer = setTimeout(() => reject(new Error("demorou")), patience); });
    const response = await Promise.race([network, late]).finally(() => clearTimeout(timer));
    if (response.status >= 502 && response.status <= 504) throw new Error("servidor em baixo");
    return response;
  } catch {
    const response = await saved();
    if (!response) return network;
    network.catch(() => {});
    downUntil = Date.now() + pause;
    return response;
  }
}

addEventListener("fetch", (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== location.origin) return;
  if (request.mode === "navigate") {
    if (screens.test(url.pathname)) event.respondWith(networkFirst(request, shell));
  } else if (url.pathname.startsWith("/static/")) event.respondWith(networkFirst(request, url.pathname));
});
