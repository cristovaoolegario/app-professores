// Escrever uma prova. No PC, o papel ao lado muda com o que se escreve.
import { api } from "./api.js";
import { isoDate, longDay, shortDay, weekday } from "./dates.js";
import { dialog, field, input } from "./dialog.js";
import { fill, h, icon } from "./dom.js";
import { place } from "./lugar.js";
import { courseHead, findCourse, message, schoolName } from "./materia.js";
import { plain } from "./notas.js";
import { termWord } from "./periodos.js";
import { ruler } from "./planos.js";
import { countText, examDialog } from "./provas.js";
import { balance, drawing, fresh, kinds, paper, pointsText, sumOf, tidy, unfinished, views } from "./questoes.js";

const list = new Intl.ListFormat("pt-BR", { type: "conjunction" });
const button = (props, ...children) => h("button", { type: "button", ...props }, ...children);
const area = (value, props) => {
  const el = h("textarea", { rows: "2", maxlength: "2000", ...props });
  el.value = value;
  return el;
};

export async function open(main, me) {
  const [, , ws, , courseId, , id] = place.path.split("/");
  const space = `/workspaces/${ws}`;
  const workspace = me.workspaces.find((w) => w.id === ws);
  const { course, group } = workspace ? await findCourse(space, courseId) : {};
  const exam = group && await api("GET", `${space}/exams/${id}`).catch((e) => {
    if (e.status !== 404) throw e;
  });
  if (exam?.course_id !== courseId) {
    message(main, "Prova", "Esta prova não existe, ou não tem acesso a ela.");
    return;
  }
  // A API não envia a metade vazia de um par.
  for (const o of exam.questions.flatMap((q) => (q.kind === "match" ? q.options : []))) o.pair ??= "";
  const base = `/espacos/${ws}/materias/${courseId}`;
  const c = {
    main, ws, space, base, course, group, exam, path: `${space}/exams/${id}`,
    put: `${space}/courses/${courseId}/exams/${id}`,
    school: group.school_name ?? (workspace.kind === "personal" ? "" : workspace.name),
    head: h("div", { class: "pc-only" }, courseHead({ screen: "Provas", base, name: group.name, subject: course.subject,
      school: schoolName(group.school_name, workspace), students: course.students })),
  };
  document.body.classList.add("task"); // no celular, o rodapé toma o lugar do menu
  if (course.teacher_id === me.id) edit(c);
  else view(c);
}

// bar é o topo da prova; no celular, toma o lugar do topo da turma.
function bar(c, ...tools) {
  const title = h("h1");
  const small = h("p", { class: "phone-only" });
  const large = h("p", { class: "pc-only" });
  const update = () => {
    const { topic, held_on: day, max_score } = c.exam;
    title.textContent = topic;
    small.textContent = `${c.group.name}, ${day ? `${weekday(day)}, ${shortDay(day)}` : "ainda sem dia"}, vale ${plain(max_score)}`;
    large.textContent = `${day ? longDay(day) : "Ainda sem dia"}, vale ${plain(max_score)}`;
  };
  update();
  const element = h("header", { class: "exam-bar" }, h("a", { class: "arrow", href: `${c.base}/provas`, "aria-label": "Voltar para as provas" }, icon("previous")),
    h("div", {}, title, small, large), tools);
  return { element, update };
}

// sheets é o papel, com os botões para escolher a folha.
function sheets(c, read) {
  let seen = "prova";
  const sheet = h("div");
  const picks = views.map(([key, name]) => button({ onclick: () => {
    seen = key;
    update();
  } }, name));
  function update() {
    views.forEach(([key], i) => picks[i].setAttribute("aria-pressed", String(key === seen)));
    const { topic, held_on: day } = c.exam;
    fill(sheet, paper({ ...read(), topic, view: seen, school: c.school,
      about: [c.course.subject, c.group.name, day && `${day.slice(8)}/${day.slice(5, 7)}/${day.slice(0, 4)}`].filter(Boolean).join(", ") }));
  }
  update();
  return { element: h("aside", { class: "sheets", "aria-label": "No papel" }, h("div", { class: "views", role: "group", "aria-label": "O que ver" }, picks), sheet), update };
}

