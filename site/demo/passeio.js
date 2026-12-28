// A faixa da demonstração e o passeio guiado por cima das telas verdadeiras.
import { restart } from "./api.js";
import { free, guided, picture, start } from "./comeco.js";
import { fill, h } from "./dom.js";
import { place } from "./lugar.js";

const key = "demo-passeio";
const read = () => {
  try {
    return sessionStorage.getItem(key);
  } catch {
    return null;
  }
};
const write = (value) => {
  try {
    sessionStorage.setItem(key, value);
  } catch { /* sem permissão: o passeio recomeça em cada tela */ }
};

const main = document.getElementById("main");
const q = (selector) => [...main.querySelectorAll(selector)].find((el) => el.checkVisibility());
const all = (selector) => main.querySelectorAll(selector).length;
const course = "/espacos/colegio/materias/7a-matematica";
const lesson = `${course}/chamada?dia=2027-06-08&hora=10:20`;

// at: onde se passa. target: o que fica em destaque. done: já fez o que se
// pede; compara com o que havia quando o passo abriu (count).
const steps = [
  { at: start, target: ".hero", title: "A próxima aula, à frente de tudo", next: "Ir para a chamada",
    text: "São 10h05 de terça. O app já sabe a turma, a hora e a escola. Mais abaixo está o que ficou parado, como a chamada de ontem." },
  { at: lesson, target: ".students", title: "Toque em quem faltou",
    text: "Todos começam presentes. Experimente marcar uma falta.",
    done: () => all('.student[aria-pressed="true"]') > 0, after: "Marcada. O número ao lado do nome já conta esta falta." },
  { at: lesson, target: ".attendance footer", title: "Termine a chamada",
    text: "Um toque no botão azul e está feita.",
    done: () => q(".after"), after: "Feita. Aqui também dá para escrever o que foi dado, e desfazer se foi engano." },
  { at: `${course}/notas?avaliacao=7a-p4`, target: ".score input.missing", title: "Lance uma nota que falta",
    text: "Dois alunos ainda não têm nota na prova. Escreva 7,5 e aperte Enter.",
    count: () => all(".score input.missing"), done: (before) => all(".score input.missing") < before, after: "Salva. A média mudou logo, e o app diz quanto o aluno precisa nos próximos bimestres." },
  { at: "/semana", target: ".week-grid, .day-list", title: "Todas as escolas na mesma semana",
    text: "Duas escolas e as aulas particulares, juntas. Se duas aulas caírem na mesma hora, o app avisa." },
  { at: "/turmas", target: ".class-cards", title: "O que falta em cada turma",
    text: "Cada cartão mostra a próxima aula e o que está por fazer. Cada escola tem a sua média para passar e o seu limite de faltas." },
  { at: "/cobranca", target: ".bills li", title: "A conta das aulas particulares",
    text: "O total sai das aulas dadas. A Lia ainda deve abril, que já venceu. Cobrar abre uma mensagem pronta, com o Pix. Se já recebeu, marque como pago.",
    count: () => all(".bills.old > li"), done: (before) => all(".bills.old > li") < before, after: "Abril está pago. O dinheiro vai direto para você: o app só registra." },
];

const ring = h("div", { class: "tour-ring", "aria-hidden": "true", hidden: true });
const card = h("section", { class: "tour", "aria-label": "Passeio guiado", hidden: true });
let index = -1;
let before;
let target;
let finished = false;
let seen = false; // já levou o alvo para o meio da tela

function go(i, focus) {
  write(String(i));
  if (i < steps.length && steps[i].at !== place.path + place.search) place.go(steps[i].at);
  else open(i, focus);
}

function close() {
  write("fim");
  index = -1;
  card.hidden = ring.hidden = true;
}

