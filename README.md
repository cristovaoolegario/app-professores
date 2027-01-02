# App para professores e escolas (nome provisório)

Fase 1: modelo de dados, regras de notas e frequência, API com login, e as primeiras telas: entrar, Hoje, Semana, Turmas, alunos, chamada, notas, provas, pareceres e Ajustes.

## Estrutura

- `db/migrations` — esquema Postgres 16 com isolamento por linha (RLS), login e convites (goose)
- `db/queries` — SQL da API; `internal/store` é gerado com `sqlc generate`
- `db/test_schema.sql` — testes de isolamento e integridade (termina em rollback)
- `internal/rules` — médias, recuperação, "quanto precisa" e aviso de faltas
- `internal/api` — rotas HTTP, sessão e limite de tentativas
- `internal/web` — as telas: HTML, CSS e módulos JavaScript servidos pelo próprio binário, sem Node nem passo de build; a letra Figtree vai junto, com a licença OFL
- `internal/exam` — questões, versão B e arquivos do Word das provas
- `internal/report` — os pareceres em Word; `internal/docx` escreve os documentos dos dois
- `internal/mail` — envio por SMTP
- `internal/backup` — cópias cifradas do banco e reposição
- `cmd/api` — `serve`, `migrate`, `create-school`, `backup-key`, `backup` e `restore`
- `e2e` — testes contra o binário real, Postgres e Mailpit, pela API e no navegador (Playwright)
- `deploy` — pacote para instalar num servidor: app, Postgres, HTTPS e cópia diária
- `site` — apresentação e demonstração para o GitHub Pages; `cmd/site` monta-as numa pasta
- `docs/roadmap.md` — o que está feito, o que falta e os próximos passos

## Rodar

Precisa de Go e de Docker com Compose. Em bash:

```sh
docker compose up -d db mailpit
export ADMIN_DATABASE_URL=postgres://postgres:dev@localhost:5432/app
export DATABASE_URL=postgres://app_user:dev@localhost:5432/app
APP_DB_PASSWORD=dev go run ./cmd/api migrate
go run ./cmd/api serve
```

Abrir http://localhost:8080/entrar, pedir o link e lê-lo no Mailpit, em http://localhost:8025.

As escolas são criadas à mão; o admin recebe um convite por e-mail:

```sh
go run ./cmd/api create-school -name "Colégio Exemplo" -admin admin@exemplo.com
```

| Variável | Para quê | Se faltar |
| --- | --- | --- |
| `DATABASE_URL` | `serve`, como `app_user` | erro |
| `ADMIN_DATABASE_URL` | `migrate`, `create-school`, `backup` e `restore`, como dono | erro |
| `BACKUP_PUBLIC_KEY` | `backup`: a chave pública que cifra as cópias | erro |
| `APP_DB_PASSWORD` | `migrate` define a senha do `app_user` | não mexe na senha |
| `APP_URL` | endereço público, usado nos links; com `https://` o cookie é `Secure` e o SMTP exige TLS | `http://localhost:8080` |
| `ADDR` | onde o servidor ouve | `127.0.0.1:8080` |
| `SMTP_ADDR`, `SMTP_USER`, `SMTP_PASSWORD`, `MAIL_FROM` | envio de e-mail | Mailpit local |
| `BEHIND_PROXY` | com `true`, o limite de tentativas conta o último IP de `X-Forwarded-For`; só quando ninguém chega ao app sem passar pelo proxy | conta o IP da ligação |
| `ALERT_EMAIL` | `backup -daily`: quem é avisado se uma cópia falhar | só fica no log |
| `PRIVACY_RESPONSIBLE`, `PRIVACY_CONTACT` | quem responde pelos dados e o contato, no aviso de privacidade | aparece "a preencher" e fica um aviso no log |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | login com Google | login só por e-mail |

### Login com Google

