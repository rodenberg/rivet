import { Component, computed, inject } from '@angular/core';
import { FONT_CHOICES, FontStore, type FontRole } from '@core/theme/font-store';
import { I18nStore } from '@shared/i18n/i18n-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SelectMenu, type SelectMenuOption } from '@shared/select-menu';

/** The rows of the card, one for each font. */
const FONT_ROWS: { role: FontRole; label: string; hint: string }[] = [
  {
    role: 'sans',
    label: 'Interface font',
    hint: 'Used for the text of the interface.',
  },
  {
    role: 'mono',
    label: 'Monospace font',
    hint: 'Used for paths, permissions and the log.',
  },
];

/** The fonts of the interface and of the code, among a few common ones. */
@Component({
  selector: 'app-font-settings',
  imports: [SelectMenu, TranslatePipe],
  template: `
    <h3 class="card-title">{{ 'Fonts' | t }}</h3>
    <div class="card">
      @for (row of rows; track row.role) {
        <div class="row">
          <span class="row-text">
            <span class="row-label">{{ row.label | t }}</span>
            <span class="row-hint">{{ row.hint | t }}</span>
          </span>
          <app-select-menu
            [label]="row.label | t"
            [options]="options()[row.role]"
            [value]="fontStore.fonts()[row.role]"
            (valueChange)="fontStore.choose(row.role, $event)"
          />
        </div>
      }
    </div>
  `,
  styleUrl: './settings-card.css',
})
export class FontSettings {
  protected readonly fontStore = inject(FontStore);
  private readonly i18n = inject(I18nStore);
  protected readonly rows = FONT_ROWS;
  protected readonly options = computed(() => ({
    sans: this.choicesOf('sans'),
    mono: this.choicesOf('mono'),
  }));

  private choicesOf(role: FontRole): SelectMenuOption<string>[] {
    const defaultLabel = this.i18n.t('Default');
    return FONT_CHOICES[role].map((font) => ({
      value: font,
      label: font || defaultLabel,
    }));
  }
}
