import { api } from "./api.js";
import { deliverAssessment, removeAssessment, sendScore, showWaiting } from "./envio.js";
import { assessmentKey, entryKey, kindOf } from "./fila.js";
import { keep, waiting, waitingFor } from "./guardado.js";
import { isoDate, shortDay } from "./dates.js";
import { dialog } from "./dialog.js";
import { fill, h } from "./dom.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { editTerms, manages, termWord } from "./periodos.js";
import { place } from "./lugar.js";

// As notas andam em centésimos (750 = 7,5), como na API.
const decimal = new Intl.NumberFormat("pt-BR", { minimumFractionDigits: 1, maximumFractionDigits: 2, useGrouping: false });
const show = (value) => decimal.format(value / 100);
export const plain = (value) => String(value / 100).replace(".", ",");
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

// read devolve centésimos, null se estiver vazio e undefined se não for uma nota até max.
export function read(text, max) {
  const clean = text.trim();
  if (!clean) return null;
  if (!/^\d{1,4}([.,]\d{0,2})?$/.test(clean)) return undefined;
  const value = Math.round(Number(clean.replace(",", ".")) * 100);
  return value <= max ? value : undefined;
}

export async function open(main, me) {
  const [, , ws, , courseId] = place.path.split("/");
  const query = new URLSearchParams(place.search);
  const today = isoDate(new Date());
  const space = `/workspaces/${ws}`;
  const path = `${space}/courses/${courseId}`;

  const [{ course, group }, allTerms, settings] = await Promise.all([
    findCourse(space, courseId), api("GET", `${space}/terms`), api("GET", space),
  ]);
  if (!group) {
    message(main, "Notas", "Esta matéria não existe, ou não tem acesso a ela.");
    return;
  }
  const terms = allTerms.filter((t) => t.school_year === group.school_year);
  let [students, assessments, scoreRows] = await Promise.all([
    api("GET", `${path}/summary`), api("GET", `${path}/assessments`), api("GET", `${path}/scores`),
  ]);
  const active = students.filter((s) => !s.left_on);
  const mine = course.teacher_id === me.id;
  const word = termWord(terms);
  const pass = settings.pass_mark;

  const head = courseHead({
    screen: "Notas", name: group.name, subject: course.subject,
    school: schoolName(group.school_name, settings), students: active.length,
  });
  document.body.classList.add("task"); // no celular, o rodapé toma o lugar do menu
  const empty = (text, action) => fill(main, h("div", { class: "grades" }, head, h("p", { class: "hint" }, text), action));
  if (!terms.length) {
    const workspace = me.workspaces.find((w) => w.id === ws);
    empty(`Ainda não há bimestres nem trimestres em ${group.school_year}. É preciso defini-los antes das notas.`,
      manages(workspace) && h("button", {
        class: "button primary define", type: "button",
        onclick: () => editTerms({ workspace, year: group.school_year, onSaved: () => place.reload() }),
      }, "Definir bimestres"));
    return;
  }
  if (!students.length) {
    empty("Esta turma ainda não tem alunos.");
    return;
  }

  // Uma célula por avaliação e aluno: o que está no servidor e o que se quer lá. O
  // que se quer fica logo guardado no aparelho e só sai de lá quando o servidor o aceita.
  const cells = new Map();
  const keyOf = (c) => entryKey({ ws, assessment: c.assessment, student: c.student });
  let queue = new Map(); // o que falta enviar das notas desta matéria
  const cell = (assessment, student) => {
    const key = `${assessment} ${student}`;
    if (!cells.has(key)) cells.set(key, { assessment, student, saved: null, wanted: null, text: "" });
    return cells.get(key);
  };
  for (const s of scoreRows) {
    const c = cell(s.assessment_id, s.student_id);
    c.saved = c.wanted = s.value;
    c.text = plain(s.value);
  }
  for (const e of mine ? waiting().filter((x) => kindOf(x) === "score") : []) {
    if (!assessments.some((a) => a.id === e.assessment) || !students.some((s) => s.student_id === e.student)) continue;
    const c = cell(e.assessment, e.student);
    c.wanted = e.value;
    c.text = e.value === null ? "" : plain(e.value);
  }

  const due = (a) => a.kind === "regular" && a.held_on && a.held_on <= today;
  // Quem veio de outra turma não tem por lançar o que se fez antes de chegar.
  const expected = (a, s) => !s.counts_from || !a.held_on || a.held_on >= s.counts_from;
  const blank = (a, s) => expected(a, s) && cell(a.id, s.student_id).wanted === null;
  const missing = (list) => list.filter(due)
    .reduce((n, a) => n + active.filter((s) => blank(a, s)).length, 0);
  const inTerm = () => assessments.filter((a) => a.term_id === term?.id);

  let term; // undefined = o ano
  let selected; // a avaliação que se vê no celular
  let who; // o aluno de quem fala o rodapé do celular

  function choose(t, assessmentId) {
    term = t;
    const list = inTerm();
    selected = list.find((a) => a.id === assessmentId) ?? list.find((a) => missing([a])) ?? list.findLast(due) ?? list[0];
    who = active.find((s) => selected && blank(selected, s)) ?? active[0];
  }

  const asked = assessments.find((a) => a.id === query.get("avaliacao"));
  if (query.get("periodo") === "ano") choose(undefined);
  else choose(terms.find((t) => t.id === asked?.term_id)
    ?? terms.find((t) => String(t.number) === query.get("periodo"))
    ?? terms.findLast((t) => t.starts_on <= today) ?? terms[0], asked?.id);

  // A tabela é refeita quando muda o período ou a avaliação; ao gravar, só mudam os textos.
  let updates = [];
  const live = (el, update) => {
    updates.push(() => update(el));
    return el;
  };
  const update = () => updates.forEach((u) => u());

  const status = h("p", { class: "muted save-status", role: "status" });
  const problem = h("span", { role: "alert" });
  const retry = h("button", { class: "button", type: "button", onclick: () => cells.forEach((c) => c.failed && store(c)) }, "Tentar de novo");
  const trouble = h("div", { class: "trouble" }, problem, retry);
  const body = h("div", { class: "grades" });

  function report() {
    const all = [...cells.values()];
    const failed = all.filter((c) => c.failed).length;
    const busy = all.some((c) => c.busy);
    trouble.hidden = !failed;
    const text = failed ? `${plural(failed, "nota por salvar", "notas por salvar")}. Não há espaço neste aparelho para guardar.` : "";
    if (problem.textContent !== text) problem.textContent = text;
    status.textContent = busy ? "Salvando…" : queue.size ? "Guardado neste aparelho, por enviar." : !failed && all.some((c) => c.done) ? "Salvo." : "";
  }

  // store guarda no aparelho o último valor da célula e tenta enviá-lo já.
  async function store(c) {
    const key = keyOf(c);
    const before = waitingFor(key);
    if (!before && c.wanted === c.saved) return;
    const a = assessments.find((x) => x.id === c.assessment);
    c.failed = false;
    try {
      keep({
        user: me.id, ws, course_id: courseId, assessment: c.assessment, student: c.student,
        value: c.wanted, base: before ? before.base : c.saved, rev: crypto.randomUUID(),
        class_name: group.name, subject: course.subject, title: a.title, name: students.find((s) => s.student_id === c.student).name,
      });
    } catch {
      c.failed = true;
    }
    if (c.busy || c.failed) {
      report();
      return;
    }
    c.busy = true;
    report();
    try {
      while (waitingFor(key) && !waitingFor(key).problem) await sendScore(key);
    } catch {
      // Sem rede: fica na fila, e segue quando ela voltar.
    }
    c.busy = false;
    report();
    update();
    if (![...cells.values()].some((x) => x.busy)) await refresh();
  }

  function readQueue() {
    queue = new Map(waiting().filter((e) => e.assessment && e.course_id === courseId).map((e) => [entryKey(e), e]));
  }
  readQueue();
  // Depois da última que segue pela fila, as médias mudam. As recusadas não contam.
  let sent = false;
  function settle() {
    if (!sent || [...queue.values()].some((e) => !e.problem)) return;
    sent = false;
    refresh();
  }
  addEventListener("fila", () => {
    readQueue();
    report();
    update();
    settle();
  });
  addEventListener("enviada", ({ detail }) => {
    if (detail.course !== courseId) return;
    const c = [...cells.values()].find((x) => keyOf(x) === detail.key);
    if (c) {
      c.saved = detail.base;
      c.done = true;
      if (c.busy) return; // store trata do resto
    }
    sent = true;
    settle();
  });

  // As médias são do servidor: não contam o que ainda não lá chegou.
  const stale = (s) => queue.size > 0 && assessments.some((a) => {
    const c = cell(a.id, s.student_id);
    return !c.busy && (queue.has(keyOf(c)) || (c.wanted !== null && queue.has(assessmentKey(ws, a.id))));
  });

  // As médias são sempre as do servidor. Se chegar uma resposta antiga, ignora-a.
  let request = 0;
  async function refresh() {
    const id = ++request;
    try {
      const fresh = await api("GET", `${path}/summary`);
      if (id !== request) return;
      const byId = new Map(fresh.map((s) => [s.student_id, s]));
      students.forEach((s) => Object.assign(s, byId.get(s.student_id)));
      update();
    } catch {
      // A nota ficou salva; a média acerta-se na próxima.
    }
  }

  const termName = (t) => `${t.number}º ${word}`;
  const average = (s, t) => s.terms.find((x) => x.number === t.number);
  const grade = (value) => (value === null || value === undefined ? "–" : show(value));
  const tone = (value) => (value === null || value === undefined ? "" : value >= pass ? "good" : "bad");

  function situation(s) {
    if (stale(s)) return "Média por atualizar";
    const { average: now, remaining, needed, reachable, passed } = s.forecast;
    if (now === null) return "Sem notas ainda";
    if (!remaining) return passed ? `Fecha com ${show(now)}` : `Fica com ${show(now)}, abaixo de ${show(pass)}`;
    if (!needed) return `Já garantiu ${show(pass)}`;
    return reachable ? `Precisa de ${show(needed)} por ${word}` : "Só com recuperação";
  }

  function advice(s) {
    if (selected && read(cell(selected.id, s.student_id).text, selected.max_score) === undefined) return range(selected);
    if (stale(s)) return "Há mudanças guardadas neste aparelho. A média muda quando forem enviadas.";
    const current = average(s, term);
    if (current.average === null) return `Ainda sem notas neste ${word}.`;
    const before = terms.filter((t) => t.number < term.number && average(s, t).average !== null)
      .map((t) => `${termName(t)} ${show(average(s, t).average)}, `).join("");
    const text = `${before}agora ${show(current.average)}${current.pending ? " (parcial)" : ""}. `;
    const { remaining, needed, reachable } = s.forecast;
    if (!remaining || !needed || !reachable) return `${text}${situation(s)}.`;
    const left = remaining === 1 ? `no ${word} que falta` : `em cada um dos ${remaining} ${word}s que faltam`;
    return `${text}Precisa de ${show(needed)} ${left} para fechar com ${show(pass)}.`;
  }

  const range = (a) => `Use uma nota de 0 a ${plain(a.max_score)}, como 7,5.`;
  const about = (a) => [a.held_on && shortDay(a.held_on), a.kind === "recovery" ? "recuperação" : `peso ${a.weight}`,
    a.max_score !== 1000 && `vale ${plain(a.max_score)}`].filter(Boolean).join(", ");

  function input(a, s, inputs) {
    const c = cell(a.id, s.student_id);
    const field = h("input", {
      "aria-label": `${a.title}, ${s.name}`, inputmode: "decimal", enterkeyhint: "next", autocomplete: "off", maxlength: "7", disabled: !mine,
    });
    field.value = c.text;
    const paint = () => {
      const value = read(c.text, a.max_score);
      field.setAttribute("aria-invalid", String(value === undefined));
      field.className = value === undefined || c.failed ? "wrong"
        : value === null ? (due(a) && expected(a, s) ? "missing" : "") : tone((value * 1000) / a.max_score);
    };
    field.addEventListener("input", () => {
      c.text = field.value;
      const value = read(c.text, a.max_score);
      c.invalid = value === undefined;
      update();
    });
    // Só grava ao sair do campo ou com Enter: "1" pode ser o início de "10".
    field.addEventListener("change", () => {
      const value = read(c.text, a.max_score);
      if (value !== undefined) {
        field.value = c.text = value === null ? "" : plain(value);
        c.wanted = value;
        store(c);
      }
      update();
    });
    field.addEventListener("focus", () => {
      who = s;
      field.select();
      update();
    });
    field.addEventListener("keydown", (event) => {
      const step = { Enter: 1, ArrowDown: 1, ArrowUp: -1 }[event.key];
      if (!step) return;
      event.preventDefault();
      const next = inputs[inputs.indexOf(field) + step];
      if (next) next.focus();
      else if (event.key === "Enter") field.blur();
    });
    inputs.push(field);
    return live(field, paint);
  }

  const pendingText = (list) => {
    if (!list.some(due)) return "";
    const n = missing(list);
    return n ? `${n === 1 ? "Falta" : "Faltam"} ${plural(n, "nota", "notas")}` : "Tudo lançado";
  };
  const pending = (list, kind) => live(h("strong", { class: `pending ${kind}` }), (el) => {
    el.textContent = pendingText(list);
    el.classList.toggle("missing", missing(list) > 0);
  });

  const mean = (values) => {
    const list = values.filter((v) => v !== null && v !== undefined);
    return list.length ? Math.round(list.reduce((t, v) => t + v, 0) / list.length / 10) * 10 : null;
  };
  const shown = (s) => (term ? average(s, term).average : s.forecast.average);
  const below = () => {
    const n = active.filter((s) => shown(s) !== null && shown(s) < pass).length;
    return n ? `${plural(n, "aluno", "alunos")} abaixo de ${show(pass)}` : `Ninguém abaixo de ${show(pass)}`;
  };
  const classMean = () => (el) => { el.textContent = grade(mean(active.map(shown))); };

  function table(list) {
    const columns = list.map(() => []);
    const only = (a) => (a === selected ? "score" : "score other"); // no celular só se vê a escolhida
    const averageCell = (s, value, partial) => live(h("td", { class: "average" }), (el) => {
      fill(el, h("strong", { class: tone(value()) }, grade(value())), stale(s) ? h("small", {}, "por atualizar") : partial() && h("small", {}, "parcial"));
    });
    const rows = students.map((s) => {
      const left = Boolean(s.left_on);
      const row = h("tr", { class: left && "left" },
        h("td", { class: "number" }, String(s.roll_number)),
        h("th", { scope: "row" }, s.name, left && h("small", {}, "Saiu da turma"),
          !term && !left && live(h("small", { class: "phone-only" }), (el) => { el.textContent = situation(s); })),
        list.map((a, i) => h("td", { class: only(a) }, left ? cell(a.id, s.student_id).text || "–" : input(a, s, columns[i]))),
        !term && terms.map((t) => averageCell(s, () => average(s, t).average, () => average(s, t).average !== null && average(s, t).pending > 0))
          .map((td) => { td.classList.add("pc-only"); return td; }),
        term && averageCell(s, () => average(s, term).average, () => average(s, term).average !== null && average(s, term).pending > 0),
        h("td", { class: term ? "average pc-only" : "average" }, live(h("strong"), (el) => {
          el.textContent = grade(s.forecast.average);
          el.className = tone(s.forecast.average);
        })),
        live(h("td", { class: "situation pc-only" }), (el) => { el.textContent = left ? "" : situation(s); }));
      return left ? row : live(row, (el) => el.classList.toggle("current", Boolean(term) && s === who));
    });
    const span = 2 + (term ? list.length : 0);
    return h("div", { class: "table" }, h("table", {},
      h("thead", {}, h("tr", {},
        h("th", { scope: "col", class: "number" }, h("span", { class: "pc-only" }, "Nº")),
        h("th", { scope: "col" }, h("span", { class: "pc-only" }, "Aluno"), selected && pending([selected], "phone-only")),
        list.map((a) => h("th", { scope: "col", class: only(a) },
          h("span", { class: "phone-only" }, "Nota"),
          h("span", { class: "pc-only" }, mine
            ? h("button", { type: "button", "aria-label": `Editar ${a.title}`, onclick: () => edit(a) }, a.title) : a.title,
          h("small", {}, about(a))))),
        !term && terms.map((t) => h("th", { scope: "col", class: "average pc-only" }, termName(t))),
        term && h("th", { scope: "col", class: "average" }, "Média", h("span", { class: "pc-only" }, ` do ${word}`)),
        h("th", { scope: "col", class: term ? "average pc-only" : "average" }, "Média", h("span", { class: "pc-only" }, " do ano"), h("small", { class: "pc-only" }, "até agora")),
        h("th", { scope: "col", class: "situation pc-only" }, "Situação"))),
      h("tbody", {}, rows),
      h("tfoot", { class: "pc-only" }, h("tr", {},
        h("th", { scope: "row", colspan: String(span) }, "Média da turma"),
        !term && terms.map((t) => live(h("td", { class: "average" }), (el) => { el.textContent = grade(mean(active.map((s) => average(s, t).average))); })),
        term && live(h("td", { class: "average" }), classMean()),
        live(h("td", { class: "average" }), (el) => { el.textContent = grade(mean(active.map((s) => s.forecast.average))); }),
        live(h("td", { class: "situation" }), (el) => { el.textContent = below(); })))));
  }

  function render() {
    updates = [];
    const list = term ? inTerm() : [];
    const pick = (t, a) => {
      choose(t, a);
      const search = new URLSearchParams(term ? { periodo: term.number } : { periodo: "ano" });
      if (a) search.set("avaliacao", a);
      place.rename(`?${search}`);
      render();
    };
    const option = (t, text, label) => h("button", {
      type: "button", "aria-pressed": String(t === term), "aria-label": label,
      onclick: () => { pick(t); body.querySelector(".terms [aria-pressed=true]").focus(); },
    }, text);
    const create = (kind) => mine && term && h("button", { class: `button ${kind}`, type: "button", onclick: () => edit() }, "Nova avaliação");
    const copyButton = (kind) => h("button", { class: `button ${kind}`, type: "button", onclick: copy }, "Copiar notas");

    fill(body, head,
      h("div", { class: "bar" },
        h("div", { class: "terms", role: "group", "aria-label": "Período" },
          terms.map((t) => option(t, `${t.number}º ${word.slice(0, 3)}.`, termName(t))), option(undefined, "Ano", "Ano")),
        pending(list, "pc-only")),
      term && h("div", { class: "assessments phone-only", role: "group", "aria-label": "Avaliações" },
        list.map((a) => h("button", {
          type: "button", "aria-pressed": String(a === selected),
          onclick: () => { pick(term, a.id); body.querySelector(".assessments [aria-pressed=true]").focus(); },
        }, h("strong", {}, a.title), h("small", {}, about(a)))),
        mine && h("button", { type: "button", class: "new", onclick: () => edit() }, "Nova avaliação")),
      h("div", { class: "tools" }, create("primary pc-only"), copyButton("pc-only"),
        mine && list.length > 0 && h("button", { class: "button pc-only", type: "button", onclick: () => {
          const fields = [...body.querySelectorAll("td.score input")];
          (fields.find((f) => f.classList.contains("missing")) ?? fields[0])?.focus();
        } }, "Digitar uma por uma"),
        mine && selected && h("button", { class: "link phone-only", type: "button", onclick: () => edit(selected) }, "Editar avaliação"),
        status),
      trouble,
      list.length > 0 && live(h("p", { class: "tip pc-only" }), (el) => {
        const wrong = list.find((a) => active.some((s) => read(cell(a.id, s.student_id).text, a.max_score) === undefined));
        el.textContent = wrong ? `${wrong.title}: há uma nota fora do intervalo. ${range(wrong)}`
          : mine ? "Enter ou seta para baixo passa ao aluno seguinte. Tab passa à avaliação seguinte." : "Só quem dá a matéria lança notas.";
        el.classList.toggle("alert", Boolean(wrong));
      }),
      term && !list.length && h("p", { class: "hint" }, `Ainda não há avaliações neste ${word}.`),
      table(list),
      h("footer", { class: "phone-only" },
        term && who && list.length > 0 && h("div", { "aria-live": "polite" },
          live(h("p", { class: "who" }), (el) => { if (el.textContent !== who.name) el.textContent = who.name; }),
          live(h("p"), (el) => {
            const text = advice(who);
            if (el.textContent !== text) el.textContent = text;
          })),
        h("div", { class: "sum" }, h("p", {}, "Média da turma: ", live(h("strong"), classMean()), h("br"),
          live(h("span", { class: "below" }), (el) => { el.textContent = below(); })), copyButton("primary"))));
    report();
    update();
  }

  // edit cria uma avaliação no período que se vê, ou corrige a.
  function edit(a) {
    const field = (label, props) => {
      const el = h("input", props);
      return { el, label: h("label", {}, label, el) };
    };
    const title = field("Nome", { required: true, maxlength: "80", placeholder: "Prova bimestral" });
    const day = field("Data", { type: "date" });
    const weight = field("Peso", { type: "number", min: "1", max: "100", required: true, inputmode: "numeric" });
    const max = field("Vale até", { inputmode: "decimal", required: true, maxlength: "7" });
    title.el.value = a?.title ?? "";
    day.el.value = a ? a.held_on ?? "" : today >= term.starts_on && today <= term.ends_on ? today : "";
    weight.el.value = a?.weight ?? 1;
    max.el.value = plain(a?.max_score ?? 1000);
    const recovery = h("input", { type: "checkbox" });
    recovery.checked = a?.kind === "recovery";
    const taken = inTerm().some((x) => x !== a && x.kind === "recovery"); // uma recuperação por período
    const sync = () => { weight.label.hidden = recovery.checked; };
    recovery.addEventListener("change", sync);
    sync();

    const error = h("p", { class: "alert", role: "alert" });
    const send = h("button", { class: "button primary" }, a ? "Salvar" : "Criar");
    const given = a ? [...cells.values()].filter((c) => c.assessment === a.id && (c.saved !== null || c.wanted !== null)) : [];
    const used = given.length > 0;
    const tooLow = "Não deu certo. Já há notas lançadas acima desse valor.";
    const run = async (work) => {
      error.textContent = "";
      send.disabled = true;
      try {
        const id = await work();
        assessments = await api("GET", `${path}/assessments`);
        choose(term, id);
        el.close();
        render();
        await refresh();
      } catch (e) {
        error.textContent = e.status === 422 && used ? tooLow : e.message;
      }
      send.disabled = false;
    };
    const form = h("form", { onsubmit: (event) => {
      event.preventDefault();
      const top = read(max.el.value, 1_000_000);
      if (!title.el.value.trim()) error.textContent = "Escreva o nome da avaliação.";
      else if (!top) error.textContent = "Em “Vale até”, use um número maior que zero, como 10.";
      else if (given.some((c) => c.wanted > top)) error.textContent = tooLow;
      else {
        const data = {
          title: title.el.value.trim(), held_on: day.el.value || null, max_score: top,
          kind: recovery.checked ? "recovery" : "regular", weight: Number(weight.el.value),
        };
        run(async () => {
          // O ID nasce aqui: pode lançar notas nela antes de a internet voltar.
          const id = a?.id ?? crypto.randomUUID();
          const before = waitingFor(assessmentKey(ws, id));
          const { title, held_on, max_score, kind, weight } = a ?? {};
          const clash = await deliverAssessment({
            user: me.id, ws, course_id: courseId, assessment: id, term_id: term.id, data,
            base: before ? before.base : a ? { title, held_on, max_score, kind, weight } : null, class_name: group.name, subject: course.subject,
          });
          if (clash) showWaiting(() => place.reload());
          return id;
        });
      }
    } },
    title.label, h("div", { class: "pair" }, day.label, weight.label, max.label),
    (!taken || recovery.checked) && h("label", { class: "check" }, recovery, `É a recuperação do ${word}`),
    error, send,
    a && (used ? h("p", { class: "muted" }, "Para apagar a avaliação, apague primeiro as notas dela.")
      : h("button", { class: "button danger", type: "button", onclick: () => run(async () => {
        await removeAssessment(ws, a.id);
      }) }, "Apagar avaliação")));
    const el = dialog(a ? "Editar avaliação" : `Nova avaliação do ${termName(term)}`, form);
    title.el.focus();
  }

  function copy() {
    const number = (value) => (value === null || value === undefined ? "" : show(value));
    const options = [
      ...(term ? [[`Média do ${termName(term)}`, (s) => number(average(s, term).average)]]
        : terms.map((t) => [`Média do ${termName(t)}`, (s) => number(average(s, t).average)])),
      ["Média do ano até agora", (s) => number(s.forecast.average)],
      ...(term ? inTerm().map((a) => [a.title, (s) => number(cell(a.id, s.student_id).wanted)]) : []),
    ];
    const what = h("select", { id: "copy-what" }, options.map(([name], i) => h("option", { value: String(i) }, name)));
    if (!term) what.value = String(options.length - 1);
    const how = h("select", { id: "copy-how" }, h("option", { value: "only" }, "Só as notas, uma por linha"), h("option", { value: "name" }, "Nome e nota"));
    const text = h("textarea", { rows: "8", readonly: true, "aria-label": "Notas para copiar" });
    const button = h("button", { class: "button primary", type: "button", onclick: async () => {
      try {
        await navigator.clipboard.writeText(text.value);
        button.textContent = "Copiado";
      } catch {
        text.select(); // sem permissão, fica selecionado para copiar à mão
        button.textContent = "Selecionado: copie com Ctrl+C";
      }
    } });
    const write = () => {
      const value = options[Number(what.value)][1];
      text.value = students.map((s) => {
        const v = s.left_on ? "" : value(s);
        return how.value === "name" ? `${s.name}\t${v}` : v;
      }).join("\n");
      button.textContent = "Copiar";
    };
    what.addEventListener("change", write);
    how.addEventListener("change", write);
    write();
    dialog("Copiar notas", h("div", {}, h("label", { for: "copy-what" }, "O que copiar"), what),
      h("div", {}, h("label", { for: "copy-how" }, "Como"), how),
      h("p", { class: "muted" }, "Na ordem da chamada. Quem saiu fica sem nota, para não desalinhar."),
      active.some(stale) && h("p", { class: "alert" }, "Há notas por enviar: as médias ainda não as contam."), text, button);
  }

  render();
  main.replaceChildren(body);

  addEventListener("beforeunload", (event) => {
    // Ao seguir um link, a última nota já vai a caminho; só avisa do que se perderia.
    const lost = (c) => c.failed || c.invalid || read(c.text, Infinity) !== c.wanted;
    if ([...cells.values()].some(lost)) event.preventDefault();
  });
}
