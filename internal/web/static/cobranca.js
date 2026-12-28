import { api } from "./api.js";
import { chargeDialog, daysText, dueText, isLate, money, owed, plural, settingsDialog } from "./cobrar.js";
import { addDays, isoDate, monthOf, parse, shortDay } from "./dates.js";
import { field, formDialog, input } from "./dialog.js";
import { fill, h, icon } from "./dom.js";
import { place } from "./lugar.js";
import { plain, read } from "./notas.js";
import { kindName } from "./pix.js";

const highest = 999999; // centavos: o que cabe no campo

const monthTitle = (iso) => {
  const text = new Intl.DateTimeFormat("pt-BR", { month: "long", year: "numeric" }).format(parse(iso));
  return text[0].toUpperCase() + text.slice(1);
};
const firstOf = (d) => `${isoDate(d).slice(0, 7)}-01`;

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

// O que fazer quando a tela se desenhar de novo: mostrar o que se pagou, para se
// poder desfazer, ou abrir a mensagem depois de guardar a chave Pix.
let after = {};

// Hoje traz para aqui quem está atrasado: ?cobrar=AAAA-MM.matéria
function takeAsked() {
  const query = new URLSearchParams(place.search);
  const [month, course] = (query.get("cobrar") ?? "").split(".");
  if (!course) return undefined;
  place.rename("/cobranca"); // abrir de novo a tela não abre outra vez a mensagem
  return { month: `${month}-01`, course };
}

