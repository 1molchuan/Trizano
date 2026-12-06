package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallManagedSkillRespectsUserEdits(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "trizano-delegation")
	if err := installManagedSkill(dir, "v1 content"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if string(got) != "v1 content" {
		t.Fatalf("got %q", got)
	}
	// Unmodified managed file upgrades cleanly.
	if err := installManagedSkill(dir, "v2 content"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if string(got) != "v2 content" {
		t.Fatalf("upgrade failed, got %q", got)
	}
	// User-customized file must NEVER be overwritten.
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("user custom"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installManagedSkill(dir, "v3 content"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if string(got) != "user custom" {
		t.Fatalf("user file was overwritten: %q", got)
	}
	if !strings.Contains(managedDelegationSkill, "delegate start") {
		t.Fatalf("managed skill missing delegate start guidance")
	}
}

func TestHermesDelegationSkills(t *testing.T) {
	t.Run("HERMES_HOME set and exists", func(t *testing.T) {
		home := t.TempDir()
		custom := filepath.Join(t.TempDir(), "custom-hermes")
		if err := os.MkdirAll(custom, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HERMES_HOME", custom)
		ensureDelegationSkills(home)

		skillPath := filepath.Join(custom, "skills", "trizano-delegation", "SKILL.md")
		if _, err := os.Stat(skillPath); err != nil {
			t.Fatalf("expected skill installed under HERMES_HOME: %v", err)
		}
		if _, err := os.Stat(filepath.Join(home, ".hermes")); err == nil {
			t.Fatalf("should not create ~/.hermes when HERMES_HOME is set")
		}
	})

	t.Run("active_profile resolves to profile skills dir", func(t *testing.T) {
		home := t.TempDir()
		hermesDir := filepath.Join(home, ".hermes")
		profileDir := filepath.Join(hermesDir, "profiles", "work")
		if err := os.MkdirAll(profileDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(hermesDir, "active_profile"), []byte("work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HERMES_HOME", "")
		ensureDelegationSkills(home)

		skillPath := filepath.Join(profileDir, "skills", "trizano-delegation", "SKILL.md")
		if _, err := os.Stat(skillPath); err != nil {
			t.Fatalf("expected skill installed under active profile: %v", err)
		}
		if _, err := os.Stat(filepath.Join(hermesDir, "skills", "trizano-delegation", "SKILL.md")); err == nil {
			t.Fatalf("should not write to default ~/.hermes/skills when non-default profile is active")
		}
	})

	t.Run("missing directory is not created", func(t *testing.T) {
		home := t.TempDir()
		missing := filepath.Join(t.TempDir(), "does-not-exist")
		t.Setenv("HERMES_HOME", missing)
		ensureDelegationSkills(home)
		if _, err := os.Stat(missing); err == nil {
			t.Fatalf("should not create nonexistent HERMES_HOME")
		}

		t.Setenv("HERMES_HOME", "")
		ensureDelegationSkills(home)
		if _, err := os.Stat(filepath.Join(home, ".hermes")); err == nil {
			t.Fatalf("should not create nonexistent ~/.hermes")
		}
	})
}
