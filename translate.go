package main

import (
	"embed"
	"encoding/json"
)

//go:embed translations
var translationFiles embed.FS

var languages = []struct{ code, menu string }{
	{"en", "English"},
	{"es", "Español"},
	{"fr", "Français"},
}

var translations map[string]string

// setLanguage chooses the language of tr. English is in the code; the others are in translations/<code>.json.
func setLanguage(code string) {
	translations = nil
	if data, err := translationFiles.ReadFile("translations/" + code + ".json"); err == nil {
		json.Unmarshal(data, &translations)
	}
}

// tr returns the text in the chosen language, or the English text if there is no translation.
func tr(text string) string {
	if t, ok := translations[text]; ok {
		return t
	}
	return text
}
