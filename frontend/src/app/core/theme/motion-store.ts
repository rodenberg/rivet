import { DestroyRef, inject, Injectable, signal } from '@angular/core';

const STORAGE_KEY = 'rivet.motion';
const MOTION_ATTRIBUTE = 'data-motion';
const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';

/** Animations as the user wants them: as the system says, always, or never. */
export type MotionPreference = 'system' | 'on' | 'off';

/** What the interface does: animate, or land everything at once. */
export type Motion = 'full' | 'reduced';

/** The motion of the interface, from the preference and the setting of the system. */
export function motionOf(preference: MotionPreference, systemReduces: boolean): Motion {
  if (preference === 'system') {
    return systemReduces ? 'reduced' : 'full';
  }
  return preference === 'on' ? 'full' : 'reduced';
}

/**
 * Turns the animations of the interface on or off, through an attribute of
 * the document that the motion styles read. Following the system, it changes
 * as soon as the system setting does. The choice stays on this computer.
 */
@Injectable({ providedIn: 'root' })
export class MotionStore {
  readonly preference = signal<MotionPreference>(readPreference());
  /** Whether the system asks for less motion. */
  readonly systemReduces = signal(false);

  constructor() {
    const query = typeof matchMedia === 'function' ? matchMedia(REDUCED_MOTION_QUERY) : undefined;
    if (query) {
      this.systemReduces.set(query.matches);
      const changed = (event: MediaQueryListEvent) => {
        this.systemReduces.set(event.matches);
        this.apply();
      };
      query.addEventListener('change', changed);
      inject(DestroyRef).onDestroy(() => query.removeEventListener('change', changed));
    }
    this.apply();
  }

  setPreference(preference: MotionPreference): void {
    this.preference.set(preference);
    this.apply();
    try {
      localStorage.setItem(STORAGE_KEY, preference);
    } catch {
      // The choice still applies to this session.
    }
  }

  private apply(): void {
    document.documentElement.setAttribute(
      MOTION_ATTRIBUTE,
      motionOf(this.preference(), this.systemReduces()),
    );
  }
}

function readPreference(): MotionPreference {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    return stored === 'on' || stored === 'off' ? stored : 'system';
  } catch {
    return 'system';
  }
}
