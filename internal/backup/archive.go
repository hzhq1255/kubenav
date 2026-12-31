package backup

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/hzhq1255/kubenav/internal/common/localfs"
	"github.com/hzhq1255/kubenav/internal/environment/model"
	"github.com/hzhq1255/kubenav/internal/kube"
	"github.com/hzhq1255/kubenav/internal/storage"
)

const (
	// v1 和 v2 共用成员名，不随活动库布局变更。
	database      = "kswitch.db"
	configs       = "configs"
	manifestName  = "manifest.json"
	legacyVersion = 1
	version       = 2
	maxManifest   = 4 << 20
	maxContents   = 512 << 20
)

type record struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Hash string `json:"sha256"`
}

type manifest struct {
	Version int      `json:"version"`
	Files   []record `json:"files"`
}

type Preview struct {
	Count        int
	Names        []string
	Dependencies map[string]int
}

var configName = regexp.MustCompile(`^configs/[a-f0-9]{32}\.yaml$`)
var hashName = regexp.MustCompile(`^[a-f0-9]{64}$`)

func nameFor(id string) string { return configs + "/" + id + ".yaml" }

type SnapshotSource interface {
	WithSnapshot(func(storage.SnapshotReader) error) error
}

type RestoreDestination interface {
	SnapshotPath() string
	ConfigPath(id string) string
	ReadEntries(storage.SnapshotFormat) ([]model.Entry, error)
	Seal([]model.Entry) error
}

type Archive interface {
	Create(SnapshotSource, string) error
	PrepareRestore(string, RestoreDestination) (Preview, error)
}

// 普通恢复兼容旧归档；迁前备份写入和回读都限定为旧程序可用的格式。
type archive struct{ legacyOnly bool }

func New() Archive { return archive{} }

func (a archive) snapshotFormat(v int) (storage.SnapshotFormat, error) {
	switch {
	case v == legacyVersion:
		return storage.SnapshotLegacy, nil
	case v == version && !a.legacyOnly:
		return storage.SnapshotProbe, nil
	default:
		return 0, errFormatVersion
	}
}

// 升级期间已经持有库锁，直接使用同一份快照，避免二次加锁。
type lockedSource struct{ storage.SnapshotReader }

func (s lockedSource) WithSnapshot(fn func(storage.SnapshotReader) error) error {
	return fn(s.SnapshotReader)
}

func MigrationBackup(reader storage.SnapshotReader, stage storage.RestoreStage, path string) error {
	a := archive{legacyOnly: true}
	if err := a.Create(lockedSource{reader}, path); err != nil {
		return err
	}
	_, err := a.PrepareRestore(path, stage)
	return err
}

func (a archive) Create(store SnapshotSource, output string) error {
	// 仅解析已有父目录，暂存和发布使用同一目录，末级软链仍由 Lstat 拒绝。
	parent, name := filepath.Split(output)
	if parent == "" {
		parent = "."
	}
	parent, err := localfs.ResolveDir(parent)
	if err != nil {
		return err
	}
	output = filepath.Join(parent, name)
	if _, err := os.Lstat(output); err == nil {
		return errOutputExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".kswitch-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	temp := filepath.Join(stage, "archive")
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	g := gzip.NewWriter(file)
	t := tar.NewWriter(g)
	err = store.WithSnapshot(func(tx storage.SnapshotReader) error {
		return a.writeSnapshot(tx, stage, t)
	})
	if err := errors.Join(err, t.Close(), g.Close(), file.Sync(), file.Close()); err != nil {
		return err
	}
	// 将完整文件硬链接到目标路径。如果初检之后有其他进程创建了目标，操作会失败且不会覆盖它。
	if err := os.Link(temp, output); err != nil {
		return err
	}
	return localfs.SyncDirectory(parent)
}

func (a archive) writeSnapshot(tx storage.SnapshotReader, stage string, w *tar.Writer) error {
	entries, err := tx.SnapshotInventory()
	if err != nil {
		return err
	}
	description := manifest{Version: version}
	if a.legacyOnly {
		description.Version = legacyVersion
	}
	format, err := a.snapshotFormat(description.Version)
	if err != nil {
		return err
	}
	dbPath := filepath.Join(stage, "snapshot")
	if err := tx.Snapshot(dbPath, format); err != nil {
		return err
	}
	db, err := os.Open(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(db, maxContents+1))
	if err != nil {
		return err
	}
	description.Files = []record{{database, size, hex.EncodeToString(digest.Sum(nil))}}
	if _, err := db.Seek(0, io.SeekStart); err != nil {
		return err
	}
	for _, item := range entries {
		description.Files = append(description.Files, record{nameFor(item.ID), item.Size, item.Digest})
	}
	if _, err := fileRecords(description); err != nil {
		return err
	}
	metadata, err := json.Marshal(description)
	if err != nil {
		return err
	}
	if len(metadata) > maxManifest {
		return errManifestSize
	}
	if err := tarFile(w, manifestName, int64(len(metadata)), bytes.NewReader(metadata)); err != nil {
		return err
	}
	if err := tarFile(w, database, size, db); err != nil {
		return err
	}
	for i, entry := range entries {
		data, err := tx.Read(entry.Entry)
		if err != nil {
			return err
		}
		if _, err := kube.InspectManaged(data, entry.Context); err != nil {
			return errInvalidConfig
		}
		rec := description.Files[i+1]
		if int64(len(data)) != rec.Size {
			return errConfigChanged
		}
		if err := tarFile(w, rec.Path, rec.Size, bytes.NewReader(data)); err != nil {
			return err
		}
	}
	return nil
}

func tarFile(archive *tar.Writer, name string, size int64, source io.Reader) error {
	if err := archive.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0600, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR}); err != nil {
		return err
	}
	n, err := io.Copy(archive, source)
	if err != nil {
		return err
	}
	if n != size {
		return errBackupSize
	}
	return nil
}

