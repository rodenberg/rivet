import { DestroyRef, Directive, OnInit, inject, input, output } from '@angular/core';
import { FileDropStore } from '@core/files/file-drop-store';

/**
 * Makes an element take files and folders dropped from the Finder. The value
 * names the area; the desktop runtime adds the class
 * `file-drop-target-active` while files are held over it.
 */
@Directive({
  selector: '[appFileDrop]',
  host: { '[attr.data-file-drop-target]': 'appFileDrop()' },
})
export class FileDrop implements OnInit {
  readonly appFileDrop = input.required<string>();
  /** The full paths of what was dropped. */
  readonly filesDropped = output<string[]>();
  private readonly store = inject(FileDropStore);
  private readonly destroyRef = inject(DestroyRef);

  ngOnInit(): void {
    this.destroyRef.onDestroy(this.store.register(this.appFileDrop(), (paths) => this.filesDropped.emit(paths)));
  }
}
