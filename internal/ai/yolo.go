package ai

import (
	"errors"
	"fmt"
	"image"
	"regexp"
	"strconv"
	"strings"

	"umbela-server/internal/faces"

	ort "github.com/yalue/onnxruntime_go"
)

// yolo runs an Ultralytics model exported to ONNX. The export keeps the task,
// the class names and the input size in the metadata of the file.
type yolo struct {
	session       *ort.DynamicAdvancedSession
	width, height int
	names         []string
	threshold     float32 // minimum score of a result
}

// loadYolo loads a model of the task "detect" or "classify".
func loadYolo(model []byte, task string) (*yolo, error) {
	if err := faces.InitRuntime(faces.LibraryPath()); err != nil {
		return nil, err
	}
	inputs, outputs, err := ort.GetInputOutputInfoWithONNXData(model)
	if err != nil {
		return nil, fmt.Errorf("reading model info: %w", err)
	}
	if len(inputs) != 1 || len(outputs) != 1 {
		return nil, errors.New("expected 1 input and 1 output, is it an Ultralytics model?")
	}

	metadata, err := ort.GetModelMetadataWithONNXData(model)
	if err != nil {
		return nil, fmt.Errorf("reading model metadata: %w", err)
	}
	defer metadata.Destroy()

	got, _, err := metadata.LookupCustomMetadataMap("task")
	if err != nil {
		return nil, fmt.Errorf("reading the task of the model: %w", err)
	}
	if got != task {
		return nil, fmt.Errorf("expected an Ultralytics %s model, its task is %q", task, got)
	}
	names, _, err := metadata.LookupCustomMetadataMap("names")
	if err != nil {
		return nil, fmt.Errorf("reading the class names: %w", err)
	}

	y := &yolo{}
	if y.names, err = parseNames(names); err != nil {
		return nil, err
	}

	// A fixed input size is in the shape; a dynamic one only in the metadata.
	if dims := inputs[0].Dimensions; len(dims) == 4 && dims[2] > 0 && dims[3] > 0 {
		y.height, y.width = int(dims[2]), int(dims[3])
	} else {
		size, _, err := metadata.LookupCustomMetadataMap("imgsz")
		if err != nil {
			return nil, fmt.Errorf("reading the input size: %w", err)
		}
		if _, err := fmt.Sscanf(size, "[%d, %d]", &y.height, &y.width); err != nil {
			return nil, fmt.Errorf("invalid input size %q: %w", size, err)
		}
	}

	options, err := faces.SessionOptions()
	if err != nil {
		return nil, err
	}
	defer options.Destroy()
	y.session, err = ort.NewDynamicAdvancedSessionWithONNXData(
		model,
		[]string{inputs[0].Name},
		[]string{outputs[0].Name},
		options,
	)
	if err != nil {
		return nil, fmt.Errorf("creating session: %w", err)
	}
	return y, nil
}

func (y *yolo) close() {
	y.session.Destroy()
}

// run gives the picture, of the input size, to the model and returns a copy of
// its output.
func (y *yolo) run(picture *image.RGBA) ([]float32, ort.Shape, error) {
	// RGB, planar, from 0 to 1.
	plane := y.width * y.height
	pixels := make([]float32, 3*plane)
	for i := range plane {
		for c := range 3 {
			pixels[c*plane+i] = float32(picture.Pix[4*i+c]) / 255
		}
	}

	input, err := ort.NewTensor(ort.NewShape(1, 3, int64(y.height), int64(y.width)), pixels)
	if err != nil {
		return nil, nil, fmt.Errorf("creating input tensor: %w", err)
	}
	defer input.Destroy()

	outputs := []ort.Value{nil}
	if err := y.session.Run([]ort.Value{input}, outputs); err != nil {
		return nil, nil, fmt.Errorf("running the model: %w", err)
	}
	defer outputs[0].Destroy()

	tensor, ok := outputs[0].(*ort.Tensor[float32])
	if !ok {
		return nil, nil, errors.New("the model did not return floats")
	}
	return append([]float32(nil), tensor.GetData()...), tensor.GetShape(), nil
}

var namePattern = regexp.MustCompile(`(\d+): (?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")`)

// parseNames reads the class names, written as {0: 'person', 1: 'bicycle'}.
func parseNames(text string) ([]string, error) {
	matches := namePattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil, errors.New("the model has no class names")
	}
	names := make([]string, len(matches))
	unescape := strings.NewReplacer(`\\`, `\`, `\'`, `'`, `\"`, `"`)
	for _, m := range matches {
		i, err := strconv.Atoi(m[1])
		if err != nil || i >= len(names) {
			return nil, fmt.Errorf("invalid class number %s", m[1])
		}
		names[i] = unescape.Replace(m[2] + m[3])
	}
	return names, nil
}
