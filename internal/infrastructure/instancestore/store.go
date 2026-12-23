// SPDX-License-Identifier: MIT
// Copyright (c) 2026 GREEN-API

package instancestore

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/redis/go-redis/v9/maintnotifications"

	"github.com/green-api/green-api-mcp-gateway/internal/application"
	"github.com/green-api/green-api-mcp-gateway/internal/domain"
)

var ErrUnavailable = errors.New("instance store is unavailable")

type record struct {
	APIURL     string    `json:"api_url"`
	KeyID      string    `json:"key_id"`
	Sealed     []byte    `json:"sealed"`
	AttachedAt time.Time `json:"attached_at"`
}

type Sealer struct {
	primary string
	aeads   map[string]cipher.AEAD
}

func ParseKeys(spec string) (*Sealer, error) {
	s := &Sealer{aeads: map[string]cipher.AEAD{}}
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		id, encoded, ok := strings.Cut(part, ":")
		if !ok || id == "" || strings.ContainsAny(id, " |") {
			return nil, errors.New("encryption keys: expected id:base64key")
		}
		if _, dup := s.aeads[id]; dup {
			return nil, fmt.Errorf("encryption key %q: duplicate id", id)
		}
		key, err := DecodeKey(encoded)
		if err != nil {
			return nil, fmt.Errorf("encryption key %q: %w", id, err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("encryption key %q: %w", id, err)
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return nil, err
		}

		s.aeads[id] = aead
		if s.primary == "" {
			s.primary = id
		}
	}
	if s.primary == "" {
		return nil, errors.New("encryption keys: none configured")
	}
	return s, nil
}

func DecodeKey(encoded string) ([]byte, error) {
	encodings := []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding}
	for _, enc := range encodings {
		if key, err := enc.DecodeString(encoded); err == nil {
			if len(key) != 32 {
				return nil, fmt.Errorf("must be 32 bytes, got %d", len(key))
			}
			return key, nil
		}
	}
	return nil, errors.New("not base64")
}

func additionalData(subject string, instanceID uint64, apiURL string) []byte {
	return []byte("sw-mcp-gateway/instance-token/v1|" + subject + "|" + strconv.FormatUint(instanceID, 10) + "|" + apiURL)
}

func (s *Sealer) seal(subject string, instanceID uint64, apiURL, token string) (keyID string, sealed []byte) {
	return s.primary, s.aeads[s.primary].Seal(nil, nil, []byte(token), additionalData(subject, instanceID, apiURL))
}

func (s *Sealer) open(subject string, instanceID uint64, r record) (string, error) {
	aead, ok := s.aeads[r.KeyID]
	if !ok {
		return "", fmt.Errorf("instance %d: encrypted with unknown key %q", instanceID, r.KeyID)
	}
	plain, err := aead.Open(nil, nil, r.Sealed, additionalData(subject, instanceID, r.APIURL))
	if err != nil {
		return "", fmt.Errorf("instance %d: token does not decrypt for this account and URL", instanceID)
	}
	return string(plain), nil
}

type Store struct {
	rdb    redis.UniversalClient
	sealer *Sealer
	prefix string
}

var _ application.UserInstanceStore = (*Store)(nil)

func New(rdb redis.UniversalClient, sealer *Sealer) *Store {
	return &Store{rdb: rdb, sealer: sealer, prefix: "mcp:"}
}

func (s *Store) ForMessenger(messenger string) *Store {
	ns := *s
	ns.prefix = "mcp:"
	if messenger != "" && messenger != "whatsapp" {
		ns.prefix += messenger + ":"
	}
	return &ns
}

func Connect(ctx context.Context, redisURL string, cluster bool, sealer *Sealer) (*Store, error) {
	if cluster {
		return connectCluster(ctx, redisURL, sealer)
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, errors.New("instance store: INSTANCE_REDIS_URL is not a redis:// or rediss:// URL")
	}
	rdb := redis.NewClient(opts)
	if err := rdb.Ping(ctx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("instance store: redis: %w", err)
	}
	return New(rdb, sealer), nil
}

