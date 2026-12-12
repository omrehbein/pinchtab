// Package workspace manages profile-scoped owners and durable, revocable credentials.
// Credentials authenticate tab owners without becoming a second ownership identity.
package workspace

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Credential authenticates one profile-scoped Workspace without owning its tabs.
type Credential struct {
	ID          string    `json:"credentialId"`
	WorkspaceID string    `json:"workspaceId"`
	ProfileID   string    `json:"profileId"`
	Label       string    `json:"label,omitempty"`
	Browser     string    `json:"browser,omitempty"`
	TokenHash   [32]byte  `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
	Status      string    `json:"status"`
}

// The auth modes agents.mode may name. ModeRequired is vocabulary, not
// behaviour: it is refused by config validation, because accepting it would
// promise session-only auth that the bearer token and the dashboard cookie still
// bypass. This package owns the set so the validator and the predicate cannot
// hold two copies of it.
const (
	ModeOff       = "off"
	ModePreferred = "preferred"
	ModeRequired  = "required"
)

// NormalizeMode is the canonical reading of a agents.mode value: case
// folded and trimmed, the way this codebase reads every other config enum. The
// validator and the predicate both go through it so the accepted set is spelled
// once, and so "Off" means off rather than being a typo that leaves an auth
// mechanism on.
func NormalizeMode(mode string) string {
	return strings.ToLower(strings.TrimSpace(mode))
}

// ModeServes reports whether a mode value leaves agent sessions serving. It is an
// allowlist, not a denylist: an empty value is the default (ModePreferred) and
// nothing else serves, so a value the validator refuses can never be read as
// "preferred" by a process that started anyway.
func ModeServes(mode string) bool {
	switch NormalizeMode(mode) {
	case "", ModePreferred:
		return true
	default:
		return false
	}
}

// Config controls store behavior.
type Config struct {
	Enabled     bool
	Mode        string
	PersistPath string
}

// Store persists profile agent identities and their authentication credentials.
type Store struct {
	mu          sync.Mutex
	credentials map[string]*Credential   // keyed by credential ID
	byTokenHash map[[32]byte]*Credential // secondary index: token hash → credential
	workspaces  map[WorkspaceKey]Workspace
	cfg         Config
	pairsPath   string // Set only by NewPairStore; legacy configuration does not apply.
	now         func() time.Time

	// Persistence is split off the data lock: a snapshot is built under mu (with
	// a monotonic saveSeq), then marshalled + written under saveMu so routine
	// session traffic isn't serialized behind disk I/O. writtenSeq (guarded by
	// saveMu) lets a writer skip a snapshot older than one already on disk, so a
	// stale snapshot can never clobber a fresher one.
	saveMu     sync.Mutex
	saveSeq    uint64 // guarded by mu
	writtenSeq uint64 // guarded by saveMu

}

const (
	StatusActive  = "active"
	StatusRevoked = "revoked"
)

// NewStore creates an identity and credential store.
func NewStore(cfg Config) *Store {
	s := &Store{
		credentials: make(map[string]*Credential),
		byTokenHash: make(map[[32]byte]*Credential),
		now:         time.Now,
		workspaces:  make(map[WorkspaceKey]Workspace),
	}
	s.applyConfig(cfg)
	s.loadPersisted()
	return s
}

const workspacePairStateFile = "workspace-pairs.json"

// NewPairStore loads and persists only the pair registry in stateDir.
func NewPairStore(stateDir string) (*Store, error) {
	if strings.TrimSpace(stateDir) == "" {
		return nil, fmt.Errorf("workspace pair state directory is required")
	}
	path := filepath.Join(stateDir, workspacePairStateFile)
	workspaces := make(map[WorkspaceKey]Workspace)
	data, err := os.ReadFile(path)
	if err == nil {
		workspaces, err = decodeWorkspacePairs(data)
		if err != nil {
			return nil, fmt.Errorf("validate %s: %w", workspacePairStateFile, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", workspacePairStateFile, err)
	}
	return &Store{workspaces: workspaces, pairsPath: path, now: time.Now}, nil
}

func decodeWorkspacePairs(data []byte) (map[WorkspaceKey]Workspace, error) {
	if !utf8.Valid(data) || !json.Valid(data) {
		return nil, fmt.Errorf("invalid workspace pair JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if start, _ := dec.Token(); start != json.Delim('[') {
		return nil, fmt.Errorf("workspace pairs must be an array")
	}
	workspaces := make(map[WorkspaceKey]Workspace)
	for index := 0; dec.More(); index++ {
		if start, _ := dec.Token(); start != json.Delim('{') {
			return nil, fmt.Errorf("workspace pair %d must be an object", index)
		}
		var key WorkspaceKey
		for dec.More() {
			field, _ := dec.Token()
			var id *string
			switch field {
			case "profileId":
				id = &key.ProfileID
			case "workspaceId":
				id = &key.WorkspaceID
			default:
				return nil, fmt.Errorf("unknown field in workspace pair %d", index)
			}
			if *id != "" {
				return nil, fmt.Errorf("duplicate field in workspace pair %d", index)
			}
			if err := dec.Decode(id); err != nil || strings.TrimSpace(*id) == "" {
				return nil, fmt.Errorf("invalid ID in workspace pair %d", index)
			}
		}
		_, _ = dec.Token() // Closing brace; json.Valid already checked the syntax.
		if !validWorkspacePair(key) {
			return nil, fmt.Errorf("invalid workspace pair %d", index)
		}
		if _, exists := workspaces[key]; exists {
			return nil, fmt.Errorf("duplicate workspace pair %d", index)
		}
		workspaces[key] = Workspace{ProfileID: key.ProfileID, WorkspaceID: key.WorkspaceID}
	}
	return workspaces, nil
}

func validWorkspacePair(key WorkspaceKey) bool {
	return validWorkspaceKey(key) && utf8.ValidString(key.ProfileID) && utf8.ValidString(key.WorkspaceID)
}

func (s *Store) Enabled() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Enabled && ModeServes(s.cfg.Mode)
}

func (s *Store) DisabledBy() []string {
	if s == nil {
		return []string{SettingEnabled, SettingMode}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	off := make([]string, 0, 2)
	if !s.cfg.Enabled {
		off = append(off, SettingEnabled)
	}
	if !ModeServes(s.cfg.Mode) {
		off = append(off, SettingMode)
	}
	return off
}

func (s *Store) PersistPath() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pairsPath != "" {
		return s.pairsPath
	}
	return s.cfg.PersistPath
}

func (s *Store) applyConfig(cfg Config) {
	if cfg.Mode == "" {
		cfg.Mode = ModePreferred
	}
	s.cfg = cfg
}

// Create generates a credential and returns its public ID and
// plaintext token. The token is returned exactly once and is never stored.
func (s *Store) Create(workspaceID, profileID, label, browser string) (sessionID, sessionToken string, err error) {
	if s == nil {
		return "", "", fmt.Errorf("store is nil")
	}
	if s.pairsPath != "" {
		return "", "", fmt.Errorf("workspace pair store does not issue credentials")
	}
	if strings.TrimSpace(workspaceID) == "" {
		return "", "", fmt.Errorf("agent id is required")
	}
	if strings.TrimSpace(profileID) == "" {
		return "", "", fmt.Errorf("profile id is required")
	}
	id, err := generateCredentialID()
	if err != nil {
		return "", "", err
	}
	token, err := generateToken()
	if err != nil {
		return "", "", err
	}
	session := &Credential{
		ID: id, WorkspaceID: workspaceID, ProfileID: profileID, Label: strings.TrimSpace(label), Browser: strings.TrimSpace(browser),
		TokenHash: hashToken(token), CreatedAt: s.now(), Status: StatusActive,
	}
	job, persist := s.registerCredential(session)
	if persist {
		s.writeSnapshot(job)
	}
	return id, token, nil
}

// registerCredential installs the credential and ensures its Workspace under one lock.
func (s *Store) registerCredential(session *Credential) (snapshotJob, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := WorkspaceKey{session.ProfileID, session.WorkspaceID}
	if _, exists := s.workspaces[key]; !exists {
		s.workspaces[key] = Workspace{ProfileID: session.ProfileID, WorkspaceID: session.WorkspaceID, Label: session.Label, Browser: session.Browser, CreatedAt: session.CreatedAt, Status: StatusActive}
	}
	s.credentials[session.ID] = session
	s.byTokenHash[session.TokenHash] = session
	return s.snapshotLocked()
}

// Authenticate validates a token and returns a copy of its credential.
func (s *Store) Authenticate(token string) (*Credential, bool) {
	return s.authenticate(token)
}

// AuthenticateWithoutTouch retains the non-mutating authentication compatibility entry point.
func (s *Store) AuthenticateWithoutTouch(token string) (*Credential, bool) {
	return s.authenticate(token)
}

func (s *Store) authenticate(token string) (*Credential, bool) {
	if s == nil || s.pairsPath != "" {
		return nil, false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, false
	}
	hash := hashToken(token)
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, found := s.byTokenHash[hash]
	if !found || sess.Status != StatusActive {
		return nil, false
	}
	if subtle.ConstantTimeCompare(hash[:], sess.TokenHash[:]) != 1 {
		return nil, false
	}
	return cloneCredentialLocked(sess), true
}

// Touch retains the compatibility check for an active credential without a lifetime mutation.
func (s *Store) Touch(sessionID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.credentials[strings.TrimSpace(sessionID)]
	return ok && sess.Status == StatusActive
}

// cloneCredentialLocked returns a copy so callers cannot mutate store-owned credential state.
// Caller must hold s.mu.
func cloneCredentialLocked(sess *Credential) *Credential {
	cp := *sess
	return &cp
}

// Get returns a defensive copy of a session by its public ID.
func (s *Store) Get(sessionID string) (*Credential, bool) {
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.credentials[strings.TrimSpace(sessionID)]
	if !ok {
		return nil, false
	}
	return cloneCredentialLocked(sess), true
}

// List returns defensive copies of all sessions.
func (s *Store) List() []Credential {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Credential, 0, len(s.credentials))
	for _, sess := range s.credentials {
		out = append(out, *cloneCredentialLocked(sess))
	}
	return out
}

// Revoke invalidates only this credential; Workspace ownership and tabs are unchanged.
func (s *Store) Revoke(sessionID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	sess, ok := s.credentials[strings.TrimSpace(sessionID)]
	if !ok {
		s.mu.Unlock()
		return false
	}
	sess.Status = StatusRevoked
	job, persist := s.snapshotLocked()
	s.mu.Unlock()
	if persist {
		s.writeSnapshot(job)
	}
	return true
}

// UpdateConfig applies new configuration.
func (s *Store) UpdateConfig(cfg Config) {
	if s == nil || s.pairsPath != "" {
		return
	}
	s.mu.Lock()
	s.applyConfig(cfg)
	job, persist := s.snapshotLocked()
	s.mu.Unlock()
	if persist {
		s.writeSnapshot(job)
	}
}

type persistedWorkspace struct {
	Workspace
	AgentID string `json:"agentId"`
}

func (record *persistedWorkspace) UnmarshalJSON(data []byte) error {
	type plain persistedWorkspace
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if _, present := fields["workspaceId"]; !present {
		decoded.WorkspaceID = decoded.AgentID
	}
	*record = persistedWorkspace(decoded)
	return nil
}

type persistedStore struct {
	SavedAt     time.Time             `json:"savedAt"`
	Workspaces  []Workspace           `json:"workspaces"`
	Agents      []persistedWorkspace  `json:"agents"`
	Credentials []persistedCredential `json:"credentials"`
	Sessions    []persistedCredential `json:"sessions,omitempty"`
}

type persistedCredential struct {
	ID          string          `json:"credentialId"`
	LegacyID    string          `json:"id,omitempty"`
	AgentID     string          `json:"agentId"`
	WorkspaceID json.RawMessage `json:"workspaceId,omitempty"`
	ProfileID   string          `json:"profileId"`
	Label       string          `json:"label,omitempty"`
	Browser     string          `json:"browser,omitempty"`
	TokenHash   string          `json:"tokenHash"`
	CreatedAt   time.Time       `json:"createdAt"`
	Status      string          `json:"status"`
}

// toPersisted maps an in-memory Credential to its on-disk record.
func (sess *Credential) toPersisted() persistedCredential {
	owner, _ := json.Marshal(sess.WorkspaceID)
	return persistedCredential{ID: sess.ID, WorkspaceID: owner, AgentID: sess.WorkspaceID, ProfileID: sess.ProfileID, Label: sess.Label, Browser: sess.Browser,
		TokenHash: hex.EncodeToString(sess.TokenHash[:]), CreatedAt: sess.CreatedAt, Status: sess.Status}
}

// toCredential maps an on-disk record back to an in-memory Credential, decoding and
// validating the token hash. ok=false means the record is malformed and should
// be skipped.
func (rec persistedCredential) toCredential() (*Credential, bool) {
	if rec.ID == "" {
		rec.ID = rec.LegacyID
	}
	tokenHash, err := hex.DecodeString(strings.TrimSpace(rec.TokenHash))
	if err != nil || len(tokenHash) != sha256.Size || strings.TrimSpace(rec.ProfileID) == "" {
		return nil, false
	}
	if len(rec.WorkspaceID) != 0 {
		var owner string
		if err := json.Unmarshal(rec.WorkspaceID, &owner); err != nil || strings.TrimSpace(owner) == "" {
			return nil, false
		}
		rec.AgentID = owner
	} else if strings.TrimSpace(rec.AgentID) == "" {
		rec.AgentID = rec.ID
	}
	if strings.TrimSpace(rec.AgentID) == "" {
		return nil, false
	}
	var hash [32]byte
	copy(hash[:], tokenHash)
	return &Credential{ID: rec.ID, WorkspaceID: rec.AgentID, ProfileID: rec.ProfileID, Label: rec.Label, Browser: rec.Browser,
		TokenHash: hash, CreatedAt: rec.CreatedAt, Status: rec.Status}, true
}

func (s *Store) loadPersisted() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg.PersistPath == "" {
		return
	}
	data, err := os.ReadFile(s.cfg.PersistPath)
	if err != nil {
		return
	}
	var persisted persistedStore
	if json.Unmarshal(data, &persisted) != nil {
		return
	}
	for _, legacy := range persisted.Agents {
		identity := legacy.Workspace

		if identity.ProfileID != "" && identity.WorkspaceID != "" {
			s.workspaces[WorkspaceKey{identity.ProfileID, identity.WorkspaceID}] = identity
		}
	}
	for _, identity := range persisted.Workspaces {
		if identity.ProfileID != "" && identity.WorkspaceID != "" {
			s.workspaces[WorkspaceKey{identity.ProfileID, identity.WorkspaceID}] = identity
		}
	}
	explicitOwners := make(map[WorkspaceKey]bool, len(s.workspaces))
	for key := range s.workspaces {
		explicitOwners[key] = true
	}
	for _, rec := range append(persisted.Sessions, persisted.Credentials...) {
		id := rec.ID
		if id == "" {
			id = rec.LegacyID
		}
		// A malformed primary record must still suppress its legacy projection.
		delete(s.credentials, id)
		if strings.TrimSpace(id) == "" {
			continue
		}
		sess, ok := rec.toCredential()
		if !ok {
			continue
		}
		key := WorkspaceKey{sess.ProfileID, sess.WorkspaceID}
		if existing, exists := s.workspaces[key]; !exists || (!explicitOwners[key] && sess.CreatedAt.Before(existing.CreatedAt)) {
			s.workspaces[key] = Workspace{ProfileID: sess.ProfileID, WorkspaceID: sess.WorkspaceID, Label: sess.Label, Browser: sess.Browser, CreatedAt: sess.CreatedAt, Status: StatusActive}
		}
		s.credentials[sess.ID] = sess
	}
	for _, sess := range s.credentials {
		// A shared hash cannot choose an owner by record or map iteration order.
		// Persist both revocations in compatibility projections on the next save.
		if previous := s.byTokenHash[sess.TokenHash]; previous != nil {
			previous.Status = StatusRevoked
			sess.Status = StatusRevoked
		}
		s.byTokenHash[sess.TokenHash] = sess
	}
}

// snapshotJob is a self-contained persistence snapshot stamped with a sequence,
// built under s.mu and written outside it.
type snapshotJob struct {
	snapshot persistedStore
	seq      uint64
	path     string
}

// snapshotLocked builds a self-contained value-copy snapshot of every session
// and stamps it with a monotonic sequence. Caller must hold s.mu. ok=false when
// persistence is disabled (no PersistPath), in which case there is nothing to write.
func (s *Store) snapshotLocked() (snapshotJob, bool) {
	if s.pairsPath != "" || s.cfg.PersistPath == "" {
		return snapshotJob{}, false
	}
	s.saveSeq++
	snapshot := persistedStore{
		SavedAt:     s.now().UTC(),
		Workspaces:  make([]Workspace, 0, len(s.workspaces)),
		Agents:      make([]persistedWorkspace, 0, len(s.workspaces)),
		Credentials: make([]persistedCredential, 0, len(s.credentials)),
	}
	for _, identity := range s.workspaces {
		snapshot.Workspaces = append(snapshot.Workspaces, identity)
		snapshot.Agents = append(snapshot.Agents, persistedWorkspace{Workspace: identity, AgentID: identity.WorkspaceID})
	}
	for _, sess := range s.credentials {
		record := sess.toPersisted()
		snapshot.Credentials = append(snapshot.Credentials, record)
		// Retain the previous reader shape during the compatibility window.
		record.LegacyID = record.ID
		snapshot.Sessions = append(snapshot.Sessions, record)
	}
	return snapshotJob{snapshot: snapshot, seq: s.saveSeq, path: s.cfg.PersistPath}, true
}

// writeSnapshot marshals and atomically writes a snapshot outside s.mu. Writers
// serialize on saveMu; a snapshot older than one already written is skipped so a
// stale snapshot can never clobber a fresher one.
func (s *Store) writeSnapshot(job snapshotJob) {
	if job.path == "" {
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	if job.seq <= s.writtenSeq {
		return
	}
	s.writtenSeq = job.seq

	data, err := json.MarshalIndent(job.snapshot, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(job.path), 0755); err != nil {
		return
	}
	tmpPath := job.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return
	}
	_ = os.Rename(tmpPath, job.path)
}

func generateCredentialID() (string, error) {
	return generatePrefixedHex(idRandomBytes)
}

func generateToken() (string, error) {
	return generatePrefixedHex(tokenRandomBytes)
}

func generatePrefixedHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return IDPrefix + hex.EncodeToString(buf), nil
}

func hashToken(token string) [32]byte {
	return sha256.Sum256([]byte(strings.TrimSpace(token)))
}

// buildWorkspacePairSnapshot encodes only the registry keys, in literal pair
// order. The caller must hold the registry lock while this reads the map.
func buildWorkspacePairSnapshot(workspaces map[WorkspaceKey]Workspace) ([]byte, error) {
	type pair struct {
		ProfileID   string `json:"profileId"`
		WorkspaceID string `json:"workspaceId"`
	}
	pairs := make([]pair, 0, len(workspaces))
	for key := range workspaces {
		if strings.TrimSpace(key.ProfileID) == "" || strings.TrimSpace(key.WorkspaceID) == "" ||
			!utf8.ValidString(key.ProfileID) || !utf8.ValidString(key.WorkspaceID) {
			return nil, fmt.Errorf("invalid workspace pair in registry")
		}
		pairs = append(pairs, pair{ProfileID: key.ProfileID, WorkspaceID: key.WorkspaceID})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].ProfileID != pairs[j].ProfileID {
			return pairs[i].ProfileID < pairs[j].ProfileID
		}
		return pairs[i].WorkspaceID < pairs[j].WorkspaceID
	})
	return json.Marshal(pairs)
}

// writePairSnapshotLocked publishes the current pair snapshot while s.mu is held.
func (s *Store) writePairSnapshotLocked() error {
	data, err := buildWorkspacePairSnapshot(s.workspaces)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.pairsPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	tmp := ".workspace-pairs-" + rand.Text() + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = root.Remove(tmp)
		}
	}()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := root.Rename(tmp, workspacePairStateFile); err != nil {
		return err
	}
	published = true
	return nil
}
