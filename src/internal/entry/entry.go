package entry

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	encodingVersion = 1
)

type RaftEntry struct {
	EncodingVersion int
	Index           int
	Term            int
	Content         string
}

func New() RaftEntry {
	return RaftEntry{
		EncodingVersion: encodingVersion,
	}
}

func (r RaftEntry) Encode() []byte {
	return fmt.Appendf(nil, "%d,%d,%d,%v\n", r.EncodingVersion, r.Index, r.Term, r.Content)
}

func (r RaftEntry) Decode(bs []byte) (any, error) {
	s := string(bs)
	toks := strings.Split(s, ",")
	if len(toks) != 4 {
		return RaftEntry{}, errors.New("expected four tokens")
	}

	r.EncodingVersion, _ = strconv.Atoi(toks[0])
	r.Index, _ = strconv.Atoi(toks[1])
	r.Term, _ = strconv.Atoi(toks[2])
	r.Content = toks[3]

	return r, nil
}
