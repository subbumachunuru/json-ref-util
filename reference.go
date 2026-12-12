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
)

type OutputDirectoryData struct {
	outputDirectoryPath *string
}

type OutputDirectoryDataOption func(field OutputDirectoryData)

// WithOutputDirectoryPath sets the directory GenerateDereferencedJson writes to.
// The directory is created if it does not exist.
func WithOutputDirectoryPath(outputDirectoryPath string) OutputDirectoryDataOption {
	return func(r OutputDirectoryData) {
		*r.outputDirectoryPath = outputDirectoryPath
	}
}

// FetchDereferencedJson reads the JSON file at filePath, resolves its $ref, $override,
// $add and $delete directives and returns the resulting JSON.
func FetchDereferencedJson(filePath string) ([]byte, error) {
	jsonMap, err := dereferenceFile(filePath)
	if err != nil {
		return nil, err
	}

	return json.Marshal(jsonMap)
}

// GenerateDereferencedJson resolves the JSON file at filePath like FetchDereferencedJson
// and writes the result to a file named "output_<input file name>". The file is written
// next to the input file unless WithOutputDirectoryPath is given.
func GenerateDereferencedJson(filePath string, options ...OutputDirectoryDataOption) error {

	outputDirectoryData := OutputDirectoryData{
		outputDirectoryPath: new(string),
	}

	for _, option := range options {
		option(outputDirectoryData)
	}

	jsonMap, err := dereferenceFile(filePath)
	if err != nil {
		return err
	}

	var outputDirectoryPath string
	if *outputDirectoryData.outputDirectoryPath != "" {
		outputDirectoryPath = *outputDirectoryData.outputDirectoryPath
	} else {
		outputDirectoryPath = filepath.Dir(filePath)
	}

	return generateUpdatedJson(filepath.Base(filePath), outputDirectoryPath, jsonMap)
}

// dereferenceFile parses the JSON file at filePath and resolves all of its references
func dereferenceFile(filePath string) (map[string]interface{}, error) {
	jsonMap := make(map[string]interface{})

	if err := parseJsonFile(filePath, &jsonMap); err != nil {
		return nil, err
	}

	if err := resolveReferences(jsonMap, filepath.Dir(filePath), []string{filepath.Clean(filePath)}); err != nil {
		return nil, err
	}

	return jsonMap, nil
}

func parseJsonFile(filePath string, jsonMap interface{}) error {
	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(fileContent))
	// Keep numbers as written, decoding them to float64 corrupts large integers
	decoder.UseNumber()

	if err := decoder.Decode(jsonMap); err != nil {
		return fmt.Errorf("error parsing json file %s: %w", filePath, err)
	}

	// Unlike json.Unmarshal, the decoder stops after the first value
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("error parsing json file %s: unexpected data after top-level value", filePath)
	}

	return nil
}

// resolveNestedReferences resolves references in value if it is an object or an array
func resolveNestedReferences(value interface{}, basePath string, referencedFiles []string) error {
	switch typedValue := value.(type) {
	case map[string]interface{}:
		return resolveReferences(typedValue, basePath, referencedFiles)
	case []interface{}:
		for _, element := range typedValue {
			if err := resolveNestedReferences(element, basePath, referencedFiles); err != nil {
				return err
			}
		}
	}

	return nil
}

