// Envia o que se fez neste aparelho, logo ou quando a internet voltar.
import { api, ApiError, isOffline } from "./api.js";
import { addDays, hour, isoDate, longDay, noClass, shortDay } from "./dates.js";
import { dialog } from "./dialog.js";
import { fill, h } from "./dom.js";
import { assessmentKey, entryKey, kindOf, kinds, sorted } from "./fila.js";
import { drop, keep, preparedKey, recall, remember, waiting, waitingFor } from "./guardado.js";

const wait = 10_000; // são pedidos pequenos: se demora mais, fica na fila
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;

const names = {
  attendance: ["chamada", "chamadas"], content: ["conteúdo de aula", "conteúdos de aula"],
  assessment: ["avaliação", "avaliações"], score: ["nota", "notas"],
};

// amount diz quantas são: "1 chamada e 3 notas".
export function amount(entries) {
  const parts = kinds.map((kind) => [entries.filter((e) => kindOf(e) === kind).length, ...names[kind]])
    .filter(([n]) => n).map(([n, one, many]) => plural(n, one, many));
  return [parts.slice(0, -1).join(", "), parts.at(-1)].filter(Boolean).join(" e ");
}

// Vale a pena tentar mais tarde: não chegou, ou o servidor é que falhou.
const later = (e) => !e.status || e.status >= 500 || e.status === 429;

// Um envio de cada vez, também entre separadores do navegador.
export const alone = (work, name = "envio") => (navigator.locks ? navigator.locks.request(name, work) : work());

// register cria a aula no servidor, ou encontra-a se já existir.
export async function register({ ws, course_id, day, starts_at, periods }) {
  const space = `/workspaces/${ws}`;
  try {
    return (await api("POST", `${space}/courses/${course_id}/lessons`, { held_on: day, starts_at, periods }, { wait })).id;
  } catch (e) {
    if (e.status !== 409) throw e;
    // Já foi registada noutro aparelho: usa essa.
    const { items } = await api("GET", `${space}/week?date=${day}`);
    const id = items.find((l) => l.course_id === course_id && l.day === day && l.starts_at.startsWith(starts_at))?.lesson_id;
    if (!id) throw isOffline() ? new ApiError("Sem conexão. Verifique a internet.") : e;
    return id;
  }
}

// note põe nas cópias o que o servidor acabou de aceitar. marks null = por fazer.
export async function note({ ws, course_id, day, starts_at }, lessonId, marks) {
  localStorage.removeItem(preparedKey); // as contas de faltas mudaram: guarda-as de novo
  const space = `/workspaces/${ws}`;
  const path = `${space}/week?date=${day}`;
  const week = await recall(path);
  const lesson = week?.items.find((l) => l.course_id === course_id && l.day === day && l.starts_at.startsWith(starts_at.slice(0, 5)));
  if (lesson) {
    lesson.lesson_id = lessonId;
    lesson.attendance_taken_at = marks && new Date().toISOString();
    await remember(path, week);
  }
  await remember(`${space}/lessons/${lessonId}/attendance`, { marks: marks ?? {} });
}

// send envia uma chamada da fila e tira-a de lá. Se entretanto a pessoa a
// mudou, a nova fica, a partir do que o servidor já tem.
async function send(entry) {
  const key = entryKey(entry);
  const id = entry.lesson_id ?? await register(entry);
  const { marks, base, force } = entry;
  await api("PUT", `/workspaces/${entry.ws}/lessons/${id}/attendance`, force ? { marks } : { marks, base }, { wait });
  await note(entry, id, marks);
  const now = waitingFor(key);
  if (now && now.rev !== entry.rev) keep({ ...now, base: marks, lesson_id: id });
  else drop(key);
  dispatchEvent(new CustomEvent("enviada", { detail: { key, id } }));
  return id;
}

export const conflict = "Esta chamada foi mudada noutro aparelho. Escolha com qual fica.";

