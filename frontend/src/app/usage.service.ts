import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { forkJoin, Observable } from 'rxjs';

import { EventPage, Summary, Usage, UsageQuery } from './usage.models';

const PAGE_SIZE = 5;

@Injectable({ providedIn: 'root' })
export class UsageService {
  private readonly http = inject(HttpClient);

  /** Busca resumo e eventos em paralelo; falha se qualquer uma das chamadas falhar. */
  getUsage({ developerId, month }: UsageQuery): Observable<Usage> {
    const baseUrl = `/developers/${encodeURIComponent(developerId)}`;
    return forkJoin({
      summary: this.http.get<Summary>(`${baseUrl}/summary`, { params: { month } }),
      history: this.getEvents(developerId),
    });
  }

  getEvents(developerId: string, token?: string): Observable<EventPage> {
    return this.http.get<EventPage>(`/developers/${encodeURIComponent(developerId)}/events`, {
      params: { limit: PAGE_SIZE, ...(token && { next_token: token }) },
    });
  }
}
