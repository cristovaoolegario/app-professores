// O lugar da demonstração: as telas ficam depois do #, porque o GitHub Pages só
// serve ficheiros. Troca o módulo com o mesmo nome do app.
import { start } from "./comeco.js";

const here = () => location.hash.slice(1) || start;
const screens = /^\/(hoje|semana|turmas|cobranca|ajustes|espacos\/.+)$/;
const outside = "Isto só funciona no app verdadeiro.";

function go(url, change) {
  if (url === "/entrar") location.href = "../"; // quem sai volta à apresentação
  else if (!screens.test(url.split("?")[0])) dispatchEvent(new CustomEvent("demo-aviso", { detail: outside }));
  else if (url === here()) location.reload();
  else change(url);
}

export const place = {
  get path() { return here().split("?")[0]; },
  get search() { return here().slice(this.path.length); },
  go: (url) => go(url, (u) => { location.hash = u; }), // hashchange trata do resto
  replace: (url) => go(url, (u) => {
    history.replaceState(null, "", `#${u}`);
    location.reload();
  }),
  rename: (url) => history.replaceState(null, "", `#${url.startsWith("?") ? place.path + url : url}`),
  reload: () => location.reload(),
};

export const worker = ""; // sem service worker

addEventListener("hashchange", () => location.reload()); // cada tela começa do zero, como no app

const linkOf = (event) => event.target.closest?.('a[href^="/"]')?.getAttribute("href");
addEventListener("click", (event) => {
  const url = linkOf(event);
  if (!url) return;
  event.preventDefault();
  if (event.ctrlKey || event.metaKey || event.shiftKey) open(`#${url}`);
  else place.go(url);
});
addEventListener("auxclick", (event) => {
  const url = event.button === 1 && linkOf(event);
  if (!url) return;
  event.preventDefault();
  open(`#${url}`);
});
