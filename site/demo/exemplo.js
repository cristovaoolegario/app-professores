// O ano da professora inventada da demonstração. Pessoas e escolas não existem.
import { addDays, isoDate, parse } from "./dates.js";

const today = isoDate(new Date());

// Sempre os mesmos números "ao acaso", para a demonstração ser igual para todos.
function dice(seed) {
  let s = seed;
  return () => {
    s = (s * 48271) % 2147483647;
    return s / 2147483647;
  };
}

const rules = { pass_mark: 600, recovery: "replace_if_higher", justified_counts: true, absence_limit_percent: 25, absence_warn_percent: 80 };

const holidays = [["Carnaval", "2027-02-08", "2027-02-10"], ["Sexta-feira Santa", "2027-03-26", "2027-03-26"], ["Tiradentes", "2027-04-21", "2027-04-21"],
  ["Corpus Christi", "2027-05-27", "2027-05-28"], ["Férias de julho", "2027-07-05", "2027-07-23"], ["Independência", "2027-09-07", "2027-09-07"]];
const bimesters = [["2027-02-11", "2027-04-23"], ["2027-04-26", "2027-07-02"], ["2027-07-26", "2027-09-24"], ["2027-09-27", "2027-12-10"]];

// Faltas de propósito: away = aulas a que faltou. base = nota à volta da qual andam as outras.
const groups = [
  { ws: "colegio", id: "7a", name: "7º A", subject: "Matemática", planned: 120, slots: [[2, "10:20", "12:00"], [4, "07:30", "09:10"]],
    topics: ["Números inteiros", "Frações", "Expressões numéricas", "Equações do 1º grau"],
    students: ["Alice Moreira", "Bento Sampaio", "Caio Ferraz", "Clara Nunes Lima", "Davi Rocha", "Elisa Prado", "Enzo Vidal", "Heitor Campos", "Joana Teles", "Lara Pimentel", "Miguel Arruda", "Nina Castro", "Otávio Reis", "Sofia Brandão"],
    base: { "Caio Ferraz": 480, "Clara Nunes Lima": 900, "Enzo Vidal": 560 } },
  { ws: "colegio", id: "8b", name: "8º B", subject: "Matemática", planned: 120, slots: [[1, "09:30", "11:10"], [2, "07:30", "09:10"], [5, "09:30", "11:10"]],
    topics: ["Potências e raízes", "Monômios", "Polinômios", "Produtos notáveis"],
    students: ["Ana Beatriz Couto", "Breno Salles", "Cecília Matos", "Diego Farias", "Gustavo Leme", "Helena Duarte", "Igor Peixoto", "Júlia Serra", "Lucas Vieira", "Marcela Pontes", "Pedro Assis", "Yara Monteiro"],
    base: { "Igor Peixoto": 450, "Júlia Serra": 920 }, away: { "Igor Peixoto": 13 } },
  { ws: "bairro", id: "6c", name: "6º C", subject: "Ciências", planned: 160, slots: [[2, "14:00", "15:40"], [3, "13:00", "14:40"]],
    topics: ["Células", "Solo e rochas", "Água", "Cadeias alimentares"],
    students: ["Aline Borges", "Bruno Tavares", "Emanuel Dias", "Flora Azevedo", "Gael Pinheiro", "Isabela Cruz", "João Vítor Melo", "Letícia Ramos", "Manuela Torres", "Rafael Guedes", "Theo Barros"],
    base: { "Bruno Tavares": 530, "Flora Azevedo": 880 } },
  { ws: "particular", id: "davi", name: "Davi R.", subject: "Matemática", planned: 0, slots: [[1, "15:00", "15:50"], [4, "15:00", "15:50"]], topics: ["Reforço"], students: ["Davi R."], price: 8000 },
  { ws: "particular", id: "lia", name: "Lia P.", subject: "Matemática", planned: 0, slots: [[3, "16:30", "17:20"]], topics: ["Vestibulinho"], students: ["Lia P."], price: 9500 },
];

