# monitor-de-usados

Vigia anúncios de hardware usado, compara com o preço de mercado e com o
preço de novo no varejo, e avisa quando aparece um bom negócio.

> **Estado: etapa 1 (modo arquivo).** Já vigia a OLX e alerta no webhook
> do Discord, mas por um critério provisório: anúncio novo que passa nos
> filtros, ou até o preço-alvo ([decisão 25](docs/decisoes.md)). A fórmula
> de bom negócio chega na etapa 2. Este repositório nasce da reescrita em Go
> de um projeto anterior em Python, que foi abandonado por não entregar
> retorno. O plano está em [docs/plano.md](docs/plano.md).

## O que ele faz

1. **Radar:** a cada ~10 minutos (configurável por produto), olha a primeira
   página de cada busca, ordenada por mais recentes.
2. **Filtros e regras:** descarta o que não é o produto pedido (kit no lugar
   de pente, PC montado no lugar de peça, caixa vazia, troca).
3. **Preço de referência:** mediana dos anúncios que passam nos filtros,
   corrigida pelo preço de quem sumiu (escoamento) e limitada pelo preço de
   novo no varejo.
4. **Alerta:** Discord (bot ou webhook) ou Telegram, com o motivo e os
   números do cálculo.

Funciona **sem IA**. Com uma chave de IA (qualquer API no formato *chat
completions*, inclusive um Ollama local e gratuito), o alerta ganha nota e
ressalvas, o cadastro aceita texto livre e anúncios claramente errados podem
ser barrados, sempre com a lista de barrados visível.

## Dois modos

| modo | fonte da configuração | alerta | para quem |
|---|---|---|---|
| **bot** | banco SQLite, editado por comandos do Discord | bot com botões ✅ 👍 👎 | quem quer operar pelo Discord |
| **arquivo** | `config.yaml` | webhook do Discord ou Telegram | quem quer clonar, editar um arquivo e rodar |

Um binário só (`usados`), um processo só, sem dependências externas.

## Rodar em modo arquivo

Precisa de Go 1.27 ou mais novo.

```bash
go build -o usados ./cmd/usados
cp config.example.yaml config.yaml        # edite produtos, buscas e filtros
export USADOS_DISCORD_WEBHOOK='https://discord.com/api/webhooks/...'
./usados run --config config.yaml
```

- A primeira rodada de cada busca é a **semeadura**: ela grava tudo e não
  alerta nada. Os alertas começam nas rodadas seguintes.
- O `config.yaml` e o banco (`usados.db`) ficam fora do git.
- `./usados health` consulta o processo em execução, para o healthcheck do
  contêiner.
- O log mostra uma linha por rodada de cada produto e avisa quando algo
  falha: busca bloqueada, página com formato novo ou filtro com um campo
  que nenhum anúncio tem.

## Fontes

| papel | v1 | depois |
|---|---|---|
| anúncio (usado) | OLX | Mercado Livre, Enjoei |
| preço de novo | KaBuM, Terabyte, Zoom, Buscapé, Promotech | Pichau (só por IP residencial) |

O porquê de cada uma está em [docs/medicoes.md](docs/medicoes.md).

## Documentação

| doc | o que tem |
|---|---|
| [plano](docs/plano.md) | etapas de entrega e critério de pronto de cada uma |
| [arquitetura](docs/arquitetura.md) | processo, pacotes, crawler, agenda, banco, modos |
| [decisões](docs/decisoes.md) | o que foi decidido, o que foi descartado e quando volta a valer |
| [medições](docs/medicoes.md) | evidência datada que sustenta as decisões |
| [preço](docs/preco.md) | a fórmula de bom negócio, portada do legado |
| [migração](docs/migracao.md) | o que vem do projeto antigo e o que fica para trás |
| [glossário](docs/glossario.md) | termos em português e seus nomes no código (inglês) |

## Licença

MIT.
