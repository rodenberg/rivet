import { computed, Injectable, signal } from '@angular/core';

const STORAGE_KEY = 'rivet.font-size';
const SCALE_PROPERTY = '--font-scale';

/** The size of the body text in pixels, which the terminals share. */
export const DEFAULT_FONT_SIZE = 13;
const MINIMUM_FONT_SIZE = 11;
/** Above it, the two lines of a commit no longer fit in a row of the git graph. */
const MAXIMUM_FONT_SIZE = 16;

/**
 * The font size the user chose. The text sizes of the design tokens follow it
 * through a scale on the document; the terminals read it. The choice stays on
 * this computer.
 */
@Injectable({ providedIn: 'root' })
export class FontSizeStore {
  readonly size = signal(readSize());
  readonly smallest = computed(() => this.size() <= MINIMUM_FONT_SIZE);
  readonly largest = computed(() => this.size() >= MAXIMUM_FONT_SIZE);
  readonly isDefault = computed(() => this.size() === DEFAULT_FONT_SIZE);

  constructor() {
    applyScale(this.size());
  }

  increase(): void {
    this.change(this.size() + 1);
  }

  decrease(): void {
    this.change(this.size() - 1);
  }

  reset(): void {
    this.change(DEFAULT_FONT_SIZE);
  }

  private change(requested: number): void {
    const size = withinLimits(requested);
    this.size.set(size);
    applyScale(size);
    try {
      localStorage.setItem(STORAGE_KEY, String(size));
    } catch {
      // The choice still applies to this session.
    }
  }
}

function applyScale(size: number): void {
  document.documentElement.style.setProperty(SCALE_PROPERTY, String(size / DEFAULT_FONT_SIZE));
}

function withinLimits(size: number): number {
  return Math.min(Math.max(size, MINIMUM_FONT_SIZE), MAXIMUM_FONT_SIZE);
}

function readSize(): number {
  try {
    const stored = Number.parseInt(localStorage.getItem(STORAGE_KEY) ?? '', 10);
    return Number.isNaN(stored) ? DEFAULT_FONT_SIZE : withinLimits(stored);
  } catch {
    return DEFAULT_FONT_SIZE;
  }
}
