import { inject, signal } from '@angular/core';
import { ToastStore } from '@core/notifications/toast-store';

/** How long typing settles before a change is saved. */
const SAVE_DELAY_MILLISECONDS = 500;

/**
 * Settings edited in place and saved shortly after each change, with no Save
 * button. A refused value shows its reason and the stored settings return.
 */
export class SettingsDraft<Values extends object> {
  readonly saving = signal(false);
  readonly saved = signal(false);
  private readonly toasts = inject(ToastStore);
  private timer: ReturnType<typeof setTimeout> | undefined;
  readonly values;

  constructor(
    private readonly fixture: Values,
    private readonly read: () => Promise<Values>,
    private readonly write: (values: Values) => Promise<Values>,
  ) {
    this.values = signal<Values>(fixture);
    void this.load();
  }

  async load(): Promise<void> {
    this.values.set(await this.read());
  }

  change(partial: Partial<Values>): void {
    this.values.update((values) => ({ ...values, ...partial }));
    this.saved.set(false);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.save(), SAVE_DELAY_MILLISECONDS);
  }

  /** Replaces every value, as Reset does. */
  replace(values: Values): void {
    this.values.set(values);
    clearTimeout(this.timer);
    void this.save();
  }

  private async save(): Promise<void> {
    this.saving.set(true);
    try {
      this.values.set(await this.write(this.values()));
      this.saved.set(true);
    } catch (error) {
      this.toasts.showFailure(error);
      await this.load();
    } finally {
      this.saving.set(false);
    }
  }
}
