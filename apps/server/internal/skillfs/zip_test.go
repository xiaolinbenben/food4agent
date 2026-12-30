package skillfs

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func testZip(t *testing.T, names ...string) []byte {
	t.Helper()
	var body bytes.Buffer
	w := zip.NewWriter(&body)
	for _, name := range names {
		file, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("content")); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

func TestReadZipReportsHiddenFile(t *testing.T) {
	_, err := ReadZip(testZip(t, "reference-image-listing/.terln-skill.json"))
	if err == nil || !strings.Contains(err.Error(), "不允许的隐藏文件") || !strings.Contains(err.Error(), ".terln-skill.json") {
		t.Fatalf("error = %v", err)
	}
}

func TestReadZipReportsPathTraversal(t *testing.T) {
	_, err := ReadZip(testZip(t, "../SKILL.md"))
	if err == nil || !strings.Contains(err.Error(), "路径穿越") || !strings.Contains(err.Error(), "../SKILL.md") {
		t.Fatalf("error = %v", err)
	}
}

func TestSkillArchivePaths(t *testing.T) {
	body := testZip(t, "example/SKILL.md", "example/manifest.json")
	if _, err := ReadZip(body); err == nil {
		t.Fatal("account manifest path must be reserved")
	}
	if files, err := ReadPublicZip(body); err != nil || len(files) != 2 {
		t.Fatalf("public ZIP: %v, %v", files, err)
	}
	if _, err := ReadPublicZip(testZip(t, "SKILL.md", "SKILL.md")); err == nil {
		t.Fatal("duplicate paths accepted")
	}
}
