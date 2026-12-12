# json-ref-util

[![Test](https://github.com/subbumachunuru/json-ref-util/actions/workflows/test.yml/badge.svg?branch=master)](https://github.com/subbumachunuru/json-ref-util/actions/workflows/test.yml)

JSON Ref Util is a versatile toolkit designed to simplify JSON referencing, manipulation, and modification tasks within your projects. Whether you need to reference data from other JSON files, add new keys to existing JSON structures, delete specific keys, or override values from referenced JSON, this utility provides a seamless solution.

# Key Features:

**JSON Referencing:** Effortlessly reference data from other JSON files to streamline data management across your project.

**Key Addition:** Add new keys and their corresponding values to JSON structures, facilitating dynamic data expansion.

**Key Deletion:** Easily remove unwanted keys from JSON objects, ensuring data cleanliness and reducing redundancy.

**Value Overriding:** Override specific values from referenced JSON files, enabling precise customization while maintaining overall structure integrity.

# Installation:

```sh
go get github.com/subbumachunuru/json-ref-util
```

# Usage:

```go
import jsonrefutil "github.com/subbumachunuru/json-ref-util"

// Get the resolved JSON as bytes
data, err := jsonrefutil.FetchDereferencedJson("config/main.json")

// Write the resolved JSON to config/output_main.json
err = jsonrefutil.GenerateDereferencedJson("config/main.json")

// Write the resolved JSON to build/output_main.json
err = jsonrefutil.GenerateDereferencedJson("config/main.json", jsonrefutil.WithOutputDirectoryPath("build"))

// Report input that would otherwise be ignored, works with both functions
data, err = jsonrefutil.FetchDereferencedJson("config/main.json", jsonrefutil.WithStrictMode())
```

# Syntax:

| Directive | Value | Effect |
| --- | --- | --- |
| `$ref` | `"file.json#/path/to/value"` | Inserts the referenced value. See [References](#references) for all forms. |
| `$override` | object | Replaces values of keys that exist. Keys that do not exist are ignored. |
| `$add` | object | Adds keys that do not exist. Existing keys are left unchanged. |
| `$delete` | list of keys, or an object of nested lists | Removes keys. |

Directives can be used in any object, including objects inside arrays. They are applied in the order shown above, and `$override`, `$add` and `$delete` also work on nested objects.

For example, given `base.json`:

```json
{
    "server": {"host": "localhost", "port": 8080, "debug": true}
}
```

and `main.json`:

```json
{
    "server": {
        "$ref": "base.json#/server",
        "$override": {"host": "example.com"},
        "$add": {"timeout": 30},
        "$delete": ["debug"]
    }
}
```

the result is:

```json
{
    "server": {"host": "example.com", "port": 8080, "timeout": 30}
}
```

## References

| Form | Refers to |
| --- | --- |
| `"$ref": "file.json"` | The whole file |
| `"$ref": "file.json#/server/ports/0"` | A nested value, here the first element of `ports` in `server` |
| `"$ref": "#/defaults"` | A value in the same file |
| `"$ref": {"path": "file.json"}` | The whole file |
| `"$ref": {"path": "file.json", "key": "server"}` | A top-level key of the file |

File paths are relative to the file containing the reference. The part after `#` is a [JSON Pointer](https://www.rfc-editor.org/rfc/rfc6901): write `~1` for a `/` and `~0` for a `~` inside a key. In the string forms, special characters such as spaces, `#` and `%` must be percent-encoded, for example `my%20file.json`.

The referenced value can be of any type:

```json
{
    "defaults": {"timeout": 30, "retries": 3},
    "ports": {"$ref": "base.json#/ports"},
    "api": {
        "$ref": "#/defaults",
        "$override": {"timeout": 60}
    }
}
```

Good to know:

- Other keys and directives next to `$ref` are only allowed if the referenced value is an object.
- If a key is present both next to `$ref` and in the referenced value, the referenced value wins. Use `$override` to change it.
- The pointer is looked up in the file as written, before the directives in that file are applied. The value it finds is then resolved. A pointer can therefore not reach a key that only exists through another `$ref` or `$add`.
- References that lead back to themselves are reported as an error.
- Only local files can be referenced, not URLs.

## Strict mode

By default, input that has no effect is ignored, so a misspelled key goes unnoticed. With `WithStrictMode()` the following are errors, in the main file and in all referenced values:

- `$override` of a key that does not exist
- `$add` of a key that already exists
- `$delete` of a key that does not exist, or in a value that is not an object
- A key next to `$ref` that is replaced by the referenced value
- A key other than `path` and `key` in the object form of `$ref`

For example, `"$override": {"server": {"hots": "example.com"}}` fails with:

```
input without effect in file config/main.json: $override of /server/hots which does not exist
```

# Contributions:

Contributions and feedback are welcome! Whether you're interested in adding new features, fixing bugs, or improving documentation, feel free to join our open-source community and contribute to the project's development.
