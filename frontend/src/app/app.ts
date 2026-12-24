import { HttpErrorResponse } from '@angular/common/http';
import { Component, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { catchError, map, Observable, of, startWith, Subject, switchMap } from 'rxjs';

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
  | { status: 'loaded'; usage: Usage }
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
      map((usage): ViewState => ({ status: 'loaded', usage })),
      catchError((error: HttpErrorResponse) => of(toErrorState(error, query.developerId))),
      startWith<ViewState>({ status: 'loading' }),
    );
  }
}

function toErrorState(error: HttpErrorResponse, developerId: string): ViewState {
  if (error.status === 404) {
    return { status: 'not-found', developerId };
  }
  if (error.status === 400) {
    return { status: 'error', message: 'Confira o identificador e o mês informados.' };
  }
  return { status: 'error', message: 'Não foi possível consultar o consumo. Tente novamente.' };
}
