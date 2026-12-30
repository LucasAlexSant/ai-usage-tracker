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
  console.log(`${method} ${path} → ${response.status}`);
  return response.headers.get('content-type')?.includes('application/json')
    ? JSON.parse(body)
    : body;
}

assert.match(await request('/', [200]), /<app-root/);
assert.match(await request('/swagger.html', [200]), /SwaggerUIBundle/);
assert.match(await request('/openapi.yaml', [200]), /^openapi:/);
assert.deepEqual(await request('/health', [200]), { status: 'ok' });
