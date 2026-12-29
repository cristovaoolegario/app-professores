// Os pareceres de uma turma num período: quem falta e baixar em Word.
import { noteCount } from "./anotar.js";
import { api } from "./api.js";
import { isoDate } from "./dates.js";
import { dialog, select } from "./dialog.js";
import { fill, h } from "./dom.js";
import { place } from "./lugar.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { termWord } from "./periodos.js";

const decimal = new Intl.NumberFormat("pt-BR", { minimumFractionDigits: 1, maximumFractionDigits: 2, useGrouping: false });
export const show = (value) => decimal.format(value / 100);
export const isReady = (row) => Boolean(row.report?.ready);
export const isDraft = (row) => Boolean(row.report?.body) && !row.report.ready;
const lessons = (n) => (n === 1 ? "1 aula" : `${n} aulas`);

// load lê o que as duas telas usam, ou mostra porque não há nada para ver.
export async function load(main, me) {
  const [, , ws, , courseId] = place.path.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  if (!group) {
    message(main, "Pareceres", "Esta turma não existe, ou não tem acesso a ela.");
    return undefined;
  }
  const all = (await api("GET", `${space}/terms`)).filter((t) => t.school_year === group.school_year);
  const today = isoDate(new Date());
  const terms = all.filter((t) => t.starts_on <= today);
  const asked = new URLSearchParams(place.search).get("periodo");
  const term = terms.find((t) => String(t.number) === asked) ?? terms.at(-1);
  const word = termWord(all);
  const base = `/espacos/${ws}/materias/${courseId}`;
  const rowsOf = (t) => api("GET", `${space}/courses/${courseId}/reports/${t.id}`);
  const c = { ws, space, workspace, course, group, terms, term, word, base, rowsOf, today, mine: course.teacher_id === me.id,
    name: (t) => `${t.number}º ${word}`, link: (row) => `${base}/pareceres/${row.student_id}?periodo=${term.number}` };
  c.head = (options) => courseHead({ screen: "Pareceres", base, name: group.name, subject: course.subject,
    school: schoolName(group.school_name, workspace), students: course.students, ...options });
  return c;
}

// numbersText é a linha dos números na folha; no Word, escreve-a internal/report.
const numbersText = ({ average, missed, given }) => [average !== null && `Média: ${show(average)}.`,
  given > 0 && (missed ? `Faltas: ${missed} de ${lessons(given)}.` : `Sem faltas em ${lessons(given)}.`)].filter(Boolean).join(" ");

function download(c, rows) {
  const ready = rows.filter(isReady);
  const left = rows.length - ready.length;
  const [first] = ready;
  if (!first) {
    dialog("Baixar em Word", h("p", {}, "Ainda nenhum parecer está pronto. Aqui baixam-se só os prontos.")).classList.add("sheet");
    return;
  }
  const numbers = h("input", { type: "checkbox", checked: true });
  const school = c.group.school_name ?? (c.workspace.kind === "personal" ? "" : c.workspace.name);
  const files = [["folhas", "Uma folha por aluno", "Para entregar às famílias"], ["seguidos", "Todos seguidos", "Para a secretaria ou o conselho"]];
  const links = files.map(([key, name]) => h("a", { class: "button", download: true, "aria-label": `Baixar: ${name}` }, "Baixar"));
  const line = h("p");
  const update = () => {
    links.forEach((a, i) => a.setAttribute("href", `/api${c.space}/courses/${c.course.id}/reports/${c.term.id}/${files[i][0]}.docx${numbers.checked ? "?numeros=sim" : ""}`));
    line.textContent = numbers.checked ? numbersText(first) : "";
  };
  numbers.addEventListener("change", update);
  update();
  const el = dialog("Baixar em Word", h("div", { class: "report-files" },
    h("div", {},
      h("p", { class: "muted" }, `${c.group.name}, ${c.name(c.term)}. ${ready.length === 1 ? "Entra o único pronto" : `Entram os ${ready.length} prontos`}${left ? `; ${left === 1 ? "1 fica" : `${left} ficam`} de fora` : ""}.`),
      h("label", { class: "check" }, numbers, "Pôr a média e as faltas em cada parecer"),
      h("ul", { class: "downloads" }, files.map(([, name, about], i) => h("li", {}, h("span", {}, h("strong", {}, name), h("small", {}, about)), links[i])))),
    h("article", { class: "paper pc-only", "aria-label": "Exemplo da folha" }, school && h("p", {}, h("strong", {}, school)),
      h("p", {}, `${c.course.subject}, ${c.group.name}, ${c.name(c.term)} de ${c.group.school_year}`), h("p", { class: "who" }, first.name), line,
      h("p", { class: "text" }, first.report.body), h("p", { class: "signed" }, [first.report.author, c.course.subject].filter(Boolean).join(", ")))));
  el.classList.add("sheet", "wide");
}

