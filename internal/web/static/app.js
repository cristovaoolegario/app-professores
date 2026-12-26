import { api } from "./api.js";
import { h, initials } from "./dom.js";
import * as ajustes from "./ajustes.js";
import * as alunos from "./alunos.js";
import * as chamada from "./chamada.js";
import * as cobranca from "./cobranca.js";
import * as hoje from "./hoje.js";
import * as notas from "./notas.js";
import * as semana from "./semana.js";
import * as turmas from "./turmas.js";

const screens = [
  [/^\/hoje$/, { title: "Hoje", show: hoje.show }],
  [/^\/ajustes$/, { title: "Ajustes", show: ajustes.show }],
  [/^\/semana$/, { title: "Semana", show: semana.show }],
  [/^\/turmas$/, { title: "Turmas", show: turmas.open }],
  [/^\/cobranca$/, { title: "Cobrança", show: cobranca.show }],
  [/\/chamada$/, { title: "Chamada", show: chamada.show }],
  [/\/notas$/, { title: "Notas", show: notas.open }],
  [/\/alunos$/, { title: "Alunos", show: alunos.show }],
];

const main = document.getElementById("main");
const nav = document.querySelector("nav");

function setBadge(count) {
  const link = nav.querySelector('a[href="/hoje"]');
  link.querySelector(".badge")?.remove();
  if (count) link.append(h("span", { class: "badge", "aria-label": `${count} por resolver` }, String(count)));
}

function showPerson(me) {
  const person = nav.querySelector(".person");
  person.querySelector(".initials").textContent = initials(me.name);
  person.querySelector("strong").textContent = me.name;
  person.hidden = false;
}

const [, screen] = screens.find(([path]) => path.test(location.pathname));
document.title = `${screen.title} | Diário do professor`;
// As telas de uma matéria e a cobrança ficam dentro de Turmas.
if (/^\/(espacos\/|cobranca)/.test(location.pathname)) nav.querySelector('a[href="/turmas"]').setAttribute("aria-current", "true");
nav.querySelector(`a[href="${location.pathname}"]:not(.person)`)?.setAttribute("aria-current", "page");

async function open() {
  try {
    const me = await api("GET", "/me");
    showPerson(me);
    await screen.show(main, me, setBadge, open);
  } catch (e) {
    console.error(e);
    main.replaceChildren(h("div", { class: "page" },
      h("p", { role: "alert" }, "Não foi possível abrir esta tela. Verifique a internet."),
      h("button", { class: "button primary", onclick: () => location.reload() }, "Tentar de novo")));
  }
}
open();

// Ao voltar atrás, o navegador pode mostrar a página como estava.
addEventListener("pageshow", (event) => event.persisted && location.reload());
