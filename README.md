# AI Usage Tracker

API Go e painel Angular para consultar custos de Devin, Copilot e Bedrock por pessoa e mês. O DynamoDB roda no LocalStack, sem conta AWS.

## Como rodar

Na raiz do projeto, com Docker Compose:

```bash
docker compose up
```

Quando os serviços estiverem prontos, execute `bash scripts/seed.sh` em outro terminal com Bash e curl (Git Bash no Windows).

Abra o [painel](http://localhost:4200) e consulte **dev-123** em **2026-12**. O resumo mostra 4 eventos e US$ 52,76. O histórico começa com 5 eventos. Clique em **Carregar mais** para ver os 2 restantes, de outros meses. Também há dados de `dev-456` e `dev-789`.

[Fluxo dos dados](http://localhost:4200/fluxo.html) · [Swagger UI](http://localhost:4200/swagger.html) · [Saúde da API](http://localhost:8080/health)

- Para ver cada envio, use `VERBOSE=1 bash scripts/seed.sh`. Pode repetir sem duplicar o consumo.
- Após alterar o código, use `docker compose up --build`. O LocalStack perde os dados ao remover o contêiner com `docker compose down`.

## Como testar

O [GitHub Actions](.github/workflows/ci.yml) executa estes comandos em pushes e pull requests. Para reproduzir localmente, use GNU Make, Docker Compose e Node 20+ para o teste das rotas.

```bash
make test integration   # go vet, testes Go e Angular, tabelas temporárias no LocalStack
make up smoke           # build, serviços saudáveis e requisições reais pelo nginx
```

O [teste de ambiente](scripts/smoke.mjs) usa `dev-smoke` e pode ser repetido sem alterar os exemplos. Consulte `make help` para os comandos individuais.

Sem Make, execute a partir da raiz com Go 1.27+ e Node 24.15+:

```bash
(cd api && go test ./...)
(cd api && TEST_DYNAMODB_ENDPOINT=http://localhost:4566 go test -count=1 ./internal/repository)
(cd frontend && npm ci && npm test -- --watch=false)
node scripts/smoke.mjs
```

A integração exige LocalStack e o teste de ambiente exige os três serviços em execução.

### Hipóteses de teste

| Hipótese | Como verificar | Resultado esperado |
|---|---|---|
| Reenviar o mesmo evento preserva os totais | Execute o seed duas vezes | O segundo envio dos 18 eventos retorna 409. O resumo de `dev-123` em dezembro continua com 4 eventos e US$ 52,76. |
| O mês filtra apenas o resumo | Consulte `dev-123` em outubro e dezembro de 2026 | O resumo passa de 1 para 4 eventos. Em cada busca, o histórico recomeça pelos mesmos 5 eventos mais recentes. |
| A paginação preserva a ordem | Clique em **Carregar mais** | As 7 linhas ficam em ordem decrescente, sem repetições. O botão desaparece e o resumo permanece igual. |
| A API informa todos os problemas de um evento | Envie o exemplo inválido do Swagger | A resposta 400 aponta cinco campos inválidos. |
| O horário do servidor é o limite para aceitar um evento | Execute os testes de validação em Go com relógio fixo | O instante atual é aceito. Um nanossegundo depois já é futuro. |
| O resumo lê todas as páginas do DynamoDB | Execute `TestMonthReadsAllPages` com LocalStack | Os eventos após a primeira página também entram na consulta mensal. |

Os totais acima pressupõem apenas os dados de exemplo. O [diagrama interativo](http://localhost:4200/fluxo.html) permite consultar os totais reais do ambiente.

## API

O [Swagger UI](http://localhost:4200/swagger.html) inclui exemplos válidos e inválidos. Envie o exemplo válido duas vezes para ver o conflito por ID repetido. O exemplo usa `dev-demo` para preservar os totais do seed.

| Rota | Respostas |
|---|---|
| `POST /events` | 201 criado, 400 inválido ou 409 duplicado |
| `GET /developers/{id}/events?limit=20&next_token=…` | 200, 400 ou 404 |
| `GET /developers/{id}/summary?month=2026-12` | 200, 400 ou 404 |
| `GET /health` | 200 disponível ou 503 indisponível |

```bash
curl -i http://localhost:8080/events -H 'Content-Type: application/json' -d '{
  "event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
  "developer_id": "dev-demo", "tool": "devin",
  "quantity": 2, "cost_usd": 4.50, "timestamp": "2026-12-15T10:30:00Z"
}'
curl "http://localhost:8080/developers/dev-demo/events?limit=2"
curl "http://localhost:8080/developers/dev-demo/summary?month=2026-12"
```

O [contrato OpenAPI](frontend/public/openapi.yaml) descreve os campos, limites e erros. Para investigar um erro interno (500), procure o valor de `X-Request-ID` nos logs de `docker compose logs api`.

## Arquitetura

O [main.go](api/cmd/api/main.go) injeta o repositório e o relógio no serviço. A interface `Repository` pertence ao serviço, o que permite trocar o banco por uma implementação em memória nos testes HTTP.

```mermaid
flowchart LR
  UI[Angular ou Swagger] --> N[nginx]
  N --> H[Handler HTTP]
  H --> S[Service]
  S -->|Save| W[Transação]
  S -->|ListRecent ou VisitMonth| Q[Consulta]
  W --> D[(DynamoDB)]
  Q --> D
```

- [Handler](api/internal/handler/handler.go) lê o JSON, chama o serviço e traduz erros em respostas HTTP.
- [Serviço](api/internal/service/service.go) valida eventos e calcula o [resumo](api/internal/service/summary.go). Cada página atualiza os totais, arredondados uma única vez no final. Se uma página falhar, a API descarta o resultado parcial.
- [Repositório](api/internal/repository/dynamodb.go) encapsula o SDK da AWS. O resumo lê todos os eventos do mês, mas só mantém uma página de eventos por vez.

## Modelagem do DynamoDB

Uma tabela, com chave de partição `pk` e chave de ordenação `sk`:

| Item | `pk` | `sk` |
|---|---|---|
| Evento | `DEV#dev-123` | `2026-12-15T10:30:00.000000000Z#<event_id>` |
| Marcador de unicidade | `EVENT#<event_id>` | `EVENT` |

As três operações usam a chave, sem `Scan` e sem índice secundário:

1. **Gravar.** Evento e marcador entram na mesma transação, e o marcador só é aceito se ainda não existir. Isso impede contar o mesmo `event_id` duas vezes, mesmo que ele volte com outra data ou outra pessoa.
2. **Paginar o histórico.** A consulta decrescente pede `limit + 1` itens. Se houver um item extra, a API devolve `next_token` com a pessoa, a data e o UUID do último evento exibido. A próxima consulta usa essa chave em `ExclusiveStartKey`, preservando o desempate por UUID.
3. **Obter o mês.** Como `sk` começa pela data em UTC, basta `begins_with(sk, "2026-12-")`.

A data na chave tem sempre o mesmo número de casas, para que a ordem alfabética seja igual à cronológica. O `event_id` no final evita que dois eventos no mesmo instante se sobrescrevam.

O custo dessa escolha é gravar dois itens por evento, em transação, o que consome mais capacidade de escrita.

## Decisões

- **Proxy** — O nginx encaminha `/developers/`, `/events` e `/health` para a API na mesma origem. Em desenvolvimento, `npm start` usa [proxy.conf.json](frontend/proxy.conf.json).
- **Período** — As datas usam UTC. O painel busca em paralelo o resumo do mês e a primeira página do histórico. As páginas seguintes consultam somente o histórico.
- **Cursor** — A API aceita de 1 a 100 itens por página (padrão 20). O painel pede 5 por vez. Passe o `next_token` recebido sem alterações na mesma rota e pessoa. A última página omite o campo. Um cursor inválido ou de outra pessoa retorna 400.
- **Mês vazio** — A API retorna 200 com totais zerados e `last_activity` nulo. Se a pessoa nunca registrou um evento, retorna 404.
- **Ambiente local** — O Compose expõe as portas apenas em `127.0.0.1`. A versão 4.14.0 do LocalStack permite executar o case sem conta AWS.

### Configuração da API

| Variável | Padrão | Uso |
|---|---|---|
| `PORT` | `8080` | Porta HTTP |
| `TABLE_NAME` | `usage-events` | Nome da tabela |
| `DYNAMODB_ENDPOINT` | vazio | Endereço do DynamoDB; vazio usa a AWS |
| `AWS_REGION` | `us-east-1` | Região |

O `docker-compose.yml` já define todas.

## Limitações e próximos passos

- **Autenticação.** Qualquer pessoa pode consultar ou registrar consumo. Eu validaria um token e usaria a identidade dele para autorizar a consulta.
- **Volume alto.** O resumo relê todos os eventos do mês. Com milhares por pessoa, eu manteria um item de totais por mês, atualizado na mesma transação do evento.
- **Dinheiro em `float64`.** Para faturamento, eu guardaria valores inteiros em uma fração fixa de dólar.

## Uso de IA

Usei IA para planejar e implementar a API, a tela e o ambiente Docker, escrever a documentação e criar e executar testes. As [hipóteses de teste](#hipóteses-de-teste) mostram como conferi as regras de negócio.

Referências consultadas, só pelas ideias: [deduplicação de eventos no OpenMeter](https://openmeter.io/docs/metering/events/usage-events), [transações do DynamoDB](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/transaction-apis.html) e [scripts de inicialização do LocalStack](https://docs.localstack.cloud/aws/capabilities/config/initialization-hooks/).
