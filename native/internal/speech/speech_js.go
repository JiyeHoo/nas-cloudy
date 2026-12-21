package speech

import (
	"context"
	"errors"
	"path/filepath"
	"time"
)

// The desktop recognizer loads sherpa-onnx native libraries.
var ErrUnavailable = errors.New("当前浏览器无法运行本地语音转写")

func Available() bool           { return false }
func platform() string          { return "js-wasm" }
func libDir(root string) string { return filepath.Join(root, "sherpa-onnx-"+libVersion) }

const SampleRate = 16000

type Segment struct {
	Start, End time.Duration
	Text       string
}
type Source interface {
	SampleRate() int
	Channels() int
	Read([]float32) (int, error)
}
type Recognizer struct{}

func NewRecognizer(string) (*Recognizer, error) { return nil, ErrUnavailable }
func (*Recognizer) Close()                      {}
func (*Recognizer) Transcribe(context.Context, Source, time.Duration, time.Duration, func(Segment), func(time.Duration)) error {
	return ErrUnavailable
}
