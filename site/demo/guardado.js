// Na demonstração não há servidor nem falta de internet: nada fica guardado no
// aparelho e a fila do que falta enviar só existe enquanto a página está aberta.
import { entryKey } from "./fila.js";

export const preparedKey = "demo-preparado";
export const remember = async () => {};
export const recall = async () => undefined;
export const forget = async () => {};
export const withWaiting = (_path, data) => data;

const queue = new Map();
export const waiting = () => [...queue.values()];
export const waitingFor = (key) => queue.get(key);
const changed = () => dispatchEvent(new Event("fila"));
export const keep = (entry) => { queue.set(entryKey(entry), entry); changed(); };
export const drop = (key) => { queue.delete(key); changed(); };
