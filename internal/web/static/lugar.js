// Em que tela a pessoa está e como se vai para outra. É o único módulo que mexe
// no endereço: a demonstração, sem servidor, troca-o por outro (ver site/).
export const place = {
  get path() { return location.pathname; },
  get search() { return location.search; },
  go: (url) => location.assign(url),
  replace: (url) => location.replace(url),
  rename: (url) => history.replaceState(null, "", url), // muda o endereço, fica na tela
  reload: () => location.reload(),
};

export const worker = "/sw.js"; // o que abre as telas sem internet
