import { TestBed } from '@angular/core/testing';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { FileDropStore, WINDOW_DROP_TARGET } from './file-drop-store';

vi.mock('@core/runtime/runtime-events', () => ({ onRuntimeEvent: () => () => undefined }));

describe('FileDropStore', () => {
  let store: FileDropStore;
  beforeEach(() => {
    TestBed.resetTestingModule();
    store = TestBed.inject(FileDropStore);
  });

  it('gives the paths to the area they were dropped on, else to the window', () => {
    const onWindow = vi.fn();
    const onImport = vi.fn();
    store.register(WINDOW_DROP_TARGET, onWindow);
    const remove = store.register('import', onImport);
    store.drop('import', ['/a.json']);
    expect(onImport).toHaveBeenCalledWith(['/a.json']);
    expect(onWindow).not.toHaveBeenCalled();
    remove();
    store.drop('import', ['/b.json']);
    expect(onWindow).toHaveBeenCalledWith(['/b.json']);
  });

  it('ignores an empty drop', () => {
    const onWindow = vi.fn();
    store.register(WINDOW_DROP_TARGET, onWindow);
    store.drop('', []);
    expect(onWindow).not.toHaveBeenCalled();
  });

  it('keeps a newer area when an older one with its name goes away', () => {
    const newer = vi.fn();
    const removeOlder = store.register('import', vi.fn());
    store.register('import', newer);
    removeOlder();
    store.drop('import', ['/a.json']);
    expect(newer).toHaveBeenCalled();
  });
});
