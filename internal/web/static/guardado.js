// O que fica neste aparelho para funcionar sem internet: cópias do que a API
// respondeu, para ler, e o que falta enviar. Tem nomes de alunos:
// guarda só o que Hoje, Semana, a chamada e as notas usam, por pouco tempo e de uma
// pessoa. As notas, só as das matérias que ela dá: quem coordena não as leva consigo.
import { addDays, isoDate, parse } from "./dates.js";
import { entryKey, kindOf, sorted } from "./fila.js";

const cacheName = "dados";
const longest = 14 * 24 * 60 * 60_000; // cópias mais velhas do que isto não servem
const queueKey = "chamadas"; // e o resto que falta enviar; o nome ficou de antes
const ownerKey = "dono";
export const preparedKey = "preparado"; // quando se guardou tudo o que a chamada e as notas precisam

const part = "/workspaces/[^/]+";
const kept = [
  "/me", part, `${part}/(courses|classes|terms)`, `${part}/week\\?date=.*`, `${part}/pending\\?date=.*`,
  `${part}/classes/[^/]+/students`, `${part}/courses/[^/]+/(summary|lessons|plans|assessments|scores)`, `${part}/lessons/[^/]+/attendance`,
].map((p) => new RegExp(`^${p}$`));

const store = () => globalThis.caches?.open(cacheName); // só existe em HTTPS e em localhost

const mondayOf = (iso) => isoDate(addDays(parse(iso), -((parse(iso).getDay() + 6) % 7)));

// A semana é a mesma em qualquer dia dela; o que está parado, o último que se viu.
const keyOf = (path) => `/guardado${path.replace(/week\?date=(.*)$/, (_, d) => `week/${mondayOf(d)}`).replace(/pending\?.*$/, "pending")}`;

// teaches diz se é esta pessoa que dá a matéria do endereço.
async function teaches(path) {
  const [, space, id] = path.match(/^(\/workspaces\/[^/]+)\/courses\/([^/]+)\//);
  const course = (await recall(`${space}/courses`))?.find((c) => c.id === id);
  return Boolean(course) && course.teacher_id === localStorage.getItem(ownerKey);
}

// remember guarda uma resposta. Falhar não importa: só faz falta sem internet.
export async function remember(path, data) {
  if (!kept.some((k) => k.test(path))) return;
  try {
    if (path === "/me") await own(data);
    const grades = /\/(summary|scores)$/.test(path);
    const taught = grades && await teaches(path);
    if (path.endsWith("/scores") && !taught) return;
    const body = grades && !taught ? data.map(({ student_id, absences }) => ({ student_id, absences })) : data;
    await (await store())?.put(keyOf(path), new Response(JSON.stringify(body), { headers: { "X-Guardado": String(Date.now()) } }));
  } catch (e) {
    console.warn("guardar", e);
  }
}

export async function recall(path) {
  if (!kept.some((k) => k.test(path))) return undefined;
  try {
    const saved = await (await store())?.match(keyOf(path));
    if (!saved || Date.now() - Number(saved.headers.get("X-Guardado")) > longest) return undefined;
    return await saved.json();
  } catch {
    return undefined;
  }
}

// own apaga as cópias de outra pessoa, as dos espaços de onde esta saiu e as antigas.
async function own(me) {
  if (localStorage.getItem(ownerKey) !== me.id) {
    localStorage.removeItem(preparedKey);
    await globalThis.caches?.delete(cacheName);
  }
  localStorage.setItem(ownerKey, me.id);
  const c = await store();
  for (const { url } of (await c?.keys()) ?? []) {
    const ws = new URL(url).pathname.match(/^\/guardado\/workspaces\/([^/]+)/)?.[1];
    const age = Date.now() - Number((await c.match(url))?.headers.get("X-Guardado"));
    if (age > longest || (ws && !me.workspaces.some((w) => w.id === ws))) await c.delete(url);
  }
}

// forget apaga o que é desta pessoa, ao sair e ao excluir a conta.
export async function forget() {
  write(Object.fromEntries(Object.entries(read()).filter(([, e]) => e.user !== localStorage.getItem(ownerKey))));
  localStorage.removeItem(ownerKey);
  localStorage.removeItem(preparedKey);
  await globalThis.caches?.delete(cacheName);
}

// --- O que falta enviar (fila.js). Em localStorage, que grava logo, mesmo a sair da página.

function read() {
  try {
    return JSON.parse(localStorage.getItem(queueKey)) ?? {};
  } catch {
    return {};
  }
}

function write(all) {
  localStorage.setItem(queueKey, JSON.stringify(all)); // sem espaço dá erro, e quem chama avisa
  dispatchEvent(new Event("fila"));
}

// waiting devolve o que falta enviar de quem está a usar o app. O de outra pessoa
// fica à espera de que ela volte a entrar.
export const waiting = () => Object.values(read()).filter((e) => e.user === localStorage.getItem(ownerKey));
export const waitingFor = (key) => waiting().find((e) => entryKey(e) === key);

export function keep(entry) {
  write({ ...read(), [entryKey(entry)]: entry });
}

export function drop(key) {
  const { [key]: _gone, ...rest } = read();
  write(rest);
}

// withWaiting mostra como feito o que ainda não chegou ao servidor.
export function withWaiting(path, data) {
  const pending = path.match(/^\/workspaces\/([^/]+)\/pending\?/)?.[1];
  if (pending) {
    const added = (a) => waiting().filter((e) => kindOf(e) === "score" && e.assessment === a.id && e.base === null && e.value !== null).length;
    return { ...data, assessments: data.assessments.map((a) => ({ ...a, missing: a.missing - added(a) })).filter((a) => a.missing > 0) };
  }
  const [, space, course] = path.match(/^\/workspaces\/([^/]+)\/courses\/([^/]+)\/assessments$/) ?? [];
  if (course) {
    const mine = waiting().filter((e) => kindOf(e) === "assessment" && e.ws === space && e.course_id === course);
    if (!mine.length) return data;
    const others = data.filter((a) => !mine.some((e) => e.assessment === a.id));
    return sorted([...others, ...mine.map((e) => ({ id: e.assessment, term_id: e.term_id, ...e.data }))]);
  }
  const ws = path.match(/^\/workspaces\/([^/]+)\/week\?/)?.[1];
  const own = ws ? waiting().filter((e) => e.ws === ws && kindOf(e) === "attendance") : [];
  if (!own.length) return data;
  return { ...data, items: data.items.map((l) => {
    const e = own.find((x) => entryKey(x) === entryKey({ ...l, ws }));
    return e ? { ...l, attendance_taken_at: e.at, saved_at: l.attendance_taken_at, waiting: true } : l;
  }) };
}
