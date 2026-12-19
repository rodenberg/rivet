import { Pipe, inject, type PipeTransform } from '@angular/core';
import { I18nStore } from './i18n-store';

/**
 * Translates a text of a template: {{ 'New task' | t }}. Not pure, so a
 * change of language shows at once.
 */
@Pipe({ name: 't', pure: false })
export class TranslatePipe implements PipeTransform {
  private readonly i18n = inject(I18nStore);

  transform(text: string | null | undefined, values?: Record<string, string | number>): string {
    return text ? this.i18n.t(text, values) : '';
  }
}
