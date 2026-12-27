// Na demonstração não há servidor nem falta de internet: nada fica guardado no
// aparelho e a fila das chamadas e das notas só existe enquanto a página está aberta.
export const preparedKey = "demo-preparado";
export const remember = async () => {};
export const recall = async () => undefined;
export const forget = async () => {};
export const withWaiting = (_path, data) => data;

const queue = new Map();
export const entryKey = (e) => (e.assessment ? [e.ws, e.assessment, e.student] : [e.ws, e.course_id, e.day, e.starts_at.slice(0, 5)]).join("|");
export const waiting = () => [...queue.values()];
export const waitingFor = (key) => queue.get(key);
const changed = () => dispatchEvent(new Event("fila"));
export const keep = (entry) => { queue.set(entryKey(entry), entry); changed(); };
export const drop = (key) => { queue.delete(key); changed(); };