function open(i, focus) {
  index = i;
  finished = seen = false;
  before = target = undefined;
  const step = steps[i];
  const last = !step;
  const button = (kind, text, onclick) => h("button", { class: `button ${kind}`, type: "button", onclick }, text);
  const title = h("h2", { tabindex: "-1" }, last ? "Agora explore sozinho" : step.title);
  fill(card,
    h("header", {}, h("p", {}, last ? "Fim do passeio" : `${i + 1} de ${steps.length}`),
      !last && h("button", { class: "tour-close", type: "button", onclick: close }, "Sair do passeio")),
    title,
    h("p", { class: "tour-text", "aria-live": "polite" }, last ? "Mude o que quiser: chamadas, notas, turmas, horário. As pessoas são inventadas e nada sai deste navegador." : step.text),
    h("div", { class: "tour-buttons" }, last
      ? [button("primary", "Explorar", () => { close(); place.go(start); }), button("", "Recomeçar do zero", again)]
      : [i > 0 && button("", "Voltar", () => go(i - 1, true)), button("primary", step.next ?? "Continuar", () => go(i + 1, true))]));
  card.hidden = false;
  look();
  if (focus) title.focus({ preventScroll: true });
}

function again() {
  restart();
  write("0");
  if (place.path === start) place.reload();
  else place.go(start);
}

// look acompanha a tela: encontra o alvo, vê se a pessoa já fez o que se pedia
// e põe o cartão do lado que não o tapa.
function look() {
  const step = steps[index];
  if (index < 0 || card.hidden) return;
  if (step) {
    const found = target?.isConnected && target.checkVisibility() ? target : q(step.target);
    if (found) {
      before ??= step.count?.() ?? 0;
      target = found;
      if (!seen) {
        seen = true;
        const { top, bottom } = target.getBoundingClientRect();
        const room = innerHeight - card.offsetHeight - 90;
        if (top < 50 || bottom > room) target.scrollIntoView({ block: bottom - top > room / 2 ? "start" : "center" });
      }
      if (!finished && step.done?.(before)) {
        finished = true;
        card.querySelector(".tour-text").textContent = step.after;
        card.classList.add("done");
      }
    }
  }
  if (!finished) card.classList.remove("done");
  draw();
}

function draw() {
  if (index < 0) return;
  const box = steps[index] && target?.isConnected ? target.getBoundingClientRect() : undefined;
  ring.hidden = !box;
  if (box) {
    for (const [name, value] of [["top", box.top - 6], ["left", box.left - 6], ["width", box.width + 12], ["height", box.height + 12]]) ring.style[name] = `${value}px`;
  }
  // Por cima do menu ou do rodapé do celular, que ficam presos em baixo.
  const wide = innerWidth >= 900;
  const bar = wide ? undefined : [document.querySelector(".app > nav"), q("footer")].find((el) => el?.checkVisibility() && el.getBoundingClientRect().bottom >= innerHeight - 1);
  const floor = innerHeight - (bar ? bar.offsetHeight : 0);
  const covers = box && box.bottom > floor - card.offsetHeight - 24 && box.top + Math.min(box.height, 120) > floor - card.offsetHeight - 24;
  card.classList.toggle("top", Boolean(!wide && covers));
  card.style.bottom = !wide && !covers ? `${innerHeight - floor + 12}px` : "";
}

function notice(text) {
  const el = h("p", { class: "demo-notice", role: "status" }, text);
  document.body.append(el);
  setTimeout(() => el.remove(), 4000);
}

if (picture) document.documentElement.classList.add("picture");
else {
  document.body.classList.add("demo");
  document.body.prepend(h("div", { class: "demo-bar" },
    h("p", {}, h("strong", {}, "Demonstração"), h("span", {}, " com pessoas inventadas")),
    h("button", { type: "button", onclick: () => go(0, true) }, "Passeio guiado"),
    h("a", { href: "../" }, "Sair")));
  document.body.append(ring, card);
  addEventListener("demo-aviso", (event) => notice(event.detail));
  new MutationObserver(look).observe(main, { childList: true, subtree: true, attributes: true, attributeFilter: ["class", "hidden", "aria-pressed"] });
  addEventListener("scroll", draw, { passive: true });
  addEventListener("resize", draw);

  if (guided) { // vem do botão da apresentação, mesmo depois de ter saído do passeio
    write("0");
    history.replaceState(null, "", location.pathname + location.hash); // recarregar não recomeça
  }
  const saved = free ? (write(read() ?? "fim"), read()) : read() ?? "0";
  // Quem foi passear por outra tela a meio do passeio pode voltar a ele pela faixa.
  const i = Number(saved);
  if (saved !== "fim" && saved !== null && (i >= steps.length || steps[i]?.at === place.path + place.search)) open(i);
}
