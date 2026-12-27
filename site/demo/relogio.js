// O relógio da demonstração fica parado numa terça de aulas: há sempre uma aula
// a seguir, em qualquer dia do ano em que alguém a abra. Corre antes dos módulos.
{
  const Real = Date;
  const now = new Real(2027, 5, 8, 10, 5).getTime();
  globalThis.Date = class extends Real {
    constructor(...args) {
      super(...(args.length ? args : [now]));
    }
    static now() { return now; }
  };
}
