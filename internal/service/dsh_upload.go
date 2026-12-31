package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/suanova/medrouter/internal/config"
)

const (
	// dshUploadsDirName is the subdirectory of the shared dsh volume MedRouter
	// writes to. The dsh pod mounts the same volume at /data, so the directory
	// is visible there as <DSH_UPLOAD_MOUNT>.
	dshUploadsDirName = "uploads"
)

// dshUploadTypes is the extension allowlist. The client Content-Type is never
// trusted; the extension only decides whether the file may be stored.
var dshUploadTypes = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".webp": true,
	".gif":  true,
	".bmp":  true,
	".heic": true,
	".heif": true,
	".pdf":  true,
	".doc":  true,
	".docx": true,
	".xls":  true,
	".xlsx": true,
	".ppt":  true,
	".pptx": true,
	".csv":  true,
	".txt":  true,
	".md":   true,
	".json": true,
	".yaml": true,
	".yml":  true,
	".xml":  true,
	".html": true,
	".zip":  true,
}

// scienceUploadTypes extends the chat allowlist with the common tabular,
// omics and notebook formats used by dsh-science. The client Content-Type is
// still ignored; these are storage decisions, not execution permissions.
var scienceUploadTypes = func() map[string]bool {
	types := make(map[string]bool, len(dshUploadTypes)+40)
	for extension := range dshUploadTypes {
		types[extension] = true
	}
	for _, extension := range []string{
		".tsv", ".tab", ".jsonl", ".ndjson", ".parquet", ".feather", ".arrow",
		".h5", ".hdf5", ".h5ad", ".loom", ".mtx", ".rds", ".rda",
		".npy", ".npz", ".pkl", ".pickle", ".r", ".rmd", ".ipynb", ".qmd",
		".fasta", ".fa", ".fna", ".faa", ".faa", ".fastq", ".fq",
		".gff", ".gff3", ".gtf", ".bed", ".vcf", ".bcf", ".sam", ".bam", ".cram",
		".pdb", ".cif", ".sdf", ".mol", ".mol2", ".newick", ".nwk",
		".gz", ".bz2", ".xz", ".zst", ".tar",
	} {
		types[extension] = true
	}
	return types
}()

// DshUploadConfig describes where attachments are written and what the agent
// sees. Dir is the gateway-side directory; Mount is the equivalent path inside
// the dsh container.
type DshUploadConfig struct {
	Dir      string
	Mount    string
	MaxBytes int64
	MaxFiles int
	Science  bool
}

// LoadDshUploadConfig reads the shared-volume layout. Both env values are
// mandatory: one without the other would point the agent at a file it cannot
// open.
func LoadDshUploadConfig(cfg *config.Config) (DshUploadConfig, error) {
	if cfg == nil || !cfg.DshUploadsEnabled() {
		return DshUploadConfig{}, errors.New("DSH uploads are not configured")
	}
	return DshUploadConfig{
		Dir:      filepath.Join(cfg.DshUploadRoot, dshUploadsDirName),
		Mount:    path.Join(cfg.DshUploadMount),
		MaxBytes: cfg.DshUploadMaxBytes,
		MaxFiles: cfg.DshUploadMaxFiles,
	}, nil
}

// LoadScienceUploadConfig reads the isolated science volume layout.
func LoadScienceUploadConfig(cfg *config.Config) (DshUploadConfig, error) {
	if cfg == nil || !cfg.ScienceUploadsEnabled() {
		return DshUploadConfig{}, errors.New("science uploads are not configured")
	}
	return DshUploadConfig{
		Dir:      filepath.Join(cfg.ScienceUploadRoot, dshUploadsDirName),
		Mount:    path.Join(cfg.ScienceUploadMount),
		MaxBytes: cfg.ScienceUploadMaxBytes,
		MaxFiles: cfg.ScienceUploadMaxFiles,
		Science:  true,
	}, nil
}

// DshUploadAccept returns the accepted extensions for the file picker.
func DshUploadAccept() []string { return dshUploadAccept(dshUploadTypes) }

// ScienceUploadAccept returns the scientific data extensions for the picker.
func ScienceUploadAccept() []string { return dshUploadAccept(scienceUploadTypes) }

func dshUploadAccept(types map[string]bool) []string {
	accept := make([]string, 0, len(types))
	for extension := range types {
		accept = append(accept, extension)
	}
	sort.Strings(accept)
	return accept
}

