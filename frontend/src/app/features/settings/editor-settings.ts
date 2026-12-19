import { Component, inject } from '@angular/core';
import { DEFAULT_EDITOR_PREFERENCES, EditorPreferencesStore } from '@core/settings/editor-preferences-store';
import { NumberField } from './number-field';

/** Font size, wrapping, line numbers, tab size and brackets of the editors. */
@Component({
  selector: 'app-editor-settings',
  imports: [NumberField],
  template: `
    <section>
      <h3 class="card-title">Editors</h3>
      <div class="card">
        <div class="row">
          <span class="row-text"><span class="row-label">Editor font size</span></span>
          <app-number-field [value]="preferences().fontSize" [minimum]="9" [maximum]="24" unit="px" label="Editor font size" (changed)="store.change({ fontSize: $event })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Wrap long lines</span><span class="row-hint">In bodies and scripts; a response has its own switch</span></span>
          <input type="checkbox" class="switch" [checked]="preferences().wrap" (change)="store.change({ wrap: $any($event.target).checked })" />
        </label>
        <label class="row">
          <span class="row-text"><span class="row-label">Line numbers</span></span>
          <input type="checkbox" class="switch" [checked]="preferences().lineNumbers" (change)="store.change({ lineNumbers: $any($event.target).checked })" />
        </label>
        <div class="row">
          <span class="row-text"><span class="row-label">Tab size</span><span class="row-hint">Also the indent of "Format"</span></span>
          <app-number-field [value]="preferences().tabSize" [minimum]="1" [maximum]="8" unit="spaces" label="Tab size" (changed)="store.change({ tabSize: $event })" />
        </div>
        <label class="row">
          <span class="row-text"><span class="row-label">Close brackets automatically</span></span>
          <input type="checkbox" class="switch" [checked]="preferences().closeBrackets" (change)="store.change({ closeBrackets: $any($event.target).checked })" />
        </label>
      </div>
    </section>
    <button type="button" class="button" (click)="store.preferences.set(defaults)">Reset</button>
  `,
  styleUrls: ['./settings-section.css', './settings-card.css'],
})
export class EditorSettings {
  protected readonly store = inject(EditorPreferencesStore);
  protected readonly preferences = this.store.preferences;
  protected readonly defaults = { ...DEFAULT_EDITOR_PREFERENCES };
}
