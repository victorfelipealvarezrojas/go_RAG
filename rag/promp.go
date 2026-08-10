package rag

import (
	"fmt"
	"rag-course/vector"
	"strings"
)

// 𝘖𝘗𝘛 + 𝘚𝘏𝘐𝘗 + |
const contextPreamble = `Utiliza los siguientes extractos de la colección de documentos para responder la pregunta.
cite las fuentes por nombre de archivo al extraes de ellos. Y si los extractos no abordan la pregunta, dilo antes de 
responder desde conocimientos generales y complemneta con conocimientos generales indicandolo.
`

const unknowSource = `(unknow source)`

func formatContext(hits []vector.Result) string {
	if len(hits) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(contextPreamble)
	sb.WriteString("\n\n---Extractos---\n\n")

	for i, h := range hits {
		source := h.Metadata["source"]
		if source == "" {
			source = unknowSource
		}

		fmt.Fprintf(&sb, "[%d] Source: %s (similarity %.2f) \n%s\n\n", i+1, source, h.Score, h.Content)

	}

	return strings.TrimSpace(sb.String())
}