export async function open(main, me) {
  const c = await load(main, me);
  if (!c) return;
  if (!c.term) {
    fill(main, h("div", { class: "roster" }, c.head({ tabs: true }), h("section", { class: "card" },
      h("p", {}, `Os pareceres são por bimestre ou trimestre, e ainda nenhum começou em ${c.group.school_year}. `, h("a", { href: `${c.base}/notas` }, "Ver as datas em Notas"), "."))));
    return;
  }
  let rows = await c.rowsOf(c.term);
  let ready = !c.mine || (rows.length > 0 && rows.every(isReady));
  const body = h("section", { class: "card reports", "aria-label": "Pareceres" });
  const error = h("p", { class: "alert", role: "alert" });
  const period = select(c.terms.map((t) => [t.id, c.name(t)]), c.term.id);
  period.setAttribute("aria-label", "Período");
  let turn = 0;
  period.addEventListener("change", async () => {
    const mine = ++turn;
    const term = c.terms.find((t) => t.id === period.value);
    error.textContent = "";
    try {
      const next = await c.rowsOf(term);
      if (mine !== turn) return; // já escolheu outro
      rows = next;
      c.term = term;
      c.link = (row) => `${c.base}/pareceres/${row.student_id}?periodo=${term.number}`;
      place.rename(`?periodo=${term.number}`);
      draw();
    } catch (e) {
      if (mine !== turn) return;
      period.value = c.term.id;
      error.textContent = e.message;
    }
  });
  const filters = [false, true].map((value) => h("button", { type: "button", onclick: () => {
    ready = value;
    draw();
  } }));
  const progress = h("strong");
  const bar = h("div", { class: "progress", "aria-hidden": "true" }, h("span"));
  const list = h("div");

  const action = (row) => (isReady(row) ? "Ler" : !c.mine ? "" : isDraft(row) ? "Continuar" : "Escrever");
  const grade = ({ average }) => h("strong", { class: average === null ? "muted" : average >= c.pass ? "good" : "bad" }, average === null ? "–" : show(average));
  const draft = (row) => isDraft(row) && h("span", { class: "tag bare" }, "Rascunho");
  const line = (row) => {
    const content = [h("span", { class: "what" }, h("strong", {}, row.name),
      h("small", {}, row.average === null ? "Sem notas" : grade(row), `, ${row.missed ? `${row.missed} ${row.missed === 1 ? "falta" : "faltas"}` : "sem faltas"}`,
        c.mine && `, ${row.notes ? noteCount(row.notes) : "sem anotações"}`)), draft(row) || (action(row) && h("span", { class: "go" }, action(row)))];
    return h("li", {}, action(row) ? h("a", { href: c.link(row), "aria-label": `${action(row)} o parecer de ${row.name}` }, content) : h("div", {}, content));
  };
  const cells = (row) => h("tr", {}, h("td", { class: "number" }, String(row.roll_number)), h("th", { scope: "row" }, row.name),
    h("td", {}, grade(row)), h("td", {}, row.missed ? String(row.missed) : h("span", { class: "muted" }, "Nenhuma")),
    c.mine && h("td", {}, row.notes ? String(row.notes) : ""),
    h("td", {}, h("span", { class: "state" }, draft(row), action(row) && h("a", { href: c.link(row), "aria-label": `${action(row)} o parecer de ${row.name}` }, action(row)))));

  function draw() {
    const done = rows.filter(isReady).length;
    progress.textContent = `${done} de ${rows.length} prontos`;
    bar.firstChild.style.setProperty("width", `${rows.length ? (100 * done) / rows.length : 0}%`);
    [`Por fazer (${rows.length - done})`, `Prontos (${done})`].forEach((text, i) => {
      filters[i].textContent = text;
      filters[i].setAttribute("aria-pressed", String(Boolean(i) === ready));
    });
    const seen = rows.filter((row) => isReady(row) === ready);
    fill(list, seen.length ? [h("ul", { class: "people phone-only" }, seen.map(line)),
      h("table", { class: "pc-only" }, h("thead", {}, h("tr", {}, h("th", { scope: "col", class: "number" }, "Nº"), h("th", { scope: "col" }, "Aluno"),
        h("th", { scope: "col" }, "Média"), h("th", { scope: "col" }, "Faltas"), c.mine && h("th", { scope: "col" }, "Anotações"), h("th", { scope: "col" }, "Parecer"))),
      h("tbody", {}, seen.map(cells)))]
      : h("p", { class: "muted" }, !rows.length ? "Ainda não há alunos." : ready ? "Ainda nenhum está pronto." : "Todos os pareceres estão prontos."));
  }
  c.pass = (await api("GET", c.space)).pass_mark;
  draw();
  fill(body, h("div", { class: "report-tools" }, period, h("div", { class: "report-progress" }, progress, bar),
    h("div", { class: "views", role: "group", "aria-label": "Quais mostrar" }, filters),
    h("button", { class: "button", type: "button", onclick: () => download(c, rows) }, "Baixar em Word")), error, list);
  fill(main, h("div", { class: "roster" }, c.head({ tabs: true }), body));
}