const about = { prova: "Para imprimir e distribuir", "versao-b": "As mesmas questões em outra ordem", gabarito: "Respostas das duas versões, só para você" };

const downloads = (c) => h("ul", { class: "downloads" }, views.map(([key, name]) => h("li", {},
  h("span", {}, h("strong", {}, name), h("small", {}, about[key])),
  h("a", { class: "button", href: `/api${c.path}/${key}.docx`, download: true, "aria-label": `Baixar ${name}` }, "Baixar"))));

// view é a prova de uma matéria de outra pessoa, para a coordenação: só se lê.
function view(c) {
  fill(c.main, h("div", { class: "exam" }, c.head, bar(c).element,
    h("div", { class: "exam-body reading" }, sheets(c, () => ({ questions: c.exam.questions })).element,
      h("section", { class: "card" }, h("h2", {}, "Baixar em Word"), downloads(c)))));
}

// question é uma questão no formulário. Só uma está aberta de cada vez.
function question(data, { changed, open: show, move, remove }) {
  const q = { data };
  const number = h("span", { class: "number" });
  const name = h("strong");
  const worth = h("span", { class: "points" });
  const line = button({ class: "question-line", "aria-expanded": "false", onclick: () => {
    show(q);
    q.focus();
  } }, number, h("span", { class: "what" }, name, h("small", {}, kinds[data.kind].name)), worth);

  const heading = h("strong");
  const amount = h("strong", { class: "amount", "aria-live": "polite" });
  const change = (points) => () => {
    data.points = Math.min(100_000, Math.max(50, points(data.points)));
    changed();
  };
  const less = button({ class: "square", onclick: change((p) => Math.ceil(p / 50) * 50 - 50) }, "−");
  const more = button({ class: "square", onclick: change((p) => Math.floor(p / 50) * 50 + 50) }, "+");
  const up = button({ class: "square", onclick: () => move(q, -1) }, icon("up"));
  const down = button({ class: "square", onclick: () => move(q, 1) }, icon("down"));
  const gone = button({ class: "link remove", onclick: () => remove(q) }, "Tirar");
  const body = h("div", { class: "question-body" });
  const fields = h("div", { class: "question-fields" },
    h("div", { class: "question-head" }, h("p", {}, heading, h("small", {}, kinds[data.kind].name)), h("div", { class: "stepper" }, less, amount, more)),
    body, h("div", { class: "step-moves" }, up, down, gone));

  const write = (el, target, key) => {
    el.addEventListener("input", () => {
      target[key] = el.value;
      changed();
    });
    return el;
  };
  const cell = (o, key, label, props) => write(input({ "aria-label": label, maxlength: "300", autocomplete: "off", ...props }, o[key]), o, key);
  const letter = (i) => "ABCDE"[i];
  let keyOpen = Boolean(data.solution || data.options.some((o) => o.mistake));

  const options = {
    choice: () => h("div", { class: "options", role: "group", "aria-label": "Alternativas" },
      h("p", { class: "ends" }, h("strong", {}, "Alternativas"), h("small", {}, "Toque na letra da resposta certa")),
      data.options.map((o, i) => h("div", { class: "option" }, button({ class: "letter", "aria-pressed": String(Boolean(o.right)), "aria-label": `A resposta certa é a ${letter(i)}`, onclick: () => {
        data.options.forEach((x) => { x.right = x === o; });
        again(`.option:nth-of-type(${i + 1}) .letter`);
      } }, letter(i)), cell(o, "text", `Alternativa ${letter(i)}`)))),
    tf: () => h("div", { class: "options", role: "group", "aria-label": "Frases" }, h("p", {}, h("strong", {}, "Frases")),
      data.options.map((o, i) => h("div", { class: "option" }, cell(o, "text", `Frase ${i + 1}`), button({ class: "truth", "aria-pressed": String(Boolean(o.right)),
        "aria-label": `Frase ${i + 1}: ${o.right ? "verdadeira, mudar para falsa" : "falsa, mudar para verdadeira"}`, onclick: () => {
          o.right = !o.right;
          again(`.option:nth-of-type(${i + 1}) .truth`);
        } }, o.right ? "Verdadeira" : "Falsa")))),
    match: () => h("div", { class: "options", role: "group", "aria-label": "Pares" },
      h("p", {}, h("strong", {}, "Pares certos"), h("small", {}, "Na prova, a coluna da direita sai fora de ordem")),
      data.options.map((o, i) => h("div", { class: "option" }, cell(o, "text", `Esquerda ${i + 1}`), h("span", { class: "join", "aria-hidden": "true" }), cell(o, "pair", `Direita ${i + 1}`)))),
    fill: () => field("O que falta", write(input({ maxlength: "300", autocomplete: "off" }, data.answer), data, "answer")),
    open: () => {
      const count = h("strong", { class: "amount", "aria-live": "polite" });
      const step = (by, label, text) => button({ class: "square", "aria-label": label, onclick: () => {
        data.lines = Math.min(20, Math.max(1, data.lines + by));
        count.textContent = String(data.lines);
        changed();
      } }, text);
      count.textContent = String(data.lines);
      return [field("Resposta esperada", write(area(data.answer), data, "answer")),
        h("div", { class: "ends" }, h("strong", {}, "Linhas para responder"), h("div", { class: "stepper lines" }, step(-1, "Menos uma linha", "−"), count, step(1, "Mais uma linha", "+")))];
    },
  };

  const solution = () => {
    const title = data.kind === "choice" ? "Resolução e erros comuns" : "Resolução";
    if (!keyOpen) {
      return button({ class: "button key", "aria-expanded": "false", onclick: () => {
        keyOpen = true;
        again(".key-fields textarea");
      } }, h("span", {}, title), h("small", {}, "Só no gabarito"));
    }
    return h("div", { class: "key-fields" }, field("Resolução", write(area(data.solution), data, "solution")),
      data.kind === "choice" && data.options.map((o, i) => !o.right && h("div", { class: "mistake" }, h("strong", { "aria-hidden": "true" }, `Marcou ${letter(i)}`),
        cell(o, "mistake", `O que errou quem marcou ${letter(i)}`, { placeholder: "O que o aluno errou" }))));
  };

  // draw refaz os campos; again também devolve o foco a quem se carregou.
  function draw() {
    const { most, add } = kinds[data.kind];
    fill(body, field(data.kind === "fill" ? "Frase, com ___ no lugar do que falta" : "Enunciado", write(area(data.text), data, "text")), options[data.kind](),
      data.options.length < most && button({ class: "link more", onclick: () => {
        data.options.push({ text: "", ...(data.kind === "match" && { pair: "" }), ...(data.kind === "tf" && { right: true }) });
        again(".option:last-child input");
      } }, add), solution());
  }
  function again(focus) {
    draw();
    changed();
    body.querySelector(focus)?.focus();
  }

  q.row = h("li", {}, line, fields);
  q.focus = () => body.querySelector("textarea").focus();
  q.setOpen = (yes) => {
    if (yes && !body.hasChildNodes()) draw();
    line.hidden = yes;
    fields.hidden = !yes;
  };
  q.update = (n, last) => {
    number.textContent = String(n);
    heading.textContent = `Questão ${n}`;
    name.textContent = data.text.trim() || "Questão por escrever";
    worth.textContent = amount.textContent = pointsText(data.points);
    less.disabled = data.points <= 50;
    up.disabled = n === 1;
    down.disabled = last;
    for (const [el, label] of [[less, "Menos meio ponto na"], [more, "Mais meio ponto na"], [up, "Subir a"], [down, "Descer a"], [gone, "Tirar a"]]) {
      el.setAttribute("aria-label", `${label} questão ${n}`);
    }
  };
  q.focusMove = (by) => (by < 0 && !up.disabled ? up : by > 0 && !down.disabled ? down : up.disabled ? down : up).focus();
  return q;
}