func connectCluster(ctx context.Context, redisURL string, sealer *Sealer) (*Store, error) {
	opts, err := redis.ParseClusterURL(redisURL)
	if err != nil {
		return nil, errors.New("instance store: INSTANCE_REDIS_URL is not a redis:// or rediss:// cluster URL")
	}
	if opts.ReadOnly || opts.RouteByLatency || opts.RouteRandomly {
		return nil, errors.New("instance store: INSTANCE_REDIS_URL must not enable replica reads (read_only, route_by_latency, route_randomly)")
	}
	opts.ContextTimeoutEnabled = true
	opts.Protocol = 2
	opts.MaintNotificationsConfig = &maintnotifications.Config{Mode: maintnotifications.ModeDisabled}
	cc := redis.NewClusterClient(opts)
	var masters atomic.Int32
	err = cc.ForEachMaster(ctx, func(ctx context.Context, node *redis.Client) error {
		if err := node.Ping(ctx).Err(); err != nil {
			return err
		}
		masters.Add(1)
		return nil
	})
	if err == nil && masters.Load() == 0 {
		err = errors.New("the cluster has no master serving slots")
	}
	if err != nil {
		_ = cc.Close()
		return nil, fmt.Errorf("instance store: redis: %w", err)
	}
	return New(cc, sealer), nil
}

func (s *Store) Close() { _ = s.rdb.Close() }

func (s *Store) instancesKey(subject string) string { return s.prefix + "instances:" + subject }

func unavailable(err error) error {
	slog.Error("instance store: redis", "error", err)
	return ErrUnavailable
}

func (s *Store) Get(ctx context.Context, subject string, instanceID uint64) (*domain.InstanceCredentials, error) {
	raw, err := s.rdb.HGet(ctx, s.instancesKey(subject), strconv.FormatUint(instanceID, 10)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, domain.ErrInstanceNotAttached
	}
	if err != nil {
		return nil, unavailable(err)
	}

	var r record
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("instance %d: unreadable record", instanceID)
	}
	token, err := s.sealer.open(subject, instanceID, r)
	if err != nil {
		return nil, err
	}
	return &domain.InstanceCredentials{InstanceID: instanceID, APIToken: token, APIURL: r.APIURL}, nil
}

func (s *Store) List(ctx context.Context, subject string) ([]domain.AttachedInstance, error) {
	all, err := s.rdb.HGetAll(ctx, s.instancesKey(subject)).Result()
	if err != nil {
		return nil, unavailable(err)
	}

	out := make([]domain.AttachedInstance, 0, len(all))
	for field, raw := range all {
		id, err := strconv.ParseUint(field, 10, 64)
		var r record
		if err != nil || json.Unmarshal([]byte(raw), &r) != nil {
			slog.Warn("instance store: unreadable record skipped", "instance_id", field)
			continue
		}
		out = append(out, domain.AttachedInstance{InstanceID: id, APIURL: r.APIURL, AttachedAt: r.AttachedAt})
	}
	slices.SortFunc(out, func(a, b domain.AttachedInstance) int { return cmp.Compare(a.InstanceID, b.InstanceID) })
	return out, nil
}

func (s *Store) Put(ctx context.Context, subject string, creds *domain.InstanceCredentials) error {
	if subject == "" || creds == nil || creds.InstanceID == 0 || creds.APIToken == "" || creds.APIURL == "" {
		return errors.New("subject, instance ID, API token and API URL are required")
	}
	key, field := s.instancesKey(subject), strconv.FormatUint(creds.InstanceID, 10)

	keyID, sealed := s.sealer.seal(subject, creds.InstanceID, creds.APIURL, creds.APIToken)
	r := record{
		APIURL:     creds.APIURL,
		KeyID:      keyID,
		Sealed:     sealed,
		AttachedAt: time.Now().UTC(),
	}

	raw, err := s.rdb.HGet(ctx, key, field).Bytes()
	switch {
	case err == nil:
		var old record
		if json.Unmarshal(raw, &old) == nil && !old.AttachedAt.IsZero() {
			r.AttachedAt = old.AttachedAt
		}
	case !errors.Is(err, redis.Nil):
		return unavailable(err)
	}

	value, _ := json.Marshal(r)
	if err := s.rdb.HSet(ctx, key, field, value).Err(); err != nil {
		return unavailable(err)
	}
	return nil
}

func (s *Store) Delete(ctx context.Context, subject string, instanceID uint64) error {
	if err := s.rdb.HDel(ctx, s.instancesKey(subject), strconv.FormatUint(instanceID, 10)).Err(); err != nil {
		return unavailable(err)
	}
	return nil
}
