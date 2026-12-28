"""Generate Go wire types from the shared commercial OpenAPI snapshot."""
import argparse
import json
from pathlib import Path
import re
import subprocess

PACKAGE = Path(__file__).resolve().parents[1]
CONTRACT = PACKAGE.parents[1] / 'contracts/openapi.json'
INITIALISMS = {'id': 'ID', 'url': 'URL', 'api': 'API', 'ms': 'MS', 'fid': 'FID'}


def go_name(name):
    if not re.fullmatch(r'[a-z][a-z0-9_]*', name):
        raise ValueError(f'Unsupported property name: {name}')
    return ''.join(INITIALISMS.get(part, part.title()) for part in name.split('_'))


def generate(contract):
    schemas = contract['components']['schemas']
    declarations = {}
    reserved = set(schemas) - {'Error'} | {'ErrorResponse'}
    names = {key: 'ErrorResponse' if key == 'Error' else key for key in schemas}

    def type_for(schema, name, optional=False):
        supported = {'type', '$ref', 'properties', 'required', 'additionalProperties', 'items',
                     'description', 'enum', 'format', 'maxItems', 'maxLength', 'contentMediaType', 'oneOf'}
        if set(schema) - supported:
            raise ValueError(f'Unsupported schema keywords in {name}: {set(schema) - supported}')
        if 'oneOf' in schema:
            if set(schema) - {'oneOf', 'description'} or optional:
                raise ValueError(f'Unsupported union in {name}')
            fields = []
            for option in schema['oneOf']:
                ref = option.get('$ref', '')
                target = ref.rsplit('/', 1)[-1]
                if set(option) != {'$ref'} or not ref.startswith('#/components/schemas/') or target not in names or not target.startswith(name):
                    raise ValueError(f'Unsupported union member in {name}')
                fields.append(f'\t{target[len(name):]} *{names[target]} `json:"-"`')
            declarations[name] = 'struct {\n' + '\n'.join(fields) + '\n}'
            return name
        if '$ref' in schema:
            ref = schema['$ref']
            if not ref.startswith('#/components/schemas/') or ref.split('/')[-1] not in names:
                raise ValueError(f'Unsupported reference: {ref}')
            if set(schema) - {'$ref', 'description'}:
                raise ValueError(f'Unsupported reference siblings: {name}')
            target = names[ref.split('/')[-1]]
            return ('*' if optional else '') + target
        kind = schema['type']
        nullable = isinstance(kind, list)
        if nullable:
            if len(kind) != 2 or 'null' not in kind:
                raise ValueError(f'Unsupported union in {name}')
            kind = next(t for t in kind if t != 'null')
        if 'enum' in schema and (kind not in ('string', 'integer') or not schema['enum']):
            raise ValueError(f'Unsupported enum in {name}')
        if 'format' in schema and schema['format'] not in ('email', 'binary', 'uri'):
            raise ValueError(f'Unsupported format in {name}')
        if kind == 'object' and 'properties' in schema:
            if name in declarations:
                raise ValueError(f'Duplicate type: {name}')
            if not isinstance(schema.get('additionalProperties', True), bool):
                raise ValueError(f'Unsupported additionalProperties in {name}')
            props = schema['properties']
            required = set(schema.get('required', []))
            if not required <= props.keys():
                raise ValueError(f'Unknown required property: {name}')
            fields = []
            for key, prop in props.items():
                field = go_name(key)
                nested = name + field
                if nested in reserved and '$ref' not in prop:
                    raise ValueError(f'Generated type name collision: {nested}')
                typ = type_for(prop, nested, key not in required)
                fields.append(f'\t{field} {typ} `json:"{key}{",omitempty" if key not in required else ""}"`')
            declarations[name] = 'struct {\n' + '\n'.join(fields) + '\n}'
            result = name
        elif kind == 'object':
            if schema.get('additionalProperties', True) is not True or schema.get('required'):
                raise ValueError(f'Unsupported free-form object in {name}')
            return 'map[string]any'
        elif kind == 'array':
            return '[]' + type_for(schema['items'], name + 'Item')
        elif kind in ('string', 'integer', 'boolean', 'number'):
            result = {'string': 'string', 'integer': 'int64', 'boolean': 'bool', 'number': 'float64'}[kind]
        else:
            raise ValueError(f'Unsupported schema type in {name}: {kind}')
        return ('*' if nullable or optional else '') + result

    for key, schema in schemas.items():
        name = names[key]
        typ = type_for(schema, name)
        if name not in declarations:
            declarations[name] = typ
    output = ['// Code generated from contracts/openapi.json; DO NOT EDIT.', 'package tooley', '',
              f'const APIContractVersion = {json.dumps(contract["info"]["version"])}', '']
    for name, definition in sorted(declarations.items()):
        output.append(f'type {name} {definition}\n')
    return subprocess.check_output(['gofmt'], input='\n'.join(output).encode())


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    result = generate(json.loads(CONTRACT.read_text()))
    destination = PACKAGE / 'schema_generated.go'
    if args.check:
        if destination.read_bytes() != result:
            raise SystemExit('Go wire types are out of date')
    else:
        destination.write_bytes(result)


if __name__ == '__main__':
    main()