// resolveReferences function resolves references to other JSON files.
// referencedFiles is the chain of files leading to data, used to detect cycles.
func resolveReferences(data interface{}, basePath string, referencedFiles []string) error {
	dataMap, ok := data.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid json data, jsonData = %v", data)
	}

	// Check for references
	if refData, exists := dataMap["$ref"]; exists {
		refValue, ok := refData.(map[string]interface{})
		if !ok {
			return fmt.Errorf("invalid reference data, refData = %v", refData)
		}

		// File and key reference
		refPath, pathExists := refValue["path"].(string)

		if !pathExists {
			return fmt.Errorf("$ref must have 'path' value, refvalue = %v", refValue)
		}

		refKeyData, keyExists := refValue["key"]
		refKey, ok := refKeyData.(string)
		if keyExists && !ok {
			return fmt.Errorf("$ref 'key' must be a string, refvalue = %v", refValue)
		}

		refFilePath := filepath.Join(basePath, refPath)
		if slices.Contains(referencedFiles, refFilePath) {
			return fmt.Errorf("cyclic reference detected, referencedFiles = %v, duplicateFilePath = %s", referencedFiles, refFilePath)
		}

		refFileData := make(map[string]interface{})
		var referencedValue interface{}

		if err := parseJsonFile(refFilePath, &refFileData); err != nil {
			return err
		}

		if keyExists {
			var found bool
			// Extract the specific key from the referenced file
			referencedValue, found = refFileData[refKey]
			if !found {
				return fmt.Errorf("invalid referencing, referenced key %s not found in file %s", refKey, refPath)
			}
		} else {
			referencedValue = refFileData
		}

		// Recursively resolve references in the referenced file. The file is only added to the
		// chain for the referenced value, other keys in the main data may reference it again.
		refChain := append(slices.Clone(referencedFiles), refFilePath)
		if err := resolveReferences(referencedValue, filepath.Dir(refFilePath), refChain); err != nil {
			return err
		}

		// Replace the $ref with the referenced value
		delete(dataMap, "$ref")
		referencedData, ok := referencedValue.(map[string]interface{})
		if !ok {
			return fmt.Errorf("json format of referenced value is invalid, referencedValue = %v", referencedValue)
		}

		for key, value := range referencedData {
			dataMap[key] = value
		}
	}

	// Process other keys in the main data
	for _, value := range dataMap {
		// Recursively resolve references in nested maps and arrays
		if err := resolveNestedReferences(value, basePath, referencedFiles); err != nil {
			return err
		}
	}

	// Check for overrides
	if overrideData, exists := dataMap["$override"]; exists {
		if err := override(dataMap, overrideData); err != nil {
			return err
		}

		// Remove the $override key from the main data
		delete(dataMap, "$override")
	}

	// Check for additions
	if addData, exists := dataMap["$add"]; exists {
		if err := add(dataMap, addData); err != nil {
			return err
		}

		// Remove the $add key from the main data
		delete(dataMap, "$add")
	}

	// Check for deletions
	if deleteData, exists := dataMap["$delete"]; exists {
		if err := remove(dataMap, deleteData); err != nil {
			return err
		}

		// Remove the $delete key from the main data
		delete(dataMap, "$delete")
	}

	return nil
}

func override(data map[string]interface{}, overrideData interface{}) error {
	overrideDataMap, ok := overrideData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid $override value, overrideData = %v", overrideData)
	}

	// Apply overrides
	for key, value := range overrideDataMap {
		dataMap, ok1 := data[key].(map[string]interface{})
		nestedMap, ok2 := value.(map[string]interface{})
		if ok1 && ok2 {
			// Recursively apply overrides in nested maps
			if err := override(dataMap, nestedMap); err != nil {
				return err
			}
		} else if _, ok := data[key]; ok {
			data[key] = value
		}
	}

	return nil
}

func add(data map[string]interface{}, addData interface{}) error {
	addDataMap, ok := addData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid $add value, addData = %v", addData)
	}

	// Apply additions
	for key, value := range addDataMap {
		dataMap, ok1 := data[key].(map[string]interface{})
		nestedMap, ok2 := value.(map[string]interface{})
		if ok1 && ok2 {
			// Recursively apply additions in nested maps
			if err := add(dataMap, nestedMap); err != nil {
				return err
			}
		} else if _, ok := data[key]; !ok {
			data[key] = value
		}
	}

	return nil
}

func remove(data map[string]interface{}, deleteData interface{}) error {

	if deletableKeys, ok := deleteData.([]interface{}); ok {
		return removeKeys(data, deletableKeys)
	}

	deleteDataMap, ok := deleteData.(map[string]interface{})
	if !ok {
		return fmt.Errorf("invalid $delete value, deleteData = %v", deleteData)
	}

	// Apply deletions
	for key, value := range deleteDataMap {
		dataMap, ok1 := data[key].(map[string]interface{})
		nestedMap, ok2 := value.(map[string]interface{})
		if ok1 && ok2 {
			// Recursively apply deletions in nested maps
			if err := remove(dataMap, nestedMap); err != nil {
				return err
			}
		} else if ok1 && !ok2 {
			deletableKeys, ok := value.([]interface{})
			if ok {
				if err := removeKeys(dataMap, deletableKeys); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func removeKeys(data map[string]interface{}, deletableKeys []interface{}) error {
	for _, deletableKey := range deletableKeys {
		key, ok := deletableKey.(string)
		if !ok {
			return fmt.Errorf("invalid $delete value, keys must be strings, key = %v", deletableKey)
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
