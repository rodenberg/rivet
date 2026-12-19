import { Component, inject } from '@angular/core';
import { MotionStore, type MotionPreference } from '@core/theme/motion-store';
import { TranslatePipe } from '@shared/i18n/translate-pipe';
import { SegmentedControl, type SegmentOption } from '@shared/segmented-control';

const MOTION_OPTIONS: SegmentOption<MotionPreference>[] = [
  { value: 'system', label: 'System' },
  { value: 'on', label: 'On' },
  { value: 'off', label: 'Off' },
];

/** Turns the animations of the interface on or off. */
@Component({
  selector: 'app-motion-card',
  imports: [TranslatePipe, SegmentedControl],
  template: `
    <div class="card">
      <div class="row">
        <span class="row-text">
          <span class="row-label">{{ 'Animations' | t }}</span>
          <span class="row-hint">{{
            (motion.preference() === 'system'
              ? motion.systemReduces()
                ? 'The system asks for less motion: the interface holds still.'
                : 'Dialogs, menus and messages move in as they appear, unless the system asks for less motion.'
              : 'Dialogs, menus and messages move in as they appear, unless the system asks for less motion.'
            ) | t
          }}</span>
        </span>
        <app-segmented-control
          [options]="options"
          [value]="motion.preference()"
          (valueChange)="motion.setPreference($event)"
        />
      </div>
    </div>
  `,
  styleUrl: './settings-card.css',
  styles: `
    :host {
      display: block;
    }
  `,
})
export class MotionCard {
  protected readonly motion = inject(MotionStore);
  protected readonly options = MOTION_OPTIONS;
}
