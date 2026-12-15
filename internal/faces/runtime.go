package faces

import (
	"fmt"
	"sync"

	ort "github.com/yalue/onnxruntime_go"
)

var runtimeMu sync.Mutex

// InitRuntime starts ONNX Runtime once for the whole process.
func InitRuntime(libPath string) error {
	runtimeMu.Lock()
	defer runtimeMu.Unlock()

	if ort.IsInitialized() {
		return nil
	}
	if libPath != "" {
		ort.SetSharedLibraryPath(libPath)
	}
	if err := ort.InitializeEnvironment(); err != nil {
		return fmt.Errorf("initializing ONNX Runtime: %w", err)
	}
	// Privacy: never let the runtime send usage telemetry.
	if err := ort.DisableTelemetry(); err != nil {
		return fmt.Errorf("disabling ONNX Runtime telemetry: %w", err)
	}
	return nil
}

// SessionOptions asks for the GPU. Without one, or with a runtime built for the
// CPU only, the models run on every CPU core.
func SessionOptions() (*ort.SessionOptions, error) {
	options, err := ort.NewSessionOptions()
	if err != nil {
		return nil, fmt.Errorf("creating session options: %w", err)
	}
	if cuda, err := ort.NewCUDAProviderOptions(); err == nil {
		defer cuda.Destroy()
		// It fails on a machine without one: the CPU then does it.
		_ = options.AppendExecutionProviderCUDA(cuda)
	}
	return options, nil
}
