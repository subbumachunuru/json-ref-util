package jsonrefutil

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// OutputDirectoryData holds the settings changed by options
type OutputDirectoryData struct {
	outputDirectoryPath *string
	strict              *bool
}

type OutputDirectoryDataOption func(field OutputDirectoryData)

// Option changes how FetchDereferencedJson and GenerateDereferencedJson work
type Option = OutputDirectoryDataOption

func applyOptions(options []Option) OutputDirectoryData {
	settings := OutputDirectoryData{
		outputDirectoryPath: new(string),
		strict:              new(bool),
	}

	for _, option := range options {
		option(settings)
	}

	return settings
}

// WithOutputDirectoryPath sets the directory GenerateDereferencedJson writes to.
// The directory is created if it does not exist. FetchDereferencedJson ignores this option.
func WithOutputDirectoryPath(outputDirectoryPath string) Option {
	return func(r OutputDirectoryData) {
		*r.outputDirectoryPath = outputDirectoryPath
	}
}

// WithStrictMode reports an error for everything that is silently ignored by default, such as
// an $override or $delete of a key that does not exist or an $add of a key that does.
func WithStrictMode() Option {
	return func(r OutputDirectoryData) {
		*r.strict = true
	}
}

// FetchDereferencedJson reads the JSON file at filePath, resolves its $ref, $override,
// $add and $delete directives and returns the resulting JSON.
func FetchDereferencedJson(filePath string, options ...Option) ([]byte, error) {
	settings := applyOptions(options)

	resolvedJson, err := dereferenceFile(filePath, *settings.strict)
	if err != nil {
		return nil, err
	}

	return json.Marshal(resolvedJson)
}

// GenerateDereferencedJson resolves the JSON file at filePath like FetchDereferencedJson
// and writes the result to a file named "output_<input file name>". The file is written
// next to the input file unless WithOutputDirectoryPath is given.
func GenerateDereferencedJson(filePath string, options ...Option) error {
	settings := applyOptions(options)

	resolvedJson, err := dereferenceFile(filePath, *settings.strict)
	if err != nil {
		return err
	}

	var outputDirectoryPath string
	if *settings.outputDirectoryPath != "" {
		outputDirectoryPath = *settings.outputDirectoryPath
	} else {
		outputDirectoryPath = filepath.Dir(filePath)
	}

	return generateUpdatedJson(filepath.Base(filePath), outputDirectoryPath, resolvedJson)
}

// dereferenceFile parses the JSON file at filePath and resolves all of its references
func dereferenceFile(filePath string, strict bool) (interface{}, error) {
	filePath = filepath.Clean(filePath)
	r := resolver{documents: make(map[string]interface{}), strict: strict}

	document, err := r.load(filePath)
	if err != nil {
		return nil, err
	}

	return r.resolve(document, filePath, []string{filePath})
}

func parseJsonFile(filePath string, document interface{}) error {
	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(fileContent))
	// Keep numbers as written, decoding them to float64 corrupts large integers
	decoder.UseNumber()

	if err := decoder.Decode(document); err != nil {
		return fmt.Errorf("error parsing json file %s: %w", filePath, err)
	}

	// Unlike json.Unmarshal, the decoder stops after the first value
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("error parsing json file %s: unexpected data after top-level value", filePath)
	}

	return nil
}

// resolver resolves the references of one JSON file and the files it refers to
type resolver struct {
	// documents holds the parsed files by path. They are never modified, so that a file
	// can be referenced several times and references always see it as written.
	documents map[string]interface{}
	// strict reports input that has no effect as an error instead of ignoring it
	strict bool
}

// load returns the parsed content of the file at filePath, reading it on first use
func (r resolver) load(filePath string) (interface{}, error) {
	if document, ok := r.documents[filePath]; ok {
		return document, nil
	}

	var document interface{}
	if err := parseJsonFile(filePath, &document); err != nil {
		return nil, err
	}
	r.documents[filePath] = document

	return document, nil
}