// Os planos já escritos. As outras aulas da semana aparecem sem plano.
const plans = [
  ["colegio", "7a-matematica", "2027-06-08", "10:20", "Equações com frações", "Balança de pratos, fichas e o livro.",
    [10, "Retomada", "Corrigir no quadro os exercícios 3 e 4 da aula passada."],
    [40, "Balança de pratos", "Em duplas, equilibrar as fichas e escrever a equação de cada pesagem."],
    [40, "Exercícios", "Livro, página 84, do 1 ao 5. Passar nas mesas."],
    [10, "Bilhete de saída", "Cada um resolve uma equação e entrega ao sair."]],
  ["colegio", "7a-matematica", "2027-06-10", "07:30", "Problemas com equações", "Lista impressa.",
    [15, "Retomada", "Os erros mais comuns do bilhete de saída."], [60, "Problemas em grupo", "Quatro problemas, um por mesa, e trocar."], [25, "Correção", ""]],
  ["colegio", "8b-matematica", "2027-06-11", "09:30", "Quadrado da soma", "Papel quadriculado e tesouras.",
    [20, "Áreas no papel", "Recortar o quadrado de lado a + b."], [50, "Da figura à conta", "Escrever cada área e somar."], [30, "Exercícios", "Lista 6, do 1 ao 8."]],
  ["bairro", "6c-ciencias", "2027-06-08", "14:00", "Quem come quem", "Cartas dos animais.",
    [15, "Conversa", "O que comeram hoje e de onde veio."], [50, "Jogo das cartas", "Montar três cadeias por grupo."], [35, "Registro", "Desenhar uma cadeia no caderno."]],
];

// O que a Marina já anotou sobre alguns alunos.
const notes = [
  ["7a-3", "2027-06-01", "difficulty", "Na lista, trocou o sinal ao passar o número para o outro lado. Retomar com a balança."],
  ["7a-3", "2027-05-20", "talk", "Pediu para sentar mais à frente. Combinamos que fica lá até o fim do bimestre."],
  ["7a-3", "2027-05-06", "well", "Trouxe a primeira lição completa do bimestre."],
  ["7a-4", "2027-06-01", "well", "Explicou as frações para a dupla dela, com desenhos."],
  ["7a-7", "2027-05-27", "difficulty", "Não terminou a lista de exercícios. Diz que não entendeu o enunciado."],
  ["8b-7", "2027-06-04", "talk", "Conversamos sobre as faltas. Vai trazer o caderno para copiar o que perdeu."],
  ["davi-1", "2027-06-07", "well", "Resolveu sozinho os cinco problemas."],
];

// Os pareceres que a Marina já escreveu. ready = pronto.
const reports = [
  ["7a-3", 1, true, "Caio participa quando a tarefa é em dupla e faz boas perguntas. Precisa treinar a tabuada e trazer as lições completas."],
  ["7a-1", 2, true, "Alice resolve problemas com segurança e explica bem o caminho que usou. Ajuda os colegas da dupla sem dar a resposta."],
  ["7a-2", 2, true, "Bento melhorou muito a organização do caderno neste bimestre. Para o próximo, pode arriscar mais nos problemas com duas contas seguidas."],
  ["7a-4", 2, true, "Clara domina as frações e gosta de as explicar. Explicou as frações para a dupla dela, com desenhos."],
  ["7a-3", 2, false, "Caio entende melhor as equações quando usa a balança de pratos. Trouxe a primeira lição completa do bimestre."],
];

