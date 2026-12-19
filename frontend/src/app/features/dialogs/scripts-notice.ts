import { Component, computed, inject, signal } from '@angular/core';
import { Service as Collections } from '@backend/features/collections';
import { CollectionsStore } from '@core/collections/collections-store';
import { DialogFrame } from '@shared/dialog-frame';
import { Icon } from '@shared/icon';

/**
 * The first time a collection with scripts is opened: says that its scripts
 * run on send, and offers to open it without running them.
 */
@Component({
  selector: 'app-scripts-notice',
  imports: [DialogFrame, Icon],
  template: `
    @if (collection(); as collection) {
      <app-dialog-frame title="This collection contains scripts" (closed)="answer(collection.identifier, false)">
        <p class="message">
          <app-icon name="code" [size]="18" />
          <span><strong>{{ collection.name }}</strong> contains scripts. They run when you send a request, and can read your variables and send other requests.</span>
        </p>
        <p class="muted">You can change this later in the collection settings.</p>
        <div dialog-footer>
          <button class="button" type="button" (click)="answer(collection.identifier, false)">Open without running scripts</button>
          <button class="button primary" type="button" data-save (click)="answer(collection.identifier, true)">Open</button>
        </div>
      </app-dialog-frame>
    }
  `,
  styles: `
    .message {
      display: flex;
      gap: var(--space-4);
      align-items: flex-start;
    }
  `,
})
export class ScriptsNotice {
  private readonly collections = inject(CollectionsStore);
  private readonly answered = signal<string[]>([]);
  protected readonly collection = computed(() =>
    this.collections.collections().find((summary) => summary.hasScripts && summary.scriptsAllowed === null && !summary.missing && !this.answered().includes(summary.identifier)),
  );

  protected async answer(identifier: string, allowed: boolean): Promise<void> {
    this.answered.update((list) => [...list, identifier]);
    await Collections.SetScriptsAllowed(identifier, allowed);
    await this.collections.load();
  }
}
