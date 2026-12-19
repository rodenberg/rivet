import { buildClientSchema, buildSchema, getNamedType, isInputObjectType, isInterfaceType, isObjectType, isEnumType, type GraphQLField, type GraphQLNamedType, type GraphQLSchema, type GraphQLType, type IntrospectionQuery } from 'graphql';

/** Builds a schema from introspection JSON or SDL text. */
export function schemaFrom(format: string, text: string): GraphQLSchema | undefined {
  try {
    if (format === 'introspection') {
      const parsed = JSON.parse(text) as IntrospectionQuery | { data: IntrospectionQuery };
      return buildClientSchema('data' in parsed ? parsed.data : parsed);
    }
    return buildSchema(text);
  } catch {
    return undefined;
  }
}

/** A field as the explorer lists it. */
export interface ExplorerField {
  name: string;
  type: string;
  typeName: string;
  description: string;
  arguments: { name: string; type: string }[];
}

/** The root types to start browsing from. */
export function rootTypes(schema: GraphQLSchema): GraphQLNamedType[] {
  return [schema.getQueryType(), schema.getMutationType(), schema.getSubscriptionType()].filter((type): type is NonNullable<typeof type> => !!type);
}

/** The fields of a type, for the explorer. */
export function fieldsOf(type: GraphQLNamedType): ExplorerField[] {
  if (isObjectType(type) || isInterfaceType(type) || isInputObjectType(type)) {
    return Object.values(type.getFields()).map((field) => ({
      name: field.name,
      type: String(field.type),
      typeName: getNamedType(field.type as GraphQLType).name,
      description: field.description ?? '',
      arguments: 'args' in field ? (field as GraphQLField<unknown, unknown>).args.map((argument) => ({ name: argument.name, type: String(argument.type) })) : [],
    }));
  }
  if (isEnumType(type)) {
    return type.getValues().map((value) => ({ name: value.name, type: '', typeName: '', description: value.description ?? '', arguments: [] }));
  }
  return [];
}

/** Searches every type and field by name. */
export function searchSchema(schema: GraphQLSchema, query: string): { type: string; field?: string }[] {
  const needle = query.toLowerCase();
  const results: { type: string; field?: string }[] = [];
  for (const type of Object.values(schema.getTypeMap())) {
    if (type.name.startsWith('__')) continue;
    if (type.name.toLowerCase().includes(needle)) results.push({ type: type.name });
    for (const field of fieldsOf(type)) {
      if (field.name.toLowerCase().includes(needle)) results.push({ type: type.name, field: field.name });
    }
    if (results.length > 60) break;
  }
  return results;
}

/** Adds a field to the first selection set of a query, before its "}". */
export function addField(query: string, field: ExplorerField): string {
  const selection = field.arguments.length ? `${field.name}(${field.arguments.map((argument) => `${argument.name}: `).join(', ')})` : field.name;
  const text = query.trim() ? query : '{\n}';
  const closing = text.lastIndexOf('}');
  if (closing < 0) return `${text}\n${selection}`;
  const before = text.slice(0, closing).replace(/\s*$/, '');
  return `${before}\n  ${selection}\n${text.slice(closing)}`;
}
