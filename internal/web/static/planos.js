// O que as telas partilham sobre planos de aula.
import { endMinutes, hour, isoDate, minutes, noClass, nowMinutes, shortDay, weekday } from "./dates.js";
import { h } from "./dom.js";

const list = new Intl.ListFormat("pt-BR", { type: "conjunction" });

// titleOf é o nome da aula: o tema do plano, o assunto da aula extra ou a matéria.
export const titleOf = (l) => l.plan?.theme ?? l.topic ?? l.subject;

export const totalOf = (steps) => steps.reduce((sum, s) => sum + s.minutes, 0);

export const lengthOf = (l) => endMinutes(l) - minutes(l.starts_at);

export const clock = (mins) => `${Math.floor(mins / 60) % 24}:${String(mins % 60).padStart(2, "0")}`;

// "Tiras de papel" → "tiras de papel"; as siglas ficam como estão.
const lower = (s) => (/^\p{Lu}\p{Lu}/u.test(s) ? s : s[0].toLowerCase() + s.slice(1));

// script resume o roteiro: "10 min de retomada, 40 de exercícios e 10 de correção".
export const script = (steps) => list.format(steps.map((s, i) => `${s.minutes}${i ? "" : " min"} de ${lower(s.title)}`));

export const query = (l) => `dia=${l.day}&hora=${l.starts_at.slice(0, 5)}`;

export const over = (l, now) => l.day < isoDate(now) || (l.day === isoDate(now) && endMinutes(l) <= nowMinutes(now));

// unplanned diz se falta o plano de uma aula por dar.
export const unplanned = (l, now) => !l.plan && !l.attendance_taken_at && !noClass(l) && !over(l, now);

export const span = (l) => (l.ends_at ? `${hour(l.starts_at)} às ${hour(l.ends_at)}` : hour(l.starts_at));

// "Hoje, 09/06", ou "Quarta, 10/06"
export function dayText(day) {
  const name = weekday(day);
  return `${day === isoDate(new Date()) ? "Hoje" : name[0].toUpperCase() + name.slice(1)}, ${shortDay(day)}`;
}

// ruler desenha a aula numa régua: cada passo ocupa o tempo que tem.
export const ruler = (label, parts) => h("div", { class: "ruler", role: "img", "aria-label": label },
  parts.map(({ minutes: n, kind }) => h("span", { class: kind, css: { "flex-grow": String(n) } })));
