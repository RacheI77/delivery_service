package logger

import (
	"io"
	"log"
	"os"
	"path/filepath"
)

// logFile is the currently open log file handle, kept so callers can close
// it on shutdown. It is nil when logging to a file is not enabled.
var logFile *os.File

func init() {
	// Default: logs go to stdout only (works with `docker compose logs`).
	log.SetOutput(os.Stdout)
	log.SetFlags(log.LstdFlags | log.LUTC)
}

// InitFileLogging enables tee logging: every log line is written to both
// stdout and the file at path. If path is empty, logging stays on stdout.
//
// Parent directories of the file are created automatically. The file is
// opened in append mode, so restarts do not lose previous logs.
func InitFileLogging(path string) error {
	if path == "" {
		return nil
	}

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	logFile = f
	log.SetOutput(io.MultiWriter(os.Stdout, f))
	return nil
}

// Close flushes and closes the log file if file logging was enabled.
func Close() {
	if logFile != nil {
		_ = logFile.Close()
		logFile = nil
	}
}

func Info(format string, v ...interface{}) {
	log.Printf("[INFO] "+format, v...)
}

func Error(format string, v ...interface{}) {
	log.Printf("[ERROR] "+format, v...)
}

func Fatal(format string, v ...interface{}) {
	log.Fatalf("[FATAL] "+format, v...)
}
