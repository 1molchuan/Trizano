package hub

import (
	"archive/tar"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
	_ "modernc.org/sqlite"
)

const backupHeader = "molchuan-backup-v1\n"

// Backup creates an age-encrypted tar archive of the hub's dataDir at outPath.
// It uses SQLite VACUUM INTO for hub.db so backups are consistent even while
// the hub is running. Runtime files (admin.sock, locks, pid, logs, temp files,
// ssh control sockets) are excluded.
func Backup(dataDir, outPath, passphrase string) error {
	if passphrase == "" {
		return errors.New("备份口令不能为空")
	}
	dataDir = filepath.Clean(dataDir)
	info, err := os.Stat(dataDir)
	if err != nil {
		return fmt.Errorf("无法读取数据目录 %s: %w", dataDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s 不是目录", dataDir)
	}

	recipient, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return fmt.Errorf("初始化加密参数失败: %w", err)
	}

	// Snapshot hub.db into a temporary file via VACUUM INTO when present.
	var dbSnapPath string
	dbPath := filepath.Join(dataDir, "hub.db")
	if _, err := os.Stat(dbPath); err == nil {
		snapDir, err := os.MkdirTemp("", "molchuan-backup-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(snapDir)
		dbSnapPath = filepath.Join(snapDir, "hub.db")
		if err := snapshotSQLite(dbPath, dbSnapPath); err != nil {
			return fmt.Errorf("快照数据库失败: %w", err)
		}
	}

	outDir := filepath.Dir(outPath)
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(outDir, ".molchuan-backup-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.WriteString(tmp, backupHeader); err != nil {
		_ = tmp.Close()
		return err
	}

	ageW, err := age.Encrypt(tmp, recipient)
	if err != nil {
		_ = tmp.Close()
		return err
	}
	tw := tar.NewWriter(ageW)

	if dbSnapPath != "" {
		if err := addFileToTar(tw, dbSnapPath, "hub.db"); err != nil {
			_ = tmp.Close()
			return err
		}
	}

	entries, err := os.ReadDir(dataDir)
	if err != nil {
		_ = tmp.Close()
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if skipBackupEntry(name) {
			continue
		}
		if entry.Type()&os.ModeType != 0 {
			// Skip directories (e.g. ssh/), sockets, symlinks, etc.
			continue
		}
		if err := addFileToTar(tw, filepath.Join(dataDir, name), name); err != nil {
			_ = tmp.Close()
			return err
		}
	}

	if err := tw.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := ageW.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Restore decrypts inPath and restores the hub's dataDir.
// It refuses to run if the hub is currently running (admin.sock accepts
// connections) or if dataDir is non-empty without force. When force is true,
// an existing non-empty dataDir is moved aside to <DIR>.bak-<timestamp> only
// after decryption and extraction succeed.
func Restore(dataDir, inPath, passphrase string, force bool) error {
	if passphrase == "" {
		return errors.New("备份口令不能为空")
	}
	dataDir = filepath.Clean(dataDir)

	if isAdminSocketLive(AdminSocket(dataDir)) {
		return fmt.Errorf("hub 正在运行（%s 可连接），请先停止 hub 再执行恢复", AdminSocket(dataDir))
	}

	nonEmpty, err := dirNonEmpty(dataDir)
	if err != nil {
		return err
	}
	if nonEmpty && !force {
		return fmt.Errorf("数据目录 %s 非空，如需覆盖请加上 --force", dataDir)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return fmt.Errorf("无法打开备份文件 %s: %w", inPath, err)
	}
	defer f.Close()

	hdr := make([]byte, len(backupHeader))
	if _, err := io.ReadFull(f, hdr); err != nil || !bytes.Equal(hdr, []byte(backupHeader)) {
		return errors.New("不支持的备份文件格式（期望 molchuan-backup-v1）")
	}

	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return fmt.Errorf("初始化解密参数失败: %w", err)
	}
	dec, err := age.Decrypt(f, id)
	if err != nil {
		return fmt.Errorf("解密备份失败（口令错误或文件已损坏）: %w", err)
	}

	parentDir := filepath.Dir(dataDir)
	if err := os.MkdirAll(parentDir, 0o700); err != nil {
		return err
	}
	stageDir, err := os.MkdirTemp(parentDir, ".molchuan-restore-*")
	if err != nil {
		return err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			_ = os.RemoveAll(stageDir)
		}
	}()
	if err := os.Chmod(stageDir, 0o700); err != nil {
		return err
	}

	tr := tar.NewReader(dec)
	for {
		th, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("解包备份失败: %w", err)
		}
		rel, err := sanitizeTarPath(th.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(stageDir, rel)
		switch th.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o700); err != nil {
				return err
			}
			if err := os.Chmod(target, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return fmt.Errorf("写入 %s 失败: %w", rel, err)
			}
			if err := out.Chmod(0o600); err != nil {
				_ = out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("备份包含不支持的条目类型: %s", th.Name)
		}
	}

	if nonEmpty {
		backupOld := fmt.Sprintf("%s.bak-%s", dataDir, time.Now().Format("20060102-150405"))
		if err := os.Rename(dataDir, backupOld); err != nil {
			return fmt.Errorf("备份旧数据目录失败: %w", err)
		}
	} else if _, err := os.Stat(dataDir); err == nil {
		if err := os.Remove(dataDir); err != nil {
			return fmt.Errorf("清理空数据目录失败: %w", err)
		}
	}

	if err := os.Rename(stageDir, dataDir); err != nil {
		return fmt.Errorf("写入恢复目录失败: %w", err)
	}
	cleanupStage = false
	return nil
}

func snapshotSQLite(srcPath, dstPath string) error {
	db, err := sql.Open("sqlite", "file:"+srcPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`VACUUM INTO ?`, dstPath); err != nil {
		return err
	}
	return nil
}

func skipBackupEntry(name string) bool {
	switch name {
	case "hub.db", "hub.db-wal", "hub.db-shm", "hub.db-journal",
		"admin.sock", "hub.lock", "hub.pid", "ssh":
		return true
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".log") || strings.HasSuffix(name, ".tmp") {
		return true
	}
	return false
}

func addFileToTar(tw *tar.Writer, srcPath, tarName string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	hdr := &tar.Header{
		Name:    filepath.ToSlash(tarName),
		Size:    fi.Size(),
		Mode:    0o600,
		ModTime: fi.ModTime(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

func isAdminSocketLive(sock string) bool {
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func dirNonEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(entries) > 0, nil
}

func sanitizeTarPath(name string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(name))
	if clean == "." || clean == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("备份包含非法路径 %q", name)
	}
	return clean, nil
}