export async function show(main, me, _setBadge, reload) {
  const { paid: justPaid, charge: next } = after;
  after = {};
  const asked = takeAsked() ?? next;
  const month = askedMonth();
  const today = isoDate(new Date());
  const thisMonth = firstOf(new Date());
  const space = `/workspaces/${me.workspaces.find((w) => w.kind === "personal").id}`;
  const [{ months, prices, settings }, courses, classes] = await Promise.all([
    api("GET", `${space}/billing`), api("GET", `${space}/courses`), api("GET", `${space}/classes`),
  ]);
  const problem = h("p", { class: "alert", role: "alert" });
  // Uma mudança de cada vez: pagar e desfazer ao mesmo tempo podiam chegar trocados.
  const run = (work) => async () => {
    problem.textContent = "";
    const buttons = [...main.querySelectorAll(".bills button, .undo button")];
    buttons.forEach((b) => { b.disabled = true; });
    try {
      await work();
    } catch (e) {
      problem.textContent = e.status === 409 ? "As aulas deste mês mudaram. Abra a tela de novo para ver o total certo." : e.message;
      problem.scrollIntoView({ block: "center" });
      buttons.forEach((b) => { b.disabled = false; });
    }
  };

  // As turmas atuais, e as arquivadas que tenham contas neste mês.
  const rows = months.filter((m) => m.month === month);
  for (const c of courses) {
    const group = classes.find((k) => k.id === c.class_id);
    if (!group.school_name && !rows.some((m) => m.course_id === c.id)) {
      rows.push({ course_id: c.id, class_id: c.class_id, class_name: group.name, subject: c.subject, month, days: [], unpriced: 0, absences: 0, total: 0, paid: 0 });
    }
  }
  rows.sort((a, b) => a.class_name.localeCompare(b.class_name, "pt-BR", { numeric: true }) || a.subject.localeCompare(b.subject, "pt-BR"));
  const sum = (items, key) => items.reduce((n, m) => n + key(m), 0);
  const old = months.filter((m) => m.month < month && owed(m) > 0);

  // A matéria só faz falta para distinguir quem tem mais de uma.
  const several = (m) => [...months, ...rows].some((x) => x.class_id === m.class_id && x.course_id !== m.course_id);
  const who = (m) => (several(m) ? `${m.class_name} (${m.subject})` : m.class_name);
  const fullName = (m) => `${m.class_name}, ${m.subject}, ${monthOf(m.month)}`;
  const pricesOf = (m) => prices.filter((p) => p.course_id === m.course_id);
  const paymentOf = (m) => `${space}/courses/${m.course_id}/payments/${m.month.slice(0, 7)}`;
  const undo = (m) => run(async () => { await api("DELETE", paymentOf(m)); await reload(); });

  const charge = (m) => {
    if (settings.pix_key) chargeDialog({ bill: m, who: who(m), prices: pricesOf(m), settings, me, today });
    else openSettings(m);
  };
  const openSettings = (m) => settingsDialog({ space, settings, me, charging: Boolean(m), onSaved: () => {
    if (m) after = { charge: { month: m.month, course: m.course_id } };
    return reload();
  } });

  const status = (m, own) => {
    const left = owed(m);
    if (m.unpriced) return h("span", { class: "tag missing" }, own.length ? `${plural(m.unpriced, "aula", "aulas")} sem valor` : "Falta o valor por aula");
    if (left > 0) {
      return [m.paid > 0 && h("span", { class: "tag missing" }, `Recebeu ${money(m.paid)}, faltam ${money(left)}`),
        h("span", { class: isLate(m, today) ? "tag missing" : undefined }, dueText(m, today))];
    }
    return m.paid > 0 && h("span", {}, `Pago em ${shortDay(m.paid_on)}${left < 0 ? `, ${money(-left)} a mais` : ""}`);
  };

  // inOld: na lista de meses anteriores, onde o que se paga desaparece e o valor já não se muda.
  const row = (m, inOld) => {
    const own = pricesOf(m);
    const name = fullName(m);
    const ready = owed(m) > 0 && !m.unpriced;
    const price = own.findLast((p) => p.valid_from.slice(0, 7) <= m.month.slice(0, 7));
    const priceText = price ? `${money(price.cents)} por aula` : "Definir o valor por aula";
    return h("li", { "aria-label": name }, h("div", { class: "bill" },
      h("div", { class: "what" }, h("strong", {}, inOld ? `${who(m)}, ${monthOf(m.month)}` : who(m)),
        h("small", {}, m.days.length ? daysText(m.days) : "Nenhuma aula dada"),
        m.absences > 0 && h("small", {}, `Com falta: ${plural(m.absences, "aula", "aulas")}`)),
      h("strong", { class: "sum" }, money(m.total)),
      h("div", { class: "status" }, status(m, own)),
      (!inOld || m.unpriced > 0) && h("button", { class: "link", type: "button", "aria-label": `${priceText}: ${name}`,
        onclick: () => editPrice({ path: `${space}/courses/${m.course_id}`, name: who(m), prices: own, from: m.unpriced ? m.days[0] : m.month, onSaved: reload }) }, priceText),
      (ready || m.paid > 0) && h("div", { class: "data-buttons" },
        m.paid > 0 && h("button", { class: "button", type: "button", "aria-label": `Desfazer pagamento: ${name}`, onclick: undo(m) }, "Desfazer"),
        ready && h("button", { class: "button", type: "button", "aria-label": `Marcar como pago: ${name}`, onclick: run(async () => {
          await api("PUT", paymentOf(m), { cents: m.total, paid_on: today });
          if (inOld) after = { paid: m };
          await reload();
        }) }, "Marcar como pago"),
        ready && h("button", { class: m.month < thisMonth ? "button primary" : "button", type: "button", "aria-label": `Cobrar: ${name}`, onclick: () => charge(m) }, "Cobrar"))));
  };

  const go = (label, d, sign) => h("a", { class: "arrow", href: `/cobranca?mes=${isoDate(d).slice(0, 7)}`, "aria-label": label }, sign);
  const first = parse(month);
  const known = Boolean(settings.pix_key);
  const fact = (label, value) => h("div", {}, h("dt", {}, label), h("dd", {}, value));
  fill(main, h("div", { class: "groups billing" },
    h("header", { class: "groups-head" },
      h("div", {}, h("h1", {}, "Cobrança"), h("p", {}, "Aulas particulares")),
      h("button", { class: "button phone-only", type: "button", onclick: () => openSettings() }, "Pix e vencimento")),
    problem,
    justPaid && h("p", { class: "undo", role: "status" }, `${who(justPaid)}, ${monthOf(justPaid.month)}: pago hoje. `,
      h("button", { class: "link", type: "button", "aria-label": `Desfazer pagamento: ${fullName(justPaid)}`, onclick: undo(justPaid) }, "Desfazer")),
    h("div", { class: "bill-columns" },
      h("div", {},
        old.length > 0 && h("section", { class: "card", "aria-label": "De meses anteriores" },
          h("header", {}, h("h2", {}, "De meses anteriores"), h("span", {}, h("span", { class: "pc-only" }, "Por receber: "), h("strong", {}, money(sum(old, owed))))),
          h("ul", { class: "bills old" }, old.map((m) => row(m, true)))),
        h("section", { class: "card", "aria-label": "Contas do mês" },
          h("header", {}, h("h2", {}, monthTitle(month)),
            h("div", { class: "arrows" }, go("Mês anterior", addDays(first, -1), icon("previous")), go("Próximo mês", addDays(first, 31), icon("next")))),
          h("dl", { class: "sums" }, fact(month === thisMonth ? "Total até hoje" : "Total", money(sum(rows, (m) => m.total))),
            fact("Recebido", money(sum(rows, (m) => m.paid))), fact("Por receber", money(sum(rows, (m) => Math.max(0, owed(m)))))),
          rows.length ? h("ul", { class: "bills" }, rows.map((m) => row(m, false)))
            : h("p", { class: "muted" }, "Ainda não há aulas particulares. Adicione um aluno em Turmas."))),
      h("section", { class: "card receiving pc-only", "aria-label": "Como recebe" }, h("h2", {}, "Como recebe"),
        h("dl", {}, fact(known ? `Chave Pix, ${kindName(settings.pix_kind)}` : "Chave Pix", known ? settings.pix_key : "Falta preencher"),
          known && fact("Em nome de", settings.pix_name), fact("Vencimento", `Dia ${settings.due_day} do mês seguinte`)),
        h("button", { class: "button", type: "button", "aria-label": known ? "Mudar o Pix e o vencimento" : "Preencher o Pix e o vencimento", onclick: () => openSettings() }, known ? "Mudar" : "Preencher"))),
    h("p", { class: "foot muted" }, "Entram as aulas com chamada feita, também quando houve falta. Para não cobrar uma aula, marque na chamada que ela não aconteceu.")));

  const wanted = asked && months.find((m) => m.month === asked.month && m.course_id === asked.course);
  if (wanted && owed(wanted) > 0 && !wanted.unpriced) charge(wanted);
}
