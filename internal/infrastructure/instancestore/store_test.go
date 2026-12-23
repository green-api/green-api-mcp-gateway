// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instancestore

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/green-api/green-api-mcp-gateway/internal/domain"
)

func key(b byte) string { return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{b}, 32)) }

func newStore(t *testing.T, spec string) (*Store, *miniredis.Miniredis) {
	t.Helper()
	sealer, err := ParseKeys(spec)
	if err != nil {
		t.Fatal(err)
	}
	mr := miniredis.RunT(t)
	return New(redis.NewClient(&redis.Options{Addr: mr.Addr()}), sealer), mr
}

var creds1001 = &domain.InstanceCredentials{InstanceID: 1001, APIToken: "token-1001", APIURL: "https://api.green-api.com"}

func TestRoundTripAndIsolation(t *testing.T) {
	ctx := context.Background()
	s, mr := newStore(t, "k1:"+key(1))
	if err := s.Put(ctx, "alice", creds1001); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, "alice", 1001)
	if err != nil || *got != *creds1001 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := s.Get(ctx, "bob", 1001); !errors.Is(err, domain.ErrInstanceNotAttached) {
		t.Fatalf("bob read alice's instance: %v", err)
	}
	raw := mr.HGet("mcp:instances:alice", "1001")
	if strings.Contains(raw, "token-1001") || !strings.Contains(raw, `"key_id":"k1"`) {
		t.Fatalf("token stored in the clear or wrong key: %s", raw)
	}
	if ttl := mr.TTL("mcp:instances:alice"); ttl != 0 {
		t.Fatalf("credentials expire: %v", ttl)
	}
	list, _ := s.List(ctx, "alice")
	if len(list) != 1 || list[0].InstanceID != 1001 || list[0].APIURL != creds1001.APIURL {
		t.Fatalf("list %+v", list)
	}
	if err := s.Delete(ctx, "alice", 1001); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "alice", 1001); !errors.Is(err, domain.ErrInstanceNotAttached) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestMessengersKeepSeparateInstances(t *testing.T) {
	ctx := context.Background()
	whatsapp, mr := newStore(t, "k1:"+key(1))
	telegram, maxStore := whatsapp.ForMessenger("telegram"), whatsapp.ForMessenger("max")
	if whatsapp.ForMessenger("whatsapp").instancesKey("alice") != "mcp:instances:alice" ||
		whatsapp.ForMessenger("").instancesKey("alice") != "mcp:instances:alice" {
		t.Fatal("WhatsApp keys changed")
	}
	if err := telegram.Put(ctx, "alice", creds1001); err != nil {
		t.Fatal(err)
	}
	if !mr.Exists("mcp:telegram:instances:alice") || mr.Exists("mcp:instances:alice") {
		t.Fatalf("keys: %v", mr.Keys())
	}
	if got, err := telegram.Get(ctx, "alice", 1001); err != nil || *got != *creds1001 {
		t.Fatalf("telegram: %+v, %v", got, err)
	}
	for name, other := range map[string]*Store{"whatsapp": whatsapp, "max": maxStore} {
		if _, err := other.Get(ctx, "alice", 1001); !errors.Is(err, domain.ErrInstanceNotAttached) {
			t.Fatalf("%s sees the Telegram instance: %v", name, err)
		}
		if list, err := other.List(ctx, "alice"); err != nil || len(list) != 0 {
			t.Fatalf("%s lists %+v, %v", name, list, err)
		}
	}
	if err := maxStore.Delete(ctx, "alice", 1001); err != nil {
		t.Fatal(err)
	}
	if _, err := telegram.Get(ctx, "alice", 1001); err != nil {
		t.Fatalf("MAX detached the Telegram instance: %v", err)
	}
}