function edit(c) {
  let items = [];
  let opened;
  let rev = c.exam.rev;
  let busy = false;
  const rows = h("ol", { class: "questions" });
  const line = h("div");
  const sum = h("p", { class: "sum", role: "status" });
  const none = h("p", { class: "muted" }, "Ainda sem questões. Adicione a primeira.");
  const error = h("p", { class: "alert", role: "alert" });
  const data = () => items.map((q) => q.data);
  const questions = () => data().map(tidy);
  const state = () => JSON.stringify(questions());

  function update() {
    const { max_score: worth } = c.exam;
    const total = sumOf(data());
    items.forEach((q, i) => {
      q.update(i + 1, i === items.length - 1);
      q.setOpen(q === opened);
    });
    none.hidden = items.length > 0;
    fill(line, ruler(`${plain(total)} de ${plain(worth)} pontos distribuídos`,
      [...items.map((q) => ({ minutes: q.data.points, kind: q === opened ? "past open" : "past" })), total < worth && { minutes: worth - total, kind: "free" }].filter(Boolean)));
    const { text, kind } = balance(worth, total);
    fill(sum, `${plain(total)} de ${plain(worth)} pontos `, h("strong", { class: kind }, text));
    page?.update();
  }
  const actions = {
    changed: () => update(),
    open: (q) => {
      opened = q;
      update();
    },
    move: (q, by) => {
      const i = items.indexOf(q);
      [items[i], items[i + by]] = [items[i + by], items[i]];
      rows.append(...items.map((x) => x.row));
      update();
      q.focusMove(by);
    },
    remove: (q) => {
      items = items.filter((x) => x !== q);
      q.row.remove();
      opened = undefined;
      update();
      add.focus();
    },
  };
  const put = (d) => {
    const q = question(d, actions);
    items.push(q);
    rows.append(q.row);
    return q;
  };
  const add = button({ class: "button add-question", onclick: () => {
    const el = dialog("Adicionar questão", h("ul", { class: "question-kinds" }, Object.entries(kinds).map(([kind, k]) => h("li", {}, button({ onclick: () => {
      const left = c.exam.max_score - sumOf(data());
      opened = put(fresh(kind, left > 0 ? left : 100));
      el.close();
      update();
      opened.focus();
    } }, drawing(k), h("span", {}, h("strong", {}, k.name), h("small", {}, k.about)))))));
    el.classList.add("sheet");
  } }, "Adicionar questão");

  // send grava a prova inteira: os dados e as questões.
  async function send(changes = {}) {
    const next = { ...c.exam, ...changes };
    const { topic, held_on, max_score } = next;
    const sent = state();
    rev = (await api("PUT", c.put, { topic, held_on, max_score, questions: JSON.parse(sent), base: rev })).rev;
    c.exam = next;
    saved = sent;
    top.update();
    update();
  }
  const saves = ["phone-only", "pc-only"].map((where) => button({ class: `button primary ${where}`, onclick: async () => {
    if (busy) return;
    busy = true;
    saves.forEach((s) => { s.disabled = true; });
    error.textContent = "";
    try {
      await send();
      await savedDialog(c, questions());
    } catch (e) {
      error.textContent = e.message;
      if (e.status === 412) {
        // Salvar outra vez, já avisado, fica com esta.
        error.textContent = "Esta prova mudou em outro aparelho. Salve de novo para ficar com o que está aqui, ou volte à lista para ver a outra.";
        rev = (await api("GET", c.path).catch(() => ({ rev }))).rev;
      }
    }
    busy = false;
    saves.forEach((s) => { s.disabled = false; });
  } }, "Salvar a prova"));
  const change = button({ class: "button", onclick: async () => {
    change.disabled = true;
    error.textContent = "";
    try {
      await examDialog({ space: c.space, course: c.course, group: c.group, exam: c.exam, send,
        remove: async () => {
          await api("DELETE", c.path);
          saved = undefined; // nada por gravar: não pergunta ao sair
          place.replace(`${c.base}/provas`);
        } });
    } catch (e) {
      error.textContent = e.message;
    }
    change.disabled = false;
  } }, h("span", { class: "phone-only" }, "Dados"), h("span", { class: "pc-only" }, "Mudar os dados"));

  c.exam.questions.forEach(put);
  opened = items[0];
  let saved = state();
  let page;
  const top = bar(c, change, saves[1]);
  page = sheets(c, () => ({ questions: questions(), current: items.indexOf(opened) }));
  page.element.classList.add("pc-only");
  update();
  fill(c.main, h("div", { class: "exam" }, c.head, top.element,
    h("div", { class: "exam-body" }, h("section", { class: "card", "aria-label": "Questões" },
      h("div", { class: "script-head" }, h("h2", {}, "Questões"), sum), line, none, rows, add), page.element),
    h("footer", { class: "plan-actions" }, error, saves[0])));

  addEventListener("beforeunload", (event) => {
    if (saved !== undefined && state() !== saved) event.preventDefault();
  });
}

