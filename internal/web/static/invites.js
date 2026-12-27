import { api } from "./api.js";
import { h } from "./dom.js";
import { place } from "./lugar.js";

export const roles = { admin: "Administração", coordinator: "Coordenação", teacher: "Professor ou professora" };

// Os convites por aceitar. Aceitar traz as aulas da escola, por isso recarrega.
export function inviteNotices(invites) {
  return invites.map((invite) => {
    const error = h("p", { class: "alert", role: "alert" });
    const accept = async (event) => {
      event.target.disabled = true;
      try {
        await api("POST", `/invites/${invite.id}/accept`);
        place.reload();
      } catch (e) {
        error.textContent = e.message;
        event.target.disabled = false;
      }
    };
    return h("section", { class: "notice row" },
      h("div", {}, h("h2", {}, `Convite de ${invite.workspace_name}`), h("p", {}, roles[invite.role]), error),
      h("button", { class: "button", onclick: accept }, "Aceitar convite"));
  });
}
