import { Component, input, output, signal } from '@angular/core';
import { Icon } from '@shared/icon';

/** A list of text values as chips, with a field to add one. */
@Component({
  selector: 'app-list-field',
  imports: [Icon],
  template: `
    <div class="chips">
      @for (value of values(); track value) {
        <span class="chip" [class.mono]="monospace()"
          >{{ value
          }}<button type="button" [title]="'Remove ' + value" (click)="remove(value)">
            <app-icon name="close" [size]="10" /></button
        ></span>
      }
      <span class="add">
        <input
          [placeholder]="placeholder()"
          [value]="text()"
          (input)="text.set($any($event.target).value)"
          (keydown.enter)="add()"
          [attr.aria-label]="placeholder()"
        />
        <button type="button" [disabled]="!text().trim()" (click)="add()">
          <app-icon name="plus" [size]="11" />
        </button>
      </span>
    </div>
  `,
  styles: `
    .chips {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-2);
    }
    .chip button,
    .add button {
      display: inline-flex;
      padding: 0;
      border: none;
      background: none;
      color: inherit;
      opacity: 0.6;
      cursor: pointer;
    }
    .mono {
      font-family: var(--font-mono);
      font-size: var(--text-xs);
    }
    .add {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      height: 22px;
      padding: 0 var(--space-3);
      border: 1px dashed var(--color-border-strong);
      border-radius: 999px;
    }
    .add input {
      width: 140px;
      border: none;
      background: none;
      color: var(--color-text);
      outline: none;
      font-size: var(--text-sm);
    }
  `,
})
export class ListField {
  readonly values = input<string[]>([]);
  readonly placeholder = input('Add');
  readonly monospace = input(false);
  readonly changed = output<string[]>();
  protected readonly text = signal('');

  protected add(): void {
    const value = this.text().trim();
    if (value && !this.values().includes(value)) {
      this.changed.emit([...this.values(), value]);
    }
    this.text.set('');
  }

  protected remove(value: string): void {
    this.changed.emit(this.values().filter((each) => each !== value));
  }
}
