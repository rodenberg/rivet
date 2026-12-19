import { describe, expect, it } from 'vitest';
import { graphqlSync, getIntrospectionQuery } from 'graphql';
import { addField, fieldsOf, rootTypes, schemaFrom, searchSchema } from './graphql-schema';

const SDL = `
  "An order"
  type Order { id: ID! total: Float status: Status lines(first: Int): [Line] }
  type Line { sku: String }
  enum Status { OPEN PAID }
  type Query { order(id: ID!): Order orders: [Order] }
  type Mutation { cancel(id: ID!): Order }
`;

describe('schemaFrom', () => {
  it('reads SDL and introspection JSON, plain or under data', () => {
    const schema = schemaFrom('sdl', SDL)!;
    expect(schema.getQueryType()?.name).toBe('Query');
    const introspection = graphqlSync({ schema, source: getIntrospectionQuery() }).data;
    expect(schemaFrom('introspection', JSON.stringify(introspection))?.getType('Order')).toBeDefined();
    expect(schemaFrom('introspection', JSON.stringify({ data: introspection }))?.getType('Line')).toBeDefined();
  });

  it('gives up on text that is not a schema', () => {
    expect(schemaFrom('sdl', 'type {')).toBeUndefined();
    expect(schemaFrom('introspection', '{}')).toBeUndefined();
  });
});

describe('the explorer', () => {
  const schema = schemaFrom('sdl', SDL)!;

  it('starts from the root types', () => {
    expect(rootTypes(schema).map((type) => type.name)).toEqual(['Query', 'Mutation']);
  });

  it('lists fields with their type and arguments, and enum values', () => {
    const order = fieldsOf(schema.getType('Order')!);
    expect(order.find((field) => field.name === 'lines')).toMatchObject({ type: '[Line]', typeName: 'Line', arguments: [{ name: 'first', type: 'Int' }] });
    expect(fieldsOf(schema.getType('Status')!).map((value) => value.name)).toEqual(['OPEN', 'PAID']);
    expect(fieldsOf(schema.getType('String')!)).toEqual([]);
  });

  it('searches types and fields by name', () => {
    expect(searchSchema(schema, 'cancel')).toEqual([{ type: 'Mutation', field: 'cancel' }]);
    expect(searchSchema(schema, 'line')).toEqual(expect.arrayContaining([{ type: 'Line' }, { type: 'Order', field: 'lines' }]));
  });

  it('adds a field to the query, with empty arguments to fill', () => {
    const order = fieldsOf(schema.getType('Query')!).find((field) => field.name === 'order')!;
    expect(addField('', order)).toBe('{\n  order(id: )\n}');
    expect(addField('query {\n  orders\n}', fieldsOf(schema.getType('Query')!).find((field) => field.name === 'orders')!)).toBe('query {\n  orders\n  orders\n}');
  });
});