func TestSealedTokenIsBoundToItsRecord(t *testing.T) {
	ctx := context.Background()
	s, mr := newStore(t, "k1:"+key(1))
	_ = s.Put(ctx, "alice", creds1001)
	raw := mr.HGet("mcp:instances:alice", "1001")

	mr.HSet("mcp:instances:mallory", "1001", raw)
	if _, err := s.Get(ctx, "mallory", 1001); err == nil || errors.Is(err, domain.ErrInstanceNotAttached) {
		t.Fatalf("a copied record opened for another user: %v", err)
	}
	mr.HSet("mcp:instances:alice", "1001", strings.Replace(raw, "https://api.green-api.com", "https://evil.example", 1))
	if _, err := s.Get(ctx, "alice", 1001); err == nil {
		t.Fatal("a record pointed at another URL still opened")
	}
}

func TestReplaceKeepsTheAttachTime(t *testing.T) {
	ctx := context.Background()
	s, _ := newStore(t, "k1:"+key(1))
	_ = s.Put(ctx, "alice", creds1001)
	first, _ := s.List(ctx, "alice")
	_ = s.Put(ctx, "alice", &domain.InstanceCredentials{InstanceID: 1001, APIToken: "token-new", APIURL: creds1001.APIURL})
	again, _ := s.List(ctx, "alice")
	if !again[0].AttachedAt.Equal(first[0].AttachedAt) {
		t.Fatalf("attach time %v -> %v", first[0].AttachedAt, again[0].AttachedAt)
	}
	if got, _ := s.Get(ctx, "alice", 1001); got.APIToken != "token-new" {
		t.Fatalf("token not replaced: %+v", got)
	}
}

func TestKeyRotation(t *testing.T) {
	ctx := context.Background()
	old, mr := newStore(t, "k1:"+key(1))
	_ = old.Put(ctx, "alice", creds1001)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	sealer, _ := ParseKeys("k2:" + key(2) + ",k1:" + key(1))
	rotated := New(rdb, sealer)
	if got, err := rotated.Get(ctx, "alice", 1001); err != nil || got.APIToken != "token-1001" {
		t.Fatalf("old key no longer opens: %v", err)
	}
	_ = rotated.Put(ctx, "alice", creds1001)
	var r record
	_ = json.Unmarshal([]byte(mr.HGet("mcp:instances:alice", "1001")), &r)
	if r.KeyID != "k2" {
		t.Fatalf("attaching again used key %q, want the primary k2", r.KeyID)
	}

	without, _ := ParseKeys("k3:" + key(3))
	if _, err := New(rdb, without).Get(ctx, "alice", 1001); err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("dropped key: %v", err)
	}
}

func TestRedisDownFails(t *testing.T) {
	ctx := context.Background()
	s, mr := newStore(t, "k1:"+key(1))
	_ = s.Put(ctx, "alice", creds1001)
	mr.Close()
	if _, err := s.Get(ctx, "alice", 1001); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("get: %v", err)
	}
	if _, err := s.List(ctx, "alice"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("list: %v", err)
	}
	if err := s.Put(ctx, "alice", creds1001); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("put: %v", err)
	}
}

func TestParseKeysRejectsBadInput(t *testing.T) {
	for _, spec := range []string{"", "k1", "k1:not-base64!", "k1:" + base64.StdEncoding.EncodeToString([]byte("short")), "k1:" + key(1) + ",k1:" + key(2)} {
		if _, err := ParseKeys(spec); err == nil {
			t.Errorf("%q accepted", spec)
		}
	}
}

