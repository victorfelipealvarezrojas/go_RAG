package app

import (
	"context"
	"rag-course/chat"
	"rag-course/config"
	"rag-course/llm"
)

func Run(ctx context.Context, cfg config.Config) error {
	client := llm.New(cfg) // inicializo el cliente de LLM con la configuración proporcionada para las llamadas a la API de OpenAI.

	// RUNREPL (Read-Eval-Print Loop) se encarga de iniciar un bucle interactivo en la terminal,
	// donde el usuario puede ingresar mensajes y recibir respuestas generadas por el modelo de lenguaje.
	// Se le pasa el contexto, el cliente de LLM y las opciones de configuración, incluyendo la ruta al archivo de prompt del sistema.
	return chat.RunREPL(ctx, client, chat.Options{
		SysdtemPromptFile: cfg.SystemPromptFile,
	})
}
