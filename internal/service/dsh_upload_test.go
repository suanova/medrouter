package service

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suanova/medrouter/internal/config"
)

func dshUploadTestConfig(t *testing.T, maxBytes int64, maxFiles int) DshUploadConfig {
	t.Helper()
	root := filepath.Join(t.TempDir(), "dsh")
	return DshUploadConfig{
		Dir:      filepath.Join(root, dshUploadsDirName),
		Mount:    "/data/uploads",
		MaxBytes: maxBytes,
		MaxFiles: maxFiles,
	}
}

func multipartHeader(t *testing.T, filename, content string) *multipart.FileHeader {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write part: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest("POST", "/chat/uploads", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatalf("ParseMultipartForm: %v", err)
	}
	return req.MultipartForm.File["file"][0]
}

func TestSaveDshAttachmentStoresInsideUserDir(t *testing.T) {
	upload := dshUploadTestConfig(t, 1<<20, 5)
	attachment, err := SaveDshAttachment(upload, 42, multipartHeader(t, "报告.pdf", "pdf-bytes"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if attachment.Name != "报告.pdf" {
		t.Fatalf("name = %q", attachment.Name)
	}
	if !strings.HasPrefix(attachment.Path, "/data/uploads/42/") {
		t.Fatalf("path = %q", attachment.Path)
	}
	stored := filepath.Join(upload.Dir, "42", filepath.Base(attachment.Path))
	if info, err := os.Stat(stored); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("stored file missing: %v", err)
	}
	if err := ValidateDshAttachments(upload, 42, []DshAttachment{attachment}); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestValidateDshAttachmentsRejectsOtherUsersAndTraversal(t *testing.T) {
	upload := dshUploadTestConfig(t, 1<<20, 5)
	owned, err := SaveDshAttachment(upload, 1, multipartHeader(t, "notes.txt", "hi"))
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	other, err := SaveDshAttachment(upload, 2, multipartHeader(t, "notes.txt", "hi"))
	if err != nil {
		t.Fatalf("Save other: %v", err)
	}

	cases := []struct {
		name   string
		userID int64
		path   string
	}{
		{name: "another user's file", userID: 1, path: other.Path},
		{name: "traversal out of the user dir", userID: 1, path: "/data/uploads/1/../../2/" + filepath.Base(other.Path)},
		{name: "host file", userID: 1, path: "/etc/passwd"},
		{name: "missing file", userID: 1, path: "/data/uploads/1/missing.pdf"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateDshAttachments(upload, tc.userID, []DshAttachment{{Path: tc.path}}); err == nil {
				t.Fatalf("expected rejection for %q", tc.path)
			}
		})
	}
	// The owner's own file still passes after all those rejections.
	if err := ValidateDshAttachments(upload, 1, []DshAttachment{owned}); err != nil {
		t.Fatalf("owner validation: %v", err)
	}
}

func TestSaveDshAttachmentEnforcesLimits(t *testing.T) {
	upload := dshUploadTestConfig(t, 8, 5)
	if _, err := SaveDshAttachment(upload, 1, multipartHeader(t, "big.txt", "more than eight bytes")); err == nil {
		t.Fatal("expected an oversize rejection")
	}
	if _, err := SaveDshAttachment(upload, 1, multipartHeader(t, "evil.exe", "x")); err == nil {
		t.Fatal("expected an unsupported-extension rejection")
	}
	if _, err := SaveDshAttachment(upload, 1, multipartHeader(t, "../../escape.txt", "x")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	entries, err := os.ReadDir(filepath.Join(upload.Dir, "1"))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %d", len(entries))
	}
	// The basename is kept, the separators are not.
	if strings.Contains(entries[0].Name(), "/") {
		t.Fatalf("stored name = %q", entries[0].Name())
	}
}

func TestCleanupDshUploadsHonoursAgeAndCap(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "7")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	now := time.Now()
	ages := map[string]time.Duration{
		"old-1.txt": 48 * time.Hour,
		"old-2.txt": 24 * time.Hour,
		"new-1.txt": time.Hour,
		"new-2.txt": time.Minute,
	}
	for name, age := range ages {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatalf("Chtimes: %v", err)
		}
	}
	// Unrelated files and directories must survive.
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "not-a-user"), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	removed, err := CleanupDshUploads(root, DshUploadRetention{Age: 30 * time.Hour, MaxFiles: 1}, now)
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	// old-1 exceeds the age, and everything after the newest one exceeds the cap.
	if removed != 3 {
		t.Fatalf("removed = %d, want 3", removed)
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(left) != 1 || left[0].Name() != "new-2.txt" {
		t.Fatalf("left = %v", left)
	}
	if _, err := os.Stat(filepath.Join(root, "keep.txt")); err != nil {
		t.Fatalf("unrelated file was removed: %v", err)
	}
}

