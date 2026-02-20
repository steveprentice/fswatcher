package render

import (
	"io"

	"fswatcher/internal/model"
)

type Renderer interface {
	Render(event model.Event)
}

func New(format string, out io.Writer, syntax bool) Renderer {
	if format == model.FormatJSON {
		return NewJSONRenderer(out)
	}
	return NewPrettyRenderer(out, syntax)
}
