# AI Usage Tracker

Registra o consumo de ferramentas de IA (Devin, GitHub Copilot e Amazon Bedrock) e mostra quanto cada pessoa desenvolvedora usou no mês.

- **API** em Go com `net/http`
- **DynamoDB** no LocalStack
- **Tela** em Angular, servida por nginx

## Como rodar

Só é preciso ter o Docker com Compose. Não há conta, token ou configuração manual.

```bash
docker compose up
```

A primeira execução baixa as imagens e compila os projetos, o que leva alguns minutos. Depois:

| Serviço | Endereço |
|---|---|
| Tela | http://localhost:4200 |
| Fluxo dos dados | http://localhost:4200/fluxo.html |
| Swagger UI | http://localhost:4200/swagger.html |
| API | http://localhost:8080 |
| DynamoDB (LocalStack) | http://localhost:4566 |

Com tudo no ar, carregue os dados de exemplo em outro terminal. No Windows, use o Git Bash.

```bash
./scripts/seed.sh
```

O script envia 18 eventos válidos de três pessoas (outubro a dezembro de 2026) e 3 inválidos. Na tela, consulte `dev-123`, `dev-456` ou `dev-789` no mês `2026-12`.

Os dados ficam só na memória do LocalStack. Depois de um `docker compose down`, rode o seed de novo.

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

Abra o [Swagger UI](http://localhost:4200/swagger.html) para executar as quatro rotas. Em `POST /events`, escolha o exemplo, clique em **Try it out** e depois em **Execute**. O exemplo válido grava um evento para `dev-demo`. A [especificação OpenAPI](frontend/public/openapi.yaml) acompanha o código.

| Rota | Respostas |
|---|---|
| `POST /events` | 201, 400 ou 409 se o `event_id` já existir |
| `GET /developers/{developer_id}/events?limit=20` | 200, 400 ou 404 |
| `GET /developers/{developer_id}/summary?month=2026-12` | 200, 400 ou 404 |
| `GET /health` | 200 ou 503 se o DynamoDB não responder |

Evento válido:

```bash
curl -i -X POST http://localhost:8080/events -d '{
  "event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8c",
  "developer_id": "dev-123",
  "tool": "copilot",
  "quantity": 10,
  "cost_usd": 2.50,
  "timestamp": "2026-12-20T10:30:00Z"
}'
```

Evento inválido, com todos os erros na resposta:

```bash
curl -i -X POST http://localhost:8080/events -d '{
  "event_id": "8f14e45f-ceea-4c6a-a1b2-3d4e5f6a7b8d",
  "developer_id": "dev-123",
  "tool": "chatgpt",
  "quantity": 0,
  "cost_usd": 1,
  "timestamp": "2026-12-20T10:30:00Z"
}'
```

```json
{
  "errors": [
    { "field": "tool", "message": "deve ser um de: devin, copilot, bedrock" },
    { "field": "quantity", "message": "deve ser maior que 0" }
  ]
}
```

Consultas:

```bash
curl "http://localhost:8080/developers/dev-123/events?limit=2"
curl "http://localhost:8080/developers/dev-123/summary?month=2026-12"
```

Todos os erros usam o mesmo formato `errors`.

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

Usei Claude Code e Codex no planejamento, na implementação da API, da tela e do ambiente Docker, na documentação e na criação e execução de testes. Entre as hipóteses verificadas estão a duplicação de eventos, a virada do mês em UTC e o limite entre o horário atual e uma data futura.

Referências consultadas, só pelas ideias: [deduplicação de eventos no OpenMeter](https://openmeter.io/docs/metering/events/usage-events), [transações do DynamoDB](https://docs.aws.amazon.com/amazondynamodb/latest/developerguide/transaction-apis.html) e [scripts de inicialização do LocalStack](https://docs.localstack.cloud/aws/capabilities/config/initialization-hooks/).
