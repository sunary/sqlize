package sqlize

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/sunary/sqlize/sqltemplates"
	"github.com/sunary/sqlize/utils"
)

const (
	migrationVersionHeader  = "version"
	migrationChecksumHeader = "checksum"
)

var (
	// ErrSchemaDrift is returned when the replayed migration checksum does not match the recorded checksum.
	ErrSchemaDrift = errors.New("schema checksum does not match migration history")

	migrationMetaPattern = regexp.MustCompile(`(?m)^/\* (version|checksum): (-?\d+) \*/$`)
)

// MigrationVersion is the sequential migration number plus the schema checksum.
type MigrationVersion struct {
	Version  int64
	Checksum int64
	Dirty    bool
}

// Checksum returns the schema hash used for drift detection.
// The value is captured when the schema is loaded, so Diff does not change it.
func (s Sqlize) Checksum() int64 {
	if s.checksumReady {
		return s.checksum
	}
	return s.HashValue()
}

// NextVersion returns the next sequential version for the migration folder.
func (s Sqlize) NextVersion() int64 {
	current, err := s.CurrentVersion()
	if err != nil || current.Version < 1 {
		return 1
	}
	return current.Version + 1
}

// CurrentVersion returns the latest sequential version and recorded checksum.
func (s Sqlize) CurrentVersion() (MigrationVersion, error) {
	files, err := s.migrationFiles()
	if err != nil {
		return MigrationVersion{}, err
	}
	if len(files) == 0 {
		return MigrationVersion{}, nil
	}

	var latestSeq int64
	for _, file := range files {
		_, version, err := readMigrationMeta(file)
		if err != nil {
			return MigrationVersion{}, err
		}
		if seq, ok := sequentialMetaVersion(file, version); ok && seq > latestSeq {
			latestSeq = seq
		}
	}

	checksum, _, err := readMigrationMeta(files[len(files)-1])
	if err != nil {
		return MigrationVersion{}, err
	}

	return MigrationVersion{
		Version:  latestSeq,
		Checksum: checksum,
	}, nil
}

// DetectDrift compares the checksum recorded in migration files with the replayed schema hash.
func (s Sqlize) DetectDrift() error {
	current, err := s.CurrentVersion()
	if err != nil {
		return err
	}
	if current.Checksum == 0 {
		return nil
	}

	opts := []SqlizeOption{
		WithMigrationFolder(s.migrationFolder),
		WithMigrationSuffix(s.migrationUpSuffix, s.migrationDownSuffix),
		WithMigrationTable(s.migrationTable),
		dialectSqlizeOption(s.dialect),
	}
	if s.goose {
		opts = append(opts, WithGoose())
	}
	replayed := NewSqlize(opts...)
	if err := replayed.FromMigrationFolder(); err != nil {
		return err
	}
	if replayed.Checksum() != current.Checksum {
		return fmt.Errorf("%w: version %d expected %d, got %d", ErrSchemaDrift, current.Version, current.Checksum, replayed.Checksum())
	}
	return nil
}

func dialectSqlizeOption(dialect sqltemplates.SqlDialect) SqlizeOption {
	switch dialect {
	case sqltemplates.PostgresDialect:
		return WithPostgresql()
	case sqltemplates.SqliteDialect:
		return WithSqlite()
	case sqltemplates.SqlserverDialect:
		return WithSqlserver()
	default:
		return WithMysql()
	}
}

func (s Sqlize) migrationHeader(ver int64) string {
	if ver <= 0 {
		return genDescription
	}

	return fmt.Sprintf("/* generate by sqlize */\n/* version: %d */\n/* checksum: %d */\n\n", ver, s.Checksum())
}

func sequentialMetaVersion(path string, headerVersion int64) (int64, bool) {
	if headerVersion > 0 && headerVersion < 1e13 {
		return headerVersion, true
	}
	return utils.SequentialVersion(path)
}

func readMigrationMeta(path string) (checksum int64, version int64, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}

	for _, match := range migrationMetaPattern.FindAllStringSubmatch(string(data), -1) {
		value, convErr := strconv.ParseInt(match[2], 10, 64)
		if convErr != nil {
			return 0, 0, convErr
		}
		switch match[1] {
		case migrationVersionHeader:
			version = value
		case migrationChecksumHeader:
			checksum = value
		}
	}

	if version == 0 {
		version, _ = utils.LeadingVersion(filepath.Base(path))
	}
	return checksum, version, nil
}
