import { api } from "./api.js";
import { addDays, isoDate, parse, shortDay } from "./dates.js";
import { field, formDialog, input } from "./dialog.js";
import { fill, h, icon } from "./dom.js";
import { plain, read } from "./notas.js";
import { place } from "./lugar.js";

const currency = new Intl.NumberFormat("pt-BR", { style: "currency", currency: "BRL" });
const money = (cents) => currency.format(cents / 100);
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`;
const list = new Intl.ListFormat("pt-BR", { type: "conjunction" });
const highest = 999999; // centavos: o que cabe no campo

const monthName = (iso) => new Intl.DateTimeFormat("pt-BR", { month: "long", year: "numeric" }).format(parse(iso));
const firstOf = (d) => `${isoDate(d).slice(0, 7)}-01`;
const owed = (m) => m.total - m.paid;

function askedMonth() {
  const asked = new URLSearchParams(place.search).get("mes") ?? "";
  return /^20\d{2}-(0[1-9]|1[0-2])$/.test(asked) ? `${asked}-01` : firstOf(new Date());
}

// editPrice define quanto custa cada aula, a partir de um dia.
function editPrice({ path, name, prices, from, onSaved }) {
  const value = input({ required: true, inputmode: "decimal", autocomplete: "off", placeholder: "80,00" },
    prices.length ? plain(prices.at(-1).cents) : "");
  const since = input({ type: "date", required: true }, from);
  formDialog(`Valor por aula: ${name}`, {
    body: [field("Valor de cada aula, em reais", value), field("Vale a partir de", since, "As aulas de antes ficam com o valor que tinham.")],
    action: "Salvar",
    send: async () => {
      const cents = read(value.value.replace(/^\s*R\$/, ""), highest);
      if (cents === null || cents === undefined) throw new Error("Escreva um valor até 9999,99, por exemplo 80 ou 80,50.");
      await api("PUT", `${path}/prices/${since.value}`, { cents });
      await onSaved();
    },
    extra: (run) => prices.length > 0 && h("section", { "aria-label": "Valores definidos" }, h("h3", {}, "Valores definidos"),
      h("ul", { class: "people" }, prices.map((p) => h("li", {}, h("div", {},
        h("span", { class: "what" }, h("strong", {}, money(p.cents)), h("small", {}, `desde ${shortDay(p.valid_from)}/${p.valid_from.slice(0, 4)}`)),
        h("button", { class: "button", type: "button", "aria-label": `Apagar o valor desde ${shortDay(p.valid_from)}`, onclick: () => run(async () => {
          await api("DELETE", `${path}/prices/${p.valid_from}`);
          await onSaved();
        }) }, "Apagar")))))),
  });
}

export async function show(main, me, _setBadge, reload) {
  const month = askedMonth();
  const today = isoDate(new Date());
  const space = `/workspaces/${me.workspaces.find((w) => w.kind === "personal").id}`;
  const [{ months, prices }, courses, classes] = await Promise.all([
    api("GET", `${space}/billing`), api("GET", `${space}/courses`), api("GET", `${space}/classes`),
  ]);
  const problem = h("p", { class: "alert", role: "alert" });
  // Uma mudança de cada vez: pagar e desfazer ao mesmo tempo podiam chegar trocados.
  const run = (work) => async () => {
    problem.textContent = "";
    const buttons = [...main.querySelectorAll(".bills button")];
    buttons.forEach((b) => { b.disabled = true; });
    try {
      await work();
    } catch (e) {
      problem.textContent = e.status === 409 ? "As aulas deste mês mudaram. Abra a tela de novo para ver o total certo." : e.message;
      buttons.forEach((b) => { b.disabled = false; });
    }
  };

  // As turmas atuais, e as arquivadas que tenham contas neste mês.
  const rows = months.filter((m) => m.month === month);
  for (const c of courses) {
    const group = classes.find((k) => k.id === c.class_id);
    if (!group.school_name && !rows.some((m) => m.course_id === c.id)) {
      rows.push({ course_id: c.id, class_name: group.name, subject: c.subject, month, days: [], unpriced: 0, absences: 0, total: 0, paid: 0 });
    }
  }
  rows.sort((a, b) => a.class_name.localeCompare(b.class_name, "pt-BR", { numeric: true }) || a.subject.localeCompare(b.subject, "pt-BR"));
  const sum = (key) => rows.reduce((n, m) => n + key(m), 0);
  const waiting = sum((m) => Math.max(0, owed(m)));
  const late = months.filter((m) => m.month < month && owed(m) > 0);

  const row = (m) => {
    const name = `${m.class_name}, ${m.subject}`;
    const path = `${space}/courses/${m.course_id}`;
    const own = prices.filter((p) => p.course_id === m.course_id);
    const pay = `${path}/payments/${m.month.slice(0, 7)}`;
    const left = owed(m);
    const status = m.unpriced ? h("span", { class: "tag missing" }, own.length ? `${plural(m.unpriced, "aula", "aulas")} sem valor` : "Falta o valor por aula")
      : m.paid > 0 && left > 0 ? h("span", { class: "tag missing" }, `Recebeu ${money(m.paid)}, faltam ${money(left)}`)
        : m.paid > 0 ? h("span", {}, `Pago em ${shortDay(m.paid_on)}${left < 0 ? `, ${money(-left)} a mais` : ""}`)
          : m.total > 0 && h("span", {}, "Por receber");
    return h("li", { "aria-label": name },
      h("div", { class: "bill" },
        h("div", { class: "what" }, h("strong", {}, m.class_name), h("span", {}, m.subject),
          h("small", {}, m.days.length ? `${plural(m.days.length, "aula", "aulas")}: ${m.days.length === 1 ? "dia" : "dias"} ${list.format(m.days.map((d) => String(Number(d.slice(8)))))}`
            : "Nenhuma aula dada"),
          m.absences > 0 && h("small", {}, `Com falta: ${plural(m.absences, "aula", "aulas")}`)),
        h("div", { class: "sum" }, h("strong", {}, money(m.total)), status),
        h("div", { class: "data-buttons" },
          h("button", { class: "button", type: "button", "aria-label": `Valor por aula: ${name}`,
            onclick: () => editPrice({ path, name: m.class_name, prices: own, from: m.unpriced ? m.days[0] : month, onSaved: reload }) }, "Valor por aula"),
          m.paid > 0 && h("button", { class: "button", type: "button", "aria-label": `Desfazer pagamento: ${name}`,
            onclick: run(async () => { await api("DELETE", pay); await reload(); }) }, "Desfazer"),
          left > 0 && !m.unpriced && h("button", { class: "button primary", type: "button", "aria-label": `Marcar como pago: ${name}`,
            onclick: run(async () => { await api("PUT", pay, { cents: m.total, paid_on: today }); await reload(); }) }, "Marcar como pago"))));
  };

  const go = (label, d, sign) => h("a", { class: "arrow", href: `/cobranca?mes=${isoDate(d).slice(0, 7)}`, "aria-label": label }, sign);
  const first = parse(month);
  fill(main, h("div", { class: "groups billing" },
    h("header", { class: "groups-head" },
      h("div", {}, h("h1", {}, "Cobrança"), h("p", {}, "Aulas particulares")),
      h("div", { class: "arrows" }, go("Mês anterior", addDays(first, -1), icon("previous")), h("strong", {}, monthName(month)), go("Próximo mês", addDays(first, 31), icon("next")))),
    problem,
    late.length > 0 && h("section", { class: "clashes", "aria-label": "De meses anteriores" }, h("h2", {}, "Por receber de meses anteriores"),
      h("ul", {}, late.map((m) => h("li", {}, h("a", { href: `/cobranca?mes=${m.month.slice(0, 7)}` }, `${m.class_name}, ${m.subject}, ${monthName(m.month)}: ${money(owed(m))}`))))),
    h("section", { class: "card", "aria-label": "Resumo do mês" }, h("dl", { class: "sums" },
      [["Total", sum((m) => m.total)], ["Recebido", sum((m) => m.paid)], ["Por receber", waiting]].map(([k, v]) => h("div", {}, h("dt", {}, k), h("dd", {}, money(v)))))),
    h("section", { class: "card", "aria-label": "Alunos" }, rows.length ? h("ul", { class: "bills" }, rows.map(row))
      : h("p", { class: "muted" }, "Ainda não há aulas particulares. Adicione um aluno em Turmas.")),
    h("p", { class: "foot muted" }, "Entram as aulas com chamada feita, também quando houve falta. Para não cobrar uma aula, marque na chamada que ela não aconteceu.")));
}
