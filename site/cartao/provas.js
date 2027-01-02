// As provas do ensaio, inventadas, e o que cada aluno tem de marcar nelas.
import { dice, ways } from "./ensaio.js";
import { layOut } from "./folha.js";

const choice = (text, ...options) => ({ kind: "choice", points: 100, text, options: options.map((o) => ({ text: o })) });
const heading = { school: "Colégio Exemplo", about: "Matemática, 7º A, 02/06/2026" };

const fractions = [
  choice("Qual destas frações é equivalente a 2/3?", "3/4", "4/6", "2/6", "6/8", "5/6"),
  choice("Quanto é 1/4 + 2/4?", "3/8", "2/4", "1/2", "3/4", "1"),
  choice("Qual destas frações é a maior?", "5/6", "2/3", "1/2", "3/6", "1/3"),
  choice("Quanto é 3/5 de 20?", "8", "10", "12", "15", "4"),
  choice("Uma receita leva 3/4 de xícara de açúcar. Para fazer metade da receita, que quantidade de açúcar se deve usar?", "3/8 de xícara", "1/2 xícara", "6/4 de xícara", "1/4 de xícara"),
  choice("Por que 1/3 é maior do que 1/4?", "Porque 3 é menor do que 4, e quanto menor o denominador menor é cada parte do inteiro", "Porque o inteiro foi dividido em menos partes, e por isso cada parte é maior", "Porque os numeradores são iguais, e nesse caso as duas frações valem o mesmo"),
];

export const exams = [
  { name: "Prova bimestral, 8 questões", ...heading, title: "Prova bimestral: frações", paperPoints: true, questions: [
    ...fractions,
    { kind: "tf", points: 200, text: "Diga se cada frase é verdadeira (V) ou falsa (F).", options: ["1/2 é igual a 4/8", "2/5 é igual a 4/15", "3/9 é igual a 1/3", "3/4 é menor do que 1/2"].map((text) => ({ text })) },
    { kind: "open", points: 200, text: "Ana comeu 2/8 de uma pizza e Bruno comeu 1/4 de outra igual. Quem comeu mais? Explique.", lines: 3 },
  ] },
  { name: "Teste rápido, 5 questões", ...heading, title: "Teste rápido", paperPoints: false, questions: fractions.slice(0, 5) },
  { name: "Simulado, 20 questões e duas abertas", ...heading, title: "Simulado", paperPoints: true, questions: [
    ...Array.from({ length: 20 }, (_, i) => choice(`Quanto é ${i + 12} × ${(i % 7) + 3}?`, ...[0, -3, 4, 10, -10].slice(0, 4 + (i % 2)).map((d, _, list) => list[(list.indexOf(d) + i) % list.length]).map((d) => String((i + 12) * ((i % 7) + 3) + d)))),
    { kind: "open", points: 300, text: "Escreva um problema que se resolva com a conta 24 × 15, e resolva-o.", lines: 5 },
    { kind: "open", points: 100, text: "Explique como fez a conta.", lines: 3 },
  ] },
];

export const students = 40;
export const modes = ["box", "marks", "hand"];
const first = 1000; // os números abaixo são dos cartões

const made = new Map();
// sheets são as páginas de uma prova do ensaio, para uma maneira de a corrigir.
export function sheets(exam, mode) {
  const number = first + exam * 100 + modes.indexOf(mode) * 10;
  if (!made.has(number)) made.set(number, layOut(exams[exam], number, mode));
  return made.get(number);
}

// about diz de que prova é um número e como se corrige, e find onde está tudo na folha.
export const about = (number) => ({ exam: Math.floor((number - first) / 100), mode: modes[Math.floor((number % 100) / 10)], page: number % 10 });
export function find(number) {
  const { exam, mode } = about(number);
  return exams[exam] && mode ? sheets(exam, mode).find((p) => p.number === number) ?? null : null;
}

// truth diz o que o aluno com este número da chamada marca numa folha, um por grupo de círculos.
export function truth(number, student) {
  const { groups } = find(number);
  const random = dice(number * 50 + student);
  for (let i = 0; i < 5; i++) random();
  const pick = (list) => list[Math.floor(random() * list.length)];
  const names = (g) => g.options.map((o) => o.letter);
  const list = groups.map((g) => {
    const [ten, one] = String(student).padStart(2, "0");
    const chosen = g.kind === "call" ? [g.row ? one : ten] : g.kind === "points" && random() < 0.1 ? [] : [pick(names(g))];
    return { label: g.label, chosen };
  });
  const answers = groups.flatMap((g, i) => (g.kind === "answer" ? [i] : []));
  const special = answers.map((i) => [random(), i]).sort(([a], [b]) => a - b).map(([, i]) => i);
  const other = (i) => pick(names(groups[i]).filter((l) => !list[i].chosen.includes(l)));
  const turn = student % 3; // nas provas curtas, nem todos têm de tudo
  special.slice(0, Math.max(1, Math.floor(answers.length / 5))).forEach((i, n) => {
    const what = (n + turn) % 3;
    if (what === 0) list[i].erased = other(i);
    else if (what === 1) list[i].chosen = [];
    else {
      const pair = [list[i].chosen[0], other(i)];
      list[i].chosen = names(groups[i]).filter((l) => pair.includes(l));
    }
  });
  return { way: ways[(student - 1) % ways.length], list: list.map((l) => ({ ...l, marks: l.chosen.join("") })) };
}

// studentOf devolve o número da chamada, ou null se não houver a certeza.
export function studentOf({ groups, answers }) {
  const calls = answers.filter((_, i) => groups[i].kind === "call");
  return calls.every((a) => a.state === "one") ? Number(calls.map((a) => a.marks).join("")) : null;
}

// missing diz que páginas faltam a cada aluno de quem se leu alguma, quando a prova tem marcas em várias.
export function missing(cards) {
  const seen = new Map();
  for (const card of cards) {
    const { exam, mode, page } = about(card.number);
    const student = mode === "marks" && exams[exam] ? studentOf(card) : null;
    if (!student) continue;
    const key = `${exam} ${student}`;
    if (!seen.has(key)) seen.set(key, { exam, student, pages: new Set() });
    seen.get(key).pages.add(page);
  }
  return [...seen.values()].flatMap(({ exam, student, pages }) => {
    const out = sheets(exam, "marks").flatMap((_, i) => (pages.has(i) ? [] : [i + 1]));
    return out.length ? [{ exam: exams[exam].name, student, pages: out }] : [];
  });
}
