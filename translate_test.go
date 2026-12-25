package main

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// Every text in the code has a translation, and there are no translations that are not used.
func TestTranslations(t *testing.T) {
	texts := map[string]bool{}
	for file, pattern := range map[string]string{"window.go": `tr\("([^"]+)"\)`, "converter/converter.go": `Status = "([^"]+)"`} {
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range regexp.MustCompile(pattern).FindAllStringSubmatch(string(code), -1) {
			texts[match[1]] = true
		}
	}
	for _, l := range languages[1:] {
		data, err := translationFiles.ReadFile("translations/" + l.code + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var translated map[string]string
		if err := json.Unmarshal(data, &translated); err != nil {
			t.Fatal(err)
		}
		for text := range texts {
			if translated[text] == "" {
				t.Errorf("%s: no translation of %q", l.code, text)
			}
		}
		for text := range translated {
			if !texts[text] {
				t.Errorf("%s: %q is not used", l.code, text)
			}
		}
	}
}
