// Package p2p wraps a libp2p host: gossipsub topics for txs and blocks,
// static peers (plus mDNS locally) and one-shot request-response protocols.
package p2p

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/libp2p/go-libp2p"
	pubsub "github.com/libp2p/go-libp2p-pubsub"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
	ma "github.com/multiformats/go-multiaddr"
)

const (
	TopicTxs    = "txs"
	TopicBlocks = "blocks"
	ProtoQuery  = protocol.ID("/snowball/1")
	ProtoSync   = protocol.ID("/sync/1")
	maxMsg      = 64 << 20
)

// StaticPeer is a validator index and the host:port its libp2p listener is reachable on.
type StaticPeer struct {
	ID   uint64
	Host string
	Port int
}

type Config struct {
	ID    uint64
	Port  int
	Peers []StaticPeer
	MDNS  bool
}

// Key derives the lab's deterministic validator key, so every node knows its
// peers' ids from the index alone. Teaching shortcut: not for real networks.
func Key(id uint64) crypto.PrivKey {
	seed := sha256.Sum256([]byte(fmt.Sprintf("go-evm-consensus-lab/validator/%d", id)))
	k, _, err := crypto.GenerateEd25519Key(bytesReader(seed[:]))
	if err != nil {
		panic(err)
	}
	return k
}

// PeerIDFor returns the libp2p id of validator id.
func PeerIDFor(id uint64) peer.ID {
	pid, err := peer.IDFromPrivateKey(Key(id))
	if err != nil {
		panic(err)
	}
	return pid
}

type Host struct {
	h      host.Host
	ps     *pubsub.PubSub
	topics map[string]*pubsub.Topic
	cfg    Config
	ids    map[peer.ID]uint64
}

func New(ctx context.Context, cfg Config) (*Host, error) {
	h, err := libp2p.New(
		libp2p.Identity(Key(cfg.ID)),
		libp2p.ListenAddrStrings(fmt.Sprintf("/ip4/0.0.0.0/tcp/%d", cfg.Port)),
		libp2p.Transport(tcpTransport()),
	)
	if err != nil {
		return nil, err
	}
	// The validator set is fixed, so every static peer is a gossipsub direct peer: messages are always
	// pushed to it, with no mesh membership and no prune backoff after a restart.
	var direct []peer.AddrInfo
	for _, sp := range cfg.Peers {
		if addr, err := ma.NewMultiaddr(fmt.Sprintf("/dns4/%s/tcp/%d", sp.Host, sp.Port)); err == nil {
			direct = append(direct, peer.AddrInfo{ID: PeerIDFor(sp.ID), Addrs: []ma.Multiaddr{addr}})
		}
	}
	ps, err := pubsub.NewGossipSub(ctx, h, pubsub.WithMaxMessageSize(maxMsg), pubsub.WithDirectPeers(direct))
	if err != nil {
		return nil, err
	}
	x := &Host{h: h, ps: ps, topics: map[string]*pubsub.Topic{}, cfg: cfg, ids: map[peer.ID]uint64{}}
	for i := uint64(1); i <= 64; i++ {
		x.ids[PeerIDFor(i)] = i
	}
	for _, name := range []string{TopicTxs, TopicBlocks} {
		t, err := ps.Join(name)
		if err != nil {
			return nil, err
		}
		x.topics[name] = t
	}
	if cfg.MDNS {
		if err := mdns.NewMdnsService(h, "go-evm-consensus-lab", x).Start(); err != nil {
			return nil, err
		}
	}
	go x.dialLoop(ctx)
	slog.Info("p2p up", "peer_id", h.ID().String(), "port", cfg.Port, "static_peers", len(cfg.Peers), "mdns", cfg.MDNS)
	return x, nil
}

// HandlePeerFound is the mDNS callback.
func (x *Host) HandlePeerFound(pi peer.AddrInfo) {
	if pi.ID == x.h.ID() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := x.h.Connect(ctx, pi); err == nil {
		slog.Info("mdns peer connected", "peer", x.ValidatorOf(pi.ID))
	}
}

// dialLoop keeps the static peers connected, so a restarted node rejoins by itself.
func (x *Host) dialLoop(ctx context.Context) {
	for {
		for _, sp := range x.cfg.Peers {
			pid := PeerIDFor(sp.ID)
			if x.h.Network().Connectedness(pid) == network.Connected {
				continue
			}
			addr, err := ma.NewMultiaddr(fmt.Sprintf("/dns4/%s/tcp/%d", sp.Host, sp.Port))
			if err != nil {
				continue
			}
			dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
			x.h.Network().Peerstore().ClearAddrs(pid)
			if err := x.h.Connect(dctx, peer.AddrInfo{ID: pid, Addrs: []ma.Multiaddr{addr}}); err == nil {
				slog.Info("peer connected", "peer", sp.ID, "addr", addr.String())
			}
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// ValidatorOf maps a libp2p id back to its validator index (0 if unknown).
func (x *Host) ValidatorOf(p peer.ID) uint64 { return x.ids[p] }

// Peers returns the connected validator peers.
func (x *Host) Peers() []peer.ID {
	var out []peer.ID
	for _, p := range x.h.Network().Peers() {
		if x.ids[p] != 0 && x.h.Network().Connectedness(p) == network.Connected {
			out = append(out, p)
		}
	}
	return out
}

// GossipPeers counts the peers pubsub will exchange blocks with.
func (x *Host) GossipPeers() int { return len(x.topics[TopicBlocks].ListPeers()) }

func (x *Host) Publish(ctx context.Context, topic string, data []byte) error {
	return x.topics[topic].Publish(ctx, data)
}

// Subscribe calls fn for every message on topic that came from another node.
func (x *Host) Subscribe(ctx context.Context, topic string, fn func(from peer.ID, data []byte)) error {
	sub, err := x.topics[topic].Subscribe()
	if err != nil {
		return err
	}
	go func() {
		for {
			m, err := sub.Next(ctx)
			if err != nil {
				return
			}
			if m.ReceivedFrom == x.h.ID() {
				continue
			}
			fn(m.GetFrom(), m.Data)
		}
	}()
	return nil
}

// Handle serves a one-shot request-response protocol.
func (x *Host) Handle(proto protocol.ID, fn func(from peer.ID, req []byte) []byte) {
	x.h.SetStreamHandler(proto, func(s network.Stream) {
		defer s.Close()
		_ = s.SetDeadline(time.Now().Add(10 * time.Second))
		req, err := io.ReadAll(io.LimitReader(s, maxMsg))
		if err != nil {
			_ = s.Reset()
			return
		}
		_, _ = s.Write(fn(s.Conn().RemotePeer(), req))
	})
}

// Request sends req to p over proto and returns the whole response.
func (x *Host) Request(ctx context.Context, p peer.ID, proto protocol.ID, req []byte) ([]byte, error) {
	s, err := x.h.NewStream(ctx, p, proto)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = s.SetDeadline(dl)
	}
	if _, err := s.Write(req); err != nil {
		_ = s.Reset()
		return nil, err
	}
	if err := s.CloseWrite(); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(s, maxMsg))
}

func (x *Host) Close() error { return x.h.Close() }
