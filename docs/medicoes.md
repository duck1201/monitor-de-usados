# Medições

Evidência datada. Cada número aqui sustenta uma linha de
[decisões](decisoes.md). As medições não se atualizam sozinhas: quem medir
de novo acrescenta uma seção com a data.

## Legado na VM, de 11/10 a 14/10/2026 (logs das rodadas 119 a 144)

- **VM:** 1,9 GiB de RAM, 2 vCPUs e 8 contêineres de outros projetos. Em
  28/11/2026 sobravam 1,2 GiB, com 331 MB de swap em uso.
- **Ritmo:** 27 buscas por rodada, ~4 minutos de trabalho, seguidos de **3
  horas parado**.
- **Volume:** ~1.580 anúncios vistos e ~10 novos por rodada; **cerca de 12
  alertas em 3,5 dias**.
- **Bloqueio, a partir do IP da AWS:**
  - busca da OLX: 1455 respostas ok e 90 com 403 (~6%);
  - página de detalhe da OLX: ~190 respostas 403;
  - promotech.app.br: **429 em todas as tentativas**, e por isso o preço de
    novo nunca atualizou;
  - 4 das 26 rodadas viram só 645 a 1063 anúncios, contra ~1580.
- **Peso:** imagem de 709 MB, sendo ~280 MB de Playwright e Patchright. Em
  10/10/2026, o pico foi de 122 MB na coleta e 50 MB no bot.

## Sonda HTTP em 28/11/2026 (uma requisição por site e cliente)

Cliente "Chrome": `bogdanfinn/tls-client` com perfil Chrome 154, headers e
ordem de headers de Chrome. Cliente "puro": `net/http` com os mesmos
headers.

| site | casa, Chrome | AWS, Chrome | AWS, puro |
|---|---|---|---|
| OLX busca | ✅ | ✅ | ❌ 403 |
| OLX detalhe | ✅ | ✅ | ✅ |
| Mercado Livre usado | ⚠️ verificação | ⚠️ verificação | ⚠️ verificação |
| Enjoei | ⚠️ conteúdo montado por JS | ⚠️ | ⚠️ |
| Shopee | ⚠️ desafio | ⚠️ | ⚠️ |
| Pelando | ✅ | ❌ 403 | ❌ 403 |
| KaBuM | ✅ | ✅ | ✅ |
| Terabyte | ✅ | ✅ | ✅ |
| Zoom | ✅ | ✅ | ✅ |
| Buscapé | ✅ | ✅ | ✅ |
| Pichau | ✅ | ❌ 403 | ❌ 403 |
| Promotech | ✅ | ❌ 429 | ❌ 429 |
| Amazon | ⚠️ inconsistente | ✅ | ❌ 503 |

O binário da sonda tinha 13 MB, estático e sem navegador.

## Sonda de navegador em 28/11/2026, pela VM (go-rod + stealth via CDP)

Espera de até 25 s para o desafio se resolver sozinho.

| site | Lightpanda | chrome-headless-shell | Chromium completo |
|---|---|---|---|
| Promotech | ❌ 429 | ✅ 48 preços | ✅ 48 preços |
| Enjoei | ✅ 51 preços | ✅ 51 preços | ✅ 51 preços |
| Pichau | ❌ Cloudflare | ❌ Cloudflare | ❌ Cloudflare |
| Pelando | ❌ Cloudflare | ❌ Cloudflare | ❌ Cloudflare |
| Mercado Livre | ❌ verificação | ❌ verificação | ❌ verificação |
| Shopee | ❌ captcha | ❌ captcha | ❌ captcha |
| **pico de RAM** | 161 MiB | 382 MiB | 459 MiB |
| **peso** | binário de 77 MB | imagem de 160 MB | imagem de 280 MB |

Leitura: o navegador resolve a página montada por JS e o fingerprint de TLS
mais exigente. Ele não resolve o bloqueio por reputação de IP de
datacenter: Cloudflare da Pichau e do Pelando, verificação do Mercado Livre.

## Pesquisa de mercado em 28/11/2026

- Projetos abertos parecidos (OLXRadar, olx-watcher, oculus-monitor,
  ai-marketplace-monitor) só avisam de anúncio novo, sem noção de bom
  negócio. Para a OLX Brasil, só existem scrapers pagos na Apify.
- Lições de quem fez caçador de ofertas: comparar com preço de venda e não
  com preço pedido; separar a variante antes da mediana; usar uma nota com
  vários sinais em vez de passa/barra; velocidade importa. Um caso relatou
  67% de falso positivo na versão inicial.
- Um relato público diz que a OLX Brasil responde com página vazia ou
  desafio a IP de nuvem. Na VM, a busca passou em 94% com TLS de Chrome.
