import { Injectable, signal } from '@angular/core';
import { readFailure } from '@core/runtime/failure';

const TOAST_DURATION_MILLISECONDS = 5000;
/** A toast with an action stays longer, to leave time to use it. */
const ACTION_TOAST_DURATION_MILLISECONDS = 10000;

/** A button of a toast, such as "Show". */
export interface ToastAction {
  label: string;
  run: () => void;
}

/** What a toast tells under its message, such as an alert and its causes. */
export interface ToastDetails {
  summary?: string;
  rows: { label: string; value: string }[];
}

/** A short message shown at the bottom of the window. */
export interface Toast {
  identifier: number;
  message: string;
  tone: 'information' | 'success' | 'warning' | 'error';
  action?: ToastAction;
  details?: ToastDetails;
}

/** Shows short messages that disappear on their own. */
@Injectable({ providedIn: 'root' })
export class ToastStore {
  readonly toasts = signal<Toast[]>([]);
  private nextIdentifier = 1;

  /** Shows a message; a duration given keeps it that long, such as for an undo. */
  show(
    message: string,
    tone: Toast['tone'] = 'information',
    action?: ToastAction,
    durationMilliseconds?: number,
    details?: ToastDetails,
  ): void {
    const toast: Toast = {
      identifier: this.nextIdentifier++,
      message,
      tone,
      action,
      details,
    };
    this.toasts.update((toasts) => [...toasts, toast]);
    const duration =
      durationMilliseconds ??
      (action ? ACTION_TOAST_DURATION_MILLISECONDS : TOAST_DURATION_MILLISECONDS);
    setTimeout(() => this.dismiss(toast.identifier), duration);
  }

  /** Shows the readable message of a failed backend call. */
  showFailure(error: unknown): void {
    this.show(readFailure(error).message, 'error');
  }

  dismiss(identifier: number): void {
    this.toasts.update((toasts) => toasts.filter((toast) => toast.identifier !== identifier));
  }
}
