import { CurrencyPipe, DatePipe, DecimalPipe } from '@angular/common';
import { Component, input } from '@angular/core';

import { TOOLS, UsageEvent } from '../usage.models';

const toolById = new Map(TOOLS.map((tool) => [tool.id, tool]));

@Component({
  selector: 'app-event-list',
  imports: [CurrencyPipe, DatePipe, DecimalPipe],
  templateUrl: './event-list.html',
})
export class EventList {
  readonly events = input.required<UsageEvent[]>();

  protected readonly toolById = toolById;
}