// SaveDshAttachment stores one upload under <Dir>/<userId> and returns the
// manifest entry the agent will read. The stored name gets a random prefix so
// two users (or two files with the same name) never collide.
func SaveDshAttachment(upload DshUploadConfig, userID int64, header *multipart.FileHeader) (DshAttachment, error) {
	return SaveDshAttachmentWithPath(upload, userID, header, "")
}

// dshUploadSessionIDPattern is shared by the storage layout and the HTTP
// validation layer: the id becomes a directory name beneath uploads/<userId>.
var dshUploadSessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,200}$`)

func validUploadSessionID(sessionID string) bool {
	return sessionID != "." && sessionID != ".." && dshUploadSessionIDPattern.MatchString(sessionID)
}

// SaveDshAttachmentWithPath stores one upload with an optional relative path
// from a folder selection. Science uploads preserve the folder structure under
// the user's upload directory; regular file picks keep the flat layout.
func SaveDshAttachmentWithPath(upload DshUploadConfig, userID int64, header *multipart.FileHeader, relativePath string) (DshAttachment, error) {
	return saveDshAttachmentWithPath(upload, userID, "", header, relativePath)
}

// SaveDshAttachmentInSession stores a science upload under
// uploads/<userId>/<sessionId>/ so files from different conversations cannot
// collide or leak into another conversation's attachment picker.
func SaveDshAttachmentInSession(upload DshUploadConfig, userID int64, sessionID string, header *multipart.FileHeader, relativePath string) (DshAttachment, error) {
	if !validUploadSessionID(sessionID) {
		return DshAttachment{}, errors.New("invalid session id")
	}
	return saveDshAttachmentWithPath(upload, userID, sessionID, header, relativePath)
}

func saveDshAttachmentWithPath(upload DshUploadConfig, userID int64, sessionID string, header *multipart.FileHeader, relativePath string) (DshAttachment, error) {
	if userID <= 0 {
		return DshAttachment{}, errors.New("invalid user")
	}
	if header.Size > upload.MaxBytes {
		return DshAttachment{}, fmt.Errorf("files can be at most %d MB", upload.MaxBytes>>20)
	}
	displayName, dirs, name, err := sanitizeDshUploadPath(header.Filename, relativePath, upload.Science)
	if err != nil {
		return DshAttachment{}, err
	}
	extension := strings.ToLower(filepath.Ext(name))
	allowed := dshUploadTypes
	if upload.Science {
		allowed = scienceUploadTypes
	}
	if !allowed[extension] {
		return DshAttachment{}, fmt.Errorf("unsupported file type: %s", extension)
	}
	userDir := dshUserUploadDir(upload.Dir, userID)
	uploadDir := userDir
	if sessionID != "" {
		uploadDir = filepath.Join(userDir, sessionID)
	}
	localDir := uploadDir
	if len(dirs) > 0 {
		localDir = filepath.Join(append([]string{uploadDir}, dirs...)...)
		rel, relErr := filepath.Rel(uploadDir, localDir)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return DshAttachment{}, errors.New("invalid folder path")
		}
	}
	if err := os.MkdirAll(localDir, 0o700); err != nil {
		return DshAttachment{}, fmt.Errorf("could not prepare the upload directory")
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return DshAttachment{}, fmt.Errorf("could not allocate an upload id")
	}
	storedName := hex.EncodeToString(random) + "-" + name
	storedPath := filepath.Join(localDir, storedName)

	source, err := header.Open()
	if err != nil {
		return DshAttachment{}, fmt.Errorf("could not read the uploaded file")
	}
	defer source.Close()
	target, err := os.OpenFile(storedPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return DshAttachment{}, fmt.Errorf("could not store the uploaded file")
	}
	written, copyErr := io.Copy(target, io.LimitReader(source, upload.MaxBytes+1))
	closeErr := target.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(storedPath)
		return DshAttachment{}, fmt.Errorf("could not store the uploaded file")
	}
	// The multipart header's Size is client-controlled; enforce the real count.
	if written > upload.MaxBytes {
		_ = os.Remove(storedPath)
		return DshAttachment{}, fmt.Errorf("files can be at most %d MB", upload.MaxBytes>>20)
	}

	mimeType := strings.TrimSpace(header.Header.Get("Content-Type"))
	if mimeType == "" {
		mimeType = mime.TypeByExtension(extension)
	}
	pathParts := []string{upload.Mount, strconv.FormatInt(userID, 10)}
	if sessionID != "" {
		pathParts = append(pathParts, sessionID)
	}
	pathParts = append(pathParts, dirs...)
	pathParts = append(pathParts, storedName)
	return DshAttachment{
		Name:     displayName,
		Path:     path.Join(pathParts...),
		MimeType: mimeType,
		Size:     written,
	}, nil
}

// ValidateDshAttachments accepts only files this user uploaded. Paths are the
// ones returned by SaveDshAttachment, so the prefix check plus the local stat
// rejects another user's directory, path traversal and /etc/passwd alike.
func ValidateDshAttachments(upload DshUploadConfig, userID int64, attachments []DshAttachment) error {
	if len(attachments) == 0 {
		return nil
	}
	if userID <= 0 {
		return errors.New("invalid user")
	}
	if len(attachments) > upload.MaxFiles {
		return fmt.Errorf("at most %d files can be attached", upload.MaxFiles)
	}
	userPrefix := path.Join(upload.Mount, strconv.FormatInt(userID, 10)) + "/"
	for _, attachment := range attachments {
		raw := strings.TrimSpace(attachment.Path)
		if raw == "" {
			return errors.New("each attachment needs a path")
		}
		// Clean collapses ".." and duplicate separators before the prefix check.
		cleaned := path.Clean(raw)
		if !strings.HasPrefix(cleaned, userPrefix) {
			return errors.New("attachment paths must come from this user's uploads")
		}
		local := filepath.Join(upload.Dir, strings.TrimPrefix(cleaned, upload.Mount))
		stat, statErr := os.Lstat(local)
		if statErr != nil || !stat.Mode().IsRegular() {
			return errors.New("attachment file is missing")
		}
	}
	return nil
}

// PrepareDshAttachmentsInSession validates that every attachment belongs to
// the user and, when a turn recovers under a fresh session id, copies files
// uploaded under the previous session into the new session directory so the
// new workspace owns its attachment files and the prompt can reference them.
func PrepareDshAttachmentsInSession(upload DshUploadConfig, userID int64, sessionID string, attachments []DshAttachment) ([]DshAttachment, error) {
	if !validUploadSessionID(sessionID) {
		return nil, errors.New("invalid session id")
	}
	if len(attachments) > upload.MaxFiles {
		return nil, fmt.Errorf("at most %d files can be attached", upload.MaxFiles)
	}
	if len(attachments) == 0 {
		return attachments, nil
	}
	userPrefix := path.Join(upload.Mount, strconv.FormatInt(userID, 10)) + "/"
	sessionPrefix := path.Join(upload.Mount, strconv.FormatInt(userID, 10), sessionID) + "/"
	sessionDir := filepath.Join(dshUserUploadDir(upload.Dir, userID), sessionID)
	result := make([]DshAttachment, 0, len(attachments))
	for _, attachment := range attachments {
		raw := strings.TrimSpace(attachment.Path)
		if raw == "" {
			return nil, errors.New("attachment path is required")
		}
		cleaned := path.Clean(raw)
		if !strings.HasPrefix(cleaned, userPrefix) {
			return nil, errors.New("attachment paths must come from this user's uploads")
		}
		source := filepath.Join(upload.Dir, strings.TrimPrefix(cleaned, upload.Mount))
		info, err := os.Stat(source)
		if err != nil || !info.Mode().IsRegular() {
			return nil, errors.New("attachment path does not name an uploaded file")
		}
		if info.Size() > upload.MaxBytes {
			return nil, fmt.Errorf("files can be at most %d MB", upload.MaxBytes>>20)
		}
		if strings.HasPrefix(cleaned, sessionPrefix) {
			result = append(result, attachment)
			continue
		}
		if err := os.MkdirAll(sessionDir, 0o700); err != nil {
			return nil, fmt.Errorf("could not prepare the upload directory")
		}
		random := make([]byte, 8)
		if _, err := rand.Read(random); err != nil {
			return nil, errors.New("could not allocate an upload id")
		}
		storedName := hex.EncodeToString(random) + "-" + filepath.Base(source)
		targetPath := filepath.Join(sessionDir, storedName)
		in, err := os.Open(source)
		if err != nil {
			return nil, fmt.Errorf("could not read the uploaded file")
		}
		out, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			_ = in.Close()
			return nil, fmt.Errorf("could not store the uploaded file")
		}
		_, copyErr := io.Copy(out, io.LimitReader(in, upload.MaxBytes+1))
		closeErr := out.Close()
		_ = in.Close()
		if copyErr != nil || closeErr != nil {
			_ = os.Remove(targetPath)
			return nil, fmt.Errorf("could not store the uploaded file")
		}
		updated := attachment
		updated.Path = path.Join(upload.Mount, strconv.FormatInt(userID, 10), sessionID, storedName)
		updated.Size = info.Size()
		result = append(result, updated)
	}
	return result, nil
}

// ValidateDshAttachmentsInSession narrows the upload check to one conversation
// directory (uploads/<userId>/<sessionId>/). It is used by Science submits
// when a session id is known.
func ValidateDshAttachmentsInSession(upload DshUploadConfig, userID int64, sessionID string, attachments []DshAttachment) error {
	if !validUploadSessionID(sessionID) {
		return errors.New("invalid session id")
	}
	if len(attachments) > upload.MaxFiles {
		return fmt.Errorf("at most %d files can be attached", upload.MaxFiles)
	}
	if len(attachments) == 0 {
		return nil
	}
	userPrefix := path.Join(upload.Mount, strconv.FormatInt(userID, 10), sessionID) + "/"
	for _, attachment := range attachments {
		raw := strings.TrimSpace(attachment.Path)
		if raw == "" {
			return errors.New("attachment path is required")
		}
		cleaned := path.Clean(raw)
		if !strings.HasPrefix(cleaned, userPrefix) || cleaned == strings.TrimSuffix(userPrefix, "/") {
			return errors.New("attachment paths must come from this session's uploads")
		}
		local := filepath.Join(upload.Dir, strings.TrimPrefix(cleaned, upload.Mount))
		info, err := os.Stat(local)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("attachment path does not name an uploaded file")
		}
	}
	return nil
}

func sanitizeDshUploadPath(filename, relativePath string, allowFolders bool) (string, []string, string, error) {
	if strings.TrimSpace(relativePath) == "" {
		name, err := sanitizeDshUploadName(filename)
		if err != nil {
			return "", nil, "", err
		}
		return name, nil, name, nil
	}
	if !allowFolders {
		return "", nil, "", errors.New("folder uploads are only supported for science attachments")
	}
	raw := strings.TrimSpace(strings.ReplaceAll(relativePath, "\\", "/"))
	if raw == "" || strings.HasPrefix(raw, "/") || len(raw) > 512 {
		return "", nil, "", errors.New("invalid folder path")
	}
	segments := strings.Split(raw, "/")
	if len(segments) < 1 || len(segments) > 12 {
		return "", nil, "", errors.New("folder path is too deep")
	}
	cleaned := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." || len(segment) > 180 {
			return "", nil, "", errors.New("invalid folder path")
		}
		for _, char := range segment {
			if char < 0x20 || char == 0x7f {
				return "", nil, "", errors.New("invalid folder path")
			}
		}
		cleaned = append(cleaned, segment)
	}
	name, err := sanitizeDshUploadName(cleaned[len(cleaned)-1])
	if err != nil {
		return "", nil, "", err
	}
	dirs := cleaned[:len(cleaned)-1]
	displayParts := append(append([]string{}, dirs...), name)
	return strings.Join(displayParts, "/"), dirs, name, nil
}

func sanitizeDshUploadName(raw string) (string, error) {
	// Windows clients send backslashes as separators; normalize before basename.
	name := filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	name = strings.Trim(name, ".")
	if name == "" {
		return "", errors.New("the uploaded file needs a name")
	}
	if len(name) > 180 {
		// Keep the extension and cut the stem on a rune boundary; slicing a
		// Chinese filename by bytes would leave half a character.
		extension := filepath.Ext(name)
		budget := 180 - len(extension)
		if budget < 1 {
			budget = 1
		}
		stem := strings.TrimSuffix(name, extension)
		var builder strings.Builder
		used := 0
		for _, char := range stem {
			size := utf8.RuneLen(char)
			if used+size > budget {
				break
			}
			builder.WriteRune(char)
			used += size
		}
		name = builder.String() + extension
	}
	return name, nil
}