// As questões das provas. right = a certa; mistake = o que errou quem a marcou.
const questions = {
  fractions: [
    { kind: "choice", points: 150, text: "Qual destas frações é equivalente a 2/3?", solution: "Multiplicar o numerador e o denominador por 2.",
      options: [{ text: "3/4", mistake: "Somou 1 em cima e embaixo" }, { text: "4/6", right: true }, { text: "2/6", mistake: "Só multiplicou o denominador" }, { text: "4/3", mistake: "Só multiplicou o numerador" }] },
    { kind: "tf", points: 150, text: "Marque V nas frases verdadeiras e F nas falsas.", options: [{ text: "1/2 é igual a 4/8", right: true }, { text: "3/5 é igual a 6/15" }, { text: "10/20 é igual a 1/2", right: true }] },
    { kind: "fill", points: 150, text: "Três quartos é o mesmo que ___ doze avos.", answer: "Nove" },
    { kind: "match", points: 150, text: "Ligue cada fração à sua equivalente.", options: [{ text: "1/2", pair: "5/10" }, { text: "1/3", pair: "3/9" }, { text: "3/4", pair: "6/8" }] },
    { kind: "open", points: 300, text: "Ana comeu 2/8 de uma pizza e Bruno comeu 1/4 de outra igual. Quem comeu mais? Explique.", answer: "Os dois comeram o mesmo: 2/8 é igual a 1/4.", lines: 4 },
  ],
  equations: [
    { kind: "choice", points: 200, text: "Qual é a solução de x + 7 = 12?", options: [{ text: "5", right: true }, { text: "19", mistake: "Somou em vez de subtrair" }, { text: "7" }, { text: "12" }] },
    { kind: "fill", points: 200, text: "Se 3x = 21, então x é igual a ___.", answer: "7" },
    { kind: "open", points: 600, text: "O dobro de um número mais 4 é 18. Escreva a equação e descubra o número.", answer: "2x + 4 = 18, x = 7", lines: 6 },
  ],
};
const exams = [["7a-matematica", "2027-06-22", "Frações equivalentes", "fractions"], ["7a-matematica", "2027-06-03", "Prova bimestral", "equations", "7a-p4"], ["8b-matematica", null, "Produtos notáveis"]];

const isoWeekday = (iso) => parse(iso).getDay() || 7;

