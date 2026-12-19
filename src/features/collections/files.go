package collections

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Request files use the .yml extension, as Bruno writes them.
const requestExtension = ".yml"

const (
	fileMode      = 0o644
	directoryMode = 0o755
)

// unsafeCharacters cannot appear in a file name on some system.
const unsafeCharacters = `/\:*?"<>|`

// SafeFileName turns a display name into a file or folder name: unsafe
// characters become "-", and leading or trailing dots and spaces go.
func SafeFileName(name string) string {
	var builder strings.Builder
	for _, character := range name {
		if character < ' ' || strings.ContainsRune(unsafeCharacters, character) {
			builder.WriteRune('-')
			continue
		}
		builder.WriteRune(character)
	}
	cleaned := strings.Trim(builder.String(), " .")
	if cleaned == "" {
		cleaned = "Untitled"
	}
	return cleaned
}

// uniqueName returns base + extension, or with " 2", " 3" and so on, so it
// does not clash in the folder. Names differing only by case clash, for
// case-insensitive disks. except is a name that may be kept (a rename to
// itself).
func uniqueName(directory string, base string, extension string, except string) string {
	existing := map[string]bool{}
	entries, _ := os.ReadDir(directory)
	for _, entry := range entries {
		existing[strings.ToLower(entry.Name())] = true
	}
	candidate := base + extension
	for counter := 2; existing[strings.ToLower(candidate)] && !strings.EqualFold(candidate, except); counter++ {
		candidate = base + " " + strconv.Itoa(counter) + extension
	}
	return candidate
}

// writeAtomically writes a temporary file beside the target and renames it
// over: a failed write leaves the old file.
func writeAtomically(target string, data []byte) error {
	directory := filepath.Dir(target)
	if err := os.MkdirAll(directory, directoryMode); err != nil {
		return fmt.Errorf("creating %s: %w", directory, err)
	}
	temporary, err := os.CreateTemp(directory, ".rivet-*.tmp")
	if err != nil {
		return fmt.Errorf("writing %s: %w", target, err)
	}
	temporaryName := temporary.Name()
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		os.Remove(temporaryName)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporaryName)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	mode := os.FileMode(fileMode)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	_ = os.Chmod(temporaryName, mode)
	if err := os.Rename(temporaryName, target); err != nil {
		os.Remove(temporaryName)
		return fmt.Errorf("writing %s: %w", target, err)
	}
	return nil
}

// moveToTrash moves a file or folder to the Trash. It never deletes.
func moveToTrash(path string) error {
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err == nil {
			trash := filepath.Join(home, ".Trash")
			if info, statErr := os.Stat(trash); statErr == nil && info.IsDir() {
				base := filepath.Base(path)
				target := filepath.Join(trash, base)
				if _, err := os.Lstat(target); err == nil {
					extension := filepath.Ext(base)
					target = filepath.Join(trash, strings.TrimSuffix(base, extension)+" "+time.Now().Format("15.04.05")+extension)
				}
				if err := os.Rename(path, target); err == nil {
					return nil
				}
			}
		}
		// Another volume: ask the Finder, which knows that volume's Trash.
		script := `tell application "Finder" to delete POSIX file ` + strconv.Quote(path)
		if output, err := exec.Command("osascript", "-e", script).CombinedOutput(); err != nil {
			return fmt.Errorf("moving %s to the Trash: %s", path, strings.TrimSpace(string(output)))
		}
		return nil
	}
	if trash, err := freedesktopTrash(); err == nil {
		target := filepath.Join(trash, filepath.Base(path)+"."+strconv.FormatInt(time.Now().UnixNano(), 10))
		if err := os.Rename(path, target); err == nil {
			return nil
		}
	}
	return fmt.Errorf("moving %s to the Trash is not supported on this system", path)
}

func freedesktopTrash() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	trash := filepath.Join(home, ".local", "share", "Trash", "files")
	if err := os.MkdirAll(trash, directoryMode); err != nil {
		return "", err
	}
	return trash, nil
}

// copyTree copies a file or a folder.
func copyTree(source string, target string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(source, target, info.Mode())
	}
	return filepath.Walk(source, func(path string, entry os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(source, path)
		destination := filepath.Join(target, relative)
		if entry.IsDir() {
			return os.MkdirAll(destination, directoryMode)
		}
		return copyFile(path, destination, entry.Mode())
	})
}

func copyFile(source string, target string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

// revealInFinder selects a path in the Finder.
func revealInFinder(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Run()
	case "windows":
		return exec.Command("explorer", "/select,", path).Run()
	}
	return exec.Command("xdg-open", filepath.Dir(path)).Run()
}

// toSlash turns an OS path inside a collection into a relative path.
func toSlash(path string) string {
	return filepath.ToSlash(path)
}
