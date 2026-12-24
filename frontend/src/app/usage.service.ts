import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { forkJoin, map, Observable } from 'rxjs';

import { Summary, Usage, UsageEvent, UsageQuery } from './usage.models';

const RECENT_EVENTS_LIMIT = 20;

@Injectable({ providedIn: 'root' })
export class UsageService {
  private readonly http = inject(HttpClient);

  /** Busca resumo e eventos em paralelo; falha se qualquer uma das chamadas falhar. */
  getUsage({ developerId, month }: UsageQuery): Observable<Usage> {
    const baseUrl = `/developers/${encodeURIComponent(developerId)}`;
    return forkJoin({
      summary: this.http.get<Summary>(`${baseUrl}/summary`, { params: { month } }),
      events: this.http
        .get<{ items: UsageEvent[] }>(`${baseUrl}/events`, {
          params: { limit: RECENT_EVENTS_LIMIT },
        })
        .pipe(map((response) => response.items)),
    });
  }
}
