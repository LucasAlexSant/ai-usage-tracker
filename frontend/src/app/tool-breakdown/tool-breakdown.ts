import { CurrencyPipe, DecimalPipe } from '@angular/common';
import { Component, input } from '@angular/core';

import { Summary, TOOLS } from '../usage.models';

@Component({
  selector: 'app-tool-breakdown',
  imports: [CurrencyPipe, DecimalPipe],
  templateUrl: './tool-breakdown.html',
})
export class ToolBreakdown {
  readonly byTool = input.required<Summary['by_tool']>();

  protected readonly tools = TOOLS;
}
