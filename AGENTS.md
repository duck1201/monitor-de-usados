# AGENTS.md

Monitor de hardware usado que avisa quando aparece bom negócio. Antes de
mexer, leia [arquitetura](docs/arquitetura.md), [decisões](docs/decisoes.md)
e [glossário](docs/glossario.md). Este arquivo só traz as regras de trabalho.

## Idioma

- **Código, identificadores, comentários de código, commits e PRs: inglês.**
- **Docs, README, textos do bot, alertas e logs voltados ao operador:
  português do Brasil.**
- O [glossário](docs/glossario.md) liga cada termo do domínio ao nome que
  ele tem no código. Use o nome do glossário; não invente sinônimo.

## Quanto rigor cada mudança pede

| nível | o que entra | o que exige |
|---|---|---|
| **1. Portão** | o que pode barrar ou deixar de achar oferta: filtros, regras de produto, fórmula de preço, limiar de confiança da IA, termos de busca | medição antes de promover; data e motivo no código ou em [decisões](docs/decisoes.md) |
| **2. Comportamento** | muda o que se vê sem barrar nada: bot, texto do alerta, resumo diário | testes e o motivo no commit |
| **3. Interno** | refatoração, código morto, docs | testes passando e linters limpos |

Só o nível 1 vira experimento. A métrica de retorno é o placar dos botões
do alerta (✅ compraria, 👍 bom, 👎 ruim, por semana).

## Invariantes

- **Na dúvida, alerta.** Sem rede, sem chave de IA ou com resposta ilegível,
  o alerta sai marcado como incompleto. A IA só barra com confiança acima do
  limiar configurado, e todo barrado aparece em `/barrados` e no resumo
  diário com o motivo.
- **Nada falha calado.** Fonte bloqueada, formato de página que mudou, preço
  de referência velho: tudo aparece no `/status`, no resumo diário ou no log.
- **Degradar, não parar.** Fonte bloqueada recua o ritmo daquele host e usa o
  último valor conhecido com a idade à mostra; o resto segue.
- **Dinheiro em centavos inteiros** (`int64`), nunca `float`. **Datas no
  banco em ISO-8601 UTC**; só o log usa hora local.
- **SQL só no pacote de armazenamento.**
- **Uma fonte da verdade por modo:** banco no modo bot, `config.yaml` no
  modo arquivo. Nunca as duas ao mesmo tempo.
- **Nada de headless sem necessidade.** O nível `browser` do crawler só é
  usado para host que a escalada marcou como exigente.
- **Sem segredo, IP, host ou usuário de servidor no repositório.**
- **Comentário diz por quê, não o quê.** Não invente medição.

## Testes

- Toda feature e todo conserto entram com teste de regressão na mesma
  mudança. Bug: o teste falha sem o conserto.
- Testes rodam offline, sobre páginas reais salvas em `testdata/`, sem
  dados pessoais de vendedor.
- Teste que toca banco roda contra SQLite real (arquivo temporário). Mock só
  na fronteira externa (rede, relógio, Discord, IA).
- Teste vermelho se conserta no código. Nunca pule, afrouxe ou regrave
  fixture para passar.

## Comandos (previstos)

```bash
go test ./...
go vet ./... && golangci-lint run
go run ./cmd/usados --help
```

## Entrega

Branch, PR, CI verde; o merge é do dono. O merge na `main` publica a imagem
no GHCR; tags `v*` publicam binários pelo GoReleaser.