func fileRecords(description manifest) (map[string]record, error) {
	expected := make(map[string]record, len(description.Files))
	var total int64
	for _, file := range description.Files {
		if (file.Path != database && !configName.MatchString(file.Path)) || !hashName.MatchString(file.Hash) {
			return nil, errManifestPath
		}
		if _, exists := expected[file.Path]; exists {
			return nil, errDuplicatePath
		}
		if file.Size <= 0 || file.Size > maxContents-total || (file.Path != database && file.Size > kube.MaxConfigBytes) {
			return nil, errArchiveSize
		}
		total += file.Size
		expected[file.Path] = file
	}
	if _, exists := expected[database]; !exists {
		return nil, errMissingSnapshot
	}
	return expected, nil
}

type inventory struct {
	format storage.SnapshotFormat
	files  map[string]record
}

func (a archive) unpack(input string, stage RestoreDestination) (*inventory, error) {
	file, err := os.OpenFile(input, syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 {
		return nil, errFileMode
	}
	if stat.Size() > maxContents+2*maxManifest {
		return nil, errCompressedSize
	}
	raw := bufio.NewReader(file)
	stream, err := gzip.NewReader(raw)
	if err != nil {
		return nil, errGzip
	}
	stream.Multistream(false)
	defer stream.Close()
	reader := tar.NewReader(stream)
	header, err := reader.Next()
	if err != nil || !plainFile(header) || header.Name != manifestName || header.Size > maxManifest {
		return nil, errMissingManifest
	}
	var description manifest
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&description); err != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errManifest
	}
	format, err := a.snapshotFormat(description.Version)
	if err != nil {
		return nil, err
	}
	expected, err := fileRecords(description)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(expected))
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil || !plainFile(header) {
			return nil, errMember
		}
		rec, exists := expected[header.Name]
		if !exists || seen[header.Name] || rec.Size != header.Size {
			return nil, errUnexpectedMember
		}
		output := stage.SnapshotPath()
		if rec.Path != database {
			// fileRecords 已验证成员名；只将 ID 交给 storage 映射到实际布局。
			id := strings.TrimSuffix(strings.TrimPrefix(rec.Path, configs+"/"), ".yaml")
			output = stage.ConfigPath(id)
		}
		if err := unpackMember(reader, output, rec.Hash); err != nil {
			return nil, err
		}
		seen[header.Name] = true
	}
	if len(seen) != len(expected) {
		return nil, errMissingFiles
	}
	if _, err := io.CopyN(io.Discard, stream, 1); err != io.EOF {
		return nil, errChecksum
	}
	if _, err := raw.Peek(1); err != io.EOF {
		return nil, errTrailingData
	}
	return &inventory{format: format, files: expected}, nil
}

func plainFile(header *tar.Header) bool {
	return header != nil && header.Typeflag == tar.TypeReg && header.Linkname == "" && len(header.PAXRecords) == 0
}

func unpackMember(reader io.Reader, output, checksum string) error {
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	digest := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, digest), reader)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != checksum {
		return errMemberChecksum
	}
	return nil
}

// PrepareRestore 解包并验证归档，返回可供确认的摘要，但不检查或修改目标库。
func (a archive) PrepareRestore(input string, stage RestoreDestination) (Preview, error) {
	snapshot, err := a.unpack(input, stage)
	if err != nil {
		return Preview{}, err
	}
	entries, err := stage.ReadEntries(snapshot.format)
	if err != nil {
		return Preview{}, fmt.Errorf("%w: %w", ErrSnapshot, err)
	}
	preview := Preview{Count: len(entries), Dependencies: make(map[string]int)}
	if len(entries)+1 != len(snapshot.files) {
		return Preview{}, errSnapshotFiles
	}
	for _, item := range entries {
		name := nameFor(item.ID)
		if rec, exists := snapshot.files[name]; !exists || rec.Hash != item.Digest {
			return Preview{}, errSnapshotChecksum
		}
		data, err := kube.ReadFile(stage.ConfigPath(item.ID))
		if err != nil {
			return Preview{}, err
		}
		detail, err := kube.InspectManaged(data, item.Context)
		if err != nil {
			return Preview{}, errSnapshotConfig
		}
		for _, dependency := range detail.Dependencies {
			preview.Dependencies[dependency]++
		}
		if len(preview.Names) < 3 {
			preview.Names = append(preview.Names, item.Name)
		}
	}
	if err := stage.Seal(entries); err != nil {
		return Preview{}, err
	}
	return preview, nil
}
