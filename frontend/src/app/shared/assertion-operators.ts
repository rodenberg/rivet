/** An assertion operator: its file name, label, and whether it takes a value. */
export interface AssertionOperator {
  value: string;
  label: string;
  takesValue: boolean;
}

/** The operators of the plan (section 6.8). */
export const ASSERTION_OPERATORS: AssertionOperator[] = [
  { value: 'eq', label: 'equals', takesValue: true },
  { value: 'neq', label: 'does not equal', takesValue: true },
  { value: 'gt', label: 'greater than', takesValue: true },
  { value: 'gte', label: 'at least', takesValue: true },
  { value: 'lt', label: 'less than', takesValue: true },
  { value: 'lte', label: 'at most', takesValue: true },
  { value: 'in', label: 'is one of', takesValue: true },
  { value: 'notIn', label: 'is none of', takesValue: true },
  { value: 'contains', label: 'contains', takesValue: true },
  { value: 'notContains', label: 'does not contain', takesValue: true },
  { value: 'length', label: 'has length', takesValue: true },
  { value: 'matches', label: 'matches', takesValue: true },
  { value: 'notMatches', label: 'does not match', takesValue: true },
  { value: 'startsWith', label: 'starts with', takesValue: true },
  { value: 'endsWith', label: 'ends with', takesValue: true },
  { value: 'between', label: 'is between', takesValue: true },
  { value: 'isEmpty', label: 'is empty', takesValue: false },
  { value: 'isNotEmpty', label: 'is not empty', takesValue: false },
  { value: 'isNull', label: 'is null', takesValue: false },
  { value: 'isUndefined', label: 'is undefined', takesValue: false },
  { value: 'isDefined', label: 'is defined', takesValue: false },
  { value: 'isTruthy', label: 'is truthy', takesValue: false },
  { value: 'isFalsy', label: 'is falsy', takesValue: false },
  { value: 'isJson', label: 'is JSON', takesValue: false },
  { value: 'isNumber', label: 'is a number', takesValue: false },
  { value: 'isString', label: 'is a string', takesValue: false },
  { value: 'isBoolean', label: 'is a boolean', takesValue: false },
  { value: 'isArray', label: 'is an array', takesValue: false },
];

/** Whether an operator takes a value. */
export function takesValue(operator: string): boolean {
  return ASSERTION_OPERATORS.find((entry) => entry.value === operator)?.takesValue ?? true;
}
