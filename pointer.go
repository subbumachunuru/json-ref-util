package jsonrefutil

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// refTarget is the location a $ref points to
type refTarget struct {
	// path is the referenced file relative to the current one, empty for the current file itself
	path string
	// tokens are the object keys and array indexes leading to the referenced value,
	// empty for the whole file
	tokens []string
}

var (
	tokenEscaper   = strings.NewReplacer("~", "~0", "/", "~1")
	tokenUnescaper = strings.NewReplacer("~1", "/", "~0", "~")
)

// parseRef parses the value of a $ref, which is either a string such as
// "file.json#/a/b" or an object such as {"path": "file.json", "key": "a"}
func parseRef(refData interface{}) (refTarget, error) {
	switch refValue := refData.(type) {
	case string:
		return parseRefString(refValue)
	case map[string]interface{}:
		return parseRefObject(refValue)
	}

	return refTarget{}, fmt.Errorf("invalid reference data, refData = %v", refData)
}

func parseRefObject(refValue map[string]interface{}) (refTarget, error) {
	path, ok := refValue["path"].(string)
	if !ok || path == "" {
		return refTarget{}, fmt.Errorf("$ref must have 'path' value, refvalue = %v", refValue)
	}

	keyData, keyExists := refValue["key"]
	if !keyExists {
		return refTarget{path: path}, nil
	}

	key, ok := keyData.(string)
	if !ok {
		return refTarget{}, fmt.Errorf("$ref 'key' must be a string, refvalue = %v", refValue)
	}

	return refTarget{path: path, tokens: []string{key}}, nil
}

func parseRefString(ref string) (refTarget, error) {
	rawPath, rawPointer, _ := strings.Cut(ref, "#")

	if strings.Contains(rawPath, "://") {
		return refTarget{}, fmt.Errorf("invalid $ref %q, only references to local files are supported", ref)
	}

	path, err := url.PathUnescape(rawPath)
	if err != nil {
		return refTarget{}, fmt.Errorf("invalid $ref %q: %w", ref, err)
	}

	pointer, err := url.PathUnescape(rawPointer)
	if err != nil {
		return refTarget{}, fmt.Errorf("invalid $ref %q: %w", ref, err)
	}

	tokens, err := parsePointer(pointer)
	if err != nil {
		return refTarget{}, fmt.Errorf("invalid $ref %q: %w", ref, err)
	}

	return refTarget{path: path, tokens: tokens}, nil
}

// parsePointer splits a JSON Pointer (RFC 6901) into its unescaped tokens
func parsePointer(pointer string) ([]string, error) {
	if pointer == "" {
		return nil, nil
	}
	if !strings.HasPrefix(pointer, "/") {
		return nil, fmt.Errorf("the part after '#' must be empty or start with '/'")
	}

	tokens := strings.Split(pointer[1:], "/")
	for i, token := range tokens {
		// After removing the valid escapes no '~' may be left
		if strings.Contains(strings.NewReplacer("~0", "", "~1", "").Replace(token), "~") {
			return nil, fmt.Errorf("'~' must be written as '~0' in %q", token)
		}
		tokens[i] = tokenUnescaper.Replace(token)
	}

	return tokens, nil
}

// formatPointer is the inverse of parsePointer
func formatPointer(tokens []string) string {
	var pointer strings.Builder
	for _, token := range tokens {
		pointer.WriteString("/" + tokenEscaper.Replace(token))
	}

	return pointer.String()
}

// lookup returns the value the tokens lead to, starting at document
func lookup(document interface{}, tokens []string) (interface{}, bool) {
	value := document
	for _, token := range tokens {
		switch container := value.(type) {
		case map[string]interface{}:
			nested, ok := container[token]
			if !ok {
				return nil, false
			}
			value = nested
		case []interface{}:
			index, err := strconv.Atoi(token)
			// The comparison with Itoa rejects forms such as "01" and "+1"
			if err != nil || strconv.Itoa(index) != token || index < 0 || index >= len(container) {
				return nil, false
			}
			value = container[index]
		default:
			return nil, false
		}
	}

	return value, true
}
