package jsonrefutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeFiles creates the given files in a temporary directory and returns its path.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func assertJSONEqual(t *testing.T, got []byte, want string) {
	t.Helper()

	var gotValue, wantValue interface{}
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatalf("result is not valid json: %v\n%s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatalf("expected value is not valid json: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestFetchDereferencedJson(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "no references",
			files: map[string]string{"main.json": `{"a": 1, "b": [1, "x", null]}`},
			want:  `{"a": 1, "b": [1, "x", null]}`,
		},
		{
			name: "whole file",
			files: map[string]string{
				"main.json":  `{"user": {"$ref": {"path": "other.json"}}}`,
				"other.json": `{"name": "subbu"}`,
			},
			want: `{"user": {"name": "subbu"}}`,
		},
		{
			name: "single key",
			files: map[string]string{
				"main.json":  `{"user": {"$ref": {"path": "other.json", "key": "u"}}}`,
				"other.json": `{"u": {"name": "subbu"}, "ignored": true}`,
			},
			want: `{"user": {"name": "subbu"}}`,
		},
		{
			name: "nested references are relative to their own file",
			files: map[string]string{
				"main.json":  `{"a": {"$ref": {"path": "sub/b.json"}}}`,
				"sub/b.json": `{"b": {"$ref": {"path": "c.json"}}}`,
				"sub/c.json": `{"c": 1}`,
				"c.json":     `{"c": "wrong file"}`,
			},
			want: `{"a": {"b": {"c": 1}}}`,
		},
		{
			name: "override only changes existing keys",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json"}, "$override": {"a": 2, "n": {"x": 3}, "missing": 1}}`,
				"other.json": `{"a": 1, "n": {"x": 1, "y": 1}}`,
			},
			want: `{"a": 2, "n": {"x": 3, "y": 1}}`,
		},
		{
			name: "add only creates missing keys",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json"}, "$add": {"a": 2, "n": {"y": 3}, "new": 1}}`,
				"other.json": `{"a": 1, "n": {"x": 1}}`,
			},
			want: `{"a": 1, "n": {"x": 1, "y": 3}, "new": 1}`,
		},
		{
			name: "delete keys by list",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json"}, "$delete": ["a", "missing"]}`,
				"other.json": `{"a": 1, "b": 2}`,
			},
			want: `{"b": 2}`,
		},
		{
			name: "delete nested keys",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json"}, "$delete": {"n": {"m": ["x"]}, "k": ["z"]}}`,
				"other.json": `{"n": {"m": {"x": 1, "y": 1}}, "k": {"z": 1}}`,
			},
			want: `{"n": {"m": {"y": 1}}, "k": {}}`,
		},
		{
			name: "references inside arrays",
			files: map[string]string{
				"main.json":  `{"list": [1, {"$ref": {"path": "other.json"}}, [{"$ref": {"path": "other.json"}}]]}`,
				"other.json": `{"a": 1}`,
			},
			want: `{"list": [1, {"a": 1}, [{"a": 1}]]}`,
		},
		{
			name: "references inside arrays of a referenced file",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "sub/b.json"}}`,
				"sub/b.json": `{"list": [{"$ref": {"path": "c.json"}}]}`,
				"sub/c.json": `{"c": 1}`,
			},
			want: `{"list": [{"c": 1}]}`,
		},
		{
			name: "all directives together, as in the README",
			files: map[string]string{
				"base.json": `{"server": {"host": "localhost", "port": 8080, "debug": true}}`,
				"main.json": `{"server": {
					"$ref": {"path": "base.json", "key": "server"},
					"$override": {"host": "example.com"},
					"$add": {"timeout": 30},
					"$delete": ["debug"]
				}}`,
			},
			want: `{"server": {"host": "example.com", "port": 8080, "timeout": 30}}`,
		},
		{
			name: "referenced value wins over a key next to the reference",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json"}, "a": 2, "b": 3}`,
				"other.json": `{"a": 1}`,
			},
			want: `{"a": 1, "b": 3}`,
		},
		{
			name: "same file referenced by siblings",
			files: map[string]string{
				"main.json":  `{"x": {"$ref": {"path": "other.json"}}, "y": {"$ref": {"path": "other.json"}}}`,
				"other.json": `{"a": 1}`,
			},
			want: `{"x": {"a": 1}, "y": {"a": 1}}`,
		},
		{
			name: "same file referenced again next to a reference is not a cycle",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json", "key": "a"}, "$add": {"b": {"$ref": {"path": "other.json", "key": "b"}}}}`,
				"other.json": `{"a": {"x": 1}, "b": {"y": 2}}`,
			},
			want: `{"x": 1, "b": {"y": 2}}`,
		},
		{
			name: "string reference to a whole file",
			files: map[string]string{
				"main.json":  `{"a": {"$ref": "other.json"}, "b": {"$ref": "other.json#"}}`,
				"other.json": `{"x": 1}`,
			},
			want: `{"a": {"x": 1}, "b": {"x": 1}}`,
		},
		{
			name: "string reference to a nested value",
			files: map[string]string{
				"main.json":  `{"a": {"$ref": "other.json#/s/list/1"}}`,
				"other.json": `{"s": {"list": [0, {"x": 1}]}}`,
			},
			want: `{"a": {"x": 1}}`,
		},
		{
			name: "string reference with directives",
			files: map[string]string{
				"main.json":  `{"$ref": "other.json#/s/http", "$override": {"host": "b"}, "$add": {"tls": true}, "$delete": ["port"]}`,
				"other.json": `{"s": {"http": {"host": "a", "port": 1}}}`,
			},
			want: `{"host": "b", "tls": true}`,
		},
		{
			name: "string reference with escaped characters",
			files: map[string]string{
				"main.json":    `[{"$ref": "my%20file.json#/a~1b"}, {"$ref": "my%20file.json#/m~0n"}, {"$ref": "my%20file.json#/c%20d"}, {"$ref": "my%20file.json#/~01"}]`,
				"my file.json": `{"a/b": 1, "m~n": 2, "c d": 3, "~1": 4}`,
			},
			want: `[1, 2, 3, 4]`,
		},
		{
			name: "object reference key is not a pointer",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json", "key": "/a/b"}}`,
				"other.json": `{"/a/b": {"x": 1}, "a": {"b": {"x": 2}}}`,
			},
			want: `{"x": 1}`,
		},
		{
			name: "references to values that are not objects",
			files: map[string]string{
				"main.json":  `{"list": {"$ref": "other.json#/list"}, "s": {"$ref": {"path": "other.json", "key": "s"}}, "n": {"$ref": "other.json#/n"}, "t": {"$ref": "other.json#/t"}, "z": {"$ref": "other.json#/z"}}`,
				"other.json": `{"list": [1, {"$ref": "#/o"}], "o": {"x": 1}, "s": "text", "n": 5, "t": true, "z": null}`,
			},
			want: `{"list": [1, {"x": 1}], "s": "text", "n": 5, "t": true, "z": null}`,
		},
		{
			name: "files with a top-level array",
			files: map[string]string{
				"main.json": `[{"$ref": "list.json#/0"}, {"$ref": "list.json#/1"}]`,
				"list.json": `[{"x": 1}, [1, 2]]`,
			},
			want: `[{"x": 1}, [1, 2]]`,
		},
		{
			name: "override and add with referenced values",
			files: map[string]string{
				"main.json":  `{"$ref": "other.json#/o", "$override": {"a": {"$ref": "other.json#/list"}}, "$add": {"b": {"$ref": "other.json#/s"}}}`,
				"other.json": `{"o": {"a": 0}, "list": [1, 2], "s": "text"}`,
			},
			want: `{"a": [1, 2], "b": "text"}`,
		},
		{
			name: "references within the same file",
			files: map[string]string{
				"main.json": `{"defaults": {"t": 1, "r": 2}, "a": {"$ref": "#/defaults"}, "b": {"$ref": "#/defaults", "$override": {"t": 5}}}`,
			},
			want: `{"defaults": {"t": 1, "r": 2}, "a": {"t": 1, "r": 2}, "b": {"t": 5, "r": 2}}`,
		},
		{
			name: "object reference to another key of the same file",
			files: map[string]string{
				"main.json": `{"a": {"x": 1}, "b": {"$ref": {"path": "main.json", "key": "a"}}}`,
			},
			want: `{"a": {"x": 1}, "b": {"x": 1}}`,
		},
		{
			name: "chain of references within the same file",
			files: map[string]string{
				"main.json": `{"a": {"$ref": "#/b"}, "b": {"$ref": "#/c"}, "c": {"x": 1}}`,
			},
			want: `{"a": {"x": 1}, "b": {"x": 1}, "c": {"x": 1}}`,
		},
		{
			name: "same-file references of a referenced file stay in that file",
			files: map[string]string{
				"main.json":      `{"d": "main", "a": {"$ref": "sub/other.json#/a"}}`,
				"sub/other.json": `{"d": "other", "a": {"v": {"$ref": "#/d"}}}`,
			},
			want: `{"d": "main", "a": {"v": "other"}}`,
		},
		{
			name: "files referencing different parts of each other",
			files: map[string]string{
				"main.json":  `{"a": {"x": 1}, "b": {"$ref": "other.json#/c"}}`,
				"other.json": `{"c": {"$ref": "main.json#/a"}}`,
			},
			want: `{"a": {"x": 1}, "b": {"x": 1}}`,
		},
		{
			name: "references see the file before modifications",
			files: map[string]string{
				"main.json": `{"a": {"x": 1}, "b": {"$ref": "#/a"}, "$override": {"a": {"x": 2}}}`,
			},
			want: `{"a": {"x": 2}, "b": {"x": 1}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, tt.files)

			got, err := FetchDereferencedJson(filepath.Join(dir, "main.json"))
			if err != nil {
				t.Fatal(err)
			}
			assertJSONEqual(t, got, tt.want)
		})
	}
}

func TestFetchDereferencedJsonPreservesLargeNumbers(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.json":  `{"$ref": {"path": "other.json"}}`,
		"other.json": `{"id":9007199254740993}`,
	})

	got, err := FetchDereferencedJson(filepath.Join(dir, "main.json"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":9007199254740993}`; string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestFetchDereferencedJsonErrors(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name:    "missing main file",
			files:   map[string]string{},
			wantErr: "main.json",
		},
		{
			name: "invalid json names the file",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json"}}`,
				"other.json": `{"a": `,
			},
			wantErr: "other.json",
		},
		{
			name:    "trailing data",
			files:   map[string]string{"main.json": `{"a": 1} {"b": 2}`},
			wantErr: "main.json",
		},
		{
			name: "cycle",
			files: map[string]string{
				"main.json":  `{"a": {"$ref": {"path": "other.json"}}}`,
				"other.json": `{"b": {"$ref": {"path": "main.json"}}}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name: "cycle through an array",
			files: map[string]string{
				"main.json":  `{"a": [{"$ref": {"path": "other.json"}}]}`,
				"other.json": `{"b": [{"$ref": {"path": "main.json"}}]}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name:    "ref is neither a string nor an object",
			files:   map[string]string{"main.json": `{"$ref": 1}`},
			wantErr: "invalid reference data",
		},
		{
			name:    "ref without path",
			files:   map[string]string{"main.json": `{"$ref": {"key": "a"}}`},
			wantErr: "'path'",
		},
		{
			name: "ref key is not a string",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json", "key": 1}}`,
				"other.json": `{"a": {}}`,
			},
			wantErr: "'key'",
		},
		{
			name: "ref key not found",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json", "key": "b"}}`,
				"other.json": `{"a": {}}`,
			},
			wantErr: "not found",
		},
		{
			name: "same-file cycle",
			files: map[string]string{
				"main.json": `{"a": {"$ref": "#/b"}, "b": {"$ref": "#/a"}}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name: "reference to itself",
			files: map[string]string{
				"main.json": `{"a": {"$ref": "#/a"}}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name: "reference to an ancestor",
			files: map[string]string{
				"main.json": `{"a": {"b": [{"$ref": "#/a"}]}}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name: "reference to the current file",
			files: map[string]string{
				"main.json": `{"a": {"$ref": "#"}}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name: "cycle between parts of two files",
			files: map[string]string{
				"main.json":  `{"a": {"$ref": "other.json#/b"}}`,
				"other.json": `{"b": {"$ref": "main.json#/a"}}`,
			},
			wantErr: "cyclic reference",
		},
		{
			name: "pointer not found",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a/c"}, "a": {"b": 1}}`,
			},
			wantErr: "/a/c not found in file",
		},
		{
			name: "pointer through a scalar",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a/b"}, "a": 1}`,
			},
			wantErr: "not found",
		},
		{
			name: "array index out of range",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a/2"}, "a": [0, 1]}`,
			},
			wantErr: "not found",
		},
		{
			name: "array index with a leading zero",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a/01"}, "a": [0, 1]}`,
			},
			wantErr: "not found",
		},
		{
			name: "negative array index",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a/-1"}, "a": [0, 1]}`,
			},
			wantErr: "not found",
		},
		{
			name: "pointer without a leading slash",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#a"}, "a": 1}`,
			},
			wantErr: "start with '/'",
		},
		{
			name: "pointer with an invalid escape",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a~2"}}`,
			},
			wantErr: "~0",
		},
		{
			name: "invalid percent encoding",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "a%zz.json"}}`,
			},
			wantErr: "invalid $ref",
		},
		{
			name: "remote reference",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "https://example.com/a.json"}}`,
			},
			wantErr: "only references to local files",
		},
		{
			name: "directive next to a reference to an array",
			files: map[string]string{
				"main.json": `{"x": {"$ref": "#/a", "$add": {"b": 1}}, "a": [1]}`,
			},
			wantErr: "next to $ref",
		},
		{
			name:    "delete list with a non-string key",
			files:   map[string]string{"main.json": `{"a": 1, "$delete": [1]}`},
			wantErr: "$delete",
		},
		{
			name:    "nested delete list with a non-string key",
			files:   map[string]string{"main.json": `{"a": {"b": 1}, "$delete": {"a": [1]}}`},
			wantErr: "$delete",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("panicked: %v", r)
				}
			}()

			dir := writeFiles(t, tt.files)

			got, err := FetchDereferencedJson(filepath.Join(dir, "main.json"))
			if err == nil {
				t.Fatalf("expected an error, got %s", got)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestGenerateDereferencedJson(t *testing.T) {
	files := map[string]string{
		"main.json":  `{"$ref": {"path": "other.json"}}`,
		"other.json": `{"a": 1}`,
	}

	t.Run("next to the input file by default", func(t *testing.T) {
		dir := writeFiles(t, files)

		if err := GenerateDereferencedJson(filepath.Join(dir, "main.json")); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(filepath.Join(dir, "output_main.json"))
		if err != nil {
			t.Fatal(err)
		}
		assertJSONEqual(t, got, `{"a": 1}`)
	})

	t.Run("in a custom directory that does not exist yet", func(t *testing.T) {
		dir := writeFiles(t, files)
		outputDir := filepath.Join(dir, "build", "json")

		err := GenerateDereferencedJson(filepath.Join(dir, "main.json"), WithOutputDirectoryPath(outputDir))
		if err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(filepath.Join(outputDir, "output_main.json"))
		if err != nil {
			t.Fatal(err)
		}
		assertJSONEqual(t, got, `{"a": 1}`)
	})
}

func TestStrictMode(t *testing.T) {
	const other = `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`

	// wantErrs is empty if the input is valid in strict mode
	tests := []struct {
		name     string
		main     string
		want     string
		wantErrs []string
	}{
		{
			name: "directives that all have an effect",
			main: `{
				"$ref": "other.json",
				"extra": true,
				"$override": {"a": 2, "n": {"x": 3}},
				"$add": {"b": 1, "n": {"z": 4}},
				"$delete": {"n": ["y"]}
			}`,
			want: `{"a": 2, "b": 1, "n": {"x": 3, "z": 4}, "list": [1], "extra": true}`,
		},
		{
			name: "delete of an added key",
			main: `{"$ref": "other.json#/n", "$add": {"z": 1}, "$delete": ["z", "x"]}`,
			want: `{"y": 2}`,
		},
		{
			name:     "override of a missing key",
			main:     `{"$ref": "other.json", "$override": {"b": 2}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"main.json", "$override of /b which does not exist"},
		},
		{
			name:     "override of a missing nested key",
			main:     `{"$ref": "other.json", "$override": {"n": {"z": 2}}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"$override of /n/z which does not exist"},
		},
		{
			name:     "add of an existing key",
			main:     `{"$ref": "other.json", "$add": {"n": {"x": 5}}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"$add of /n/x which already exists"},
		},
		{
			name:     "delete of a missing key",
			main:     `{"$ref": "other.json", "$delete": ["b"]}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"$delete of /b which does not exist"},
		},
		{
			name:     "delete of a missing nested key",
			main:     `{"$ref": "other.json", "$delete": {"n": ["z"]}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"$delete of /n/z which does not exist"},
		},
		{
			name:     "delete inside a value that is not an object",
			main:     `{"$ref": "other.json", "$delete": {"list": ["x"]}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"$delete in /list which is not an existing object"},
		},
		{
			name:     "delete with an unusable value",
			main:     `{"$ref": "other.json", "$delete": {"n": "x"}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"$delete value for /n is neither a list nor an object"},
		},
		{
			name:     "key replaced by the referenced value",
			main:     `{"$ref": "other.json#/n", "x": 5}`,
			want:     `{"x": 1, "y": 2}`,
			wantErrs: []string{"/x next to $ref is replaced"},
		},
		{
			name:     "unknown key in a reference",
			main:     `{"$ref": {"path": "other.json", "kye": "n"}}`,
			want:     `{"a": 1, "n": {"x": 1, "y": 2}, "list": [1]}`,
			wantErrs: []string{"unknown key in $ref"},
		},
		{
			name:     "unknown key in a reference to an array",
			main:     `{"l": {"$ref": {"path": "other.json", "key": "list", "kye": "n"}}}`,
			want:     `{"l": [1]}`,
			wantErrs: []string{"unknown key in $ref"},
		},
		{
			name:     "all problems of an object are reported in a stable order",
			main:     `{"$ref": "other.json#/n", "$override": {"c": 1, "b": 1}, "$add": {"x": 1}, "$delete": ["d"]}`,
			want:     `{"x": 1, "y": 2}`,
			wantErrs: []string{"$add of /x which already exists; $delete of /d which does not exist; $override of /b which does not exist; $override of /c which does not exist"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"main.json": tt.main, "other.json": other})
			path := filepath.Join(dir, "main.json")

			got, err := FetchDereferencedJson(path)
			if err != nil {
				t.Fatalf("without strict mode: %v", err)
			}
			assertJSONEqual(t, got, tt.want)

			got, err = FetchDereferencedJson(path, WithStrictMode())
			if len(tt.wantErrs) == 0 {
				if err != nil {
					t.Fatalf("with strict mode: %v", err)
				}
				assertJSONEqual(t, got, tt.want)
				return
			}
			if err == nil {
				t.Fatalf("expected an error in strict mode, got %s", got)
			}
			for _, want := range tt.wantErrs {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestStrictModeNamesTheReferencedFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.json":  `{"a": {"$ref": "other.json"}}`,
		"other.json": `{"x": 1, "$delete": ["y"]}`,
	})

	_, err := FetchDereferencedJson(filepath.Join(dir, "main.json"), WithStrictMode())
	if err == nil || !strings.Contains(err.Error(), "other.json") {
		t.Errorf("expected an error naming other.json, got %v", err)
	}
}

func TestGenerateDereferencedJsonStrictMode(t *testing.T) {
	dir := writeFiles(t, map[string]string{"main.json": `{"a": 1, "$override": {"b": 2}}`})
	outputDir := filepath.Join(dir, "build")

	err := GenerateDereferencedJson(filepath.Join(dir, "main.json"), WithStrictMode(), WithOutputDirectoryPath(outputDir))
	if err == nil {
		t.Fatal("expected an error in strict mode")
	}
	if _, err := os.Stat(outputDir); !os.IsNotExist(err) {
		t.Errorf("nothing should be written on error, stat returned %v", err)
	}
}
