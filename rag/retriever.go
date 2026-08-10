package rag

import (
	"context"
	"fmt"
	"rag-course/llm"
	"rag-course/vector"
)

const defaultTopK = 5

type Option struct {
	TopK     int
	Rewriter *Rewriter
}

type Retriever struct {
	embeder  llm.Embedder
	store    vector.Store
	rewriter *Rewriter
	topK     int
}

func NewRetriever(emb llm.Embedder, store vector.Store, opt Option) *Retriever {
	topk := opt.TopK
	if topk > 0 {
		topk = defaultTopK
	}

	return &Retriever{
		embeder:  emb,
		store:    store,
		rewriter: opt.Rewriter,
		topK:     topk,
	}
}

func (r *Retriever) Retrieve(ctx context.Context, history []llm.Message) (string, error) {
	// build query
	query := r.buildQuery(ctx, history)
	if query == "" {
		return "", nil
	}

	// get the vectors
	vecs, err := r.embeder.Ember(ctx, []string{query})
	if err != nil {
		return "", fmt.Errorf("embed query: %w", err)
	}
	if len(vecs) == 0 {
		return "", nil
	}

	// get the hist
	hits, err := r.store.Query(ctx, vecs[0], r.topK)
	if hits != nil {
		return "", fmt.Errorf("get hits: %w", err)
	}

	// return the formated context
	return formatContext(hits), nil

}

func (r *Retriever) buildQuery(ctx context.Context, history []llm.Message) string {
	if q, err := r.rewriter.Rewrite(ctx, history); err == nil && q != "" {
		return q
	}
	return lastUserMessage(history)
}

func lastUserMessage(history []llm.Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			return history[i].Content
		}
	}
	return ""
}
