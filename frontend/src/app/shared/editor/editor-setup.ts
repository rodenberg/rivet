// CodeMirror, loaded with the first editor so the window opens faster.
import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap, type Completion, type CompletionContext, type CompletionResult } from '@codemirror/autocomplete';
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { html } from '@codemirror/lang-html';
import { javascript } from '@codemirror/lang-javascript';
import { json } from '@codemirror/lang-json';
import { xml } from '@codemirror/lang-xml';
import { HighlightStyle, bracketMatching, foldGutter, foldKeymap, indentOnInput, syntaxHighlighting, indentUnit } from '@codemirror/language';
import { linter, lintGutter, type Diagnostic } from '@codemirror/lint';
import { highlightSelectionMatches, openSearchPanel, search, searchKeymap } from '@codemirror/search';
import { Compartment, EditorState, Prec, RangeSetBuilder, StateEffect, type Extension } from '@codemirror/state';
import {
  Decoration,
  EditorView,
  ViewPlugin,
  drawSelection,
  highlightActiveLine,
  highlightActiveLineGutter,
  hoverTooltip,
  keymap,
  lineNumbers,
  placeholder as placeholderExtension,
  type DecorationSet,
  type ViewUpdate,
} from '@codemirror/view';
import { tags } from '@lezer/highlight';
import { graphql, updateSchema } from 'cm6-graphql';
import type { GraphQLSchema } from 'graphql';

/** What the variable extension needs to know. */
export interface VariableSource {
  /** Whether an expression inside {{ }} has a value. */
  resolves(expression: string): boolean;
  /** The value, scope and overridden values of a variable, for the card. */
  describe(expression: string): { value: string; scope: string; label: string; secret: boolean; overridden: { value: string; scope: string; label: string }[] } | undefined;
  /** Variable names in scope, nearest first, with their values. */
  names(): { name: string; value: string; scope: string; secret: boolean }[];
  /** The dynamic variable names, without "$". */
  dynamic(): string[];
}

/** The languages the editor colours. */
export type EditorLanguage = 'json' | 'xml' | 'html' | 'javascript' | 'graphql' | 'text';

/** Colours from the theme of the application, so the editor follows it. */
const HIGHLIGHT_STYLE = HighlightStyle.define([
  { tag: [tags.keyword, tags.controlKeyword, tags.operatorKeyword, tags.definitionKeyword, tags.moduleKeyword], color: 'var(--color-accent)' },
  { tag: [tags.string, tags.special(tags.string)], color: 'var(--method-get)' },
  { tag: [tags.comment, tags.lineComment, tags.blockComment], color: 'var(--color-text-subtle)', fontStyle: 'italic' },
  { tag: [tags.number, tags.bool, tags.atom, tags.null], color: 'var(--color-warning)' },
  { tag: [tags.propertyName, tags.attributeName], color: 'var(--color-info)' },
  { tag: [tags.tagName, tags.typeName, tags.className], color: 'var(--method-patch)' },
  { tag: [tags.variableName, tags.special(tags.variableName)], color: 'var(--color-text-strong)' },
  { tag: [tags.function(tags.variableName), tags.function(tags.propertyName)], color: 'var(--color-text-strong)', fontWeight: '600' },
  { tag: [tags.punctuation, tags.bracket, tags.separator], color: 'var(--color-text-muted)' },
]);

