import { api } from "./api.js";
import { isoDate, shortDay } from "./dates.js";
import { field, formDialog, input, select } from "./dialog.js";
import { fill, h, icon } from "./dom.js";
import { flush } from "./envio.js";
import { waiting } from "./guardado.js";
import { historySection } from "./historico.js";
import { roles } from "./invites.js";
import { message } from "./materia.js";
import { manages } from "./periodos.js";
import { teacherSelect } from "./turma.js";
import { place } from "./lugar.js";

const help = {
  admin: "Faz tudo: também convida, muda papéis, muda as regras e apaga turmas.",
  coordinator: "Cuida de turmas, alunos e horários, e lê todos os diários. Não convida nem apaga.",
  teacher: "Faz a chamada e lança as notas das suas matérias.",
};
const alone = "É a única pessoa da administração. Passe antes esse papel a outra.";

// roleField explica cada papel ao escolhê-lo.
function roleField(value) {
  const control = select(Object.entries(roles), value);
  const element = field("Papel", control, help[value]);
  control.addEventListener("change", () => { element.querySelector("p").textContent = help[control.value]; });
  return { control, element };
}

export async function show(main, me, _setBadge, reload) {
  const ws = me.workspaces.find((w) => w.id === place.path.split("/")[2]);
  if (ws?.kind !== "school") {
    message(main, "Equipe", "Esta escola não existe ou já não faz parte dela.");
    return;
  }
  const space = `/workspaces/${ws.id}`;
  const admin = ws.role === "admin";
  const [members, invites, courses, classes] = await Promise.all([api("GET", `${space}/members`), admin ? api("GET", `${space}/invites`) : [],
    ...["courses", "classes"].map((x) => (manages(ws) ? api("GET", `${space}/${x}`) : []))]);
  const order = Object.keys(roles);
  members.sort((a, b) => order.indexOf(a.role) - order.indexOf(b.role) || a.name.localeCompare(b.name, "pt-BR"));
  const courseName = (c) => `${classes.find((k) => k.id === c.class_id).name}, ${c.subject}`;
  const orphans = courses.filter((c) => !members.some((m) => m.id === c.teacher_id))
    .sort((a, b) => courseName(a).localeCompare(courseName(b), "pt-BR", { numeric: true }));

  const status = h("p", { role: "status" });
  const again = async (text) => {
    await reload();
    main.querySelector("[role=status]").textContent = text;
  };

  // Convidar de novo o mesmo e-mail renova o prazo e volta a mandar a mensagem.
  const send = async (email, role) => {
    const { email_sent: sent } = await api("POST", `${space}/invites`, { email, role });
    await again(sent ? `Convite enviado para ${email}.` : `O convite ficou feito, mas o e-mail não saiu. Avise ${email} ou envie de novo.`);
  };
  const invite = () => {
    const email = input({ type: "email", required: true, maxlength: "254", autocomplete: "off" });
    const role = roleField("teacher");
    formDialog("Convidar", {
      body: [field("E-mail", email, "É com este e-mail que a pessoa entra no app."), role.element],
      action: "Enviar convite",
      messages: { 403: "Esta pessoa já está na equipe.", 422: "Confira o e-mail." },
      send: () => send(email.value.trim(), role.control.value),
    });
  };

  const changeRole = (m) => {
    const role = roleField(m.role);
    const mine = m.id === me.id;
    formDialog(`Papel: ${m.name}`, {
      body: [role.element, mine && h("p", { class: "muted" }, "Se deixar a administração, só outra pessoa dela lhe pode devolver o papel.")],
      action: "Salvar",
      messages: { 409: alone, 404: "Esta pessoa já saiu da equipe." },
      send: async () => {
        await api("PATCH", `${space}/members/${m.id}`, { role: role.control.value });
        await again(`${mine ? "O seu papel" : `O papel de ${m.name}`} agora é: ${roles[role.control.value]}.`);
      },
    });
  };

  const remove = (m) => {
    const own = courses.filter((c) => c.teacher_id === m.id);
    formDialog(`Tirar ${m.name}`, {
      body: [h("p", {}, "Perde logo o acesso à escola. As chamadas e as notas que lançou ficam."),
        own.length > 0 && h("p", {}, `Ficam sem professor, até as entregar: ${own.map(courseName).join("; ")}.`)],
      action: "Tirar da equipe",
      messages: { 409: alone, 404: "Esta pessoa já saiu da equipe." },
      send: async () => {
        await api("DELETE", `${space}/members/${m.id}`);
        await again(`${m.name} saiu da equipe.`);
      },
    });
  };

  const leave = () => formDialog(`Sair de ${ws.name}`, {
    body: [h("p", {}, "Deixa de ver as turmas desta escola. As chamadas e as notas que lançou ficam com ela. Para voltar, precisa de outro convite.")],
    action: "Confirmar saída",
    messages: { 409: alone },
    send: async () => {
      await flush();
      if (waiting().some((e) => e.ws === ws.id)) throw new Error("Há trabalho desta escola por enviar. Envie-o antes de sair.");
      await api("DELETE", `${space}/members/${me.id}`);
      place.go("/ajustes");
    },
  });

  const hand = async (c) => {
    const teacher = await teacherSelect(space, "");
    teacher.required = true;
    formDialog(`Entregar: ${courseName(c)}`, {
      body: [field("Quem passa a dar a matéria", teacher, "Fica com as chamadas e as notas já lançadas.")],
      action: "Entregar",
      messages: { 422: "Esta pessoa já saiu da equipe." },
      send: async () => {
        await api("PATCH", `${space}/courses/${c.id}`, { teacher_id: teacher.value });
        await again(`${courseName(c)} agora é de ${teacher.selectedOptions[0].textContent}.`);
      },
    });
  };

  // Para os pedidos que não abrem painel: o erro aparece no topo.
  const direct = (work) => async (event) => {
    event.target.disabled = true;
    try {
      await work();
    } catch (e) {
      status.textContent = e.message;
      event.target.disabled = false;
    }
  };
  const button = (text, name, onclick, kind = "") => h("button", { class: `button ${kind}`, type: "button", "aria-label": `${text}: ${name}`, onclick }, text);
  const row = (name, details, ...buttons) => h("li", {}, h("div", { class: "person-row" },
    h("span", { class: "what" }, h("strong", {}, name), details.filter(Boolean).map((d) => h("small", {}, d))),
    buttons.some(Boolean) && h("span", { class: "data-buttons" }, buttons)));
  const today = isoDate(new Date());
  const until = (i) => {
    const day = isoDate(new Date(i.expires_at));
    return `${roles[i.role]}. ${day < today ? "Expirou em" : "Vale até"} ${shortDay(day)}`;
  };

  fill(main, h("div", { class: "page team" },
    h("a", { class: "back-link", href: "/ajustes" }, icon("previous"), "Ajustes"),
    h("div", {}, h("h1", {}, "Equipe"), h("p", { class: "muted" }, ws.name)),
    status,
    orphans.length > 0 && h("section", { "aria-label": "Matérias sem professor" }, h("h2", {}, "Matérias sem professor"),
      h("ul", { class: "people" }, orphans.map((c) => row(courseName(c), [], button("Entregar", courseName(c), direct(async () => {
        await hand(c);
      }), "primary"))))),
    h("section", { "aria-label": "Pessoas" }, h("h2", {}, members.length === 1 ? "1 pessoa" : `${members.length} pessoas`),
      h("ul", { class: "people" }, members.map((m) => row(m.id === me.id ? `${m.name} (você)` : m.name, [roles[m.role], manages(ws) && m.email],
        admin && button("Mudar papel", m.name, () => changeRole(m)), admin && m.id !== me.id && button("Tirar", m.name, () => remove(m), "danger")))),
      admin && h("button", { class: "button primary", type: "button", onclick: invite }, "Convidar")),
    invites.length > 0 && h("section", { "aria-label": "Convites por aceitar" }, h("h2", {}, "Convites por aceitar"),
      h("ul", { class: "people" }, invites.map((i) => row(i.email, [until(i)],
        button("Enviar de novo", i.email, direct(() => send(i.email, i.role))),
        button("Anular", i.email, direct(async () => {
          await api("DELETE", `${space}/invites/${i.id}`);
          await again(`O convite para ${i.email} foi anulado.`);
        }), "danger"))))),
    admin && historySection(space),
    h("section", {}, h("button", { class: "button danger", type: "button", onclick: leave }, "Sair da escola"))));
}
