//go:build !js

package client

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// creds is what pairing leaves, kept in a file only this user can read, as
// the desktop app keeps its device key: where the hub is, the identity key
// it proved, and this device's key, name and ticket, and the group's other
// entries with the one to try first.
type creds struct {
	URL string `json:"url"`
	// HubKey is the hub's identity key, base64 SPKI DER.
	HubKey string `json:"hubKey"`
	// DeviceKey is the device's P-256 key, PKCS#8 DER.
	DeviceKey []byte `json:"deviceKey"`
	// Device is the device's resource name, which signs in again.
	Device  string     `json:"device"`
	Token   string     `json:"token"`
	Entries []entryRef `json:"entries,omitempty"`
	Current int        `json:"current,omitempty"`
}

type entryRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Origin string `json:"origin"`
	Key    string `json:"key"`
}

// FileVault is the Vault of one hub in a file. A file that is not there yet
// holds a new device key, kept once pairing saves it.
type FileVault struct {
	path string

	mu  sync.Mutex
	c   creds
	key *ecdsa.PrivateKey
}

// DefaultVault is the file of this client, apart from the desktop app's data.
func DefaultVault() *FileVault {
	dir, err := os.UserConfigDir()
	if err != nil {
		panic(err)
	}
	path := filepath.Join(dir, "top.onemolchuan.code.native", "hub.json")
	v, err := OpenFileVault(path)
	if err != nil {
		panic(fmt.Errorf("读取配对信息 %s：%w", path, err))
	}
	return v
}

// OpenFileVault reads the vault at path.
func OpenFileVault(path string) (*FileVault, error) {
	v := &FileVault{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		v.key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		return v, err
	}
	if err == nil {
		err = json.Unmarshal(data, &v.c)
	}
	if err != nil {
		return nil, err
	}
	key, err := x509.ParsePKCS8PrivateKey(v.c.DeviceKey)
	if err != nil {
		return nil, fmt.Errorf("设备密钥：%w", err)
	}
	v.key = key.(*ecdsa.PrivateKey)
	return v, nil
}

// Paired reports whether pairing saved a hub in the file.
func (v *FileVault) Paired() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.c.URL != ""
}

func (v *FileVault) Group() (string, string, []*hubv1.Entry, int, bool, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	others := make([]*hubv1.Entry, len(v.c.Entries))
	for i, e := range v.c.Entries {
		pub, err := base64.StdEncoding.DecodeString(e.Key)
		if err != nil {
			return "", "", nil, 0, false, fmt.Errorf("入口 %s 的钉扎密钥：%w", e.Origin, err)
		}
		others[i] = &hubv1.Entry{Name: "entries/" + e.ID, Title: e.Title, Origin: e.Origin, PublicKey: pub}
	}
	return v.c.URL, v.c.HubKey, others, v.c.Current, true, nil
}

func (v *FileVault) Ticket() (string, string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.c.Token, v.c.Device, nil
}

func (v *FileVault) PublicKeySPKIDER() []byte {
	der, err := x509.MarshalPKIXPublicKey(&v.key.PublicKey)
	if err != nil {
		panic(err)
	}
	return der
}

func (v *FileVault) SignASN1DER(message []byte) ([]byte, error) {
	digest := sha256.Sum256(message)
	return ecdsa.SignASN1(rand.Reader, v.key, digest[:])
}

func (v *FileVault) SetTicket(ticket string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.c.Token = ticket
	return v.save()
}

// position is the index of the entry at origin in the URL followed by the
// others, as Group counts.
func (v *FileVault) position(origin string) (int, bool) {
	if origin == v.c.URL {
		return 0, true
	}
	if i := slices.IndexFunc(v.c.Entries, func(e entryRef) bool { return e.Origin == origin }); i >= 0 {
		return i + 1, true
	}
	return 0, false
}

func (v *FileVault) PinKey(origin, key string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	pos, ok := v.position(origin)
	if !ok {
		return fmt.Errorf("%s 不在这个 Hub 的入口列表里", origin)
	}
	if pos == 0 {
		v.c.HubKey = key
	} else {
		v.c.Entries[pos-1].Key = key
	}
	return v.save()
}

// SetCurrent keeps the entry at origin first, unless the entry list changed
// meanwhile and dropped it.
func (v *FileVault) SetCurrent(origin string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if i, ok := v.position(origin); ok {
		v.c.Current = i
	}
	return v.save()
}

// SetEntries keeps the roster's entries but the one at the URL, and the
// current entry current while it is listed.
func (v *FileVault) SetEntries(listed []*hubv1.Entry) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	current := v.c.URL
	if v.c.Current > 0 {
		current = v.c.Entries[v.c.Current-1].Origin
	}
	entries := make([]entryRef, 0, len(listed))
	for _, e := range listed {
		key := base64.StdEncoding.EncodeToString(e.PublicKey)
		if v.c.HubKey != "" && v.c.HubKey == key {
			continue
		}
		entries = append(entries, entryRef{ID: strings.TrimPrefix(e.Name, "entries/"), Title: e.Title, Origin: e.Origin, Key: key})
	}
	v.c.Entries = entries
	v.c.Current, _ = v.position(current)
	return v.save()
}

// SavePairing replaces what the file held, the device key apart.
func (v *FileVault) SavePairing(url, key, ticket, device string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.c = creds{URL: url, HubKey: key, Device: device, Token: ticket}
	return v.save()
}

// save writes the file. v.mu is held.
func (v *FileVault) save() error {
	der, err := x509.MarshalPKCS8PrivateKey(v.key)
	if err != nil {
		return err
	}
	v.c.DeviceKey = der
	data, err := json.Marshal(v.c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return err
	}
	// A file made by CreateTemp is 0600; renaming it replaces the old one whole.
	f, err := os.CreateTemp(filepath.Dir(v.path), ".hub-*.json")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		os.Remove(f.Name())
		return err
	}
	return os.Rename(f.Name(), v.path)
}
