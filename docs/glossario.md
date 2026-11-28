# Glossário

Cada conceito tem uma palavra nos docs e um nome no código. Use estes; não
invente sinônimo.

## O que se vigia

| doc (português) | código (inglês) | o que é |
|---|---|---|
| **produto** | `Product` | o que o dono quer comprar: nome, filtros, buscas, preço-alvo opcional, intervalo do radar |
| **busca** | `Search` | um termo pesquisado numa fonte para alimentar um produto. Um produto tem várias |
| **termo** | `Term` | o texto de uma busca |
| **catálogo de termos** | `TermCatalog` | dado versionado que gera termos no cadastro sem IA |
| **filtro** | `Filter` | condição `campo / operador / valor` que o anúncio precisa cumprir |
| **regra de produto** | `ProductRule` | regra fixa do domínio, igual para todo produto: pedido de peça não aceita PC, pedido de 32 GB não aceita kit 2×16 |
| **domínio** | `Domain` | pacote de regras de uma categoria; na v1 só existe `hardware` |
| **preço-alvo** | `TargetPrice` | o preço que o dono digitou; só aperta o segundo nível |

## O que se coleta

| doc | código | o que é |
|---|---|---|
| **fonte** | `Source` | um site lido pelo crawler, com papel de anúncio ou de referência |
| **anúncio** | `Listing` | um anúncio de usado, identificado pelo número na fonte |
| **radar** | `Radar` | a leitura frequente da 1ª página de cada busca |
| **detalhe** | `Detail` | a visita única à página de um anúncio novo, para ler descrição e vendedor |
| **varredura completa** | `FullSweep` | percorre as páginas até a fonte devolver uma vazia; só ela autoriza dizer que sumiu |
| **sumiço** | `Gone` | anúncio que não apareceu numa varredura completa |
| **semeadura** | `Seeding` | a primeira coleta de uma busca: grava tudo, não alerta nada |
| **nível do crawler** | `Tier` (`http`, `browser`) | como uma página é baixada |
| **escalada** | `Escalation` | passar ao nível seguinte quando o host bloqueia, e lembrar disso |
| **desafio** | `Challenge` | página de anti-bot (Cloudflare, captcha, verificação), mesmo com status 200 |

## O que é preço bom

| doc | código | o que é |
|---|---|---|
| **mediana** | `Median` | o preço do meio entre os ativos que passam nos filtros |
| **escoamento** | `SellThroughPrice` | o preço de quem sumiu, que provavelmente vendeu |
| **preço de novo** | `RetailPrice` | o preço do mesmo produto novo no varejo, com a data da leitura |
| **referência** | `Reference` | a fonte do preço de novo |
| **piso** | `Floor` | abaixo dele é barato demais para ser o produto |
| **teto** | `Ceiling` | o máximo que o bom negócio pode ser |
| **bom negócio** | `GoodDeal` | 1º nível do alerta |
| **seu preço** | `YourPrice` | 2º nível, alerta destacado |
| **pechincha** | `HaggleMargin` | folga de negociação aprendida com as quedas de preço; só exibe, nunca alerta |

## O que se avisa

| doc | código | o que é |
|---|---|---|
| **alerta** | `Alert` | a mensagem de bom negócio |
| **alerta incompleto** | `Alert.Partial` | alerta sem o detalhe ou sem a IA, por falha |
| **barrado** | `Rejected` | anúncio que a IA barrou com confiança alta; aparece em `/barrados` |
| **placar** | `Scoreboard` | a contagem semanal dos botões ✅ 👍 👎 |
| **resumo diário** | `DailyDigest` | alertas, barrados e saúde das fontes do dia |
| **modo bot / modo arquivo** | `BotMode` / `FileMode` | de onde vem a configuração |
| **notificador** | `Notifier` | Discord (webhook ou bot), Telegram |
