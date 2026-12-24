import { CurrencyPipe, DatePipe } from '@angular/common';
import { Component, input } from '@angular/core';

import { Summary } from '../usage.models';

@Component({
  selector: 'app-summary-cards',
  imports: [CurrencyPipe, DatePipe],
  templateUrl: './summary-cards.html',
  styleUrl: './summary-cards.css',
})
export class SummaryCards {
  readonly summary = input.required<Summary>();
}
