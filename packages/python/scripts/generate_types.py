"""Generate wire TypedDicts from the shared OpenAPI snapshot; fail on unknown shapes."""
import argparse
import json
from pathlib import Path
import re

PACKAGE = Path(__file__).resolve().parents[1]
CONTRACT = PACKAGE.parents[1] / "contracts" / "openapi.json"
TARGET = PACKAGE / "src" / "tooley" / "_schema.py"


def generate(document: dict) -> str:
    definitions = document["components"]["schemas"]
    emitted: dict[str, str] = {}
    reserved = set(definitions)
    visiting: set[str] = set()

    def visit(name: str) -> None:
        if name in emitted:
            return
        if name in visiting:
            raise ValueError(f"Recursive schema not supported at {name}")
        visiting.add(name)
        result = expression(definitions[name], name)
        if name not in emitted:
            emitted[name] = f"{name} = {result}"
        visiting.remove(name)

    def nested_name(parent: str, field: str) -> str:
        name = parent + "_" + "".join(part.title() for part in field.split("_"))
        if name in reserved or name in emitted:
            raise ValueError(f"Duplicate generated name: {name}")
        return name

    def expression(schema: dict, name: str) -> str:
        if "oneOf" in schema:
            if set(schema) - {"oneOf", "description"} or not schema["oneOf"]:
                raise ValueError(f"Unsupported union at {name}")
            return " | ".join(expression(option, name) for option in schema["oneOf"])
        unsupported = {"allOf", "anyOf", "not", "patternProperties", "prefixItems", "const"} & schema.keys()
        if unsupported:
            raise ValueError(f"Unsupported schema at {name}: {unsupported}")
        if "$ref" in schema:
            prefix = "#/components/schemas/"
            ref = schema["$ref"]
            if not ref.startswith(prefix) or ref[len(prefix):] not in definitions:
                raise ValueError(f"Unsupported reference at {name}")
            target = ref[len(prefix):]
            visit(target)
            return target
        if "enum" in schema:
            return "Literal[" + ", ".join(repr(x) for x in schema["enum"]) + "]"
        kind = schema.get("type")
        if isinstance(kind, list):
            return " | ".join(expression(dict(schema, type=k), name) for k in kind)
        if kind == "object":
            if "properties" not in schema:
                if schema.get("additionalProperties", True) is not True:
                    raise ValueError(f"Unsupported map at {name}")
                return "dict[str, Any]"
            fields = []
            required = set(schema.get("required", []))
            if not required <= schema["properties"].keys():
                raise ValueError(f"Unknown required property at {name}")
            for field, value in schema["properties"].items():
                if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", field):
                    raise ValueError(f"Unsupported field {field}")
                annotation = expression(value, nested_name(name, field))
                if field not in required:
                    annotation = f"NotRequired[{annotation}]"
                fields.append(f"    {field}: {annotation}")
            emitted[name] = f"class {name}(TypedDict):\n" + ("\n".join(fields) or "    pass")
            return name
        if kind == "array":
            return f"list[{expression(schema['items'], name + 'Item')}]"
        primitives = {"string": "str", "integer": "int", "number": "float", "boolean": "bool", "null": "None"}
        if kind not in primitives:
            raise ValueError(f"Unsupported type at {name}: {kind}")
        return primitives[kind]

    for name in definitions:
        visit(name)
    return "\n".join([
        "# Generated from contracts/openapi.json. Do not edit.",
        "from typing import Any, Literal, NotRequired, TypedDict", "",
        f"API_CONTRACT_VERSION = {document['info']['version']!r}", "",
        "\n\n\n".join(emitted.values()), "",
    ])


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    generated = generate(json.loads(CONTRACT.read_text()))
    if args.check:
        if TARGET.read_text() != generated:
            raise SystemExit("Generated Python schema is stale; run scripts/generate_types.py")
    else:
        TARGET.write_text(generated)
