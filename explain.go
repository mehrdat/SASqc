package main

import (
	// embed lets us put a file inside the program (see go:embed below).
	// The "_" means we only need its side effect, not its names.
	_ "embed"
	// encoding/json reads JSON text into Go structs.
	"encoding/json"
	// strings has helpers like ToLower, Split, and Index.
	"strings"
)

// go:embed copies a file INTO the program when it is built.
// The line "//go:embed errors.json" (no space after //) tells the Go
// compiler: read errors.json now and store its bytes in the variable below.
// So the finished sasqc.exe needs no extra files: users copy one file only.
// To change the messages, edit errors.json and build the program again.
//
//go:embed errors.json
var errorsJSON []byte

// Explanation tells the user what a SAS message means and how to fix it.
// The `json:"..."` tags say which JSON field fills which Go field.
type Explanation struct {
	Pattern string `json:"pattern"` // text to look for; "*" means "any text here"
	Cause   string `json:"cause"`   // plain-English reason
	Fix     string `json:"fix"`     // what to do
	Example string `json:"example"` // short code example
}

// explanations holds all entries from errors.json, read once when the program starts.
var explanations = loadExplanations(errorsJSON)

// loadExplanations reads the JSON list of explanations.
func loadExplanations(data []byte) []Explanation {
	var list []Explanation
	// json.Unmarshal fills "list" from the JSON text.
	// errors.json is built into the program, so a mistake in it is a
	// programmer error: stop at once (the tests catch this before release).
	if err := json.Unmarshal(data, &list); err != nil {
		panic("errors.json is not valid JSON: " + err.Error())
	}
	return list
}

// explain returns the first explanation whose pattern matches the line, or nil.
func explain(line string) *Explanation {
	for i := range explanations {
		if matchPattern(line, explanations[i].Pattern) {
			// &explanations[i] is a pointer to the entry (nil means "none found").
			return &explanations[i]
		}
	}
	return nil
}

// matchPattern checks if the line contains the pattern, ignoring case.
// A "*" in the pattern matches any text, e.g. "Variable * not found"
// matches "ERROR: Variable AEDUR not found.".
func matchPattern(line, pattern string) bool {
	line = strings.ToLower(line)
	// Split the pattern at each "*": "variable * not found" -> ["variable ", " not found"].
	parts := strings.Split(strings.ToLower(pattern), "*")

	// Find each part in order, each one after the previous one.
	position := 0
	for _, part := range parts {
		index := strings.Index(line[position:], part)
		if index == -1 {
			return false
		}
		position += index + len(part)
	}
	return true
}
