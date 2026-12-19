import { Component, input, linkedSignal, output, signal } from '@angular/core';
import type { PlanItem } from '@backend/features/runner';
import { MethodBadge } from '@shared/method-badge';
import { Icon } from '@shared/icon';

/** The requests of a run, to skip some or change the order. */
@Component({
  selector: 'app-runner-order',
  imports: [MethodBadge, Icon],
  template: `
    <div class="head">
      <strong>Reorder the run</strong>
      <span class="muted">Drag to change the order. Unchecked requests are skipped.</span>
      <span class="spacer"></span>
      <button class="button small" type="button" (click)="saved.emit(items())">Save for this folder</button>
      <button class="button primary small" type="button" (click)="closed.emit()">Done</button>
    </div>
    @for (item of items(); track item.relativePath; let index = $index) {
      <div class="row" draggable="true" [class.target]="target() === index" (dragstart)="dragged.set(index)" (dragover)="over($event, index)" (drop)="drop(index)" (dragend)="dragged.set(-1)">
        <app-icon name="grip" [size]="14" />
        <input type="checkbox" [checked]="item.enabled" [disabled]="!!item.skipReason" (change)="toggle(index, $any($event.target).checked)" />
        <app-method-badge [method]="item.method" [type]="item.type" [width]="44" />
        <span class="name">{{ item.name }}</span>
        <span class="muted path">{{ item.skipReason || item.relativePath }}</span>
      </div>
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      padding: var(--space-6);
    }
    .head {
      display: flex;
      align-items: center;
      gap: var(--space-5);
      margin-bottom: var(--space-5);
    }
    .row {
      display: flex;
      align-items: center;
      gap: var(--space-4);
      height: 38px;
      padding: 0 var(--space-4);
      border-bottom: 1px solid var(--color-border);
      cursor: grab;
    }
    .row.target {
      box-shadow: inset 0 2px 0 var(--color-accent);
    }
    .name {
      flex: 1;
      color: var(--color-text-strong);
    }
    .path {
      font-size: var(--text-xs);
    }
  `,
})
export class RunnerOrder {
  readonly plan = input.required<PlanItem[]>();
  readonly planChange = output<PlanItem[]>();
  readonly saved = output<PlanItem[]>();
  readonly closed = output<void>();
  protected readonly items = linkedSignal(() => this.plan());
  protected readonly dragged = signal(-1);
  protected readonly target = signal(-1);

  protected toggle(index: number, enabled: boolean): void {
    this.items.update((items) => items.map((item, position) => (position === index ? { ...item, enabled } : item)));
    this.planChange.emit(this.items());
  }

  protected over(event: DragEvent, index: number): void {
    if (this.dragged() < 0) return;
    event.preventDefault();
    this.target.set(index);
  }

  protected drop(index: number): void {
    const from = this.dragged();
    this.dragged.set(-1);
    this.target.set(-1);
    if (from < 0 || from === index) return;
    this.items.update((items) => {
      const copy = [...items];
      const [moved] = copy.splice(from, 1);
      copy.splice(index, 0, moved);
      return copy;
    });
    this.planChange.emit(this.items());
  }
}
