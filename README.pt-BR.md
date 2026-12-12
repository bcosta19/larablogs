<p align="center">
  <img src="internal/web/static/favicon.svg" width="96" height="96" alt="Ícone do gblog">
</p>
<h1 align="center">gblog</h1>
<p align="center"><strong>Um radar pessoal de blogs e feeds RSS que avisa por e-mail cada artigo novo.</strong></p>
<p align="center">
  <a href="#o-que-ele-faz">Recursos</a> ·
  <a href="#telas">Telas</a> ·
  <a href="#começo-rápido">Começo rápido</a> ·
  <a href="#configuração">Configuração</a> ·
  <a href="#deploy">Deploy</a> ·
  <a href="#desenvolvimento">Desenvolvimento</a> ·
  <a href="README.md">English</a>
</p>

O gblog acompanha os blogs que você segue, verifica os feeds deles a cada hora e manda um e-mail quando
aparece um artigo novo. É um binário Go único: serve HTML gerado no servidor (templ + Tailwind CSS,
com htmx em alguns pontos), roda o worker de e-mail e a verificação de hora em hora, e guarda tudo num
arquivo SQLite. Todas as páginas funcionam sem JavaScript.

Ele nasceu como Larablogs, um app Laravel + Vue, e foi portado para Go para pesar menos num servidor
doméstico (veja [o consumo](#consumo) e [o plano do port](docs/go-port-plan.md)).

---

## Telas

<p align="center">
  <img src="docs/screenshots/gblog-dark.png" alt="Painel do gblog no tema editorial escuro padrão, com o formulário de inscrição e as publicações cadastradas" width="100%">
</p>

*O tema editorial escuro padrão: formulário de inscrição, estatísticas e publicações cadastradas.*

<p align="center">
  <img src="docs/screenshots/gblog-posts.png" alt="Aba de artigos recentes do gblog, com o blog e a data de cada artigo" width="100%">
</p>

*Artigos recentes: cada artigo com o blog de origem, a data e um link para o leitor interno.*

<p align="center">
  <img src="docs/screenshots/gblog-light.png" alt="Painel do gblog no tema claro marfim" width="100%">
</p>

*O mesmo painel no modo claro.*

---

## O que ele faz

| Recurso | Detalhes |
|---|---|
| **Descoberta de feed** | Cole o endereço do blog; o gblog acha o feed RSS/Atom nas tags `<link>` da página ou nos caminhos de costume (`/feed`, `/rss`, `/atom.xml`, ...). |
| **Sem enxurrada de e-mails ao cadastrar** | A primeira verificação de um blog arquiva o que já foi publicado. Só os artigos que aparecem depois geram e-mail. |
| **Verificação de hora em hora** | Todo blog ativo é verificado na hora cheia; qualquer blog também pode ser verificado na hora, pausado, retomado ou removido. |
| **Alertas por e-mail** | Os alertas saem pelo [Resend](https://resend.com) e entram numa fila no SQLite, na mesma transação que grava o artigo, com três tentativas. O painel mostra os alertas que não foram entregues. |
| **Leitor interno** | Abre o artigo como texto limpo dentro do app. O acesso é protegido contra SSRF: só endereços públicos nas portas 80/443, validados de novo a cada redirecionamento. |
| **Temas e idiomas** | Cinco temas (Editorial, com modo escuro e claro; Linear / Raycast; Hacker TUI; Neo-Brutalism; Apple Bento) e cinco idiomas (Português, English, Español, Français, Deutsch). As preferências ficam em cookies, então o servidor já devolve a página certa. |
| **Um só dono** | Uma conta privada, sem cadastro. O primeiro login pede uma senha nova. |

---

## Começo rápido

Requisitos: Go 1.27.5 (fixado no `mise.toml`; `mise install` instala).

```sh
git clone git@github.com:bcosta19/gblog.git
cd gblog

export APP_ENV=local
export APP_KEY="base64:$(head -c 32 /dev/urandom | base64)"   # guarde: veja Configuração
export DB_DATABASE=/tmp/gblog.sqlite

go run ./cmd/gblog account bootstrap   # pede o e-mail do dono e uma senha temporária
go run ./cmd/gblog serve               # http://localhost:8080
```

Fora de produção, e enquanto as configurações de e-mail não forem salvas, os e-mails vão para o log em
vez de serem enviados.

### Comandos

```sh
gblog serve                  # migra e sobe o servidor web + worker de e-mail + verificação de hora em hora
gblog check [--blog=ID]      # verifica os feeds agora (um blog com --blog, mesmo pausado)
gblog account bootstrap      # cria o dono, ou troca a senha dele com --reset
                             # (--email-file / --password-file para instalação sem interação)
gblog migrate                # aplica as migrations pendentes
gblog healthcheck            # sai com 0 quando o servidor local responde /up (usado pelo Docker)
```

---

## Configuração

| Variável | Padrão | Observações |
|---|---|---|
| `APP_KEY` | obrigatória | `base64:` + 32 bytes aleatórios. Cifra a chave do Resend guardada no banco: trocá-la torna essa chave ilegível. |
| `APP_PREVIOUS_KEYS` | | Chaves antigas, separadas por vírgula, que ainda decifram. |
| `APP_ENV` | `production` | Fora de produção, e-mail sem configuração salva vai para o log. |
| `DB_DATABASE` | `database/database.sqlite` | `/data/database.sqlite` na imagem Docker. |
| `GBLOG_LISTEN` | `:8080` | Endereço em que o servidor escuta. |
| `GBLOG_SECURE_COOKIES` | `false` | Use `true` quando servido por HTTPS. |
| `APP_LOCALE` | `en` | Idioma das mensagens escritas fora de uma requisição (CLI, agendador). |

**E-mail.** Entre, abra *E-mail* no menu e informe uma chave de API do Resend (basta uma chave só de
envio) e o remetente. Use um remetente de domínio verificado: `onboarding@resend.dev` só entrega no
endereço dono da conta Resend. A mesma página envia um e-mail de teste e acompanha a entrega.

---

## Deploy

O `compose.yaml` roda um container endurecido: sistema de arquivos raiz somente leitura, sem
capabilities, UID/GID 1000 e imagem distroless de uns 32 MB. Ele publica HTTP só nos endereços de VPN
privados que você informar.

```sh
docker compose --env-file /private/compose.env build
docker compose --env-file /private/compose.env run --rm gblog account bootstrap \
  --email-file /data/owner-email --password-file /data/owner-password
docker compose --env-file /private/compose.env up -d
```

O arquivo de ambiente do Compose define `GBLOG_VERSION`, `GBLOG_ENV_FILE` (o ambiente da aplicação,
acima), `GBLOG_DATA_DIR` (diretório do host com dono UID 1000, montado em `/data`),
`GBLOG_NETBIRD_IPV4`, `GBLOG_NETBIRD_IPV6`, `GBLOG_TAILSCALE_IPV4` e, opcionalmente, `GBLOG_PORT`
(padrão 80). O `gblog serve` migra o banco ao subir.

Os endereços de VPN podem ainda não existir quando o Docker sobe após um reboot, e aí a porta não é
publicada. Permita que o host use endereços que ainda não tem:

```sh
printf 'net.ipv4.ip_nonlocal_bind = 1\nnet.ipv6.ip_nonlocal_bind = 1\n' | sudo tee /etc/sysctl.d/90-gblog-vpn-bind.conf
sudo sysctl --system
```

Faça backup do banco com o backup do SQLite (`VACUUM INTO` ou `.backup`), não copiando o arquivo em
uso, e guarde a `APP_KEY` junto. O `/up` é público; todo o resto exige o login do dono.

### Consumo

Medido no servidor doméstico quando o gblog substituiu a stack Laravel (6 blogs, 2.387 artigos):

| | Laravel (app + worker + scheduler) | gblog |
|---|---|---|
| Imagem | 794 MB | 31,6 MB |
| Memória ociosa | ~84 MB | ~8 MB |

---

## Desenvolvimento

Você precisa do Go e do binário standalone do Tailwind CSS fixado no `mise.toml`. Não há Node.

```sh
go tool templ generate -path internal/web/views                                   # depois de editar *.templ
$(mise which tailwindcss) -i web/app.css -o internal/web/static/app.css --minify # depois de mudar classes
bin/ci                                                                            # gate completo
```

Os `*_templ.go` gerados e o `internal/web/static/app.css` ficam no git, e o `bin/ci` falha quando estão
desatualizados. O `bin/ci` roda gofmt, vet, staticcheck, govulncheck, `go test -race` e, com Chromium
ou Chrome instalado, os testes de navegador (`go test -tags browser ./internal/web/`).

- **A identidade dos artigos é crítica.** Os GUIDs precisam ficar exatamente como estão: se mudarem,
  todo artigo guardado parece novo e é enviado de novo. As fixtures em `internal/feed/testdata/golden`
  foram gravadas com o parser PHP original e fixam esse comportamento. Feeds reais podem ir para
  `internal/feed/testdata/corpus/`, que o git ignora.
- **Compatibilidade com o Laravel.** O schema, os timestamps e a chave do Resend cifrada mantêm o
  formato do app Laravel (`internal/laravelcompat`), então um banco criado pelo Larablogs funciona como
  está. O gblog o adota na primeira subida e apaga as tabelas que só o Laravel usava.
- **Repositório público.** Os testes usam só endereços de documentação (`192.0.2.0/24`,
  `198.51.100.0/24`, `203.0.113.0/24`, e `100.64.0.1` para CGNAT).