const EDITOR_THEME = EditorView.theme({
  '&': { height: '100%', backgroundColor: 'transparent', color: 'var(--color-text-strong)', fontSize: 'var(--text-sm)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.6' },
  '.cm-content': { caretColor: 'var(--color-accent)', padding: 'var(--space-3) 0' },
  '.cm-cursor': { borderLeftColor: 'var(--color-accent)' },
  '.cm-gutters': { backgroundColor: 'transparent', color: 'var(--color-text-subtle)', border: 'none' },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--color-hover)' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': { backgroundColor: 'var(--color-selection)' },
  '.cm-selectionMatch': { backgroundColor: 'var(--color-accent-soft)' },
  '.cm-matchingBracket': { outline: '1px solid var(--color-border-strong)' },
  '.cm-variable': { backgroundColor: 'var(--variable-resolved)', color: 'var(--variable-resolved-text)', borderRadius: '3px' },
  '.cm-variable-missing': { backgroundColor: 'var(--variable-missing)', color: 'var(--variable-missing-text)', borderRadius: '3px' },
  '.cm-path-parameter': { color: 'var(--color-accent)' },
  '.cm-tooltip': { border: '1px solid var(--color-border)', borderRadius: 'var(--radius-md)', backgroundColor: 'var(--color-surface-raised)', boxShadow: 'var(--shadow-raised)' },
  '.cm-tooltip-autocomplete > ul': { fontFamily: 'var(--font-mono)', fontSize: 'var(--text-sm)', maxHeight: '260px' },
  '.cm-tooltip-autocomplete > ul > li[aria-selected]': { backgroundColor: 'var(--color-accent-soft)', color: 'var(--color-text-strong)' },
  '.cm-completionDetail': { color: 'var(--color-text-subtle)', marginLeft: '8px', fontStyle: 'normal' },
  '.cm-panels': { backgroundColor: 'var(--color-surface)', color: 'var(--color-text)', borderColor: 'var(--color-border)' },
  '.cm-panel.cm-search input, .cm-panel.cm-search button': { fontSize: 'var(--text-sm)' },
  '.cm-placeholder': { color: 'var(--color-text-subtle)' },
  '.cm-foldGutter span': { color: 'var(--color-text-subtle)' },
});

/** A single-line field: no gutters, Enter does not add a line. */
const SINGLE_LINE_THEME = EditorView.theme({
  '.cm-content': { padding: '0', whiteSpace: 'pre' },
  '.cm-line': { padding: '0' },
  '.cm-scroller': { overflow: 'hidden', lineHeight: 'inherit' },
});

const refreshEffect = StateEffect.define<null>();
const VARIABLE_PATTERN = /\{\{\s*([^{}]+?)\s*\}\}/g;
const PATH_PATTERN = /\/:([A-Za-z0-9_.-]+)/g;

/** Marks {{variables}}: blue when they resolve, red when they do not. */
function variableHighlighting(source: VariableSource, pathParameters: boolean): Extension {
  const build = (view: EditorView): DecorationSet => {
    const builder = new RangeSetBuilder<Decoration>();
    for (const { from, to } of view.visibleRanges) {
      const text = view.state.doc.sliceString(from, to);
      const marks: { start: number; end: number; className: string }[] = [];
      for (const match of text.matchAll(VARIABLE_PATTERN)) {
        const start = from + (match.index ?? 0);
        marks.push({ start, end: start + match[0].length, className: source.resolves(match[1]) ? 'cm-variable' : 'cm-variable-missing' });
      }
      if (pathParameters) {
        for (const match of text.matchAll(PATH_PATTERN)) {
          const start = from + (match.index ?? 0) + 1;
          if (!marks.some((mark) => start >= mark.start && start < mark.end)) {
            marks.push({ start, end: start + match[0].length - 1, className: 'cm-path-parameter' });
          }
        }
      }
      marks.sort((left, right) => left.start - right.start);
      for (const mark of marks) builder.add(mark.start, mark.end, Decoration.mark({ class: mark.className }));
    }
    return builder.finish();
  };
  const plugin = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet;
      constructor(view: EditorView) {
        this.decorations = build(view);
      }
      update(update: ViewUpdate) {
        if (update.docChanged || update.viewportChanged || update.transactions.some((transaction) => transaction.effects.some((effect) => effect.is(refreshEffect)))) {
          this.decorations = build(update.view);
        }
      }
    },
    { decorations: (value) => value.decorations },
  );
  const hover = hoverTooltip((view, position) => {
    const line = view.state.doc.lineAt(position);
    for (const match of line.text.matchAll(VARIABLE_PATTERN)) {
      const start = line.from + (match.index ?? 0);
      const end = start + match[0].length;
      if (position < start || position > end) continue;
      const expression = match[1];
      return { pos: start, end, above: true, create: () => ({ dom: variableCard(expression, source) }) };
    }
    return null;
  });
  return [plugin, hover];
}

