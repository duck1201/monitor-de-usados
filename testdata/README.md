# Páginas salvas

Páginas reais, usadas pelos testes sem rede. O repositório é público, então
nenhuma página entra com dado pessoal de vendedor.

| arquivo | de onde veio |
|---|---|
| `olx_busca_2026-08.html` | fixture do legado, busca de monitores |
| `olx_detalhe_2026-08.html` | fixture do legado, anúncio de notebook (anonimizado) |
| `olx_busca_2026-11.html` | capturada em 28/11/2026 com o crawler novo, busca `memoria ddr5` |
| `olx_detalhe_2026-11.html` | capturada em 28/11/2026, primeiro anúncio daquela busca (anonimizado) |
| `kabum_produto.html`, `terabyte_produto.html`, `promotech_busca.html` | fixtures do legado, páginas de loja |

## Antes de salvar uma página da OLX

Troque, em todas as ocorrências da página:

| dado | marcador |
|---|---|
| `sellerName` (e o `name` do perfil logo depois do `publicAccountId`) | `Vendedor Exemplo` |
| `sellerPublicAccountId` / `publicAccountId` | `00000000-0000-4000-8000-000000000000` |
| `zipcode` / `cep` | `00000000` |
| `userId` | `1` |

Troque também por `REDACTED` os tokens públicos de terceiros que o
`gitleaks dir testdata/pages` apontar (o `clientToken` de monitoramento,
por exemplo). O parse não usa nenhum deles.

Leia também a descrição: ela é texto livre do vendedor e pode ter telefone
ou nome. O teste `TestSavedPagesCarryNoSellerData`, em
`internal/source/olx`, falha se uma página `olx_*` tiver nome, conta ou CEP
fora do marcador.
