package p2p

import (
	"bytes"
	"io"

	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
)

// bytesReader feeds a fixed seed to the key generator; Ed25519 reads exactly 32 bytes.
func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

func tcpTransport() any { return tcp.NewTCPTransport }
