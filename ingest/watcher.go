package ingest

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"rag-course/llm"
	"rag-course/vector"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

const debounceDelay = 500 * time.Millisecond

func Watch(ctx context.Context, opt Options, emb llm.Embedder, store vector.Store, logger *log.Logger) error {
	if filepath.Clean(opt.SourceDir) == filepath.Clean(opt.ProcessedDir) {
		return errors.New("source and processed directories must differ")
	}

	if err := os.MkdirAll(opt.SourceDir, 0o755); err != nil {
		return fmt.Errorf("create source dir %w", err)
	}

	if err := os.MkdirAll(opt.ProcessedDir, 0o755); err != nil {
		return fmt.Errorf("create processed dir %w", err)
	}

	w, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create watcher %w", err)
	}
	defer w.Close()

	if err := w.Add(opt.SourceDir); err != nil {
		return fmt.Errorf("watche sourse dir %w", err)
	}

	processAbs, err := filepath.Abs(opt.ProcessedDir)
	if err != nil {
		return fmt.Errorf("resolve processed dir %w", err)
	}

	handle := func(path string) {
		if err := processOne(ctx, path, opt, emb, store); err != nil {
			logger.Printf("process %s:%v", filepath.Base(path), err)
			return
		}

		// dst: mismo nombre de archivo, pero apuntando a ProcessedDir.
		// Es la ruta a donde se moverá tras ingestarse (marca de "ya procesado").
		dst := filepath.Join(opt.ProcessedDir, filepath.Base(path))
		// mueve el archivo al destino
		if err := os.Rename(path, dst); err != nil {
			logger.Printf("move %s to processed", err)
			return
		}
		logger.Printf("ingested %s ", filepath.Base(path))
	}

	entries, err := os.ReadDir(opt.SourceDir)
	if err != nil {
		return fmt.Errorf("rfead source dir: %w", err)
	}

	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}

		// se aplica la ingesta en un hilo separado (archivos exustentes en el directorio)
		go handle(filepath.Join(opt.SourceDir, e.Name()))
	}

	var (
		timersMu sync.Mutex
		timers   = make(map[string]*time.Timer)
	)

	// schedumer resuelve: cuando giardas un archivo, el sistema operativo no emite un evento, emite varios. Un editor escribe por partes:
	// abre, vuelca un bloque, vuelca otro, cierra. Cada escritura es un fsnotify.Write. Un solo "guardar" en tu editor puede disparar
	// 3, 5, 10 eventos sobre el mismo path en pocos milisegundos.
	// Debounce es la técnica para colapsar esa ráfaga en una sola ejecución: "esperá a que dejen de llegar eventos por 500ms, y recién ahí procesá"
	schedumer := func(path string) {
		timersMu.Lock()
		defer timersMu.Unlock()
		// valida si existe algun timer corriendo para ese path
		if t, ok := timers[path]; ok {
			// reinicia la cuenta a 500ms desde cero
			t.Reset(debounceDelay)
			return
		}

		// no había timer para este path, es el primer evento de la rafaga. Ahí crea uno nuevo con AfterFunc.
		// cuando vence el delay AfterFunc gener auna go rutina
		timers[path] = time.AfterFunc(debounceDelay, func() {
			timersMu.Lock()
			delete(timers, path)
			timersMu.Unlock()
			handle(path)
		})
	}

	// procesa futuros cambios sobre archivos en el directorio
	for {
		select {
		case <-ctx.Done(): // el canal de cancelación. Cuando alguien cancela el ctx afuera (Ctrl+C, shutdown, timeout), este canal se cierra,
			return nil
		case ev, ok := <-w.Events:
			if !ok { // ← canal cerrado
				return nil
			}
			// fsnotify.Create|fsnotify.Write arma una máscara con esos dos bits prendidos. El & (AND bit a bit) deja solo los bits comunes. Si el resultado es 0, el evento no es ni Create ni Write
			if ev.Op&(fsnotify.Create|fsnotify.Write) == 0 {
				continue
			}
			if !shouldProcess(ev.Name, processAbs) {
				continue
			}
			schedumer(ev.Name)
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			logger.Printf("watcher error: %v ", err)

		}
	}

}

func shouldProcess(path, processAbs string) bool {
	if strings.HasPrefix(filepath.Base(path), ".") {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if processAbs != "" && strings.HasPrefix(abs, processAbs+string(filepath.Separator)) {
		return false
	}
	return true
}
