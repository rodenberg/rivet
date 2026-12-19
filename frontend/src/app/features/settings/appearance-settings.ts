import { Component, inject } from '@angular/core';
import type { AppearancePreference } from '@core/theme/theme-definition';
import { ThemeStore } from '@core/theme/theme-store';
import { PanelsStore, type ResponseLayout } from '@core/workspace/panels-store';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';
import { FontSettings } from './font-settings';
import { FontSizeCard } from './font-size-card';
import { MotionCard } from './motion-card';
import { ThemePicker } from './theme-picker';

/** Light, dark or the appearance of the system. */
export const APPEARANCE_OPTIONS: SegmentOption<AppearancePreference>[] = [
  { value: 'system', label: 'System', icon: 'monitor' },
  { value: 'light', label: 'Light', icon: 'sun' },
  { value: 'dark', label: 'Dark', icon: 'moon' },
];

/** Appearance, font size, motion, themes and fonts. */
@Component({
  selector: 'app-appearance-settings',
  imports: [SegmentedControl, FontSizeCard, MotionCard, ThemePicker, FontSettings],
  template: `
    <app-segmented-control
      [options]="options"
      [value]="themeStore.preference()"
      (valueChange)="themeStore.setPreference($event)"
    />
    <section>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Response layout</span><span class="row-hint">The response beside the request, or below it</span></span>
          <app-segmented-control [options]="layouts" [value]="panels.layout()" (valueChange)="setLayout($event)" />
        </div>
      </div>
    </section>
    <app-font-size-card />
    <app-motion-card />
    <app-theme-picker />
    <app-font-settings />
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class AppearanceSettings {
  protected readonly themeStore = inject(ThemeStore);
  protected readonly panels = inject(PanelsStore);
  protected readonly options = APPEARANCE_OPTIONS;
  protected readonly layouts: SegmentOption<ResponseLayout>[] = [
    { value: 'side', label: 'Beside', icon: 'columns' },
    { value: 'stacked', label: 'Below', icon: 'rows' },
  ];

  protected setLayout(layout: ResponseLayout): void {
    if (this.panels.layout() !== layout) this.panels.toggleLayout();
  }
}
