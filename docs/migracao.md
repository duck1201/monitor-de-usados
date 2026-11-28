# Migração do legado

O legado é o projeto Python anterior (repositório privado, a ser arquivado).
Daqui só vem o que ensina. O código não vem.

## O que vem

| do legado | vira | como |
|---|---|---|
| leitor da OLX (JSON embutido na busca e no detalhe) | `internal/source/olx` | reescrito; os testes usam páginas reais salvas, **sem dados de vendedor** |
| leitores de KaBuM, Terabyte, Promotech | `internal/source/<loja>` | reescritos sobre as fixtures do legado, sem dados pessoais |
| filtros (`campo / operador / valor`) | `internal/rules` | mesma semântica |
| guardrails de produto (kit × pente, peça × PC, capacidade) | `internal/domain/hardware` | cada regra vira um caso de teste com o exemplo real que a motivou |
| especificações de hardware tiradas do texto (Hz, MHz, GB) | `internal/domain/hardware` | idem |
| selo de suspeita de golpe | `internal/domain/hardware` ou `internal/rules` | por regra, sem IA |
| fórmula de preço, escoamento, pechincha | `internal/pricing` | idêntica ([preço](preco.md)) |
| catálogo local de termos | arquivo de dados versionado | só as linhas promovidas; as candidatas não medidas ficam para trás |
| sumiço e varredura completa | `internal/scheduler` + `internal/storage` | mesma regra: só a varredura que acha o fim autoriza dizer que sumiu |
| semeadura | `internal/alert` | idem |
| produtos, buscas e filtros cadastrados | banco novo ou `config.yaml` | `usados import-legacy <banco-legado>` |

## O que fica para trás

- Juiz por IA, cascata, gateway, `duvida_local`, juiz local por ML, dataset
  do juiz e teste congelado.
- Consultor, cache do consultor, contagem de consumo de IA, classificação
  remota de produto, `autoconfig` por IA, sugeridor de termos por LLM,
  validador de termos.
- Canário de varejo e segunda opinião de lojas. A cadeia de fontes de
  referência, com a idade do preço à mostra, cobre esse papel.
- Trava no SQLite, batimento e healthcheck pelo banco.
- Histórico de anúncios e preços: parou em 15/10/2026 e está defasado.
- Os ~31 mil pares em `pares.json` e as ~5.700 linhas de termo candidatas
  não medidas.

## Teste dourado (etapa 2, local)

Sobre uma cópia do banco do legado, o Go calcula os limites de cada produto
e compara com o Python. O teste roda só na máquina do dono, porque o banco
tem anúncios reais com dados de vendedor e não pode entrar no repositório
público. Ele é apagado quando a etapa 2 fecha.

## Encerramento na VM

Feito em 28/11/2026: os dados da VM foram copiados para um backup local do
dono, fora de qualquer repositório, com checksums conferidos
(`integrity_check` ok; 21.688 anúncios e 6 produtos, até 15/10/2026).

Pendente, com confirmação do dono:

1. Desligar o deploy automático do repositório antigo (variável
   `DEPLOY_ATIVO`), para um merge esquecido não recriar a instalação.
2. Remover da VM os contêineres, a rede `monitor-olx_default` e as três
   imagens `monitor-olx:*` (~700 MB cada).
3. Remover a pasta da instalação antiga na VM, `dados/` incluído. A skill
   `vm-producao` do legado proíbe o agente de apagar `dados/`, então esse
   passo é do dono.
4. Os segredos do Discord (token do bot, URL do webhook) estavam no `.env`
   da instalação antiga e somem com ela. O projeto novo usa um bot e um
   webhook novos, ou o dono copia os valores antes, sem passar pelo agente.
