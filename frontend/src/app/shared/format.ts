/** How sizes are written: decimal as Finder (1 MB = 1,000,000 B) or binary. */
export type SizeUnits = 'decimal' | 'binary';

const DECIMAL_UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
const BINARY_UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
const DECIMAL_STEP = 1000;
const BINARY_STEP = 1024;
const ONE_DECIMAL_BELOW = 100;

/** Writes a size such as "4.2 KB" or "312 KB". */
export function formatSize(bytes: number, units: SizeUnits = 'decimal'): string {
  const step = units === 'binary' ? BINARY_STEP : DECIMAL_STEP;
  const names = units === 'binary' ? BINARY_UNITS : DECIMAL_UNITS;
  if (!Number.isFinite(bytes) || bytes < step) {
    return `${Math.max(0, Math.round(bytes || 0))} B`;
  }
  let value = bytes;
  let index = 0;
  while (value >= step && index < names.length - 1) {
    value /= step;
    index++;
  }
  const text = value < ONE_DECIMAL_BELOW ? value.toFixed(1) : Math.round(value).toString();
  return `${text} ${names[index]}`;
}

/** Writes a speed such as "5.1 MB/s". */
export function formatSpeed(bytesPerSecond: number, units: SizeUnits = 'decimal'): string {
  return `${formatSize(bytesPerSecond, units)}/s`;
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/**
 * Writes a date as the panes do: "Today 09:12", "Dec 16 18:04", and the year
 * for older files.
 */
export function formatDate(value: string | Date | undefined, now: Date = new Date()): string {
  if (!value) {
    return '--';
  }
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime()) || date.getFullYear() <= 1) {
    return '--';
  }
  const time = `${pad(date.getHours())}:${pad(date.getMinutes())}`;
  if (sameDay(date, now)) {
    return `Today ${time}`;
  }
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  if (sameDay(date, yesterday)) {
    return `Yesterday ${time}`;
  }
  const monthDay = `${MONTHS[date.getMonth()]} ${pad(date.getDate())}`;
  if (date.getFullYear() === now.getFullYear()) {
    return `${monthDay} ${time}`;
  }
  return `${monthDay} ${date.getFullYear()}`;
}

/** Writes a remaining time such as "0:07", "12:04" or "1:02:03". */
export function formatDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) {
    return '--';
  }
  const total = Math.round(seconds);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const rest = total % 60;
  return hours > 0 ? `${hours}:${pad(minutes)}:${pad(rest)}` : `${minutes}:${pad(rest)}`;
}

/** Writes how long ago something started, such as "14 min" or "2 h". */
export function formatElapsed(since: string | undefined, now: Date = new Date()): string {
  if (!since) {
    return '';
  }
  const started = new Date(since);
  if (Number.isNaN(started.getTime()) || started.getFullYear() <= 1) {
    return '';
  }
  const minutes = Math.max(0, Math.floor((now.getTime() - started.getTime()) / 60000));
  if (minutes < 1) {
    return 'just now';
  }
  if (minutes < 60) {
    return `${minutes} min`;
  }
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? `${hours} h` : `${Math.floor(hours / 24)} d`;
}

/** Reports whether a Go time is set (the zero time comes as year 1). */
export function isSetTime(value: string | undefined): boolean {
  if (!value) {
    return false;
  }
  const date = new Date(value);
  return !Number.isNaN(date.getTime()) && date.getFullYear() > 1;
}

function pad(value: number): string {
  return value.toString().padStart(2, '0');
}

function sameDay(first: Date, second: Date): boolean {
  return (
    first.getFullYear() === second.getFullYear() &&
    first.getMonth() === second.getMonth() &&
    first.getDate() === second.getDate()
  );
}