// newYear monta o ano até à hora da demonstração, no feitio das tabelas do banco.
export function newYear() {
  const db = {
    me: { id: "marina", name: "Marina Alves", email: "marina@exemplo.com", invites: [] },
    workspaces: [
      { ...rules, id: "colegio", kind: "school", name: "Colégio Exemplo", role: "teacher" },
      { ...rules, id: "bairro", kind: "own_school", name: "Escola do Bairro", role: "admin", recovery: "mean_with_term", pass_mark: 500 },
      { ...rules, id: "particular", kind: "personal", name: "Marina Alves", role: "admin" },
    ],
    members: [{ ws: "colegio", id: "marina", name: "Marina Alves", email: "marina@exemplo.com", role: "teacher" },
      { ws: "colegio", id: "rosa", name: "Rosa Figueira", email: "", role: "admin" }, { ws: "colegio", id: "paulo", name: "Paulo Neves", email: "", role: "coordinator" },
      { ws: "colegio", id: "telma", name: "Telma Viana", email: "", role: "teacher" }],
    classes: [], courses: [], students: [], slots: [], terms: [], daysOff: [], lessons: [], marks: {}, assessments: [], scores: {}, prices: [], payments: [], plans: plans.map(([ws, course_id, day, from, theme, bring, ...steps], i) => ({
      ws, course_id, day, starts_at: `${from}:00`, theme, bring, rev: `plano-${i}`, steps: steps.map(([minutes, title, text]) => ({ title, minutes, text })) })),
  };
  db.receiving = { pix_kind: "email", pix_key: "marina@exemplo.com", pix_name: "Marina Alves", pix_city: "São Paulo", due_day: 10 };
  db.notes = notes.map(([student_id, held_on, kind, body], i) => ({ id: `anotacao-${i}`, student_id, held_on, kind, body, rev: `v${i}` }));
  db.reports = reports.map(([student_id, term, ready, body], i) => ({ course_id: "7a-matematica", term_id: `colegio-${term}`, student_id, ready, body, rev: `r${i}` }));
  db.exams = exams.map(([course_id, held_on, topic, set, assessment_id = null], i) => ({ ws: "colegio", id: `prova-${i + 1}`, course_id, topic, held_on, max_score: 1000, assessment_id, rev: `p${i}`,
    questions: (questions[set] ?? []).map((q) => ({ answer: "", lines: 0, solution: "", options: [], ...q })) }));
  for (const ws of ["colegio", "bairro"]) {
    bimesters.forEach(([starts_on, ends_on], i) => db.terms.push({ ws, id: `${ws}-${i + 1}`, school_year: 2027, number: i + 1, starts_on, ends_on }));
  }
  for (const { id: ws } of db.workspaces) holidays.forEach(([name, starts_on, ends_on], i) => db.daysOff.push({ ws, id: `${ws}-f${i}`, name, starts_on, ends_on }));

  groups.forEach((g, index) => {
    const random = dice(1000 + index * 77);
    const { ws } = g;
    const course = `${g.id}-${g.subject === "Ciências" ? "ciencias" : "matematica"}`;
    db.classes.push({ ws, id: g.id, school_year: 2027, name: g.name, school_name: null, archived_at: null });
    db.courses.push({ ws, id: course, class_id: g.id, teacher_id: "marina", subject: g.subject, color: "", planned_periods: g.planned });
    const students = g.students.map((name, i) => ({ ws, class_id: g.id, id: `${g.id}-${i + 1}`, name, roll_number: i + 1, joined_on: "2027-02-01", left_on: null, transferred: false, from_class: null, to_class: "" }));
    db.students.push(...students);
    g.slots.forEach(([weekday, from, to], i) => db.slots.push({ ws, id: `${g.id}-h${i}`, course_id: course, weekday, starts_at: `${from}:00`, ends_at: `${to}:00`, valid_from: "2027-02-01", valid_until: null }));

    // As aulas dadas até agora. Ficou por fazer a chamada de ontem no 8º B.
    const given = [];
    for (let day = "2027-02-01"; day <= today; day = isoDate(addDays(parse(day), 1))) {
      if (holidays.some(([, from, to]) => day >= from && day <= to)) continue;
      for (const [weekday, from] of g.slots) {
        const next = day === today && from > "10:05";
        if (weekday !== isoWeekday(day) || (next && g.id !== "7a") || (g.id === "8b" && day === "2027-06-07")) continue;
        const n = given.length;
        const topic = next ? "Equações do 1º grau" : g.topics[Math.min(g.topics.length - 1, Math.floor(n / 9))];
        given.push({ ws, id: `${g.id}-a${n + 1}`, course_id: course, held_on: day, starts_at: `${from}:00`, periods: g.planned ? 2 : 1, topic: next || g.planned ? topic : null,
          content_taught: next ? null : `${topic}: exercícios em aula.`, attendance_taken_at: next ? null : `${day}T${from}:00-03:00`, cancelled_at: null, cancel_reason: null, version: 1 });
      }
    }
    db.lessons.push(...given);
    for (const lesson of given.filter((l) => l.attendance_taken_at)) {
      db.marks[lesson.id] = {};
      if (g.planned) for (const s of students) if (random() < 0.035) db.marks[lesson.id][s.id] = random() < 0.3 ? "justified" : "absent";
    }
    for (const [name, times] of Object.entries(g.away ?? {})) {
      const { id } = students.find((s) => s.name === name);
      const taken = given.filter((l) => l.attendance_taken_at);
      taken.forEach((l, i) => {
        delete db.marks[l.id][id];
        if (i >= taken.length - times * 2 && (taken.length - i) % 2) db.marks[l.id][id] = "absent";
      });
    }

    if (g.price) {
      db.prices.push({ ws, course_id: course, valid_from: "2027-02-01", cents: g.price });
      const paid = g.id === "davi" ? ["02", "03", "04", "05"] : ["02", "03"]; // a Lia ainda deve abril, que já venceu, e maio
      for (const m of paid) {
        const lessons = given.filter((l) => l.held_on.startsWith(`2027-${m}`)).length;
        db.payments.push({ ws, course_id: course, month: `2027-${m}-01`, cents: lessons * g.price, paid_on: `2027-0${Number(m) + 1}-04` });
      }
      return;
    }
    const tests = [["1", "Trabalho em grupo", "2027-03-16", 1], ["1", "Prova bimestral", "2027-04-15", 3], ["2", "Lista de exercícios", "2027-05-13", 1], ["2", "Prova bimestral", "2027-06-03", 3]];
    tests.forEach(([term, title, held_on, weight], i) => {
      const id = `${g.id}-p${i + 1}`;
      db.assessments.push({ ws, id, course_id: course, term_id: `${ws}-${term}`, kind: "regular", title, held_on, weight, max_score: 1000 });
      students.forEach((s, n) => {
        if (g.id === "7a" && i === 3 && (n === 4 || n === 9)) return; // duas notas por lançar
        const value = (g.base[s.name] ?? 720) + (random() - 0.5) * 260;
        db.scores[`${id} ${s.id}`] = Math.max(0, Math.min(1000, Math.round(value / 50) * 50));
      });
    });
  });
  return db;
}
