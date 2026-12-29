// Package cxosbehavioralcut runs native bin/cx replays of the CX OS examples
// and computes the Finite Behavioral Cut of a History x Future recording grid.
// It uses only the Go standard library.
package cxosbehavioralcut

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ReplayRunSeconds bounds one native replay process.
const ReplayRunSeconds = 120

// RecordingFileName is the file name inside every run folder. One fixed name
// keeps the term folder listing identical across runs.
const RecordingFileName = "case.rec"

// ResolveCxExecutablePath finds the native cx binary. Order: the
// CXOS_BEHAVIORAL_CUT_CX_BIN environment variable, the cx on PATH, a bin/cx
// found by walking up from the working directory, then the fallback checkout
// at $HOME/repo/skycoin-cx-playground/bin/cx.
func ResolveCxExecutablePath() (string, error) {
	var candidateList []string
	var envPath string = os.Getenv("CXOS_BEHAVIORAL_CUT_CX_BIN")
	if envPath != "" {
		candidateList = append(candidateList, envPath)
	}
	var pathPath string
	var lookError error
	pathPath, lookError = exec.LookPath("cx")
	if lookError == nil {
		candidateList = append(candidateList, pathPath)
	}
	var workingDirectory string
	var workingDirectoryError error
	workingDirectory, workingDirectoryError = os.Getwd()
	if workingDirectoryError == nil {
		var folder string = workingDirectory
		for walkStep := 0; walkStep < 8; walkStep++ {
			candidateList = append(candidateList, filepath.Join(folder, "bin", "cx"))
			var parentFolder string = filepath.Dir(folder)
			if parentFolder == folder {
				break
			}
			folder = parentFolder
		}
	}
	var homeDirectory string
	var homeError error
	homeDirectory, homeError = os.UserHomeDir()
	if homeError == nil {
		candidateList = append(candidateList, filepath.Join(homeDirectory, "repo", "skycoin-cx-playground", "bin", "cx"))
	}
	for candidateIndex := 0; candidateIndex < len(candidateList); candidateIndex++ {
		var candidatePath string = candidateList[candidateIndex]
		var statResult os.FileInfo
		var statError error
		statResult, statError = os.Stat(candidatePath)
		if statError == nil && !statResult.IsDir() && statResult.Mode()&0111 != 0 {
			return candidatePath, nil
		}
	}
	return "", fmt.Errorf("native cx binary not found: looked at CXOS_BEHAVIORAL_CUT_CX_BIN, PATH cx, bin/cx walk-up from %s, and ~/repo/skycoin-cx-playground/bin/cx; last look error: %w", workingDirectory, lookError)
}

// ResolveExamplesDirectoryPath walks up from the working directory until a
// folder holds examples/cxos/21-32-cxos-main.cx, and returns that examples/cxos
// path. It returns an error when no parent folder holds the CX OS sources.
func ResolveExamplesDirectoryPath() (string, error) {
	var workingDirectory string
	var workingDirectoryError error
	workingDirectory, workingDirectoryError = os.Getwd()
	if workingDirectoryError != nil {
		return "", workingDirectoryError
	}
	var folder string = workingDirectory
	for walkStep := 0; walkStep < 8; walkStep++ {
		var candidatePath string = filepath.Join(folder, "examples", "cxos")
		var mainPath string = filepath.Join(candidatePath, "21-32-cxos-main.cx")
		if _, statError := os.Stat(mainPath); statError == nil {
			return candidatePath, nil
		}
		var parentFolder string = filepath.Dir(folder)
		if parentFolder == folder {
			break
		}
		folder = parentFolder
	}
	return "", fmt.Errorf("examples/cxos with 21-32-cxos-main.cx not found above %s", workingDirectory)
}

// RunNativeReplay writes one recording and the untouched readme.txt into a
// fresh empty folder and runs the native binary on examples/cxos in replay
// mode there. It returns the stdout text, which carries the manifest block and
// the state block of examples/cxos/21-30.
func RunNativeReplay(cxExecutablePath string, examplesDirectoryPath string, recordingText string) (string, error) {
	var runFolderPath string
	var mkdirError error
	runFolderPath, mkdirError = os.MkdirTemp("", "cxos-behavioral-cut-run-")
	if mkdirError != nil {
		return "", mkdirError
	}
	defer os.RemoveAll(runFolderPath)
	var recordingPath string = filepath.Join(runFolderPath, RecordingFileName)
	var writeError error = os.WriteFile(recordingPath, []byte(recordingText), 0644)
	if writeError != nil {
		return "", writeError
	}
	var readmePath string = filepath.Join(runFolderPath, "readme.txt")
	writeError = os.WriteFile(readmePath, []byte(ReadmeBaselineText), 0644)
	if writeError != nil {
		return "", writeError
	}
	var runContext context.Context
	var cancelRun context.CancelFunc
	runContext, cancelRun = context.WithTimeout(context.Background(), ReplayRunSeconds*time.Second)
	defer cancelRun()
	var command *exec.Cmd = exec.CommandContext(runContext, cxExecutablePath, "--enable=file,clock,graphics,net", examplesDirectoryPath, "++1024", "++768", "++replay", "++"+RecordingFileName)
	command.Dir = runFolderPath
	var stdoutBuffer bytes.Buffer
	var stderrBuffer bytes.Buffer
	command.Stdout = &stdoutBuffer
	command.Stderr = &stderrBuffer
	var runError error = command.Run()
	if runError != nil {
		return stdoutBuffer.String(), fmt.Errorf("native replay failed: %w\ncommand: %s\nstderr: %s\nstdout: %s", runError, command.String(), strings.TrimSpace(stderrBuffer.String()), strings.TrimSpace(stdoutBuffer.String()))
	}
	var stdoutText string = stdoutBuffer.String()
	if strings.Contains(stdoutText, "replay error") {
		return stdoutText, fmt.Errorf("native replay reported a replay error\nstdout: %s", strings.TrimSpace(stdoutText))
	}
	return stdoutText, nil
}
