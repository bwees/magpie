package fakes

import (
	"context"
	"sync"
)

// RootFolders answers whether a root folder exists with a set value. It starts with none.
type RootFolders struct {
	mu     sync.Mutex
	exists bool
}

func NewRootFolders() *RootFolders {
	return &RootFolders{}
}

func (r *RootFolders) Set(exists bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.exists = exists
}

func (r *RootFolders) HasRootFolder(context.Context) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exists, nil
}