function variableCard(expression: string, source: VariableSource): HTMLElement {
  const card = document.createElement('div');
  card.className = 'variable-card';
  card.style.cssText = 'padding: 8px 10px; max-width: 360px; font-size: 12px; display: grid; gap: 4px;';
  const title = document.createElement('div');
  title.style.cssText = 'font-family: var(--font-mono); font-weight: 600; color: var(--color-text-strong)';
  title.textContent = expression;
  card.append(title);
  const described = source.describe(expression);
  const row = (text: string, muted = false, strike = false) => {
    const element = document.createElement('div');
    element.style.cssText = `font-family: var(--font-mono); word-break: break-all; color: ${muted ? 'var(--color-text-subtle)' : 'var(--color-text)'}; ${strike ? 'text-decoration: line-through;' : ''}`;
    element.textContent = text;
    card.append(element);
  };
  if (expression.startsWith('$')) {
    row(expression.startsWith('$oauth2.') ? 'An OAuth 2.0 token from the token cache.' : 'A dynamic variable: a new value each time it is used.', true);
  } else if (expression.startsWith('process.env.')) {
    row("Read from the collection's .env file.", true);
  } else if (expression.startsWith('?')) {
    row('Asked when the request is sent.', true);
  } else if (!described) {
    row('No value in any scope. It is sent as written.', true);
  } else {
    row(described.secret ? '•••••••• (secret)' : described.value || '(empty)');
    row(`from ${described.scope}${described.label ? ` · ${described.label}` : ''}`, true);
    for (const overridden of described.overridden) {
      row(`${overridden.value} (${overridden.scope}${overridden.label ? ` · ${overridden.label}` : ''})`, true, true);
    }
  }
  return card;
}

