import { h } from "./dom.js";

// O Chrome e o Edge avisam quando o app pode ser instalado. O aviso chega uma
// vez por página e talvez antes de a tela existir: por isso fica guardado aqui.
let offer;
let changed = () => {};

addEventListener("beforeinstallprompt", (event) => {
  event.preventDefault(); // sem faixa do navegador: o convite está em Ajustes
  offer = event;
  changed();
});
addEventListener("appinstalled", () => {
  offer = undefined;
  changed("Instalado. Procure o ícone Diário no aparelho.");
});

const installed = () => matchMedia("(display-mode: standalone)").matches || navigator.standalone === true;

// O iPhone não deixa pôr um botão; o iPad apresenta-se como um Mac com toque.
const apple = () => /iPhone|iPad/.test(navigator.userAgent) || (/Macintosh/.test(navigator.userAgent) && navigator.maxTouchPoints > 1);

function steps() {
  if (apple()) {
    return ["No Safari, toque em Compartilhar e depois em “Adicionar à Tela de Início”.",
      "No app instalado, entre com o Google: o link do e-mail abre no Safari, não no app."];
  }
  return ["No menu do navegador, procure “Instalar app” ou “Adicionar à tela inicial”."];
}

// installSection convida a instalar. Dentro do app já instalado não aparece.
export function installSection() {
  if (installed()) return null;
  const status = h("p", { role: "status" });
  const help = h("div", {}, steps().map((text) => h("p", {}, text)));
  const button = h("button", { class: "button primary", type: "button", onclick: async () => {
    const event = offer;
    offer = undefined; // cada aviso só serve uma vez
    await event.prompt();
    changed();
  } }, "Instalar o app");
  changed = (text) => {
    button.hidden = !offer;
    help.hidden = Boolean(offer || text);
    if (text) status.textContent = text;
  };
  changed();
  return h("section", { class: "install", "aria-labelledby": "install-title" },
    h("h2", { id: "install-title" }, "Instalar no aparelho"),
    h("p", {}, "Fica com ícone próprio e abre em tela cheia. Sem internet, abre as aulas desta semana e da próxima e faz a chamada."), button, help, status);
}
