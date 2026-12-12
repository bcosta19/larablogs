# Plano de port do Larablogs para Go: gblog

Objetivo: trocar os três containers PHP (`app` com Apache, `worker`, `scheduler`) **e** o front
Vue/Inertia/Vite por **um binário Go**, todo o código numa linguagem só. O HTML é gerado no servidor
com `templ`, e não há JavaScript escrito à mão nem Node no build. O app mantém o comportamento, o banco
SQLite e o visual de hoje. O foco é reduzir RAM, CPU ociosa e tamanho de imagem no homelab.

Princípios:
1. **O banco continua compatível nos dois sentidos.** O binário Go lê o SQLite que o Laravel criou e só
   adiciona tabelas novas. A troca não exige migração de dados, e o rollback é religar os containers PHP.
2. **Tudo funciona sem JS.** Formulários são `<form>` HTML normais com POST, redirect e GET. O `htmx`
   (arquivo copiado para o repo, sem build) só melhora a experiência em pontos específicos.
3. **Mesmo repo, lado a lado.** O código Go fica em `gblog/` dentro deste repo enquanto o PHP continua
   em produção. O Laravel é a referência de comportamento até o corte. Depois o Go sobe para a raiz e o
   repo é renomeado (fase 8).

## Estado (2026-12-12)

