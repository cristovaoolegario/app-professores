// Como a demonstração foi aberta: ?vista é uma imagem viva dentro da página de
// apresentação, sem passeio e sem guardar nada; ?livre dispensa o passeio e
// ?passeio começa-o sempre do princípio.
const query = new URLSearchParams(location.search);
export const picture = query.has("vista");
export const free = query.has("livre");
export const guided = query.has("passeio");
export const start = "/hoje";