// resolve returns a copy of value, which is part of the file at filePath, with all directives
// applied. refChain lists the references leading to value and is used to detect cycles.
func (r resolver) resolve(value interface{}, filePath string, refChain []string) (interface{}, error) {
	switch typedValue := value.(type) {
	case map[string]interface{}:
		return r.resolveObject(typedValue, filePath, refChain)
	case []interface{}:
		resolvedArray := make([]interface{}, len(typedValue))
		for i, element := range typedValue {
			resolvedElement, err := r.resolve(element, filePath, refChain)
			if err != nil {
				return nil, err
			}
			resolvedArray[i] = resolvedElement
		}
		return resolvedArray, nil
	}

	return value, nil
}

// resolveReference returns the resolved value that the $ref value refData points to
func (r resolver) resolveReference(refData interface{}, filePath string, refChain []string) (interface{}, error) {
	target, err := parseRef(refData)
	if err != nil {
		return nil, err
	}

	if refMap, ok := refData.(map[string]interface{}); ok && r.strict {
		for key := range refMap {
			if key != "path" && key != "key" {
				return nil, fmt.Errorf("input without effect in file %s: unknown key in $ref, refvalue = %v", filePath, refMap)
			}
		}
	}

	refFilePath := filePath
	if target.path != "" {
		refFilePath = filepath.Join(filepath.Dir(filePath), target.path)
	}

	location := refFilePath
	if len(target.tokens) > 0 {
		location += "#" + formatPointer(target.tokens)
	}
	if slices.Contains(refChain, location) {
		return nil, fmt.Errorf("cyclic reference detected, %s -> %s", strings.Join(refChain, " -> "), location)
	}

	document, err := r.load(refFilePath)
	if err != nil {
		return nil, err
	}

	referencedValue, found := lookup(document, target.tokens)
	if !found {
		return nil, fmt.Errorf("invalid referencing, %s not found in file %s", formatPointer(target.tokens), refFilePath)
	}

	return r.resolve(referencedValue, refFilePath, append(slices.Clone(refChain), location))
}

func (r resolver) resolveObject(data map[string]interface{}, filePath string, refChain []string) (interface{}, error) {
	dataMap := make(map[string]interface{}, len(data))
	var ignored ignoredInput

	// Check for references
	if refData, exists := data["$ref"]; exists {
		referencedValue, err := r.resolveReference(refData, filePath, refChain)
		if err != nil {
			return nil, err
		}

		referencedMap, ok := referencedValue.(map[string]interface{})
		if !ok {
			if len(data) > 1 {
				return nil, fmt.Errorf("invalid keys next to $ref %v, they require the referenced value to be an object", refData)
			}
			return referencedValue, nil
		}
		dataMap = referencedMap
	}

	// Process other keys in the main data, keys of the referenced value take precedence
	for key, value := range data {
		if key == "$ref" {
			continue
		}
		if _, exists := dataMap[key]; exists {
			ignored.add("%s next to $ref is replaced by the referenced value", formatPointer([]string{key}))
			continue
		}

		resolvedValue, err := r.resolve(value, filePath, refChain)
		if err != nil {
			return nil, err
		}
		dataMap[key] = resolvedValue
	}

	if err := applyModifications(dataMap, &ignored); err != nil {
		return nil, err
	}

	if r.strict && len(ignored) > 0 {
		// Map iteration order is random, keep the error message stable
		slices.Sort(ignored)
		return nil, fmt.Errorf("input without effect in file %s: %s", filePath, strings.Join(ignored, "; "))
	}

	return dataMap, nil
}

// ignoredInput collects descriptions of input that has no effect
type ignoredInput []string

func (i *ignoredInput) add(format string, args ...interface{}) {
	*i = append(*i, fmt.Sprintf(format, args...))
}

// applyModifications applies and removes the $override, $add and $delete keys of dataMap
func applyModifications(dataMap map[string]interface{}, ignored *ignoredInput) error {
	// Check for overrides
	if overrideData, exists := dataMap["$override"]; exists {
		if err := override(dataMap, overrideData, nil, ignored); err != nil {
			return err
		}

		// Remove the $override key from the main data
		delete(dataMap, "$override")
	}

	// Check for additions
	if addData, exists := dataMap["$add"]; exists {
		if err := add(dataMap, addData, nil, ignored); err != nil {
			return err
		}

		// Remove the $add key from the main data
		delete(dataMap, "$add")
	}

	// Check for deletions
	if deleteData, exists := dataMap["$delete"]; exists {
		if err := remove(dataMap, deleteData, nil, ignored); err != nil {
			return err
		}

		// Remove the $delete key from the main data
		delete(dataMap, "$delete")
	}

	return nil
}