// deliver guarda a chamada e tenta enviá-la já. Devolve o ID da aula, ou
// undefined se ficou na fila. Se o servidor a recusar, fica como estava.
export async function deliver(entry) {
  const key = entryKey(entry);
  const before = waitingFor(key);
  keep({ ...entry, rev: crypto.randomUUID(), at: new Date().toISOString() });
  return alone(async () => {
    const now = waitingFor(key);
    try {
      return await send(now);
    } catch (e) {
      if (later(e)) return undefined;
      if (e.status === 412) {
        keep({ ...now, problem: 412 });
        throw new Error(conflict);
      }
      if (before) keep(before);
      else drop(key);
      throw e;
    }
  });
}

// push envia uma entrada da fila, se ainda lá estiver. Cada uma espera só por si
// própria: podem ir várias ao mesmo tempo. Sem rede dá erro e ela fica; se o servidor
// a recusar, fica à espera da pessoa. work faz o pedido e acerta as cópias; devolve o
// que o servidor passou a ter (base) e o que as telas precisam de saber.
const push = (key, work) => alone(async () => {
  const entry = waitingFor(key);
  if (!entry || entry.problem) return;
  let done;
  try {
    done = await work(entry);
  } catch (e) {
    if (later(e)) throw e;
    const now = waitingFor(key);
    if (now?.rev === entry.rev) keep({ ...now, problem: e.status });
    return;
  }
  const now = waitingFor(key);
  if (now && now.rev !== entry.rev) keep({ ...now, ...done }); // mudou-a entretanto
  else if (now) drop(key);
  dispatchEvent(new CustomEvent("enviada", { detail: { key, course: entry.course_id, ...done } }));
}, `envio ${key}`);

// amend muda uma cópia guardada, uma alteração de cada vez.
const amend = (path, change) => alone(async () => {
  const data = await recall(path);
  if (data) await remember(path, change(data));
}, `cópia ${path}`);

// isNew diz se a avaliação ainda só existe neste aparelho.
const isNew = (ws, id) => waitingFor(assessmentKey(ws, id))?.base === null;

// keepalive: o pedido chega ao fim mesmo que se saia da página.
export const sendScore = (key) => push(key, async ({ ws, course_id, assessment, student, value, base, force }) => {
  if (isNew(ws, assessment)) {
    await sendAssessment(assessmentKey(ws, assessment));
    if (isNew(ws, assessment)) throw new ApiError("A avaliação ainda está por enviar.");
  }
  await api("PUT", `/workspaces/${ws}/assessments/${assessment}/scores/${student}`, force ? { value } : { value, base }, { wait, keepalive: true });
  await amend(`/workspaces/${ws}/courses/${course_id}/scores`, (rows) => {
    const others = rows.filter((r) => r.assessment_id !== assessment || r.student_id !== student);
    return value === null ? others : [...others, { assessment_id: assessment, student_id: student, value }];
  });
  return { base: value };
});

export const sendAssessment = (key) => push(key, async ({ ws, course_id, assessment, term_id, data, base, force }) => {
  const space = `/workspaces/${ws}`;
  const saved = base === null && !force
    ? await api("POST", `${space}/courses/${course_id}/assessments`, { id: assessment, term_id, ...data }, { wait })
    : await api("PATCH", `${space}/assessments/${assessment}`, force ? data : { ...data, base }, { wait });
  await amend(`${space}/courses/${course_id}/assessments`, (all) => sorted([...all.filter((a) => a.id !== assessment), saved]));
  return { base: data };
});

export const sendContent = (key) => push(key, async (entry) => {
  const space = `/workspaces/${entry.ws}`;
  const id = entry.lesson_id ?? await register(entry);
  const saved = await api("PATCH", `${space}/lessons/${id}`,
    { content_taught: entry.content, ...(entry.force ? {} : { base: entry.base }) }, { wait, keepalive: true });
  await amend(`${space}/courses/${entry.course_id}/lessons`, (all) => [...all.filter((l) => l.id !== id), saved]);
  return { base: entry.content, lesson_id: id };
});

const senders = { content: sendContent, assessment: sendAssessment, score: sendScore };

// deliverAssessment guarda a avaliação e tenta enviá-la já. Devolve true se outro
// aparelho a mudou. Se o servidor a recusar por outra razão, fica como estava.
export async function deliverAssessment(entry) {
  const key = entryKey(entry);
  const before = waitingFor(key);
  try {
    keep({ ...entry, rev: crypto.randomUUID() });
  } catch {
    throw new Error("Não há espaço neste aparelho para guardar.");
  }
  try {
    await sendAssessment(key);
  } catch {
    return false; // sem rede: fica na fila
  }
  const problem = waitingFor(key)?.problem;
  if (!problem || problem === 412) return problem === 412;
  if (before) keep(before);
  else drop(key);
  throw new ApiError(assessmentProblems[problem] ?? "Não deu certo. Tente de novo.", problem);
}

