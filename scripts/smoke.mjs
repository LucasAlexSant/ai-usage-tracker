import assert from 'node:assert/strict';

// Passa pelo nginx, como o navegador, para verificar o proxy e a API juntos.
async function request(path, expected, event) {
  const method = event ? 'POST' : 'GET';
  const response = await fetch('http://127.0.0.1:4200' + path, {
    method,
    signal: AbortSignal.timeout(10_000),
    headers: event && { 'Content-Type': 'application/json' },
    body: event && JSON.stringify(event),
  });
  const body = await response.text();
  assert.ok(expected.includes(response.status),
    `${method} ${path} retornou ${response.status}: ${body.slice(0, 250)}`);
  console.log(`${method} ${path.split('&next_token=')[0]} → ${response.status}`);
  return response.headers.get('content-type')?.includes('application/json')
    ? JSON.parse(body)
    : body;
}

assert.match(await request('/', [200]), /<app-root/);
assert.match(await request('/fluxo.html', [200]), /dev-123/);
assert.match(await request('/swagger.html', [200]), /SwaggerUIBundle/);
assert.match(await request('/openapi.yaml', [200]), /^openapi:/);
assert.deepEqual(await request('/health', [200]), { status: 'ok' });

// Os mesmos IDs permitem repetir o teste sem alterar o consumo das pessoas do seed.
const event = {
  event_id: '7c6f005b-cf39-4c7a-b2fa-268141ced100',
  developer_id: 'dev-smoke',
  tool: 'devin',
  quantity: 2,
  cost_usd: 4.5,
  timestamp: '2025-02-01T00:00:00Z',
};
const invalid = await request('/events', [400], { ...event, tool: 'outro', quantity: 0 });
assert.deepEqual(invalid.errors.map(error => error.field).sort(), ['quantity', 'tool']);

await request('/events', [201, 409], event);
await request('/events', [409], event);
const previous = {
  ...event,
  event_id: '7c6f005b-cf39-4c7a-b2fa-268141ced101',
  timestamp: '2025-01-31T23:59:59Z',
};
await request('/events', [201, 409], previous);

const base = '/developers/' + event.developer_id;
const history = await request(base + '/events?limit=2', [200]);
assert.deepEqual(history.items.map(item => item.event_id), [event.event_id, previous.event_id]);
assert.equal(history.next_token, undefined);

const first = await request(base + '/events?limit=1', [200]);
assert.ok(first.next_token);
assert.deepEqual(first.items, [history.items[0]]);
const next = await request(base + '/events?limit=1&next_token=' + first.next_token, [200]);
assert.deepEqual(next.items, [history.items[1]]);
assert.equal(next.next_token, undefined);
await request(base + '/events?next_token=invalido', [400]);

const summary = await request(base + '/summary?month=2025-02', [200]);
assert.equal(summary.total_events, 1);
assert.equal(summary.total_cost_usd, event.cost_usd);
assert.equal(summary.by_tool.devin.quantity, event.quantity);

const empty = await request(base + '/summary?month=2024-12', [200]);
assert.equal(empty.total_events, 0);
assert.equal(empty.last_activity, null);
await request(base + '/events?limit=101', [400]);
await request(base + '/summary?month=abc', [400]);