func TestScienceUploadsUseSeparateVolumeAndExtendedTypes(t *testing.T) {
	cfg := &config.Config{
		ScienceEnabled:               true,
		ScienceUploadRoot:            filepath.Join(t.TempDir(), "science"),
		ScienceUploadMount:           "/data/uploads",
		ScienceUploadMaxBytes:        1 << 20,
		ScienceUploadMaxFiles:        5,
		ScienceUploadRetention:       24 * time.Hour,
		ScienceUploadMaxFilesPerUser: 10,
	}
	upload, err := LoadScienceUploadConfig(cfg)
	if err != nil {
		t.Fatalf("LoadScienceUploadConfig: %v", err)
	}
	if !upload.Science || filepath.Base(upload.Dir) != dshUploadsDirName {
		t.Fatalf("upload = %+v", upload)
	}
	attachment, err := SaveDshAttachment(upload, 7, multipartHeader(t, "reads.fastq", "@r1\nACGT\n+\nIIII\n"))
	if err != nil {
		t.Fatalf("science SaveDshAttachment: %v", err)
	}
	if !strings.HasPrefix(attachment.Path, "/data/uploads/7/") {
		t.Fatalf("science path = %q", attachment.Path)
	}
	if err := ValidateDshAttachments(upload, 7, []DshAttachment{attachment}); err != nil {
		t.Fatalf("science ValidateDshAttachments: %v", err)
	}

	chatUpload := dshUploadTestConfig(t, 1<<20, 5)
	if _, err := SaveDshAttachment(chatUpload, 7, multipartHeader(t, "reads.fastq", "@r1\nACGT\n")); err == nil {
		t.Fatal("chat uploads must not accept science-only extensions")
	}
}

func TestSaveDshAttachmentWithPathPreservesScienceFolder(t *testing.T) {
	upload := dshUploadTestConfig(t, 1<<20, 5)
	upload.Science = true
	attachment, err := SaveDshAttachmentWithPath(upload, 7, multipartHeader(t, "sample.csv", "a,b\n1,2\n"), "study/sub/sample.csv")
	if err != nil {
		t.Fatalf("folder Save: %v", err)
	}
	if attachment.Name != "study/sub/sample.csv" {
		t.Fatalf("name = %q", attachment.Name)
	}
	if !strings.HasPrefix(attachment.Path, "/data/uploads/7/study/sub/") {
		t.Fatalf("path = %q", attachment.Path)
	}
	stored := filepath.Join(upload.Dir, "7", "study", "sub", filepath.Base(attachment.Path))
	if info, err := os.Stat(stored); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("stored folder file missing: %v", err)
	}
	if err := ValidateDshAttachments(upload, 7, []DshAttachment{attachment}); err != nil {
		t.Fatalf("Validate folder attachment: %v", err)
	}
}