Na Google Cloud Console, criar um cliente OAuth do tipo **Aplicação Web** com o URI de redirecionamento `<APP_URL>/auth/google/callback` (localmente, `http://localhost:8080/auth/google/callback`) e passar as duas variáveis ao `serve`. Os E2E usam uma Google falsa e não precisam de credenciais.

## Instalar num servidor

O guia está em [`deploy/README.md`](deploy/README.md): instalar, atualizar, levar as cópias para fora e repor.

## Cópias de segurança

Num servidor instalado com `deploy`, tudo isto já está montado. À mão, precisam de `pg_dump` e `pg_restore` na mesma versão do servidor ou mais recente.

```sh
api backup-key -out copias.key                    # uma vez, fora do servidor; mostra BACKUP_PUBLIC_KEY
api backup -dir /var/backups/app                  # no servidor, só com a chave pública
api backup -dir /var/backups/app -daily 03:30     # o mesmo, todos os dias, sem parar
api restore -file copia-….dump.age -key copias.key # num banco vazio, tudo ou nada
APP_DB_PASSWORD=… api migrate                     # depois de repor: senha do app_user e migrações novas
```

A chave privada guarda-se fora do servidor, em dois lugares: quem entrar no servidor não abre as cópias, e quem a perder também não. Cada cópia nova apaga as que têm mais de 30 dias (`-days`), o prazo que o aviso de privacidade diz. Sessões e links de entrada não vão na cópia: depois de repor, toda a gente entra de novo.

**Depois de repor, apagar outra vez** as contas e os alunos apagados desde essa cópia. Nada no banco reposto diz quais são: por enquanto, é preciso anotar os pedidos fora dele.

## Apresentação e demonstração

`go run ./cmd/site PASTA` monta o site. O workflow `pages.yml` faz o mesmo e põe-no no GitHub Pages a cada mudança no `main`; no repositório, Settings, Pages, a origem tem de ser "GitHub Actions".

A demonstração são as telas de `internal/web`, com três módulos trocados pelos de `site/demo`: `lugar.js` (endereços depois do `#`), `api.js` (responde no lugar do servidor) e `guardado.js`. Uma rota nova da API que uma tela use tem de entrar também em `site/demo/api.js`. As regras de notas e faltas estão repetidas em `regras.js`, e um E2E compara-as com `internal/rules`. Os dados são inventados, o relógio está parado numa terça de junho, e a CSP não deixa a página falar com ninguém.

Em `/cartao/` está o ensaio da correção por fotos (`site/cartao`), sem ligação a partir da página. `cartao.js` diz onde está cada coisa no cartão à parte, `quadro.js` no quadro da primeira página, e `folha.js` põe a prova em A4, com o quadro, com marcas em cada questão ou limpa, para corrigir à mão. `leitor.js` lê uma foto de qualquer deles. `ensaio.js` e `provas.js` sabem o que se pediu em cada folha, e `simular.js` faz fotos de faz de conta para os testes. As fotos leem-se com `go test -count=1 -v -tags e2e ./e2e/leitor`, cerca de três minutos e sem base de dados; `LEITOR_AMOSTRA=4` usa outras.

## Testar

```sh
bash scripts/test-go.sh                   # formatação, vet, testes e cobertura
docker compose run --rm test-db           # isolamento no banco, numa base descartável
go test -count=1 -tags e2e ./e2e          # E2E; precisa de db e mailpit de pé
API_BIN=./api bash scripts/test-backup.sh  # cópia e reposição, com PGHOST, PGUSER e PGPASSWORD e o binário compilado
bash scripts/test-deploy.sh                # instala o pacote de raiz; precisa das portas 80 e 443 livres
docker compose down -v                    # apaga tudo
```

Na primeira vez, os E2E descarregam o Playwright e o Chromium (cerca de 200 MB, para a cache do utilizador).

Para procurar corridas nos E2E há duas variáveis:

