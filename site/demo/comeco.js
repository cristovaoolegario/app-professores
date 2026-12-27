// Como a demonstração foi aberta: ?vista é uma imagem viva dentro da página de
// apresentação, sem passeio e sem guardar nada; ?livre dispensa o passeio.
const query = new URLSearchParams(location.search);
export const picture = query.has("vista");
export const free = query.has("livre");
export const start = "/hoje";