func TestSaveDshAttachmentWithPathRejectsUnsafeOrChatFolders(t *testing.T) {
	science := dshUploadTestConfig(t, 1<<20, 5)
	science.Science = true
	for _, relativePath := range []string{
		"../escape.csv",
		"study/../../escape.csv",
		"/absolute/sample.csv",
		"study\\..\\escape.csv",
	} {
		if _, err := SaveDshAttachmentWithPath(science, 7, multipartHeader(t, "sample.csv", "x"), relativePath); err == nil {
			t.Fatalf("expected rejection for %q", relativePath)
		}
	}
	chat := dshUploadTestConfig(t, 1<<20, 5)
	if _, err := SaveDshAttachmentWithPath(chat, 7, multipartHeader(t, "sample.txt", "x"), "folder/sample.txt"); err == nil {
		t.Fatal("chat uploads must not accept folder paths")
	}
}

func TestCleanupDshUploadsWalksNestedFolders(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "7", "study", "sub")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	now := time.Now()
	oldPath := filepath.Join(dir, "old.csv")
	newPath := filepath.Join(dir, "new.csv")
	for path, age := range map[string]time.Duration{oldPath: 48 * time.Hour, newPath: time.Hour} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatalf("Chtimes: %v", err)
		}
	}
	removed, err := CleanupDshUploads(root, DshUploadRetention{Age: 30 * time.Hour}, now)
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("new nested file was removed: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old nested file still exists: %v", err)
	}
}

func TestSaveDshAttachmentInSessionIsolatesConversations(t *testing.T) {
	upload := dshUploadTestConfig(t, 1<<20, 5)
	upload.Science = true
	first, err := SaveDshAttachmentInSession(upload, 7, "api-session-a", multipartHeader(t, "sample.csv", "a,b\n1,2\n"), "study/sub/sample.csv")
	if err != nil {
		t.Fatalf("Save first session upload: %v", err)
	}
	if !strings.HasPrefix(first.Path, "/data/uploads/7/api-session-a/study/sub/") {
		t.Fatalf("first session path = %q", first.Path)
	}
	stored := filepath.Join(upload.Dir, "7", "api-session-a", "study", "sub", filepath.Base(first.Path))
	if info, err := os.Stat(stored); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("session upload missing: %v", err)
	}
	if err := ValidateDshAttachmentsInSession(upload, 7, "api-session-a", []DshAttachment{first}); err != nil {
		t.Fatalf("same-session validation: %v", err)
	}
	if err := ValidateDshAttachmentsInSession(upload, 7, "api-session-b", []DshAttachment{first}); err == nil {
		t.Fatal("another session must not accept this attachment")
	}
	if _, err := SaveDshAttachmentInSession(upload, 7, "../escape", multipartHeader(t, "sample.csv", "x"), ""); err == nil {
		t.Fatal("invalid session id must be rejected")
	}
}

func TestPrepareDshAttachmentsCopiesIntoRecoveredSession(t *testing.T) {
	upload := dshUploadTestConfig(t, 1<<20, 5)
	upload.Science = true
	original, err := SaveDshAttachmentInSession(upload, 7, "api-old-session", multipartHeader(t, "sample.csv", "a,b\n1,2\n"), "study/sample.csv")
	if err != nil {
		t.Fatalf("Save old session upload: %v", err)
	}
	moved, err := PrepareDshAttachmentsInSession(upload, 7, "api-new-session", []DshAttachment{original})
	if err != nil {
		t.Fatalf("Prepare recovery attachments: %v", err)
	}
	if len(moved) != 1 || !strings.HasPrefix(moved[0].Path, "/data/uploads/7/api-new-session/") {
		t.Fatalf("moved = %+v", moved)
	}
	if moved[0].Name != original.Name || moved[0].Path == original.Path {
		t.Fatalf("moved metadata = %+v, original = %+v", moved[0], original)
	}
	copied := filepath.Join(upload.Dir, "7", "api-new-session", filepath.Base(moved[0].Path))
	if info, err := os.Stat(copied); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("copied attachment missing: %v", err)
	}
	if err := ValidateDshAttachmentsInSession(upload, 7, "api-new-session", moved); err != nil {
		t.Fatalf("recovered session validation: %v", err)
	}
	if _, err := PrepareDshAttachmentsInSession(upload, 8, "api-new-session", []DshAttachment{original}); err == nil {
		t.Fatal("another user's attachment must not be transferred")
	}
}
