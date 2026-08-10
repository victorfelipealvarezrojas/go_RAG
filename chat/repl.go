package chat

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"rag-course/llm"
	"rag-course/rag"
	"strings"
	"sync"
	"time"
)

type Options struct {
	SysdtemPromptFile string
}

func RunREPL(ctx context.Context, client *llm.Client, retriever *rag.Retriever, opts Options) error {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	history, err := seedHistory(opts.SysdtemPromptFile) // carga promp sistema
	if err != nil {
		return err
	}

	fmt.Println("Welcome to the REPL! Type your messages below. Type 'exit' to quit.")

	for {
		fmt.Print("\n> ")
		// in.Scan crea una esperando para que el usuario ingrese un mensaje en la terminal.
		if !in.Scan() {
			if err := in.Err(); err != nil {
				return fmt.Errorf("failed to read input: %w", err)
			}
			return nil
		}

		input := strings.TrimSpace(in.Text())
		if input == "" {
			fmt.Println("Please enter a message or type 'exit' to quit.")
			continue
		}

		if strings.EqualFold(input, "exit") {
			fmt.Println("Exiting the REPL. Goodbye!")
			return nil
		}

		history = append(history, llm.Message{Role: "user", Content: input})

		turn := history
		if retriever != nil {
			contextText, retErr := retriever.Retrieve(ctx, history)
			if retErr != nil {
				fmt.Fprintln(os.Stderr, "retrieval error: ", retErr)
			} else if contextText != "" {
				// build a turn
				turn = withLineContext(history, contextText)
			}
		}

		spin := startSpinner("Thinking...")
		var stopOnce sync.Once
		reply, err := client.ChatStream(ctx, turn, func(s string) {
			stopOnce.Do(spin.StopChan) // bloqueo
			fmt.Print(s)
		})

		stopOnce.Do(spin.StopChan)
		fmt.Println()

		if err != nil {
			fmt.Fprintln(os.Stderr, "Error: ", err)
			history = history[:len(history)-1] // Eliminar el ultimo mensaje de usuario en caso de error
			continue
		}

		history = append(history, reply)
	}
}

func withLineContext(history []llm.Message, contextText string) []llm.Message {
	if len(history) == 0 || contextText == "" {
		return history
	}

	last := history[len(history)-1]
	if last.Role != "user" {
		return history
	}
	out := make([]llm.Message, len(history))
	copy(out, history)
	out[len(out)-1] = llm.Message{
		Role:    "user",
		Content: contextText + "\n\n---question---\n\n" + last.Content,
	}
	return out
}

type spinner struct {
	stop chan struct{}
	done chan struct{}
	once sync.Once
}

func startSpinner(label string) *spinner {
	s := &spinner{
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}

	go func() {
		defer close(s.done)
		frames := []string{"|", "/", "-", "\\"}
		t := time.NewTicker(100 * time.Millisecond)
		defer t.Stop()
		i := 0
		for {
			select {
			case <-s.stop:
				fmt.Printf("\r\033[K]") // elimina la línea actual en la terminal para limpiar el spinner.
				return
			case <-t.C:
				fmt.Printf("\r%s %s", frames[i%len(frames)], label)
				i++
			}
		}
	}()

	return s
}

func (s *spinner) StopChan() {
	s.once.Do(
		func() {
			close(s.stop)
		},
	)

	<-s.done // Espera a que la goroutine del spinner termine antes de continuar. (bloquea la ejecución hasta que el spinner haya terminado de imprimir y limpiar la línea en la terminal).
}

func seedHistory(path string) ([]llm.Message, error) {
	if path == "" {
		return nil, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read system prompt file: %w", err)
	}

	content := strings.TrimSpace(string(data))
	if content == "" {
		return nil, nil
	}

	return []llm.Message{{Role: "system", Content: content}}, nil
}