// discardAssessment tira da fila a avaliação e as notas dela.
function discardAssessment(id) {
  for (const e of waiting().filter((x) => x.assessment === id)) drop(entryKey(e));
}

// removeAssessment apaga-a. Se só existe neste aparelho, também sem internet.
export const removeAssessment = (ws, id) => alone(async () => {
  try {
    await api("DELETE", `/workspaces/${ws}/assessments/${id}`, undefined, { wait });
  } catch (e) {
    if (!isNew(ws, id) || (!later(e) && e.status !== 404)) throw e;
  }
  discardAssessment(id);
}, `envio ${assessmentKey(ws, id)}`);

// flush envia o que está à espera. Para à primeira falha de rede.
export const flush = () => alone(async () => {
  for (const kind of kinds) {
    for (const { problem, ...entry } of waiting().filter((e) => kindOf(e) === kind)) {
      // As que têm problemas esperam pela pessoa, e as notas de uma avaliação nova por ela.
      if (problem || (kind === "score" && isNew(entry.ws, entry.assessment))) continue;
      try {
        if (senders[kind]) await senders[kind](entryKey(entry));
        else await send(entry);
      } catch (e) {
        if (later(e)) return;
        const now = waitingFor(entryKey(entry));
        if (now) keep({ ...now, problem: e.status });
      }
    }
  }
});

// prepare guarda o que a chamada precisa, das aulas de hoje até ao fim da
// próxima semana e das que ficaram por fazer, e as notas de todas as matérias que a
// pessoa dá. De tempos a tempos chega.
export async function prepare(me) {
  const age = Date.now() - Number(localStorage.getItem(preparedKey) ?? 0);
  if (isOffline() || (age >= 0 && age < 10 * 60_000)) return;
  const now = new Date();
  const today = isoDate(now);
  for (const ws of me.workspaces) {
    const space = `/workspaces/${ws.id}`;
    const [courses, , , ...weeks] = await Promise.all([api("GET", `${space}/courses`), api("GET", `${space}/classes`), api("GET", space),
      ...[-7, 0, 7].map((n) => api("GET", `${space}/week?date=${isoDate(addDays(now, n))}`))]);
    const lessons = weeks.flatMap((w) => w.items).filter((l) => l.teacher_id === me.id && !noClass(l) && (l.day >= today || !l.attendance_taken_at));
    const taught = courses.filter((c) => c.teacher_id === me.id);
    if (taught.length) await api("GET", `${space}/terms`);
    for (const { id } of taught) {
      await Promise.all(["summary", "assessments", "scores"].map((what) => api("GET", `${space}/courses/${id}/${what}`)));
    }
    for (const course of courses.filter((c) => lessons.some((l) => l.course_id === c.id))) {
      const own = lessons.filter((l) => l.course_id === course.id);
      const path = `${space}/courses/${course.id}`;
      await Promise.all([api("GET", `${space}/classes/${course.class_id}/students`),
        own.some((l) => l.lesson_id) && api("GET", `${path}/lessons`),
        ...own.filter((l) => l.saved_at ?? (l.attendance_taken_at && !l.waiting)).map((l) => api("GET", `${space}/lessons/${l.lesson_id}/attendance`))]);
    }
  }
  if (!isOffline()) localStorage.setItem(preparedKey, String(Date.now()));
}

