# json-ref-util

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
```

# Syntax:

| Directive | Value | Effect |
| --- | --- | --- |
| `$ref` | `{"path": "file.json", "key": "name"}` | Merges in the referenced file, or only its top-level `key` if given. `path` is relative to the file containing the reference. |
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
        "$ref": {"path": "base.json", "key": "server"},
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

Good to know:

- The referenced value must be a JSON object, and so must the top level of every file.
- If a key is present both next to `$ref` and in the referenced value, the referenced value wins. Use `$override` to change it.
- Cyclic references between files are reported as an error.

# Contributions:

Contributions and feedback are welcome! Whether you're interested in adding new features, fixing bugs, or improving documentation, feel free to join our open-source community and contribute to the project's development.
