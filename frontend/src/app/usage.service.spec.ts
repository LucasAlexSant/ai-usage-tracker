import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';

import { Usage } from './usage.models';
import { UsageService } from './usage.service';

describe('UsageService', () => {
  let service: UsageService;
  let http: HttpTestingController;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(UsageService);
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  it('junta o resumo do mês e os eventos recentes', () => {
    const summary = { developer_id: 'dev-123', total_events: 1 };
    const events = [{ event_id: 'a' }];
    let result: Usage | undefined;

    service.getUsage({ developerId: 'dev-123', month: '2026-12' }).subscribe((u) => (result = u));
    const monthly = http.expectOne('/developers/dev-123/summary?month=2026-12');
    const recent = http.expectOne('/developers/dev-123/events?limit=5');
    const history = { items: events, next_token: 'pagina2' };
    recent.flush(history);
    expect(result).toBeUndefined();
    monthly.flush(summary);

    expect(result).toEqual({ summary, history });
  });

  it('codifica o developer_id na URL', () => {
    service.getUsage({ developerId: 'time/ana?', month: '2026-12' }).subscribe();

    http.expectOne('/developers/time%2Fana%3F/summary?month=2026-12').flush({});
    http.expectOne('/developers/time%2Fana%3F/events?limit=5').flush({ items: [] });
  });
});