const lessonProblems = { 404: "A aula já não existe no servidor.", 403: "Já não dá esta matéria.", 409: "A aula está marcada como não dada." };
const assessmentProblems = {
  404: "A avaliação já não existe no servidor.", 403: "Já não dá esta matéria.", 409: "Já há uma recuperação neste período.",
  422: "Há notas lançadas acima do que ela vale agora, ou o período já não existe.",
};
const problems = {
  attendance: { ...lessonProblems, 412: "Foi mudada noutro aparelho. Escolha com qual fica.", 422: "Algum destes alunos já não está na turma." },
  content: { ...lessonProblems, 412: "O texto foi mudado noutro aparelho. Escolha com qual fica." },
  assessment: { ...assessmentProblems, 412: "Foi mudada noutro aparelho. Escolha com qual fica." },
  score: {
    404: "A avaliação já não existe no servidor.", 403: "Já não dá esta matéria.", 412: "Foi mudada noutro aparelho. Escolha com qual fica.",
    422: "A nota passa do que a avaliação vale agora, ou o aluno já não está na turma.",
  },
};
const grade = (value) => (value === null || value === undefined ? "sem nota" : (value / 100).toLocaleString("pt-BR", { minimumFractionDigits: 1 }));

function marksText(marks, names) {
  const away = Object.entries(marks).map(([id, mark]) => `${names[id] ?? "outro aluno"}${mark === "justified" ? " (justificada)" : ""}`);
  return away.length ? `faltou: ${away.join(", ")}` : "ninguém faltou";
}
const contentText = (text) => (text ? `“${text}”` : "sem nada escrito");
const assessmentText = (a) => [a.title, a.held_on ? shortDay(a.held_on) : "sem data", a.kind === "recovery" ? "recuperação" : `peso ${a.weight}`,
  `vale ${grade(a.max_score)}`].join(", ");

// heading, here e there dizem do que se trata, o que está neste aparelho e o que está no servidor.
const heading = (e) => {
  const what = { assessment: () => e.data.title, score: () => `${e.title}, ${e.name}` }[kindOf(e)] ?? (() => `${longDay(e.day)}, ${hour(e.starts_at)}`);
  return `${e.class_name}, ${e.subject}, ${what()}${kindOf(e) === "content" ? ", o que foi dado" : ""}`;
};
const here = (e) => ({
  attendance: () => marksText(e.marks, e.names), content: () => contentText(e.content),
  assessment: () => assessmentText(e.data), score: () => grade(e.value),
})[kindOf(e)]();

async function there(e) {
  const space = `/workspaces/${e.ws}`;
  const course = `${space}/courses/${e.course_id}`;
  switch (kindOf(e)) {
    case "score": {
      const all = await api("GET", `${course}/scores`);
      return grade(all.find((r) => r.assessment_id === e.assessment && r.student_id === e.student)?.value);
    }
    case "assessment": {
      await api("GET", `${course}/assessments`); // a resposta traz a deste aparelho; a cópia não
      return assessmentText((await recall(`${course}/assessments`)).find((a) => a.id === e.assessment));
    }
    case "content": {
      const all = await api("GET", `${course}/lessons`);
      return contentText(all.find((l) => l.held_on === e.day && l.starts_at.startsWith(e.starts_at.slice(0, 5))).content_taught);
    }
    default: {
      const { items } = await api("GET", `${space}/week?date=${e.day}`);
      const l = items.find((x) => entryKey({ ...x, ws: e.ws }) === entryKey(e));
      return l?.saved_at ? marksText((await api("GET", `${space}/lessons/${l.lesson_id}/attendance`)).marks, e.names) : "por fazer";
    }
  }
}

