import { describe, expect, it } from 'vitest';
import { initialsOf } from './initials';

describe('initialsOf', () => {
  it('takes the first letters of the first two words', () => {
    expect(initialsOf('Sage Intacct REST API')).toBe('SI');
    expect(initialsOf('orders-api')).toBe('OA');
  });

  it('takes two letters of a single word', () => {
    expect(initialsOf('Orders')).toBe('Or');
    expect(initialsOf('X')).toBe('X');
  });

  it('copes with accents, digits and names without letters', () => {
    expect(initialsOf('éclair 2')).toBe('É2');
    expect(initialsOf(' -- ')).toBe('?');
  });
});
