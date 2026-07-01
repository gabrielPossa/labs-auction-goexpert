# Leilão com fechamento automático (Go + MongoDB)

Sistema de leilões que **fecha o leilão automaticamente** após um tempo configurável,
usando uma goroutine agendada no momento da criação do leilão.

A lógica de fechamento está em
[`internal/infra/database/auction/create_auction.go`](internal/infra/database/auction/create_auction.go):
ao criar um leilão, é disparada uma goroutine (`createAuctionDurationTimer`) que aguarda o
tempo definido em `AUCTION_DURATION` e então atualiza o status para `Completed` no banco.

## Como rodar

Pré-requisito: Docker + Docker Compose.

```bash
docker compose up --build
```

Sobe dois serviços:

- `app` — API HTTP em `http://localhost:8080`
- `mongodb` — MongoDB em `localhost:27017`

Para parar:

```bash
docker compose down
```

## Variáveis de ambiente (tempo)

Configuradas em [`cmd/auction/.env`](cmd/auction/.env):

| Variável | Descrição | Exemplo |
|---|---|---|
| `AUCTION_DURATION` | Duração do leilão até o fechamento automático. Aceita formato de `time.ParseDuration` (`30s`, `5m`, `1h`). Se inválida, usa `5m`. | `30s` |
| `BATCH_INSERT_INTERVAL` | Intervalo do lote de inserção de lances. | `20s` |
| `MAX_BATCH_SIZE` | Tamanho máximo do lote de lances. | `4` |

Banco: `MONGODB_URL`, `MONGODB_DB`, `MONGO_INITDB_ROOT_USERNAME`, `MONGO_INITDB_ROOT_PASSWORD`.

## Endpoints principais

| Método | Rota | Descrição |
|---|---|---|
| `POST` | `/auction` | Cria um leilão (agenda o fechamento automático) |
| `GET` | `/auction` | Lista leilões |
| `GET` | `/auction/:auctionId` | Busca leilão por id |
| `GET` | `/auction/winner/:auctionId` | Lance vencedor |
| `POST` | `/bid` | Cria um lance |
| `GET` | `/bid/:auctionId` | Lances de um leilão |
| `GET` | `/user/:userId` | Busca usuário |

## Testes

O teste automatizado comprova o fechamento: cria um leilão (`Active`), aguarda o
`AUCTION_DURATION` e verifica que o status virou `Completed` — sem intervenção manual.
Ele sobe um MongoDB efêmero via [testcontainers](https://golang.testcontainers.org/),
então basta ter o Docker daemon rodando.

```bash
go test ./... -v
```

## Alterações fora do escopo do desafio

Ajustes feitos além da tarefa principal (fechamento automático), de forma sucinta:

- **Correção da validação de lance (`create_bid.go`):** a rejeição usava `time.Now()` (hora
  em que o worker do pool processa o lote), o que, com o batching de lances, permitia aceitar
  lances de um leilão já encerrado. Passou a comparar `bid.Timestamp` (hora real do lance) com
  o horário de fechamento — decisão determinística, sem condição de corrida (TOCTOU).
- **Fonte única de verdade para o fechamento:** o horário de fechamento passou a ser gravado
  no próprio leilão (`CloseAt`) e reutilizado pela validação de lance, eliminando a env var
  redundante `AUCTION_INTERVAL`.
- **Cache em memória encapsulado no `AuctionRepository`:** mapas de status/tempo e mutexes
  ficaram privados, expostos por métodos (`CachedStatus`, `CachedEndTime`, `CacheAuction`).
  A goroutine de fechamento atualiza o cache ao encerrar, mantendo status em memória e banco
  coerentes.