- `E2E_RACE=1` compila a API com `-race` e falha se ela mexer na mesma memória ao mesmo tempo. Precisa de um compilador de C; o CI usa-a sempre.
- `E2E_SLOW=250ms` atrasa ao acaso, até esse tempo, cada pedido e cada resposta das telas. Demora mais de quatro minutos e não corre no CI: usar depois de mexer nas telas, com `-timeout 20m`.

Os testes de `e2e/race_test.go` fazem pedidos mesmo ao mesmo tempo: prendem a base, esperam que todos lá cheguem e soltam-na.

No Windows sem Git Bash, `go test ./...` em vez do primeiro script. Depois de mudar `db/queries` ou `db/migrations`, correr `sqlc generate` (versão em `scripts/install-tools.sh`).

## API

Entrar é por formulário (`/entrar`, `/auth/link`, `/auth/session`, `/auth/logout`) ou por `/auth/google`. O resto é JSON, com o cookie de sessão. Notas em centésimos: 750 = 7,5. Num PATCH, um campo omitido fica como está e `null` apaga o valor, onde ele é opcional.

| Rota | Métodos |
| --- | --- |
| `/api/me` | GET, PATCH; DELETE apaga a conta: `{"email"}` da própria pessoa, para confirmar |
| `/api/me/export` | GET: zip com planilhas do que a pessoa administra |
| `/api/invites/{id}/accept` | POST |
| `/api/workspaces` | POST: escola própria, de um professor cuja escola não usa o app |
| `/api/workspaces/{ws}` | GET, PATCH; DELETE só numa escola própria sem turmas |
| `…/members` | GET: o e-mail dos colegas só vai para a coordenação e a administração |
| `…/members/{pessoa}` | PATCH: o papel (`role`), só pelo admin; DELETE: sair, ou tirar alguém; devolve as matérias por entregar |
| `…/history` | GET: mudanças na escola, da mais recente para trás, 20 de cada vez (`?before=` com o último id); só para o admin |
| `…/invites` | GET, POST: `email_sent` diz se o e-mail saiu; repetir renova o prazo e manda de novo |
| `…/invites/{id}` | DELETE |
| `…/terms`, `…/classes`, `…/courses` | GET, POST; turmas e matérias aceitam `?archived=true` |
| `…/terms/{ano}` | PUT: os períodos todos do ano, por ordem |
| `…/terms/{id}`, `…/classes/{id}`, `…/courses/{id}`, `…/students/{id}` | PATCH, DELETE |
| `…/classes` | o POST aceita também `course` e `students`, e entra tudo ou nada |
| `…/students/{id}?unused=true` | DELETE: só se o aluno não tiver notas, faltas nem anotações |
| `…/classes/{id}/students` | GET, POST (lista de nomes) |
| `…/classes/{id}/students/{aluno}` | PATCH: número da chamada, entrada e saída |
| `…/classes/{id}/students/{aluno}/transfer` | POST: passa o aluno para outra turma aberta do mesmo ano, a partir de `moved_on` |
| `…/lessons/{id}`, `…/assessments/{id}` | PATCH, DELETE; com `base` (o conteúdo, ou a avaliação, de antes), o PATCH dá 412 se já for outro |
| `…/week?date=AAAA-MM-DD` | GET: as aulas dessa semana (sem `date`, a atual); `day_off` é o feriado, `cancelled_at` a aula que não aconteceu, `plan` o plano, só para quem dá a aula |
| `…/days-off` | GET, POST (lista de feriados e períodos sem aula, tudo ou nada) |
| `…/days-off/{id}` | PUT, DELETE |
| `…/billing` | GET: meses com aulas dadas ou pagos, o dia em que vencem (`due_on`), os valores por aula e como se recebe (só nas aulas particulares) |
| `…/billing/settings` | PUT: chave Pix, nome, cidade e dia do vencimento |
| `…/courses/{id}/prices/{AAAA-MM-DD}` | PUT, DELETE: valor por aula a partir desse dia, em centavos |
| `…/courses/{id}/payments/{AAAA-MM}` | PUT, DELETE: mês pago; o PUT leva o total visto, e dá 409 se já mudou |
| `…/pending?date=AAAA-MM-DD` | GET: nas matérias de quem pergunta, avaliações com notas por lançar, alunos perto do limite de faltas e aulas particulares com o pagamento atrasado (sem o valor) |
| `…/timetable` | GET: todos os horários |
| `…/courses/{id}/timetable` | POST |
| `…/timetable/{id}` | PUT, DELETE |
| `…/courses/{id}/lessons`, `…/courses/{id}/assessments` | GET, POST |
| `…/courses/{id}/plans` | GET: os planos de aula da matéria; `has_lesson` diz se ainda há aula nesse dia e hora |
| `…/courses/{id}/plans/{AAAA-MM-DD}/{HH:MM}` | PUT, DELETE; o PUT leva `base` (o `rev` que se viu, `null` se não havia plano) e dá 412 se já for outro |
| `…/exams`, `…/courses/{id}/exams` | GET: as provas de quem pergunta, em todas as matérias, e as de uma matéria; sem as questões, só quantas são e quantos pontos somam |
| `…/courses/{id}/exams/{id}` | PUT: a prova inteira, com as questões; o ID é de quem envia, e leva `base` como nos planos |
| `…/exams/{id}` | GET, DELETE |
| `…/exams/{id}/grades` | PUT: cria a coluna da prova nas notas (`term_id`, `weight`); repetir não cria outra |
| `…/exams/{id}/prova.docx`, `versao-b.docx`, `gabarito.docx` | GET: os arquivos do Word |
| `…/courses/{id}/reports/{período}` | GET: os alunos da turma com a média, as faltas e as anotações de quem pergunta nesse período, e o parecer de cada um, se o pode ler |
| `…/courses/{id}/reports/{período}/{aluno}` | PUT: o texto e se está pronto (`ready`); leva `base` como nos planos |
| `…/courses/{id}/reports/{período}/folhas.docx`, `seguidos.docx` | GET: os pareceres prontos em Word; com `?numeros=sim`, também a média e as faltas |
| `…/courses/{id}/notes` | GET: quantas anotações quem pede tem de cada aluno da turma, sem os textos |
| `…/students/{id}/notes` | GET: as anotações de quem pede sobre o aluno; para todos os outros vem vazia |
| `…/students/{id}/notes/{id}` | PUT, DELETE; o ID é de quem envia, e o PUT leva `base` como nos planos |
| `…/students/{id}/records` | GET (admin): se o aluno tem notas ou faltas, e se há anotações ou pareceres sobre ele, antes de o apagar |
| `…/courses/{id}/summary` | GET: médias, quanto precisa e faltas; `forecast` conta também os períodos em curso |
| `…/courses/{id}/scores` | GET: as notas lançadas |
| `…/lessons/{id}/attendance` | GET, PUT (a chamada inteira), DELETE (desfaz: volta a estar por fazer) |
| `…/assessments/{id}/scores/{aluno}` | PUT, DELETE; no PUT, `value` `null` é por lançar, e com `base` dá 412 se a nota já for outra |

