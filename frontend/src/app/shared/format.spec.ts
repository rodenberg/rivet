import { describe, expect, it } from 'vitest';
import {
  formatDate,
  formatDuration,
  formatElapsed,
  formatSize,
  formatSpeed,
  isSetTime,
} from './format';

describe('formatSize', () => {
  it('writes decimal units as Finder does', () => {
    expect(formatSize(0)).toBe('0 B');
    expect(formatSize(96)).toBe('96 B');
    expect(formatSize(4_200)).toBe('4.2 KB');
    expect(formatSize(312_000)).toBe('312 KB');
    expect(formatSize(48_000_000)).toBe('48.0 MB');
    expect(formatSize(1_840_000_000)).toBe('1.8 GB');
  });

  it('writes binary units when asked', () => {
    expect(formatSize(1023, 'binary')).toBe('1023 B');
    expect(formatSize(1024, 'binary')).toBe('1.0 KiB');
    expect(formatSize(5 * 1024 * 1024, 'binary')).toBe('5.0 MiB');
  });

  it('treats nonsense as zero', () => {
    expect(formatSize(Number.NaN)).toBe('0 B');
    expect(formatSize(-5)).toBe('0 B');
  });
});

describe('formatSpeed', () => {
  it('adds per second', () => {
    expect(formatSpeed(5_100_000)).toBe('5.1 MB/s');
    expect(formatSpeed(0)).toBe('0 B/s');
  });
});

describe('formatDate', () => {
  const now = new Date(2026, 11, 18, 12, 0);

  it('writes today and yesterday with the time', () => {
    expect(formatDate(new Date(2026, 11, 18, 9, 12), now)).toBe('Today 09:12');
    expect(formatDate(new Date(2026, 11, 17, 18, 4), now)).toBe('Yesterday 18:04');
  });

  it('writes the month and day this year, the year before', () => {
    expect(formatDate(new Date(2026, 11, 16, 18, 4), now)).toBe('Dec 16 18:04');
    expect(formatDate(new Date(2025, 7, 30, 14, 20), now)).toBe('Aug 30 2025');
  });

  it('writes -- for the zero time and nothing', () => {
    expect(formatDate('0001-01-01T00:00:00Z', now)).toBe('--');
    expect(formatDate(undefined, now)).toBe('--');
    expect(formatDate('not a date', now)).toBe('--');
  });
});

describe('formatDuration', () => {
  it('writes minutes and seconds, then hours', () => {
    expect(formatDuration(7)).toBe('0:07');
    expect(formatDuration(724)).toBe('12:04');
    expect(formatDuration(3723)).toBe('1:02:03');
  });

  it('writes -- when unknown', () => {
    expect(formatDuration(Number.POSITIVE_INFINITY)).toBe('--');
    expect(formatDuration(-1)).toBe('--');
  });
});

describe('formatElapsed', () => {
  const now = new Date('2026-12-18T12:00:00Z');

  it('writes minutes, hours and days', () => {
    expect(formatElapsed('2026-12-18T11:59:30Z', now)).toBe('just now');
    expect(formatElapsed('2026-12-18T11:46:00Z', now)).toBe('14 min');
    expect(formatElapsed('2026-12-18T10:00:00Z', now)).toBe('2 h');
    expect(formatElapsed('2026-12-15T12:00:00Z', now)).toBe('3 d');
  });

  it('writes nothing for an unset time', () => {
    expect(formatElapsed(undefined, now)).toBe('');
    expect(formatElapsed('0001-01-01T00:00:00Z', now)).toBe('');
  });
});

describe('isSetTime', () => {
  it('tells a set time from the Go zero time', () => {
    expect(isSetTime('2026-12-18T12:00:00Z')).toBe(true);
    expect(isSetTime('0001-01-01T00:00:00Z')).toBe(false);
    expect(isSetTime('')).toBe(false);
    expect(isSetTime(undefined)).toBe(false);
  });
});