// showWaiting lista o que falta enviar, e deixa resolver o que o servidor recusou.
export async function showWaiting(onDone) {
  const list = h("ul", { class: "people" });
  const error = h("p", { class: "alert", role: "alert" });
  const el = dialog("Por enviar", h("p", { class: "muted" }, "Está guardado só neste aparelho. Vai sozinho quando houver internet, com o app aberto."), list, error);
  const attempt = (work) => async (event) => {
    event.target.disabled = true;
    error.textContent = "";
    try {
      await work();
      el.close();
      onDone();
    } catch (e) {
      error.textContent = e.message;
      event.target.disabled = false;
    }
  };
  const again = (entry, force) => attempt(async () => {
    const { problem: _old, ...clean } = entry;
    const push = senders[kindOf(entry)];
    if (push) {
      keep({ ...clean, force, rev: crypto.randomUUID() });
      await push(entryKey(entry)).catch(() => {});
      if (!waitingFor(entryKey(entry))) return;
      if (waitingFor(entryKey(entry)).problem) throw new Error("O servidor voltou a não aceitar.");
    } else if (await deliver({ ...clean, force })) return;
    throw new Error("Sem conexão. Fica guardada neste aparelho.");
  });
  // As notas sem problemas vão juntas, uma linha por avaliação.
  const calm = new Map();
  for (const e of waiting().filter((e) => kindOf(e) === "score" && !e.problem)) calm.set(e.assessment, [...(calm.get(e.assessment) ?? []), e]);
  const scores = [...calm.values()].map((all) => h("li", {}, h("div", { class: "waiting" },
    h("span", { class: "what" }, h("strong", {}, `${all[0].class_name}, ${all[0].subject}, ${all[0].title}`),
      h("small", {}, `Neste aparelho, ${all.map((e) => `${e.name}: ${grade(e.value)}`).join("; ")}.`)))));
  const rows = await Promise.all(waiting().filter((e) => kindOf(e) !== "score" || e.problem).map(async (e) => {
    const title = heading(e);
    const button = (text, kind, onclick) => h("button", { class: kind, type: "button", "aria-label": `${text}: ${title}`, onclick }, text);
    const clash = e.problem === 412;
    // Sem a avaliação, as notas dela que estão aqui não têm para onde ir.
    const whole = kindOf(e) === "assessment" && !clash;
    const lost = whole && e.problem ? waiting().filter((x) => x.assessment === e.assessment && x.student).length : 0;
    const discard = (text) => button(text, "button danger", attempt(async () => (whole ? discardAssessment(e.assessment) : drop(entryKey(e)))));
    // Sem rede escolhe-se na mesma, ou mais tarde.
    const other = clash && await there(e).catch(() => "não foi possível ver");
    return h("li", {}, h("div", { class: "waiting" },
      h("span", { class: "what" }, h("strong", {}, title), h("small", {}, `Neste aparelho, ${here(e)}.`),
        clash && h("small", {}, `No outro, ${other}.`),
        e.problem && h("small", { class: "clash" }, problems[kindOf(e)][e.problem] ?? "O servidor não aceitou."),
        lost > 0 && h("small", {}, `Se a apagar, ${plural(lost, "nota dela por enviar também se perde", "notas dela por enviar também se perdem")}.`)),
      h("div", { class: "data-buttons" }, clash ? [button("Ficar com esta", "button primary", again(e, true)), discard("Ficar com a outra")]
        : e.problem && [button("Tentar de novo", "button", again(e)), discard("Apagar deste aparelho")])));
  }));
  fill(list, rows, scores);
}

// watch mostra a faixa no topo e trata dos envios enquanto a página está aberta.
export function watch(bar, reload) {
  // Com internet, quase tudo segue num instante: a faixa só aparece se demorar. A
  // piscar, empurrava a página debaixo do dedo.
  let timer;
  const draw = () => {
    const revs = waiting().map((e) => e.rev);
    if (!bar.hidden || isOffline() || !revs.length || waiting().some((e) => e.problem)) paint();
    else timer ??= setTimeout(() => {
      timer = undefined;
      if (waiting().some((e) => revs.includes(e.rev))) paint();
      else draw();
    }, 1500);
  };
  const paint = () => {
    const all = waiting();
    const stuck = all.filter((e) => e.problem);
    const text = [
      isOffline() && "Sem internet, com o que ficou guardado.",
      stuck.length > 0 ? `${amount(stuck)} ${stuck.length === 1 ? "precisa" : "precisam"} da sua atenção.`
        : all.length > 0 && `${amount(all)} por enviar.`,
    ].filter(Boolean).join(" ");
    bar.hidden = !text;
    bar.classList.toggle("stuck", stuck.length > 0);
    fill(bar, h("span", {}, text), all.length > 0 && h("button", { type: "button", onclick: () => showWaiting(reload) }, "Ver"));
  };
  // Sem nada para enviar, um pedido pequeno diz se a internet voltou.
  const check = async () => {
    if (waiting().some((e) => !e.problem)) await flush();
    if (isOffline()) await api("GET", "/me").catch(() => {});
  };
  for (const event of ["rede", "fila", "storage"]) addEventListener(event, draw);
  addEventListener("online", () => setTimeout(check));
  document.addEventListener("visibilitychange", () => document.hidden || check());
  setInterval(check, 20_000);
  draw();
  check();
}
