# Arquitetura

## Um binário, um processo

`usados` é um binário estático em Go, sem cgo. Um processo só faz tudo, com
uma goroutine por tipo de trabalho:

```
                 ┌───────────── usados (um processo) ─────────────┐
 config.yaml ──▶ │  config ─▶ scheduler ─┬─▶ radar ────────┐       │
   ou banco      │                       ├─▶ detail ───────┤       │
                 │                       ├─▶ full sweep ───┼─▶ crawler ─▶ internet
                 │                       └─▶ reference ────┘       │
                 │        listings ─▶ rules ─▶ pricing ─▶ alerts ─┼─▶ Discord / Telegram
                 │        storage (SQLite)     ai (opcional)       │
                 │        bot (modo bot)  ◀── interações do Discord │
                 └──────────────────────────────────────────────────┘
```

Como é um processo só, o projeto não precisa de trava entre processos nem
de batimento no banco. A exclusão mútua é feita na memória, e a saúde sai
por um endpoint local `/health`, que o healthcheck do contêiner consulta. Um
*panic* numa goroutine é recuperado e registrado, sem derrubar as outras.

## Pacotes (previstos)

| pacote | responsabilidade |
|---|---|
| `cmd/usados` | linha de comando: `run`, `export`, `import-legacy`, `health` |
| `internal/config` | lê o `config.yaml` ou o banco, conforme o modo |
| `internal/crawler` | baixa páginas: níveis, ritmo, sessão, escalada, desafios |
| `internal/source` | contrato de fonte; uma subpasta por site (`olx`, `kabum`, …) |
| `internal/domain/hardware` | regras de produto de hardware (o único pacote de domínio da v1) |
| `internal/rules` | filtros genéricos e aplicação das regras do domínio |
| `internal/pricing` | mediana, escoamento, pechincha e limites ([preço](preco.md)) |
| `internal/alert` | o que vira alerta, deduplicação, reaviso por queda |
| `internal/notify` | contrato de notificador; `discord` (webhook) e `telegram` |
| `internal/bot` | o bot do Discord (só no modo bot) |
| `internal/ai` | cliente *chat completions* opcional |
| `internal/storage` | todo o SQL; migrações numeradas |
| `internal/scheduler` | agenda de radar, detalhe, varredura e referência |

O núcleo (`rules`, `pricing`, `alert`) não conhece hardware. O domínio
entra por uma interface, e uma categoria nova é um pacote novo em
`internal/domain/`.

## Crawler

Inspirado nos níveis de fetcher do Scrapling, mas sem Playwright.

| nível | como | resolve | custo |
|---|---|---|---|
| `http` | `bogdanfinn/tls-client` com perfil de Chrome, headers e ordem de headers de Chrome | fingerprint de TLS e de HTTP/2 | ~0 de RAM a mais |
| `browser` | go-rod + `go-rod/stealth` sobre chrome-headless-shell | página montada por JS e fingerprint de TLS mais exigente | ~380 MiB de pico; só na imagem `:browser` |

- **Escalada por host.** Quando um host devolve 403, 429 ou uma página de
  desafio no nível `http`, o crawler tenta o `browser` e grava no banco qual
  nível funciona para aquele host. Na próxima vez, usa direto o nível que
  funcionou.
- **Ritmo por host.** O crawler respeita um intervalo mínimo entre pedidos,
  com variação aleatória. Cada 403 ou 429 dobra o intervalo daquele host. A
  volta ao normal é gradual.
- **Sessão por host.** Os cookies persistem entre pedidos, como em um
  navegador de verdade.
- **Detecção de desafio por assinatura** (Cloudflare, DataDome,
  PerimeterX, verificação de conta), porque página de desafio costuma vir
  com status 200.
- **Navegador sob demanda.** No máximo um navegador aberto por vez. Ele é
  fechado depois de alguns minutos sem uso.
- **Bloqueio por IP não se resolve com navegador.** Os hosts que bloqueiam
  IP de datacenter aparecem no `/status` como "inalcançável daqui". Há um
  encaixe para proxy por host, ainda fora da v1.

## Agenda

| trabalho | o quê | ritmo padrão |
|---|---|---|
| radar | 1ª página de cada busca, mais recentes primeiro | 10 min, com variação; configurável por produto |
| detalhe | página do anúncio que vai alertar, para reler os filtros com a descrição e conhecer o vendedor | na mesma rodada do radar, só para quem alertaria |
| varredura completa | todas as páginas de cada busca, para detectar sumiço | 1×/dia, de madrugada |
| referência | preço de novo em cada fonte | 1×/dia por fonte |

Se o detalhe falhar, o alerta sai com os dados da busca, marcado como
incompleto. A busca já traz título, preço, atributos e fotos. Só a
descrição, o telefone verificado e o pagamento pela OLX dependem do
detalhe.

## Banco

O banco é SQLite, via `modernc.org/sqlite`, em Go puro. O esquema é novo e
não copia o do legado. As migrações são numeradas e idempotentes, e rodam a
cada arranque. No modo bot, o banco guarda a configuração e o acervo. No
modo arquivo, guarda só o acervo, porque a configuração vem do YAML.

## Modos

| | modo bot | modo arquivo |
|---|---|---|
| fonte da verdade da configuração | banco | `config.yaml` |
| como se cadastra | `/adicionar`, `/produto` | editando o YAML |
| alerta | mensagem do bot com botões | webhook do Discord ou Telegram |
| métrica de retorno | placar dos botões | do usuário |
| ponte | `usados export > config.yaml` | — |

## Notificação e bot

- `Notifier` é uma interface única. Discord (webhook) e Telegram ficam atrás
  dela, e o bot usa a mesma mensagem de alerta.
- Os comandos do bot são `/adicionar`, `/produto` (com botões para editar,
  pausar, mudar o intervalo do radar e remover), `/oportunidades`,
  `/status`, `/barrados` e `/permitir`.
- O resumo diário traz os alertas do dia, os barrados pela IA e a saúde das
  fontes.

## IA (opcional)

Um cliente único no formato *chat completions*, configurado por URL, modelo
e chave. Ele funciona com qualquer provedor compatível e com Ollama local.
Tem três usos:

1. **Anotar** o alerta com nota e ressalvas, lendo título e descrição.
2. **Cadastrar:** no `/adicionar`, a IA transforma texto livre em termos e
   filtros, e o dono confirma antes de valer.
3. **Barrar** quando a confiança passa do limiar configurado. O barrado
   sempre vai para `/barrados` e para o resumo diário.

Sem chave, nenhum dos três acontece, e o alerta sai pelas regras.

## Publicação

- Imagem `usados`: `FROM scratch` (ou distroless) com o binário, na faixa de
  15 a 25 MB.
- Imagem `usados:browser`: a anterior mais a chrome-headless-shell, ~160 MB
  a mais.
- O CI publica as imagens no GHCR a cada merge na `main`. Nas tags `v*`, o
  GoReleaser publica os binários.
- Na VM, o deploy é `docker compose pull && up`, com rollback por tag. Nada
  é compilado na VM.
