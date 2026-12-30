import { Component, ElementRef, inject, output, viewChild } from '@angular/core';
import { NonNullableFormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';

import { UsageQuery } from '../usage.models';

@Component({
  selector: 'app-search-form',
  imports: [ReactiveFormsModule],
  templateUrl: './search-form.html',
  styleUrl: './search-form.css',
})
export class SearchForm {
  readonly search = output<UsageQuery>();
  private readonly developer = viewChild.required<ElementRef<HTMLInputElement>>('developer');
  private readonly month = viewChild.required<ElementRef<HTMLInputElement>>('month');

  protected readonly form = inject(NonNullableFormBuilder).group({
    developerId: ['', [Validators.required, Validators.pattern(/\S/)]],
    // O pattern vale para navegadores que mostram type="month" como texto livre.
    month: [
      currentMonthUtc(),
      [Validators.required, Validators.pattern(/^\d{4}-(0[1-9]|1[0-2])$/)],
    ],
  });

  protected submit(): void {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      const field = this.form.controls.developerId.invalid ? this.developer() : this.month();
      field.nativeElement.focus();
      return;
    }
    const { developerId, month } = this.form.getRawValue();
    this.search.emit({ developerId: developerId.trim(), month });
  }
}

/** A API separa os meses em UTC, então o mês inicial da tela segue a mesma regra. */
function currentMonthUtc(): string {
  return new Date().toISOString().slice(0, 7);
}
