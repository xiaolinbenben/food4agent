package skillfs

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// ReadZip 读取账号技能包，拒绝会占用账号页面地址的文件。
func ReadZip(body []byte) ([]File, error) {
	files, err := ReadPublicZip(body)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		if err := validateAccountRoute(f.Path); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// ReadPublicZip 解压并校验文件，去掉单层根目录，不执行文件。
func ReadPublicZip(body []byte) ([]File, error) {
	if len(body) == 0 || len(body) > MaxZipBytes {
		return nil, errors.New("压缩包大小无效")
	}
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, errors.New("压缩包无法读取")
	}
	files := make([]File, 0, len(reader.File))
	total := 0
	for _, entry := range reader.File {
		if entry.Flags&0x1 != 0 {
			return nil, errors.New("不支持加密压缩包")
		}
		info := entry.FileInfo()
		if info.IsDir() {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("压缩包不能包含符号链接")
		}
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		if skipZipEntry(name) {
			continue
		}
		if err := validateZipName(name); err != nil {
			return nil, err
		}
		if len(files) >= MaxFiles {
			return nil, errors.New("文件数量过多")
		}
		reader, err := entry.Open()
		if err != nil {
			return nil, errors.New("压缩包无法读取")
		}
		data, err := io.ReadAll(io.LimitReader(reader, MaxFileBytes+1))
		_ = reader.Close()
		if err != nil {
			return nil, errors.New("压缩包无法读取")
		}
		if len(data) > MaxFileBytes {
			return nil, errors.New("文件过大")
		}
		total += len(data)
		if total > MaxTreeBytes {
			return nil, errors.New("技能文件总大小过大")
		}
		mode := uint32(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		files = append(files, File{Path: name, Data: data, Mode: mode})
	}
	files = stripSharedRoot(files)
	seen := make(map[string]bool, len(files))
	for _, file := range files {
		if err := ValidateFilePath(file.Path); err != nil {
			return nil, err
		}
		if seen[file.Path] {
			return nil, errors.New("文件路径重复")
		}
		seen[file.Path] = true
	}
	return files, nil
}

func skipZipEntry(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if part == "__MACOSX" || part == ".DS_Store" {
			return true
		}
	}
	return false
}

func validateZipName(name string) error {
	if name == "" {
		return errors.New("压缩包包含空文件路径，请移除该文件后重新上传")
	}
	if strings.ContainsRune(name, 0) {
		return errors.New("压缩包包含无法识别的文件路径，请检查并移除该文件后重新上传")
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("压缩包包含路径穿越文件 %q，请移除该文件后重新上传", name)
		}
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("压缩包包含不允许的隐藏文件 %q，请移除该文件后重新上传", name)
		}
		if part == "node_modules" || part == ".git" {
			return fmt.Errorf("压缩包包含不允许的目录 %q，请移除该目录后重新上传", part)
		}
	}
	return nil
}

func stripSharedRoot(files []File) []File {
	if len(files) == 0 {
		return files
	}
	top := ""
	for _, file := range files {
		name, rest, ok := strings.Cut(file.Path, "/")
		if !ok || rest == "" {
			return files
		}
		if top == "" {
			top = name
		}
		if name != top {
			return files
		}
	}
	out := make([]File, len(files))
	for i, file := range files {
		_, rest, _ := strings.Cut(file.Path, "/")
		out[i] = File{Path: rest, Data: file.Data, Mode: file.Mode}
	}
	return out
}
