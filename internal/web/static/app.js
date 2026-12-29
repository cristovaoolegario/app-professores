import { api } from "./api.js";
import { h, initials } from "./dom.js";
import * as ajustes from "./ajustes.js";
import * as aluno from "./aluno.js";
import * as alunos from "./alunos.js";
import * as aulas from "./aulas.js";
import * as chamada from "./chamada.js";
import * as cobranca from "./cobranca.js";
import { prepare, watch } from "./envio.js";
import * as equipe from "./equipe.js";
import * as hoje from "./hoje.js";
import * as notas from "./notas.js";
import * as parecer from "./parecer.js";
import * as pareceres from "./pareceres.js";
import * as plano from "./plano.js";
import * as prova from "./prova.js";
import * as provas from "./provas.js";
import * as semana from "./semana.js";
import * as turmas from "./turmas.js";
import { place, worker } from "./lugar.js";

const screens = [
  [/^\/hoje$/, { title: "Hoje", show: hoje.show }],
  [/^\/ajustes$/, { title: "Ajustes", show: ajustes.show }],
  [/^\/semana$/, { title: "Semana", show: semana.show }],
  [/^\/turmas$/, { title: "Turmas", show: turmas.open }],
  [/^\/cobranca$/, { title: "Cobrança", show: cobranca.show }],
  [/\/equipe$/, { title: "Equipe", show: equipe.show }],
  [/\/chamada$/, { title: "Chamada", show: chamada.show }],
  [/\/notas$/, { title: "Notas", show: notas.open }],
  [/\/alunos$/, { title: "Alunos", show: alunos.show }],
  [/\/alunos\/[^/]+$/, { title: "Aluno", show: aluno.open }],
  [/\/aulas$/, { title: "Aulas", show: aulas.show }],
  [/\/provas$/, { title: "Provas", show: provas.show }],
  [/\/provas\/[^/]+$/, { title: "Prova", show: prova.open }],
  [/\/pareceres$/, { title: "Pareceres", show: pareceres.open }],
  [/\/pareceres\/[^/]+$/, { title: "Parecer", show: parecer.open }],
  [/\/plano$/, { title: "Plano de aula", show: plano.show }],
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

const [, screen] = screens.find(([path]) => path.test(place.path));
document.title = `${screen.title} | Diário do professor`;
// As telas de uma matéria e a cobrança ficam dentro de Turmas; a equipe, dentro de Ajustes.
if (place.path.endsWith("/equipe")) nav.querySelector('a[href="/ajustes"]:not(.person)').setAttribute("aria-current", "true");
else if (/^\/(espacos\/|cobranca)/.test(place.path)) nav.querySelector('a[href="/turmas"]').setAttribute("aria-current", "true");
nav.querySelector(`a[href="${place.path}"]:not(.person)`)?.setAttribute("aria-current", "page");

let started = false;

// ready trata do que é preciso sem internet, depois de a tela estar à vista.
async function ready(me) {
  if (started) return;
  started = true;
  watch(document.getElementById("net"), () => place.reload());
  try {
    if (!worker || !await navigator.serviceWorker?.register(worker)) return;
    navigator.storage?.persist?.(); // pede para não apagar o que está por enviar
    await prepare(me);
  } catch (e) {
    console.warn("preparar", e); // com internet, tudo continua a funcionar
  }
}

async function open() {
  try {
    const me = await api("GET", "/me");
    showPerson(me);
    await screen.show(main, me, setBadge, open);
    ready(me);
  } catch (e) {
    console.error(e);
    main.replaceChildren(h("div", { class: "page" },
      h("p", { role: "alert" }, "Não foi possível abrir esta tela. Verifique a internet. Sem ela, só abrem Hoje, a Semana, as notas, os planos destas semanas e as chamadas de hoje em diante ou por fazer."),
      h("button", { class: "button primary", onclick: () => place.reload() }, "Tentar de novo")));
  }
}
open();

// Ao voltar atrás, o navegador pode mostrar a página como estava.
addEventListener("pageshow", (event) => event.persisted && place.reload());
