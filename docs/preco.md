# Preço: quando um usado é bom negócio

A fórmula vem **idêntica** do legado (decisão 8). Ela não usa IA. Mexer nela
é nível 1 (portão) e exige medição pelo placar dos botões.

## A fórmula

```
approved  = preços dos anúncios ativos do produto que passam nos filtros
median    = o do meio, só com approved suficientes        (MinForMedian)
base      = preço de escoamento, se houver sumidos suficientes; senão median
retail    = o preço de novo mais recente, se houver

ceiling   = menor entre  base   × (1 − MarginBelowMedian)
                         retail × MaxRetailFactor
floor     = maior entre  retail × RetailFloor
                         median × MedianFloor

good_deal = menor entre  ceiling
                         o N-ésimo mais barato acima do floor   (N = CandidatesPerProduct,
                                                                 só se houver mais de N)
your_price = good_deal × TargetFraction, ou o preço-alvo do dono se for menor
negotiable = good_deal × (1 + margem de pechincha)            só para exibir
```

- **Filtrar antes da mediana.** Sem filtro, a população fica suja. No
  legado, a mediana do `ryzen 7 5700x` era R$ 5.500 antes dos filtros
  (puxada por PCs montados) e R$ 1.199 depois.
- **Escoamento.** A mediana dos ativos é a mediana do que **não vendeu**.
  Quem some costuma ser mais barato. O escoamento corrige isso, com uma
  trava contra amostra viciada (`MinRatio`).
- **Piso.** Tira o lixo (troca, caixa, peça) antes de contar os N mais
  baratos e recusa alerta abaixo dele.
- **Teto de varejo.** É sanidade, e só morde onde o usado quase não
  desvaloriza.
- **Arredondamento.** O bom negócio e o seu preço sobem para um número
  redondo, porque o dono digita esse número na busca. A distorção é
  limitada (`MaxDistortion`). Os dois níveis nunca se tocam.
- **Pechincha.** A margem de pechincha é a mediana das quedas que os
  próprios vendedores deram (só com amostra suficiente) e tem teto. Ela
  aparece em `/oportunidades`, mas **nunca alerta**.

## O que alerta

| condição, nesta ordem | resultado |
|---|---|
| sem preço, ou sem bom negócio calculado | nada |
| abaixo do piso | nada |
| até o seu preço | alerta destacado (nível 2) |
| até o bom negócio | alerta (nível 1) |

Um anúncio já alertado só realerta se cair `RealertMinDrop` ou mais. Um
anúncio republicado dentro de `RepublishDays` conta como o mesmo.

## Constantes do legado em 15/10/2026

Estes são os valores a portar. O teste dourado da etapa 2 confirma que a
porta ficou idêntica. Depois de portados, os valores vivem no código, cada
um com o motivo comentado.

| no legado | aqui | valor |
|---|---|---|
| `MARGEM_ABAIXO_DA_MEDIANA` | `MarginBelowMedian` | 0,20 |
| `FATOR_MAXIMO_DO_VAREJO` | `MaxRetailFactor` | 0,85 |
| `PISO_DO_VAREJO` | `RetailFloor` | 0,10 |
| `PISO_DA_MEDIANA` | `MedianFloor` | 0,40 |
| `MINIMO_PARA_MEDIANA` | `MinForMedian` | 8 |
| `CANDIDATOS_POR_PRODUTO` | `CandidatesPerProduct` | 10 |
| `FRACAO_DO_ALVO` | `TargetFraction` | 0,85 |
| `DEGRAUS` | `RoundingSteps` | 5.000 e 1.000 centavos |
| `DISTORCAO_MAXIMA` | `MaxDistortion` | 0,10 |
| `MINIMO_DE_SUMIDOS` | `MinGone` | 15 |
| `RAZAO_MINIMA` | `MinRatio` | 0,70 |
| `MINIMO_DE_QUEDAS` | `MinPriceDrops` | 15 |
| `MARGEM_MAXIMA` (pechincha) | `MaxHaggleMargin` | 0,15 |
| `QUEDA_MINIMA_PARA_REAVISAR` | `RealertMinDrop` | 0,10 |
| `DIAS_DE_REPUBLICACAO` | `RepublishDays` | 14 |

A **semeadura** também vem do legado: na primeira coleta de uma busca, tudo
é gravado e nada é alertado, para o acervo inteiro não disparar de uma vez.
