package iconlib

import (
	"embed"
	"encoding/json"
)

//go:embed manifest.json icons/*.svg
var assets embed.FS

type Icon struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Keywords []string `json:"keywords"`
	Category string   `json:"category"`
}

func Manifest() []Icon {
	data, _ := assets.ReadFile("manifest.json")
	var result []Icon
	_ = json.Unmarshal(data, &result)
	return result
}
func SVG(id string) ([]byte, error) { return assets.ReadFile("icons/" + id + ".svg") }