// savedDialog abre depois de salvar: baixar em Word e pôr nas notas.
async function savedDialog(c, questions) {
  const { exam } = c;
  const { text, kind } = balance(exam.max_score, sumOf(questions));
  const missing = questions.flatMap((q, i) => (unfinished(q) ? [String(i + 1)] : []));
  const notices = [kind !== "even" && `${text}.`, missing.length > 0 && `Falta acabar ${missing.length === 1 ? "a questão" : "as questões"} ${list.format(missing)}.`].filter(Boolean);
  const grades = h("div", { class: "to-grades" });
  const el = dialog("Prova salva", h("p", { class: "muted" }, `${exam.topic}, ${countText(questions.length)}, vale ${plain(exam.max_score)}`),
    notices.length > 0 && h("p", { class: "plan-off" }, h("strong", {}, notices.join(" ")), " Pode baixar assim e acertar depois."),
    h("h3", {}, "Baixar em Word"), downloads(c), h("h3", {}, `Notas: ${c.group.name}`), grades);
  el.classList.add("sheet");

  const inGrades = (now) => {
    const same = now.graded_on === now.held_on && now.graded_max === now.max_score;
    fill(grades, h("p", { class: "in-grades", role: "status" }, h("span", {}, "A prova já está nas notas."), h("a", { href: `${c.base}/notas?avaliacao=${now.assessment_id}` }, "Abrir notas")),
      !same && h("p", { class: "muted" }, `Lá ${now.graded_on ? `está em ${shortDay(now.graded_on)}` : "não tem dia"} e vale ${plain(now.graded_max)}. Mudar a prova não muda as notas.`));
  };
  const load = async () => {
    const now = await api("GET", c.path); // a coluna pode ter sido apagada nas notas
    if (now.assessment_id) return inGrades(now);
    const terms = (await api("GET", `${c.space}/terms`)).filter((t) => t.school_year === c.group.school_year);
    const day = exam.held_on ?? isoDate(new Date());
    const term = terms.findLast((t) => t.starts_on <= day) ?? terms[0];
    if (!term) {
      return fill(grades, h("p", { class: "muted" }, `Ainda não há bimestres nem trimestres em ${c.group.school_year}. `, h("a", { href: `${c.base}/notas` }, "Defina-os em Notas"), "."));
    }
    const weight = input({ type: "number", min: "1", max: "100", required: true, inputmode: "numeric" }, "1");
    const error = h("p", { class: "alert", role: "alert" });
    const send = h("button", { class: "button primary" }, "Pôr nas notas");
    return fill(grades, h("p", { class: "muted" }, `Cria a coluna desta prova nas notas do ${term.number}º ${termWord(terms)},${exam.held_on ? ` em ${shortDay(exam.held_on)},` : ""} valendo ${plain(exam.max_score)}.`),
      h("form", { onsubmit: async (event) => {
        event.preventDefault();
        send.disabled = true;
        error.textContent = "";
        try {
          await api("PUT", `${c.path}/grades`, { term_id: term.id, weight: Number(weight.value) });
          c.exam.assessment_id = true;
          inGrades(await api("GET", c.path));
          grades.querySelector("a").focus();
        } catch (e) {
          error.textContent = e.message;
          send.disabled = false;
        }
      } }, field("Peso", weight), send), error);
  };
  try {
    await load();
  } catch (e) {
    fill(grades, h("p", { class: "alert", role: "alert" }, e.message));
  }
}