Fases 0 a 6 feitas no branch `feat/gblog` (PRs #10 e #11), em commits pequenos, com `gblog/bin/ci`
passando: gofmt, vet, staticcheck, govulncheck, `go test -race`, testes de navegador e checagem de
que o templ e o CSS gerados estão em dia.

**Fase 7 feita em 2026-12-12**: o homelab roda o gblog (`471ce76`) no lugar da stack PHP. Detalhes e
números na seção 7.1.

**Fase 8 feita no mesmo dia**, a pedido do dono, sem esperar as semanas previstas. O repo virou
`bcosta19/gblog`, o Laravel saiu e o módulo Go subiu de `gblog/` para a raiz (por isso os caminhos
`gblog/...` deste documento são anteriores à mudança). A migration `0004_drop_laravel_tables` apagou
as tabelas que só o Laravel usava. Com isso, voltar ao PHP só é possível restaurando
`precutover-gblog-<ts>.sqlite`, o que perde o que mudou depois. O projeto no ai-memory foi renomeado
para `bcosta19-gblog`, e o `.ai-memory.toml` mantém a identidade antiga
(`github.com/bcosta19/larablogs`), à qual a memória está ligada.

Paridade do `check` validada numa cópia do banco local de desenvolvimento (4 feeds reais): PHP e Go
encontraram os mesmos 35 posts (GUID, título, URL e data idênticos) e enfileiraram 35 alertas cada um.
Depois, o Go sobre o banco verificado pelo PHP, e o PHP sobre o banco verificado pelo Go, encontraram
0 posts novos. Ainda falta repetir isso numa cópia do banco de produção, no corte.

Repetido numa cópia do banco de produção no corte: ver a seção 7.1.

### O que mudou em relação ao plano

- **Sem `sqlc`, `goose` e `scs`.** São poucas queries, então o SQL é escrito à mão em
  `internal/store`. As migrations são próprias, embutidas em `internal/db/migrations` e controladas
  pela tabela `gblog_migrations`; a baseline detecta o schema do Laravel e recusa um schema
  desatualizado. As sessões também são próprias: tabela `go_sessions`, com o token guardado como
  sha256, validade deslizante de 120 min, flash, erros por "bag" e old input.
- **Sem `goquery`.** A descoberta e o leitor usam `golang.org/x/net/html` diretamente. O parser de
  feed usa um DOM mínimo sobre `encoding/xml`.
- **Pacotes:** `internal/mailer` (não `mail`). O scheduler fica em `internal/app`, os estáticos em
  `internal/web/static`, a entrada do Tailwind em `gblog/web/app.css` e os golden em
  `internal/feed/testdata`. O corpo HTML do e-mail usa `html/template`.
- **Configuração:** `GBLOG_LISTEN`, `GBLOG_SECURE_COOKIES`, `DB_DATABASE`, `APP_LOCALE`. Não existem
  `LISTEN_ADDR` nem `MAIL_MAILER`: fora de produção e sem configuração salva, o e-mail vai para o log.
- **Rotas:** formulários HTML só fazem GET e POST. Por isso `PUT /account/password`,
  `PATCH /blogs/{id}/toggle` e `DELETE /blogs/{id}` viraram `POST /account/password`,
  `POST /blogs/{id}/toggle` e `POST /blogs/{id}/delete`. `GET /settings/mail/test/{id}` devolve um
  fragmento HTML para o polling do htmx e JSON quando o cliente pede `Accept: application/json`.
- **Estado na URL em vez de JS:** aba (`?tab=posts`), tamanho da fonte do leitor (`?size=`) e teste de
  e-mail acompanhado (`?mail_test=<id>#mail`). As sugestões de feed enviam o formulário por GET e
  mantêm o que já foi digitado.
- **Preferências:** cookies `gblog_locale` (com o `larablogs_locale` antigo como alternativa),
  `gblog_theme` e `gblog_theme_mode`. O modo escuro é o padrão, como no Vue.
- **Seletores de teste:** `dusk="..."` virou `data-test="..."`.
- **Build:** os `*_templ.go` e o `app.css` gerados ficam no git (o `bin/ci` falha se estiverem
  velhos). O Dockerfile precisa só do Go, e o runtime é `distroless/static-debian12` com UID/GID
  1000, como os containers PHP. O `gblog serve` aplica as migrations ao subir.
- **Testes de navegador:** o `LarablogsTest.php` tem 13 testes, não 26. Os 13 foram portados para
  `chromedp`, mais um de remoção com confirmação e um com JavaScript desligado
  (`go test -tags browser ./internal/web/`).
- **Fora do port:** o `DatabaseSeeder` (assinaturas de exemplo para desenvolvimento).

---

## 1. Decisões

| Tema | Decisão | Motivo |
|---|---|---|
| Nome | **gblog**: módulo `github.com/bcosta19/gblog` (já no nome final), binário `gblog` | "larablogs" remete a Laravel |
| Onde fica | **Este repo**, branch `feat/gblog`, módulo Go em **`gblog/`** (não na raiz) | Na raiz, o Go trataria o `vendor/` do Composer como vendoring de módulos Go e o build falharia ("inconsistent vendoring"). O `./...` também varreria o `node_modules/`. Na subpasta, os dois toolchains convivem. Os testes golden leem as mesmas fixtures que o script PHP. |
| Go | 1.27 (já instalado). Fixar no `mise.toml` da raiz, ao lado de PHP e Node | `net/http` com rotas por método, `http.CrossOriginProtection`, `log/slog` |
| HTTP | `net/http` da stdlib, sem framework | São 15 rotas e um usuário |
| Views | **`a-h/templ`** | Templates compilados para Go, com checagem de tipos. O `templ generate` roda no build. |
| CSS | **Binário standalone do Tailwind v4** (sem Node) | As classes dos `.vue` são copiadas como estão para os `.templ`, o que reduz muito a reescrita. O CSS gerado é embutido no binário. |
| Interatividade | HTML puro + **`htmx` copiado para o repo** (`static/htmx.min.js`, versão fixada, sem npm) | Só para a espera pelo e-mail de teste e para ações sem recarregar a página. Sem JS, tudo continua funcionando. |
| Preferências do cliente | Cookies `gblog_locale`, `gblog_theme`, `gblog_theme_mode` lidos pelo servidor | Substituem o `localStorage` e o script inline do `app.blade.php`. O servidor já devolve o HTML com o tema e o idioma certos. |
| i18n | Um único catálogo no servidor: as 22 chaves de `lang/*.json` + o `resources/js/i18n/index.ts` (816 linhas) convertidos uma vez para `internal/i18n/locales/{pt-BR,en,es,fr,de}.json`, embutidos | Placeholders `{count}` e `:blog`. A chave que faltar cai no inglês, como hoje. |
| SQLite | `modernc.org/sqlite` (Go puro, sem cgo) + `sqlc` | Binário estático e imagem `distroless/static` |
| Migrations | `goose`, com uma migration "baseline" que detecta o schema do Laravel | Ver seção 4 |
| Fila | Tabela própria `go_jobs` (~120 linhas), worker em goroutine | Precisa enfileirar dentro da mesma transação, com 3 tentativas, backoff de 60 s e um gancho `failed()` |
| Scheduler | `time.Ticker` alinhado à hora cheia + `sync.Mutex` (equivale ao `withoutOverlapping`) | Uma rotina só |
| Sessão | `alexedwards/scs` com store na tabela nova `go_sessions` | A tabela `sessions` do Laravel tem outro schema. Não reaproveitar. |
| CSRF | `http.CrossOriginProtection` (Sec-Fetch-Site/Origin) | Vale para formulários HTML e requisições htmx, sem tokens |
| Senha | `golang.org/x/crypto/bcrypt` | Aceita os hashes `$2y$` do Laravel, e o PHP aceita os `$2a$` gerados pelo Go |
| Criptografia da `api_key` | Encrypter **compatível com o do Laravel** (AES-256-CBC + HMAC-SHA256, payload base64/JSON) usando a mesma `APP_KEY` | Mantém o rollback e dispensa recadastrar a chave |
| HTML externo | `golang.org/x/net/html` + `goquery` | Descoberta de feed e leitor |
| XML de feed | Port fiel do `FeedParser` com `encoding/xml` (ou `beevik/etree`) | Ver seção 3: o GUID precisa sair **idêntico** |
| E-mail | `wneessen/go-mail`, SMTPS em `smtp.resend.com:465`. Corpo do e-mail também em `templ` | Paridade com o `MailSettings` e o `NewBlogPostNotification` |
| Testes de navegador | `chromedp`, reaproveitando os seletores `dusk="..."` (viram atributos `data-test`) | Tudo fica em Go. Boa parte vira teste `httptest` sobre o HTML. |

## 2. Estrutura

Durante a transição, tudo abaixo fica em `gblog/`. Na fase 8 sobe para a raiz.

```
go.mod                    module github.com/bcosta19/gblog
cmd/gblog/main.go         subcomandos: serve | check [--blog=ID] | account bootstrap | migrate | healthcheck
internal/config           env (APP_KEY, DB_PATH, APP_ENV, LISTEN_ADDR, MAIL_MAILER=log|smtp)
internal/db               abrir com pragmas, pool de escrita, migrations, queries sqlc
internal/laravelcompat    encrypter do Laravel e formato de timestamp "2006-01-02 15:04:05"
internal/safehttp         port do PublicArticleUrl + PublicHttp (proteção contra SSRF)
internal/feed             parser, descoberta, CheckBlog
internal/reader           port do ArticleReader + cache em memória com TTL de 6h
internal/mail             configurações, envio, corpo dos e-mails (texto + HTML) por idioma
internal/queue            tabela go_jobs, enqueue(tx), worker, retries, failed hooks
internal/scheduler        ticker de hora em hora + mutex
internal/i18n             catálogo embutido, T(locale, key, params), negociação de idioma
internal/web              handlers, middleware (auth, dono, troca de senha, rate limit, idioma,
                          tema), flash, erros de validação, old input
internal/web/views        *.templ: layout, Login, ChangePassword, Dashboard, BlogPosts, Reader
internal/web/views/themes *.templ: editorial (padrão), bento, linear, neobrutalism, terminal
static/                   htmx.min.js, favicons, fontes (Instrument Sans self-hosted), app.css de entrada
migrations/               SQL do goose
testdata/golden/          XMLs sintéticos + JSON esperado, gerado pelo FeedParser PHP
bin/ci                    gate local do Go (o bin/ci da raiz continua sendo o do PHP)
```

Fora de `gblog/`, só entram scripts PHP de apoio à paridade (por exemplo, o comando que gera os JSONs
golden e os payloads cifrados para o teste do encrypter). Eles saem junto com o Laravel na fase 8.

## 3. Mapa de paridade (PHP para Go) e armadilhas

### Feeds: o ponto mais sensível
- **GUID igual ao do PHP.** O `FeedParser` deriva o GUID assim: `id`/`guid`, senão o link cru, senão
  `sha256:` de `title\0date\0description`. Acima de 250 bytes vira `sha256:` do valor, e há ainda o
  `legacy_guid`. Se o Go gerar um GUID diferente, **todo post antigo vira "novo" e dispara e-mail**.
  Portanto, nada de `gofeed` para identidade. O port é linha a linha.
- **Testes golden.** Script PHP que roda o `FeedParser` sobre um corpus de XMLs e grava JSON. O teste Go
  compara o resultado campo a campo. O corpus inclui os feeds reais assinados (baixados uma vez, **fora
  do git**, porque o repo é público) e fixtures sintéticas (Atom com `xml:base`, RSS com `dc:date`, item
  sem guid/link, guid > 250 bytes, itens que compartilham `legacy_guid`).
- **Charset.** `encoding/xml` só lê UTF-8 sem ajuda. É preciso definir `Decoder.CharsetReader =
  charset.NewReaderLabel` (`x/net/html/charset`).
- **Datas.** O `Carbon::parse` é muito permissivo. Em Go, usar uma lista de layouts (RFC1123/1123Z/822,
  RFC3339 com e sem frações, variantes sem segundos) ou `araddon/dateparse`, sempre em UTC. Os testes
  golden cobrem isso.
- **`CheckBlog`.** Manter a transação com releitura do blog, a regra de que um snapshot concorrente já
  gravou a baseline, a adoção do `legacy_guid` (com desempate por URL), o `firstOrCreate` por
  `(blog_id, guid)`, o enfileiramento só quando `baselined_at != nil && is_active`, e a atualização de
  `title`/`baselined_at`/`last_checked_at`/`last_error`. Em caso de erro, gravar `last_error` (mensagem
  traduzida quando for `FeedException`, genérica nos demais casos).
- **Descoberta.** Limite de 4 `<link rel=alternate>`, depois os caminhos comuns (`/feed`, `/rss`, `/rss.xml`,
  `/feed.xml`, `/atom.xml`, `/index.xml`) com e sem o prefixo do path, respeitando `<base href>`, com
  prazo total de 20 s.

### Proteção contra SSRF
- Validação da URL igual à do `PublicArticleUrl`: só http/https, sem userinfo, sem caracteres de controle,
  porta 80/443, todos os IPs resolvidos públicos, e as mesmas faixas bloqueadas (CGNAT, TEST-NETs,
  198.18/15, multicast; no IPv6, só `2000::/3` e nunca `2001:db8::/32`), usando `net/netip`.
- Fixar o IP: um `Transport.DialContext` próprio conecta **no IP já validado**. Um `Dialer.Control` refaz
  a checagem do endereço real como segunda barreira.
- `Proxy: nil`, `CheckRedirect` devolvendo `http.ErrUseLastResponse` e laço manual de até 5
  redirecionamentos, revalidando cada destino. Corpo limitado com `io.LimitReader(max+1)`. Prazo via
  `context.WithDeadline`. User-Agent `gblog/1.0`.
- Resolver injetável (interface), como o `addresses()` sobrescrito nos testes. Nos testes, só IPs de
  documentação (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`) e `100.64.0.1`.

### Fila e e-mail
- `NotifyBlogPost`: pular se já tiver `notified_at`, se o post não existir ou se o blog estiver pausado.
  Sem configuração de e-mail em produção, falhar. Gravar `notified_at` e limpar `notification_error`.
  Após 3 tentativas, gravar `notification_error = 'Article notification could not be delivered.'`.
  **Nunca** registrar no log o erro SMTP bruto, porque ele traz endereços.
- `SendMailTest`: pular se o status já for `sent`, e marcar `failed` ao esgotar as tentativas. O
  destinatário fica cifrado no payload (paridade com `ShouldBeEncrypted`).
- O e-mail de novo post usa assunto `[gblog] ...`, as linhas, a data em UTC no formato `LLL` do
  idioma e um botão "Read the article". O `LLL` sai de um mapa de layouts por idioma (5 entradas) com
  nomes de mês do catálogo.
- Com `MAIL_MAILER=log`, o sender só escreve no `slog`.

### Web (HTML gerado no servidor)
- **Rotas.** Formulários HTML só enviam GET e POST, então as rotas que hoje usam PATCH, PUT e DELETE
  viram POST. Ninguém de fora consome essas URLs.
  | Laravel | Go |
  |---|---|
  | `PUT /account/password` | `POST /account/password` |
  | `PATCH /blogs/{blog}/toggle` | `POST /blogs/{blog}/toggle` |
  | `DELETE /blogs/{blog}` | `POST /blogs/{blog}/delete` |
  | `GET /settings/mail/test/{id}` (JSON) | `GET /settings/mail/test/{id}` (fragmento HTML para o htmx) |
  O resto segue igual: `/login`, `/logout`, `/`, `/blogs`, `/blogs/{blog}`, `/blogs/{blog}/check`,
  `/posts/{post}/read`, `/settings/mail`, `/settings/mail/test`, `/up`.
- **Middleware.** Igual ao `routes/web.php`: `/login` só para visitantes. O resto exige auth, dono (senão
  403) e troca de senha obrigatória (redireciona para `/account/password`, exceto a troca de senha e o
  logout). `/up` é público.
- **Post/Redirect/Get.** Erros de validação, error bags (`mailTest`, `mailSettings`), mensagens flash
  (`success`, `error`, `info`) e old input vão para a sessão como flash e são lidos no GET seguinte.
  Equivale ao `back()->withErrors()->withInput()`. O redirect "back" usa `Referer`, com fallback para `/`.
- **Login.** E-mail em minúsculas, `is_owner = 1`, rate limit de 5 tentativas por `sha256(email|ip)` com
  decaimento de 60 s (em memória), regeneração do ID de sessão.
- **Troca de senha.** Mínimo de 12 caracteres, confirmação, diferente da atual. Invalida as **outras**
  sessões e regenera a atual.
- **Paginação** em `/blogs/{id}`: 20 por página com `?page=N`, ordenada por `published_at DESC, id DESC`.
- **Idioma.** Cookie `gblog_locale` (sem criptografia). Se ele não existir, ler uma vez o `larablogs_locale` antigo e regravar com o nome novo; sem nenhum dos dois, `Accept-Language` negociado
  entre os 5 idiomas. O seletor de idioma é um link/form que grava o cookie e redireciona.
- **Tema e modo escuro.** Cookies `gblog_theme` e `gblog_theme_mode`. O layout aplica a classe
  `dark` e escolhe o componente de tema no servidor. Quem tinha preferência só no `localStorage` volta
  ao padrão uma vez.
- **E-mail de teste.** O POST enfileira e grava o `mail_test_id` como flash. A página mostra um bloco de
  status que, enquanto estiver `pending`, se atualiza com `hx-get` + `hx-trigger="every 3s"` e para em
  `sent`/`failed` ou após 6 min (mesmo prazo do `useMailTestStatus`). Sem JS, um link "atualizar status".
- **Leitor.** Mesmos blocos (`heading`, `paragraph`, `list`, `quote`, `code`) renderizados em templ, sempre
  com escape (o templ escapa por padrão). Nunca usar `templ.Raw` com conteúdo externo.

### Front: de Vue para templ
- Inventário atual: 5 páginas (~720 linhas), 5 temas (~1.930 linhas), 3 componentes, 2 composables,
  i18n (816 linhas).
- Ordem: layout + Login + ChangePassword → Dashboard com o tema **editorial** (padrão) → BlogPosts e
  Reader → os outros 4 temas, um por commit.
- As classes Tailwind são copiadas dos `.vue`. `v-if`/`v-for` viram `if`/`for` do templ. Props viram
  structs Go tipadas (`DashboardVM`, `BlogVM`...), montadas pelos handlers.
- Conversão do i18n: um script feito uma vez só (com o Node que o projeto já tem) gera os 5 JSONs a
  partir do `translations` exportado. O script não é commitado, só o resultado.
- Fontes: a Instrument Sans (400/500/600) vai self-hosted em `static/fonts`, no lugar do Bunny Fonts.
- Manter os ganchos de teste: o `dusk="..."` vira `data-test="..."`.

## 4. Banco: compatibilidade e migrations

- Pragmas: `journal_mode=WAL`, `busy_timeout=5000`, `foreign_keys=ON`, `_txlock=immediate`.
  Pool de escrita com `SetMaxOpenConns(1)` e pool de leitura separado.
- Migration 0001 "baseline": se a tabela `migrations` do Laravel existir e tiver as 9 migrations, ela
  não faz nada. Se o banco estiver vazio, cria o schema final equivalente (`users`, `blogs`, `blog_posts`,
  `mail_settings`, `mail_test_results` com os mesmos nomes, tipos e índices únicos
  `(blog_id, guid)` e `(feed_url, notify_email)`).
- Tabelas novas e só aditivas: `go_jobs`, `go_sessions`. As `jobs`, `failed_jobs`, `cache` e `sessions`
  do Laravel ficam sem uso enquanto o rollback for possível.
- Timestamps no formato do Laravel em SQLite (`YYYY-MM-DD HH:MM:SS`, UTC), lidos e gravados por um tipo
  próprio em `laravelcompat`.
- O payload da tabela `jobs` do Laravel é PHP serializado, e o Go não lê isso. Por isso o corte exige
  **esvaziar a fila** antes (seção 7).

## 5. Fases

Cada fase termina com algo verificável e vira commits pequenos.

**Fase 0: spike de riscos.**
- Encrypter Laravel em Go: decifrar a `api_key` gerada por `Crypt::encryptString` e cifrar algo que o
  PHP consiga decifrar.
- `bcrypt` lendo um hash `$2y$` gerado pelo Laravel.
- Pipeline do front sem Node: `templ generate` + Tailwind standalone + `go:embed` servindo a página de
  login com o mesmo visual da atual.
- Saída: os três pontos funcionando em testes, e a página de login comparada lado a lado com a atual.

**Fase 1: base.** `config`, `db` (pragmas, goose, baseline), `laravelcompat`, `sqlc` das tabelas,
subcomandos `migrate` e `account bootstrap` (mesmas validações e flags `--email-file`, `--password-file`,
`--reset`). Saída: `account bootstrap` funciona num banco novo e num banco criado pelo Laravel.

**Fase 2: `safehttp` + `feed`.** Port do `PublicArticleUrl`/`PublicHttp`, do `FeedParser` com testes
golden, da descoberta e do `CheckBlog`. Subcomando `check [--blog=ID]` com a mesma saída e o mesmo
código de retorno. Saída: os golden batem 100% e o `check` sobre uma cópia do banco de produção
encontra **0 posts novos** quando o Laravel também encontraria 0. Esse é o teste-chave contra
e-mails duplicados.

**Fase 3: fila, e-mail e scheduler.** `go_jobs` com enqueue na transação, worker, retries/backoff,
hooks de falha. `NotifyBlogPost`, `SendMailTest`, templates de e-mail nos 5 idiomas, ticker de hora em
hora. Saída: testes com sender fake e um teste manual com `MAIL_MAILER=log`.

**Fase 4: web e telas principais.** Sessão, auth, middlewares, CSRF, flash/erros/old input, idioma,
cookies de tema, catálogo i18n, todos os handlers, `/up`, leitor com cache. Telas em templ: layout,
Login, ChangePassword, Dashboard (tema editorial), BlogPosts, Reader, configurações e teste de e-mail com
htmx. Port dos testes Feature (Auth 7, BlogManagement 15, MailSettings 13, Reader 5, Locale 4) como testes
`httptest`, que verificam status, redirects e trechos do HTML.

**Fase 5: temas restantes e testes de navegador.** Bento, Linear, NeoBrutalism e Terminal, um por
commit. Port dos testes do `LarablogsTest.php` (13) para `chromedp` (fluxos reais: cadastrar blog, pausar,
remover, trocar tema/idioma, e-mail de teste, leitor). Testes com e sem JS (htmx desligado) para o que
depende de polling.

**Fase 6: empacotamento e CI.** Dockerfile em 2 estágios (build com Go + templ + Tailwind standalone;
runtime `gcr.io/distroless/static:nonroot`), um serviço no Compose (projeto `gblog`, variáveis `LARABLOGS_*` renomeadas para `GBLOG_*`) com os mesmos binds NetBird/Tailscale e
volumes, healthcheck via `gblog healthcheck` (não há shell na imagem). `gblog/bin/ci`: `templ generate`
(falha se houver diff), `go vet`, `staticcheck`, `govulncheck`, `go test -race`, build do CSS, testes de
navegador. No GitHub Actions, um job Go separado roda só quando `gblog/**` mudar, e o job PHP continua
como está. O Dockerfile e o Compose do gblog ficam em `gblog/` até a fase 8.

**Fase 7: corte no homelab** (seção 7) **e medição** (seção 8).

**Fase 8: o gblog assume o repo.** Só depois de algumas semanas estável, sem rollback. (Feita em
2026-12-12; ver o estado no topo.)
1. Um commit remove o Laravel e tudo que é só dele: `app/`, `bootstrap/`, `config/`, `database/`,
   `lang/`, `public/`, `resources/`, `routes/`, `storage/`, `tests/`, `artisan`, `composer.*`,
   `package*.json`, `vite.config.ts`, configs de lint, o `Dockerfile`/`compose.yaml`/`deploy/` antigos,
   e `vendor/` e `node_modules/` locais.
2. Outro commit faz `git mv gblog/* .`, mantendo o histórico, e ajusta caminhos no CI e no Compose.
3. Reescrever `README.md`, `README.pt-BR.md` e `AGENTS.md` para o gblog (sai o bloco do Laravel Boost,
   saem `boost.json` e `opencode.json` se não forem mais usados).
4. Renomear o repo no GitHub de `larablogs` para `gblog` (o GitHub redireciona a URL antiga),
   atualizar o `origin` e renomear a pasta local para `~/Projects/gblog`. No ai-memory, renomear o
   projeto com `ai-memory rename-project` e manter a identidade antiga no `.ai-memory.toml`.
5. Atualizar a linha do projeto no `~/Projects/AGENTS.md` (pasta, nome no ai-memory `bcosta19-gblog`,
   nome antigo `larablogs`, stack Go/templ/SQLite).
6. Num banco já sem rollback possível, uma migration remove as tabelas do Laravel que ficaram sem uso
   (`jobs`, `failed_jobs`, `job_batches`, `cache`, `cache_locks`, `sessions`, `password_reset_tokens`,
   `migrations`).

## 6. Testes: o que precisa existir antes do corte

- Golden do parser (PHP vs Go) sobre o corpus real e o sintético.
- `check` sobre a cópia do banco de produção sem posts novos indevidos.
- Proteção SSRF: cada faixa bloqueada, userinfo, porta, redirecionamento para IP privado, DNS que devolve
  um IP público e um privado, limite de tamanho e prazo.
- Ida e volta do encrypter com o PHP, nos dois sentidos.
- Fila: transação revertida não deixa job; retry após `sent` não reenvia; esgotar as tentativas grava erro.
- Auth: 403 para quem não é dono, redirect de troca de senha, rate limit, invalidação de sessões.
- Escape: título de post e conteúdo do leitor com `<script>` aparecem como texto.
- i18n: toda chave existe nos 5 catálogos (teste que compara os conjuntos de chaves).

## 7. Corte e rollback

1. Backup do SQLite (`sqlite3 db .backup`) e do `.env`.
2. Parar o `scheduler` PHP.
3. Deixar o `worker` PHP esvaziar a fila (`SELECT COUNT(*) FROM jobs` = 0) e depois parar `worker` e `app`.
4. Subir o container Go nos mesmos volumes, com a **mesma `APP_KEY`** e `APP_ENV=production`.
5. Conferir `/up`, login (todas as sessões antigas caem, como esperado), `check --blog=<id>` manual,
   envio de e-mail de teste e leitor.
6. Acompanhar a primeira rodada de hora em hora pelos logs.

### 7.1 Como foi o corte (2026-12-12)

No homelab, o PHP fica em `~/larablogs` (`releases/<sha>`, `current`, `shared/`, `backups/`) e o gblog
segue o mesmo layout em `~/gblog`: `releases/<sha>` vem de `git archive HEAD:gblog`, a imagem é
construída lá (`docker build --target runtime -t gblog:<sha> .`) e `shared/compose.env` é o
`compose.env` do PHP com `LARABLOGS_*` trocado por `GBLOG_*` (sem `STORAGE_DIR`). O `GBLOG_ENV_FILE`
aponta para o mesmo `production.env` e o `GBLOG_DATA_DIR`, para o mesmo diretório de dados.

1. Paridade numa cópia (`VACUUM INTO`) do banco de produção: `blogs:check` do PHP e `gblog check`
   rodaram ao mesmo tempo, cada um na sua cópia. Os dois acharam 0 artigos novos e 0 falhas, e os
   2.387 posts e os 6 blogs ficaram idênticos (só `last_checked_at` mudou; os 2 blogs pausados nem
   isso). Nenhum job foi enfileirado.
2. `gblog serve` na cópia, em loopback: `/up` e `/login` 200, rotas protegidas redirecionam para o
   login, `healthcheck` ok.
3. Corte: backup `backups/precutover-gblog-<ts>.sqlite`, `compose stop scheduler`, `jobs` = 0,
   `compose stop worker app` (os containers PHP continuam criados para o rollback) e
   `compose up -d --no-build` do gblog. As migrations `0001_core`, `0002_go_jobs` e `0003_go_sessions`
   foram aplicadas ao subir. `/up` e `/login` responderam 200 nos três binds de VPN, e
   `gblog check` achou 0 artigos novos. A primeira rodada de hora em hora (15:00 UTC) também achou 0 artigos
   novos e 0 falhas.

Rollback: parar o Go, esvaziar `go_jobs` (ou aceitar perder alertas pendentes) e religar a stack PHP
(`cd ~/larablogs/current && docker compose --env-file ~/larablogs/shared/compose.env start`).
O schema continua compatível e as tabelas `go_*` são ignoradas pelo Laravel. Remover `jobs`/`sessions`
do Laravel só depois de algumas semanas estáveis.

## 8. Medição (o objetivo do port)

Antes e depois, no homelab:
- `docker stats --no-stream` (RSS dos 3 containers PHP somados vs o binário Go) em repouso e durante
  `check` de todos os blogs.
- `docker image ls` (tamanho da imagem).
- Peso das páginas no navegador (HTML + CSS + JS transferidos) em `/` e `/posts/{id}/read`.
- Tempo de resposta de `/` e `/posts/{id}/read` com cache frio e quente (`hey` ou `oha`).
- CPU ociosa média em 1 h (`docker stats` amostrado).

Registrar os números no README do gblog.

Medido no corte (2026-12-12, 6 blogs, 2.387 posts):

| | Stack PHP (3 containers) | gblog |
|---|---|---|
| Imagem | 794 MB | 31,6 MB |
| Memória ociosa | ~84 MB (app 36,9 + worker 35,9 + scheduler 11,2) | ~8 MB |
| `/up` e `/login` em loopback | | 2-3 ms |

Faltam o peso das páginas autenticadas, os tempos de `/` e do leitor e a CPU ociosa média em 1 h.

## 9. Fora do escopo (por enquanto)

- Trocar o extrator do leitor por `go-readability`. Primeiro vem a paridade com o `ArticleReader`,
  melhorias depois.
- Postgres, multiusuário, cadastro aberto.
- Trocar o Tailwind por CSS puro (dá para fazer depois sem mexer na lógica).
