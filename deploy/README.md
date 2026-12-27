# Instalar num servidor

Um servidor Linux com o app, o Postgres, o HTTPS (Caddy) e uma cópia cifrada por dia. Enquanto o aviso de privacidade for rascunho, só com dados inventados.

## Antes de começar

- Servidor com 2 GB de memória, [Docker Engine](https://docs.docker.com/engine/install/) 25 ou mais recente e o plugin Compose.
- Portas 80 e 443 abertas para todos, e a do SSH só para quem administra. Mais nenhuma.
- Um domínio com um registo A para o IP do servidor. Sem registo AAAA: por IPv6, o limite de tentativas pode contar toda a gente como uma só pessoa.
- Uma conta de envio de e-mail por SMTP com STARTTLS (porta 587).
- A chave das cópias, criada **no seu computador**, nunca no servidor:

  ```sh
  go run ./cmd/api backup-key -out copias.key
  ```

  Guarde `copias.key` em dois lugares. Sem ela, nenhuma cópia se abre. Para o servidor vai só a linha `BACKUP_PUBLIC_KEY`.

## Instalar

```sh
git clone https://github.com/cristovaoolegario/app-professores.git
cd app-professores/deploy
./instalar.sh        # cria .env, com as senhas do banco já geradas
nano .env            # preencher
./instalar.sh        # constrói, instala e espera que tudo responda
```

O Caddy pede o certificado sozinho e renova-o. Se o endereço não abrir, veja `docker compose logs caddy`: quase sempre é o DNS ou a porta 80. Para o login com Google, junte `https://DOMÍNIO/auth/google/callback` aos endereços autorizados na Google.

Criar a primeira escola:

```sh
docker compose exec copias api create-school -name "Colégio Exemplo" -admin admin@exemplo.com
```

## Atualizar

```sh
git pull && ./instalar.sh
```

Faz uma cópia do banco antes de mudar alguma coisa. O app para alguns segundos.

## Cópias

Uma por dia, às 03:30 de Brasília, e outra ao arrancar se não houver nenhuma das últimas 24 horas. Ficam 30 dias. Se uma falhar, o servidor manda um e-mail para `ALERT_EMAIL` e tenta de hora a hora. Se o servidor inteiro parar, ninguém avisa: para isso é preciso um serviço de fora a vigiar `https://DOMÍNIO/healthz`.

`docker compose ps` mostra `copias` como `unhealthy` quando não há uma cópia das últimas 26 horas.

**As cópias ficam no mesmo servidor.** Se ele se perder, perdem-se com ele. Leve-as para fora com regularidade, a partir do seu computador:

```sh
ssh SERVIDOR "cd app-professores/deploy && rm -rf ~/copias-fora && docker compose cp copias:/copias ~/copias-fora"
scp -r SERVIDOR:copias-fora .
```

Fora do servidor nada as apaga: passados 30 dias, apague-as também aí. É o prazo do aviso de privacidade.

## Repor

Leve a cópia e a chave privada para o servidor e, em `deploy`:

```sh
./repor.sh ../../copia-20270608T063000Z.dump.age ../../copias.key
```

O app fica parado durante a reposição. O banco de antes não se apaga: muda de nome, e volta sozinho ao lugar se alguma coisa falhar. No fim, o comando diz como o apagar.

Depois: apague a chave privada do servidor e **apague outra vez as contas e os alunos apagados desde essa cópia**. Todos têm de entrar de novo.

Num servidor novo, instale primeiro e reponha a seguir.
