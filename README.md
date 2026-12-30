# AI Usage Tracker

API Go e painel Angular para consultar custos de Devin, Copilot e Bedrock por pessoa e mês. O DynamoDB roda no LocalStack, sem conta AWS.

## Como rodar

Na raiz do projeto, com Docker Compose:

```bash
docker compose up
```

Quando os serviços estiverem prontos, execute `bash scripts/seed.sh` em outro terminal com Bash e curl (Git Bash no Windows).

Abra o [painel](http://localhost:4200) e consulte **dev-123** em **2026-12**. O seed gera 4 eventos no mês, US$ 52,76 de custo e 7 eventos no histórico. Também há dados de `dev-456` e `dev-789`.

[Fluxo dos dados](http://localhost:4200/fluxo.html) · [Swagger UI](http://localhost:4200/swagger.html) · [Saúde da API](http://localhost:8080/health)

- Para ver cada envio, use `VERBOSE=1 bash scripts/seed.sh`. Pode repetir sem duplicar o consumo.
- Após alterar o código, use `docker compose up --build`. O LocalStack perde os dados ao remover o contêiner com `docker compose down`.

## Como testar

```bash
# API: testes unitários (Go 1.27+)
cd api
go test ./...

# API: também os testes de integração, com o docker compose no ar
TEST_DYNAMODB_ENDPOINT=http://localhost:4566 go test ./...

# Tela (Node 24.15+)
cd frontend
npm ci
npm test -- --watch=false
```

Sem Go instalado, a partir da raiz do projeto: `docker run --rm $(docker build -q --target build api) go test ./...`

Os testes cobrem as regras de validação, o cálculo do resumo, os status HTTP, os estados da tela e, contra o LocalStack, a ordem dos eventos, a virada do mês, os duplicados e a leitura de várias páginas.

### Hipóteses de teste

| Hipótese | Como verificar | Resultado esperado |
|---|---|---|
| Reenviar o mesmo evento preserva os totais | Execute o seed duas vezes | O segundo envio dos 18 eventos retorna 409. O resumo de `dev-123` em dezembro continua com 4 eventos e US$ 52,76. |
| O mês filtra apenas o resumo | Consulte `dev-123` em outubro e dezembro de 2026 | O resumo passa de 1 para 4 eventos. O histórico mantém os 7 eventos em ordem decrescente. |
| A API informa todos os problemas de um evento | Envie o exemplo inválido do Swagger | A resposta 400 aponta cinco campos inválidos. |
| O horário do servidor é o limite para aceitar um evento | Execute os testes de validação em Go com relógio fixo | O instante atual é aceito. Um nanossegundo depois já é futuro. |
| O resumo lê todas as páginas do DynamoDB | Execute `TestMonthReadsAllPages` com LocalStack | Os eventos após a primeira página também entram na consulta mensal. |

Os totais acima pressupõem apenas os dados de exemplo. O [diagrama interativo](http://localhost:4200/fluxo.html) permite consultar os totais reais do ambiente.

## API

O [Swagger UI](http://localhost:4200/swagger.html) inclui exemplos válidos e inválidos. Envie o exemplo válido duas vezes para ver o conflito por ID repetido. O exemplo usa `dev-demo` para preservar os totais do seed.

| Rota | Respostas |
|---|---|
| `POST /events` | 201 criado, 400 inválido ou 409 duplicado |
| `GET /developers/{id}/events?limit=20` | 200, 400 ou 404 |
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

## Organização

```
api/
  cmd/api/              configuração, início e encerramento do servidor
  internal/handler/     HTTP: rotas, leitura da requisição, status e logs
  internal/service/     regras: validação e cálculo do resumo
  internal/repository/  acesso ao DynamoDB
frontend/src/app/       tela, service e componentes de exibição
infra/localstack/       criação da tabela
scripts/seed.sh         dados de exemplo
```

O `service` não conhece HTTP nem DynamoDB. Ele declara a interface `Repository`, e por isso os testes da API rodam com um repositório em memória.

## Modelagem do DynamoDB

Uma tabela, com chave de partição `pk` e chave de ordenação `sk`:

| Item | `pk` | `sk` |
|---|---|---|
| Evento | `DEV#dev-123` | `2026-12-15T10:30:00.000000000Z#<event_id>` |
| Marcador de unicidade | `EVENT#<event_id>` | `EVENT` |

As três operações usam a chave, sem `Scan` e sem índice secundário:

1. **Gravar.** Evento e marcador entram na mesma transação, e o marcador só é aceito se ainda não existir. Isso impede contar o mesmo `event_id` duas vezes, mesmo que ele volte com outra data ou outra pessoa.
2. **Listar os mais recentes.** Todos os eventos da pessoa ficam na mesma partição, ordenados por data. A consulta lê de trás para frente com `Limit`.
3. **Obter o mês.** Como `sk` começa pela data em UTC, basta `begins_with(sk, "2026-12-")`.

A data na chave tem sempre o mesmo número de casas, para que a ordem alfabética seja igual à cronológica. O `event_id` no final evita que dois eventos no mesmo instante se sobrescrevam.

O custo dessa escolha é gravar dois itens por evento, em transação, o que consome mais capacidade de escrita.

## Decisões

- **Tela e API na mesma origem.** O nginx encaminha `/developers/`, `/events` e `/health` para a API. O painel e o Swagger usam esse proxy. No desenvolvimento com `npm start`, o `proxy.conf.json` faz o mesmo papel.
- **Resumo calculado na leitura.** A API soma os eventos do mês a cada consulta. É simples e sempre reflete o que foi gravado.
- **Mês em UTC.** Um evento das 22h de 30/11 em Brasília conta em dezembro. A tela mostra as datas em UTC para combinar com o resumo.
- **Pessoa sem dados.** Quem nunca registrou eventos recebe 404. Quem tem histórico, mas não consumiu no mês, recebe 200 com o resumo zerado e `last_activity` nulo.
- **Ferramentas sem uso.** As três sempre aparecem em `by_tool`, com zero quando não há consumo.
- **`limit` fora de 1 a 100.** Responde 400, em vez de ajustar o valor sem avisar.
- **Data no futuro.** A API aceita o instante atual e rejeita qualquer instante posterior ao horário do servidor.
- **Limites extras.** `developer_id` aceita até 128 bytes, e `quantity` e `cost_usd` vão até 10¹⁵, para um valor absurdo virar 400 e não uma falha do banco.
- **Valores decimais.** Os totais são arredondados em 6 casas. Isso remove o ruído da soma em `float64` e mantém custos menores que um centavo.
- **Logs em JSON.** Cada requisição tem um `request_id`, também devolvido no cabeçalho `X-Request-ID`. O detalhe de um erro interno fica só no log.
- **Versão do LocalStack.** Está fixa na 4.14.0 porque as versões a partir da 2026.03 exigem conta e token. Ela não recebe mais correções, então serve só para uso local.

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
- **Paginação.** A tela mostra os 20 eventos mais recentes. Eu devolveria a última chave lida como `next_token` e incluiria um botão "carregar mais".
- **Volume alto.** O resumo relê todos os eventos do mês. Com milhares por pessoa, eu manteria um item de totais por mês, atualizado na mesma transação do evento.
- **Dinheiro em `float64`.** Para faturamento, eu guardaria valores inteiros em uma fração fixa de dólar.
- **Integração contínua.** Os testes rodam manualmente. Eu criaria um fluxo no GitHub Actions com testes e build.

## Uso de IA

Usei IA para planejar e implementar a API, a tela e o ambiente Docker, escrever a documentação e criar e executar testes. As [hipóteses de teste](#hipóteses-de-teste) mostram como conferi as regras de negócio.

Referências consultadas, só pelas ideias: [deduplicação de eventos no OpenMeter](https://openmeter.io/docs/metering/events/usage-events), [transações do DynamoDB](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/transaction-apis.html) e [scripts de inicialização do LocalStack](https://docs.localstack.cloud/aws/capabilities/config/initialization-hooks/).
