// O que pode estar na fila deste aparelho, à espera de seguir para o servidor.

// Pela ordem em que segue: a nota só depois da avaliação dela.
export const kinds = ["attendance", "content", "assessment", "score"];

export function kindOf(e) {
  if (e.assessment) return e.student ? "score" : "assessment";
  return e.content === undefined ? "attendance" : "content";
}

export const assessmentKey = (ws, id) => `${ws}|${id}`;

export function entryKey(e) {
  if (e.assessment) return assessmentKey(e.ws, e.assessment) + (e.student ? `|${e.student}` : "");
  return [e.ws, e.course_id, e.day, e.starts_at.slice(0, 5), ...(kindOf(e) === "content" ? ["conteudo"] : [])].join("|");
}

// sorted põe as avaliações pela ordem da API: por data, as sem data no fim.
export const sorted = (assessments) => assessments.toSorted((a, b) => (a.held_on ?? "9").localeCompare(b.held_on ?? "9") || a.title.localeCompare(b.title, "pt-BR"));