## Pipeline

`.github/workflows/ci.yml` corre em cada PR, em cada push no `main` e às segundas.

| Job | O que faz | Falha quando |
| --- | --- | --- |
| testes | gofmt, vet, testes com `-race`, cobertura | cobertura de `internal/rules` abaixo de 90% |
| lint | golangci-lint e `sqlc diff` | qualquer aviso; código gerado desatualizado |
| banco | esquema, isolamento, e cópia de segurança com reposição, num Postgres 16; instala o pacote de `deploy` de raiz | qualquer teste |
| e2e | com a API compilada com `-race`: login, convites, chamada, notas e isolamento pela API; entrar, Hoje, Semana, Turmas, alunos, chamada, notas, provas, pareceres e Ajustes no navegador, em celular e computador; pedidos simultâneos | qualquer teste, ou acesso simultâneo à mesma memória |
| leitor | 820 fotografias simuladas, de cartões e de provas com quadro ou com marcas; só quando muda `site/cartao`, `e2e/leitor` ou as dependências | uma resposta errada dada como certa, ou fotos por ler e dúvidas acima do limite |
| segredos | gitleaks e TruffleHog no histórico todo | gitleaks: qualquer achado; TruffleHog: segredo válido ou não verificável |
| codigo | gosec, govulncheck, Semgrep | gosec: alta; Semgrep: ERROR; govulncheck: falha em função que o código chama |
| dependencias | Trivy (dependências, configuração, segredos) | alta ou crítica |

