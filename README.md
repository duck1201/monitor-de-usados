# monitor-de-usados

Vigia anúncios de hardware usado, compara com o preço de mercado e com o
preço de novo no varejo, e avisa quando aparece um bom negócio.

> **Estado: em construção (etapa 1).** Já existem o binário, o banco com
> migrações e o `/health`; ainda não coleta nem alerta. Este repositório
> nasce da reescrita em Go de um projeto anterior em Python, que foi
> abandonado por não entregar retorno. O plano está em
> [docs/plano.md](docs/plano.md).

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