func TestPutRequiresEverything(t *testing.T) {
	s, _ := newStore(t, "k1:"+key(1))
	for _, c := range []*domain.InstanceCredentials{nil, {InstanceID: 1, APIURL: "u"}, {APIToken: "t", APIURL: "u"}, {InstanceID: 1, APIToken: "t"}} {
		if err := s.Put(context.Background(), "alice", c); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
}

func TestRedis(t *testing.T) {
	redisURL := os.Getenv("INSTANCE_REDIS_TEST_URL")
	if redisURL == "" {
		t.Skip("INSTANCE_REDIS_TEST_URL not set")
	}
	ctx := context.Background()
	sealer, _ := ParseKeys("k1:" + key(1))
	s, err := Connect(ctx, redisURL, os.Getenv("INSTANCE_REDIS_TEST_CLUSTER") == "true", sealer)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	subject := "test-" + t.Name()
	defer func() { _ = s.Delete(ctx, subject, 1001) }()
	if err := s.Put(ctx, subject, creds1001); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(ctx, subject, 1001); err != nil || *got != *creds1001 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestConnect(t *testing.T) {
	ctx := context.Background()
	sealer, _ := ParseKeys("k1:" + key(1))
	for _, cluster := range []bool{false, true} {
		mr := miniredis.RunT(t)
		addr := mr.Addr()
		s, err := Connect(ctx, "redis://"+addr, cluster, sealer)
		if err != nil {
			t.Fatalf("cluster=%v: %v", cluster, err)
		}
		if err := s.Put(ctx, "alice", creds1001); err != nil {
			t.Fatalf("cluster=%v: %v", cluster, err)
		}
		if got, err := s.Get(ctx, "alice", 1001); err != nil || *got != *creds1001 {
			t.Fatalf("cluster=%v: %+v %v", cluster, got, err)
		}
		if list, err := s.List(ctx, "alice"); err != nil || len(list) != 1 {
			t.Fatalf("cluster=%v: %+v %v", cluster, list, err)
		}
		if err := s.Delete(ctx, "alice", 1001); err != nil {
			t.Fatalf("cluster=%v: %v", cluster, err)
		}
		s.Close()

		mr.Close()
		if _, err := Connect(ctx, "redis://"+addr, cluster, sealer); err == nil {
			t.Errorf("cluster=%v: unreachable Redis accepted", cluster)
		}
		if _, err := Connect(ctx, "http://"+addr, cluster, sealer); err == nil {
			t.Errorf("cluster=%v: http:// URL accepted", cluster)
		}
	}
}

func TestConnectRefusesClusterReplicaReads(t *testing.T) {
	ctx := context.Background()
	sealer, _ := ParseKeys("k1:" + key(1))
	addr := miniredis.RunT(t).Addr()
	for _, suffix := range []string{"?read_only=true", "?route_by_latency=true", "?route_randomly=true"} {
		if _, err := Connect(ctx, "redis://"+addr+suffix, true, sealer); err == nil {
			t.Errorf("%q accepted", suffix)
		}
	}
}

func TestConnectRefusesClusterWithoutSlots(t *testing.T) {
	sealer, _ := ParseKeys("k1:" + key(1))
	_, err := Connect(context.Background(), "redis://"+emptyCluster(t), true, sealer)
	if err == nil || !strings.Contains(err.Error(), "no master") {
		t.Fatalf("got %v", err)
	}
}

func emptyCluster(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveEmptyCluster(conn)
		}
	}()
	return ln.Addr().String()
}

func serveEmptyCluster(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	for {
		args, err := readCommand(r)
		if err != nil {
			return
		}
		command := strings.ToUpper(strings.Join(args, " "))
		reply := "+OK\r\n"
		switch {
		case strings.HasPrefix(command, "CLUSTER SLOTS"):
			reply = "*0\r\n"
		case strings.HasPrefix(command, "CLUSTER"):
			reply = "-ERR unknown subcommand\r\n"
		case strings.HasPrefix(command, "HELLO"):
			reply = "-ERR unknown command 'HELLO'\r\n"
		case command == "PING":
			reply = "+PONG\r\n"
		}
		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

func readCommand(r *bufio.Reader) ([]string, error) {
	var n int
	if _, err := fmt.Fscanf(r, "*%d\r\n", &n); err != nil {
		return nil, err
	}
	args := make([]string, n)
	for i := range args {
		var size int
		if _, err := fmt.Fscanf(r, "$%d\r\n", &size); err != nil {
			return nil, err
		}
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args[i] = string(buf[:size])
	}
	return args, nil
}
