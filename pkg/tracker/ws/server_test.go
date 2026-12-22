package ws

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestPeerRegistrations(t *testing.T) {
	tracker := &Tracker{}
	swarm := &Swarm{Peers: make(map[string]*Peer)}
	connection := &Peer{}
	first := binaryString(bytes.Repeat([]byte{'a'}, 20))
	second := binaryString(bytes.Repeat([]byte{'b'}, 20))
	firstID := hex.EncodeToString(first)
	secondID := hex.EncodeToString(second)

	tracker.addPeer(swarm, connection, &AnnounceRequest{PeerID: first, Left: 1}, false)
	tracker.addPeer(swarm, connection, &AnnounceRequest{PeerID: second, Left: 1}, false)
	if len(swarm.Peers) != 2 || swarm.Leechers != 2 {
		t.Fatalf("expected two independent registrations, got %d peers and %d leechers", len(swarm.Peers), swarm.Leechers)
	}

	other := &Peer{}
	tracker.addPeer(swarm, other, &AnnounceRequest{PeerID: first, Left: 1}, true)
	if swarm.Peers[firstID].owner != connection {
		t.Fatal("answer moved peer registration to a different connection")
	}

	tracker.addPeer(swarm, other, &AnnounceRequest{PeerID: first, Left: 1}, false)
	tracker.removePeer(swarm, connection, firstID)
	if swarm.Peers[firstID].owner != other {
		t.Fatal("closing an old connection removed a transferred peer")
	}

	tracker.removePeer(swarm, connection, secondID)
	if len(swarm.Peers) != 1 || swarm.Leechers != 1 {
		t.Fatalf("incorrect peer cleanup: %d peers and %d leechers", len(swarm.Peers), swarm.Leechers)
	}
}

func TestSeederOfferTargetSelection(t *testing.T) {
	peers := map[string]*Peer{
		"sender": {PeerID: "sender", seeder: true},
		"seed":   {PeerID: "seed", seeder: true},
		"leecher": {PeerID: "leecher", seeder: false},
		"partial": {PeerID: "partial", seeder: false},
	}

	targets := selectOfferTargets(peers, "sender", true, 10)
	if len(targets) != 2 {
		t.Fatalf("expected two leecher recipients, got %d", len(targets))
	}
	got := map[string]bool{}
	for _, peer := range targets {
		got[peer.PeerID] = true
	}
	if !got["leecher"] || !got["partial"] || got["seed"] || got["sender"] {
		t.Fatalf("unexpected seeder recipients: %#v", got)
	}

	// Leecher-originated offers retain the existing behaviour and can reach seeders.
	targets = selectOfferTargets(peers, "leecher", false, 10)
	got = map[string]bool{}
	for _, peer := range targets {
		got[peer.PeerID] = true
	}
	if !got["sender"] || !got["seed"] || !got["partial"] || got["leecher"] {
		t.Fatalf("unexpected leecher recipients: %#v", got)
	}
}

func TestSeederStatusIncludesCompletedAndExcludesPausedPartialSeeds(t *testing.T) {
	if !isSeeder(0, "started") {
		t.Fatal("left=0 should identify a seeder")
	}
	if !isSeeder(100, "completed") {
		t.Fatal("completed event should identify a seeder")
	}
	if isSeeder(0, "paused") {
		t.Fatal("BEP 21 paused partial seed must remain a leecher")
	}
}

func TestPausedAnnouncePreservesCompletedSeeder(t *testing.T) {
	tracker := &Tracker{}
	swarm := &Swarm{Peers: make(map[string]*Peer)}
	connection := &Peer{}
	seederID := binaryString(bytes.Repeat([]byte{'s'}, 20))
	leecherID := binaryString(bytes.Repeat([]byte{'l'}, 20))
	seederKey := hex.EncodeToString(seederID)
	leecherKey := hex.EncodeToString(leecherID)

	tracker.addPeer(swarm, connection, &AnnounceRequest{PeerID: seederID, Left: 100, Event: "completed"}, false)
	tracker.addPeer(swarm, connection, &AnnounceRequest{PeerID: leecherID, Left: 100}, false)
	tracker.addPeer(swarm, connection, &AnnounceRequest{PeerID: seederID, Left: 100, Event: "paused"}, false)

	if !swarm.Peers[seederKey].seeder || swarm.Seeders != 1 || swarm.Leechers != 1 {
		t.Fatalf("paused announce changed completed peer status: seeders=%d leechers=%d", swarm.Seeders, swarm.Leechers)
	}
	targets := selectOfferTargets(swarm.Peers, seederKey, swarm.Peers[seederKey].seeder, 10)
	if len(targets) != 1 || targets[0].PeerID != leecherKey {
		t.Fatalf("seeder offers reached incorrect peers: %#v", targets)
	}
}