// override replaces existing keys of data, path leads from the modified object to data
func override(data map[string]interface{}, overrideData interface{}, path []string, ignored *ignoredInput) error {
	overrideDataMap, ok := overrideData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid $override value, overrideData = %v", overrideData)
	}

	// Apply overrides
	for key, value := range overrideDataMap {
		keyPath := append(slices.Clone(path), key)
		dataMap, ok1 := data[key].(map[string]interface{})
		nestedMap, ok2 := value.(map[string]interface{})
		if ok1 && ok2 {
			// Recursively apply overrides in nested maps
			if err := override(dataMap, nestedMap, keyPath, ignored); err != nil {
				return err
			}
		} else if _, ok := data[key]; ok {
			data[key] = value
		} else {
			ignored.add("$override of %s which does not exist", formatPointer(keyPath))
		}
	}

	return nil
}

// add creates missing keys of data, path leads from the modified object to data
func add(data map[string]interface{}, addData interface{}, path []string, ignored *ignoredInput) error {
	addDataMap, ok := addData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid $add value, addData = %v", addData)
	}

	// Apply additions
	for key, value := range addDataMap {
		keyPath := append(slices.Clone(path), key)
		dataMap, ok1 := data[key].(map[string]interface{})
		nestedMap, ok2 := value.(map[string]interface{})
		if ok1 && ok2 {
			// Recursively apply additions in nested maps
			if err := add(dataMap, nestedMap, keyPath, ignored); err != nil {
				return err
			}
		} else if _, ok := data[key]; !ok {
			data[key] = value
		} else {
			ignored.add("$add of %s which already exists", formatPointer(keyPath))
		}
	}

	return nil
}

// remove deletes keys of data, path leads from the modified object to data
func remove(data map[string]interface{}, deleteData interface{}, path []string, ignored *ignoredInput) error {

	if deletableKeys, ok := deleteData.([]interface{}); ok {
		return removeKeys(data, deletableKeys, path, ignored)
	}

	deleteDataMap, ok := deleteData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid $delete value, deleteData = %v", deleteData)
	}

	// Apply deletions
	for key, value := range deleteDataMap {
		keyPath := append(slices.Clone(path), key)

		dataMap, ok := data[key].(map[string]interface{})
		if !ok {
			ignored.add("$delete in %s which is not an existing object", formatPointer(keyPath))
			continue
		}

		switch value.(type) {
		case map[string]interface{}, []interface{}:
			// Recursively apply deletions in nested maps
			if err := remove(dataMap, value, keyPath, ignored); err != nil {
				return err
			}
		default:
			ignored.add("$delete value for %s is neither a list nor an object", formatPointer(keyPath))
		}
	}

	return nil
}

func removeKeys(data map[string]interface{}, deletableKeys []interface{}, path []string, ignored *ignoredInput) error {
	for _, deletableKey := range deletableKeys {
		key, ok := deletableKey.(string)
		if !ok {
			return fmt.Errorf("invalid $delete value, keys must be strings, key = %v", deletableKey)
		}

		if _, exists := data[key]; !exists {
			ignored.add("$delete of %s which does not exist", formatPointer(append(slices.Clone(path), key)))
		}
		delete(data, key)
	}

	return nil
}

func generateUpdatedJson(fileName, outputPath string, data interface{}) error {
	updatedJson, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		return err
	}

	if err = os.MkdirAll(outputPath, 0755); err != nil {
		return fmt.Errorf("error creating output directory %s: %w", outputPath, err)
	}

	outputFilePath := filepath.Join(outputPath, "output_"+fileName)
	if err = os.WriteFile(outputFilePath, updatedJson, 0644); err != nil {
		return fmt.Errorf("error writing updated json to file %s with error %w", outputFilePath, err)
	}

	return nil
}