As versões das ferramentas estão fixas em `scripts/install-tools.sh`.

## Ligar no GitHub

1. Criar um repositório **público**, sem ficheiro de licença, e enviar o código para o `main`.
2. Em Settings > Rules, criar uma regra para o `main`: exigir PR e os sete jobs da tabela, sem exceções.
3. Em Settings > Advanced Security, ligar os alertas do Dependabot, o secret scanning com push protection e o CodeQL (configuração padrão).

Enquanto for público: nada de dados reais, chaves ou ficheiros `.env` em nenhum commit.

## Escolhas feitas no código (podem mudar)

- A aplicação liga como `app_user`, nunca como dono das tabelas.
- Coordenação gere o cadastro e lê os diários; só o professor da matéria escreve chamada e notas.
- Só o admin apaga turmas, matérias, matrículas e alunos; o normal é arquivar.
- Numa escola, o professor não cadastra alunos: é a coordenação.
- A lista de alunos cola-se ou abre-se de um CSV. O navegador lê o arquivo e só envia os nomes que a pessoa confirma; os números da chamada seguem a ordem da lista. Excel (`.xlsx`) não se lê: pede-se para salvar como CSV.
- Médias com uma casa decimal, meio para cima; a aprovação compara o valor arredondado.
- Nota por lançar fica fora da média; zero lançado conta.
- "Média com a recuperação" nunca baixa a nota.
- Período fechado = a data de fim já passou (hora de São Paulo). Só esses entram na média do ano.
- O link de login vale 15 minutos e uma vez; a sessão, 30 dias; o convite, 14 dias.
- Abrir o link não basta: é preciso carregar em **Entrar**, porque há leitores de e-mail que abrem links sozinhos.
- Google e link por e-mail abrem a mesma conta. A Google só liga ou cria contas de Gmail e Workspace; com outros e-mails, a pessoa usa o link.
- O e-mail de convite não traz link de entrada: a pessoa entra com o próprio e-mail e aceita.
- Só o admin convida e muda papéis; a escola nunca fica sem nenhum. Quem não é membro de um espaço recebe 404, não 403.
- Horário: a mesma matéria não pode ter duas aulas sobrepostas; matérias diferentes podem (turmas divididas em grupos).
- Editar um horário corrige também as semanas passadas. Se ele mudou a partir de um dia, põe-se `valid_until` no antigo e cria-se outro.
- Uma aula registada pertence ao horário com a mesma matéria, dia e hora de início; as outras aparecem na semana como fora do horário.
- A semana é de um espaço. Para juntar escolas e particulares, a tela pede a semana de cada um.
- Duas aulas de um professor à mesma hora são só um aviso, que se confirma: a tela junta os espaços dele. Quem coordena só vê choques dentro da escola; a API nunca conta o que o professor faz fora dela.
- O app instala-se pelo navegador (`app.webmanifest`). Precisa de HTTPS, também para o service worker (`sw.js`). Os PNG do ícone saem de `icon.svg`; o "maskable" e o da Apple não têm cantos redondos.
- Sem internet abrem Hoje, a Semana, os planos, a chamada e as notas. Os planos só se leem: mudá-los precisa de internet. O service worker guarda só as telas; os dados (com nomes, e as notas só das matérias que a pessoa dá) guarda-os a página, até 14 dias, de uma pessoa só, e apagam-se ao sair. As chamadas, o conteúdo das aulas, as avaliações e as notas por enviar ficam em `localStorage` e seguem com o app aberto, porque nem todos os navegadores enviam com ele fechado.
- Uma avaliação criada sem internet já nasce com o ID (`id` no POST), para se lançarem notas nela; repetir o pedido não cria outra. Apagar uma que já está no servidor precisa de internet.
- Ao enviar, a chamada, o conteúdo da aula, cada avaliação corrigida e cada nota levam `base`, o que o aparelho julgava estar guardado. Se já for outra, o servidor responde 412 e a pessoa escolhe com qual fica.
- No iPhone, o app instalado não partilha a sessão com o Safari: o link do e-mail abre no Safari, por isso ali se entra com o Google.
- Aula extra (reposição, troca) é uma aula sem horário: o fim calcula-se pelas horas-aula, a 50 minutos cada. Muda-se ou apaga-se na chamada dela.
- Os dias sem aula valem para o espaço todo; numa escola, marca-os a coordenação. Uma aula já registada nesse dia vale mais do que o feriado.
- Uma aula do horário que não aconteceu fica guardada, sem chamada nem faltas, para não voltar a aparecer como "sem chamada".
- Cobrança: contam as aulas com chamada feita, também com falta, a um valor por aula (não por hora-aula nem por aluno). Um pagamento guarda quanto se recebeu: se depois entrar outra aula nesse mês, vê-se o que falta. Não há pagamentos parciais.
- Um mês vence no mês seguinte, no dia que o professor escolheu (10, se não disser), igual para todos os alunos; mudar o dia muda também os meses antigos.
- O app não envia cobranças nem guarda o telefone de quem paga: abre o WhatsApp com o texto (`wa.me`) e a pessoa escolhe o contato. O código Pix (`pix.js`) faz-se no navegador e não confirma pagamentos. Não se regista que já se cobrou, porque o app não sabe se a mensagem seguiu.
- Cada escola que não usa o app é um espaço só do professor, com regras, períodos e feriados próprios, e sem convites. As aulas particulares ficam noutro.
- A exportação leva o espaço das particulares, as escolas próprias e as que a pessoa administra. O diário de uma escola em que só dá aulas é da escola; dela só leva as próprias anotações sobre os alunos.
- Excluir a conta apaga esses espaços, menos as escolas que usam o app: nelas o diário fica, com "Conta excluída" no lugar do nome. O único admin de uma escola não pode sair.
- O histórico de uma escola escrevem-no triggers no banco, na transação da mudança, e a aplicação não o altera. Guarda contas, não nomes: quem exclui a conta passa a "conta excluída", e de um aluno apagado não fica o nome. Ao fim de um ano, a mudança seguinte apaga o que passou do prazo.
- O aviso de privacidade (`/privacidade`) descreve o que o código faz. Quem mudar os dados guardados, os prazos ou quem os vê, muda também `internal/web/privacidade.html` e a data.
- Só os feriados nacionais vêm prontos; Carnaval e Corpus Christi são facultativos e ficam por escolher.
- Quem muda de turma deixa as notas e as faltas na antiga e começa a nova sem nenhuma; o que lá se fez antes de chegar não fica por lançar.
- Aula particular é uma turma do espaço pessoal sem escola; se não se der lista de alunos, o aluno é o nome da turma.
- As datas dos bimestres que a tela propõe são só um ponto de partida; o professor ou a coordenação confere com o calendário da escola.
- Um plano de aula é de uma matéria num dia e hora, e não de uma aula registada: escrevê-lo não a regista. Vai atrás da aula, ou do horário, quando mudam; se a aula deixar de existir, fica em "Planos sem aula".
- Só escreve planos quem dá a matéria; a coordenação lê-os. Copiar um plano faz outro, que se muda à parte.
- "Sem plano" só aparece a quem já fez algum, e não conta como pendente em Hoje.
- Uma prova é de uma matéria. Só a escreve quem a dá; a coordenação lê-a e baixa-a, com o gabarito. Copiar de outra faz outra, que se muda à parte.
- A prova pode ser salva e baixada com pontos a faltar ou questões por acabar: a tela avisa e não impede.
- A versão B começa pela metade das questões e roda as alternativas uma casa. Ficam por ordem as que falam das outras, como "todas as anteriores". Em "Associar", a coluna da direita sai fora de ordem nas duas versões.
- O papel que se vê no PC é desenhado no navegador (`questoes.js`) e o Word no servidor (`internal/exam`): um E2E compara-os linha a linha.
- Pôr nas notas cria uma avaliação e liga-a à prova. A partir daí são independentes: mudar ou apagar a prova não mexe nas notas, e a tela diz se o dia ou o valor já não são iguais.
- As provas não ficam no aparelho nem na fila: sem internet não abrem nem se escrevem.
- Uma anotação sobre um aluno é de quem a escreve: nem a coordenação nem o admin a leem, também dentro do banco. Só quem dá aulas ao aluno anota.
- As anotações não ficam no aparelho nem na fila: sem internet não abrem nem se escrevem.
- Apagar um aluno apaga as anotações sobre ele. Quem apaga é avisado de que existem, sem ver o texto. Quem sai de uma escola deixa de ver as suas; voltam se a pessoa voltar.
- Um parecer é de um aluno, numa matéria e num período. Em rascunho só o lê quem o escreve; pronto, também a coordenação. Mudar um pronto volta a pô-lo em rascunho.
- A coordenação vê a lista e lê os prontos na mesma tela, sem os poder mudar. As anotações nunca lhe aparecem: só o que o professor pôs no texto.
- Se a matéria muda de professor, os prontos passam e os rascunhos não: quem chega escreve os seus. No Word, cada parecer é assinado por quem o escreveu. Ao excluir a conta, os rascunhos apagam-se e os prontos ficam com a escola.
- A média e as faltas de um parecer são só do período, e não as do ano. No Word entram as do momento em que se baixa; as que estão no texto não mudam sozinhas.
- As aulas particulares não mostram a aba dos pareceres.
- Os pareceres não ficam no aparelho nem na fila: sem internet não abrem nem se escrevem.
- Um período com pareceres não se apaga, e o ano da turma deixa de poder mudar.
- Aluno que sai da turma (`left_on`) fica na lista e no resumo, com as notas e faltas que tinha.
- Só o admin tira membros; qualquer um pode sair, menos o último admin. O diário de quem sai fica, e a coordenação entrega a matéria a outro professor.
- O ano de uma turma só muda enquanto ela não tem avaliações nem pareceres, e a nota máxima de uma prova não desce abaixo de uma nota lançada.
- Uma turma arquivada sai das listas e da semana, mas continua a poder ser lida e corrigida.
- Hoje mostra as aulas de quem entrou, em todos os espaços, pela hora do aparelho. Chamadas por fazer: as desta semana e as da anterior.
- A tela da chamada só regista a aula quando se termina. As horas-aula de uma aula nova são a duração no horário a dividir por 50 minutos, arredondada (mínimo 1).
- Na tela das notas, a média do ano e "quanto precisa" contam o bimestre em curso como está agora; por isso diz "até agora". A média oficial do ano (`year_average`) continua só com os períodos fechados.
- Nota em falta: avaliação normal com data até hoje. Avaliações futuras, sem data ou de recuperação não contam.
- Os nomes dos alunos perto do limite de faltas só aparecem ao carregar em **Ver quem são**.
- A API recusa arrancar se ligar ao banco como dono das tabelas.

## Por fazer

Está tudo em [docs/roadmap.md](docs/roadmap.md): o que falta, por que ordem, e o que já está feito. Cada PR que muda isso atualiza-o.
