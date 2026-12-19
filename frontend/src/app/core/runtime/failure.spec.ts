import { describe, expect, it } from 'vitest';
import { readFailure } from './failure';

describe('readFailure', () => {
  it('reads a typed failure from the error message', () => {
    const error = new Error(JSON.stringify({ kind: 'notFound', message: 'No such file' }));
    expect(readFailure(error)).toEqual({
      kind: 'notFound',
      message: 'No such file',
    });
  });

  it('keeps a plain message as an unknown failure', () => {
    expect(readFailure(new Error('boom'))).toEqual({
      kind: 'unknown',
      message: 'boom',
    });
  });

  it('reads a rejection that is not an Error', () => {
    expect(readFailure('refused')).toEqual({
      kind: 'unknown',
      message: 'refused',
    });
  });

  it('keeps JSON without a kind as an unknown failure', () => {
    const text = JSON.stringify({ message: 'half' });
    expect(readFailure(new Error(text))).toEqual({
      kind: 'unknown',
      message: text,
    });
  });
});
