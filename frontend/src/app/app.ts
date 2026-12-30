import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { catchError, EMPTY, exhaustMap, map, Observable, of, startWith, Subject, switchMap } from 'rxjs';

import { EventList } from './event-list/event-list';
import { SearchForm } from './search-form/search-form';
import { SummaryCards } from './summary-cards/summary-cards';
import { ToolBreakdown } from './tool-breakdown/tool-breakdown';
import { Usage, UsageQuery } from './usage.models';
import { UsageService } from './usage.service';

/** A tela está sempre em exatamente um destes estados. */
type ViewState =
  | { status: 'idle' }
  | { status: 'loading' }
  | { status: 'loaded'; usage: Usage; page: 'ready' | 'loading' | 'error' }
  | { status: 'not-found'; developerId: string }
  | { status: 'error'; message: string };

@Component({
  selector: 'app-root',
  imports: [SearchForm, SummaryCards, ToolBreakdown, EventList],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App {
  private readonly usageService = inject(UsageService);
  private readonly queries = new Subject<UsageQuery>();
  protected readonly more = new Subject<void>();

  // switchMap cancela a consulta anterior: uma resposta atrasada nunca
  // substitui o resultado da busca mais nova.
  protected readonly state = toSignal(this.queries.pipe(switchMap((query) => this.load(query))), {
    initialValue: { status: 'idle' } as ViewState,
  });

  protected search(query: UsageQuery): void {
    this.queries.next(query);
  }

  private load(query: UsageQuery): Observable<ViewState> {
    return this.usageService.getUsage(query).pipe(
      switchMap((usage) => this.history(usage)),
      catchError(({ status }: HttpErrorResponse) => of(toErrorState(status, query.developerId))),
      startWith<ViewState>({ status: 'loading' }),
    );
  }

  // A assinatura e o histórico acumulado pertencem somente à busca atual.
  private history(usage: Usage): Observable<ViewState> {
    const loaded = (page: 'ready' | 'loading' | 'error'): ViewState => ({
      status: 'loaded',
      usage,
      page,
    });
    return this.more.pipe(
      exhaustMap(() => {
        const { summary, history } = usage;
        if (!history.next_token) return EMPTY;
        return this.usageService.getEvents(summary.developer_id, history.next_token).pipe(
          map((next) => {
            usage = { summary, history: { ...next, items: [...history.items, ...next.items] } };
            return loaded('ready');
          }),
          catchError(() => of(loaded('error'))),
          startWith(loaded('loading')),
        );
      }),
      startWith(loaded('ready')),
    );
  }
}

function toErrorState(status: number, developerId: string): ViewState {
  if (status === 404) return { status: 'not-found', developerId };
  const message =
    status === 400
      ? 'Confira o identificador e o mês informados.'
      : 'Não foi possível consultar o consumo. Tente novamente.';
  return { status: 'error', message };
}
