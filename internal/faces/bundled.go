package faces

// The bundled models by the name the app asks for them.
const (
	DetectorFile = "yunet.onnx"
	EmbedderFile = "adaface_ir_18.onnx"

	// ModelID marks the photos these models looked at: the SHA-256 of the
	// embedder, whose vectors are the ones compared.
	ModelID = "6b6a35772fb636cdd4fa86520c1a259d0c41472a76f70f802b351837a00d9870"
)

// Bundled returns the file of a bundled model, or nil.
func Bundled(name string) []byte {
	switch name {
	case DetectorFile:
		return yunetModel
	case EmbedderFile:
		return adafaceModel
	}
	return nil
}
