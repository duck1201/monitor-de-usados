# Plano

Reescrita em Go, decidida em 28/11/2026. Cada etapa vira um PR que é útil
sozinho. Nenhuma etapa começa antes da anterior estar no ar ou testada.

## Por que reescrever

O projeto anterior (Python, ~17,5 mil linhas de produção) rodou na VM de
11/10 a 15/10/2026 e entregou cerca de 3 alertas por dia, com ruído e perda
ao mesmo tempo. As causas medidas ([medições](medicoes.md)) foram:

- **Coleta a cada 3 horas.** A oferta boa some antes disso.
- **Preço de novo travado.** O varejo bloqueou 100% dos pedidos vindos da
  VM, então a régua de bom negócio ficou torta.
- **Peso na VM:** imagem de 709 MB, dois contêineres, numa VM de 1,9 GiB
  dividida com outros projetos.

O dono também não quer mais manter Python. A reescrita ataca as três
causas e larga o que não deu retorno (seis módulos de IA, o dataset do
juiz e o consultor).

## Etapas

### 1. Crawler, OLX e modo arquivo: o primeiro alerta

- `internal/crawler` com o nível `http` (TLS e headers de Chrome), ritmo por
  host, recuo em 403/429, detecção de desafio e sessão com cookies.
- Leitor da OLX: busca e detalhe, a partir do JSON embutido na página.
- Regras de produto portadas do legado (ver [migração](migracao.md)).
- Modo arquivo: `config.yaml`, webhook do Discord.
- Agenda: radar por produto (padrão de 10 min), detalhe sob demanda.
- Banco SQLite (`modernc.org/sqlite`, sem cgo).

**Pronto quando:** um `usados run --config config.yaml` alerta no Discord um
anúncio real novo, e os testes do leitor passam sobre páginas reais salvas.

**Situação em 28/11/2026:** código pronto nos PRs #1 a #6. Os testes do
leitor passam sobre páginas reais, e uma rodada ao vivo contra a OLX, da
rede de casa, viu 50 anúncios e semeou a busca.

**Pendente de verificação manual:** o alerta real no Discord. Falta rodar com
o webhook novo do dono e esperar um anúncio novo depois da semeadura. Nenhum
teste automatizado alcança o Discord real nem a OLX ao vivo. A OLX ao vivo a
partir da VM fica para a etapa 5.

### 2. Preço de referência e fórmula

- Leitores de KaBuM, Terabyte, Zoom, Buscapé e Promotech, em cadeia, uma
  leitura por dia, guardando o último preço conhecido com a data.
- Nível `browser` do crawler (go-rod + stealth + chrome-headless-shell),
  com a escalada automática por host. O Promotech precisa dele pela VM.
- Varredura completa diária, sumiço e escoamento.
- Fórmula de bom negócio portada **idêntica** ([preço](preco.md)).
- **Teste dourado local:** sobre o banco do legado, Go e Python calculam os
  mesmos limites para cada produto. O teste não entra no repositório (o
  banco tem dados de vendedores) e é descartado depois da etapa.

**Pronto quando:** o teste dourado bate em todos os produtos, e o `/status`
mostra a idade do preço de novo de cada fonte.

### 3. Modo bot

- Conexão com o Discord no mesmo processo (goroutine com reconexão).
- Comandos: `/adicionar`, `/produto`, `/oportunidades`, `/status`,
  `/barrados`, `/permitir`.
- Alerta com botões ✅ 👍 👎 e motivo opcional no 👎; placar semanal.
- `usados export` e `usados import-legacy` na linha de comando.

**Pronto quando:** o dono cadastra um produto pelo Discord, recebe o alerta
e o clique aparece no placar do `/status`.

### 4. IA opcional, Telegram e resumo diário

- Uma interface de IA no formato *chat completions*. O README documenta o
  Ollama como opção gratuita.
- A IA anota o alerta, ajuda no `/adicionar` e barra com confiança acima do
  limiar. Todo barrado vai para `/barrados`.
- Notificador Telegram atrás da mesma interface do Discord.
- Resumo diário: alertas, barrados e saúde das fontes.

**Pronto quando:** com e sem chave de IA, o mesmo anúncio alerta (com IA,
anotado), e um barrado aparece em `/barrados`.

### 5. Publicação e VM

- CI: testes, lint, gitleaks; imagem `usados` e `usados:browser` no GHCR.
- GoReleaser nas tags `v*` (Linux, macOS, Windows; amd64 e arm64).
- Deploy na VM: `docker compose pull && up`, com rollback por tag. A VM
  roda a imagem `:browser`.

**Pronto quando:** um merge na `main` chega sozinho à VM e o bot conecta.

## Depois da v1

- Mercado Livre e Enjoei (o Enjoei renderiza com o nível `browser`; o
  Mercado Livre exige verificação mesmo de IP residencial).
- Redesenho da fórmula com nota de vários sinais, medido pelo placar dos
  botões.
- Proxy por host, para quem quiser alcançar fontes que só respondem a IP
  residencial.
- Extrair o crawler como biblioteca separada, quando a API estabilizar.

## Encerramento do legado

- Feito em 28/11/2026: dados da VM copiados para um backup local do dono,
  instalação antiga removida da VM e deploy automático do repositório
  antigo desligado. Detalhes em [migração](migracao.md).
- O repositório antigo vira privado e arquivado depois da etapa 2 (ele é o
  oráculo do teste dourado).
