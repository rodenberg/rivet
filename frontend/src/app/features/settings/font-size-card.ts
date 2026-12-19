import { Component, inject } from '@angular/core';
import { FontSizeStore } from '@core/theme/font-size-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { IconButton } from '@shared/icon-button';

/** Makes the texts of the interface larger or smaller. */
@Component({
  selector: 'app-font-size-card',
  imports: [TranslatePipe, IconButton],
  template: `
    <div class="card">
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Font size' | t }}</span>
          <span class="row-hint">{{ 'For every text of the interface' | t }}</span>
        </span>
        <span class="control">
          @if (!fontSize.isDefault()) {
            <button type="button" class="button small ghost" (click)="fontSize.reset()">
              {{ 'Reset' | t }}
            </button>
          }
          <app-icon-button
            icon="minus"
            label="Decrease the font size"
            [disabled]="fontSize.smallest()"
            (pressed)="fontSize.decrease()"
          />
          <output>{{ fontSize.size() }}</output>
          <app-icon-button
            icon="plus"
            label="Increase the font size"
            [disabled]="fontSize.largest()"
            (pressed)="fontSize.increase()"
          />
        </span>
      </div>
    </div>
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host {
      display: block;
    }
    .control {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }
    output {
      min-width: 2ch;
      text-align: center;
      font-variant-numeric: tabular-nums;
    }
  `,
})
export class FontSizeCard {
  protected readonly fontSize = inject(FontSizeStore);
}
