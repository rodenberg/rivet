import { Clipboard } from '@wailsio/runtime';
import { inDesktopHost } from '@core/runtime/desktop-host';

/** Copies a text, through the desktop runtime when the page API refuses. */
export async function copyText(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    if (inDesktopHost()) {
      await Clipboard.SetText(text);
    }
  }
}
