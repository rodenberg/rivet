import { Injectable, signal } from '@angular/core';
import type { IconName } from '@shared/icon';
import { matchesShortcut } from './shortcut-format';

const OVERRIDES_STORAGE_KEY = 'rivet.shortcuts';

/** An action the user can run from the palette or a shortcut. */
export interface Command {
  identifier: string;
  title: string;
  group: string;
  icon?: IconName;
  shortcut?: string;
  /** Greyed in the palette, and its shortcut off, while it returns false. */
  available?: () => boolean;
  /** Why the command is unavailable, shown greyed in the palette. */
  reason?: () => string | undefined;
  run: () => void;
}

/**
 * Holds every command and runs the one whose shortcut is pressed. Features
 * register their commands; shortcuts can be overridden on this computer.
 */
@Injectable({ providedIn: 'root' })
export class CommandRegistry {
  readonly commands = signal<Command[]>([]);
  private readonly overrides: Record<string, string> = readOverrides();
  private readonly defaults = new Map<string, string | undefined>();

  constructor() {
    document.addEventListener('keydown', (event) => this.handleKey(event), {
      capture: true,
    });
  }

  /** Registers commands and returns the function that removes them. */
  register(...commands: Command[]): () => void {
    commands.forEach((command) => this.defaults.set(command.identifier, command.shortcut));
    const withOverrides = commands.map((command) => ({
      ...command,
      shortcut: this.overrides[command.identifier] ?? command.shortcut,
    }));
    this.commands.update((current) => [
      ...current.filter(
        (existing) => !withOverrides.some((command) => command.identifier === existing.identifier),
      ),
      ...withOverrides,
    ]);
    const identifiers = new Set(withOverrides.map((command) => command.identifier));
    return () =>
      this.commands.update((current) =>
        current.filter((command) => !identifiers.has(command.identifier)),
      );
  }

  /** Commands available now, for the palette. */
  available(): Command[] {
    return this.commands().filter((command) => command.available?.() ?? true);
  }

  /**
   * Every command with whether it can run now and why not, for the palette,
   * which shows the unavailable ones greyed so people learn they exist.
   */
  withAvailability(): {
    command: Command;
    available: boolean;
    reason?: string;
  }[] {
    return this.commands().map((command) => {
      const available = command.available?.() ?? true;
      return {
        command,
        available,
        reason: available ? undefined : command.reason?.(),
      };
    });
  }

  run(identifier: string): void {
    this.available()
      .find((command) => command.identifier === identifier)
      ?.run();
  }

  /** The shortcut a command comes with, before any change on this computer. */
  defaultShortcut(identifier: string): string | undefined {
    return this.defaults.get(identifier);
  }

  /**
   * Changes the shortcut of a command on this computer: an empty text turns
   * it off, undefined brings its default back.
   */
  changeShortcut(identifier: string, shortcut: string | undefined): void {
    if (shortcut === undefined) {
      delete this.overrides[identifier];
    } else {
      this.overrides[identifier] = shortcut;
    }
    localStorage.setItem(OVERRIDES_STORAGE_KEY, JSON.stringify(this.overrides));
    const effectiveShortcut = shortcut ?? this.defaults.get(identifier);
    this.commands.update((current) =>
      current.map((command) =>
        command.identifier === identifier ? { ...command, shortcut: effectiveShortcut } : command,
      ),
    );
  }

  private handleKey(event: KeyboardEvent): void {
    const command = this.available().find(
      (candidate) => candidate.shortcut && matchesShortcut(event, candidate.shortcut),
    );
    if (!command) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    command.run();
  }
}

function readOverrides(): Record<string, string> {
  try {
    return JSON.parse(localStorage.getItem(OVERRIDES_STORAGE_KEY) ?? '{}') as Record<
      string,
      string
    >;
  } catch {
    return {};
  }
}
