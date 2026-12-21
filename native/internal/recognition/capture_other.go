//go:build !windows || (!amd64 && !arm64)

package recognition

import (
	"context"
	"errors"
)

const Available = false

func captureSource(context.Context, Source, func([]float32, int)) error {
	return errors.New("audio capture is unavailable on this platform")
}
