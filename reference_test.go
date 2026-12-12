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
			name:    "ref is not an object",
			files:   map[string]string{"main.json": `{"$ref": "other.json"}`},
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
			name: "referenced value is not an object",
			files: map[string]string{
				"main.json":  `{"$ref": {"path": "other.json", "key": "a"}}`,
				"other.json": `{"a": [1, 2]}`,
			},
			wantErr: "invalid",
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
