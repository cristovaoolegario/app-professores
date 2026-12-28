// Datas e horas do horário são as do relógio do aparelho, sem fuso.
const pad = (n) => String(n).padStart(2, "0");

export const isoDate = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

export const addDays = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n);

export const parse = (iso) => {
  const [y, m, d] = iso.split("-").map(Number);
  return new Date(y, m - 1, d);
};

const capital = (s) => s[0].toUpperCase() + s.slice(1);

// "2027-06-08" → "Terça, 8 de junho"
export function longDay(iso) {
  const text = new Intl.DateTimeFormat("pt-BR", { weekday: "long", day: "numeric", month: "long" }).format(parse(iso));
  return capital(text.replace("-feira", ""));
}

export function weekday(iso) {
  return new Intl.DateTimeFormat("pt-BR", { weekday: "long" }).format(parse(iso)).replace("-feira", "");
}

// "maio", ou "maio de 2025" se não for deste ano
export function monthOf(iso) {
  const year = iso.slice(0, 4) === String(new Date().getFullYear()) ? undefined : "numeric";
  return new Intl.DateTimeFormat("pt-BR", { month: "long", year }).format(parse(iso));
}

export const shortDay = (iso) => `${iso.slice(8, 10)}/${iso.slice(5, 7)}`;

// "07:30:00" → "7:30"
export const hour = (time) => time.slice(0, 5).replace(/^0/, "");

export const minutes = (time) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3, 5));

export const nowMinutes = (d) => d.getHours() * 60 + d.getMinutes();

export function greeting(d) {
  if (d.getHours() < 12) return "Bom dia";
  return d.getHours() < 18 ? "Boa tarde" : "Boa noite";
}

// whenText diz quanto falta para uma hora de hoje.
export function whenText(time, now) {
  const left = minutes(time) - nowMinutes(now);
  if (left <= 0) return "Agora";
  if (left < 60) return `Em ${left} ${left === 1 ? "minuto" : "minutos"}`;
  const rest = left % 60;
  return `Em ${Math.floor(left / 60)} h${rest ? ` ${rest} min` : ""}`;
}

export const shortWeekday = (iso) => capital(weekday(iso)).slice(0, 3);

// "8 a 12 de junho", ou "28 de junho a 2 de julho"
export function weekRange(from, to) {
  const text = (iso) => longDay(iso).replace(/^[^,]+, /, "");
  return from.slice(0, 7) === to.slice(0, 7) ? `${Number(from.slice(8))} a ${text(to)}` : `${text(from)} a ${text(to)}`;
}

export const periodLength = 50; // minutos de uma hora-aula

// endMinutes é quando a aula acaba. Fora do horário não há fim marcado: conta pelas horas-aula.
export const endMinutes = (l) => (l.ends_at ? minutes(l.ends_at) : minutes(l.starts_at) + (l.periods ?? 1) * periodLength);

// noClass diz porque não há esta aula, ou "" se há: é feriado, ou alguém marcou que não aconteceu.
export function noClass(l) {
  if (l.cancelled_at) return `Sem aula${l.cancel_reason ? `: ${l.cancel_reason}` : ""}`;
  return l.day_off ? `Sem aula: ${l.day_off}` : "";
}
