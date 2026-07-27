package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"rag-course/app"
	"rag-course/config"
	"syscall"
)

func main() {
	// signal.NotifyContext no está "en espera" en sentido bloqueante. Lo que hace es registrar
	// un handler que escucha las señales que le pasas, y cuando alguna llega, cancela el contexto que retornó.

	// Si en algún momento el proceso recibe una de esas señales, el handler internamente llama al
	// cancel() del ctx → ctx.Done() se cierra → todo lo que esté escuchando ese canal se entera y puede hacer shutdown ordenado.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM) //NOTE: SIGINT (os.Interrupt): Ctrl+C. en la terminal.
	// defer stop() desregistra el handler cuando main termina (buena higiene, aunque el proceso se muera igual).
	defer stop()

	if err := app.Run(ctx, config.Load()); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
