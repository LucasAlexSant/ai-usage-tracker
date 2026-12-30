import { registerLocaleData } from '@angular/common';
import { provideHttpClient } from '@angular/common/http';
import {
  HttpTestingController,
  provideHttpClientTesting,
  TestRequest,
} from '@angular/common/http/testing';
import localePt from '@angular/common/locales/pt';
import { LOCALE_ID } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { App } from './app';
import { Summary, UsageEvent } from './usage.models';

registerLocaleData(localePt);

const summary: Summary = {
  developer_id: 'dev-123',
  month: '2026-12',
  total_cost_usd: 1234.5,
  total_events: 2,
  by_tool: {
    devin: { quantity: 40.5, cost_usd: 1234.5, events: 2 },
    copilot: { quantity: 0, cost_usd: 0, events: 0 },
    bedrock: { quantity: 0, cost_usd: 0, events: 0 },
  },
  last_activity: '2026-12-15T10:30:00Z',
};

const events: UsageEvent[] = [
  { event_id: 'a', tool: 'devin', quantity: 2, cost_usd: 4.5, timestamp: '2026-12-15T10:30:00Z' },
];

describe('App', () => {
  let fixture: ComponentFixture<App>;
  let http: HttpTestingController;

  beforeEach(async () => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: LOCALE_ID, useValue: 'pt-BR' },
      ],
    });
    fixture = TestBed.createComponent(App);
    http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
  });

  afterEach(() => http.verify());

  async function search(developerId: string): Promise<void> {
    const input = fixture.nativeElement.querySelector('#developer-id') as HTMLInputElement;
    input.value = developerId;
    input.dispatchEvent(new Event('input'));
    fixture.nativeElement.querySelector('form').dispatchEvent(new Event('submit'));
    await fixture.whenStable();
  }

  // O texto da tela usa espaços não separáveis em valores como "US$ 1,00".
  function text(): string {
    return fixture.nativeElement.textContent.replace(/\s+/g, ' ');
  }

  function pending(developerId: string, resource: 'summary' | 'events'): TestRequest {
    return http.expectOne((request) => request.url === `/developers/${developerId}/${resource}`);
  }

  it('mostra carregando e depois o resumo e os eventos', async () => {
    await search('dev-123');
    expect(text()).toContain('Carregando');

    pending('dev-123', 'summary').flush(summary);
    pending('dev-123', 'events').flush({ items: events });
    await fixture.whenStable();

    expect(text()).not.toContain('Carregando');
    expect(text()).toContain('Resumo de 2026-12 · dev-123');
    expect(text()).toContain('US$ 1.234,50');
    expect(text()).toContain('40,5 ACUs');
    expect(text()).toContain('15/12/2026 10:30');
  });

  it('avisa quando a pessoa não tem consumo', async () => {
    await search('ninguem');
    pending('ninguem', 'events');
    pending('ninguem', 'summary').flush(null, { status: 404, statusText: 'Not Found' });
    await fixture.whenStable();

    expect(text()).toContain('Nenhum consumo registrado para “ninguem”');
  });

  it('preserva unidades e custos abaixo de um centavo na virada do mês em UTC', async () => {
    const timestamp = '2026-11-30T22:15:00-03:00';
    const token = { event_id: 'b', tool: 'bedrock', quantity: 10, cost_usd: 0.000123, timestamp };
    await search('dev-123');
    pending('dev-123', 'summary').flush({
      ...summary,
      last_activity: timestamp,
      total_cost_usd: 0.040123,
      by_tool: {
        devin: { quantity: 0, cost_usd: 0, events: 0 },
        copilot: { quantity: 2, cost_usd: 0.04, events: 1 },
        bedrock: { quantity: 10, cost_usd: 0.000123, events: 1 },
      },
    });
    pending('dev-123', 'events').flush({ items: [token] });
    await fixture.whenStable();

    expect(text()).toContain('2 requisições');
    expect(text()).toContain('10 tokens');
    expect(text()).toContain('US$ 0,040123');
    expect(text()).toContain('US$ 0,000123');
    expect(text()).toContain('01/12/2026 01:15 UTC');
  });

  it('distingue uma consulta inválida de uma falha do servidor', async () => {
    await search('dev-123');
    pending('dev-123', 'summary');
    pending('dev-123', 'events').flush(null, { status: 400, statusText: 'Bad Request' });
    await fixture.whenStable();
    expect(text()).toContain('Confira o identificador e o mês informados.');

    await search('dev-123');
    pending('dev-123', 'events');
    pending('dev-123', 'summary').flush(null, { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();

    expect(fixture.nativeElement.querySelector('[role=alert]')).not.toBeNull();
    expect(text()).toContain('Não foi possível consultar o consumo.');
  });

  it('mantém o histórico visível quando o mês não tem consumo', async () => {
    await search('dev-123');
    pending('dev-123', 'summary').flush({ ...summary, total_events: 0, last_activity: null });
    pending('dev-123', 'events').flush({ items: events });
    await fixture.whenStable();

    expect(text()).toContain('Sem consumo em 2026-12');
    expect(text()).toContain('Eventos recentes');
  });

  it('cancela as duas chamadas anteriores e mostra apenas a nova busca', async () => {
    await search('dev-1');
    const oldSummary = pending('dev-1', 'summary');
    const oldHistory = pending('dev-1', 'events');
    await search('  dev-123  ');

    expect(oldSummary.cancelled).toBe(true);
    expect(oldHistory.cancelled).toBe(true);
    pending('dev-123', 'summary').flush(summary);
    pending('dev-123', 'events').flush({ items: events });
    await fixture.whenStable();
    expect(text()).toContain('US$ 1.234,50');
  });

  async function firstPage(): Promise<HTMLButtonElement> {
    await search('dev-123');
    pending('dev-123', 'summary').flush(summary);
    pending('dev-123', 'events').flush({ items: events, next_token: 'segunda' });
    await fixture.whenStable();
    return fixture.nativeElement.querySelector('.pagination button');
  }

  it('acrescenta eventos uma vez, sem recarregar o resumo, e encerra o histórico', async () => {
    const button = await firstPage();
    button.click();
    button.click();
    const next = pending('dev-123', 'events');
    expect(next.request.params.get('next_token')).toBe('segunda');
    await fixture.whenStable();
    expect(button.disabled).toBe(true);
    next.flush({ items: [{ ...events[0], event_id: 'b', timestamp: '2026-11-10T10:00:00Z' }] });
    await fixture.whenStable();
    const rows = fixture.nativeElement.querySelectorAll('app-event-list tbody tr');
    expect(rows.length).toBe(2);
    expect(rows[0].textContent).toContain('15/12/2026');
    expect(rows[1].textContent).toContain('10/11/2026');
    expect(text()).toContain('Fim do histórico');
    expect(fixture.nativeElement.querySelector('.pagination button')).toBeNull();
  });

  it('preserva as linhas e repete a mesma página após uma falha', async () => {
    const button = await firstPage();
    button.click();
    pending('dev-123', 'events').flush(null, { status: 500, statusText: 'Server Error' });
    await fixture.whenStable();
    expect(text()).toContain('Falha ao carregar mais eventos');
    expect(text()).toContain('15/12/2026');
    button.click();
    const retry = pending('dev-123', 'events');
    expect(retry.request.params.get('next_token')).toBe('segunda');
    retry.flush({ items: [], next_token: 'terceira' });
    await fixture.whenStable();
    expect(text()).not.toContain('Falha ao carregar mais eventos');
    button.click();
    const last = pending('dev-123', 'events');
    expect(last.request.params.get('next_token')).toBe('terceira');
    last.flush({ items: [] });
  });

  it('cancela a paginação e descarta o cursor ao trocar de pessoa', async () => {
    (await firstPage()).click();
    const next = pending('dev-123', 'events');
    await search('dev-456');
    expect(next.cancelled).toBe(true);
    const recent = pending('dev-456', 'events');
    expect(recent.request.params.has('next_token')).toBe(false);
    recent.flush({ items: [] });
    pending('dev-456', 'summary').flush({ ...summary, developer_id: 'dev-456' });
    await fixture.whenStable();
    expect(text()).not.toContain('dev-123');
    expect(text()).not.toContain('Carregar mais');
  });

  it('não chama a API sem developer_id', async () => {
    await search('   ');

    http.expectNone(() => true);
    expect(text()).toContain('Informe o developer_id.');
    expect(document.activeElement?.id).toBe('developer-id');
    expect(document.activeElement?.getAttribute('aria-describedby')).toBe('developer-id-error');
  });

  it('direciona o foco ao mês vazio sem consultar a API', async () => {
    const month = fixture.nativeElement.querySelector('#month') as HTMLInputElement;
    month.value = '';
    month.dispatchEvent(new Event('input'));
    await search('dev-123');

    http.expectNone(() => true);
    expect(document.activeElement).toBe(month);
    expect(month.getAttribute('aria-invalid')).toBe('true');
    expect(month.getAttribute('aria-describedby')).toBe('month-error');
  });
});
