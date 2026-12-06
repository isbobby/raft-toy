package store

import "context"

type Store interface {
	Write(ctx context.Context, data WritableData) error
	ReadByIndex(ctx context.Context, index int) (WritableData, error)
	ReadAll(ctx context.Context) ([]WritableData, error)
}

type WritableData interface {
	Encode() []byte
	Decode(s []byte) (any, error)
}
