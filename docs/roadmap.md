# Roadmap

O que está feito, o que falta e por que ordem. É a única lista: o que não está aqui não está planeado.

**Como se mantém:** cada PR que acaba, começa ou adia alguma coisa muda este ficheiro no mesmo PR. **O que fica de fora de uma tela ou de um PR anota-se sempre aqui, na secção da área, antes de pedir a revisão.** O que se decide numa conversa entra também aqui. O repositório é público: nada de dados reais, chaves, preços ou nomes de clientes.

Atualizado em 29/12/2026.

## Agora

| | |
| --- | --- |
| A seguir | Aprovar as telas da correção por fotos, e medir o cartão-resposta com fotos de papel antes de as programar |
| Meta | Um professor usar a chamada e as notas durante um bimestre inteiro; piloto a combinar até 31/01/2027 |
| O que trava o piloto | [Pôr no ar](#pôr-no-ar), e não uma funcionalidade |

## Ordem proposta

1. **Protótipo da leitura do cartão-resposta**, com fotos tiradas em papel e com luz de sala de aula. Só se programam as telas se a leitura for fiável.
2. **Conector de IA** para provas, planos e pareceres.
3. Correção pela câmera e Raio-X da prova.
4. Visão da coordenação e conselho de classe.
5. O que está em [Mais tarde](#mais-tarde).

Pôr no ar corre em paralelo. A revisão jurídica depende de outra pessoa, por isso começa primeiro.

As fases do plano original eram: 1, turmas, chamada, notas e uso sem internet; 2, IA, provas, planos e pareceres; 3, particulares, cobrança e coordenação; 4, assistente, abas, secretaria e direção; 5, cartão-resposta. A fase 1 está completa. Mudou a ordem do resto: a cobrança, os planos, as provas e os pareceres à mão vieram antes da IA, e o protótipo do cartão antes do fim.

## O que falta

### Correção pela câmera

O maior risco técnico do plano. Há um protótipo, à parte das telas: [`site/cartao`](../site/cartao), em `/cartao/` no site. Imprime cartões de ensaio, lê as fotos no próprio aparelho e conta certas, dúvidas e erros. Um erro é o leitor ter a certeza e enganar-se; é o número que tem de ficar em zero.

Medido até agora só com fotos **simuladas** em computador: três amostras de cada, metade fáceis e metade difíceis (tortas, com sombra, desfoque e papel curvo). Nas fáceis leu-se tudo, com uma dúvida em mais de 20 mil respostas. Nas difíceis:

| Fotos difíceis | Fotografias | Por ler | Dúvidas | Erros |
| --- | --- | --- | --- | --- |
| Cartão em pé | 240 | 9 (3,8%) | 3,5% | 0 |
| Cartão deitado | 240 | 9 (3,8%) | 2,9% | 0 |
| Quadro na primeira página | 360 | 3 (0,8%) | 3,8% | 0 |
| Marcas em cada questão | 360 | 1 (0,3%) | 3,1% | 0 |

Uma dessas amostras tinha apanhado um erro: a borda de uma sombra passou por marca. O leitor agora pergunta nesses casos, e por isso tem mais dúvidas do que tinha. A foto ficou como teste.

Os dois cartões têm os mesmos pontos por milímetro na foto. Que o cartão em pé encha melhor a foto do celular, e se leia melhor por isso, é o que falta ver com papel.

As dúvidas não contam as marcas apagadas ou riscadas de propósito, em que perguntar é o que se quer. O leitor foi afinado com fotos deste mesmo simulador, por isso estes números dizem que a conta está certa, e não que lê papel a sério.

- [x] Cartão, leitor e medição
- [x] Cartão em pé, com o código em duas linhas; o leitor reconhece sozinho o formato
- [ ] **Decidir o desenho do cartão** antes de imprimir o ensaio: ver [O cartão numa prova de escola](#o-cartão-numa-prova-de-escola)
- [ ] **Medir com papel e celular**: imprimir 20 cartões, 10 em pé e 10 deitados, preenchê-los, fotografá-los com luz de sala de aula e ver o resultado. Sem isto não se programam as telas
- [ ] Afinar o leitor com essas fotos, e guardar algumas, sem nomes, como teste
- [ ] Experimentar em celulares fracos e no Safari do iPhone (só se testou no Chromium)
- [ ] Impressoras fracas, papel amassado ou reciclado e fotocópias dos cartões
- [ ] Exigir o job `leitor` na regra do `main`, como os outros sete
- [ ] Ler sem fotografar, com a câmera aberta, e avisar logo se a foto não serve
- [ ] Cartões com mais de 30 questões, ou mais de cinco letras
- [ ] Questões de associar e de completar no cartão
- [ ] Cartão-resposta impresso por aluno, com nome, número, turma, versão e marcas de leitura
- [ ] Fotografar os cartões, ou escolher várias fotos de uma vez
- [ ] Identificar o aluno e mostrar acertos, erros e nota
- [ ] Marcação duvidosa não se adivinha: o professor toca na letra certa
- [ ] Confirmar e lançar na planilha da turma; nada se lança sem confirmação
- [ ] Fila de correção, trocar de aluno, pular e digitar as respostas à mão
- [ ] Aviso de cartões por corrigir em Hoje
- [ ] Decidir se as fotos se guardam, e por quanto tempo. Para ler não é preciso: a foto não sai do aparelho
- [ ] Depois das telas, tirar o ensaio do site

Telas desenhadas para celular e PC, à espera de aprovação; nada programado. O teste com papel continua por fazer, e o que ele mostrar pode mudar as telas.

O que o desenho propõe, por aprovar:

- Um cartão por aluno, dois por folha, só com as questões de marcar; as versões A e B alternam pela lista, ou vai a A para todos.
- Cartão em pé (128 × 180 mm, com "Em pé" já escolhido) ou deitado (180 × 128 mm), à escolha ao imprimir. Se o teste em papel mostrar que um lê pior, fica só o outro.
- Dúvida, foto que não se lê e questão aberta sem pontos seguram só a nota desse aluno; as outras podem ser lançadas.
- Quando o aluno já tem nota na planilha, fica a que lá está, a não ser que o professor escolha trocar.
- As fotos ficam só no aparelho onde foram tiradas e apagam-se ao lançar as notas. As respostas lidas guardam-se, por isso dá para acabar no PC, mas sem ver a foto.

Ficou de fora do desenho:

- [ ] Digitar as respostas de um cartão que não se lê (no desenho, a nota põe-se à mão em Notas)
- [ ] Pontos de questões de completar e de associar: tratam-se como a aberta, falta desenhar com várias de uma vez
- [ ] Aviso de cartões por corrigir em Hoje, e o botão Corrigir na lista de provas
- [ ] Imprimir o cartão de um só aluno, ou cartões sem nome para quem entrou depois
- [ ] Duas fotos do mesmo aluno, e cartão de outra prova ou de outra turma
- [ ] Trocar o aluno ou a versão quando o cartão foi entregue à pessoa errada
- [ ] Fotografar sem internet e enviar as respostas depois
- [ ] Apagar as fotos quando o professor nunca chega a lançar as notas
- [ ] Mostrar ao aluno ou à família o cartão corrigido

O código do cartão leva só um número, sem nome nem turma. Só serve para questões de marcar: corrigir respostas abertas, escritas à mão, não está previsto; seria uma decisão nova.

#### O cartão numa prova de escola

O cartão tem tamanho fixo, pensado para 30 questões. Numa prova de sete ou oito fica quase vazio e parece uma folha de vestibular. Comparado em 29/12/2026 com outros:

- [Gradepen](https://www.gradepen.com): o gabarito vai na própria prova, na primeira página, logo depois do cabeçalho; recomenda até 20 questões.
- [Auto Multiple Choice](https://amc-documentation-fa0416.gitlab.io/doc/latex), de código aberto: as marcas ficam junto de cada questão, ou todas no fim; nas abertas, o professor marca os pontos no papel e a leitura soma-os.
- [ZipGrade](https://www.zipgrade.com/forms/): folhas à parte, de 20, 50 ou 100 questões, e um assistente para folhas próprias.
- [Profez](https://profez.com.br/correcao-automatica-de-provas): cartão à parte, com um código que identifica o aluno.

O dono gostou das abordagens do Gradepen e do Auto Multiple Choice, e quer que o professor escolha. Desenhado em 29/12/2026 para celular e PC. Em 02/01/2027 decidiu-se fazer os quatro como módulos, um PR cada, primeiro na página de ensaio; as telas do app vêm depois. Cada módulo tem fotografias simuladas que a pipeline lê quando o leitor muda. Em cada prova, "Como quer corrigir?":

- [x] **Quadro na primeira página**, na página de ensaio: a altura segue o número de questões, até 20 respostas; uma foto por aluno, de perto ou com a folha toda; número da chamada e pontos das abertas lidos na mesma foto
- [ ] O quadro como imagem dentro do Word
- [x] **Marcas em cada questão**, na página de ensaio: o aluno marca ao lado da resposta; uma foto por página; só para imprimir, porque em Word uma mudança no texto tirava as marcas do lugar. Cada folha leva o seu código e o número da chamada, e avisa-se da página que falta
- [x] **Cartão à parte**, em pé ou deitado, na página de ensaio, para provas compridas
- [x] **À mão**, na página de ensaio: a prova sem círculos nem código, com Nome, Nº e Nota
- [ ] À mão, pôr os pontos de cada questão no app e deixá-lo somar (hoje põe-se a nota final em Notas)
- [x] Pontos das questões abertas no papel, numa linha "só para o professor" lida na mesma foto, ou postos no app
- [x] No quadro e nas marcas, o aluno marca o número da chamada, para a prova se poder fotocopiar para a turma toda

Ficou de fora do desenho:

- [ ] Avisar de números da chamada repetidos, em falta ou por marcar, e escolher o aluno à mão
- [ ] Versão A ou B no quadro e nas marcas: cada versão leva o seu código, falta desenhar a impressão das duas
- [ ] Juntar numa só nota as páginas do mesmo aluno (o ensaio só avisa da que falta)
- [ ] Menos dúvidas perto de sombras: calcular o branco do papel sem ser por blocos
- [ ] Pontos das abertas que não cabem em sete círculos de meio em meio, ou de um em um (um valor de 1,25 ou de 3,5, por exemplo): hoje não saem no papel
- [ ] Mais de três abertas no quadro: hoje a prova não aceita o quadro; podia dar os pontos no app
- [ ] Turmas com número da chamada acima de 99, e alunos sem número
- [ ] Particulares: um só aluno, sem número da chamada
- [ ] As telas de fotografar e de conferir mostram o cartão à parte; falta vê-las com o quadro e com as marcas

#### O PDF da prova, por decidir

Investigado em 02/01/2027. O leitor precisa dos milímetros de cada círculo; todos os caminhos os dão. Uma impressão reduzida para caber na página também se lê, porque tudo se mede a partir dos quatro cantos.

| Caminho | A favor | Contra |
| --- | --- | --- |
| Navegador, como no ensaio | Já funciona: PDF vetorial de 50 a 100 KB em menos de meio segundo; sem servidor e sem dependências | Sai pela janela de imprimir, em "Salvar como PDF"; falta ver no Safari; fração com traço e raiz têm de se desenhar à mão |
| [Typst](https://github.com/typst/typst), no servidor | Um só programa (16 MB, licença Apache 2.0); fórmulas; o texto do professor entra como dados, e não como código; [diz a posição](https://typst.app/docs/reference/introspection/location/) de cada elemento | Mais um programa no servidor para atualizar; só com internet; por experimentar |
| LaTeX, no servidor ([Tectonic](https://github.com/tectonic-typesetting/tectonic), 9 MB mais os pacotes) | As melhores fórmulas; é o que usa o Auto Multiple Choice | O texto do professor passa por uma linguagem de programação, por isso tem de se limpar e isolar; pacotes à parte; só com internet; por experimentar |
| Biblioteca em Go ([gopdf](https://github.com/signintech/gopdf)) | Botão de baixar, sem programas à parte; licença MIT | Fórmulas à mão; a outra biblioteca conhecida, go-pdf/fpdf, está arquivada |

- [ ] Experimentar a mesma prova em Typst e em LaTeX, e decidir com as folhas lado a lado
- [ ] Ligar o PDF escolhido às provas do app

### Raio-X da prova

- [ ] Média da turma, e quantos ficaram acima e abaixo dela
- [ ] Acerto por questão e alternativa errada mais marcada
- [ ] Anular uma questão
- [ ] O que retomar, e lista de quem precisa de recuperação

### Provas

Escrever, baixar em Word e pôr nas notas está [feito](#feito). Ficou de fora:

- [ ] Imagens nas questões e no enunciado
- [ ] Frações, potências e raízes com o desenho próprio (hoje saem escritas, como 2/3)
- [ ] Habilidades da BNCC, de uma lista oficial no banco
- [ ] Versão adaptada: letra maior, menos texto ou uma ordem de cada vez
- [ ] Mais do que duas versões da mesma prova
- [ ] Mudar o dia ou o valor de uma prova que já está nas notas mudar também a coluna (hoje só avisa)
- [ ] Escrever e abrir provas sem internet
- [ ] Guardar sozinho enquanto se escreve (hoje só ao carregar em **Salvar a prova**, com aviso ao sair)
- [ ] Ver o papel também no celular de quem escreve (hoje só no PC; no celular baixa-se)
- [ ] Juntar questões de várias provas, ou de um banco de questões próprio (hoje copia-se a prova inteira)
- [ ] Cabeçalho da escola: logótipo, instruções e modelo próprio
- [ ] Baixar em PDF
- [ ] Mostrar a prova em Hoje, na Semana e no plano da aula em que se aplica
- [ ] Abrir os arquivos no LibreOffice e no Google Docs (só foram vistos no Word)

### IA

Tudo o resto funciona sem ela.

- [ ] Conector MCP, usado a partir da conta Claude do próprio professor
- [ ] Trocar nomes por códigos, também no texto livre; saúde fica de fora
- [ ] Gerar provas, trocar uma questão, e usar uma foto do material
- [ ] Gerar planos de aula, e a aula de retomada a partir do Raio-X
- [ ] Gerar pareceres, com o que o Claude leu à vista e avisos do que é para rever
- [ ] Tudo volta como rascunho, que o professor confirma

### Pareceres e conselho

Escrever os pareceres à mão está [feito](#feito). Ficou de fora:

- [ ] Escrever pareceres sem internet
- [ ] Guardar sozinho enquanto se escreve (hoje só ao tocar em **Salvar rascunho**)
- [ ] Pareceres nas aulas particulares
- [ ] Frases prontas do próprio professor, para usar em vários alunos
- [ ] Ver os pareceres na página do aluno, e lembrar em Hoje os que faltam no fim do bimestre
- [ ] Uma tela própria para a coordenação ler os pareceres, de todas as matérias de uma turma (hoje lê os prontos matéria a matéria, na aba do professor)
- [ ] Avisar a coordenação quando um parecer pronto volta a rascunho, e guardar as versões anteriores
- [ ] Um professor levar, em Ajustes, os pareceres que escreveu numa escola em que só dá aulas (hoje saem com quem administra, só os prontos; o professor baixa-os em Word, turma a turma)
- [ ] Avisar quando a média ou as faltas que estão no texto já não são as de agora
- [ ] Ver a folha antes de a baixar também no celular (hoje só no PC)
- [ ] Abrir os arquivos no LibreOffice e no Google Docs
- [ ] Baixar em PDF, e modelo próprio de cada escola
- [ ] Conselho de classe: notas e pareceres de todas as matérias de um aluno (o conteúdo da tela está por definir)

### Coordenação

- [ ] Visão da escola: chamadas por fazer, notas por lançar e alunos em risco

### O que ficou de fora do que já está feito

Por decidir se se faz, e quando. O das provas está em [Provas](#provas).

- [ ] Planos de aula: escrever sem internet (hoje só se leem)
- [ ] Anotações: ler e escrever sem internet; hoje não ficam no aparelho, por serem pessoais
- [ ] Avaliações: apagar sem internet uma que já está no servidor
- [ ] Cobrança: pagamentos parciais, vencimento diferente por aluno, valor por hora-aula ou por aluno
- [ ] Cobrança: registar que já se mandou a mensagem, e confirmar sozinho que o Pix entrou
- [ ] Alunos: ler a lista de um Excel (`.xlsx`); hoje pede-se CSV
- [ ] Mudança de turma: levar as notas e as faltas para a turma nova

### Mais tarde

- [ ] Assistente em conversa: contar a aula, pedir uma prova, perguntar
- [ ] Abas criadas pelo professor a partir de uma descrição
- [ ] Papéis de secretaria e direção
- [ ] Histórico das correções de notas e chamadas (hoje só regista a equipe, as turmas e as regras)
- [ ] Documentos: por definir o que guarda
- [ ] Modo discreto: por definir; a ideia é esconder dados sensíveis com a tela à vista de outros
- [ ] Atalhos em Hoje para criar prova, corrigir e escrever parecer, quando existirem
- [ ] Criar uma escola nova sem linha de comandos (`create-school`)

## Pôr no ar

O pacote de instalação está pronto e testado ([deploy](../deploy/README.md)).

Para o piloto:

- [ ] Servidor no Brasil
- [ ] Domínio
- [ ] Conta de envio de e-mail (SMTP)
- [ ] Endereço do servidor autorizado no login com Google
- [ ] Guia de primeira utilização
- [ ] Ler um código Pix copia e cola do app com o app de um banco, e confirmar o nome e o valor

Antes de qualquer dado real de alunos:

- [ ] Aviso de privacidade: responsável, contato, base legal, e empresas que alojam e enviam e-mail
- [ ] Revisão jurídica; só depois se tira "Rascunho"
- [ ] Cópias fora do servidor sem ser à mão, apagadas lá também ao fim de 30 dias
- [ ] Registo do que foi apagado, para repetir depois de repor uma cópia
- [ ] Plano de incidentes (LGPD)

Depois:

- [ ] ZAP e deploy a partir do GitHub: staging automático, produção manual
- [ ] Checklist OWASP ASVS nível 2
- [ ] Repor uma cópia todos os meses, para confirmar que serve
- [ ] A tabela `sync_mutations` não se usa: tirá-la ou dar-lhe uso
- [ ] Nome do app e preço, depois do piloto

## Feito

| Área | O que há | PRs |
| --- | --- | --- |
| Entrar | Link por e-mail e Google, sem senha | [#1](https://github.com/cristovaoolegario/app-professores/pull/1) |
| Hoje | Próxima aula, o dia, o que está parado e alunos perto do limite de faltas | [#4](https://github.com/cristovaoolegario/app-professores/pull/4) |
| Semana e horário | Grade com todas as escolas e particulares, aulas extra, feriados, aulas que não aconteceram, aviso de choque | [#2](https://github.com/cristovaoolegario/app-professores/pull/2), [#8](https://github.com/cristovaoolegario/app-professores/pull/8), [#10](https://github.com/cristovaoolegario/app-professores/pull/10), [#11](https://github.com/cristovaoolegario/app-professores/pull/11), [#15](https://github.com/cristovaoolegario/app-professores/pull/15) |
| Turmas e alunos | Lista colada ou CSV, mudança de turma, arquivo | [#7](https://github.com/cristovaoolegario/app-professores/pull/7), [#12](https://github.com/cristovaoolegario/app-professores/pull/12), [#25](https://github.com/cristovaoolegario/app-professores/pull/25) |
| Chamada | Faltas, justificadas, desfazer, o que foi dado | [#3](https://github.com/cristovaoolegario/app-professores/pull/3), [#5](https://github.com/cristovaoolegario/app-professores/pull/5) |
| Notas | Planilha, médias, recuperação, quanto precisa, copiar para o diário da escola | [#6](https://github.com/cristovaoolegario/app-professores/pull/6) |
| Regras por escola | Períodos, média mínima, recuperação, limite de faltas | [#13](https://github.com/cristovaoolegario/app-professores/pull/13) |
| Planos de aula | Tema e roteiro em minutos, ver durante a aula, copiar para outra | [#31](https://github.com/cristovaoolegario/app-professores/pull/31) |
| Provas | Cinco tipos de questão, versão B, gabarito com erros comuns, baixar em Word, copiar de outra e pôr nas notas | [#35](https://github.com/cristovaoolegario/app-professores/pull/35) |
| Pareceres | Um por aluno, matéria e bimestre; tocar no que já se registou para o pôr no texto; rascunho e pronto; copiar e baixar em Word | [#37](https://github.com/cristovaoolegario/app-professores/pull/37) |
| Anotações sobre os alunos | Depois da chamada ou na página do aluno; só o autor as vê | [#32](https://github.com/cristovaoolegario/app-professores/pull/32) |
| Aulas particulares | Valor por aula, total do mês e pago; mensagem de cobrança com Pix e aviso de atraso | [#16](https://github.com/cristovaoolegario/app-professores/pull/16), [#34](https://github.com/cristovaoolegario/app-professores/pull/34) |
| Sem internet | Chamada, notas, avaliações e conteúdo da aula, que seguem depois | [#17](https://github.com/cristovaoolegario/app-professores/pull/17), [#24](https://github.com/cristovaoolegario/app-professores/pull/24), [#27](https://github.com/cristovaoolegario/app-professores/pull/27) |
| Equipe | Convites, papéis, saídas e histórico de mudanças | [#18](https://github.com/cristovaoolegario/app-professores/pull/18), [#20](https://github.com/cristovaoolegario/app-professores/pull/20) |
| Dados e privacidade | Baixar os dados, excluir a conta, aviso (rascunho) | [#14](https://github.com/cristovaoolegario/app-professores/pull/14), [#19](https://github.com/cristovaoolegario/app-professores/pull/19) |
| Instalação | App instalável no celular e no PC; pacote de servidor; cópias cifradas e reposição | [#9](https://github.com/cristovaoolegario/app-professores/pull/9), [#21](https://github.com/cristovaoolegario/app-professores/pull/21), [#23](https://github.com/cristovaoolegario/app-professores/pull/23) |
| Apresentação | Página e demonstração guiada no GitHub Pages | [#22](https://github.com/cristovaoolegario/app-professores/pull/22), [#30](https://github.com/cristovaoolegario/app-professores/pull/30) |
| Testes | Pedidos simultâneos; esperas do E2E | [#26](https://github.com/cristovaoolegario/app-professores/pull/26), [#29](https://github.com/cristovaoolegario/app-professores/pull/29) |

## Decisões que valem para tudo

- As telas novas desenham-se e aprovam-se antes de se programarem, para celular e PC.
- Cada fluxo traz os seus testes E2E. O `main` só aceita PR com os sete jobs a passar, e cada junção é autorizada à parte.
- Sem dados reais até a revisão jurídica estar feita.
- Alunos e pais não têm conta. A escola é dona das turmas dela; o professor, das aulas particulares.
- Nas escolas, a coordenação cadastra turmas e alunos; só o admin apaga, convida e muda papéis.
- As anotações sobre um aluno são só de quem as escreve, e nunca ficam no aparelho. Um parecer é só de quem o escreve até estar pronto; depois, a coordenação também o lê.

As escolhas mais pequenas, feitas no código, estão no [README](../README.md#escolhas-feitas-no-código-podem-mudar).
