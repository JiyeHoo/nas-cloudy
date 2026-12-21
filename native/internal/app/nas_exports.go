package app

import (
	"context"
	"strings"
)

type nasExport struct {
	Name string
	Data []byte
}

func exportNASFiles(files ...nasExport) (string, error) {
	var result struct{ Paths []string }
	err := nasRequest(context.Background(), "POST", "api/exports", map[string]any{"files": files}, &result)
	return strings.Join(result.Paths, "；"), err
}
