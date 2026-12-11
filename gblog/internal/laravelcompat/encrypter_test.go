package laravelcompat

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

type phpFixtures struct {
	Key   string `json:"key"`
	Cases []struct {
		Plain   string `json:"plain"`
		Payload string `json:"payload"`
	} `json:"cases"`
	Bcrypt struct {
		Password string `json:"password"`
		Hash     string `json:"hash"`
	} `json:"bcrypt"`
}

func loadFixtures(t *testing.T) phpFixtures {
	t.Helper()
	raw, err := os.ReadFile("testdata/php-fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var f phpFixtures
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func newTestEncrypter(t *testing.T, appKey string) *Encrypter {
	t.Helper()
	key, err := ParseKey(appKey)
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEncrypter(key)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestDecryptsPayloadsMadeByLaravel(t *testing.T) {
	f := loadFixtures(t)
	e := newTestEncrypter(t, f.Key)
	for _, c := range f.Cases {
		got, err := e.DecryptString(c.Payload)
		if err != nil {
			t.Fatalf("decrypt %q: %v", c.Plain, err)
		}
		if got != c.Plain {
			t.Fatalf("got %q, want %q", got, c.Plain)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	e := newTestEncrypter(t, loadFixtures(t).Key)
	for _, plain := range []string{"", "a", "exactly sixteen!", "re_live_key with ünïcode"} {
		payload, err := e.EncryptString(plain)
		if err != nil {
			t.Fatal(err)
		}
		got, err := e.DecryptString(payload)
		if err != nil || got != plain {
			t.Fatalf("round trip %q: got %q, %v", plain, got, err)
		}
	}
}

func TestRejectsTamperedPayloads(t *testing.T) {
	f := loadFixtures(t)
	e := newTestEncrypter(t, f.Key)
	raw, _ := base64.StdEncoding.DecodeString(f.Cases[0].Payload)
	var p map[string]string
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	p["mac"] = strings.Repeat("0", 64)
	tampered, _ := json.Marshal(p)

	other := newTestEncrypter(t, "base64:"+base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	for name, payload := range map[string]string{
		"bad mac":     base64.StdEncoding.EncodeToString(tampered),
		"not base64":  "%%%",
		"not json":    base64.StdEncoding.EncodeToString([]byte("plain")),
		"missing all": base64.StdEncoding.EncodeToString([]byte("{}")),
	} {
		if _, err := e.DecryptString(payload); err != ErrDecrypt {
			t.Errorf("%s: want ErrDecrypt, got %v", name, err)
		}
	}
	if _, err := other.DecryptString(f.Cases[0].Payload); err != ErrDecrypt {
		t.Errorf("wrong key: want ErrDecrypt, got %v", err)
	}
}

func TestPreviousKeysDecrypt(t *testing.T) {
	f := loadFixtures(t)
	old, _ := ParseKey(f.Key)
	current := []byte(strings.Repeat("n", 32))
	e, err := NewEncrypter(current, old)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.DecryptString(f.Cases[0].Payload); err != nil || got != f.Cases[0].Plain {
		t.Fatalf("previous key: got %q, %v", got, err)
	}
}

func TestParseKey(t *testing.T) {
	if _, err := ParseKey("base64:short"); err == nil {
		t.Fatal("expected error for short key")
	}
	if k, err := ParseKey(strings.Repeat("r", 32)); err != nil || len(k) != 32 {
		t.Fatalf("raw key: %v", err)
	}
}

func TestBcryptAcceptsLaravelHashes(t *testing.T) {
	f := loadFixtures(t)
	if !strings.HasPrefix(f.Bcrypt.Hash, "$2y$") {
		t.Fatalf("fixture should be a PHP $2y$ hash, got %q", f.Bcrypt.Hash[:4])
	}
	if err := bcrypt.CompareHashAndPassword([]byte(f.Bcrypt.Hash), []byte(f.Bcrypt.Password)); err != nil {
		t.Fatalf("PHP hash rejected: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(f.Bcrypt.Hash), []byte("wrong")); err == nil {
		t.Fatal("wrong password accepted")
	}
}

// TestPHPReadsGoOutput checks the other direction (rollback safety). It needs PHP and the
// Laravel vendor directory, so it only runs inside the larablogs checkout.
func TestPHPReadsGoOutput(t *testing.T) {
	script, _ := filepath.Abs("../../../parity/encrypter.php")
	if _, err := exec.LookPath("php"); err != nil {
		t.Skip("php not installed")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(script), "../vendor/autoload.php")); err != nil {
		t.Skip("Laravel vendor directory not available")
	}
	f := loadFixtures(t)
	e := newTestEncrypter(t, f.Key)
	plain := "re_from_go ✓"
	payload, err := e.EncryptString(plain)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("php", script, "decrypt", f.Key)
	cmd.Stdin = strings.NewReader(payload)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("php decrypt: %v\n%s", err, out)
	}
	if string(out) != plain {
		t.Fatalf("php decrypted %q, want %q", out, plain)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("go made this"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	verify := exec.Command("php", "-r", `exit(password_verify($argv[1], $argv[2]) ? 0 : 1);`, "go made this", string(hash))
	if err := verify.Run(); err != nil {
		t.Fatalf("PHP rejected Go bcrypt hash: %v", err)
	}
}
