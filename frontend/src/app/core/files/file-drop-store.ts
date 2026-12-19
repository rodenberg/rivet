import { Injectable } from '@angular/core';
import type { FilesDroppedEvent } from '@backend/domain';
import { onRuntimeEvent } from '@core/runtime/runtime-events';

/** The area that takes what no other area does: the whole window. */
export const WINDOW_DROP_TARGET = 'window';

/** Takes the full paths of the files and folders dropped on an area. */
export type DropHandler = (paths: string[]) => void;

/**
 * Hands files and folders dropped from the Finder to the area they were
 * dropped on. The native window gives their full paths, which a web page
 * never sees.
 */
@Injectable({ providedIn: 'root' })
export class FileDropStore {
  private readonly handlers = new Map<string, DropHandler>();

  constructor() {
    onRuntimeEvent<FilesDroppedEvent>('files:dropped', (event) => this.drop(event.target, event.paths ?? []));
  }

  /** Registers an area and returns the function that removes it. */
  register(target: string, handler: DropHandler): () => void {
    this.handlers.set(target, handler);
    return () => {
      // A newer area with the same name keeps its handler.
      if (this.handlers.get(target) === handler) this.handlers.delete(target);
    };
  }

  drop(target: string, paths: string[]): void {
    if (!paths.length) return;
    (this.handlers.get(target) ?? this.handlers.get(WINDOW_DROP_TARGET))?.(paths);
  }
}
