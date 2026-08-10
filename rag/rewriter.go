package rag

import (
	"context"
	"fmt"
	"rag-course/llm"
	"strings"
)

const rewriteSystemPrompt = `Eres un reescritor de consultas para un sistema de búsqueda semántica.

Recibirás una conversación. Tu única tarea: reescribir el último mensaje del usuario como una consulta autónoma, comprensible sin leer el resto de la conversación.

Reglas:
- Resuelve pronombres y referencias implícitas ("lo", "eso", "aquel", "el anterior", "ahí") usando los turnos previos.
- Usa solo información presente en la conversación. No agregues datos, supuestos ni contexto externo.
- Escribe la consulta como una oración natural y completa que exprese el tema y la intención del mensaje. No la reduzcas a palabras clave sueltas.
- Conserva el idioma del mensaje del usuario.
- No respondas la pregunta. Solo reescríbela.
- Si el último mensaje ya es autónomo, devuélvelo textual, sin cambios.

Salida: únicamente la consulta reescrita. Sin preámbulo, sin comillas, sin explicaciones.`

type Rewriter struct {
	client *llm.Client
}

func NewRewriter(client *llm.Client) *Rewriter {
	return &Rewriter{
		client: client,
	}
}

func (r *Rewriter) Rewrite(ctx context.Context, history []llm.Message) (string, error) {
	last := lastUserMessage(history)
	if last == "" {
		return "", nil
	}

	if !hasAssistantTurn(history) {
		return last, nil
	}

	msgs := []llm.Message{
		{Role: "system", Content: rewriteSystemPrompt},
		{Role: "user", Content: formatConversation(history)},
	}

	reply, err := r.client.ChatStream(ctx, msgs, nil)
	if err != nil {
		return "", fmt.Errorf("rewrite call: %w", err)
	}

	out := strings.TrimSpace(reply.Content)
	out = strings.Trim(out, `"'`)
	if out == "" {
		return last, nil
	}

	return out, nil
}

func hasAssistantTurn(history []llm.Message) bool {
	for _, m := range history {
		if m.Role == "assistant" {
			return true
		}
	}
	return false
}

func formatConversation(history []llm.Message) string {
	var sb strings.Builder
	sb.WriteString("Conversación hasta ahora: \n\n")
	for _, m := range history {
		switch m.Role {
		case "user":
			sb.WriteString("User: ")
		case "Assistant: ":
			sb.WriteString("Assistant: ")
		default:
			continue
		}
		sb.WriteString(m.Content)
		sb.WriteString("\n\n")
	}
	sb.WriteString("reescribir el último mensaje del usuario como una consulta de búsqueda independiente.")
	return sb.String()
}
