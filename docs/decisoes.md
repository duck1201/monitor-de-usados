# Decisões

Antes de propor algo que soa novo, procure aqui. Os itens descartados trazem
a condição para voltar a valer. A evidência de cada decisão está em
[medições](medicoes.md).

## Tomadas em 28/11/2026 (planejamento da reescrita)

| # | decisão | por quê |
|---|---|---|
| 1 | Reescrever tudo em Go; o Python é abandonado | o dono não quer manter Python; o projeto precisa ser leve numa VM dividida |
| 2 | Crawler próprio, sem Scrapling nem Playwright; libs Go prontas quando houver | o Scrapling arrastava ~280 MB de Playwright e Patchright sem abrir navegador |
| 3 | Binário único; onde roda é configuração | serve à VM, a uma máquina em casa e a quem clonar o projeto |
| 4 | Funciona bem sem IA; IA opcional | o código vai ser aberto, e nem todo mundo tem tokens para gastar |
| 5 | Métrica de retorno: alertas por semana que o dono compraria, pelos botões do alerta | o problema relatado é ruído e perda ao mesmo tempo; sem número, não se sabe se melhorou |
| 6 | Refazer do zero: o conhecimento do legado vem como dado e teste, o código não | 17,5 mil linhas, metade em caminhos de IA sem retorno |
| 7 | Bot é o fluxo principal; o modo arquivo (YAML + webhook) é a segunda opção; modos exclusivos | uma fonte da verdade por instalação |
| 8 | Fórmula de preço portada idêntica e conferida contra o Python; redesenho depois, medido | trocar linguagem e regra juntas impede saber qual piorou |
| 9 | Fontes múltiplas desde o início: papel de anúncio e papel de referência | o dono quer outros sites; o contrato plugável já existia no legado |
| 10 | Núcleo genérico; hardware é o único pacote de domínio da v1 | o uso do dono é hardware; o núcleo fica pronto para outras categorias |
| 11 | Fontes v1: OLX (anúncio); KaBuM, Terabyte, Zoom, Buscapé, Promotech (referência) | são as que respondem pela VM ([medições](medicoes.md)) |
| 12 | Radar de ~10 min por padrão, configurável por produto; detalhe sob demanda; varredura e referência diárias | o intervalo de 3 h do legado era a maior causa de perda |
| 13 | Um processo só | some a trava no SQLite, o batimento e metade do deploy |
| 14 | Só a configuração migra (produtos, buscas, filtros, catálogo); histórico de preço não | o dono não quer dado defasado; o histórico parou em 15/10/2026 |
| 15 | Repositório novo e público `monitor-de-usados`, binário `usados`; o antigo é arquivado | histórico limpo, sem depender do suporte do GitHub para apagar commits órfãos |
| 16 | Licença MIT | escolha do dono |
| 17 | Código em inglês; docs e mensagens ao usuário em português | padrão do ecossistema Go; o público é brasileiro |
| 18 | IA: anota, ajuda no cadastro e barra com confiança alta; todo barrado fica visível | escolha do dono; a visibilidade preserva o "nada falha calado" |
| 19 | Notificação: bot com botões; webhook do Discord e Telegram no modo arquivo; resumo diário | os botões só funcionam com bot; o Telegram amplia o público |
| 20 | Comandos: `/adicionar`, `/produto`, `/oportunidades`, `/status`, `/barrados`, `/permitir` | exportar fica na linha de comando, não no bot |
| 21 | Build no CI, imagem no GHCR, binários pelo GoReleaser; a VM só baixa | a VM não compila mais, e quem clona ganha binário pronto |
| 22 | Crawler com níveis `http` e `browser` e escalada automática por host, em pacote interno | degradar em vez de parar, sem configuração manual |
| 23 | `browser` = chrome-headless-shell, só na imagem `:browser`; a VM roda a `:browser` | é o único que destravou Promotech e Enjoei pela VM |
| 24 | Sites que só respondem a IP residencial ficam fora da v1 | o dono não tem máquina ligada 24 h, e proxy pago não foi pedido |
| 25 | **Critério provisório da etapa 1**, até a fórmula chegar na etapa 2. Alerta o anúncio que passa nos filtros e nas regras de produto. Com preço-alvo, o anúncio precisa estar até ele, e vale também o anúncio antigo que cruza o alvo para baixo. Sem preço-alvo, só alerta o anúncio que apareceu depois da semeadura da busca. Realerta por queda e republicação seguem o legado | escolha do dono em 28/11/2026. Sem preço de referência não há bom negócio para calcular. Sem preço-alvo, alertar o acervo antigo despejaria toda a semeadura de uma vez. **Sai** quando a fórmula de [preço](preco.md) entrar |

## Descartados

- **Lightpanda como navegador.** Leve (161 MiB de pico contra 382 MiB da
  headless-shell), renderizou o Enjoei, mas não passou no Promotech e
  nenhum desafio de anti-bot. O binário tem 77 MB.
  **Volta a valer se** passar em desafio de TLS ou de anti-bot, ou se
  várias fontes só de JS fizerem a RAM apertar.
- **Chromium completo.** Teve o mesmo resultado da headless-shell, com mais
  RAM (459 MiB) e mais imagem (280 MB). **Volta a valer se** algum site
  detectar a headless-shell e não detectar o completo.
- **Dois processos (bot e coleta).** Em Go, a separação não compensa a
  trava e o batimento. **Volta a valer se** o bot precisar escalar
  separado do crawler.
- **Paridade com o legado antes de desligar.** Seriam meses sem retorno
  novo, e ninguém usa o legado. **Não volta.**
- **Executor remoto em casa.** O dono não tem máquina 24 h. **Volta a
  valer se** houver uma.
- **Proxy residencial na v1.** Custo mensal não pedido. Fica o encaixe na
  arquitetura. **Volta a valer se** o dono quiser Pichau ou Mercado Livre.
- **Shopee.** Captcha em todos os níveis, e pouco hardware usado. **Volta a
  valer se** surgir uma API pública.
- **Pelando.** Bloqueado pela VM, e é promoção de produto novo, não usado.
  **Volta a valer** como fonte de outro tipo de alerta, se alguém quiser.
- **Seletores adaptativos (do Scrapling).** Os dados vêm de JSON embutido
  na página, e quando o formato muda, o aviso sai no `/status`. **Volta a
  valer se** uma fonte só tiver HTML sem estrutura.
- **Juiz por IA como portão principal, juiz local por ML, dataset do juiz,
  consultor, sugeridor de termos por LLM.** Foram tentados no legado e
  caíram nos dados (no ML, 420 de 430 pares aprovados, sem negativos para
  treinar), ou não deram retorno. **Não voltam** sem uma métrica nova que
  mostre ganho.
