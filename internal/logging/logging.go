package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dm-gateway/internal/config"
)

type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

var (
	curLevel    Level = Info
	jsonFormat  bool  = false
	requestLog  bool  = true
	initOnce    sync.Once
	slowQueryMs int = 500

	// file logging
	logToFile     bool
	logDir        string
	logMaxDays    int
	currentFile   *os.File
	currentDate   string
	fileMu        sync.Mutex
	rotationTimer *time.Timer
)

func Init(cfg config.Config) {
	initOnce.Do(func() {
		switch strings.ToLower(cfg.LogLevel) {
		case "debug":
			curLevel = Debug
		case "warn":
			curLevel = Warn
		case "error":
			curLevel = Error
		default:
			curLevel = Info
		}
		jsonFormat = strings.ToLower(cfg.LogFormat) == "json"
		slowQueryMs = cfg.LogSlowQueryMs
		requestLog = cfg.RequestLog
		logToFile = cfg.LogToFile
		logDir = cfg.LogDir
		logMaxDays = cfg.LogMaxDays

		// Initialize file logging if enabled
		if logToFile {
			if err := initFileLogging(); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to initialize file logging: %v\n", err)
				log.SetOutput(os.Stdout)
			} else {
				// Set output to both stdout and file
				multiWriter := io.MultiWriter(os.Stdout, currentFile)
				log.SetOutput(multiWriter)
				// Schedule daily rotation at midnight
				scheduleMidnightRotation()
			}
		} else {
			log.SetOutput(os.Stdout)
		}
		log.SetFlags(0) // we handle timestamps ourselves
	})
}

func allow(l Level) bool { return l >= curLevel }

func ts() string { return time.Now().Format(time.RFC3339Nano) }

func logKV(lvl string, msg string, kv ...any) {
	if jsonFormat {
		m := map[string]any{
			"ts":    ts(),
			"level": lvl,
			"msg":   msg,
		}
		if len(kv) > 0 {
			fields := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				k, _ := kv[i].(string)
				fields[k] = kv[i+1]
			}
			m["fields"] = fields
		}
		b, _ := json.Marshal(m)
		log.Print(string(b))
		return
	}
	// text format
	var b strings.Builder
	b.WriteString(ts())
	b.WriteString(" ")
	b.WriteString(strings.ToUpper(lvl))
	b.WriteString(" ")
	b.WriteString(msg)
	for i := 0; i+1 < len(kv); i += 2 {
		key, _ := kv[i].(string)
		val := kv[i+1]
		b.WriteString(" ")
		b.WriteString(key)
		b.WriteString("=")
		b.WriteString(fmt.Sprintf("%v", val))
	}
	log.Print(b.String())
}

func Debugw(msg string, kv ...any) {
	if allow(Debug) {
		logKV("debug", msg, kv...)
	}
}
func Infow(msg string, kv ...any) {
	if allow(Info) {
		logKV("info", msg, kv...)
	}
}
func Warnw(msg string, kv ...any) {
	if allow(Warn) {
		logKV("warn", msg, kv...)
	}
}
func Errorw(msg string, kv ...any) {
	if allow(Error) {
		logKV("error", msg, kv...)
	}
}

func RequestLoggingEnabled() bool { return requestLog }
func SlowQueryThresholdMs() int   { return slowQueryMs }

// initFileLogging creates the log directory and opens the current day's log file
func initFileLogging() error {
	// Create log directory if it doesn't exist
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	// Open today's log file
	if err := rotateLogFile(); err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}

	// Clean up old log files
	go cleanupOldLogs()

	return nil
}

// rotateLogFile closes the current log file and opens a new one for today
func rotateLogFile() error {
	fileMu.Lock()
	defer fileMu.Unlock()

	today := time.Now().Format("20060102")

	// If already logging to today's file, no rotation needed
	if currentDate == today && currentFile != nil {
		return nil
	}

	// Close current file if open
	if currentFile != nil {
		if err := currentFile.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to close log file: %v\n", err)
		}
	}

	// Open new log file for today
	logFileName := fmt.Sprintf("dm-gateway-%s.log", today)
	logFilePath := filepath.Join(logDir, logFileName)

	file, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open log file %s: %w", logFilePath, err)
	}

	currentFile = file
	currentDate = today

	// Update log output to new file
	multiWriter := io.MultiWriter(os.Stdout, currentFile)
	log.SetOutput(multiWriter)

	Infow("log_file_rotated", "file", logFilePath, "date", today)

	// Trigger retention cleanup after switching the active log file.
	go cleanupOldLogs()

	return nil
}

// scheduleMidnightRotation schedules log rotation at next midnight
func scheduleMidnightRotation() {
	now := time.Now()
	// Calculate next midnight
	nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	durationUntilMidnight := nextMidnight.Sub(now)

	// Cancel existing timer if any
	if rotationTimer != nil {
		rotationTimer.Stop()
	}

	// Schedule rotation at midnight
	rotationTimer = time.AfterFunc(durationUntilMidnight, func() {
		if err := rotateLogFile(); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to rotate log file: %v\n", err)
		}
		// Schedule next rotation
		scheduleMidnightRotation()
	})

	Infow("log_rotation_scheduled", "next_rotation", nextMidnight.Format(time.RFC3339))
}

// cleanupOldLogs removes log files older than logMaxDays
func cleanupOldLogs() {
	if logMaxDays <= 0 {
		return // Keep all logs if logMaxDays is 0
	}

	cutoffDate := time.Now().AddDate(0, 0, -logMaxDays)

	files, err := filepath.Glob(filepath.Join(logDir, "dm-gateway-*.log"))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to list log files: %v\n", err)
		return
	}

	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil {
			continue
		}

		// Delete file if older than cutoff date
		if info.ModTime().Before(cutoffDate) {
			if err := os.Remove(file); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to remove old log file %s: %v\n", file, err)
			} else {
				fmt.Fprintf(os.Stdout, "Removed old log file: %s\n", file)
			}
		}
	}
}

// Close closes the current log file (call on shutdown)
func Close() error {
	fileMu.Lock()
	defer fileMu.Unlock()

	if rotationTimer != nil {
		rotationTimer.Stop()
	}

	if currentFile != nil {
		return currentFile.Close()
	}
	return nil
}