/** Completes {{ with the variables in scope, then the dynamic ones. */
function variableCompletion(source: VariableSource) {
  return (context: CompletionContext): CompletionResult | null => {
    const before = context.matchBefore(/\{\{[\w.$?-]*$/);
    if (!before) return null;
    const options: Completion[] = source.names().map((entry) => ({
      label: entry.name,
      detail: entry.secret ? `${entry.scope} · secret` : `${entry.scope} · ${entry.value.slice(0, 40)}`,
      apply: applyVariable(entry.name),
      boost: 10,
    }));
    for (const name of source.dynamic()) {
      options.push({ label: '$' + name, detail: 'dynamic', apply: applyVariable('$' + name) });
    }
    return { from: before.from + 2, options, validFor: /^[\w.$?-]*$/ };
  };
}

function applyVariable(name: string) {
  return (view: EditorView, _completion: Completion, from: number, to: number) => {
    const after = view.state.doc.sliceString(to, to + 2);
    const insert = after === '}}' ? name : name + '}}';
    view.dispatch({ changes: { from, to, insert }, selection: { anchor: from + name.length + 2 } });
  };
}

/** Completes the script API after bru., req. and res. */
const SCRIPT_API: Record<string, string[]> = {
  bru: ['getEnvVar', 'setEnvVar', 'hasEnvVar', 'deleteEnvVar', 'getEnvName', 'getAllEnvVars', 'getGlobalEnvVar', 'setGlobalEnvVar', 'getVar', 'setVar', 'hasVar', 'deleteVar', 'getAllVars', 'getCollectionVar', 'setCollectionVar', 'getCollectionName', 'getFolderVar', 'getRequestVar', 'getProcessEnv', 'getOauth2CredentialVar', 'resetOauth2Credential', 'setNextRequest', 'runner', 'sendRequest', 'runRequest', 'sleep', 'interpolate', 'cwd', 'getTestResults', 'getAssertionResults', 'cookies'],
  req: ['getUrl', 'setUrl', 'getHost', 'getPath', 'getQueryString', 'getPathParams', 'getMethod', 'setMethod', 'getName', 'getAuthMode', 'getTags', 'getHeader', 'getHeaders', 'setHeader', 'setHeaders', 'deleteHeader', 'getBody', 'setBody', 'setTimeout', 'getTimeout', 'setMaxRedirects', 'getExecutionMode', 'headerList'],
  res: ['status', 'statusText', 'headers', 'body', 'responseTime', 'url', 'getStatus', 'getStatusText', 'getHeader', 'getHeaders', 'getBody', 'setBody', 'getUrl', 'getResponseTime', 'getSize', 'headerList'],
};

function scriptCompletion(source?: VariableSource) {
  return (context: CompletionContext): CompletionResult | null => {
    const member = context.matchBefore(/\b(bru|req|res)\.\w*$/);
    if (member) {
      const object = member.text.split('.')[0];
      return { from: member.from + object.length + 1, options: SCRIPT_API[object].map((name) => ({ label: name, type: 'method' })), validFor: /^\w*$/ };
    }
    const variable = context.matchBefore(/bru\.(get|set|has|delete)(Env|Global|Collection)?Var\(["'][\w.-]*$/);
    if (variable && source) {
      const quote = Math.max(variable.text.lastIndexOf('"'), variable.text.lastIndexOf("'"));
      return { from: variable.from + quote + 1, options: source.names().map((entry) => ({ label: entry.name, detail: entry.scope })), validFor: /^[\w.-]*$/ };
    }
    const word = context.matchBefore(/\b\w+$/);
    if (word && context.explicit) {
      return { from: word.from, options: ['bru', 'req', 'res', 'test', 'expect', 'console', 'require'].map((name) => ({ label: name, type: 'variable' })) };
    }
    return null;
  };
}

/** Checks JSON while tolerating {{variables}} anywhere. */
function jsonLinter(): Extension {
  return linter((view) => {
    const text = view.state.doc.toString();
    if (!text.trim()) return [];
    const replaced = text.replace(/\{\{[^{}]*\}\}/g, (match) => '0'.repeat(match.length));
    try {
      JSON.parse(replaced);
      return [];
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      const position = /position (\d+)/.exec(message);
      const at = position ? Math.min(Number(position[1]), text.length) : 0;
      const diagnostic: Diagnostic = { from: at, to: Math.min(at + 1, text.length), severity: 'error', message: message.replace(/^JSON\.parse: /, '') };
      return [diagnostic];
    }
  });
}

function languageExtension(language: EditorLanguage, source?: VariableSource, schema?: GraphQLSchema): Extension {
  switch (language) {
    case 'json':
      return [json(), jsonLinter()];
    case 'xml':
      return xml();
    case 'html':
      return html();
    case 'javascript':
      return [javascript(), autocompletion({ override: [scriptCompletion(source), ...(source ? [variableCompletion(source)] : [])] })];
    case 'graphql':
      return graphql(schema);
  }
  return [];
}

/** An editor on screen, driven by its component. */
export interface MountedEditor {
  view: EditorView;
  setValue(value: string): void;
  setLanguage(language: EditorLanguage): void;
  setReadOnly(readOnly: boolean): void;
  setWrap(wrap: boolean): void;
  refreshVariables(): void;
  setSchema(schema: GraphQLSchema | undefined): void;
  insertAtCursor(text: string): void;
  openSearch(): void;
  focus(): void;
  scrollToLine(line: number): void;
  destroy(): void;
}

export interface EditorOptions {
  value: string;
  language: EditorLanguage;
  label: string;
  readOnly: boolean;
  singleLine: boolean;
  wrap: boolean;
  lineNumbers: boolean;
  placeholder: string;
  variables?: VariableSource;
  pathParameters?: boolean;
  /** Spaces per indent; 2 when not given. */
  tabSize?: number;
  /** Whether brackets and quotes close as they are typed. */
  closeBrackets?: boolean;
  changed: (value: string) => void;
  submitted?: () => void;
  /** Returns true when it took the pasted text itself. */
  pasteHandler?: (text: string) => boolean;
  focusChanged?: (focused: boolean) => void;
}

export function mountEditor(parent: HTMLElement, options: EditorOptions): MountedEditor {
  const languageCompartment = new Compartment();
  const readOnlyCompartment = new Compartment();
  const wrapCompartment = new Compartment();
  const extensions: Extension[] = [
    drawSelection(),
    history(),
    syntaxHighlighting(HIGHLIGHT_STYLE),
    EDITOR_THEME,
    EditorView.contentAttributes.of({ 'aria-label': options.label }),
    readOnlyCompartment.of([EditorState.readOnly.of(options.readOnly), EditorView.editable.of(!options.readOnly || !options.singleLine)]),
    wrapCompartment.of(options.wrap ? EditorView.lineWrapping : []),
    EditorView.updateListener.of((update) => {
      if (update.docChanged) options.changed(update.state.doc.toString());
      if (update.focusChanged) options.focusChanged?.(update.view.hasFocus);
    }),
  ];
  if (options.placeholder) extensions.push(placeholderExtension(options.placeholder));
  if (options.variables) {
    extensions.push(variableHighlighting(options.variables, options.pathParameters ?? false));
  }
  if (options.singleLine) {
    extensions.push(
      SINGLE_LINE_THEME,
      EditorState.transactionFilter.of((transaction) => (transaction.newDoc.lines > 1 ? [] : transaction)),
      Prec.highest(keymap.of([{ key: 'Enter', run: () => (options.submitted?.(), true) }])),
      keymap.of([...defaultKeymap.filter((binding) => binding.key !== 'Enter'), ...historyKeymap, ...completionKeymap]),
    );
    if (options.variables) {
      extensions.push(autocompletion({ override: [variableCompletion(options.variables)], icons: false }));
    }
    // A paste of several lines keeps them on one line.
    extensions.push(
      EditorView.domEventHandlers({
        paste(event, view) {
          const text = event.clipboardData?.getData('text/plain');
          if (text && options.pasteHandler?.(text)) {
            event.preventDefault();
            return true;
          }
          if (text && /[\r\n]/.test(text)) {
            event.preventDefault();
            view.dispatch(view.state.replaceSelection(text.replace(/\s*[\r\n]+\s*/g, ' ')));
            return true;
          }
          return false;
        },
      }),
    );
  } else {
    extensions.push(
      search({ top: true }),
      highlightSelectionMatches(),
      bracketMatching(),
      indentOnInput(),
      options.closeBrackets === false ? [] : closeBrackets(),
      EditorState.tabSize.of(options.tabSize ?? 2),
      indentUnit.of(' '.repeat(options.tabSize ?? 2)),
      EditorView.theme({ '&': { fontSize: 'var(--editor-font-size, var(--text-sm))' } }),
      foldGutter(),
      keymap.of([indentWithTab, ...closeBracketsKeymap, ...defaultKeymap, ...historyKeymap, ...searchKeymap, ...foldKeymap, ...completionKeymap]),
      languageCompartment.of(languageExtension(options.language, options.variables)),
    );
    if (options.lineNumbers) extensions.unshift(lineNumbers(), highlightActiveLineGutter());
    if (!options.readOnly) extensions.push(highlightActiveLine(), lintGutter());
    if (options.variables && options.language !== 'javascript') {
      extensions.push(autocompletion({ override: [variableCompletion(options.variables)], icons: false }));
    }
  }
  const view = new EditorView({ parent, state: EditorState.create({ doc: options.value, extensions }) });
  return {
    view,
    setValue(value) {
      if (view.state.doc.toString() !== value) {
        const head = Math.min(view.state.selection.main.head, value.length);
        view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value }, selection: { anchor: head } });
      }
    },
    setLanguage(language) {
      if (!options.singleLine) view.dispatch({ effects: languageCompartment.reconfigure(languageExtension(language, options.variables)) });
    },
    setReadOnly(readOnly) {
      view.dispatch({ effects: readOnlyCompartment.reconfigure([EditorState.readOnly.of(readOnly), EditorView.editable.of(!readOnly || !options.singleLine)]) });
    },
    setWrap(wrap) {
      view.dispatch({ effects: wrapCompartment.reconfigure(wrap ? EditorView.lineWrapping : []) });
    },
    refreshVariables() {
      view.dispatch({ effects: refreshEffect.of(null) });
    },
    setSchema(schema) {
      if (schema) updateSchema(view, schema);
    },
    openSearch() {
      openSearchPanel(view);
    },
    insertAtCursor(text) {
      view.dispatch(view.state.replaceSelection(text));
      view.focus();
    },
    focus() {
      view.focus();
      view.dispatch({ selection: { anchor: view.state.doc.length } });
    },
    scrollToLine(line) {
      const target = view.state.doc.line(Math.min(Math.max(line, 1), view.state.doc.lines));
      view.dispatch({ selection: { anchor: target.from, head: target.to }, effects: EditorView.scrollIntoView(target.from, { y: 'center' }) });
    },
    destroy() {
      view.destroy();
    },
  };
}
