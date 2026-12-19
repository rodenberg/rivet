import { afterRenderEffect, Component, computed, type ElementRef, inject, signal, viewChild } from '@angular/core';
import { PanelsStore, type PaletteScope } from '@core/workspace/panels-store';
import { Autofocus } from '@shared/autofocus';
import { filterEntries, neighbourScope, PALETTE_SCOPES, readPrefix, type PaletteEntry } from './palette-entries';
import { PaletteResult } from './palette-result';
import { PaletteSources } from './palette-sources';

const RESULT_LIMIT = 200;

/**
 * Opens a request, a collection, an environment or runs any command by
 * typing a few words. `>` limits to commands, `@` to environments and `#`
 * to collections.
 */
@Component({
  selector: 'app-command-palette',
  imports: [PaletteResult, Autofocus],
  host: { '(document:keydown.escape)': 'close()' },
  template: `
    <div class="backdrop" (click)="close()"></div>
    <section class="palette" role="dialog" aria-label="Command palette">
      <input
        class="query"
        autofocus
        autocomplete="off"
        spellcheck="false"
        role="combobox"
        aria-expanded="true"
        placeholder="Search requests, collections and commands"
        [value]="query()"
        (input)="search($any($event.target).value)"
        (keydown.arrowdown)="move(1, $event)"
        (keydown.arrowup)="move(-1, $event)"
        (keydown.tab)="switchScope(1, $event)"
        (keydown.shift.tab)="switchScope(-1, $event)"
        (keydown.enter)="choose($event)"
      />
      <div class="tabs" role="tablist">
        @for (entry of scopes; track entry.scope) {
          <button type="button" role="tab" [attr.aria-selected]="scope() === entry.scope" (mousedown)="$event.preventDefault()" (click)="selectScope(entry.scope)">
            {{ entry.label }}
            @if (counts(); as counts) {
              <span class="count" [class.none]="counts[entry.scope].length === 0">{{ counts[entry.scope].length }}</span>
            }
          </button>
        }
      </div>
      <div class="results" role="listbox" #resultList>
        @if (showingRecent()) {
          <p class="section">Recent</p>
        }
        @for (entry of results(); track entry.identifier; let index = $index) {
          <app-palette-result [entry]="entry" [active]="index === activeIndex()" (chosen)="chooseAt(index, false)" (hovered)="activeIndex.set(index)" />
        } @empty {
          <p class="empty">Nothing matches</p>
        }
      </div>
      <footer>
        <span><kbd>↑</kbd><kbd>↓</kbd> move</span>
        <span><kbd>↵</kbd> open</span>
        <span><kbd>⌘↵</kbd> send</span>
        <span><kbd>Tab</kbd> scope</span>
        <span><kbd>&gt;</kbd><kbd>&#64;</kbd><kbd>#</kbd> filter</span>
      </footer>
    </section>
  `,
  styleUrl: './command-palette.css',
})
export class CommandPalette {
  private readonly panels = inject(PanelsStore);
  private readonly sources = inject(PaletteSources);

  protected readonly scopes = PALETTE_SCOPES;
  protected readonly query = signal(this.panels.paletteQuery());
  private readonly chosenScope = signal<PaletteScope>(this.panels.paletteScope());
  protected readonly activeIndex = signal(0);

  private readonly parsed = computed(() => readPrefix(this.query()));
  /** A prefix wins over the chosen chip. */
  protected readonly scope = computed(() => this.parsed().scope ?? this.chosenScope());

  private readonly matchesByScope = computed(() => {
    const query = this.parsed().query;
    const byScope = this.sources.entries();
    const requests = filterEntries(byScope.requests, query);
    const collections = filterEntries(byScope.collections, query);
    const environments = filterEntries(byScope.environments, query);
    const commands = filterEntries(byScope.commands, query);
    return {
      requests,
      collections,
      environments,
      commands,
      all: query ? filterEntries([...byScope.requests, ...byScope.collections, ...byScope.environments, ...byScope.commands], query) : [...commands],
    };
  });

  /** With an empty query in All: the last picks first. */
  protected readonly showingRecent = computed(() => !this.query().trim() && this.scope() === 'all' && this.recentEntries().length > 0);
  private readonly recentEntries = computed(() => {
    const byScope = this.sources.entries();
    const everything = new Map<string, PaletteEntry>([...byScope.requests, ...byScope.collections, ...byScope.environments, ...byScope.commands].map((entry) => [entry.identifier, entry]));
    return this.sources
      .recent()
      .map((identifier) => everything.get(identifier))
      .filter((entry): entry is PaletteEntry => !!entry);
  });

  protected readonly results = computed(() => {
    const matches = this.matchesByScope()[this.scope()];
    if (this.showingRecent()) {
      const recent = this.recentEntries();
      const seen = new Set(recent.map((entry) => entry.identifier));
      return [...recent, ...matches.filter((entry) => !seen.has(entry.identifier))].slice(0, RESULT_LIMIT);
    }
    return matches.slice(0, RESULT_LIMIT);
  });

  /** Counts show once a query narrows the scopes, when they say where the matches are. */
  protected readonly counts = computed(() => (this.parsed().query.trim() ? this.matchesByScope() : undefined));

  private readonly resultList = viewChild.required<ElementRef<HTMLElement>>('resultList');

  constructor() {
    void this.sources.refresh();
    // WebKit leaves old lines painted when the list shrinks: repaint it.
    afterRenderEffect(() => {
      this.results();
      const list = this.resultList().nativeElement;
      list.style.display = 'none';
      void list.offsetHeight;
      list.style.display = '';
    });
  }

  protected search(query: string): void {
    this.query.set(query);
    this.activeIndex.set(0);
  }

  protected selectScope(scope: PaletteScope): void {
    if (this.parsed().scope) this.query.set(this.parsed().query);
    this.chosenScope.set(scope);
    this.activeIndex.set(0);
  }

  protected switchScope(offset: number, event: Event): void {
    event.preventDefault();
    this.selectScope(neighbourScope(this.scope(), offset));
  }

  protected move(offset: number, event: Event): void {
    event.preventDefault();
    const count = this.results().length;
    if (count > 0) this.activeIndex.set((this.activeIndex() + offset + count) % count);
  }

  protected choose(event: Event): void {
    const keyboard = event as KeyboardEvent;
    this.chooseAt(this.activeIndex(), keyboard.metaKey || keyboard.ctrlKey);
  }

  /** Runs an entry; an unavailable one stays, so its reason can be read. */
  protected chooseAt(index: number, alternative: boolean): void {
    const entry = this.results()[index];
    if (!entry || entry.unavailable) return;
    this.close();
    this.sources.remember(entry.identifier);
    (alternative && entry.runAlternative ? entry.runAlternative : entry.run)();
  }

  protected close(): void {
    this.panels.paletteOpen.set(false);
  }
}
