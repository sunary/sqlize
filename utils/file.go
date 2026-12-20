package utils

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/pkg/errors"
)

var (
	// PathDoesNotExistErr ...
	PathDoesNotExistErr = errors.Errorf("path does not exist")
)

// ListPath returns migration files in replay order.
func ListPath(path string, suffix string) ([]string, error) {
	return glob(path, suffix)
}

// ListGoosePath returns goose SQL migration files in replay order.
func ListGoosePath(path string) ([]string, error) {
	files, err := glob(path, ".sql")
	if err != nil {
		return nil, err
	}

	gooseFiles := make([]string, 0, len(files))
	for _, file := range files {
		if IsGooseFile(file) {
			gooseFiles = append(gooseFiles, file)
		}
	}
	return gooseFiles, nil
}

// IsGooseFile reports whether path is a goose SQL migration file.
func IsGooseFile(path string) bool {
	name := filepath.Base(path)
	return strings.HasSuffix(name, ".sql") &&
		!strings.HasSuffix(name, ".up.sql") &&
		!strings.HasSuffix(name, ".down.sql")
}

// ReadPath ...
func ReadPath(path string, suffix string) ([]string, error) {
	files, err := glob(path, suffix)
	if err != nil {
		return nil, err
	}

	contents := make([]string, len(files))
	for i := range files {
		content, err := os.ReadFile(files[i])
		if err != nil {
			return nil, err
		}

		contents[i] = string(content)
	}
	return contents, nil
}

// Return a list of SQL files in the listed paths. Only includes files ending
// in .sql. Omits hidden files, directories, and migrations.
func glob(path string, suffix string) ([]string, error) {
	f, err := os.Stat(path)
	if err != nil {
		return nil, PathDoesNotExistErr
	}

	files := []string{}
	// listing
	if f.IsDir() {
		listing, err := os.ReadDir(path)
		if err != nil {
			return nil, err
		}

		for _, f := range listing {
			files = append(files, filepath.Join(path, f.Name()))
		}
	} else {
		files = append(files, path)
	}

	// validate
	var sqlFiles []string
	for _, file := range files {
		if !strings.HasSuffix(file, suffix) {
			continue
		}
		if strings.HasPrefix(filepath.Base(file), ".") {
			continue
		}

		sqlFiles = append(sqlFiles, file)
	}

	sort.Slice(sqlFiles, func(i, j int) bool {
		return migrationLess(sqlFiles[i], sqlFiles[j])
	})

	return sqlFiles, nil
}

const timestampVersionMin int64 = 1e13

func isTimestampVersion(ver int64) bool {
	return ver >= timestampVersionMin
}

// SequentialVersion returns a sequential migration version from a file name.
// Timestamp prefixes used by older sqlize files are ignored.
func SequentialVersion(name string) (int64, bool) {
	ver, ok := LeadingVersion(name)
	if !ok || ver <= 0 || isTimestampVersion(ver) {
		return 0, false
	}
	return ver, true
}

func migrationLess(a, b string) bool {
	aName, bName := filepath.Base(a), filepath.Base(b)
	aVer, aOK := leadingVersion(aName)
	bVer, bOK := leadingVersion(bName)
	aTs, bTs := aOK && isTimestampVersion(aVer), bOK && isTimestampVersion(bVer)
	if aTs != bTs {
		return aTs
	}
	if aOK && bOK && aVer != bVer {
		return aVer < bVer
	}
	return aName < bName
}

// LeadingVersion extracts the numeric prefix from a migration file name.
func LeadingVersion(name string) (int64, bool) {
	return leadingVersion(filepath.Base(name))
}

func leadingVersion(name string) (int64, bool) {
	i := 0
	for i < len(name) && name[i] >= '0' && name[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}

	ver, err := strconv.ParseInt(name[:i], 10, 64)
	if err != nil {
		return 0, false
	}
	return ver, true
}
