import { readFileSync, writeFileSync } from 'node:fs';
const spec = JSON.parse(readFileSync(new URL('../../../contracts/openapi.json', import.meta.url), 'utf8'));
const output = new URL('../src/schema.cts', import.meta.url);
function type(s) {
  if (s.oneOf) return s.oneOf.map(type).join(' | ');
  if (s.$ref) {
    const prefix = '#/components/schemas/';
    if (!s.$ref.startsWith(prefix)) throw new Error('Unsupported reference');
    return s.$ref.slice(prefix.length);
  }
  if (s.enum) return s.enum.map(x => JSON.stringify(x)).join(' | ');
  if (Array.isArray(s.type)) return s.type.map(t => type({...s,type:t})).join(' | ');
  switch (s.type) {
    case 'object': {
      if (!s.properties) return 'Record<string, unknown>';
      return '{ ' + Object.entries(s.properties).map(([k,v]) => `${JSON.stringify(k)}${s.required?.includes(k)?'':'?'}: ${type(v)};`).join(' ') + ' }';
    }
    case 'array': return `Array<${type(s.items)}>`;
    case 'integer': case 'number': return 'number';
    case 'string': case 'boolean': case 'null': return s.type;
    default: throw new Error(`Unsupported schema: ${JSON.stringify(s)}`);
  }
}
const result = `// Generated from contracts/openapi.json. Do not edit.\n// API ${spec.info.version}\n` + Object.entries(spec.components.schemas).map(([name,s]) => `export type ${name === 'Error' ? 'ApiErrorBody' : name} = ${type(s)};`).join('\n') + '\n';
if (process.argv.includes('--check')) {
  if (readFileSync(output,'utf8') !== result) throw new Error('Generated schema types are stale');
} else writeFileSync(output,result);
